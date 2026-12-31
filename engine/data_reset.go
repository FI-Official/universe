// Setel ulang ke bawaan pabrik. Data dihapus oleh proses BARU saat mulai (lewat penanda data/.reset), jadi tidak ada
// pekerjaan lama yang sempat menulis ulang API key. Bila terputus di tengah, dilanjutkan saat Universe AI dijalankan lagi.
package main

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

var resetting atomic.Bool

const resetMark = ".reset"

// Semua yang ditulis Universe AI di folder data.
var dataItems = []string{"config.json", "index.json", "chats", "dev", "models", "runtime", "voice", "voice.json", "local.json", "projects.json", "limits.json", "usage.jsonl", "tts", "shots"}

// Paket yang dipasang tombol Unduh di Universe AI. chromium harus sebelum x11-repo.
var resetPkgList = []string{"llama-cpp", "chromium", "x11-repo", "nodejs-lts"}

// resetPackages: paket unduhan yang terpasang dan aman dicopot (tanpa menyeret inti Termux atau Go), plus yang ikut terhapus.
func resetPackages() (names []string, all []any) {
	names, all = []string{}, []any{}
	if _, err := exec.LookPath("pkg"); err != nil { // hanya di Termux: jangan pernah menyentuh paket sistem lain
		return
	}
	db := pkgDB()
	for _, n := range resetPkgList {
		if _, ok := db[n]; !ok {
			continue
		}
		plan, err := pkgPlan(n)
		if err != nil || plan["label"] == "locked" || slices.Contains(ga(plan["also"]), any("golang")) {
			continue
		}
		names = append(names, n)
		for _, x := range append([]any{n}, ga(plan["also"])...) {
			if !slices.Contains(all, x) {
				all = append(all, x)
			}
		}
	}
	return
}

// safeProj: hanya folder di dalam ~/project (tempat bawaan Incode) yang boleh dihapus, dan tidak pernah Universe AI sendiri.
func safeProj(p string) bool {
	if homeDir() == "" || p == "" {
		return false
	}
	base := realPath(filepath.Join(homeDir(), "project"))
	r := realPath(filepath.Clean(p))
	if r == base || !under(base, r) {
		return false
	}
	for _, keep := range []string{realPath(ROOT), realPath(DATA)} {
		if under(r, keep) || under(keep, r) {
			return false
		}
	}
	return true
}

func resetProjects() []any {
	out := []any{}
	for _, p := range loadProj() {
		if d := gs(gm(p)["path"]); safeProj(d) {
			if _, err := os.Stat(d); err == nil {
				out = append(out, d)
			}
		}
	}
	return out
}

// applyReset dipanggil sebelum data dimuat.
func applyReset() {
	mark := filepath.Join(DATA, resetMark)
	b, err := os.ReadFile(mark)
	if err != nil {
		return
	}
	rm := func(p string) {
		if err := os.RemoveAll(p); err != nil {
			fmt.Fprintln(os.Stderr, "Reset: tidak bisa menghapus", p+":", err)
		}
	}
	v, _ := jdec(b)
	for _, p := range ga(gm(v)["projects"]) {
		if safeProj(gs(p)) {
			rm(gs(p))
		}
	}
	names := []string{}
	if DATA == filepath.Join(ROOT, "data") { // folder milik Universe AI sendiri: kosongkan seluruhnya
		es, _ := os.ReadDir(DATA)
		for _, e := range es {
			if e.Name() != resetMark {
				names = append(names, e.Name())
			}
		}
	} else { // DATA_DIR pilihan pengguna bisa berisi berkas lain: hanya milik Universe AI
		for _, n := range append([]string{restoreStage, restoreOld, restoreMark}, dataItems...) {
			names = append(names, n, n+".tmp")
		}
	}
	for _, n := range names {
		rm(filepath.Join(DATA, n))
	}
	os.Remove(mark)
	fmt.Println("Universe AI sudah disetel ulang ke bawaan.")
}

// restartSelf: proses anak dimatikan, lalu binary dijalankan ulang di port yang sama.
func restartSelf() {
	time.Sleep(400 * time.Millisecond) // beri waktu jawaban terkirim
	killAll()
	lmStopAll()
	liveStop()
	exe := filepath.Join(ROOT, "engine", "universe-engine")
	if _, err := os.Stat(exe); err != nil {
		exe, _ = os.Executable()
	}
	os.Setenv("PORT", strconv.Itoa(PORT))
	err := syscall.Exec(exe, os.Args, os.Environ())
	fmt.Fprintln(os.Stderr, "Gagal memulai ulang:", err, "- jalankan lagi: sh start.sh")
	os.Exit(1)
}

// GET /api/reset: apa yang akan dihapus. POST {confirm:"RESET", packages, projects}: jalankan.
func resetAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.URL.Path != "/api/reset" {
		return false
	}
	if r.Method == "GET" {
		_, all := resetPackages()
		send(w, M{"packages": all, "projects": resetProjects()})
		return true
	}
	if r.Method != "POST" {
		return false
	}
	b := jbody(r)
	if strings.TrimSpace(gs(b["confirm"])) != "RESET" {
		throw("Ketik RESET untuk melanjutkan")
	}
	lmInst.Lock()
	busy := lmInst.running
	lmInst.Unlock()
	if busy {
		throw("unduhan paket masih berjalan. Tunggu selesai dulu")
	}
	if !resetting.CompareAndSwap(false, true) {
		throw("Reset sedang berjalan")
	}
	done := false
	defer func() {
		if !done {
			resetting.Store(false)
		}
	}()
	removed, failed := []any{}, []any{}
	if truthy(b["packages"]) {
		names, _ := resetPackages()
		for _, n := range names {
			if _, err := pkgRemove(n, n); err != nil {
				failed = append(failed, n)
			} else {
				removed = append(removed, n)
			}
		}
		if len(names) > 0 {
			runCmd("apt-get", []string{"clean"}, time.Minute) // arsip unduhan ikut dibuang
		}
	}
	plan := M{"projects": []any{}}
	if truthy(b["projects"]) {
		plan["projects"] = resetProjects()
	}
	must(os.WriteFile(filepath.Join(DATA, resetMark), jenc(plan), 0o600))
	done = true
	send(w, M{"ok": true, "removed": removed, "failed": failed})
	go restartSelf()
	return true
}
