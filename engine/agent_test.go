package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func caught(f func()) (msg string) {
	defer func() {
		if r := recover(); r != nil {
			msg = fmt.Sprint(r)
			if e, ok := r.(*E); ok {
				msg = e.msg
			}
		}
	}()
	f()
	return
}

func TestRank(t *testing.T) {
	r := rank
	if !(r("claude-opus-4") > r("gemini-2.5-pro") && r("gemini-2.5-pro") > r("gpt-4o") && r("gpt-4o") > r("gpt-4o-mini")) {
		t.Fatal("urutan rank salah")
	}
	if !(r("gpt-5") > r("gpt-5-mini") && r("mistral-7b") < r("mistral-large")) {
		t.Fatal("urutan rank salah (2)")
	}
}

func TestSwitch(t *testing.T) {
	for in, want := range map[string]bool{"HTTP 429 Too Many Requests": true, "You exceeded your current quota": true, "HTTP 401 Unauthorized — bad key": false} {
		if reSwitch.MatchString(in) != want {
			t.Errorf("%q", in)
		}
	}
}

func TestForeignCalls(t *testing.T) {
	for _, in := range []string{
		"<function=read_file>\n<parameter=path>\nindex.html\n</parameter>\n</function>\n\n<function=read_file>\n<parameter=path>\nstyle.css\n</parameter>\n</function>",
		"Saya baca dulu.\n\n<read_file path=\"index.html\" />\n<read_file path=\"style.css\" />",
	} {
		c := parseTools(in)
		if len(c) != 2 || c[0].name != "read_file" || c[0].attr("path") != "index.html" || c[1].attr("path") != "style.css" {
			t.Errorf("%q => %+v", in, c)
		}
		if s := stripTools(in); strings.Contains(s, "index.html") {
			t.Errorf("sisa: %q", s)
		}
	}
	if len(parseTools("<search></search> <input name=\"search\">")) != 0 {
		t.Error("HTML biasa dianggap alat")
	}
}

func TestParseTools(t *testing.T) {
	c := parseTools("ok <tool name=\"read_file\" path=\"a b.js\" /> lalu <tool name=\"write_file\" path=\"x\">\nisi\n</tool>")
	if len(c) != 2 || c[0].name != "read_file" || c[0].attr("path") != "a b.js" || c[1].body != "\nisi\n" {
		t.Fatalf("%+v", c)
	}
	if stripTools("a <tool name=\"x\" />b") != "a b" {
		t.Fatal("stripTools")
	}
	if len(parseTools(`Formulirnya: <input name="search" type="text"> selesai`)) != 0 {
		t.Fatal("HTML biasa disalahartikan")
	}
	if got := strings.TrimSpace(stripTools("Halo\n< | DSML | calls>\n< | DSML | invoke name=\"x\" />")); got != "Halo" {
		t.Fatalf("%q", got)
	}
}

func TestDSML(t *testing.T) {
	g := "< | DSML | calls>\n< | DSML | invoke name=\"read_file\" path=\"index.html\" start=\"1\" end=\"300\" />\n< | DSML | parameter name=\"read_file\" path=\"script.js\" start=\"1\" end=\"400\" />"
	c := parseTools(g)
	if len(c) != 2 || c[0].attr("path") != "index.html" || c[0].attr("end") != "300" || c[1].attr("path") != "script.js" {
		t.Fatalf("%+v", c)
	}
	full := "<｜DSML｜function_calls>\n<｜DSML｜invoke name=\"write_file\">\n<｜DSML｜parameter name=\"path\" string=\"true\">a.txt</｜DSML｜parameter>\n<｜DSML｜parameter name=\"content\" string=\"true\">halo\nbaris</｜DSML｜parameter>\n</｜DSML｜invoke>\n<｜DSML｜invoke name=\"run_command\">\n<｜DSML｜parameter name=\"command\" string=\"true\">echo hi</｜DSML｜parameter>\n</｜DSML｜invoke>"
	c = parseTools(full)
	if len(c) != 2 || c[0].attr("path") != "a.txt" || c[0].body != "halo\nbaris" || c[1].name != "run_command" || c[1].body != "echo hi" {
		t.Fatalf("%+v", c)
	}
	for _, v := range []string{
		"<｜DSML｜invoke name=\"run_command\">\n<｜DSML｜parameter name=\"command\" string=\"true\">\nwc -l a.js\n",
		"< | DSML | invoke name=\"run_command\">\ncommand: wc -l a.js\n",
		"<｜DSML｜invoke name=\"run_command\"><｜DSML｜parameter name=\"command\">wc -l a.js</｜DSML｜ parameter>",
	} {
		c = parseTools(v)
		if len(c) == 0 || c[0].body != "wc -l a.js" {
			t.Errorf("%q → %+v", v, c)
		}
	}
}

func TestInstallOf(t *testing.T) {
	for in, want := range map[string]string{
		"pkg install -y nodejs git":                "nodejs git",
		"cd x && npm install express && node a.js": "express",
		"python3 -m pip install requests":          "requests",
		"npm i":                                    "(dependensi proyek)",
		"echo pip install x; ls":                   "",
		"npm test":                                 "",
	} {
		if got := installOf(in); got != want {
			t.Errorf("%q: %q want %q", in, got, want)
		}
	}
}

func TestSelfSafe(t *testing.T) {
	for in, want := range map[string]string{
		`pkill -f "sleep 98765"; echo x`: `pkill -f "[s]leep 98765"; echo x`,
		`pkill -f 'node a.js'`:           `pkill -f '[n]ode a.js'`,
		`pgrep -af python`:               `pgrep -af [p]ython`,
		`pkill node`:                     `pkill node`,
	} {
		if got := selfSafe(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
}

func TestAutoYes(t *testing.T) {
	for in, want := range map[string]string{
		"pkg install git":    "pkg install -y git",
		"pkg install -y git": "pkg install -y git",
		"apt-get update":     "apt-get update",
	} {
		if got := autoYes(in); got != want {
			t.Errorf("%q → %q want %q", in, got, want)
		}
	}
}

func TestSafeURL(t *testing.T) {
	for _, u := range []string{"http://192.168.1.5/", "http://localhost:3000", "file:///etc/passwd", "http://[::1]/"} {
		if caught(func() { safeUrl(u) }) == "" {
			t.Errorf("harus ditolak: %s", u)
		}
	}
	if safeUrl("https://example.com/a").Host != "example.com" {
		t.Fatal("host")
	}
	t.Setenv("UNIVERSE_ALLOW_LOCAL_FETCH", "1")
	if caught(func() { safeUrl("http://localhost:3000") }) != "" {
		t.Fatal("env harus mengizinkan")
	}
}

func TestFixLeak(t *testing.T) {
	in := "Perbaiki.\n<tool name=\"edit_file\" path=\"a.css\">\n<old>\nx { a: 1 }\n</tool>\n<new>\nx { a: 2 }\n</tool>\n</tool>\n<tool name=\"read_file\" path=\"b.js\" />"
	cs := parseTools(in)
	if len(cs) != 2 {
		t.Fatalf("butuh 2 panggilan, dapat %d", len(cs))
	}
	o, n, ok := editOf(cs[0])
	if !ok || !strings.Contains(o, "a: 1") || strings.Contains(o, "a: 2") || !strings.Contains(n, "a: 2") || strings.Contains(n, "tool") {
		t.Fatalf("old=%q new=%q ok=%v", o, n, ok)
	}
	if cs[1].attr("path") != "b.js" {
		t.Fatal("panggilan kedua hilang")
	}
	// format benar tidak boleh berubah
	ok2 := parseTools("<tool name=\"edit_file\" path=\"a\"><old>p</old><new>q</new></tool>")
	if o2, n2, k := editOf(ok2[0]); !k || o2 != "p" || n2 != "q" {
		t.Fatalf("format benar rusak: %q %q", o2, n2)
	}
}

func TestCleanPart(t *testing.T) {
	in := "<tool name=\"edit_file\" path=\"i.html\"><old>  <p id=\"s\"></p>\n</tool_file_content></old><new>  <p id=\"s\" hidden></p>\n</tool_file_content>\n<tool name=\"view_page\" path=\"i.html\" /></new></tool>"
	cs := parseTools(in)
	o, n, ok := editOf(cs[0])
	if !ok || strings.Contains(o, "tool") || strings.Contains(n, "tool") || !strings.Contains(n, "hidden") {
		t.Fatalf("old=%q new=%q", o, n)
	}
}

func TestLogFindings(t *testing.T) {
	// Nemotron: name tanpa kutip + </tool> berlebih
	cs := parseTools("<tool name=\"system_info\" />\n</tool>\n<tool name=list_dir path=\".\" />\n</tool>\n<tool name=view_page path=\"index.html\" question=\"cek\" />")
	if len(cs) != 3 || cs[1].attr("name") != "list_dir" || cs[1].attr("path") != "." || cs[2].attr("name") != "view_page" {
		t.Fatalf("parse: %+v", cs)
	}
	// label contoh dari prompt tidak boleh masuk ke berkas
	if got := reFileHdr.ReplaceAllString("FULL FILE CONTENT\n<!DOCTYPE html>\n<p>x</p>", ""); !strings.HasPrefix(got, "<!DOCTYPE html>") {
		t.Fatalf("header tidak terbuang: %q", got)
	}
	if got := reFileHdr.ReplaceAllString("<!DOCTYPE html>\nFULL FILE CONTENT di teks", ""); !strings.Contains(got, "FULL FILE CONTENT di teks") {
		t.Fatal("teks isi berkas tidak boleh disentuh")
	}
	if why("HTTP 400 Bad Request — Tool choice is none, but model called a tool") != "model tidak cocok dengan Incode (memanggil alat bawaan)" {
		t.Fatal("alasan gpt-oss")
	}
}

func qTest(t *testing.T, rules []any, es []qEnt) {
	t.Helper()
	cfgMu.Lock()
	cfgRoot = M{"providers": []any{}, "settings": M{"quota": M{"rules": rules}}}
	cfgMu.Unlock()
	qMu.Lock()
	qInit, qLog = true, es
	qMu.Unlock()
	balMu.Lock()
	balC = map[string]M{}
	balMu.Unlock()
	qlMu.Lock()
	qLive = map[string]M{}
	qlMu.Unlock()
}

func TestQuotaMeters(t *testing.T) {
	now := time.Now()
	ago := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	es := []qEnt{
		{T: ago(2 * time.Hour), P: "a", M: "m1", I: 400000, O: 100000}, // di dalam 7 hari
		{T: ago(8 * 24 * time.Hour), P: "a", M: "m1", I: 900000, O: 0}, // di luar 7 hari
		{T: ago(10 * time.Minute), P: "a", M: "m2", I: 1000, O: 500},   // model lain
		{T: ago(5 * time.Minute), P: "a", M: "m2", NU: true},           // tanpa data token
		{T: ago(5 * time.Minute), P: "b", M: "m1", I: 999999, O: 0},    // provider lain
	}
	qTest(t, []any{
		M{"id": "r1", "provider": "a", "scope": "provider", "unit": "token", "limit": 1000000.0, "period": "7d"},
		M{"id": "r2", "provider": "a", "scope": "model", "model": "m2", "unit": "request", "limit": 4.0, "period": "24h"},
		M{"id": "r3", "provider": "a", "scope": "each", "unit": "token", "limit": 2000.0, "period": "hour"},
	}, es)
	rs := qRules("a")
	if len(rs) != 3 {
		t.Fatalf("aturan: %d", len(rs))
	}
	m := qCalc(es, rs[0], "", now)
	if m.Used != 501500 || m.Pct < 50 || m.Pct > 51 || m.Unknown != 1 || !m.Rolling || m.Reset.IsZero() {
		t.Fatalf("meter 7d: %+v", m)
	}
	if m := qCalc(es, rs[1], "m2", now); m.Used != 2 || m.Left != 2 { // 2 permintaan m2, token tak diketahui tetap dihitung sebagai permintaan
		t.Fatalf("meter request: %+v", m)
	}
	each := qMetersFor(es, rs[2], now) // jendela 1 jam: hanya m2 yang aktif; m1 (2 jam lalu) tidak muncul
	if len(each) != 1 || each[0].Model != "m2" || each[0].Used != 1500 || each[0].Unknown != 1 {
		t.Fatalf("each: %+v", each)
	}
	st, rs2, roll := qWindow("day", now)
	if roll || !rs2.After(now) || st.After(now) {
		t.Fatal("jendela hari")
	}
	if _, r, _ := qWindow("dayutc", now); r.UTC().Hour() != 0 {
		t.Fatal("reset UTC harus 00:00")
	}
}

func TestQuotaLow(t *testing.T) {
	now := time.Now()
	es := []qEnt{{T: now.Add(-time.Minute).UnixMilli(), P: "a", M: "m1", I: 850000, O: 50000}}
	rule := M{"id": "r", "provider": "a", "scope": "provider", "unit": "token", "limit": 1000000.0, "period": "7d"}
	qTest(t, []any{rule}, es)
	v := quotaLow("a", "m1", 6000, 2000, 90)
	if !v.Low || v.Hard || v.Until.IsZero() { // 90% = ambang, belum habis
		t.Fatalf("90%%: %+v", v)
	}
	if quotaLow("a", "m1", 6000, 2000, 95).Low {
		t.Fatal("90% di bawah ambang 95 dan sisa 100rb masih cukup")
	}
	if quotaLow("zzz", "m1", 6000, 2000, 90).Low {
		t.Fatal("provider tanpa aturan tidak boleh dianggap habis")
	}
	qTest(t, []any{rule}, append(es, qEnt{T: now.UnixMilli(), P: "a", M: "m1", I: 100000}))
	if v := quotaLow("a", "m1", 6000, 2000, 99); !v.Low || !v.Hard {
		t.Fatalf("100%%: %+v", v)
	}
	// header provider: sisa token kecil dan reset masih jauh => rendah; reset dekat => tunggu saja
	qTest(t, nil, nil)
	h := http.Header{}
	h.Set("x-ratelimit-remaining-tokens", "500")
	h.Set("x-ratelimit-reset-tokens", "10m0s")
	liveSet("a", "m1", "", h)
	if v := quotaLow("a", "m1", 6000, 2000, 90); !v.Low || v.Until.IsZero() {
		t.Fatalf("header: %+v", v)
	}
	h.Set("x-ratelimit-reset-tokens", "7.5s")
	liveSet("a", "m1", "", h)
	if quotaLow("a", "m1", 6000, 2000, 90).Low {
		t.Fatal("reset 7 detik: tidak perlu ganti model")
	}
	// saldo habis dari API provider
	qTest(t, nil, nil)
	balMu.Lock()
	balC["a"] = M{"avail": false, "at": float64(now.UnixMilli())}
	balMu.Unlock()
	if v := quotaLow("a", "m1", 6000, 2000, 90); !v.Low || !v.Hard {
		t.Fatalf("saldo: %+v", v)
	}
}

func TestParseReset(t *testing.T) {
	now := time.Now()
	for in, want := range map[string]time.Duration{"2m59.56s": 179560 * time.Millisecond, "7.66s": 7660 * time.Millisecond, "1d2h": 26 * time.Hour, "120": 120 * time.Second, "250ms": 250 * time.Millisecond} {
		got, ok := parseReset(in, now)
		if !ok || got.Sub(now) < want-time.Millisecond || got.Sub(now) > want+time.Millisecond {
			t.Errorf("%s: %v %v", in, got.Sub(now), ok)
		}
	}
	if _, ok := parseReset("bukan durasi", now); ok {
		t.Error("teks bebas tidak boleh dianggap durasi")
	}
}
