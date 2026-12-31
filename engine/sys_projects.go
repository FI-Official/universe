// Proyek Incode (menggantikan projects.js): daftar proyek (DATA/projects.json), pohon berkas, baca/tulis/hapus berkas
// oleh PENGGUNA lewat editor, dan catatan perubahan yang diberikan ke AI pada proses berikutnya.
// Jalur selalu dihitung di dalam folder proyek.
package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"

	prj "universe-engine/internal/projects"
	chatsearch "universe-engine/internal/search"
)

const maxFile, maxTree = 1000000, 3000

var (
	pmu    sync.Mutex // satu perubahan projects.json pada satu waktu (baca-ubah-simpan)
	FORBID []string
	reName = regexp.MustCompile(`^\w[\w.-]{0,59}$`) // tanpa spasi: nama ini menjadi nama folder
	reHome = regexp.MustCompile(`^~(?:$|/)`)
)

var pMime = map[string]string{"html": "text/html", "htm": "text/html", "css": "text/css", "js": "text/javascript", "mjs": "text/javascript", "json": "application/json", "svg": "image/svg+xml", "png": "image/png", "jpg": "image/jpeg", "jpeg": "image/jpeg", "gif": "image/gif", "webp": "image/webp", "ico": "image/x-icon", "txt": "text/plain", "md": "text/plain", "woff2": "font/woff2", "woff": "font/woff", "mp3": "audio/mpeg", "wav": "audio/wav", "mp4": "video/mp4", "wasm": "application/wasm"}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}
func initProjects() {
	FORBID = []string{DATA}
	if r := realPath(DATA); r != DATA {
		FORBID = append(FORBID, r)
	}
}
func under(root, x string) bool {
	return x == root || strings.HasPrefix(x, root+string(os.PathSeparator))
}
func inData(x string) bool {
	for _, d := range FORBID {
		if under(d, x) {
			return true
		}
	}
	return false
}
func projFile() string { return filepath.Join(DATA, "projects.json") }
func loadProj() []any {
	b, err := os.ReadFile(projFile())
	if err != nil {
		if os.IsNotExist(err) {
			return []any{}
		}
		throw("projects.json rusak: %v", err)
	}
	v, err := jdec(b)
	if err != nil {
		throw("projects.json rusak: %v", err)
	}
	l := ga(v)
	if l == nil {
		l = []any{}
	}
	return l
}
func saveProj(l []any) {
	wmu.Lock()
	defer wmu.Unlock()
	f := projFile()
	must(os.WriteFile(f+".tmp", jenc(l), 0o600))
	must(os.Rename(f+".tmp", f))
}
func projGet(id string) M {
	for _, p := range loadProj() {
		if pm := gm(p); gs(pm["id"]) == id {
			return pm
		}
	}
	return nil
}
func projNeed(id string) M {
	p := projGet(id)
	if p == nil {
		panic(&E{msg: "Proyek tidak ditemukan", code: 404})
	}
	return p
}
func homeDir() string { h, _ := os.UserHomeDir(); return h }
func expand(p string) string {
	p = strings.TrimSpace(p)
	if reHome.MatchString(p) {
		p = homeDir() + p[1:]
	}
	a, _ := filepath.Abs(p)
	return a
}
func nameLess(a, b string) bool {
	la, lb := strings.ToLower(a), strings.ToLower(b)
	if la != lb {
		return la < lb
	}
	return a < b
}

func projCreate(b M) M {
	pmu.Lock()
	defer pmu.Unlock()
	name := strings.TrimSpace(gs(b["name"]))
	if !reName.MatchString(name) {
		throw("Nama proyek tidak boleh mengandung spasi (1–60 karakter: huruf, angka, titik, minus, garis bawah)")
	}
	var root string
	if d := strings.TrimSpace(gs(b["path"])); d != "" {
		root = expand(d)
	} else {
		root = filepath.Join(homeDir(), "project", name)
	}
	bad := inData(root)
	for _, d := range FORBID {
		if under(d, root) {
			bad = true
		}
	}
	if bad {
		throw("Folder proyek tidak boleh berisi atau berada di folder data Universe AI (API key); pilih folder lain")
	}
	l := loadProj()
	for _, p := range l {
		pm := gm(p)
		if strings.EqualFold(gs(pm["name"]), name) {
			throw("Sudah ada proyek bernama %s", name)
		}
		if gs(pm["path"]) == root {
			throw("Folder itu sudah dipakai proyek lain")
		}
	}
	if st, err := os.Stat(root); err == nil {
		if !st.IsDir() {
			throw("Jalur itu berkas, bukan folder")
		}
	} else {
		mode := gs(at(cfg(), "settings", "incode", "perms", "write"))
		if mode != "ask" && mode != "allow" && mode != "off" {
			mode = "ask"
		}
		if mode == "off" {
			throw("Izin Menulis dimatikan (Pengaturan > Incode), jadi folder baru tidak bisa dibuat. Pilih folder yang sudah ada.")
		}
		if mode == "ask" && !truthy(b["confirm"]) {
			panic(&E{msg: "Folder belum ada", code: 409, extra: M{"path": root}})
		}
		must(os.MkdirAll(root, 0o755))
	}
	p := M{"id": "p" + b36(now()) + rnd36(3), "name": name, "path": root, "created": now(), "changes": []any{}}
	saveProj(append(l, p))
	return p
}
func projRemove(id string) { // hanya mencabut dari daftar; berkas di disk tidak disentuh
	pmu.Lock()
	defer pmu.Unlock()
	out := []any{}
	for _, p := range loadProj() {
		if gs(gm(p)["id"]) != id {
			out = append(out, p)
		}
	}
	saveProj(out)
}

// projAbs: jalur absolut di dalam folder proyek; keluar folder atau masuk folder data Universe AI ditolak.
func projAbs(p M, rel string) string {
	root := gs(p["path"])
	if rel == "" {
		rel = "."
	}
	a := filepath.Join(root, rel)
	if filepath.IsAbs(rel) {
		a = filepath.Clean(rel)
	}
	if !under(root, a) {
		throw("Jalur di luar folder proyek")
	}
	probe := a
	if _, err := os.Stat(a); err != nil {
		probe = filepath.Dir(a)
	}
	r := realPath(probe)
	if !under(realPath(root), r) || inData(a) || inData(r) {
		throw("Jalur di luar folder proyek")
	}
	return a
}
func treeOf(p M) []prj.Node { return prj.Tree(gs(p["path"]), 8, maxTree, FORBID) }
func flatTree(t []prj.Node, pre string) []string {
	var out []string
	for _, n := range t {
		if n.Dir {
			out = append(out, pre+n.Name+"/")
			if n.Kids != nil {
				out = append(out, flatTree(*n.Kids, pre+n.Name+"/")...)
			}
		} else {
			out = append(out, pre+n.Name)
		}
	}
	return out
}
func projFlat(p M) []string          { return flatTree(treeOf(p), "") }
func mtimeMs(st os.FileInfo) float64 { return float64(st.ModTime().UnixNano()) / 1e6 }
func projRead(p M, rel string) M {
	f := projAbs(p, rel)
	st, err := os.Stat(f)
	must(err)
	if st.IsDir() {
		throw("Ini folder")
	}
	if st.Size() > maxFile {
		return M{"size": st.Size(), "tooBig": true}
	}
	b, err := os.ReadFile(f)
	must(err)
	h := b
	if len(h) > 4096 {
		h = h[:4096]
	}
	for _, c := range h {
		if c == 0 {
			return M{"size": st.Size(), "binary": true}
		}
	}
	return M{"content": string(b), "size": st.Size(), "mtime": mtimeMs(st)}
}

// projNote: catatan untuk AI: berkas apa yang diubah pengguna sejak proses terakhir.
func projNote(id, p, op string) {
	pmu.Lock()
	defer pmu.Unlock()
	l := loadProj()
	for _, x := range l {
		pm := gm(x)
		if gs(pm["id"]) != id {
			continue
		}
		prev := ""
		rest := []any{}
		for _, c := range ga(pm["changes"]) {
			if cm := gm(c); gs(cm["path"]) == p {
				prev = gs(cm["op"])
			} else {
				rest = append(rest, c)
			}
		}
		if prev == "dibuat" && op == "dihapus" { // dibuat lalu dihapus: AI tidak perlu tahu
			pm["changes"] = rest
			saveProj(l)
			return
		}
		nop := op
		if prev == "dibuat" && op == "diubah" {
			nop = "dibuat"
		} else if prev == "dihapus" && op == "dibuat" {
			nop = "diubah"
		}
		rest = append(rest, M{"path": p, "op": nop})
		if len(rest) > 200 {
			rest = rest[len(rest)-200:]
		}
		pm["changes"] = rest
		saveProj(l)
		return
	}
}
func relOf(root, f string) string { r, _ := filepath.Rel(root, f); return r }
func projWrite(p M, rel string, content any) M {
	c, ok := content.(string)
	if !ok {
		throw("Isi berkas harus teks")
	}
	f := projAbs(p, rel)
	if f == gs(p["path"]) {
		throw("Jalur kosong")
	}
	had := false
	if st, err := os.Stat(f); err == nil {
		if st.IsDir() {
			throw("Ini folder")
		}
		had = true
	}
	must(os.MkdirAll(filepath.Dir(f), 0o755))
	must(os.WriteFile(f, []byte(c), 0o644))
	op := "dibuat"
	if had {
		op = "diubah"
	}
	projNote(gs(p["id"]), relOf(gs(p["path"]), f), op)
	st, _ := os.Stat(f)
	return M{"mtime": mtimeMs(st)}
}
func projMkdir(p M, rel string) {
	f := projAbs(p, rel)
	if f == gs(p["path"]) {
		throw("Jalur kosong")
	}
	must(os.MkdirAll(f, 0o755))
	projNote(gs(p["id"]), relOf(gs(p["path"]), f)+"/", "dibuat")
}
func projDel(p M, rel string) {
	f := projAbs(p, rel)
	if f == gs(p["path"]) {
		throw("Folder proyek tidak bisa dihapus dari sini")
	}
	suffix := ""
	if st, err := os.Stat(f); err == nil && st.IsDir() {
		suffix = "/"
	}
	os.RemoveAll(f)
	projNote(gs(p["id"]), relOf(gs(p["path"]), f)+suffix, "dihapus")
}

// memory khusus proyek: catatan sendiri + apakah memory umum ikut dipakai ('all') atau tidak ('project')
func projSetMemory(id string, b M) any {
	pmu.Lock()
	defer pmu.Unlock()
	l := loadProj()
	for _, x := range l {
		pm := gm(x)
		if gs(pm["id"]) != id {
			continue
		}
		items := []any{}
		for _, iv := range ga(b["items"]) {
			i := gm(iv)
			t, ok := i["text"].(string)
			if !ok || strings.TrimSpace(t) == "" {
				continue
			}
			iid := gs(i["id"])
			if iid == "" {
				iid = rnd36(7)
			}
			ts := i["ts"]
			if f := nf(ts); f == 0 || f != f {
				ts = now()
			}
			items = append(items, M{"id": clipS(iid, 30), "text": clipS(strings.TrimSpace(t), 300), "ts": ts})
		}
		if len(items) > 200 {
			items = items[len(items)-200:]
		}
		scope := "project"
		if b["scope"] == "all" {
			scope = "all"
		}
		pm["memory"] = M{"scope": scope, "items": items}
		saveProj(l)
		return pm["memory"]
	}
	return nil
}

// instruksi khusus dari pemilik proyek: ikut di prompt agen setiap giliran
func projSetInstructions(id string, b M) M {
	pmu.Lock()
	defer pmu.Unlock()
	l := loadProj()
	for _, x := range l {
		pm := gm(x)
		if gs(pm["id"]) != id {
			continue
		}
		t := ""
		if b["text"] != nil {
			t = clipS(strings.TrimSpace(gs(b["text"])), 4000)
		}
		if t == "" {
			delete(pm, "instructions")
		} else {
			pm["instructions"] = t
		}
		saveProj(l)
		return M{"text": t}
	}
	return M{"text": ""}
}

// takeChanges: dipakai AI sekali: setelah dibaca, catatan dikosongkan.
func projTakeChanges(id string) []M {
	pmu.Lock()
	defer pmu.Unlock()
	l := loadProj()
	for _, x := range l {
		pm := gm(x)
		if gs(pm["id"]) != id {
			continue
		}
		c := ga(pm["changes"])
		if len(c) == 0 {
			return nil
		}
		out := []M{}
		for _, v := range c {
			out = append(out, gm(v))
		}
		pm["changes"] = []any{}
		saveProj(l)
		return out
	}
	return nil
}

// projPreview: menyajikan berkas proyek untuk iframe pratinjau; sandbox CSP = origin terpisah, JS proyek tidak bisa memanggil API Universe AI.
func projPreview(w http.ResponseWriter, id, rel string) {
	txt := func(code int, s string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(code)
		w.Write([]byte(s))
	}
	if err := try(func() {
		p := projNeed(id)
		if rel == "" {
			rel = "index.html"
		}
		f := projAbs(p, rel)
		if st, err := os.Stat(f); err == nil && st.IsDir() {
			f = projAbs(p, filepath.Join(rel, "index.html"))
		}
		st, err := os.Stat(f)
		if err != nil || !st.Mode().IsRegular() {
			txt(404, "Belum ada "+rel+" di proyek ini.\nBuat index.html (atau minta AI membuatnya), lalu muat ulang pratinjau.")
			return
		}
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(f), "."))
		typ := pMime[ext]
		if typ == "" {
			typ = "application/octet-stream"
		}
		if regexp.MustCompile(`^(text|application/(json|javascript))`).MatchString(typ) || ext == "svg" {
			typ += "; charset=utf-8"
		}
		b, err := os.ReadFile(f)
		must(err)
		h := w.Header()
		h.Set("Content-Type", typ)
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "sandbox allow-scripts allow-forms allow-modals allow-popups")
		w.Write(b)
	}); err != nil {
		code := 400
		if e, ok := err.(*E); ok && e.code == 404 {
			code = 404
		}
		txt(code, err.Error())
	}
}

var (
	rePrev = regexp.MustCompile(`^/api/code/preview/([\w-]{1,64})/(.*)$`)
	reProj = regexp.MustCompile(`^/api/code/projects(?:/([\w-]{1,64})(?:/(tree|file|mkdir|memory|instructions))?)?$`)
)

// projRoute: false bila bukan rute proyek.
func projRoute(w http.ResponseWriter, r *http.Request) bool {
	if r.Method == "GET" {
		if pv := rePrev.FindStringSubmatch(r.URL.Path); pv != nil {
			projPreview(w, pv[1], pv[2])
			return true
		}
	}
	m := r.Method
	x := reProj.FindStringSubmatch(r.URL.Path)
	if x == nil {
		return false
	}
	err := try(func() {
		if x[1] == "" {
			if m == "GET" {
				out := []any{}
				for _, pv := range loadProj() {
					pm := cloneM(gm(pv))
					ch := ga(pm["changes"])
					delete(pm, "changes")
					if !truthy(pm["memory"]) {
						pm["memory"] = M{"scope": "project", "items": []any{}}
					}
					pm["pending"] = len(ch)
					out = append(out, pm)
				}
				send(w, out)
				return
			}
			if m == "POST" {
				send(w, projCreate(jbody(r)))
				return
			}
		} else if x[2] == "" {
			if m == "DELETE" {
				projNeed(x[1])
				projRemove(x[1])
				send(w, M{"ok": true})
				return
			}
		} else {
			p := projNeed(x[1])
			rel := r.URL.Query().Get("path")
			switch {
			case x[2] == "tree" && m == "GET":
				send(w, M{"tree": treeOf(p)})
				return
			case x[2] == "file" && m == "GET":
				send(w, projRead(p, rel))
				return
			case x[2] == "file" && m == "PUT":
				b := jbody(r)
				send(w, projWrite(p, gs(b["path"]), b["content"]))
				return
			case x[2] == "file" && m == "DELETE":
				projDel(p, rel)
				send(w, M{"ok": true})
				return
			case x[2] == "memory" && m == "PUT":
				send(w, projSetMemory(gs(p["id"]), jbody(r)))
				return
			case x[2] == "instructions" && m == "PUT":
				send(w, projSetInstructions(gs(p["id"]), jbody(r)))
				return
			case x[2] == "mkdir" && m == "POST":
				projMkdir(p, gs(jbody(r)["path"]))
				send(w, M{"ok": true})
				return
			}
		}
		send(w, M{"error": "Endpoint tidak ada"}, 404)
	})
	if err != nil {
		code := 400
		out := M{"error": err.Error()}
		if e, ok := err.(*E); ok {
			for k, v := range e.extra {
				out[k] = v
			}
			if e.code == 404 {
				code = 404
			} else if e.code == 409 {
				code = 409
				out["needConfirm"] = true
			}
		}
		send(w, out, code)
	}
	return true
}

// searchChats: id chat yang judul/isinya memuat q (pembaca paralel dan terbatas di internal/search).
func searchChats(dir, q string) []string { return chatsearch.Search(dir, q) }

var _ = strconv.Itoa
