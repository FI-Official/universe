// File manajer bawaan: jelajah, preview, dan operasi file lewat perintah Termux (mv, cp).
// Batasnya: hanya HOME Termux dan penyimpanan bersama Android; folder data (API key) dan folder Universe AI tidak bisa disentuh.
package main

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"
)

// inDir: seperti under, tetapi juga mengenali nama lain dari folder yang sama (mis. huruf besar/kecil di penyimpanan Android).
func inDir(dir, p string) bool {
	if under(dir, p) {
		return true
	}
	st, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for q := p; ; q = filepath.Dir(q) {
		if s, err := os.Stat(q); err == nil && os.SameFile(s, st) {
			return true
		}
		if q == filepath.Dir(q) {
			return false
		}
	}
}

func fullPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		a = p
	}
	return realPath(a)
}

func fmRoots() []string {
	out := []string{}
	for _, r := range []string{homeDir(), "/storage", "/sdcard"} {
		if r != "" && r != "/" {
			out = append(out, realPath(r))
		}
	}
	return out
}

func fmProtected() []string { return []string{fullPath(DATA), fullPath(ROOT)} }

// fmResolve: path lengkap yang sudah dipastikan aman. Symlink diselesaikan dulu, supaya tautan tidak bisa keluar batas.
// follow=false dipakai untuk operasi atas tautannya sendiri (pindah/hapus): hanya folder induknya yang diselesaikan.
func fmResolve(p string, follow bool) (string, error) {
	if p == "" || !filepath.IsAbs(p) {
		return "", errors.New("path tidak valid")
	}
	p = filepath.Clean(p)
	real := filepath.Join(realPath(filepath.Dir(p)), filepath.Base(p))
	if follow {
		real = realPath(real)
	}
	ok := false
	for _, r := range fmRoots() {
		ok = ok || under(r, real)
	}
	if !ok {
		return "", errors.New("di luar area yang diizinkan (folder Termux dan penyimpanan HP)")
	}
	if inDir(fullPath(DATA), real) {
		return "", errors.New("folder data Universe AI dilindungi (berisi API key)")
	}
	return real, nil
}

// fmSource: sumber operasi tulis. Folder yang MENGANDUNG data/aplikasi juga ditolak.
func fmSource(p string) (string, error) {
	s, err := fmResolve(p, false)
	if err != nil {
		return "", err
	}
	for _, d := range fmProtected() {
		if inDir(d, s) || inDir(s, d) {
			return "", errors.New("folder Universe AI dilindungi")
		}
	}
	for _, r := range fmRoots() {
		if s == r {
			return "", errors.New("folder utama tidak bisa dipindah atau dihapus")
		}
	}
	return s, nil
}

func fmTargetDir(p string) (string, error) {
	d, err := fmResolve(p, true)
	if err != nil {
		return "", err
	}
	if inDir(fullPath(ROOT), d) {
		return "", errors.New("folder Universe AI dilindungi")
	}
	if st, err := os.Stat(d); err != nil || !st.IsDir() {
		return "", errors.New("folder tujuan tidak ada")
	}
	return d, nil
}

func goodName(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, "/\x00") && len(n) <= 200
}

func sysCmd(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return errors.New(name + ": " + clipS(strings.TrimSpace(string(out)+" "+err.Error()), 300))
	}
	return nil
}

// fmOp: move, copy, rename, mkdir, delete. Tujuan yang sudah ada tidak pernah ditimpa.
func fmOp(op, src, dst, name string) (string, error) {
	free := func(t string) error {
		if _, err := os.Lstat(t); err == nil {
			return errors.New("sudah ada file/folder bernama " + filepath.Base(t))
		}
		return nil
	}
	if op == "mkdir" {
		d, err := fmTargetDir(dst)
		if err != nil {
			return "", err
		}
		if !goodName(name) {
			return "", errors.New("nama tidak valid")
		}
		t := filepath.Join(d, name)
		return t, os.Mkdir(t, 0o755)
	}
	s, err := fmSource(src)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(s); err != nil {
		return "", errors.New("file sumber tidak ditemukan")
	}
	switch op {
	case "delete": // sengaja hanya file atau folder kosong
		if err := os.Remove(s); err != nil {
			if errors.Is(err, syscall.ENOTEMPTY) {
				return "", errors.New("folder belum kosong. Hapus atau pindahkan isinya dulu")
			}
			return "", err
		}
		return "", nil
	case "rename":
		if !goodName(name) {
			return "", errors.New("nama tidak valid")
		}
		t := filepath.Join(filepath.Dir(s), name)
		if err := free(t); err != nil {
			return "", err
		}
		return t, sysCmd("mv", "-n", "--", s, t)
	case "move", "copy":
		d, err := fmTargetDir(dst)
		if err != nil {
			return "", err
		}
		if inDir(s, d) {
			return "", errors.New("folder tidak bisa dimasukkan ke dirinya sendiri")
		}
		t := filepath.Join(d, filepath.Base(s))
		if err := free(t); err != nil {
			return "", err
		}
		if op == "move" {
			return t, sysCmd("mv", "-n", "--", s, t)
		}
		return t, sysCmd("cp", "-R", "-n", "--", s, t)
	}
	return "", errors.New("operasi tidak dikenal")
}

// hasExt: ext boleh berupa beberapa format dipisah koma, mis. "onnx,tar.bz2". low sudah huruf kecil.
func hasExt(low, ext string) bool {
	for _, e := range strings.Split(ext, ",") {
		if e != "" && strings.HasSuffix(low, "."+e) {
			return true
		}
	}
	return false
}

// fmFind: cari file berekstensi ext yang namanya memuat q, di dir dan subfoldernya (tautan ~/storage ikut).
// shortcut: telusur langsung tanpa indeks, dibatasi kedalaman/jumlah/waktu; buat indeks bila penyimpanan sangat besar.
func fmFind(dir, ext, q string) (items []M, cut bool) {
	items = []M{}
	seen, n, end := map[string]bool{}, 0, time.Now().Add(5*time.Second)
	var walk func(string, int)
	walk = func(d string, depth int) {
		real, err := fmResolve(d, true) // menolak tautan yang keluar area atau masuk folder data
		if err != nil || seen[real] {
			return
		}
		seen[real] = true
		es, _ := os.ReadDir(d)
		for _, e := range es {
			if n++; n > 30000 || len(items) >= 200 || time.Now().After(end) {
				cut = true
				return
			}
			full := filepath.Join(d, e.Name())
			st, err := os.Stat(full)
			if err != nil || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			if st.IsDir() {
				if depth < 6 {
					walk(full, depth+1)
				}
				continue
			}
			low := strings.ToLower(e.Name())
			if hasExt(low, ext) && strings.Contains(low, q) && !inDir(fullPath(DATA), realPath(full)) {
				rel, _ := filepath.Rel(dir, full)
				items = append(items, M{"name": e.Name(), "rel": rel, "path": full, "dir": false, "size": float64(st.Size()), "mtime": float64(st.ModTime().UnixMilli())})
			}
		}
	}
	walk(dir, 0)
	return items, cut
}

// fmList: isi folder. ext tidak kosong = hanya folder dan file format itu; q = cari sampai subfolder.
func fmList(p, ext, q string) (M, error) {
	if p == "" {
		p = homeDir()
	}
	d, err := fmResolve(p, true)
	if err != nil {
		return nil, err
	}
	es, err := os.ReadDir(d)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return nil, errors.New("Termux belum diberi izin membaca folder ini. Jalankan termux-setup-storage di Termux")
		}
		return nil, err
	}
	items := []M{}
	for _, e := range es {
		if len(items) >= 2000 {
			break
		}
		full := filepath.Join(d, e.Name())
		if inDir(fullPath(DATA), realPath(full)) {
			continue
		}
		st, err := os.Stat(full) // ikut tautan: ~/storage/downloads harus tampil sebagai folder
		if err != nil {
			continue
		}
		if ext != "" && !st.IsDir() && !hasExt(strings.ToLower(e.Name()), ext) {
			continue
		}
		items = append(items, M{"name": e.Name(), "path": full, "dir": st.IsDir(), "size": float64(st.Size()), "mtime": float64(st.ModTime().UnixMilli())})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a["dir"] != b["dir"] {
			return a["dir"] == true
		}
		return strings.ToLower(gs(a["name"])) < strings.ToLower(gs(b["name"]))
	})
	cut := false
	if q = strings.ToLower(strings.TrimSpace(q)); ext != "" && q != "" {
		items, cut = fmFind(d, ext, q)
	}
	parent := filepath.Dir(d)
	if _, err := fmResolve(parent, true); err != nil {
		parent = ""
	}
	home := realPath(homeDir())
	short := []any{M{"name": "Home", "path": home}}
	for _, s := range [][2]string{{"Unduhan", "storage/downloads"}, {"Penyimpanan HP", "storage/shared"}} {
		if f := filepath.Join(home, s[1]); dirExists(f) {
			short = append(short, M{"name": s[0], "path": f})
		}
	}
	return M{"cut": cut, "path": d, "parent": parent, "items": items, "shortcuts": short, "storage": dirExists(filepath.Join(home, "storage")), "free": float64(diskFree(d))}, nil
}

func dirExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func diskFree(p string) uint64 {
	var st syscall.Statfs_t
	if syscall.Statfs(p, &st) != nil {
		return 0
	}
	return uint64(st.Bavail) * uint64(st.Bsize)
}

var fmTypes = map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".gif": "image/gif", ".webp": "image/webp", ".bmp": "image/bmp", ".svg": "image/svg+xml",
	".mp3": "audio/mpeg", ".wav": "audio/wav", ".ogg": "audio/ogg", ".m4a": "audio/mp4", ".opus": "audio/ogg", ".mp4": "video/mp4", ".webm": "video/webm", ".mkv": "video/x-matroska", ".pdf": "application/pdf"}

// fmRaw: isi file untuk preview. Teks selalu dikirim sebagai text/plain (HTML tidak pernah dijalankan).
func fmRaw(w http.ResponseWriter, r *http.Request) {
	p, err := fmResolve(r.URL.Query().Get("path"), true)
	if err != nil {
		send(w, M{"error": err.Error()}, 400)
		return
	}
	fh, err := os.Open(p)
	if err != nil {
		send(w, M{"error": "file tidak bisa dibuka"}, 404)
		return
	}
	defer fh.Close()
	st, err := fh.Stat()
	if err != nil || !st.Mode().IsRegular() {
		send(w, M{"error": "bukan file biasa"}, 400)
		return
	}
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	ct := fmTypes[strings.ToLower(filepath.Ext(p))]
	if ct != "application/pdf" { // penampil PDF bawaan browser tidak jalan di sandbox
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	}
	if ct != "" {
		h.Set("Content-Type", ct)
		http.ServeContent(w, r, "", st.ModTime(), fh) // mendukung Range untuk audio/video
		return
	}
	b, _ := io.ReadAll(io.LimitReader(fh, 200<<10))
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ { // potongan bisa membelah satu huruf
		b = b[:len(b)-1]
	}
	if !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		send(w, M{"error": "file biner, tidak ada preview"}, 415)
		return
	}
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.Write(b)
}

func filesAPI(w http.ResponseWriter, r *http.Request) bool {
	// <img> dari situs lain tidak mengirim Origin; Sec-Fetch-Site menutup celah itu.
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		send(w, M{"error": "permintaan lintas situs ditolak"}, 403)
		return true
	}
	if !LOOPBACK {
		send(w, M{"error": noLoopback}, 403)
		return true
	}
	switch p, m := r.URL.Path, r.Method; {
	case p == "/api/files" && m == "GET":
		v := r.URL.Query()
		o, err := fmList(v.Get("path"), strings.ToLower(v.Get("ext")), v.Get("q"))
		if err != nil {
			send(w, M{"error": err.Error()}, 400)
			return true
		}
		send(w, o)
	case p == "/api/files/raw" && m == "GET":
		fmRaw(w, r)
	case p == "/api/files/op" && m == "POST":
		b := jbody(r)
		t, err := fmOp(gs(b["op"]), gs(b["src"]), gs(b["dst"]), strings.TrimSpace(gs(b["name"])))
		if err != nil {
			send(w, M{"error": err.Error()}, 400)
			return true
		}
		send(w, M{"ok": true, "path": t})
	default:
		return false
	}
	return true
}
