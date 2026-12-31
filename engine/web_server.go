// Universe AI: server lokal satu binary (stdlib saja). Menyimpan config/chat di ./data dan meneruskan
// permintaan ke provider AI, supaya API key tidak pernah dikirim ke browser.
// Berkas ini menggantikan server.js.
package main

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- routing ----------
var reShot = regexp.MustCompile(`^[\w.-]+\.png$`)

func api(w http.ResponseWriter, r *http.Request) {
	m, p := r.Method, r.URL.Path
	q := r.URL.Query()
	if resetAPI(w, r) {
		return
	}
	if resetting.Load() {
		send(w, M{"error": "Universe AI sedang memproses data, tunggu sebentar"}, 503)
		return
	}
	if backupAPI(w, r) || restoreAPI(w, r) {
		return
	}
	if strings.HasPrefix(p, "/api/dev/") && devAPI(w, r) {
		return
	}
	if strings.HasPrefix(p, "/api/quota") && quotaAPI(w, r) {
		return
	}
	if strings.HasPrefix(p, "/api/files") && filesAPI(w, r) {
		return
	}
	if strings.HasPrefix(p, "/api/pkg/") && pkgAPI(w, r) {
		return
	}
	if strings.HasPrefix(p, "/api/local") && localAPI(w, r) {
		return
	}
	switch {
	case p == "/api/boot" && m == "GET":
		send(w, M{"boot": BOOT, "version": APPVER})
	case p == "/api/logos" && m == "GET":
		out := []any{}
		es, _ := os.ReadDir(LOGO)
		for _, e := range es {
			if regexp.MustCompile(`(?i)\.(svg|png|webp|jpe?g)$`).MatchString(e.Name()) {
				out = append(out, e.Name())
			}
		}
		send(w, out)
	case p == "/api/config" && m == "GET":
		send(w, mask(cfg()))
	case p == "/api/config" && m == "PUT":
		saveCfg(jbody(r))
		send(w, mask(cfg()))
	case p == "/api/browser" && m == "GET":
		send(w, M{"path": browserPath()})
	case strings.HasPrefix(p, "/api/shot/") && m == "GET": // tangkapan layar milik Incode (nama dibatasi, tidak bisa keluar folder shots)
		n := p[10:]
		f := filepath.Join(DATA, "shots", n)
		b, err := os.ReadFile(f)
		if !reShot.MatchString(n) || err != nil {
			send(w, M{"error": "Tidak ada"}, 404)
			return
		}
		w.Header().Set("Content-Type", "image/png")
		w.Header().Set("Cache-Control", "private, max-age=3600")
		w.Write(b)
	case strings.HasPrefix(p, "/api/code/"): // proyek Incode: menulis berkas di perangkat, jadi hanya untuk server lokal
		if !LOOPBACK {
			send(w, M{"error": noLoopback}, 403)
			return
		}
		if projRoute(w, r) {
			return
		}
		send(w, M{"error": "Endpoint tidak ada"}, 404)
	case p == "/api/search" && m == "POST": // pencarian untuk chat biasa; key tetap di server
		b := jbody(r)
		var res []M
		var txt string
		if err := try(func() { res = webRun(r.Context(), gm(cfg()["search"]), gs(b["q"])); txt = webFmt(gs(b["q"]), res) }); err != nil {
			send(w, M{"error": err.Error()}, 502)
			return
		}
		out := []any{}
		for _, x := range res {
			out = append(out, x)
		}
		send(w, M{"results": out, "text": txt})
	case p == "/api/search/providers" && m == "GET":
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(webProviders))
	case strings.HasPrefix(p, "/api/tools") && m == "GET": // daftar tools Termux; --help hanya jalan saat pengguna menekan "Jalankan --help"
		var out any
		if err := try(func() {
			n := q.Get("name")
			switch p {
			case "/api/tools":
				out = termuxList()
			case "/api/tools/help":
				out = termuxHelp(n)
			default:
				out = termuxInfo(n)
			}
		}); err != nil {
			send(w, M{"error": err.Error()}, 404)
			return
		}
		send(w, out)
	case p == "/api/chat" && m == "POST":
		chatH(w, r)
	case p == "/api/scan/start" && m == "POST":
		b := jbody(r)
		scMu.Lock()
		runningNow := SC.Running
		scMu.Unlock()
		if runningNow {
			throw("Scan masih berjalan")
		}
		prov(gs(b["provider"]))
		list := []M{}
		for _, x := range ga(b["models"]) {
			if xm := gm(x); xm != nil && gs(xm["id"]) != "" {
				switch gs(xm["kind"]) {
				case "text", "image", "tts", "stt":
					list = append(list, xm)
				}
			}
		}
		if len(list) == 0 {
			throw("Tidak ada model untuk discan")
		}
		pid := gs(b["provider"])
		scMu.Lock()
		SC.Running = true // ditandai sekarang juga supaya permintaan kedua tidak lolos
		scMu.Unlock()
		safe(func() {
			if err := try(func() { scanAll(pid, list) }); err != nil {
				scMu.Lock()
				SC.Running, SC.Current, SC.Error = false, "", "Scan berhenti: "+err.Error()
				scMu.Unlock()
			}
		})
		send(w, M{"ok": true})
	case p == "/api/scan/status" && m == "GET":
		scMu.Lock()
		s := SC
		scMu.Unlock()
		send(w, s)
	case p == "/api/scan/results" && m == "GET": // hanya hasil scan satu provider: kecil, tidak perlu mengunduh seluruh config
		out := M{}
		for _, pv := range ga(cfg()["providers"]) {
			if pm := gm(pv); gs(pm["id"]) == q.Get("provider") {
				for _, mv := range ga(pm["models"]) {
					if mm := gm(mv); truthy(mm["scan"]) {
						out[gs(mm["id"])] = mm["scan"]
					}
				}
			}
		}
		send(w, out)
	case p == "/api/scan/stop" && m == "POST":
		scMu.Lock()
		SC.Stop = true
		scMu.Unlock()
		send(w, M{"ok": true})
	case p == "/api/scan" && m == "POST":
		send(w, scanModel(jbody(r)))
	case reJobs.MatchString(p):
		x := reJobs.FindStringSubmatch(p)
		jobsH(w, r, x)
	case p == "/api/models" && m == "POST":
		b := jbody(r)
		if ids, ok := b["ids"].([]any); ok {
			out := []any{}
			for _, id := range ids {
				out = append(out, M{"id": id, "kind": guess(gs(id)), "free": nil}) // klasifikasi nama yang diketik manual
			}
			send(w, M{"models": out})
			return
		}
		d := M{}
		for _, k := range []string{"type", "baseUrl", "apiKey", "headers"} {
			if v, ok := b[k]; ok {
				d[k] = v
			}
		}
		pv := prov(gs(b["id"]), d)
		if pv.Key == "" && pv.ID != lmID { // tanpa key, "Missing bearer" dari provider tidak membantu pengguna
			defer func() {
				if rec := recover(); rec != nil {
					if strings.Contains(fmt.Sprint(rec), "HTTP 401") {
						throw("API key provider ini belum diisi")
					}
					panic(rec)
				}
			}()
		}
		ms := A[pv.Type].models(r.Context(), pv)
		sort.SliceStable(ms, func(i, j int) bool {
			a, c := gs(gm(ms[i])["id"]), gs(gm(ms[j])["id"])
			if la, lc := strings.ToLower(a), strings.ToLower(c); la != lc {
				return la < lc
			}
			return a > c
		})
		send(w, M{"models": ms})
	case p == "/api/image" && m == "POST":
		b := jbody(r)
		pv := prov(gs(b["provider"]))
		n := 0
		defer mediaLog("image", pv.Name, gs(b["model"]), &n)()
		imgs := need(pv, "image", "pembuatan gambar").image(r.Context(), pv, b)
		if n = len(imgs); n == 0 {
			throw("Model tidak menghasilkan gambar")
		}
		send(w, M{"images": imgs})
	case p == "/api/tts" && m == "POST":
		b := jbody(r)
		pv := prov(gs(b["provider"]))
		// Audio dibuat sekali per (provider, model, suara, teks) lalu disimpan; memutar ulang tidak memanggil provider lagi.
		// shortcut: cache tidak dibersihkan per chat (hanya saat Hapus semua riwayat), sampai ada kebutuhan batas ukuran.
		key := []any{b["provider"], b["model"], gs(b["voice"]), b["text"]}
		if o := gm(vFind(gs(b["model"]))["opts"]); pv.ID == lmID && len(o) > 0 {
			key = append(key, o) // pengaturan suara berubah = audio baru
		}
		h := sha1.Sum(jenc(key))
		f := filepath.Join(DATA, "tts", hex.EncodeToString(h[:]))
		if t, err := os.ReadFile(f + ".t"); err == nil {
			if a, err := os.ReadFile(f); err == nil {
				w.Header().Set("Content-Type", string(t))
				w.Header().Set("X-Cache", "hit")
				w.Write(a)
				return
			}
		}
		var buf []byte
		var typ string
		n := 0
		defer mediaLog("tts", pv.Name, gs(b["model"]), &n)()
		if pv.ID == lmID {
			a, err := vSpeak(r.Context(), gs(b["model"]), gs(b["text"]))
			if err != nil {
				throw("%v", err)
			}
			buf, typ = a, "audio/wav"
		} else {
			buf, typ = need(pv, "tts", "text-to-speech").tts(r.Context(), pv, b)
		}
		n = len(buf)
		os.MkdirAll(filepath.Dir(f), 0o755)
		os.WriteFile(f, buf, 0o644)
		os.WriteFile(f+".t", []byte(typ), 0o644) // penanda .t ditulis terakhir
		w.Header().Set("Content-Type", typ)
		w.Write(buf)
	case p == "/api/stt/live" && m == "GET":
		liveProxy(w, r, q.Get("model"))
	case p == "/api/stt/clean" && m == "POST":
		wav := vClean(r.Context(), body(r, 30e6))
		w.Header().Set("Content-Type", "audio/wav")
		w.Write(wav)
	case p == "/api/stt" && m == "POST":
		pv := prov(q.Get("provider"))
		mime := r.Header.Get("Content-Type")
		if mime == "" {
			mime = "audio/wav"
		}
		var text string
		n := 0 // panjang transkrip; isinya tidak dicatat
		defer mediaLog("stt", pv.Name, q.Get("model"), &n)()
		if pv.ID == lmID {
			wav := body(r, 30e6)
			if q.Get("clean") == "1" {
				wav = vClean(r.Context(), wav)
			}
			t, err := vListen(r.Context(), q.Get("model"), wav)
			if err != nil {
				throw("%v", err)
			}
			text = t
		} else {
			text = need(pv, "stt", "speech-to-text").stt(r.Context(), pv, M{"model": q.Get("model"), "audio": body(r, 200e6), "mime": mime, "lang": sttLang(q.Get("lang"))})
		}
		n = len(text)
		send(w, M{"text": text})
	case p == "/api/chats" && m == "GET":
		ql := strings.ToLower(q.Get("q"))
		idxMu.Lock()
		l := []M{}
		for id, c := range idx {
			if pj := q.Get("project"); pj != "" { // sesi satu proyek Incode: pj-<id> (utama) dan pj-<id>-<cabang>
				if id == "pj-"+pj || strings.HasPrefix(id, "pj-"+pj+"-") {
					l = append(l, c.(M))
				}
			} else if !strings.HasPrefix(id, "pj-") { // chat milik proyek Incode tidak masuk riwayat biasa
				l = append(l, c.(M))
			}
		}
		idxMu.Unlock()
		if ql != "" {
			hit := map[string]bool{}
			for _, id := range searchChats(CHATS, ql) {
				hit[id] = true
			}
			f := l[:0]
			for _, c := range l {
				if hit[gs(c["id"])] {
					f = append(f, c)
				}
			}
			l = f
		}
		out := make([]any, 0, len(l))
		sort.SliceStable(l, func(i, j int) bool { return nf(l[i]["updated"]) > nf(l[j]["updated"]) })
		for _, c := range l {
			n := cloneM(c)
			n["running"] = running(gs(c["id"]))
			out = append(out, n)
		}
		send(w, out)
	case p == "/api/chats" && m == "DELETE":
		jobsMu.Lock()
		for _, j := range JOBS {
			j.cancel()
		}
		jobsMu.Unlock()
		idxMu.Lock()
		for id := range idx {
			os.Remove(cf(id))
		}
		idx = M{}
		wr(IDXF, idx)
		idxMu.Unlock()
		os.RemoveAll(filepath.Join(DATA, "tts"))
		send(w, M{"ok": true})
	default:
		if x := regexp.MustCompile(`^/api/chats/([\w-]{1,64})$`).FindStringSubmatch(p); x != nil {
			id := x[1]
			switch m {
			case "GET":
				if b, err := os.ReadFile(cf(id)); err == nil && json.Valid(b) {
					w.Header().Set("Content-Type", "application/json")
					w.Write(b)
				} else if err == nil {
					rd(cf(id), nil) // berkas rusak: lempar galat yang jelas
				} else {
					send(w, M{"error": "Chat tidak ditemukan"}, 404)
				}
				return
			case "PUT":
				c := jbody(r)
				c["id"] = id
				wr(cf(id), c)
				idxMu.Lock()
				idx[id] = meta(c)
				wr(IDXF, idx)
				idxMu.Unlock()
				send(w, M{"ok": true})
				return
			case "DELETE":
				jobsMu.Lock()
				for _, j := range JOBS {
					if j.chatId == id {
						j.cancel()
					}
				}
				jobsMu.Unlock()
				os.Remove(cf(id))
				idxMu.Lock()
				delete(idx, id)
				wr(IDXF, idx)
				idxMu.Unlock()
				send(w, M{"ok": true})
				return
			}
		}
		send(w, M{"error": "Endpoint tidak ada"}, 404)
	}
}

var mimeOf = map[string]string{".html": "text/html; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".css": "text/css; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".webp": "image/webp", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".json": "application/json"}

// Logo milik pengguna: logo.img di samping start.sh (gambar biasa yang diganti namanya).
// Jenisnya dibaca dari isi berkas. SVG tidak diterima karena bisa memuat skrip.
func serveAppLogo(w http.ResponseWriter) {
	b, err := os.ReadFile(filepath.Join(ROOT, "logo.img"))
	ct := http.DetectContentType(b)
	if err != nil || !strings.HasPrefix(ct, "image/") {
		w.WriteHeader(404)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}

func serve(w http.ResponseWriter, p string) {
	if p == "/applogo" {
		serveAppLogo(w)
		return
	}
	root := PUB
	if strings.HasPrefix(p, "/logo/") {
		root, p = LOGO, p[5:]
	} else if p == "/" {
		p = "/index.html"
	}
	f := filepath.Join(root, filepath.Clean("/"+p))
	st, err := os.Stat(f)
	if err != nil || st.IsDir() || !strings.HasPrefix(f, root+string(os.PathSeparator)) {
		w.WriteHeader(404)
		w.Write([]byte("Not found"))
		return
	}
	ct := mimeOf[strings.ToLower(filepath.Ext(f))]
	if ct == "" {
		ct = "application/octet-stream"
	}
	fh, err := os.Open(f)
	if err != nil {
		w.WriteHeader(404)
		return
	}
	defer fh.Close()
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(200)
	io.Copy(w, fh)
}

var reHost = regexp.MustCompile(`^(localhost|127\.0\.0\.1|\[::1\])(:\d+)?$`)

// Server ini memegang API key, jadi tolak halaman web lain (CSRF) dan DNS rebinding.
func allowed(r *http.Request) bool {
	host := r.Host
	if LOOPBACK && !reHost.MatchString(host) {
		return false
	}
	if o := r.Header.Get("Origin"); o != "" {
		u, err := url.Parse(o)
		return err == nil && u.Host == host
	}
	return true
}

type rw struct {
	http.ResponseWriter
	wrote bool
	code  int
}

func (r *rw) WriteHeader(c int) { r.wrote = true; r.code = c; r.ResponseWriter.WriteHeader(c) }
func (r *rw) Write(b []byte) (int, error) {
	r.wrote = true
	return r.ResponseWriter.Write(b)
}
func (r *rw) Unwrap() http.ResponseWriter { return r.ResponseWriter } // agar WebSocket bisa diteruskan
func (r *rw) Flush() {
	r.wrote = true
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func handle(w0 http.ResponseWriter, r *http.Request) {
	w := &rw{ResponseWriter: w0}
	t0 := time.Now()
	defer func() {
		pa := r.URL.Path
		if strings.HasPrefix(pa, "/api/") && !strings.HasPrefix(pa, "/api/dev/") && pa != "/api/boot" && pa != "/api/logos" {
			c := w.code
			if c == 0 {
				c = 200
			}
			dlog("http", M{"m": r.Method, "path": pa, "q": clipS(r.URL.RawQuery, 200), "code": c, "ms": time.Since(t0).Milliseconds()})
		}
	}()
	defer func() {
		if rec := recover(); rec != nil {
			if rec == http.ErrAbortHandler {
				panic(rec)
			}
			msg := fmt.Sprint(rec)
			if e, ok := rec.(error); ok {
				msg = e.Error()
			}
			dlog("panic", M{"path": r.URL.Path, "q": clipS(r.URL.RawQuery, 200), "err": clipS(msg, 1500)})
			if !w.wrote {
				send(w, M{"error": msg}, 500)
			}
		}
	}()
	if !allowed(r) {
		w.WriteHeader(403)
		w.Write([]byte("Forbidden"))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		api(w, r)
	} else {
		serve(w, r.URL.Path)
	}
}

func start() {
	if v, ok := os.LookupEnv("PORT"); ok {
		PORT, _ = strconv.Atoi(v)
	}
	if v := os.Getenv("HOST"); v != "" {
		HOST = v
	}
	LOOPBACK = HOST == "127.0.0.1" || HOST == "localhost" || HOST == "::1"
	d := os.Getenv("DATA_DIR")
	if d == "" {
		d = filepath.Join(ROOT, "data")
	}
	DATA, _ = filepath.Abs(d)
	CFGF, IDXF, CHATS = filepath.Join(DATA, "config.json"), filepath.Join(DATA, "index.json"), filepath.Join(DATA, "chats")
	applyReset()
	applyRestore()
	must(os.MkdirAll(CHATS, 0o755))
	loadIdx()
	initProjects()
	lmClassify()
	srv := &http.Server{Handler: http.HandlerFunc(handle), ReadHeaderTimeout: 30 * time.Second}
	dlog("boot", M{"app": APPVER})
	ln, err := net.Listen("tcp", net.JoinHostPort(HOST, strconv.Itoa(PORT)))
	if err != nil {
		if strings.Contains(err.Error(), "address already in use") {
			fmt.Fprintf(os.Stderr, "Port %d sudah dipakai. Biasanya Universe AI versi sebelumnya masih berjalan.\nHentikan dulu: pkill -f 'engine/.*-engine'   lalu jalankan sh start.sh lagi.\nAtau pakai port lain: PORT=8788 sh start.sh\n", PORT)
			os.Exit(1)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	PORT = ln.Addr().(*net.TCPAddr).Port // dipakai lagi saat memulai ulang

	onSignal(func() { // Ctrl+C, pkill, atau Termux ditutup: keluar normal supaya proses anak Incode ikut dimatikan
		if pendingScan() {
			flushScan()
		}
		killAll()
		lmStopAll()
		os.Exit(0)
	})
	fmt.Printf("Universe AI berjalan di http://localhost:%d  (data: %s)\n", ln.Addr().(*net.TCPAddr).Port, DATA)
	if !LOOPBACK {
		fmt.Println("PERINGATAN: server dibuka ke jaringan dan tidak punya login. Siapa pun di jaringan itu bisa memakai API key Anda.")
	}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
