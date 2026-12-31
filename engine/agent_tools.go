package main

import (
	"context"
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- konteks dan alat ----------
type lent struct {
	name, target string
	ok, denied   bool
	exit         *int
	out          string
}
type chg struct {
	path, kind, text, old, new string
	lines                      int
}
type seenRead struct {
	mt    float64
	n     int
	whole bool
}
type visRes struct{ text, model string }
type xctx struct {
	j        *job
	cwd      string
	n        int
	ledger   []lent
	halt     bool
	fixOk    int
	cf       map[string]int
	extra    M
	live     func(string)
	reads    map[string]*seenRead
	changes  []chg
	editFail map[string]int
	request  string
	vision   func(prompt string, files []any, system string) visRes
}

func (x *xctx) ctx() context.Context { return x.j.ctx }

// atPath: jalur absolut; folder data Universe AI (berisi API key) tidak pernah boleh disentuh.
func (x *xctx) atPath(p string) string {
	if p == "" {
		throw("Parameter path kosong")
	}
	if reHome.MatchString(p) {
		p = homeDir() + p[1:]
	}
	abs := p
	if !filepath.IsAbs(p) {
		abs = filepath.Join(x.cwd, p)
	}
	abs = filepath.Clean(abs)
	var r string
	if _, err := os.Stat(abs); err == nil {
		r = realPath(abs)
	} else {
		r = filepath.Join(realPath(filepath.Dir(abs)), filepath.Base(abs))
	}
	if inData(abs) || inData(r) {
		throw("DITOLAK: folder data Universe AI berisi API key dan tidak boleh diakses AI")
	}
	return abs
}

var INFO_CMD = INFO_SH

// Gambaran nyata perangkat ini (Android, arsitektur, alat terpasang), supaya AI tidak menebak dan tidak perlu memanggil system_info dulu.
var (
	envMu sync.Mutex
	envC  struct {
		at   time.Time
		text string
	}
)

func envInfo(cwd string) string {
	envMu.Lock()
	defer envMu.Unlock()
	if time.Since(envC.at) < 300*time.Second && envC.text != "" {
		return envC.text
	}
	r := shSimple("sh", []string{"-c", ENV_SH}, cwd, nil, 10*time.Second)
	t := strings.TrimSpace(r.out)
	if t == "" {
		t = fmt.Sprintf("OS %s (%s)", "Linux", runtimeArch())
	}
	envC.at, envC.text = time.Now(), "This device right now:\n"+t
	return envC.text
}

func cmdOf(c tcall) string {
	b := c.body
	if b == "" {
		b = c.attrs["command"]
	}
	return strings.TrimSpace(b)
}
func firstS(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}
func (x *xctx) tool(c tcall) string {
	switch c.name {
	case "list_dir":
		d := x.atPath(firstS(c.attrs["path"], "."))
		es, err := os.ReadDir(d)
		mustFile(err, firstS(c.attrs["path"], "."))
		sort.SliceStable(es, func(i, j int) bool {
			if es[i].IsDir() != es[j].IsDir() {
				return es[i].IsDir()
			}
			return nameLess(es[i].Name(), es[j].Name())
		})
		names := []string{}
		for i, e := range es {
			if i >= 300 {
				break
			}
			n := e.Name()
			if e.IsDir() {
				n += "/"
			} else if e.Type()&os.ModeSymlink != 0 {
				if st, err := os.Stat(filepath.Join(d, e.Name())); err == nil && st.IsDir() {
					n += "/"
				}
			}
			names = append(names, n)
		}
		s := strings.Join(names, "\n")
		if len(es) > 300 {
			s += fmt.Sprintf("\n… dan %d lagi", len(es)-300)
		}
		if s == "" {
			return "(folder kosong)"
		}
		return s
	case "read_file":
		f := x.atPath(c.attrs["path"])
		st, err := os.Stat(f)
		mustFile(err, c.attrs["path"])
		if st.IsDir() {
			throw("Ini folder, pakai list_dir")
		}
		whole := !truthy(c.attrs["start"]) && !truthy(c.attrs["end"])
		mt := mtimeMs(st)
		if x.reads == nil {
			x.reads = map[string]*seenRead{}
		}
		seen := x.reads[f]
		if seen != nil && seen.mt == mt && seen.whole { // satu berkas yang sudah dibaca utuh dan tidak berubah: arahkan ke langkah berikutnya (setelah 3 kali, tampilkan saja)
			seen.n++
			if seen.n <= 3 {
				return "Berkas ini sudah kamu baca dan tidak berubah sejak itu. Isinya ada di pesan sebelumnya: pakai itu dan lanjut ke langkah berikutnya (ubah atau tulis), jangan baca lagi."
			}
		}
		if seen == nil || seen.mt != mt || (whole && !seen.whole) {
			x.reads[f] = &seenRead{mt: mt, whole: whole}
		}
		fh, err := os.Open(f)
		must(err)
		defer fh.Close()
		size := st.Size()
		if size > 400000 {
			size = 400000
		}
		buf := make([]byte, size)
		n, _ := fh.Read(buf)
		buf = buf[:n]
		h := buf
		if len(h) > 4096 {
			h = h[:4096]
		}
		for _, ch := range h {
			if ch == 0 {
				throw("Berkas biner")
			}
		}
		t := string(buf)
		if !whole {
			lines := strings.Split(t, "\n")
			s := int(nf(c.attrs["start"]))
			if s < 1 {
				s = 1
			}
			e := len(lines)
			if ev := nf(c.attrs["end"]); ev > 0 && int(ev) < e {
				e = int(ev)
			}
			if s-1 > len(lines) {
				s = len(lines) + 1
			}
			if e < s-1 {
				e = s - 1
			}
			t = strings.Join(lines[s-1:e], "\n")
		}
		if t == "" {
			t = "(berkas kosong)"
		}
		if st.Size() > int64(len(buf)) {
			t += fmt.Sprintf("\n… [berkas %d byte, hanya %d byte pertama]", st.Size(), len(buf))
		}
		return t
	case "search":
		if c.attrs["pattern"] == "" {
			throw("Parameter pattern kosong")
		}
		d := x.atPath(firstS(c.attrs["path"], "."))
		args := []string{"-rIn", "--exclude-dir=node_modules", "--exclude-dir=.git"}
		for _, fb := range FORBID {
			if strings.HasPrefix(fb, d+string(os.PathSeparator)) {
				args = append(args, "--exclude-dir="+filepath.Base(DATA)) // jangan merayap masuk ke folder data
				break
			}
		}
		args = append(args, "-m", "50", "-e", c.attrs["pattern"], d)
		r := shSimple("grep", args, x.cwd, x.ctx(), 30*time.Second)
		if r.code != nil && *r.code == 1 && strings.TrimSpace(r.out) == "" {
			return "(tidak ada hasil)"
		}
		l := strings.Split(r.out, "\n")
		if len(l) > 200 {
			l = l[:200]
		}
		return strings.Join(l, "\n")
	case "view_page": // melihat halaman: pemeriksaan struktur + tangkapan layar yang dinilai model Vision
		f := x.atPath(firstS(c.attrs["path"], "index.html"))
		if st, err := os.Stat(f); err != nil || st.IsDir() || !regexp.MustCompile(`(?i)\.html?$`).MatchString(f) {
			throw("Berkas HTML tidak ada: %s", firstS(c.attrs["path"], "index.html"))
		}
		rep := shotInspect(f)
		q := firstS(c.attrs["question"], strings.TrimSpace(c.body), "Apakah tampilan sudah benar dan sesuai permintaan pengguna?")
		tag := x.j.id
		if tag == "" {
			tag = b36(now()) + strconv.Itoa(x.n)
		}
		ss, hasBrowser := shotShots(f, filepath.Join(DATA, "shots"), tag)
		if !hasBrowser {
			return rep + "\n\nTangkapan layar: tidak bisa, browser headless belum terpasang. Di Termux: pkg install x11-repo, lalu pkg install chromium. Evaluasi ini hanya struktural; jangan mengaku sudah \"melihat\" tampilannya."
		}
		if len(ss) == 0 {
			return rep + "\n\nTangkapan layar gagal (browser headless tidak menghasilkan gambar). Evaluasi hanya struktural."
		}
		urls := []any{}
		labels := []string{}
		for _, s := range ss {
			urls = append(urls, "/api/shot/"+s.name)
			labels = append(labels, s.label)
		}
		x.extra = M{"shots": urls}
		if x.vision == nil {
			return rep + "\n\nTangkapan layar tersimpan, tetapi belum ada model Vision di Pengaturan > Incode > Vision (Pembaca), jadi tampilannya belum dinilai."
		}
		files := []any{}
		for _, s := range ss {
			b, _ := os.ReadFile(s.file)
			files = append(files, M{"name": s.name, "mime": "image/png", "data": base64Std(b)})
		}
		jl := strings.Join(labels, " dan ")
		var r visRes
		if err := try(func() {
			r = x.vision(fmt.Sprintf("The coding agent built or changed a web page. User's request:\n%s\n\nThe images are screenshots of the page: %s (in this order).\nCheck: %s\nEvaluate honestly. List concrete visual problems (cut-off or overlapping elements, unreadable contrast, empty or oversized areas, broken layout on a phone, missing images or text, things that do not match the request) and what looks correct. Be specific about where. Max 250 words.", x.request, strings.Join(labels, " and "), q), files, "You are the eyes of a coding agent: you judge screenshots of web pages. Be factual and specific; never claim to see something that is not in the image.")
		}); err != nil {
			return fmt.Sprintf("%s\n\nTangkapan layar tersimpan, tetapi model Vision gagal menilainya (%s).", rep, err.Error())
		}
		return fmt.Sprintf("%s\n\nPenilaian Vision (%s) atas tangkapan layar %s:\n%s", rep, r.model, jl, r.text)
	case "web_search":
		q := firstS(c.attrs["query"], c.attrs["pattern"], strings.TrimSpace(c.body))
		return webFmt(q, webRun(x.ctx(), gm(cfg()["search"]), q))
	case "web_fetch":
		return webPage(x.ctx(), firstS(c.attrs["url"], strings.TrimSpace(c.body)), 0)
	case "system_info":
		return shSimple("sh", []string{"-c", INFO_CMD}, x.cwd, x.ctx(), 60*time.Second).out
	case "write_file":
		f := x.atPath(c.attrs["path"])
		_, e := os.Stat(f)
		had := e == nil
		t := reFileHdr.ReplaceAllString(unfence(trimNl(c.body)), "") // model menyalin label contoh dari prompt ke baris pertama berkas
		must(os.MkdirAll(filepath.Dir(f), 0o755))
		w := t
		if !strings.HasSuffix(t, "\n") {
			w = t + "\n"
		}
		must(os.WriteFile(f, []byte(w), 0o644))
		kind, verb := "baru", "Membuat"
		if had {
			kind, verb = "timpa", "Menimpa"
		}
		x.changes = append(x.changes, chg{path: f, kind: kind, lines: len(strings.Split(t, "\n")), text: clip(t, 2500)})
		return fmt.Sprintf("%s %s (%d byte)", verb, f, len(t))
	case "edit_file":
		f := x.atPath(c.attrs["path"])
		o, n, ok := editOf(c)
		if !ok {
			throw("Format salah: butuh <old>…</old><new>…</new> di dalam blok (atau atribut old dan new). Untuk menulis ulang seluruh berkas pakai write_file.")
		}
		if _, err := os.Stat(f); err != nil {
			throw("Berkas tidak ada; untuk berkas baru pakai write_file")
		}
		sb, err := os.ReadFile(f)
		mustFile(err, c.attrs["path"])
		src := string(sb)
		r := locate(src, trimNl(o), trimNl(n))
		if x.editFail == nil {
			x.editFail = map[string]int{}
		}
		bad := func(msg string) { // gagal berulang: tunjukkan isi berkas dan arahkan ke write_file
			x.editFail[f]++
			k := x.editFail[f]
			L := strings.Split(src, "\n")
			sfx := ""
			if len(L) > 120 {
				sfx = ", 120 baris pertama"
			}
			lim := L
			if len(lim) > 120 {
				lim = lim[:120]
			}
			rows := make([]string, len(lim))
			for i, l := range lim {
				rows[i] = fmt.Sprintf("%d| %s", i+1, l)
			}
			body := clipS(strings.Join(rows, "\n"), 6000)
			add := ""
			if k >= 2 {
				add = fmt.Sprintf("\n\nGagal %d kali pada berkas ini. Jangan edit lagi per bagian: tulis ulang seluruh berkas dengan write_file (isi lengkap, sudah termasuk perubahanmu).", k)
			}
			throw("%s%s\n\nIsi berkas sekarang (%d baris%s):\n%s", msg, add, len(L), sfx, body)
		}
		if r.n == 0 {
			h := r.hint
			if h == "" {
				h = "Teks <old> kosong"
			}
			bad(h)
		}
		if r.n > 1 {
			bad(fmt.Sprintf("Teks <old> muncul %d kali; tambahkan konteks supaya unik", r.n))
		}
		must(os.WriteFile(f, []byte(src[:r.from]+r.to+src[r.end:]), 0o644))
		x.editFail[f] = 0
		x.changes = append(x.changes, chg{path: f, kind: "edit", old: clip(trimNl(o), 1200), new: clip(trimNl(n), 1200)})
		s := "Mengubah " + f
		if r.loose {
			s += " (cocok setelah mengabaikan beda spasi/indentasi; baca hasilnya untuk memastikan)"
		}
		return s
	case "run_command":
		cmd := cmdOf(c)
		if cmd == "" {
			throw("Perintah kosong. Tulis perintahnya di dalam blok: <tool name=\"run_command\">perintah</tool>")
		}
		for _, d := range FORBID {
			if strings.Contains(cmd, d) {
				throw("DITOLAK: perintah menyentuh folder data Universe AI (berisi API key)")
			}
		}
		if strings.Contains(cmd, ":"+strconv.Itoa(PORT)+"/api/") { // /api/backup memuat API key, /api/reset menghapus semuanya
			throw("DITOLAK: perintah tidak boleh memanggil API Universe AI")
		}
		pk := installOf(cmd) != ""
		sec := nf(c.attrs["timeout"])
		if sec == 0 || math.IsNaN(sec) {
			sec = 120
			if pk {
				sec = 600
			}
		}
		sec = math.Min(math.Max(sec, 1), 600)
		var lastAt time.Time
		live := func(o string) { // keluaran sementara tampil di kartu selama perintah berjalan
			if time.Since(lastAt) > 1500*time.Millisecond {
				lastAt = time.Now()
				if x.live != nil {
					x.live(lastN(o, 1500))
				}
			}
		}
		idle := 45
		if pk {
			idle = 180
		}
		r := sh("sh", []string{"-c", autoYes(selfSafe(cmd))}, x.cwd, x.ctx(), time.Duration(sec*float64(time.Second)), shOpt{idle: idle, server: true, live: live})
		note := ""
		if r.bg {
			note = fmt.Sprintf("\n[Server/proses masih berjalan di latar belakang (pid %d). Biarkan; periksa dengan curl. Hentikan dengan: kill -- -%d]", r.pid, r.pid)
		} else if r.why != "" {
			note = fmt.Sprintf("\n[Proses dimatikan: %s. Untuk server atau proses tanpa akhir, jalankan di latar: nohup PERINTAH > .run.log 2>&1 & lalu periksa dengan curl atau cat .run.log. Untuk proses yang memang lama, beri timeout lebih besar.]", r.why)
		}
		code := "-"
		if r.code != nil {
			code = strconv.Itoa(*r.code)
		}
		w := ""
		if r.why != "" {
			w = " (" + r.why + ")"
		}
		return fmt.Sprintf("exit %s%s\n%s%s", code, w, r.out, note)
	}
	throw("alat \"%s\" tidak ada", c.name)
	return ""
}

func base64Std(b []byte) string { return b64.EncodeToString(b) }

func viewOf(c tcall) M {
	v := M{}
	if s, ok := c.attrs["path"]; ok {
		v["path"] = s
	}
	if s := firstS(c.attrs["pattern"], c.attrs["query"]); s != "" {
		v["pattern"] = s
	}
	if s, ok := c.attrs["url"]; ok {
		v["url"] = s
	}
	if c.name == "run_command" {
		cmd := cmdOf(c)
		v["command"] = cmd
		if p := installOf(cmd); p != "" {
			v["pkg"] = p
		}
	}
	if c.name == "write_file" {
		v["content"] = clip(unfence(trimNl(c.body)), 4000)
	}
	if c.name == "edit_file" {
		var s string
		if o, n, ok := editOf(c); ok {
			s = "--- lama\n" + trimEdgeNl(o) + "\n+++ baru\n" + trimEdgeNl(n)
		} else {
			s = strings.TrimSpace(c.body)
		}
		v["edit"] = clip(s, 4000)
	}
	return v
}

// ask: menunggu jawaban pengguna (tombol Izinkan/Tolak). Tidak dijawab 30 menit, atau proses dihentikan = ditolak.
func (x *xctx) ask(id string) bool {
	ch := make(chan bool, 1)
	j := x.j
	j.mu.Lock()
	j.asks[id] = func(v bool) {
		select {
		case ch <- v:
		default:
		}
	}
	j.mu.Unlock()
	defer func() { j.mu.Lock(); delete(j.asks, id); j.mu.Unlock() }()
	t := time.NewTimer(30 * time.Minute)
	defer t.Stop()
	select {
	case v := <-ch:
		return v
	case <-j.ctx.Done():
		return false
	case <-t.C:
		return false
	}
}

// fixAsk: perintah gagal: tanya pengguna dulu sebelum AI memperbaiki (kecuali mode terminal "izinkan" = otonom). Satu izin berlaku untuk 3 kegagalan berikutnya.
func (x *xctx) fixAsk(c tcall, out string) string {
	if x.fixOk > 0 {
		x.fixOk--
		return "\n\n[Command failed. Fixing is already approved: diagnose, fix with tools, run it again.]"
	}
	x.n++
	id := "t" + strconv.Itoa(x.n)
	o := strings.TrimSpace(regexp.MustCompile(`^exit [^\n]*\n`).ReplaceAllString(out, ""))
	if o == "" {
		o = "(tanpa keluaran)"
	}
	x.j.emit("tool", M{"id": id, "name": "fix", "args": M{"command": cmdOf(c)}, "status": "ask", "out": clip(o, 1500)})
	yes := x.ask(id)
	st, lb := "denied", "ditolak"
	if yes {
		st, lb = "ok", "diizinkan"
	}
	x.j.emit("tool", M{"id": id, "name": "fix", "status": st, "label": lb})
	if yes {
		x.fixOk = 2
		return "\n\n[The user APPROVED fixing this error. Find the cause and fix it with tools, then run it again. If a missing program or package is the cause, install it with the right command (pkg install -y / pip install / npm install); the user is asked to approve installs.]"
	}
	x.halt = true
	return "\n\n[The user DECLINED the fix. Do not run any more tools. Explain the error and what the user could do.]"
}

var reExitN = regexp.MustCompile(`^exit (\d+)`)

func (x *xctx) runTool(c tcall) string {
	x.n++
	id := "t" + strconv.Itoa(x.n)
	cat := CAT[c.name]
	isRun := c.name == "run_command"
	tell := func(status string, out *string, more M) {
		e := M{"id": id, "name": c.name, "args": viewOf(c), "status": status}
		if out != nil {
			e["out"] = clip(*out)
		}
		for k, v := range more {
			e[k] = v
		}
		x.j.emit("tool", e)
	}
	say := func(s string) *string { return &s }
	res := func(s string) string {
		return fmt.Sprintf("<tool_result name=\"%s\">\n%s\n</tool_result>", c.name, clip(s))
	}
	deny := func(out string) {
		x.ledger = append(x.ledger, lent{name: c.name, target: c.attrs["path"], denied: true, out: out})
	}
	if cat == "" && c.name == "" { // beri model contoh format supaya bisa memperbaiki sendiri
		msg := `Panggilan alat tanpa nama. Format: <tool name="list_dir" path="."></tool>`
		tell("error", say(msg), nil)
		return res(msg)
	}
	if cat == "" {
		tell("error", say("Alat tidak dikenal: "+c.name), nil)
		return res(fmt.Sprintf("ERROR: alat \"%s\" tidak ada", c.name))
	}
	if x.halt {
		return res("DITOLAK: pengguna menolak perbaikan. Jangan jalankan alat lagi; jelaskan masalahnya.")
	}
	mode := gs(at(cfg(), "settings", "incode", "perms", cat)) // dibaca ulang tiap panggilan: perubahan izin langsung berlaku
	if mode != "ask" && mode != "allow" && mode != "off" {
		mode = "ask"
		if cat == "web" {
			mode = "allow"
		}
	}
	if mode == "off" {
		deny("izin dimatikan")
		tell("denied", say(fmt.Sprintf("Izin %s dimatikan.", CAT_NAME[cat])), nil)
		return res(fmt.Sprintf("DITOLAK: izin %s dimatikan pengguna. Jangan coba lagi.", CAT_NAME[cat]))
	}
	pkg := isRun && installOf(cmdOf(c)) != ""
	if mode == "ask" || pkg { // pasang paket selalu bertanya, juga saat mode "izinkan"
		tell("ask", nil, nil)
		if !x.ask(id) {
			deny("ditolak pengguna")
			tell("denied", say("Ditolak."), nil)
			s := "DITOLAK: pengguna menolak aksi ini."
			if pkg {
				s += " Jangan memasang paket itu; cari cara lain atau jelaskan apa yang dibutuhkan."
			}
			return res(s)
		}
	}
	tell("run", nil, nil)
	x.live = func(o string) { tell("run", &o, nil) }
	tgt := firstS(c.attrs["path"], c.attrs["pattern"], c.attrs["query"], c.attrs["url"])
	if tgt == "" {
		tgt = clipS(strings.Split(cmdOf(c), "\n")[0], 100)
	}
	var raw string
	if err := try(func() { raw = x.tool(c) }); err != nil {
		tell("error", say(err.Error()), nil)
		x.ledger = append(x.ledger, lent{name: c.name, target: tgt, out: err.Error()})
		return res("ERROR: " + err.Error())
	}
	var code *int
	if isRun {
		if m := reExitN.FindStringSubmatch(raw); m != nil {
			n, _ := strconv.Atoi(m[1])
			code = &n
		}
	}
	rest := strings.TrimSpace(regexp.MustCompile(`^exit [^\n]*\n`).ReplaceAllString(raw, ""))
	fail := isRun && (code == nil || *code != 0) && !x.j.aborted() && ((code == nil || *code != 1) || rest != "") // exit 1 tanpa keluaran (grep/test tak ketemu) bukan galat
	rep := 0
	if fail {
		if x.cf == nil {
			x.cf = map[string]int{}
		}
		x.cf[tgt]++
		rep = x.cf[tgt]
	}
	out := raw
	if rep >= 2 {
		out += fmt.Sprintf("\n[Perintah yang sama sudah gagal %d kali. Jangan ulangi; cari penyebabnya (baca berkas atau pesan error di atas) lalu ubah pendekatannya.]", rep)
	}
	ex := x.extra
	x.extra = nil
	if fail {
		var more M
		if code != nil {
			more = M{"exit": *code}
		}
		tell("error", &out, more)
	} else {
		tell("ok", &out, ex)
	}
	x.ledger = append(x.ledger, lent{name: c.name, target: tgt, ok: true, exit: code, out: out})
	if fail && mode != "allow" {
		out += x.fixAsk(c, out)
	}
	return res(out)
}

// reportOf: ringkasan akhir dari catatan alat (tanpa AI): berkas yang diubah dengan potongan kodenya, dan perintah yang dijalankan.
func (x *xctx) reportOf() M {
	type ent struct {
		path  string
		edits []any
		kinds []any
		text  *string
		lines int
	}
	rel := func(f string) string {
		if strings.HasPrefix(f, x.cwd+"/") {
			return f[len(x.cwd)+1:]
		}
		return f
	}
	var order []string
	by := map[string]*ent{}
	for _, c := range x.changes {
		e := by[c.path]
		if e == nil {
			e = &ent{path: rel(c.path)}
			by[c.path] = e
			order = append(order, c.path)
		}
		e.kinds = append(e.kinds, c.kind)
		if c.kind == "edit" {
			e.edits = append(e.edits, M{"old": c.old, "new": c.new})
		} else {
			t := c.text
			e.text, e.lines, e.edits = &t, c.lines, nil
		}
	}
	files := []any{}
	for i, k := range order {
		if i >= 12 {
			break
		}
		e := by[k]
		ed := e.edits
		if len(ed) > 6 {
			ed = ed[len(ed)-6:]
		}
		if ed == nil {
			ed = []any{}
		}
		m := M{"path": e.path, "edits": ed, "kinds": e.kinds}
		if e.text != nil {
			m["text"], m["lines"] = *e.text, e.lines
		}
		files = append(files, m)
	}
	var runs []lent
	for _, e := range x.ledger {
		if e.name == "run_command" {
			runs = append(runs, e)
		}
	}
	if len(runs) > 8 {
		runs = runs[len(runs)-8:]
	}
	cmds := []any{}
	for _, e := range runs {
		var ex any
		if e.exit != nil {
			ex = *e.exit
		}
		cmds = append(cmds, M{"cmd": clipS(e.target, 140), "exit": ex})
	}
	return M{"files": files, "cmds": cmds}
}

// Catatan pekerjaan (ledger): apa saja yang sudah dilakukan alat. Dasar ringkasan serah-terima, jadi tetap ada walau model yang berhenti tidak bisa lagi diajak bicara.
func isWrite(n string) bool { return n == "write_file" || n == "edit_file" }
func ledgerText(l []lent, last string) string {
	rows := []string{}
	s := l
	if len(s) > 25 {
		s = s[len(s)-25:]
	}
	for _, e := range s {
		bad := e.ok && e.name == "run_command" && (e.exit == nil || *e.exit != 0)
		st := "GAGAL"
		if e.denied {
			st = "DITOLAK"
		} else if e.ok && !bad {
			st = "OK"
		}
		row := fmt.Sprintf("- %s %s %s", st, e.name, e.target)
		if !(e.ok && !bad || e.denied) {
			ex := ""
			if bad {
				if e.exit != nil {
					ex = fmt.Sprintf("exit %d: ", *e.exit)
				} else {
					ex = "exit NaN: "
				}
			}
			row += " → " + ex + tail(e.out, 200)
		}
		rows = append(rows, row)
	}
	seen := map[string]bool{}
	var files []string
	for _, e := range l {
		if e.ok && isWrite(e.name) && !seen[e.target] {
			seen[e.target] = true
			files = append(files, e.target)
		}
	}
	var parts []string
	if len(l) > 25 {
		parts = append(parts, fmt.Sprintf("(%d langkah lebih awal tidak ditampilkan)", len(l)-25))
	}
	if len(rows) > 0 {
		parts = append(parts, "Langkah yang sudah dikerjakan:\n"+strings.Join(rows, "\n"))
	} else {
		parts = append(parts, "Belum ada langkah alat yang dikerjakan.")
	}
	if len(files) > 0 {
		parts = append(parts, "Berkas yang dibuat atau diubah: "+strings.Join(files, ", "))
	}
	if last != "" {
		parts = append(parts, "Catatan terakhir model: "+tail(last, 500))
	}
	return strings.Join(parts, "\n")
}

// unapplied: penulisan yang gagal atau ditolak dan tidak pernah berhasil sesudahnya (satu entri per berkas, alasan terakhir).
func unapplied(l []lent) []lent {
	done := map[string]bool{}
	for _, e := range l {
		if isWrite(e.name) && e.ok {
			done[e.target] = true
		}
	}
	idx := map[string]int{}
	var out []lent
	for _, e := range l {
		if isWrite(e.name) && !e.ok && !done[e.target] {
			if i, ok := idx[e.target]; ok {
				out[i] = e
			} else {
				idx[e.target] = len(out)
				out = append(out, e)
			}
		}
	}
	return out
}

type verd struct {
	changed, verified, failing, web bool
	end                             *lent
}

// verdict: sudah ada perubahan berkas? sudah diperiksa dengan menjalankan sesuatu sesudahnya? perintah terakhir gagal?
func verdict(l []lent) verd {
	w := -1
	for i, e := range l {
		if e.ok && isWrite(e.name) {
			w = i
		}
	}
	var runs []lent
	looked := false
	for _, e := range l[w+1:] {
		if e.name == "run_command" && !e.denied {
			runs = append(runs, e)
		}
		if e.name == "view_page" && e.ok {
			looked = true
		}
	}
	var end *lent
	if len(runs) > 0 {
		end = &runs[len(runs)-1]
	}
	verified := looked
	for _, e := range runs {
		if e.ok && e.exit != nil && *e.exit == 0 {
			verified = true
		}
	}
	webChanged := false
	if w >= 0 && !looked {
		for _, e := range l {
			if e.ok && isWrite(e.name) && regexp.MustCompile(`(?i)\.(html?|css)$`).MatchString(e.target) { // tampilan (HTML/CSS) diubah tetapi belum dilihat
				webChanged = true
			}
		}
	}
	return verd{changed: w >= 0, verified: verified, failing: end != nil && !(end.ok && end.exit != nil && *end.exit == 0), end: end, web: webChanged}
}

var b64 = base64.StdEncoding

func runtimeArch() string { return runtime.GOARCH }

// Model yang gagal dicoret untuk sisa tugas dan diingat sebentar lintas tugas, supaya pesan berikutnya tidak membuang waktu mencoba model rusak yang sama lagi.
// Kuncinya memuat ujung API key: mengganti key langsung membuat model dicoba lagi.
type badEnt struct {
	until  time.Time
	reason string
}

var (
	badMu sync.Mutex
	BAD   = map[string]badEnt{}
	soft  = map[string]bool{"kena batas pemakaian": true, "provider bermasalah": true, "provider tidak merespons": true} // batas sementara: model boleh dicoba lagi setelah istirahat; sebab lain = tidak dipakai lagi pada tugas ini
)

type slot struct{ provider, model string }

func keyOf(m slot) string {
	k := ""
	if p := provOK(m.provider); p != nil {
		k = lastN(p.Key, 6)
	}
	return m.provider + "|" + m.model + "|" + k
}
func badGet(m slot) (badEnt, bool) {
	badMu.Lock()
	defer badMu.Unlock()
	b, ok := BAD[keyOf(m)]
	return b, ok
}
func isBad(m slot) bool { b, ok := badGet(m); return ok && b.until.After(time.Now()) }
func badSet(m slot, until time.Time, reason string) {
	badMu.Lock()
	BAD[keyOf(m)] = badEnt{until, reason}
	badMu.Unlock()
}
func badDel(m slot) { badMu.Lock(); delete(BAD, keyOf(m)); badMu.Unlock() }
func restMs() time.Duration {
	if v, err := strconv.Atoi(os.Getenv("UNIVERSE_REST_MS")); err == nil && v > 0 {
		return time.Duration(v) * time.Millisecond
	}
	return 60 * time.Second
}

const maxWait = 120 * time.Second

func toks(t string) int { return int(math.Ceil(float64(len([]rune(t))) / 3.5)) }
func sizeOf(system string, ms []any) int {
	n := toks(system)
	for _, mv := range ms {
		m := gm(mv)
		n += toks(gs(m["content"])) + len(ga(m["files"]))*800
	}
	return n
}
func lastMsg(l []any) M {
	if len(l) == 0 {
		return nil
	}
	return gm(l[len(l)-1])
}
func orDefault(v, d float64) float64 {
	if math.IsNaN(v) || v == 0 {
		return d
	}
	return v
}
