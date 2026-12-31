// Model lokal (tahap 1: chat GGUF). Runtime = llama-server dari paket Termux llama-cpp, dijalankan sebagai proses anak
// di 127.0.0.1 dengan kunci acak. Ke seluruh Universe AI ia tampil sebagai provider "local" (API mirip OpenAI).
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	lmID    = "local"
	lmHost  = "http://local.invalid" // diganti alamat llama-server saat permintaan dikirim (upReq)
	lmBin   = "llama-server"
	lmExtra = 200 << 20 // perkiraan kebutuhan runtime di luar bobot model dan memori konteks
)

var lmMu sync.Mutex // daftar model di data/local.json

func lmFile() string { return filepath.Join(DATA, "local.json") }
func lmDir() string  { return filepath.Join(DATA, "models") }

func lmModels() []any { return ga(gm(rd(lmFile(), M{}))["models"]) }
func lmSave(ms []any) { wr(lmFile(), M{"models": ms}) }
func lmFind(id string) M {
	for _, m := range lmModels() {
		if mm := gm(m); gs(mm["id"]) == id {
			return mm
		}
	}
	return nil
}

// lmProvider: provider virtual untuk UI dan prov(). nil bila belum ada model lokal.
func lmProvider() M {
	if DATA == "" {
		return nil
	}
	ms := []any{}
	for _, m := range lmModels() {
		mm := gm(m)
		ms = append(ms, M{"id": mm["id"], "kind": "text", "local": true, "cls": mm["cls"], "think": mm["think"]})
	}
	for _, v := range vModels() { // model suara ikut tampil di Pengaturan > Media
		vm := gm(v)
		ms = append(ms, M{"id": vm["id"], "kind": "audio", "local": true, "voice": vm["voice"], "sttKind": vm["kind"]})
	}
	if len(ms) == 0 {
		return nil
	}
	return M{"id": lmID, "name": "Model lokal", "type": "openai", "baseUrl": lmHost + "/v1", "models": ms, "local": true}
}

// ---------- header GGUF ----------
type ggufInfo struct {
	Arch, Name                    string
	Think                         bool    // templat chat mendukung penalaran (deep thinking)
	Params                        float64 // jumlah parameter, dari daftar tensor
	Ctx, Layers, Embd, Heads, Kvh float64
	KeyLen                        float64
}

// ggufRead membaca metadata saja. File berasal dari pengguna/internet: semua panjang dibatasi.
func ggufRead(path string) (g ggufInfo, err error) {
	fh, err := os.Open(path)
	if err != nil {
		return g, errors.New("file tidak bisa dibuka")
	}
	defer fh.Close()
	bad := errors.New("bukan file GGUF yang utuh")
	r := bufio.NewReaderSize(fh, 1<<20)
	num := func(n int) uint64 {
		var b [8]byte
		if _, e := io.ReadFull(r, b[:n]); e != nil {
			panic(bad)
		}
		return binary.LittleEndian.Uint64(b[:])
	}
	skip := func(n uint64) {
		if n > 1<<31 {
			panic(bad)
		}
		if _, e := r.Discard(int(n)); e != nil {
			panic(bad)
		}
	}
	str := func() string {
		n := num(8)
		if n > 1<<20 { // templat chat bisa puluhan KB
			skip(n)
			return ""
		}
		b := make([]byte, n)
		if _, e := io.ReadFull(r, b); e != nil {
			panic(bad)
		}
		return string(b)
	}
	size := map[uint64]int{0: 1, 1: 1, 2: 2, 3: 2, 4: 4, 5: 4, 6: 4, 7: 1, 10: 8, 11: 8, 12: 8}
	defer func() {
		if x := recover(); x != nil {
			err = bad
		}
	}()
	magic := make([]byte, 4)
	if _, e := io.ReadFull(r, magic); e != nil || string(magic) != "GGUF" {
		return g, errors.New("bukan file GGUF (isinya tidak diawali tanda GGUF; mungkin unduhan belum selesai atau yang tersimpan halaman web)")
	}
	if v := num(4); v < 2 || v > 3 {
		return g, errors.New("versi GGUF tidak didukung")
	}
	nt := num(8)
	kv := num(8)
	if kv > 100000 {
		return g, bad
	}
	nums, strs := map[string]float64{}, map[string]string{}
	for i := uint64(0); i < kv; i++ {
		k, t := str(), num(4)
		switch {
		case t == 8:
			strs[k] = str()
		case t == 9:
			et, n := num(4), num(8)
			if n > 1<<24 {
				return g, bad
			}
			if et == 8 {
				for j := uint64(0); j < n; j++ {
					skip(num(8))
				}
			} else if s, ok := size[et]; ok {
				if strings.HasSuffix(k, ".attention.head_count_kv") && n > 0 { // sebagian arsitektur: per lapisan
					nums[k] = float64(num(s))
					n--
				}
				skip(n * uint64(s))
			} else {
				return g, bad
			}
		default:
			s, ok := size[t]
			if !ok {
				return g, bad
			}
			v := num(s)
			if t != 6 && t != 12 {
				nums[k] = float64(v)
			}
		}
	}
	a := strs["general.architecture"]
	if a == "" {
		return g, bad
	}
	g = ggufInfo{Arch: a, Name: strs["general.name"], Ctx: nums[a+".context_length"], Layers: nums[a+".block_count"], Embd: nums[a+".embedding_length"],
		Heads: nums[a+".attention.head_count"], Kvh: nums[a+".attention.head_count_kv"], KeyLen: nums[a+".attention.key_length"],
		Think: reGGThink.MatchString(strs["tokenizer.chat_template"]) || reGGThinkName.MatchString(strs["general.name"]+" "+filepath.Base(path))}
	// Daftar tensor: nama, jumlah dimensi, ukuran tiap dimensi, tipe, offset. Hanya dipakai untuk menghitung parameter.
	func() {
		defer func() {
			if recover() != nil { // daftar tensor terpotong: ukuran model tidak diketahui, metadata tetap dipakai
				g.Params = 0
			}
		}()
		for i := uint64(0); i < nt && i < 100000; i++ {
			skip(num(8))
			nd := num(4)
			if nd > 8 {
				panic(bad)
			}
			n := 1.0
			for j := uint64(0); j < nd; j++ {
				n *= float64(num(8))
			}
			g.Params += n
			num(4)
			num(8)
		}
	}()
	return g, nil
}

var (
	reGGThink     = regexp.MustCompile(`<think>|enable_thinking|<\|think\|>|\[THINK\]|reasoning_effort|<\|channel>thought|<\|channel\|>analysis`)
	reGGThinkName = regexp.MustCompile(`(?i)thinking|reasoning|(^|[-_ .])r1([-_ .]|$)|qwq`)
)

// lmClass: kecil < 2 miliar parameter, medium 2–6 miliar, besar di atas itu.
// Bila jumlah parameter tidak terbaca, ukuran file dipakai sebagai perkiraan (kuantisasi 4-bit ≈ 0,6 byte per parameter).
func lmClass(params, size float64) string {
	if params <= 0 {
		params = size / 0.6
	}
	switch {
	case params < 2e9:
		return "kecil"
	case params <= 6e9:
		return "medium"
	}
	return "besar"
}

// Syarat Incode: punya deep thinking dan berukuran medium atau besar. Model kecil/khusus bahasa tidak diterima.
func lmIncodeOK(m M) bool {
	return m != nil && truthy(m["think"]) && (m["cls"] == "medium" || m["cls"] == "besar")
}

const lmIncodeRule = "Model lokal untuk Incode harus punya deep thinking dan berukuran medium (2–6 miliar parameter) atau besar."

// lmClassify melengkapi model yang ditambahkan sebelum ada kelas ukuran. Dipanggil sekali saat server mulai.
func lmClassify() {
	lmMu.Lock()
	defer lmMu.Unlock()
	ms, changed := lmModels(), false
	for i, x := range ms {
		m := gm(x)
		if gs(m["cls"]) != "" {
			continue
		}
		g, err := ggufRead(filepath.Join(lmDir(), filepath.Base(gs(m["file"]))))
		if err != nil {
			continue
		}
		n := cloneM(m)
		n["cls"], n["think"], n["params"] = lmClass(g.Params, nf(m["size"])), g.Think, g.Params
		ms[i], changed = n, true
	}
	if changed {
		lmSave(ms)
	}
}

// ---------- apakah perangkat sanggup ----------
func memInfo(path string) (total, avail float64) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, 0
	}
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) < 2 {
			continue
		}
		v, _ := strconv.ParseFloat(f[1], 64)
		switch f[0] {
		case "MemTotal:":
			total = v * 1024
		case "MemAvailable:":
			avail = v * 1024
		}
	}
	return
}

var memPath = "/proc/meminfo"

// lmNeed: bobot + memori konteks (KV cache, 16-bit) + runtime. Perkiraan, bukan jaminan.
func lmNeed(size float64, g ggufInfo, ctx float64) float64 {
	head, kvh := g.KeyLen, g.Kvh
	if head == 0 && g.Heads > 0 {
		head = g.Embd / g.Heads
	}
	if kvh == 0 {
		kvh = g.Heads
	}
	return size + 2*2*g.Layers*ctx*head*kvh + lmExtra
}

func lmVerdict(need, total, avail float64) (string, string) {
	gb := func(v float64) string { return strconv.FormatFloat(v/(1<<30), 'f', 1, 64) + " GB" }
	switch {
	case total <= 0 || avail <= 0:
		return "mepet", "RAM perangkat tidak bisa dibaca, jadi kesanggupan belum bisa dipastikan."
	case need <= avail*0.8:
		return "sanggup", "Perkiraan butuh " + gb(need) + " RAM, tersedia " + gb(avail) + "."
	case need <= math.Max(avail, total*0.5):
		return "mepet", "Perkiraan butuh " + gb(need) + " RAM, tersedia " + gb(avail) + ". Bisa lambat atau dihentikan Android; tutup aplikasi lain."
	}
	return "tidak", "Perkiraan butuh " + gb(need) + " RAM, tersedia " + gb(avail) + " dari total " + gb(total) + "."
}

var reSplit = regexp.MustCompile(`-\d{5}-of-\d{5}\.gguf$`)

func lmCheck(path string) (M, ggufInfo, error) {
	var g ggufInfo
	p, err := fmResolve(path, true)
	if err != nil {
		return nil, g, err
	}
	st, err := os.Stat(p)
	if err != nil || !st.Mode().IsRegular() {
		return nil, g, errors.New("file tidak ditemukan")
	}
	if !strings.HasSuffix(strings.ToLower(p), ".gguf") {
		return nil, g, errors.New("model chat harus berformat .gguf")
	}
	if reSplit.MatchString(strings.ToLower(p)) {
		return nil, g, errors.New("GGUF terpecah (-00001-of-...) belum didukung. Pakai file tunggal")
	}
	if g, err = ggufRead(p); err != nil {
		return nil, g, err
	}
	if g.Arch == "clip" || g.Arch == "mmproj" {
		return nil, g, errors.New("ini berkas proyektor vision (mmproj). Vision belum tersedia")
	}
	ctx := 4096.0
	if g.Ctx > 0 && g.Ctx < ctx {
		ctx = g.Ctx
	}
	total, avail := memInfo(memPath)
	need := lmNeed(float64(st.Size()), g, ctx)
	v, why := lmVerdict(need, total, avail)
	if a := runtime.GOARCH; a != "arm64" && a != "amd64" {
		v, why = "tidak", "llama.cpp hanya untuk perangkat 64-bit."
	}
	return M{"path": p, "file": filepath.Base(p), "size": float64(st.Size()), "arch": g.Arch, "name": g.Name, "maxCtx": g.Ctx, "ctx": ctx, "need": need, "verdict": v, "why": why}, g, nil
}

var reModelID = regexp.MustCompile(`[^a-z0-9._-]+`)

func sameDev(a, b string) bool {
	var x, y syscall.Stat_t
	return syscall.Stat(a, &x) == nil && syscall.Stat(b, &y) == nil && x.Dev == y.Dev
}

// lmAdd memindahkan (mv) file GGUF ke data/models dan mendaftarkannya.
func lmAdd(path string) (M, error) {
	info, _, err := lmCheck(path)
	if err != nil {
		return nil, err
	}
	if info["verdict"] == "tidak" {
		return nil, errors.New("perangkat diperkirakan tidak sanggup. " + gs(info["why"]))
	}
	src, err := fmSource(gs(info["path"]))
	if err != nil {
		return nil, err
	}
	lmMu.Lock()
	defer lmMu.Unlock()
	if err := os.MkdirAll(lmDir(), 0o700); err != nil {
		return nil, err
	}
	size := nf(info["size"])
	if !sameDev(src, lmDir()) && float64(diskFree(lmDir())) < size+100<<20 {
		return nil, errors.New("ruang penyimpanan Termux tidak cukup untuk memindahkan file ini")
	}
	base := strings.Trim(reModelID.ReplaceAllString(strings.ToLower(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src))), "-"), "-.")
	if base == "" {
		base = "model"
	}
	id := base
	for i := 2; lmFind(id) != nil || vFind(id) != nil; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	dst := filepath.Join(lmDir(), id+".gguf")
	if _, err := os.Lstat(dst); err == nil {
		return nil, errors.New("sudah ada file " + id + ".gguf di folder model")
	}
	if err := sysCmd("mv", "-n", "--", src, dst); err != nil {
		return nil, err
	}
	g, _ := ggufRead(dst)
	m := M{"cls": lmClass(g.Params, size), "think": g.Think, "params": g.Params, "id": id, "file": id + ".gguf", "origin": src, "size": size, "arch": info["arch"], "maxCtx": info["maxCtx"], "ctx": info["ctx"], "threads": float64(min(4, runtime.NumCPU()))}
	lmSave(append(lmModels(), m))
	return m, nil
}

// lmRemove mengembalikan file ke tempat asalnya (tidak menghapus apa pun).
func lmRemove(id string) (string, error) {
	lmMu.Lock()
	defer lmMu.Unlock()
	m := lmFind(id)
	if m == nil {
		return "", errors.New("model tidak ditemukan")
	}
	if !lm.stopIf(id) || !lmSide.stopIf(id) {
		return "", errors.New("model sedang menjawab. Tunggu selesai dulu")
	}
	src := filepath.Join(lmDir(), filepath.Base(gs(m["file"])))
	dst := gs(m["origin"])
	if _, err := os.Lstat(dst); dst == "" || err == nil || !dirExists(filepath.Dir(dst)) {
		dst = filepath.Join(homeDir(), id+".gguf")
	}
	if _, err := os.Lstat(dst); err == nil {
		return "", errors.New("tidak bisa mengembalikan: " + dst + " sudah ada")
	}
	if _, err := os.Stat(src); err == nil {
		if err := sysCmd("mv", "-n", "--", src, dst); err != nil {
			return "", err
		}
	} else {
		dst = ""
	}
	keep := []any{}
	for _, x := range lmModels() {
		if gs(gm(x)["id"]) != id {
			keep = append(keep, x)
		}
	}
	lmSave(keep)
	return dst, nil
}

// lmSettings: angka kosong = ikut pengaturan umum (Pengaturan > Parameter).
func lmSettings(b M) (M, error) {
	lmMu.Lock()
	defer lmMu.Unlock()
	ms := lmModels()
	for i, x := range ms {
		m := gm(x)
		if gs(m["id"]) != gs(b["id"]) {
			continue
		}
		n := cloneM(m)
		for k, lim := range map[string][2]float64{"ctx": {256, 131072}, "threads": {1, 32}, "temp": {0, 2}, "maxTokens": {16, 32768}, "repeat": {0.8, 2}} {
			v, has := b[k]
			if !has {
				continue
			}
			s := strings.TrimSpace(fmt.Sprint(v))
			if v == nil || s == "" {
				delete(n, k)
				continue
			}
			f, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
			if err != nil || !(f >= lim[0] && f <= lim[1]) {
				return nil, fmt.Errorf("%s harus antara %v dan %v", k, lim[0], lim[1])
			}
			n[k] = f
		}
		if c := nf(n["ctx"]); c > nf(m["ctx"]) { // konteks dinaikkan: cek lagi kesanggupan perangkat
			if g, err := ggufRead(filepath.Join(lmDir(), filepath.Base(gs(m["file"])))); err == nil {
				total, avail := memInfo(memPath)
				if v, why := lmVerdict(lmNeed(nf(m["size"]), g, c), total, avail); v == "tidak" {
					return nil, errors.New("konteks terlalu besar untuk perangkat ini. " + why)
				}
			}
		}
		if v, has := b["system"]; has {
			n["system"] = clipS(strings.TrimSpace(gs(v)), 4000)
		}
		ms[i] = n
		lmSave(ms)
		lm.stopIf(gs(b["id"])) // ctx/threads berlaku saat model dimuat ulang
		lmSide.stopIf(gs(b["id"]))
		return n, nil
	}
	return nil, errors.New("model tidak ditemukan")
}

// ---------- proses llama-server ----------
type lmRunT struct {
	mu          sync.Mutex
	cmd         *exec.Cmd
	id, url     string
	key         string
	busy        int
	ready, dead bool
	exit        chan struct{}
	log         *tailBuf
}

var lm, lmSide lmRunT // lmSide: khusus model pencatat memory berukuran kecil, supaya model chat tidak digusur

// lmSlot memilih proses untuk model id.
func lmSlot(id string) *lmRunT {
	mem := gm(at(cfg(), "memory"))
	if gs(mem["provider"]) != lmID || gs(mem["model"]) != id || gs(lmFind(id)["cls"]) != "kecil" {
		return &lm
	}
	if !lm.mu.TryLock() { // model utama sedang dimuat
		return &lmSide
	}
	defer lm.mu.Unlock()
	if lm.cmd == nil || lm.id == id {
		return &lm
	}
	return &lmSide
}

type tailBuf struct {
	mu sync.Mutex
	b  []byte
}

func (t *tailBuf) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if len(t.b) > 6000 {
		t.b = append([]byte(nil), t.b[len(t.b)-6000:]...)
	}
	return len(p), nil
}
func (t *tailBuf) String() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.b)
}

func (l *lmRunT) kill() { // l.mu terkunci
	if l.cmd != nil && l.cmd.Process != nil && !l.dead {
		l.cmd.Process.Kill()
		<-l.exit
	}
	l.cmd, l.id, l.ready = nil, "", false
}

// stopIf menghentikan proses bila sedang memuat model id ("" = model apa pun). false bila sedang dipakai.
func (l *lmRunT) stopIf(id string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if id != "" && l.id != id {
		return true
	}
	if l.busy > 0 {
		return false
	}
	l.kill()
	return true
}

func lmStopAll() { // saat server keluar
	for _, l := range []*lmRunT{&lm, &lmSide} {
		if l.mu.TryLock() { // sedang memuat: jangan menunggu; Pdeathsig mematikan llama-server saat Universe AI keluar
			l.kill()
			l.mu.Unlock()
		}
	}
}

func (l *lmRunT) start(m M) error { // l.mu terkunci
	bin, err := exec.LookPath(lmBin)
	if err != nil {
		return errors.New("runtime belum terpasang. Buka Pengaturan > Model lokal lalu Unduh runtime")
	}
	file := filepath.Join(lmDir(), filepath.Base(gs(m["file"])))
	if _, err := os.Stat(file); err != nil {
		return errors.New("file model tidak ditemukan di folder data")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	k := make([]byte, 16)
	rand.Read(k)
	l.key, l.url, l.log = hex.EncodeToString(k), "http://127.0.0.1:"+port, &tailBuf{}
	ctx, th := nf(m["ctx"]), nf(m["threads"])
	if ctx <= 0 {
		ctx = 4096
	}
	if th <= 0 {
		th = 4
	}
	cmd := exec.Command(bin, "-m", file, "-a", gs(m["id"]), "-c", strconv.Itoa(int(ctx)), "-t", strconv.Itoa(int(th)), "-np", "1", "--host", "127.0.0.1", "--port", port)
	cmd.Env = append(os.Environ(), "LLAMA_API_KEY="+l.key) // lewat env, bukan argumen
	cmd.Stdout, cmd.Stderr = l.log, l.log
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} // mati bersama Universe AI
	exit, started := make(chan struct{}), make(chan error, 1)
	l.cmd, l.id, l.ready, l.dead, l.exit = cmd, gs(m["id"]), false, false, exit
	go func() {
		runtime.LockOSThread() // Pdeathsig mengikuti thread pembuat
		err := cmd.Start()
		started <- err
		if err == nil {
			cmd.Wait()
		}
		close(exit)
	}()
	if err := <-started; err != nil {
		l.cmd, l.id = nil, ""
		return err
	}
	return nil
}

// acquire memastikan model id sudah dimuat dan menandainya dipakai. Panggil release sesudahnya.
// shortcut: satu model aktif dalam satu waktu; tambah banyak proses hanya bila RAM perangkat memang cukup.
func (l *lmRunT) acquire(ctx context.Context, id string) (url, key string, err error) {
	l.mu.Lock()
	defer l.mu.Unlock() // permintaan lain menunggu selama model dimuat
	if l.cmd != nil {
		select {
		case <-l.exit:
			l.dead, l.cmd, l.id, l.ready = true, nil, "", false
		default:
		}
	}
	if id == "" {
		id = l.id
	}
	if l.cmd == nil || l.id != id {
		if l.busy > 0 {
			return "", "", errors.New("model lokal lain sedang menjawab. Tunggu selesai dulu")
		}
		m := lmFind(id)
		if m == nil {
			return "", "", errors.New("model lokal tidak ditemukan")
		}
		l.kill()
		if err := l.start(m); err != nil {
			return "", "", err
		}
	}
	for deadline := time.Now().Add(5 * time.Minute); !l.ready; {
		select {
		case <-l.exit:
			tail := l.log.String()
			l.dead, l.cmd, l.id = true, nil, ""
			dlog("local-load", M{"id": id, "out": clipS(lastLines(tail, 30), 3000)})
			return "", "", errors.New("Model gagal dimuat. Biasanya RAM kurang atau file model rusak. Rinciannya ada di log.")
		case <-ctx.Done():
			return "", "", errors.New("dibatalkan saat memuat model") // proses dibiarkan lanjut memuat
		case <-time.After(150 * time.Millisecond):
		}
		if res, err := http.Get(l.url + "/health"); err == nil {
			res.Body.Close()
			l.ready = res.StatusCode == 200
		}
		if !l.ready && time.Now().After(deadline) {
			l.kill()
			return "", "", errors.New("model tidak selesai dimuat dalam 5 menit")
		}
	}
	l.busy++
	return l.url, l.key, nil
}

func (l *lmRunT) release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.busy > 0 {
		l.busy--
	}
}

func lastLines(s string, n int) string {
	a := strings.Split(strings.TrimSpace(s), "\n")
	if len(a) > n {
		a = a[len(a)-n:]
	}
	return strings.Join(a, " | ")
}

type relBody struct {
	io.ReadCloser
	once sync.Once
	l    *lmRunT
}

func (b *relBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.l.release)
	return err
}

// lmApply menempelkan pengaturan per model ke badan permintaan chat.
func lmApply(j M, m M) {
	for k, key := range map[string]string{"temp": "temperature", "maxTokens": "max_tokens", "repeat": "repeat_penalty"} {
		if v, ok := m[k]; ok {
			j[key] = v
		}
	}
	sys := gs(m["system"])
	if sys == "" {
		return
	}
	msgs := append([]any(nil), ga(j["messages"])...)
	if len(msgs) > 0 {
		if f := gm(msgs[0]); gs(f["role"]) == "system" {
			if s, ok := f["content"].(string); ok {
				n := cloneM(f)
				n["content"] = s + "\n\n" + sys
				msgs[0], j["messages"] = n, msgs
				return
			}
		}
	}
	j["messages"] = append([]any{M{"role": "system", "content": sys}}, msgs...)
}

// lmRoute dipanggil upReq untuk provider local: muat model, ganti alamat dan kunci. done() WAJIB dipanggil bila respons gagal.
func lmRoute(ctx context.Context, u string, bd []byte) (nu, key string, nb []byte, l *lmRunT) {
	var j M
	if len(bytes.TrimSpace(bd)) > 0 {
		if v, err := jdec(bd); err == nil {
			j, _ = v.(M)
		}
	}
	id := gs(j["model"])
	if l = &lm; id != "" {
		l = lmSlot(id)
	}
	base, key, err := l.acquire(ctx, id)
	if err != nil {
		throw("Model lokal: %v", err)
	}
	if m := lmFind(gs(j["model"])); m != nil && j["messages"] != nil {
		lmApply(j, m)
		if truthy(j["stream"]) {
			j["stream_options"] = M{"include_usage": true}
		}
		bd = jenc(j)
	}
	return strings.Replace(u, lmHost, base, 1), key, bd, l
}

// ---------- unduh runtime ----------
// Perintahnya tetap; klien hanya memilih nama paket set, tidak pernah mengirim perintah.
var lmPkgs = map[string]struct {
	steps []string
	found func() bool
	miss  string
}{
	"llama":   {[]string{"llama-cpp"}, func() bool { return whichBin(lmBin) != "" }, "paket terpasang tetapi llama-server tidak ditemukan"},
	"browser": {[]string{"x11-repo", "chromium"}, func() bool { return browserPath() != "" }, "paket terpasang tetapi browser tidak ditemukan"},
	"cactus":  {[]string{"nodejs-lts"}, cactReady, "mesin Cactus terunduh tetapi Node.js tidak ditemukan"},
	"voice": {nil, func() bool {
		return sherpaBin("sherpa-onnx-offline-tts") != "" && sherpaBin("sherpa-onnx-offline") != ""
	}, "arsip terunduh tetapi program sherpa-onnx tidak ada di dalamnya"},
}

var lmInst struct {
	sync.Mutex
	running   bool
	what, err string
	log       *tailBuf
}

func lmInstall(what string) error {
	set, ok := lmPkgs[what]
	if !ok {
		return errors.New("paket tidak dikenal")
	}
	if what == "cactus" && whichBin("node") != "" {
		set.steps = nil // Node.js sudah ada; jangan ganti dengan paket lain
	}
	pkg, err := exec.LookPath("pkg")
	if err != nil && set.steps != nil {
		return errors.New("perintah pkg tidak ada. Unduhan hanya jalan di Termux")
	}
	if what == "voice" && runtime.GOARCH != "arm64" {
		return errors.New("runtime suara hanya disiapkan untuk HP 64-bit (arm64)")
	}
	lmInst.Lock()
	defer lmInst.Unlock()
	if lmInst.running {
		if lmInst.what == what {
			return nil
		}
		return errors.New("unduhan lain masih berjalan. Tunggu selesai dulu")
	}
	lmInst.running, lmInst.what, lmInst.err, lmInst.log = true, what, "", &tailBuf{}
	buf := lmInst.log
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		var err error
		switch what {
		case "voice":
			err = sherpaInstall(ctx, buf)
		case "cactus":
			err = cactInstall(ctx, buf)
		}
		for i := 0; err == nil && i < len(set.steps); i++ {
			name := set.steps[i]
			cmd := exec.CommandContext(ctx, pkg, "install", "-y", name)
			cmd.Env = append(os.Environ(), "DEBIAN_FRONTEND=noninteractive")
			cmd.Stdout, cmd.Stderr = buf, buf
			cmd.WaitDelay = 5 * time.Second
			if err = cmd.Run(); err != nil {
				break
			}
		}
		lmInst.Lock()
		defer lmInst.Unlock()
		lmInst.running = false
		raw := ""
		if err != nil {
			raw, lmInst.err = err.Error(), "Unduhan gagal. Periksa internet dan ruang penyimpanan, lalu coba lagi. Rinciannya ada di log."
		} else if !set.found() {
			raw, lmInst.err = set.miss, set.miss
		}
		// Keluaran perintah hanya untuk log pengembang; GUI cukup animasi dan pesan galat singkat.
		dlog("install", M{"what": what, "ok": lmInst.err == "", "err": raw, "out": clipS(lastLines(buf.String(), 30), 3000)})
	}()
	return nil
}

func lmStatus() M {
	_, e1 := exec.LookPath(lmBin)
	_, e2 := exec.LookPath("pkg")
	total, avail := memInfo(memPath)
	lmInst.Lock()
	inst := M{"what": lmInst.what, "running": lmInst.running, "err": lmInst.err}
	lmInst.Unlock()
	active, busy := "", false
	if lm.mu.TryLock() { // TryLock: saat model sedang dimuat, status tidak ikut menunggu
		if lm.cmd != nil {
			select {
			case <-lm.exit:
			default:
				active, busy = lm.id, lm.busy > 0
			}
		}
		lm.mu.Unlock()
	}
	side := ""
	if lmSide.mu.TryLock() {
		if lmSide.cmd != nil {
			side = lmSide.id
		}
		lmSide.mu.Unlock()
	}
	return M{"side": side, "voices": voiceList(), "voiceReady": sherpaBin("sherpa-onnx-offline-tts") != "" && sherpaBin("sherpa-onnx-offline") != "", "voiceArch": runtime.GOARCH == "arm64", "cactReady": cactReady(),
		"installed": e1 == nil, "canInstall": e2 == nil, "install": inst, "models": append([]any{}, lmModels()...), "active": active, "busy": busy,
		"ramTotal": total, "ramAvail": avail, "diskFree": float64(diskFree(DATA))}
}

func localAPI(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		send(w, M{"error": "permintaan lintas situs ditolak"}, 403)
		return true
	}
	if !LOOPBACK {
		send(w, M{"error": noLoopback}, 403)
		return true
	}
	p, m := r.URL.Path, r.Method
	fail := func(err error) bool {
		if err != nil {
			send(w, M{"error": err.Error()}, 400)
		}
		return err != nil
	}
	if p == "/api/local" && m == "GET" {
		send(w, lmStatus())
		return true
	}
	if m != "POST" {
		return false
	}
	b := jbody(r)
	switch p {
	case "/api/local/install":
		what := gs(b["what"])
		if what == "" {
			what = "llama"
		}
		if !fail(lmInstall(what)) {
			send(w, lmStatus())
		}
	case "/api/local/check":
		info, _, err := lmCheck(gs(b["path"]))
		if !fail(err) {
			send(w, info)
		}
	case "/api/local/add":
		mm, err := lmAdd(gs(b["path"]))
		if !fail(err) {
			send(w, M{"model": mm, "provider": lmProvider()})
		}
	case "/api/local/remove":
		dst, err := lmRemove(gs(b["id"]))
		if !fail(err) {
			send(w, M{"movedTo": dst, "provider": lmProvider()})
		}
	case "/api/local/settings":
		mm, err := lmSettings(b)
		if !fail(err) {
			send(w, M{"model": mm})
		}
	case "/api/local/load":
		id := gs(b["id"])
		if id == "" || lmFind(id) == nil {
			fail(errors.New("model tidak ditemukan"))
			return true
		}
		_, _, err := lm.acquire(r.Context(), id)
		if !fail(err) {
			lm.release()
			send(w, lmStatus())
		}
	case "/api/local/voice/add":
		mm, err := vAddFiles(r.Context(), gs(b["use"]), pathList(b))
		if !fail(err) {
			send(w, M{"model": mm, "provider": lmProvider()})
		}
	case "/api/local/voice/check":
		send(w, vCheck(gs(b["use"]), pathList(b)))
	case "/api/local/voice/remove":
		dst, err := vRemove(gs(b["id"]))
		if !fail(err) {
			send(w, M{"movedTo": dst, "provider": lmProvider()})
		}
	case "/api/local/voice/settings":
		if !fail(vSettings(r.Context(), gs(b["id"]), gm(b["opts"]))) {
			send(w, lmStatus())
		}
	case "/api/local/stop":
		lmSide.stopIf("")
		if !lm.stopIf("") {
			fail(errors.New("model sedang menjawab"))
			return true
		}
		send(w, lmStatus())
	default:
		return false
	}
	return true
}
