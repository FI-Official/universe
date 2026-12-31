// Deteksi batas otomatis per provider. Setiap angka berasal dari provider itu sendiri:
//
//	header jawaban (OpenAI, Anthropic, Groq, xAI, Mistral, Meta), API batas/akun (Qwen, OpenRouter),
//	atau isi galat 429 (Gemini, dan jeda tunggu untuk provider lain). Yang tidak disediakan provider tidak dikarang.
//
// Disimpan per model di data/limits.json, karena batas tiap model berbeda.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

func provKind(base string) string {
	u, err := url.Parse(base)
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	for _, k := range [][2]string{
		{"api.openai.com", "openai"}, {"api.anthropic.com", "anthropic"}, {"generativelanguage.googleapis.com", "gemini"},
		{"deepseek.com", "deepseek"}, {"aliyuncs.com", "qwen"}, {"moonshot.ai", "kimi"}, {"moonshot.cn", "kimi"},
		{"api.meta.ai", "meta"}, {"api.llama.com", "llama-lama"}, {"api.x.ai", "xai"}, {"api.mistral.ai", "mistral"},
		{"api.perplexity.ai", "perplexity"}, {"openrouter.ai", "openrouter"}, {"api.groq.com", "groq"}, {"integrate.api.nvidia.com", "nvidia"},
	} {
		if h == k[0] || strings.HasSuffix(h, "."+k[0]) {
			return k[1]
		}
	}
	return ""
}

// aturan tiap provider dari dokumentasi/sumber publik (dicek 27 Des 2026). Ini keterangan, bukan angka dari akun pengguna.
var limNotes = map[string]string{
	"openai":     "Batas berbeda tiap model, berlaku per organisasi dan proyek, dan naik sesuai tier pemakaian.",
	"anthropic":  "Diukur per menit untuk permintaan, token masukan, dan token keluaran, berbeda tiap kelas model.",
	"gemini":     "Google tidak mengirim sisa kuota pada jawaban biasa. Angka batas baru terbaca saat batas terlampaui (galat 429).",
	"deepseek":   "DeepSeek membatasi permintaan serentak, bukan per menit: deepseek-flash 2500, deepseek-v4-pro 500. Saldo dibaca dari API.",
	"qwen":       "Batas tiap model dibaca dari API Model Studio, tanpa memakai token.",
	"kimi":       "Tingkat batas mengikuti total isi ulang. Angka RPM dan TPM hanya bisa dibaca dengan Admin Key, jadi yang terbaca di sini saldo.",
	"meta":       "Batas berlaku per tim dan per model.",
	"llama-lama": "Llama API (api.llama.com) sudah ditutup Meta sejak 6 Juli 2026. Hapus provider ini lalu tambahkan lagi Meta Llama.",
	"xai":        "Batas berbeda tiap model (permintaan dan token) dan naik sesuai total belanja.",
	"mistral":    "Bila batas permintaan per menit terbaca 0, model itu tidak tersedia di paket Anda.",
	"perplexity": "Perplexity tidak mengirim sisa kuota dan tidak punya API saldo. Yang terbaca hanya jeda tunggu saat kena batas.",
	"openrouter": "Model berakhiran :free dibatasi 20 permintaan per menit. Sisa harian dan saldo dibaca dari API.",
	"groq":       "Permintaan dihitung per hari, token per menit, berbeda tiap model.",
	"nvidia":     "Akun gratis umumnya 40 permintaan per menit (angka dari forum resmi NVIDIA, tidak bisa dibaca dari akun).",
}

// cara mendeteksi batas satu model: "call" = satu permintaan kecil untuk membaca header, "api" = gratis, "" = tidak bisa diminta.
func limProbeKind(kind string) string {
	switch kind {
	case "openai", "anthropic", "groq", "xai", "mistral", "meta":
		return "call"
	case "qwen":
		return "api"
	}
	return ""
}

// ---------- simpanan ----------
var (
	qlMu   sync.Mutex
	qLive  map[string]M // "provider\x00model"
	reDur  = regexp.MustCompile(`([\d.]+)(ms|[smhd])`)
	reWork = regexp.MustCompile(`^[A-Za-z0-9-]{1,80}$`)
)

func limFile() string { return filepath.Join(DATA, "limits.json") }

func limLoad() { // qlMu harus terkunci
	if qLive != nil {
		return
	}
	qLive = map[string]M{}
	if DATA == "" {
		return
	}
	if b, err := os.ReadFile(limFile()); err == nil {
		_ = json.Unmarshal(b, &qLive)
		if qLive == nil {
			qLive = map[string]M{}
		}
	}
}

// limPut menggabungkan baris baru (kunci: jenis+periode) dan kunci penjaga ke data model itu.
func limPut(id, model string, rows []any, extra M) {
	if id == "" || (len(rows) == 0 && len(extra) == 0) {
		return
	}
	qlMu.Lock()
	defer qlMu.Unlock()
	limLoad()
	key := id + "\x00" + model
	o := cloneM(qLive[key])
	if o == nil {
		o = M{}
	}
	merged, seen := []any{}, map[string]bool{}
	for _, rv := range rows {
		gm(rv)["at"] = float64(time.Now().UnixMilli())
	}
	for _, l := range [][]any{rows, ga(o["rows"])} {
		for _, rv := range l {
			r := gm(rv)
			if k := gs(r["metric"]) + "|" + gs(r["period"]); !seen[k] {
				seen[k] = true
				merged = append(merged, r)
			}
		}
	}
	o["rows"], o["at"] = merged, float64(time.Now().UnixMilli())
	for k, v := range extra {
		o[k] = v
	}
	qLive[key] = o
	if DATA != "" {
		b, _ := json.Marshal(qLive)
		if os.WriteFile(limFile()+".tmp", b, 0o600) == nil {
			_ = os.Rename(limFile()+".tmp", limFile())
		}
	}
}

func liveGet(id, model string) M {
	qlMu.Lock()
	defer qlMu.Unlock()
	limLoad()
	if l := qLive[id+"\x00"+model]; l != nil {
		return cloneM(l)
	}
	return nil
}

func limModels(id string) M {
	qlMu.Lock()
	defer qlMu.Unlock()
	limLoad()
	out := M{}
	for k, v := range qLive {
		if m, ok := strings.CutPrefix(k, id+"\x00"); ok {
			out[m] = cloneM(v)
		}
	}
	return out
}

// ---------- header ----------
func parseReset(v string, now time.Time) (time.Time, bool) {
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, true
	}
	if d, err := time.ParseDuration(v); err == nil {
		return now.Add(d), true
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return now.Add(time.Duration(f * float64(time.Second))), true
	}
	var tot time.Duration
	g := reDur.FindAllStringSubmatch(v, -1)
	for _, m := range g {
		f, _ := strconv.ParseFloat(m[1], 64)
		u := map[string]time.Duration{"ms": time.Millisecond, "s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}[m[2]]
		tot += time.Duration(f * float64(u))
	}
	return now.Add(tot), len(g) > 0
}

// nama header: batas, sisa, reset
var limHdr = []struct{ metric, period, lim, left, reset string }{
	{"request", "", "x-ratelimit-limit-requests", "x-ratelimit-remaining-requests", "x-ratelimit-reset-requests"},
	{"token", "", "x-ratelimit-limit-tokens", "x-ratelimit-remaining-tokens", "x-ratelimit-reset-tokens"},
	{"project", "", "x-ratelimit-limit-project-tokens", "x-ratelimit-remaining-project-tokens", "x-ratelimit-reset-project-tokens"},
	{"request", "minute", "anthropic-ratelimit-requests-limit", "anthropic-ratelimit-requests-remaining", "anthropic-ratelimit-requests-reset"},
	{"token", "minute", "anthropic-ratelimit-tokens-limit", "anthropic-ratelimit-tokens-remaining", "anthropic-ratelimit-tokens-reset"},
	{"input", "minute", "anthropic-ratelimit-input-tokens-limit", "anthropic-ratelimit-input-tokens-remaining", "anthropic-ratelimit-input-tokens-reset"},
	{"output", "minute", "anthropic-ratelimit-output-tokens-limit", "anthropic-ratelimit-output-tokens-remaining", "anthropic-ratelimit-output-tokens-reset"},
	{"request", "minute", "x-ratelimit-limit-req-minute", "x-ratelimit-remaining-req-minute", ""},
	{"token", "minute", "x-ratelimit-limit-tokens-minute", "x-ratelimit-remaining-tokens-minute", ""},
	{"token", "month", "x-ratelimit-limit-tokens-month", "x-ratelimit-remaining-tokens-month", ""},
}

func limRows(kind string, h http.Header, now time.Time) []any {
	rows := []any{}
	for _, s := range limHdr {
		r := M{"metric": s.metric, "period": s.period}
		if kind == "groq" { // dokumentasi Groq: permintaan = per hari, token = per menit
			r["period"] = map[string]string{"request": "day", "token": "minute"}[s.metric]
		}
		if f, err := strconv.ParseFloat(h.Get(s.lim), 64); err == nil {
			r["limit"] = f
		}
		if f, err := strconv.ParseFloat(h.Get(s.left), 64); err == nil {
			r["left"] = f
		}
		if r["limit"] == nil && r["left"] == nil {
			continue
		}
		if v := h.Get(s.reset); s.reset != "" && v != "" {
			if t, ok := parseReset(v, now); ok {
				r["reset"] = float64(t.UnixMilli())
			}
		}
		rows = append(rows, r)
	}
	return rows
}

// liveSet menyimpan header batas dari sebuah panggilan (juga dari jawaban galat 429).
func liveSet(id, model, kind string, h http.Header) {
	now := time.Now()
	rows := limRows(kind, h, now)
	if len(rows) == 0 {
		return
	}
	g := M{} // kunci yang dibaca penjaga kuota
	rateInfo(h, g)
	for k, hs := range map[string][]string{
		"rpmReset": {"x-ratelimit-reset-requests", "anthropic-ratelimit-requests-reset"},
		"tpmReset": {"x-ratelimit-reset-tokens", "anthropic-ratelimit-tokens-reset", "anthropic-ratelimit-input-tokens-reset"},
	} {
		g[k] = nil
		for _, hk := range hs {
			if v := h.Get(hk); v != "" {
				if t, ok := parseReset(v, now); ok {
					g[k] = float64(t.UnixMilli())
					break
				}
			}
		}
	}
	limPut(id, model, rows, g)
}

// ---------- galat 429 ----------
// lim429: Gemini menyebut kuota yang terlampaui (QuotaFailure + RetryInfo); provider lain cukup dicatat jeda tunggunya.
func lim429(id, model string, h http.Header, body []byte) {
	now, rows, wait := time.Now(), []any{}, time.Duration(0)
	var j any
	_ = json.Unmarshal(body, &j)
	if a, ok := j.([]any); ok && len(a) > 0 { // endpoint streaming Gemini membungkusnya dalam array
		j = a[0]
	}
	for _, dv := range ga(at(j, "error", "details")) {
		d := gm(dv)
		if t, err := time.ParseDuration(gs(d["retryDelay"])); err == nil {
			wait = t
		}
		for _, vv := range ga(d["violations"]) {
			v := gm(vv)
			q := gs(v["quotaId"])
			lim, err := strconv.ParseFloat(fmt.Sprint(v["quotaValue"]), 64)
			if err != nil || q == "" {
				continue
			}
			r := M{"metric": "request", "period": "", "limit": lim, "left": 0.0}
			if strings.Contains(q, "Token") {
				r["metric"] = "token"
			}
			switch {
			case strings.Contains(q, "PerDay"):
				r["period"] = "day"
			case strings.Contains(q, "PerMinute"):
				r["period"] = "minute"
			}
			if m := gs(at(v, "quotaDimensions", "model")); m != "" {
				model = m
			}
			rows = append(rows, r)
		}
	}
	if s, err := strconv.ParseFloat(h.Get("retry-after"), 64); err == nil {
		wait = time.Duration(s * float64(time.Second))
	}
	for _, rv := range rows {
		if r := gm(rv); r["period"] == "minute" && wait > 0 {
			r["reset"] = float64(now.Add(wait).UnixMilli())
		}
	}
	e := M{"hit": float64(now.UnixMilli())}
	if wait > 0 {
		e["retryAt"] = float64(now.Add(wait).UnixMilli())
	}
	limPut(id, model, rows, e)
}

func limReqModel(u string, bd []byte) string {
	if g := reMdl.FindStringSubmatch(u); g != nil { // Gemini: model ada di URL
		return g[1]
	}
	var j struct{ Model string }
	_ = json.Unmarshal(bd, &j)
	return j.Model
}

// ---------- minta data satu model ----------
// limQwen: GET /api/v1/models/limits (dokumentasi Alibaba "List model quotas"). Host workspace bila ID-nya diisi.
func limQwen(ctx context.Context, p *Prov, model string) {
	u, err := url.Parse(p.Base)
	must(err)
	org := u.Scheme + "://" + u.Host
	if ws := gs(at(cfg(), "settings", "quota", "workspace", p.ID)); ws != "" {
		if !reWork.MatchString(ws) { // dipakai membentuk host yang menerima API key
			throw("Workspace ID hanya boleh huruf, angka, dan tanda hubung")
		}
		org = "https://" + ws + ".ap-southeast-1.maas.aliyuncs.com"
	}
	j := readJSON(up(ctx, p, org+"/api/v1/models/limits?model="+url.QueryEscape(model)))
	sec := map[float64]string{1: "second", 60: "minute", 3600: "hour", 86400: "day"}
	rows := []any{}
	for _, qv := range ga(at(j, "output", "quotas")) {
		q := gm(qv)
		if gs(q["model"]) != model {
			continue
		}
		l := gm(q["workspace_limit"])
		if l == nil || (l["request_limit"] == nil && l["usage_limit"] == nil) {
			l = gm(q["model_limit"])
		}
		if l["request_limit"] != nil {
			rows = append(rows, M{"metric": "request", "period": sec[nf(l["request_limit_period"])], "limit": nf(l["request_limit"])})
		}
		if l["usage_limit"] != nil {
			rows = append(rows, M{"metric": "token", "period": sec[nf(l["usage_limit_period"])], "limit": nf(l["usage_limit"])})
		}
	}
	if len(rows) == 0 {
		throw("Alibaba tidak mengembalikan batas untuk model ini")
	}
	limPut(p.ID, model, rows, nil)
}

// limProbe mengembalikan pesan galat ("" = berhasil).
func limProbe(p *Prov, model string) string {
	kind := provKind(p.Base)
	how := limProbeKind(kind)
	if how == "" {
		return "Provider ini tidak menyediakan cara meminta batasnya"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	start := time.Now().UnixMilli()
	err := try(func() {
		if how == "api" {
			limQwen(ctx, p, model)
			return
		}
		msg := []any{M{"role": "user", "content": "hi"}}
		u, body := p.Base+"/chat/completions", M{"model": model, "messages": msg, "max_tokens": 1}
		switch kind {
		case "anthropic":
			u = p.Base + "/messages"
		case "openai", "meta": // model baru menolak max_tokens; 16 = batas bawah yang diterima model berpikir
			body = M{"model": model, "messages": msg, "max_completion_tokens": 16}
		}
		use := gm(readJSON(post(ctx, p, u, body))["usage"])
		in, out := nf(use["prompt_tokens"])+nf(use["input_tokens"]), nf(use["completion_tokens"])+nf(use["output_tokens"])
		qRecord(p.ID, model, in, out, in+out == 0)
	})
	l := liveGet(p.ID, model)
	got := l != nil && int64(nf(l["at"])) >= start && len(ga(l["rows"])) > 0
	switch {
	case got:
		return ""
	case err != nil:
		return clipS(redact(err.Error()), 300)
	}
	return "Provider tidak mengirim header batas untuk model ini"
}
