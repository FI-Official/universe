// Catatan pengembang: semua kejadian penting dicatat ke data/dev/TANGGAL.jsonl (hanya di perangkat ini, tidak dikirim ke mana pun).
// Kunci API selalu disamarkan. Isi pesan/berkas hanya ikut tercatat bila pengguna menyalakannya di Pengaturan > Developer.
package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const APPVER = "V.0.1.9 Beta"

var (
	devMu    sync.Mutex
	devOnce  sync.Once
	reSecret = regexp.MustCompile(`(?i)(sk-[A-Za-z0-9_\-]{12,}|AIza[0-9A-Za-z_\-]{20,}|gsk_[A-Za-z0-9]{16,}|nvapi-[A-Za-z0-9_\-]{16,}|xai-[A-Za-z0-9]{16,}|pplx-[A-Za-z0-9]{16,}|(?:bearer|api[_-]?key|authorization|x-api-key|x-goog-api-key)["'\s:=]+[A-Za-z0-9._\-]{16,})`)
)

func devDir() string { return filepath.Join(DATA, "dev") }

func devSet() M { return gm(at(cfg(), "settings", "dev")) }
func devOn() bool { // bawaan hidup; hanya mati bila pengguna menutupnya
	s := devSet()
	return s == nil || s["log"] != false
}
func devContent() bool { return devSet()["content"] == true }

// redact membuang kunci API: pola umum + setiap kunci yang tersimpan di konfigurasi.
func redact(s string) string {
	for _, pv := range ga(cfg()["providers"]) {
		if k := gs(gm(pv)["apiKey"]); len(k) >= 8 {
			s = strings.ReplaceAll(s, k, "[kunci-disamarkan]")
		}
	}
	return reSecret.ReplaceAllString(s, "[kunci-disamarkan]")
}

// dclip: potong isi panjang; tanpa izin "sertakan isi", hanya cuplikan pendek supaya data pribadi tidak ikut.
func dclip(s string, n int) string {
	if !devContent() && n > 160 {
		n = 160
	}
	return clipS(s, n)
}

func dlog(kind string, f M) {
	if !devOn() || DATA == "" {
		return
	}
	e := M{}
	for k, v := range f {
		e[k] = v
	}
	e["ts"], e["k"] = time.Now().Format("2006-01-02T15:04:05.000Z07:00"), kind // dua kunci ini milik pencatat, bukan pengirim
	line := redact(string(jenc(e)))
	devMu.Lock()
	defer devMu.Unlock()
	devOnce.Do(devPrune)
	_ = os.MkdirAll(devDir(), 0o700)
	name := filepath.Join(devDir(), time.Now().Format("2006-01-02")+".jsonl")
	if st, err := os.Stat(name); err == nil && st.Size() > 8<<20 {
		return // batas harian 8 MB
	}
	fh, err := os.OpenFile(name, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer fh.Close()
	fh.WriteString(line + "\n")
}

func devPrune() { // simpan 14 hari terakhir
	es, _ := os.ReadDir(devDir())
	old := time.Now().AddDate(0, 0, -14).Format("2006-01-02")
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".jsonl") && strings.TrimSuffix(e.Name(), ".jsonl") < old {
			os.Remove(filepath.Join(devDir(), e.Name()))
		}
	}
}

func devFiles() []M {
	es, _ := os.ReadDir(devDir())
	out := []M{}
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".jsonl") {
			if st, err := e.Info(); err == nil {
				out = append(out, M{"name": e.Name(), "size": st.Size()})
			}
		}
	}
	return out
}

// outLog: setiap permintaan ke provider dicatat (tujuan, kode, lama, badan galat). Satu pintu untuk chat, Scan, suara, gambar, dan daftar model.
type outLog struct{}

func (outLog) RoundTrip(q *http.Request) (*http.Response, error) {
	t0 := time.Now()
	r, err := http.DefaultTransport.RoundTrip(q)
	f := M{"m": q.Method, "host": q.URL.Host, "path": q.URL.Path, "ms": time.Since(t0).Milliseconds()} // tanpa query: bisa berisi kunci
	if err != nil {
		f["err"] = clipS(err.Error(), 400)
	} else {
		f["code"] = r.StatusCode
		if r.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(r.Body, 4000))
			r.Body = struct {
				io.Reader
				io.Closer
			}{io.MultiReader(bytes.NewReader(b), r.Body), r.Body}
			f["body"] = clipS(string(b), 1500)
		}
	}
	dlog("out", f)
	return r, err
}

// mediaLog: dipakai dengan defer; mencatat gambar dan suara, berhasil maupun gagal (galatnya tetap diteruskan).
func mediaLog(op, provider, model string, n *int) func() {
	t0 := time.Now()
	return func() {
		r := recover()
		f := M{"op": op, "provider": provider, "model": model, "ms": time.Since(t0).Milliseconds(), "n": *n}
		if r != nil {
			f["err"] = clipS(fmt.Sprint(r), 800)
		}
		dlog("media", f)
		if r != nil {
			panic(r)
		}
	}
}

// scanState: hasil Scan tiap model yang tersimpan, supaya label yang salah bisa ditelusuri dari unduhan log.
func scanDump() []any {
	out := []any{}
	for _, pv := range ga(cfg()["providers"]) {
		p := gm(pv)
		ms := []any{}
		for _, m := range ga(p["models"]) {
			x := gm(m)
			ms = append(ms, M{"id": x["id"], "kind": x["kind"], "on": x["on"], "free": x["free"], "scan": x["scan"]})
		}
		out = append(out, M{"provider": p["name"], "models": ms})
	}
	return out
}

// jobLog: satu pintu untuk semua peristiwa proses (chat dan Incode). Potongan teks/pikiran tidak dicatat, hanya kejadian.
func jobLog(j *job, t string, v any) {
	switch t {
	case "text", "think", "say", "raw":
		return
	}
	f := M{"chat": j.chatId, "job": j.id, "ev": t}
	switch vv := v.(type) {
	case M:
		for k, x := range vv {
			switch s := x.(type) {
			case string:
				x = dclip(s, 600)
			case M, []any:
				x = dclip(string(jenc(s)), 600)
			}
			f[k] = x
		}
	case nil:
	default:
		f["v"] = dclip(fmt.Sprint(vv), 300)
	}
	dlog("job", f)
}

func devAPI(w http.ResponseWriter, r *http.Request) bool {
	p, m, q := r.URL.Path, r.Method, r.URL.Query()
	switch {
	case p == "/api/dev/log" && m == "POST": // kejadian dari browser: klik, pindah halaman, galat JS
		b := jbody(r)
		n := 0
		for _, ev := range ga(b["events"]) {
			e := gm(ev)
			if e == nil || n >= 200 {
				continue
			}
			n++
			f := M{}
			for k, x := range e {
				if s, ok := x.(string); ok {
					x = clipS(s, 600)
				}
				f[k] = x
			}
			dlog("ui."+clipS(gs(e["k"]), 24), f)
		}
		send(w, M{"ok": true})
	case p == "/api/dev/info" && m == "GET":
		var tot int64
		fs := devFiles()
		for _, f := range fs {
			tot += int64(nf(f["size"]))
		}
		send(w, M{"on": devOn(), "content": devContent(), "files": fs, "total": tot, "version": APPVER})
	case p == "/api/dev/log" && m == "DELETE":
		devMu.Lock()
		for _, f := range devFiles() {
			os.Remove(filepath.Join(devDir(), gs(f["name"])))
		}
		devMu.Unlock()
		send(w, M{"ok": true})
	case p == "/api/dev/export" && m == "GET":
		devExport(w, q.Get("chats") == "1")
	case p == "/api/dev/report" && m == "GET":
		devReport(w, q.Get("chat"), q.Get("msg"), q.Get("note"))
	default:
		return false
	}
	return true
}

func sysInfo() M {
	hn, _ := os.Hostname()
	_ = hn
	provs := []any{}
	for _, pv := range ga(cfg()["providers"]) { // nama/jenis/jumlah model saja; tanpa kunci
		p := gm(pv)
		provs = append(provs, M{"id": p["id"], "name": p["name"], "type": p["type"], "baseUrl": p["baseUrl"], "models": len(ga(p["models"])), "hasKey": gs(p["apiKey"]) != ""})
	}
	set := cloneM(gm(cfg()["settings"]))
	return M{"app": APPVER, "go": runtime.Version(), "os": runtime.GOOS + "/" + runtime.GOARCH, "time": time.Now().Format(time.RFC3339), "data": DATA, "host": HOST, "providers": provs, "settings": set}
}

func devExport(w http.ResponseWriter, chats bool) {
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="universe-log-`+time.Now().Format("20060102-150405")+`.zip"`)
	zw := zip.NewWriter(w)
	defer zw.Close()
	add := func(name string, b []byte) {
		if f, err := zw.Create(name); err == nil {
			f.Write([]byte(redact(string(b))))
		}
	}
	add("info.json", jenc(sysInfo()))
	add("scan.json", jenc(scanDump()))
	for _, f := range devFiles() {
		b, _ := os.ReadFile(filepath.Join(devDir(), gs(f["name"])))
		add("log/"+gs(f["name"]), b)
	}
	if chats {
		es, _ := os.ReadDir(CHATS)
		for _, e := range es {
			if strings.HasSuffix(e.Name(), ".json") {
				b, _ := os.ReadFile(filepath.Join(CHATS, e.Name()))
				add("chats/"+e.Name(), b)
			}
		}
	}
}

func devReport(w http.ResponseWriter, chatID, msgID, note string) {
	if !reID.MatchString(chatID) {
		send(w, M{"error": "chat tidak valid"}, 400)
		return
	}
	c, _ := rd(cf(chatID), nil).(M)
	if c == nil {
		send(w, M{"error": "chat tidak ditemukan"}, 404)
		return
	}
	ms := ga(c["messages"])
	idx := -1
	for i, x := range ms {
		if gs(gm(x)["id"]) == msgID {
			idx = i
		}
	}
	if idx < 0 {
		send(w, M{"error": "pesan tidak ditemukan"}, 404)
		return
	}
	am := gm(ms[idx])
	user := M{}
	for i := idx - 1; i >= 0; i-- {
		if gs(gm(ms[i])["role"]) == "user" {
			user = gm(ms[i])
			break
		}
	}
	var sb strings.Builder
	pf := func(f string, a ...any) { fmt.Fprintf(&sb, f, a...) }
	pf("# Laporan respons Universe AI\n\n")
	pf("- Dibuat: %s\n- Versi: %s · %s %s\n", time.Now().Format(time.RFC3339), APPVER, runtime.GOOS, runtime.GOARCH)
	pf("- Chat: `%s` — %s\n- Pesan AI: `%s` (urutan ke-%d)\n", chatID, gs(c["title"]), msgID, idx+1)
	pf("- Model: %s / %s\n- Durasi: %v ms · token masuk/keluar: %v/%v · dihentikan: %v\n", gs(am["provider"]), gs(am["model"]), am["ms"], at(am, "usage", "in"), at(am, "usage", "out"), am["stopped"])
	if e := gs(am["error"]); e != "" {
		pf("- Galat: %s\n", e)
	}
	if note != "" {
		pf("\n## Catatan pengguna\n\n%s\n", clipS(note, 4000))
	}
	pf("\n## Permintaan pengguna\n\n%s\n", clipS(partText(user["content"]), 6000))
	pf("\n## Jawaban AI\n\n%s\n", clipS(gs(am["content"]), 20000))
	if t := gs(am["think"]); t != "" {
		pf("\n## Pikiran model (dipotong)\n\n%s\n", clipS(t, 4000))
	}
	if st := ga(am["steps"]); len(st) > 0 {
		pf("\n## Langkah Incode (%d)\n\n", len(st))
		for i, s := range st {
			sm := gm(s)
			k := gs(sm["k"])
			switch k {
			case "tool":
				pf("%d. **%s** %v → %s %s\n   - args: `%s`\n   - hasil: `%s`\n", i+1, gs(sm["name"]), "", gs(sm["status"]), gs(sm["exit"]), clipS(string(jenc(sm["args"])), 500), strings.ReplaceAll(clipS(gs(sm["out"]), 600), "\n", "⏎"))
			case "say":
				pf("%d. say: %s\n", i+1, strings.ReplaceAll(clipS(gs(sm["text"]), 500), "\n", "⏎"))
			default:
				pf("%d. **%s** `%s`\n", i+1, k, clipS(string(jenc(sm)), 700))
			}
		}
	}
	// log aplikasi di sekitar waktu pesan (30 detik sebelum sampai 60 detik setelah selesai)
	ts := int64(nf(am["ts"]))
	if ts > 0 {
		from := time.UnixMilli(ts).Add(-30 * time.Second)
		to := time.UnixMilli(ts).Add(time.Duration(nf(am["ms"]))*time.Millisecond + 60*time.Second)
		var lines []string
		for _, d := range []time.Time{from, to} {
			b, _ := os.ReadFile(filepath.Join(devDir(), d.Format("2006-01-02")+".jsonl"))
			for _, l := range strings.Split(string(b), "\n") {
				if len(l) > 32 && strings.HasPrefix(l, `{"`) {
					if i := strings.Index(l, `"ts":"`); i >= 0 {
						if k := strings.IndexByte(l[i+6:], '"'); k > 0 {
							if t, err := time.Parse("2006-01-02T15:04:05.000Z07:00", l[i+6:i+6+k]); err == nil && t.After(from) && t.Before(to) {
								lines = append(lines, l)
							}
						}
					}
				}
			}
			if from.Format("2006-01-02") == to.Format("2006-01-02") {
				break
			}
		}
		sort.Strings(lines)
		if len(lines) > 400 {
			lines = lines[len(lines)-400:]
		}
		pf("\n## Log aplikasi di sekitar waktu itu (%d baris)\n\n```jsonl\n%s\n```\n", len(lines), strings.Join(lines, "\n"))
	}
	pf("\n## Info sistem\n\n```json\n%s\n```\n", string(jenc(sysInfo())))
	pf("\n## Data mentah pesan AI\n\n```json\n%s\n```\n", clipS(string(jenc(am)), 60000))
	w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="laporan-`+time.Now().Format("20060102-150405")+`.md"`)
	w.Write([]byte(redact(sb.String())))
}
