package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// M: objek JSON dinamis. Dipakai di mana-mana karena config/chat memuat field yang tidak kita kenal dan harus tetap utuh.
type M = map[string]any

// E: galat yang sampai ke pengguna. throw memakai panic supaya alur kode tetap pendek seperti `throw` di JS; try/recover menangkapnya.
type E struct {
	msg   string
	code  int
	extra M
}

func (e *E) Error() string { return e.msg }
func throw(f string, a ...any) {
	panic(&E{msg: fmt.Sprintf(f, a...)})
}
func must(err error) {
	if err != nil {
		panic(&E{msg: err.Error()})
	}
}
func try(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			switch v := r.(type) {
			case error:
				err = v
			default:
				err = fmt.Errorf("%v", v)
			}
		}
	}()
	f()
	return
}

// safe: goroutine buatan sendiri tidak boleh menjatuhkan server karena satu panic.
func safe(f func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				fmt.Fprintln(os.Stderr, "[panic]", r)
			}
		}()
		f()
	}()
}

// ---------- JSON ----------
func jenc(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return bytes.TrimRight(b.Bytes(), "\n")
}
func jdec(b []byte) (any, error) {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return nil, err
	}
	if d.More() {
		return nil, errors.New("data berlebih setelah JSON")
	}
	return v, nil
}
func gs(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(x)
	}
	return ""
}
func gm(v any) M { m, _ := v.(M); return m }
func ga(v any) []any {
	a, _ := v.([]any)
	return a
}
func nf(v any) float64 {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()
		if err != nil {
			return math.NaN()
		}
		return f
	case float64:
		return x
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case string:
		s := strings.TrimSpace(x)
		if s == "" {
			return 0
		}
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return math.NaN()
		}
		return f
	case bool:
		if x {
			return 1
		}
		return 0
	case nil:
		return 0
	}
	return math.NaN()
}

// num: nilai angka opsional seperti num() di JS: kosong/null/bukan angka = tidak diisi.
func num(v any) (float64, bool) {
	if v == nil {
		return 0, false
	}
	if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
		return 0, false
	}
	f := nf(v)
	if math.IsNaN(f) {
		return 0, false
	}
	return f, true
}
func setNum(m M, k string, v any) {
	if f, ok := num(v); ok {
		m[k] = f
	}
}
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case json.Number:
		f := nf(x)
		return f != 0 && !math.IsNaN(f)
	case float64:
		return x != 0 && !math.IsNaN(x)
	case int:
		return x != 0
	case int64:
		return x != 0
	}
	return true
}

// at: ambil nilai bersarang dari M/[]any; kunci string atau indeks int; hilang = nil.
func at(v any, ks ...any) any {
	for _, k := range ks {
		switch x := k.(type) {
		case string:
			m, ok := v.(M)
			if !ok {
				return nil
			}
			v = m[x]
		case int:
			a, ok := v.([]any)
			if !ok || x < 0 || x >= len(a) {
				return nil
			}
			v = a[x]
		}
	}
	return v
}
func cloneM(m M) M {
	n := make(M, len(m)+2)
	for k, v := range m {
		n[k] = v
	}
	return n
}
func now() int64 { return time.Now().UnixMilli() }
func clipS(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
func lastN(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[len(r)-n:])
}
func b36(n int64) string { return strconv.FormatInt(n, 36) }
func rnd36(n int) string {
	const a = "0123456789abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, n)
	t := time.Now().UnixNano()
	for i := range b {
		t = t*6364136223846793005 + 1442695040888963407
		b[i] = a[(uint64(t)>>33)%36]
	}
	return string(b)
}

// ---------- pengaturan lingkungan ----------
var (
	PORT     = 8787
	HOST     = "127.0.0.1"
	ROOT     string
	PUB      string
	LOGO     string
	DATA     string
	BOOT     = b36(now())
	CFGF     string
	IDXF     string
	CHATS    string
	LOOPBACK bool
)

// ---------- penyimpanan ----------
// Berkas rusak melempar galat (bukan diam-diam dianggap kosong) supaya data tidak tertimpa.
func rd(f string, def any) any {
	b, err := os.ReadFile(f)
	if err != nil {
		if os.IsNotExist(err) {
			return def
		}
		must(err)
	}
	v, err := jdec(b)
	if err != nil {
		throw("%s: %v", filepath.Base(f), err)
	}
	return v
}

var (
	wmu     sync.Mutex // satu penulisan berkas pada satu waktu (nama .tmp sama)
	cfgMu   sync.RWMutex
	cfgRoot M // snapshot config yang tidak pernah diubah di tempat: pembaca aman tanpa kunci; penulis membuat salinan
	idxMu   sync.Mutex
	idx     = M{}
)

func wr(f string, o any) {
	wmu.Lock()
	defer wmu.Unlock()
	b := jenc(o)
	must(os.WriteFile(f+".tmp", b, 0o600))
	must(os.Rename(f+".tmp", f))
	if f == CFGF {
		if m, ok := o.(M); ok {
			cfgMu.Lock()
			cfgRoot = m
			cfgMu.Unlock()
		}
	}
}
func cf(id string) string { return filepath.Join(CHATS, id+".json") }
func meta(c M) M {
	t := gs(c["title"])
	if t == "" {
		t = "Chat"
	}
	u := c["updated"]
	if !truthy(u) {
		u = now()
	}
	return M{"id": c["id"], "title": t, "updated": u}
}
func partText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []any:
		var p []string
		for _, x := range v {
			switch y := x.(type) {
			case string:
				if y != "" {
					p = append(p, y)
				}
			case M:
				if t, ok := y["text"].(string); ok && t != "" {
					p = append(p, t)
				}
			}
		}
		return strings.Join(p, "\n")
	}
	return ""
}
func loadIdx() {
	if v, ok := rd(IDXF, nil).(M); ok {
		idx = v
		return
	}
	idx = M{}
	es, _ := os.ReadDir(CHATS)
	for _, e := range es {
		if strings.HasSuffix(e.Name(), ".json") {
			if c, ok := rd(filepath.Join(CHATS, e.Name()), nil).(M); ok && gs(c["id"]) != "" {
				idx[gs(c["id"])] = meta(c)
			}
		}
	}
}
func cfg() M {
	cfgMu.RLock()
	c := cfgRoot
	cfgMu.RUnlock()
	if c != nil {
		return c
	}
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if cfgRoot == nil {
		if m, ok := rd(CFGF, nil).(M); ok {
			cfgRoot = m
		} else {
			cfgRoot = M{"providers": []any{}}
		}
	}
	return cfgRoot
}

var pfields = []string{"id", "name", "type", "baseUrl", "apiKey", "models", "headers", "body"}

func hint(k any) string {
	s := []rune(gs(k))
	if len(s) == 0 {
		return ""
	}
	if len(s) > 4 {
		s = s[len(s)-4:]
	}
	return "…" + string(s)
}
func maskKey(o M) M {
	n := cloneM(o)
	k := n["apiKey"]
	delete(n, "apiKey")
	n["keyHint"] = hint(k)
	return n
}
func mask(c M) M {
	n := cloneM(c)
	if s := gm(c["search"]); s != nil && truthy(c["search"]) {
		n["search"] = maskKey(s)
	}
	ps := []any{}
	for _, p := range ga(c["providers"]) {
		ps = append(ps, maskKey(gm(p)))
	}
	if l := lmProvider(); l != nil {
		ps = append(ps, l)
	}
	n["providers"] = ps
	return n
}
func saveCfg(b M) {
	old := ga(cfg()["providers"])
	findOld := func(id any) M {
		for _, o := range old {
			if om := gm(o); om != nil && om["id"] == id {
				return om
			}
		}
		return nil
	}
	provs := []any{}
	for _, pv := range ga(b["providers"]) {
		p := gm(pv)
		if p["id"] == lmID {
			continue // milik server (data/local.json), bukan bagian config
		}
		q := M{}
		for _, k := range pfields {
			if v, ok := p[k]; ok {
				q[k] = v
			}
		}
		o := findOld(p["id"])
		if _, ok := q["apiKey"]; !ok {
			q["apiKey"] = gs(o["apiKey"]) // tidak dikirim = pertahankan key lama
		}
		// hasil scan yang lebih baru di server (scan latar belakang) tidak boleh tertimpa salinan lama dari browser
		was := map[string]M{}
		for _, m := range ga(o["models"]) {
			if mm := gm(m); mm != nil {
				if s := gm(mm["scan"]); s != nil {
					was[gs(mm["id"])] = s
				}
			}
		}
		ms := []any{}
		for _, m := range ga(q["models"]) {
			mm := gm(m)
			if w := was[gs(mm["id"])]; w != nil && nf(w["v"]) == scanVer && nf(w["at"]) > nf(at(mm, "scan", "at")) {
				mm = cloneM(mm)
				mm["scan"] = w
			}
			ms = append(ms, mm)
		}
		if _, ok := q["models"]; ok || len(ms) > 0 {
			q["models"] = ms
		} else {
			q["models"] = []any{}
		}
		provs = append(provs, q)
	}
	n := cloneM(b)
	n["providers"] = provs
	if s := gm(b["search"]); s != nil {
		s = cloneM(s)
		delete(s, "keyHint")
		if _, ok := s["apiKey"]; !ok {
			s["apiKey"] = gs(gm(cfg()["search"])["apiKey"])
		}
		n["search"] = s
	}
	wr(CFGF, n)
}

// setScan: simpan hasil scan satu model tanpa mengubah snapshot lama (salin jalur yang berubah).
var scanT *time.Timer

func setScan(pid, mid string, r M) {
	cfgMu.Lock()
	defer cfgMu.Unlock()
	if cfgRoot == nil {
		return
	}
	old := cfgRoot
	provs := append([]any(nil), ga(old["providers"])...)
	for i, p := range provs {
		pm := gm(p)
		if gs(pm["id"]) != pid {
			continue
		}
		ms := append([]any(nil), ga(pm["models"])...)
		for j, m := range ms {
			if mm := gm(m); gs(mm["id"]) == mid {
				nm := cloneM(mm)
				nm["scan"] = r
				ms[j] = nm
			}
		}
		np := cloneM(pm)
		np["models"] = ms
		provs[i] = np
	}
	nr := cloneM(old)
	nr["providers"] = provs
	cfgRoot = nr
}
