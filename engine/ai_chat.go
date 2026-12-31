package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"sync"
	"time"
)

// ---------- proses chat ----------
// Dengan `job` (id pesan AI) dan `chatId`, proses berjalan di server dan TIDAK berhenti saat browser ditutup:
// hasilnya disimpan ke berkas chat, dan browser yang kembali bisa menyambung lewat GET /api/jobs/:id.
// Tanpa `job` (mis. Playground) koneksi putus = proses dihentikan, seperti semula.

// fold menyusun pesan AI dari event {t, v, at}; sama dengan public/assets/js/fold.js yang dipakai browser.
func fold(m M, e M) {
	t, v, at := gs(e["t"]), e["v"], e["at"]
	steps := func() []any { return ga(m["steps"]) }
	last := func() M {
		s := steps()
		if len(s) == 0 {
			return nil
		}
		return gm(s[len(s)-1])
	}
	switch t {
	case "text":
		m["content"] = gs(m["content"]) + gs(v)
		if _, ok := m["tx"]; !ok {
			m["tx"] = at
		}
	case "think":
		m["think"] = gs(m["think"]) + gs(v)
		if _, ok := m["tk"]; !ok {
			m["tk"] = at
		}
	case "image":
		f := ga(m["files"])
		vm := gm(v)
		m["files"] = append(f, M{"name": fmt.Sprintf("gambar-%d.png", len(f)+1), "mime": vm["mime"], "data": vm["data"]})
	case "usage":
		u := cloneM(gm(m["usage"]))
		for k, x := range gm(v) {
			u[k] = x
		}
		m["usage"] = u
	case "error":
		m["error"] = v
	case "say":
		if l := last(); l != nil && l["k"] == "say" {
			l["text"] = gs(l["text"]) + gs(v)
		} else {
			m["steps"] = append(steps(), M{"k": "say", "text": gs(v)})
		}
	case "tool":
		vm := gm(v)
		for _, s := range steps() {
			if sm := gm(s); sm["id"] == vm["id"] {
				for k, x := range vm {
					sm[k] = x
				}
				return
			}
		}
		n := M{"k": "tool"}
		for k, x := range vm {
			n[k] = x
		}
		m["steps"] = append(steps(), n)
	case "switch":
		n := M{"k": "switch"}
		for k, x := range gm(v) {
			n[k] = x
		}
		m["steps"] = append(steps(), n)
		m["provider"], m["model"] = gm(v)["provider"], gm(v)["model"]
	case "handoff", "vision", "format", "wait", "skip", "verify", "compact": // peristiwa Incode: serah-terima, menunggu pulih, pemeriksaan hasil, pemadatan riwayat
		n := M{"k": t}
		for k, x := range gm(v) {
			n[k] = x
		}
		m["steps"] = append(steps(), n)
	case "use":
		m["provider"], m["model"] = gm(v)["provider"], gm(v)["model"]
	case "report":
		m["report"] = v
	case "raw":
		m["raw"] = v
	case "end":
		m["ms"] = v
	}
}

type sub struct {
	w    http.ResponseWriter
	once sync.Once
	done chan struct{}
}

func (s *sub) write(l string) {
	s.w.Write([]byte(l))
	if f, ok := s.w.(http.Flusher); ok {
		f.Flush()
	}
}
func (s *sub) end() { s.once.Do(func() { close(s.done) }) }

type job struct {
	mu     sync.Mutex
	id     string
	chatId string
	ev     []string
	subs   map[*sub]bool
	ctx    context.Context
	cancel context.CancelFunc
	m      M
	t0     time.Time
	done   bool
	asks   map[string]func(bool)
}

func (j *job) aborted() bool { return j.ctx.Err() != nil }
func (j *job) emit(t string, v any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	e := M{"t": t, "v": v, "at": time.Since(j.t0).Milliseconds()}
	fold(j.m, e)
	jobLog(j, t, v)
	l := string(jenc(e)) + "\n"
	j.ev = append(j.ev, l)
	for s := range j.subs {
		s.write(l)
	}
}

var (
	jobsMu sync.Mutex
	JOBS   = map[string]*job{}
	reID   = regexp.MustCompile(`^[\w-]{1,64}$`)
)

func running(chatId string) bool {
	jobsMu.Lock()
	defer jobsMu.Unlock()
	for _, j := range JOBS {
		j.mu.Lock()
		d := j.done
		j.mu.Unlock()
		if !d && j.chatId == chatId {
			return true
		}
	}
	return false
}

// persist: isi pesan placeholder di berkas chat dengan hasil akhir.
func persist(j *job) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintln(os.Stderr, "Gagal menyimpan hasil proses:", r)
		}
	}()
	f := cf(j.chatId)
	if _, err := os.Stat(f); err != nil {
		return
	}
	c := gm(rd(f, nil))
	msgs := ga(c["messages"])
	for i, mv := range msgs {
		old := gm(mv)
		if old["id"] != j.id {
			continue
		}
		n := M{}
		drop := map[string]bool{"content": true, "think": true, "files": true, "usage": true, "error": true, "tk": true, "tx": true, "ms": true, "stopped": true, "streaming": true, "steps": true, "report": true, "raw": true} // buang sisa keadaan lama (mis. error sambungan)
		for k, v := range old {
			if !drop[k] {
				n[k] = v
			}
		}
		j.mu.Lock()
		for k, v := range j.m {
			n[k] = v
		}
		j.mu.Unlock()
		n["streaming"] = false
		if j.aborted() {
			n["stopped"] = true
		}
		msgs[i] = n
		c["messages"] = msgs
		c["updated"] = now()
		wr(f, c)
		idxMu.Lock()
		idx[gs(c["id"])] = meta(c)
		wr(IDXF, idx)
		idxMu.Unlock()
		return
	}
}

var ndjson = map[string]string{"Content-Type": "application/x-ndjson; charset=utf-8", "Cache-Control": "no-cache"}

func startNDJSON(w http.ResponseWriter) {
	for k, v := range ndjson {
		w.Header().Set(k, v)
	}
	w.WriteHeader(200)
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
}

const noLoopback = "Incode dimatikan karena server terbuka ke jaringan tanpa login. Jalankan dengan HOST=127.0.0.1."

func chatH(w http.ResponseWriter, r *http.Request) {
	b := jbody(r)
	_, detached := b["job"]
	if detached && !(reID.MatchString(gs(b["job"])) && reID.MatchString(gs(b["chatId"]))) {
		throw("Id proses atau chat tidak valid")
	}
	if detached {
		jobsMu.Lock()
		_, dup := JOBS[gs(b["job"])]
		jobsMu.Unlock()
		if dup {
			throw("Proses dengan id ini sudah ada")
		}
	}
	var call func(j *job)
	if truthy(b["agent"]) {
		if !detached {
			throw("Incode hanya berjalan sebagai proses server (butuh job dan chatId)")
		}
		if !LOOPBACK {
			throw(noLoopback)
		}
		call = func(j *job) { incodeRun(b, j) }
	} else if truthy(b["image"]) {
		p := prov(gs(b["provider"]))
		a := need(p, "image", "pembuatan gambar")
		call = func(j *job) {
			imgs := a.image(j.ctx, p, b)
			if j.aborted() {
				return
			}
			if len(imgs) == 0 {
				throw("Model tidak menghasilkan gambar")
			}
			for _, i := range imgs {
				j.emit("image", i)
			}
		}
	} else {
		p := prov(gs(b["provider"]))
		u, js := modelReq(p, b)
		call = func(j *job) { modelRun(j.ctx, p, u, js, j.emit, false) }
	}
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{id: gs(b["job"]), chatId: gs(b["chatId"]), subs: map[*sub]bool{}, ctx: ctx, cancel: cancel, m: M{}, t0: time.Now(), asks: map[string]func(bool){}}
	me := &sub{w: w, done: make(chan struct{})}
	j.subs[me] = true
	go func() { // klien menekan Stop atau memutus koneksi
		<-r.Context().Done()
		j.mu.Lock()
		delete(j.subs, me)
		j.mu.Unlock()
		if !detached {
			j.cancel()
		}
	}()
	startNDJSON(w)
	if detached {
		jobsMu.Lock()
		JOBS[j.id] = j
		jobsMu.Unlock()
	}
	if err := try(func() { call(j) }); err != nil && !j.aborted() {
		j.emit("error", err.Error())
	}
	if detached {
		j.emit("end", time.Since(j.t0).Milliseconds())
		persist(j) // simpan dulu, baru umumkan selesai, supaya pembaca berkas chat tidak pernah melihat keadaan setengah jalan
		j.mu.Lock()
		j.done = true
		j.mu.Unlock()
		time.AfterFunc(60*time.Second, func() { jobsMu.Lock(); delete(JOBS, j.id); jobsMu.Unlock() }) // setelah itu hasilnya hanya ada di berkas chat
	}
	j.mu.Lock()
	for s := range j.subs {
		s.end()
	}
	j.mu.Unlock()
	if !detached {
		j.cancel()
	}
}

var reJobs = regexp.MustCompile(`^/api/jobs(?:/([\w-]{1,64})(/stop|/answer)?)?$`)

// GET /api/jobs, GET /api/jobs/:id?from=N, POST /api/jobs/:id/stop, POST /api/jobs/:id/answer {tool, allow}
func jobsH(w http.ResponseWriter, r *http.Request, x []string) {
	if x[1] == "" {
		out := []any{}
		jobsMu.Lock()
		for _, j := range JOBS {
			j.mu.Lock()
			if !j.done {
				out = append(out, M{"id": j.id, "chatId": j.chatId})
			}
			j.mu.Unlock()
		}
		jobsMu.Unlock()
		send(w, out)
		return
	}
	jobsMu.Lock()
	j := JOBS[x[1]]
	jobsMu.Unlock()
	if j == nil {
		send(w, M{"error": "Proses tidak ditemukan"}, 404)
		return
	}
	if (x[2] != "") != (r.Method == "POST") {
		send(w, M{"error": "Endpoint tidak ada"}, 404) // /stop hanya POST, ulang-putar hanya GET
		return
	}
	if x[2] == "/stop" {
		j.cancel()
		send(w, M{"ok": true})
		return
	}
	if x[2] == "/answer" { // jawaban tombol Izinkan/Tolak untuk alat Incode yang menunggu izin
		b := jbody(r)
		j.mu.Lock()
		f := j.asks[gs(b["tool"])]
		j.mu.Unlock()
		if f == nil {
			send(w, M{"error": "Tidak ada permintaan izin dengan id itu"}, 404)
			return
		}
		f(b["allow"] == true)
		send(w, M{"ok": true})
		return
	}
	from, _ := strconv.Atoi(r.URL.Query().Get("from"))
	startNDJSON(w)
	s := &sub{w: w, done: make(chan struct{})}
	j.mu.Lock()
	if from < 0 {
		from = 0
	}
	if from > len(j.ev) {
		from = len(j.ev)
	}
	for _, l := range j.ev[from:] {
		s.write(l)
	}
	if j.done {
		j.mu.Unlock()
		return
	}
	j.subs[s] = true // tanpa jeda di antara ulang-putar dan langganan, jadi tidak ada event yang terlewat
	j.mu.Unlock()
	select {
	case <-s.done:
	case <-r.Context().Done():
	}
	j.mu.Lock()
	delete(j.subs, s)
	j.mu.Unlock()
}
