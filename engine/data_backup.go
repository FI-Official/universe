// Cadangan: satu zip berisi data pengguna dan folder proyek Incode, langsung dialirkan ke unduhan (tanpa berkas sementara).
package main

import (
	"archive/zip"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type bakFile struct {
	abs, name string
	info      fs.FileInfo
}

// Yang tidak ikut cadangan: program unduhan (data/runtime) dan paket di dalam proyek (node_modules, venv Python, cache).
func isPackageDir(p string) bool {
	if n := filepath.Base(p); n == "node_modules" || n == "__pycache__" {
		return true
	}
	_, err := os.Stat(filepath.Join(p, "pyvenv.cfg"))
	return err == nil
}

// backupFiles: data pengguna dan folder proyek. Tautan dilewati.
func backupFiles() (list []bakFile, skipped []string) {
	add := func(root, prefix string, skip func(string) bool) {
		root = realPath(root)
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if p != root || !os.IsNotExist(err) {
					skipped = append(skipped, err.Error())
				}
				return nil
			}
			if d.IsDir() {
				if p != root && skip != nil && skip(p) {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() {
				return nil
			}
			fi, err := d.Info()
			if err != nil {
				skipped = append(skipped, err.Error())
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			list = append(list, bakFile{p, path.Join(prefix, filepath.ToSlash(rel)), fi})
			return nil
		})
	}
	for _, it := range dataItems {
		if it != "runtime" {
			add(filepath.Join(DATA, it), "data/"+it, nil)
		}
	}
	for _, p := range loadProj() {
		add(gs(gm(p)["path"]), "project/"+gs(gm(p)["name"]), isPackageDir)
	}
	return
}

var bakStored = []string{".gguf", ".onnx", ".cact", ".zip", ".gz", ".bz2", ".png", ".jpg", ".jpeg", ".webp", ".mp3", ".mp4"}

func backupNote(skipped []string) string {
	s := "Cadangan Universe AI " + APPVER + ", " + time.Now().Format(time.RFC3339) + "\nBERISI API KEY: jangan dibagikan.\n\n" +
		"Memulihkan: Pengaturan > Data > Pulihkan data, lalu pilih file zip ini.\nProgram unduhan (runtime dan paket) diunduh lagi dari Pengaturan.\n\nLokasi asli proyek:\n"
	for _, p := range loadProj() {
		s += fmt.Sprintf("  %s: %s\n", gs(gm(p)["name"]), gs(gm(p)["path"]))
	}
	if len(skipped) > 0 {
		s += "\nTIDAK ikut tercadang (tidak bisa dibaca):\n  " + strings.Join(skipped, "\n  ") + "\n"
	}
	return s
}

// thisPhone: permintaan dari HP ini sendiri, bukan dari jaringan atau situs lain.
func thisPhone(r *http.Request) bool {
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback() && reHost.MatchString(r.Host) && r.Header.Get("Sec-Fetch-Site") != "cross-site"
}

// backupAPI: GET /api/backup (zip) dan ?info=1 (jumlah dan ukuran). Zip memuat API key mentah, jadi hanya untuk HP ini sendiri.
func backupAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/backup" || r.Method != "GET" {
		return false
	}
	if !thisPhone(r) {
		send(w, M{"error": "Cadangan berisi API key, jadi hanya bisa diunduh di HP yang menjalankan Universe AI (http://localhost)."}, 403)
		return true
	}
	files, skipped := backupFiles()
	if r.URL.Query().Get("info") == "1" {
		var total int64
		for _, f := range files {
			total += f.info.Size()
		}
		send(w, M{"files": len(files), "size": total})
		return true
	}
	h := w.Header()
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Disposition", `attachment; filename="universe-backup-`+time.Now().Format("20060102-150405")+`.zip"`)
	h.Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	// Gagal di tengah jalan harus terlihat gagal di browser, bukan menjadi zip terpotong yang tampak utuh.
	abort := func(err error) {
		if err != nil {
			dlog("backup", M{"err": err.Error()})
			panic(http.ErrAbortHandler)
		}
	}
	for _, f := range files {
		src, err := os.Open(f.abs)
		if err != nil {
			skipped = append(skipped, err.Error())
			continue
		}
		hd, err := zip.FileInfoHeader(f.info)
		abort(err)
		hd.Name, hd.Method = f.name, zip.Deflate
		if slices.Contains(bakStored, strings.ToLower(path.Ext(f.name))) { // sudah padat: simpan apa adanya, hemat CPU
			hd.Method = zip.Store
		}
		out, err := zw.CreateHeader(hd)
		if err == nil {
			_, err = io.Copy(out, src)
		}
		src.Close()
		abort(err)
	}
	out, err := zw.Create("BACA-SAYA.txt")
	if err == nil {
		_, err = io.WriteString(out, backupNote(skipped))
	}
	abort(err)
	abort(zw.Close())
	return true
}
