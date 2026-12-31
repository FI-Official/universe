package main

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

type toSrv struct{ u *url.URL }

func (t toSrv) RoundTrip(r *http.Request) (*http.Response, error) {
	c := r.Clone(r.Context())
	c.Header.Set("X-Real-Host", r.URL.Host)
	c.URL.Scheme, c.URL.Host = t.u.Scheme, t.u.Host
	return http.DefaultTransport.RoundTrip(c)
}

// Tiap provider diuji lewat alamat aslinya; jaringan dibelokkan ke server tiruan yang menjawab sesuai format dokumentasi.
func TestLimitsPerProvider(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		h, host := w.Header(), r.Header.Get("X-Real-Host")
		seen = append(seen, r.Method+" "+host+r.URL.Path+" "+string(b))
		switch host {
		case "api.openai.com", "api.meta.ai", "api.x.ai", "api.groq.com":
			h.Set("x-ratelimit-limit-requests", "1000")
			h.Set("x-ratelimit-remaining-requests", "999")
			h.Set("x-ratelimit-limit-tokens", "8000")
			h.Set("x-ratelimit-remaining-tokens", "7000")
			h.Set("x-ratelimit-reset-tokens", "6m0s")
		case "api.anthropic.com":
			h.Set("anthropic-ratelimit-requests-limit", "50")
			h.Set("anthropic-ratelimit-requests-remaining", "49")
			h.Set("anthropic-ratelimit-input-tokens-limit", "30000")
			h.Set("anthropic-ratelimit-output-tokens-limit", "8000")
		case "api.mistral.ai":
			h.Set("x-ratelimit-limit-req-minute", "50")
			h.Set("x-ratelimit-remaining-req-minute", "49")
			h.Set("x-ratelimit-limit-tokens-month", "1000000")
			h.Set("x-ratelimit-remaining-tokens-month", "999000")
		case "dashscope-intl.aliyuncs.com":
			io.WriteString(w, `{"output":{"quotas":[{"model":"m","model_limit":{"request_limit":600,"request_limit_period":60,"usage_limit":1000000,"usage_limit_period":60},"workspace_limit":null}]}}`)
			return
		}
		io.WriteString(w, `{"usage":{"prompt_tokens":1,"completion_tokens":1}}`)
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	old := hc.Transport
	hc.Transport = toSrv{u}
	defer func() { hc.Transport = old }()

	want := map[string]struct{ base, rows string }{
		"openai":    {"https://api.openai.com/v1", "request||1000 token||8000"},
		"anthropic": {"https://api.anthropic.com/v1", "request|minute|50 input|minute|30000 output|minute|8000"},
		"groq":      {"https://api.groq.com/openai/v1", "request|day|1000 token|minute|8000"},
		"xai":       {"https://api.x.ai/v1", "request||1000 token||8000"},
		"meta":      {"https://api.meta.ai/v1", "request||1000 token||8000"},
		"mistral":   {"https://api.mistral.ai/v1", "request|minute|50 token|month|1000000"},
		"qwen":      {"https://dashscope-intl.aliyuncs.com/compatible-mode/v1", "request|minute|600 token|minute|1000000"},
	}
	for kind, c := range want {
		qTest(t, nil, nil)
		typ := "openai"
		if kind == "anthropic" {
			typ = kind
		}
		p := &Prov{ID: "p", Type: typ, Key: "k", Base: c.base, raw: M{}}
		if provKind(c.base) != kind {
			t.Fatalf("%s dikenali %q", kind, provKind(c.base))
		}
		if e := limProbe(p, "m"); e != "" {
			t.Fatalf("%s: %s", kind, e)
		}
		got := []string{}
		for _, rv := range ga(liveGet("p", "m")["rows"]) {
			r := gm(rv)
			got = append(got, gs(r["metric"])+"|"+gs(r["period"])+"|"+qPlain(nf(r["limit"])))
		}
		if strings.Join(got, " ") != c.rows {
			t.Fatalf("%s: %v", kind, got)
		}
		if liveGet("p", "lain") != nil {
			t.Fatal("batas satu model tidak boleh dipakai untuk model lain")
		}
	}
	if !strings.Contains(strings.Join(seen, "\n"), `"max_completion_tokens":16`) {
		t.Fatal(seen)
	}
	for _, k := range []string{"gemini", "deepseek", "kimi", "perplexity", "openrouter", "nvidia"} {
		if limProbeKind(k) != "" {
			t.Fatal("tidak boleh memakai kuota pengguna tanpa hasil:", k)
		}
	}
	for _, b := range []string{"https://api.deepseek.com/v1", "https://api.moonshot.ai/v1", "https://openrouter.ai/api/v1", "https://api.perplexity.ai", "https://integrate.api.nvidia.com/v1", "https://generativelanguage.googleapis.com/v1beta"} {
		if provKind(b) == "" || limNotes[provKind(b)] == "" {
			t.Fatal(b)
		}
	}
	if provKind("https://api.openai.com.penipu.example/v1") != "" {
		t.Fatal("host tiruan tidak boleh dikenali")
	}
}

func TestLimit429(t *testing.T) {
	qTest(t, nil, nil)
	lim429("g", "gemini-x", http.Header{}, []byte(`[{"error":{"code":429,"details":[{"@type":"type.googleapis.com/google.rpc.QuotaFailure","violations":[{"quotaId":"GenerateRequestsPerDayPerProjectPerModel-FreeTier","quotaDimensions":{"model":"gemini-x"},"quotaValue":"20"},{"quotaId":"GenerateContentInputTokensPerModelPerMinute-FreeTier","quotaValue":"250000"}]},{"@type":"type.googleapis.com/google.rpc.RetryInfo","retryDelay":"17s"}]}}]`))
	l := liveGet("g", "gemini-x")
	rows := ga(l["rows"])
	if len(rows) != 2 || nf(gm(rows[0])["limit"]) != 20 || gs(gm(rows[0])["period"]) != "day" || gm(rows[0])["reset"] != nil || gm(rows[1])["reset"] == nil || l["retryAt"] == nil {
		t.Fatal(l)
	}
	h := http.Header{}
	h.Set("retry-after", "30")
	lim429("x", "sonar", h, []byte("bukan json"))
	if l := liveGet("x", "sonar"); l == nil || l["retryAt"] == nil || len(ga(l["rows"])) != 0 {
		t.Fatal(l)
	}
}
func qPlain(f float64) string { return strconv.FormatFloat(f, 'f', 0, 64) }
