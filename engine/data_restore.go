// Pulihkan data dari zip cadangan. Isinya diekstrak dulu ke data/.pulih (data sekarang belum disentuh), lalu proses BARU
// menukarnya saat mulai, jadi tidak ada pekerjaan lama yang menimpa hasil pulihan. Data lama disimpan di data/.sebelum-pulih.
package main

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

const (
	restoreStage = ".pulih"
	restoreOld   = ".sebelum-pulih"
	restoreMark  = ".pulih-siap"
)

// unzipTo: tulis satu berkas zip. Tidak menimpa berkas yang sudah ada.
func unzipTo(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := f.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, f.Mode().Perm()|0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in) // membaca sampai habis juga memeriksa CRC
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(dst)
	}
	return err
}

// hasLink: ada tautan di antara base dan base/rel (isi zip tidak boleh menembus keluar folder proyek).
func hasLink(base, rel string) bool {
	p := base
	for _, part := range strings.Split(rel, "/") {
		p = filepath.Join(p, part)
		if st, err := os.Lstat(p); err == nil && st.Mode()&os.ModeSymlink != 0 {
			return true
		}
	}
	return false
}

// stageRestore: data/ dari zip ke data/.pulih, file proyek yang belum ada ke folder proyeknya. Hasil: jumlah berkas.
func stageRestore(zipPath string) int {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		throw("File itu bukan zip atau unggahannya terpotong")
	}
	defer z.Close()
	stage := filepath.Join(DATA, restoreStage)
	must(os.RemoveAll(stage))
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(stage)
		}
	}()
	n := 0
	fail := func(err error) {
		if err != nil {
			throw("Pemulihan gagal, data sekarang tidak diubah: %v", err)
		}
	}
	for _, f := range z.File {
		top, rel, _ := strings.Cut(f.Name, "/")
		rel = path.Clean(rel)
		first, _, _ := strings.Cut(rel, "/")
		// hanya data milik pengguna; runtime (program unduhan) tidak pernah dipasang dari zip
		if top != "data" || !f.Mode().IsRegular() || first == "runtime" || !slices.Contains(dataItems, first) || !filepath.IsLocal(rel) {
			continue
		}
		fail(unzipTo(f, filepath.Join(stage, rel)))
		n++
	}
	b, err := os.ReadFile(filepath.Join(stage, "config.json"))
	if v, e := jdec(b); err != nil || e != nil || len(gm(v)) == 0 {
		throw("File itu bukan cadangan Universe AI (data/config.json tidak ada atau rusak)")
	}

	// Proyek: folder asli yang masih ada dibiarkan; selain itu dipulihkan ke ~/project/NAMA, tanpa menimpa.
	pf := filepath.Join(stage, "projects.json")
	list := ga(rd(pf, []any{}))
	dirs := map[string]string{}
	keep := []any{}
	for _, x := range list {
		p := gm(x)
		name, at := gs(p["name"]), gs(p["path"])
		if !reName.MatchString(name) || homeDir() == "" {
			continue
		}
		def := filepath.Join(homeDir(), "project", name)
		if inData(def) || under(def, ROOT) || under(ROOT, def) {
			continue
		}
		st, err := os.Stat(at)
		if at != def && filepath.IsAbs(at) && err == nil && st.IsDir() && !inData(at) && !under(at, DATA) {
			keep = append(keep, p)
			continue
		}
		p["path"] = def
		dirs[name] = def
		keep = append(keep, p)
	}
	if len(list) > 0 {
		must(os.WriteFile(pf, jenc(keep), 0o600))
	}
	for _, f := range z.File {
		top, rest, _ := strings.Cut(f.Name, "/")
		name, rel, _ := strings.Cut(rest, "/")
		rel = path.Clean(rel)
		base := dirs[name]
		if top != "project" || base == "" || rel == "." || !f.Mode().IsRegular() || !filepath.IsLocal(rel) || hasLink(base, rel) {
			continue
		}
		if err := unzipTo(f, filepath.Join(base, rel)); err == nil {
			n++
		} else if !errors.Is(err, os.ErrExist) {
			fail(err)
		}
	}
	old := filepath.Join(DATA, restoreOld) // hanya satu cadangan "sebelum pulih": yang terbaru
	must(os.RemoveAll(old))
	must(os.MkdirAll(old, 0o700))
	must(os.WriteFile(filepath.Join(DATA, restoreMark), nil, 0o600))
	ok = true
	return n
}

// applyRestore: dipanggil sebelum data dimuat. Aman diulang bila terputus di tengah.
func applyRestore() {
	ups, _ := filepath.Glob(filepath.Join(DATA, ".unggahan-*.zip")) // sisa unggahan yang terputus: berisi API key
	for _, u := range ups {
		os.Remove(u)
	}
	mark := filepath.Join(DATA, restoreMark)
	if _, err := os.Stat(mark); err != nil {
		os.RemoveAll(filepath.Join(DATA, restoreStage))
		return
	}
	stage, old := filepath.Join(DATA, restoreStage), filepath.Join(DATA, restoreOld)
	es, _ := os.ReadDir(stage)
	for _, e := range es {
		cur, was := filepath.Join(DATA, e.Name()), filepath.Join(old, e.Name())
		if _, err := os.Lstat(was); err != nil {
			if err := os.Rename(cur, was); err != nil && !os.IsNotExist(err) {
				must(err)
			}
		}
		must(os.Rename(filepath.Join(stage, e.Name()), cur))
	}
	os.RemoveAll(stage)
	os.Remove(mark)
}

// POST /api/restore (badan: file zip).
func restoreAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/restore" || r.Method != "POST" {
		return false
	}
	// Content-Type ini tidak bisa dikirim situs lain tanpa izin (preflight), di samping pemeriksaan Origin.
	if !thisPhone(r) || r.Header.Get("Content-Type") != "application/zip" {
		send(w, M{"error": "Pemulihan hanya bisa dilakukan di HP yang menjalankan Universe AI (http://localhost)."}, 403)
		return true
	}
	lmInst.Lock()
	busy := lmInst.running
	lmInst.Unlock()
	if busy {
		throw("unduhan paket masih berjalan. Tunggu selesai dulu")
	}
	if !resetting.CompareAndSwap(false, true) {
		throw("Universe AI sedang memproses data, tunggu sebentar")
	}
	done := false
	defer func() {
		if !done {
			resetting.Store(false)
		}
	}()
	tmp, err := os.CreateTemp(DATA, ".unggahan-*.zip")
	must(err)
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, r.Body)
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		throw("Unggahan gagal (terputus atau penyimpanan penuh): %v", err)
	}
	n := stageRestore(tmp.Name())
	done = true
	send(w, M{"files": n})
	dlog("restore", M{"files": n})
	go restartSelf()
	return true
}
