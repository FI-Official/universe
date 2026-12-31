package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// ---------- provider ----------
type Prov struct {
	raw  M
	ID   string
	Name string
	Type string
	Base string
	Key  string
	rl   M // bila bukan nil, up() mengisi dari header batas pemakaian
}

func (p *Prov) models() []any { return ga(p.raw["models"]) }

var hc = &http.Client{Transport: outLog{}}

func authHeaders(p *Prov) map[string]string {
	switch p.Type {
	case "openai":
		if p.Key != "" {
			return map[string]string{"Authorization": "Bearer " + p.Key}
		}
		return map[string]string{}
	case "anthropic":
		return map[string]string{"x-api-key": p.Key, "anthropic-version": "2023-06-01"}
	case "gemini":
		return map[string]string{"x-goog-api-key": p.Key}
	}
	return nil
}

var reChatSuffix = regexp.MustCompile(`/chat/completions$`)

func prov(id string, draft ...M) *Prov {
	var d M
	if len(draft) > 0 {
		d = draft[0]
	}
	var saved M
	for _, pv := range ga(cfg()["providers"]) {
		if pm := gm(pv); gs(pm["id"]) == id {
			saved = pm
		}
	}
	if id == lmID {
		saved, d = lmProvider(), nil // provider virtual; isinya tidak bisa diubah dari klien
	}
	if saved == nil && gs(d["type"]) == "" {
		throw("Provider belum dipilih atau tidak ditemukan")
	}
	raw := cloneM(saved)
	for k, v := range d {
		raw[k] = v
	}
	p := &Prov{raw: raw, ID: gs(raw["id"]), Name: gs(raw["name"]), Type: gs(raw["type"]), Key: gs(raw["apiKey"])}
	if authHeaders(p) == nil {
		throw("Tipe provider tidak dikenal")
	}
	b := strings.TrimSpace(gs(raw["baseUrl"]))
	b = strings.TrimRight(b, "/")
	b = reChatSuffix.ReplaceAllString(b, "")
	if b == "" {
		throw("Base URL provider kosong")
	}
	p.Base = b
	return p
}
func provOK(id string) (p *Prov) {
	defer func() { recover() }()
	return prov(id)
}

// Batas pemakaian yang dilaporkan provider lewat header (OpenAI/Groq/Cerebras/dll: x-ratelimit-*, Anthropic: anthropic-ratelimit-*). Tidak ada header = tidak diisi.
func rateInfo(h http.Header, o M) {
	n := func(ks ...string) (float64, bool) {
		for _, k := range ks {
			if v := h.Get(k); v != "" {
				if f, err := strconv.ParseFloat(v, 64); err == nil {
					return f, true
				}
			}
		}
		return 0, false
	}
	set := func(k string, ks ...string) {
		if f, ok := n(ks...); ok {
			o[k] = f
		}
	}
	set("rpm", "x-ratelimit-limit-requests", "x-ratelimit-limit-req-minute", "anthropic-ratelimit-requests-limit")
	set("tpm", "x-ratelimit-limit-tokens", "x-ratelimit-limit-tokens-minute", "anthropic-ratelimit-tokens-limit", "anthropic-ratelimit-input-tokens-limit")
	set("rpmLeft", "x-ratelimit-remaining-requests", "x-ratelimit-remaining-req-minute", "anthropic-ratelimit-requests-remaining")
	set("tpmLeft", "x-ratelimit-remaining-tokens", "x-ratelimit-remaining-tokens-minute", "anthropic-ratelimit-tokens-remaining", "anthropic-ratelimit-input-tokens-remaining")
	set("retry", "retry-after")
}

// netErr: pesan galat jaringan dalam bentuk yang dikenali pola TRANSIENT (sama dengan "fetch failed (ECONNREFUSED)" di Node).
func netErr(err error) string {
	s := err.Error()
	code := ""
	switch {
	case strings.Contains(s, "connection refused"):
		code = "ECONNREFUSED"
	case strings.Contains(s, "no such host"):
		code = "ENOTFOUND"
	case strings.Contains(s, "connection reset"):
		code = "ECONNRESET"
	case strings.Contains(s, "timeout") || strings.Contains(s, "deadline"):
		code = "ETIMEDOUT"
	}
	if code != "" {
		return "fetch failed (" + code + ")"
	}
	return "fetch failed: " + s
}
func doReq(req *http.Request) *http.Response {
	resp, err := hc.Do(req)
	if err != nil {
		if req.Context().Err() != nil {
			throw("This operation was aborted")
		}
		throw("%s", netErr(err))
	}
	return resp
}
func upReq(ctx context.Context, p *Prov, u, method string, extra map[string]string, bd []byte) *http.Response {
	held := false // model lokal ditandai dipakai sampai badan respons ditutup
	var run *lmRunT
	if p.ID == lmID {
		var key string
		u, key, bd, run = lmRoute(ctx, u, bd)
		cp := *p
		cp.Key, p, held = key, &cp, true
		defer func() {
			if held {
				run.release()
			}
		}()
	}
	req, err := http.NewRequestWithContext(ctx, method, u, bytes.NewReader(bd))
	must(err)
	for k, v := range authHeaders(p) {
		req.Header.Set(k, v)
	}
	for k, v := range jparse(p.raw["headers"], "Extra headers") {
		req.Header.Set(k, gs(v))
	}
	for k, v := range extra {
		req.Header.Set(k, v)
	}
	r := doReq(req)
	if p.ID != lmID && method == "POST" {
		if kind := provKind(p.Base); len(limRows(kind, r.Header, time.Now())) > 0 {
			liveSet(p.ID, limReqModel(u, bd), kind, r.Header)
		}
	}
	if p.rl != nil {
		rateInfo(r.Header, p.rl)
	}
	if r.StatusCode < 200 || r.StatusCode > 299 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		r.Body.Close()
		if r.StatusCode == 429 && p.ID != lmID && method == "POST" {
			lim429(p.ID, limReqModel(u, bd), r.Header, b)
		}
		hn := ""
		if lb := strings.ToLower(string(b)); r.StatusCode == 429 && (strings.Contains(lb, "too large") || strings.Contains(lb, "per minute (otpm)") || strings.Contains(lb, "tokens per minute")) {
			hn = " [Saran: batas token model ini kecil. Turunkan \"Maks token jawaban\" di Pengaturan > Parameter, atau pakai model lain.]"
		}
		throw("HTTP %d %s — %s%s", r.StatusCode, http.StatusText(r.StatusCode), clipS(string(b), 1500), hn)
	}
	if held {
		r.Body, held = &relBody{ReadCloser: r.Body, l: run}, false
	}
	return r
}
func up(ctx context.Context, p *Prov, u string) *http.Response {
	return upReq(ctx, p, u, "GET", nil, nil)
}
func post(ctx context.Context, p *Prov, u string, j any) *http.Response {
	return upReq(ctx, p, u, "POST", map[string]string{"Content-Type": "application/json"}, jenc(j))
}
func readJSON(r *http.Response) M {
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	must(err)
	v, err := jdec(b)
	if err != nil {
		throw("Unexpected token dalam respons JSON: %v", err)
	}
	m, _ := v.(M)
	if m == nil {
		m = M{"__arr": v}
	}
	return m
}
func readAny(r *http.Response) any {
	defer r.Body.Close()
	b, err := io.ReadAll(r.Body)
	must(err)
	v, err := jdec(b)
	if err != nil {
		throw("Unexpected token dalam respons JSON: %v", err)
	}
	return v
}
func gmid(m string) string { return strings.TrimPrefix(m, "models/") }

// Jenis model: dipakai bila API tidak memberi tahu. Urutan penting (mis. "gpt-4o-audio" = suara, bukan teks).
var (
	reG1    = regexp.MustCompile(`(?i)moderation|rerank|guard`)
	reG2    = regexp.MustCompile(`(?i)embed|(^|[-_/])(bge|e5|gte)([-_/]|$)`)
	reG3    = regexp.MustCompile(`(?i)whisper|transcri|speech|tts|voice|orpheus|realtime|-live|audio`)
	reG4    = regexp.MustCompile(`(?i)dall-e|image|flux|stable-diffusion|sdxl|ideogram|recraft`)
	reG5    = regexp.MustCompile(`(?i)(^|[-_/])(veo|sora|kling)|video`)
	reLocal = regexp.MustCompile(`(?i)^https?://(localhost|127\.|10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|\[::1\])`)
	reFree  = regexp.MustCompile(`(?i)(:|-)free$`)
)

func guess(id string) string {
	switch {
	case reG1.MatchString(id):
		return "other"
	case reG2.MatchString(id):
		return "embedding"
	case reG3.MatchString(id):
		return "audio"
	case reG4.MatchString(id):
		return "image"
	case reG5.MatchString(id):
		return "video"
	}
	return "text"
}

var together = map[string]string{"chat": "text", "language": "text", "code": "text", "image": "image", "embedding": "embedding", "audio": "audio", "transcribe": "audio", "video": "video"}

func includes(v any, s string) bool {
	for _, x := range ga(v) {
		if gs(x) == s {
			return true
		}
	}
	return false
}
func firstTruthy(vs ...any) any {
	for _, v := range vs {
		if truthy(v) {
			return v
		}
	}
	return nil
}

// free: true = gratis tanpa kuota (provider lokal); "limited" = gratis dengan batas; false = berbayar; nil = tidak diketahui.
func oaiInfo(p *Prov, m M) M {
	out := m["architecture"]
	outMods := at(out, "output_modalities")
	pr := gm(m["pricing"])
	var kind string
	if truthy(outMods) {
		kind = "text"
		if includes(outMods, "image") {
			kind = "image"
		} else if includes(outMods, "audio") {
			kind = "audio"
		}
	} else if t := gs(m["type"]); t != "" {
		kind = together[t]
		if kind == "" {
			kind = "other"
		}
	} else {
		kind = guess(gs(m["id"]))
	}
	var free any
	if _, has := pr["prompt"]; pr != nil && has {
		all0, bad := true, false
		for _, k := range []string{"prompt", "completion", "image", "request"} {
			v := pr[k]
			if v == nil {
				v = "0"
			}
			f := nf(v)
			if f < 0 || math.IsNaN(f) {
				bad = true
			}
			if f != 0 {
				all0 = false
			}
		}
		if bad {
			free = nil
		} else if all0 {
			free = "limited"
		} else {
			free = false
		}
	} else if reLocal.MatchString(p.Base) {
		free = true
	} else if reFree.MatchString(gs(m["id"])) {
		free = "limited"
	} else if strings.HasPrefix(p.Base, "https://api.openai.com") {
		free = false
	}
	ins := at(out, "input_modalities")
	sp := m["supported_parameters"]
	ctx := firstTruthy(m["context_length"], m["context_window"], m["max_context_length"], m["max_model_len"])
	out2 := firstTruthy(at(m, "top_provider", "max_completion_tokens"), m["max_completion_tokens"], m["max_output_tokens"])
	r := M{"id": m["id"], "kind": kind, "free": free}
	if truthy(ins) {
		r["vision"] = includes(ins, "image")
	}
	if truthy(sp) {
		r["think"] = includes(sp, "reasoning")
	}
	if nf(ctx) > 0 {
		r["ctx"] = ctx
	}
	if nf(out2) > 0 {
		r["out"] = out2
	}
	return r
}

type ev struct {
	k string
	v any
}

// Tiap adapter: models, chat(p, r) -> (url, body), events(json) -> [(jenis, nilai)], image, tts, stt (opsional).
// Jenis event: text, think, image, usage, error.
type Adapter struct {
	models func(ctx context.Context, p *Prov) []any
	chat   func(p *Prov, r M) (string, M)
	events func(j M) []ev
	image  func(ctx context.Context, p *Prov, r M) []any
	tts    func(ctx context.Context, p *Prov, r M) ([]byte, string)
	stt    func(ctx context.Context, p *Prov, r M) string
}

func params(r M) M {
	if p := gm(r["params"]); p != nil {
		return p
	}
	return M{}
}
func okImg(mime string) bool { return strings.HasPrefix(mime, "image/") }

var reWav = regexp.MustCompile(`wav`)

func fetchImg(ctx context.Context, u string) any {
	req, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	must(err)
	r := doReq(req)
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	ct := r.Header.Get("Content-Type")
	if ct == "" {
		ct = "image/png"
	}
	return M{"mime": ct, "data": base64.StdEncoding.EncodeToString(b)}
}

func usageOpenAI(u M) any {
	if u == nil {
		return nil
	}
	r := M{}
	if v := u["prompt_tokens"]; v != nil {
		r["in"] = v
	}
	if v := u["completion_tokens"]; v != nil {
		r["out"] = v
	}
	if v := u["cost"]; v != nil {
		r["cost"] = v
	}
	if v := at(u, "completion_tokens_details", "reasoning_tokens"); v != nil {
		r["reasoning"] = v
	}
	return r
}

var A = map[string]*Adapter{
	// Semua provider berformat OpenAI: OpenAI, OpenRouter, Groq, Mistral, DeepSeek, xAI, Together, Ollama, LM Studio, dll.
	"openai": {
		models: func(ctx context.Context, p *Prov) []any {
			v := readAny(up(ctx, p, p.Base+"/models"))
			list := ga(v)
			if m := gm(v); m != nil {
				list = ga(m["data"])
			}
			out := []any{}
			for _, x := range list {
				out = append(out, oaiInfo(p, gm(x)))
			}
			return out
		},
		chat: func(p *Prov, r M) (string, M) {
			msgs := []any{}
			for _, mv := range ga(r["messages"]) {
				m := gm(mv)
				content := gs(m["content"])
				parts := []any{}
				if content != "" {
					parts = append(parts, M{"type": "text", "text": content})
				}
				for _, fv := range ga(m["files"]) {
					f := gm(fv)
					mime := gs(f["mime"])
					u := "data:" + mime + ";base64," + gs(f["data"])
					switch {
					case okImg(mime):
						parts = append(parts, M{"type": "image_url", "image_url": M{"url": u}})
					case strings.HasPrefix(mime, "audio/"):
						ft := "mp3"
						if reWav.MatchString(mime) {
							ft = "wav"
						}
						parts = append(parts, M{"type": "input_audio", "input_audio": M{"data": f["data"], "format": ft}})
					default:
						parts = append(parts, M{"type": "file", "file": M{"filename": f["name"], "file_data": u}})
					}
				}
				var c any = content
				if len(parts) > 1 || (len(parts) > 0 && gs(gm(parts[0])["type"]) != "text") {
					c = parts
				}
				msgs = append(msgs, M{"role": m["role"], "content": c})
			}
			if s := gs(r["system"]); s != "" {
				msgs = append([]any{M{"role": "system", "content": s}}, msgs...)
			}
			pr := params(r)
			b := M{"model": r["model"], "messages": msgs, "stream": r["stream"]}
			setNum(b, "temperature", pr["temperature"])
			setNum(b, "top_p", pr["topP"])
			setNum(b, "max_tokens", pr["maxTokens"])
			return p.Base + "/chat/completions", b
		},
		events: func(j M) []ev {
			c := gm(at(j, "choices", 0))
			d := gm(c["delta"])
			if !truthy(c["delta"]) {
				d = gm(c["message"])
			}
			evs := []ev{{"think", firstTruthy(d["reasoning_content"], d["reasoning"])}, {"text", d["content"]}}
			for _, i := range ga(d["images"]) {
				evs = append(evs, ev{"image", durl(at(i, "image_url", "url"))})
			}
			evs = append(evs, ev{"usage", usageOpenAI(gm(j["usage"]))})
			return evs
		},
		image: func(ctx context.Context, p *Prov, r M) (res []any) {
			var e error
			e = try(func() {
				sz := gs(r["size"])
				req := M{"model": r["model"], "prompt": r["prompt"], "n": 1}
				if sz != "" {
					req["size"] = sz
				}
				j := readJSON(post(ctx, p, p.Base+"/images/generations", req))
				for _, d := range ga(j["data"]) {
					dm := gm(d)
					if gs(dm["b64_json"]) != "" {
						res = append(res, M{"mime": "image/png", "data": dm["b64_json"]})
					} else {
						res = append(res, fetchImg(ctx, gs(dm["url"])))
					}
				}
			})
			if e == nil {
				return
			}
			if !regexp.MustCompile(`^HTTP (404|405)`).MatchString(e.Error()) {
				panic(e)
			}
			// OpenRouter dan sejenisnya tidak punya /images/generations: gambar dibuat lewat chat dengan modalities.
			res = nil
			j := readJSON(post(ctx, p, p.Base+"/chat/completions", M{"model": r["model"], "messages": []any{M{"role": "user", "content": r["prompt"]}}, "modalities": []any{"image", "text"}}))
			for _, i := range ga(at(j, "choices", 0, "message", "images")) {
				if d := durl(at(i, "image_url", "url")); d != nil {
					res = append(res, d)
				}
			}
			return
		},
		tts: func(ctx context.Context, p *Prov, r M) ([]byte, string) {
			voice := gs(r["voice"])
			if voice == "" {
				voice = "alloy"
			}
			body := M{"model": r["model"], "input": r["text"]}
			if m := strings.ToLower(gs(r["model"])); strings.Contains(m, "orpheus") { // Orpheus (Groq) punya daftar suara sendiri dan hanya WAV
				voices, def := "autumn diana hannah austin daniel troy", "troy"
				if strings.Contains(m, "arabic") {
					voices, def = "fahad sultan lulwa noura", "fahad"
				}
				if !strings.Contains(" "+voices+" ", " "+voice+" ") {
					voice = def
				}
				body["response_format"] = "wav"
			}
			body["voice"] = voice
			x := post(ctx, p, p.Base+"/audio/speech", body)
			defer x.Body.Close()
			b, _ := io.ReadAll(x.Body)
			ct := x.Header.Get("Content-Type")
			if ct == "" {
				ct = "audio/mpeg"
			}
			return b, ct
		},
		stt: func(ctx context.Context, p *Prov, r M) string {
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			mime := gs(r["mime"])
			ext := "wav"
			if parts := strings.SplitN(mime, "/", 2); len(parts) == 2 && parts[1] != "" {
				ext = strings.SplitN(parts[1], ";", 2)[0]
			}
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename="audio.%s"`, ext))
			h.Set("Content-Type", mime)
			w, _ := mw.CreatePart(h)
			w.Write(r["audio"].([]byte))
			mw.WriteField("model", gs(r["model"]))
			if l := gs(r["lang"]); l != "" {
				mw.WriteField("language", l)
			}
			mw.Close()
			rs := upReq(ctx, p, p.Base+"/audio/transcriptions", "POST", map[string]string{"Content-Type": mw.FormDataContentType()}, buf.Bytes())
			return gs(readJSON(rs)["text"])
		},
	},
	"anthropic": {
		models: func(ctx context.Context, p *Prov) []any {
			out := []any{}
			for _, x := range ga(readJSON(up(ctx, p, p.Base+"/models?limit=1000"))["data"]) {
				m := gm(x)
				r := M{"id": m["id"], "kind": "text", "free": false}
				if nf(m["max_input_tokens"]) > 0 {
					r["ctx"] = m["max_input_tokens"]
				}
				if nf(m["max_tokens"]) > 0 {
					r["out"] = m["max_tokens"]
				}
				out = append(out, r)
			}
			return out
		},
		chat: func(p *Prov, r M) (string, M) {
			msgs := []any{}
			for _, mv := range ga(r["messages"]) {
				m := gm(mv)
				parts := []any{}
				if c := gs(m["content"]); c != "" {
					parts = append(parts, M{"type": "text", "text": c})
				}
				for _, fv := range ga(m["files"]) {
					f := gm(fv)
					t := "document"
					if okImg(gs(f["mime"])) {
						t = "image"
					}
					parts = append(parts, M{"type": t, "source": M{"type": "base64", "media_type": f["mime"], "data": f["data"]}})
				}
				msgs = append(msgs, M{"role": m["role"], "content": parts})
			}
			pr := params(r)
			b := M{"model": r["model"], "messages": msgs, "stream": r["stream"]}
			if s := gs(r["system"]); s != "" {
				b["system"] = s
			}
			if f, ok := num(pr["maxTokens"]); ok && f != 0 {
				b["max_tokens"] = f
			} else {
				b["max_tokens"] = 8192
			}
			setNum(b, "temperature", pr["temperature"])
			setNum(b, "top_p", pr["topP"])
			return p.Base + "/messages", b
		},
		events: func(j M) []ev {
			d := gm(j["delta"])
			var u any
			switch gs(j["type"]) {
			case "message_start":
				if v := at(j, "message", "usage", "input_tokens"); v != nil {
					u = M{"in": v}
				} else {
					u = M{}
				}
			case "message_delta":
				if v := at(j, "usage", "output_tokens"); v != nil {
					u = M{"out": v}
				} else {
					u = M{}
				}
			case "message":
				x := M{}
				if v := at(j, "usage", "input_tokens"); v != nil {
					x["in"] = v
				}
				if v := at(j, "usage", "output_tokens"); v != nil {
					x["out"] = v
				}
				u = x
			}
			evs := []ev{{"think", d["thinking"]}, {"text", d["text"]}, {"usage", u}}
			for _, b := range ga(j["content"]) {
				bm := gm(b)
				k := "text"
				if gs(bm["type"]) == "thinking" {
					k = "think"
				}
				evs = append(evs, ev{k, firstTruthy(bm["thinking"], bm["text"])})
			}
			return evs
		},
	},
	"gemini": {
		models: func(ctx context.Context, p *Prov) []any {
			out := []any{}
			for _, x := range ga(readJSON(up(ctx, p, p.Base+"/models?pageSize=1000"))["models"]) {
				m := gm(x)
				id := gmid(gs(m["name"]))
				ms := ga(m["supportedGenerationMethods"])
				var kind string
				switch {
				case includes(ms, "generateContent") || len(ms) == 0:
					kind = guess(id)
				case func() bool {
					for _, s := range ms {
						if strings.Contains(strings.ToLower(gs(s)), "embed") {
							return true
						}
					}
					return false
				}():
					kind = "embedding"
				case func() bool {
					for _, s := range ms {
						if strings.HasPrefix(gs(s), "predict") {
							return true
						}
					}
					return false
				}():
					kind = "image"
					if guess(id) == "video" {
						kind = "video"
					}
				default:
					kind = guess(id)
				}
				r := M{"id": id, "kind": kind, "free": nil} // API Gemini tidak memberi harga per model
				if nf(m["inputTokenLimit"]) > 0 {
					r["ctx"] = m["inputTokenLimit"]
				}
				if nf(m["outputTokenLimit"]) > 0 {
					r["out"] = m["outputTokenLimit"]
				}
				out = append(out, r)
			}
			return out
		},
		chat: func(p *Prov, r M) (string, M) {
			mdl := gmid(gs(r["model"]))
			suffix := "generateContent"
			if r["stream"] == true {
				suffix = "streamGenerateContent?alt=sse"
			}
			contents := []any{}
			for _, mv := range ga(r["messages"]) {
				m := gm(mv)
				role := "user"
				if gs(m["role"]) == "assistant" {
					role = "model"
				}
				parts := []any{}
				if c := gs(m["content"]); c != "" {
					parts = append(parts, M{"text": c})
				}
				for _, fv := range ga(m["files"]) {
					f := gm(fv)
					parts = append(parts, M{"inlineData": M{"mimeType": f["mime"], "data": f["data"]}})
				}
				contents = append(contents, M{"role": role, "parts": parts})
			}
			pr := params(r)
			gc := M{}
			setNum(gc, "temperature", pr["temperature"])
			setNum(gc, "topP", pr["topP"])
			setNum(gc, "maxOutputTokens", pr["maxTokens"])
			if regexp.MustCompile(`gemini-(2\.[5-9]|[3-9])`).MatchString(mdl) {
				gc["thinkingConfig"] = M{"includeThoughts": true} // tanpa ini Gemini berpikir diam-diam: ringkasan pikiran tidak dikirim
			}
			b := M{"contents": contents, "generationConfig": gc}
			if s := gs(r["system"]); s != "" {
				b["systemInstruction"] = M{"parts": []any{M{"text": s}}}
			}
			return fmt.Sprintf("%s/models/%s:%s", p.Base, mdl, suffix), b
		},
		events: func(j M) []ev {
			evs := []ev{}
			for _, x := range ga(at(j, "candidates", 0, "content", "parts")) {
				xm := gm(x)
				if id := gm(xm["inlineData"]); id != nil {
					if strings.HasPrefix(gs(id["mimeType"]), "image/") {
						evs = append(evs, ev{"image", M{"mime": id["mimeType"], "data": id["data"]}})
					}
				} else if truthy(xm["thought"]) {
					evs = append(evs, ev{"think", xm["text"]})
				} else {
					evs = append(evs, ev{"text", xm["text"]})
				}
			}
			var u any
			if um := gm(j["usageMetadata"]); um != nil {
				x := M{}
				if v := um["promptTokenCount"]; v != nil {
					x["in"] = v
				}
				if v := um["candidatesTokenCount"]; v != nil {
					x["out"] = v
				}
				if v := um["thoughtsTokenCount"]; v != nil {
					x["reasoning"] = v
				}
				u = x
			}
			evs = append(evs, ev{"usage", u})
			var er any
			if b := gs(at(j, "promptFeedback", "blockReason")); b != "" {
				er = "Diblokir: " + b
			}
			return append(evs, ev{"error", er})
		},
		image: func(ctx context.Context, p *Prov, r M) []any {
			m := gmid(gs(r["model"]))
			out := []any{}
			if strings.HasPrefix(m, "imagen") {
				j := readJSON(post(ctx, p, fmt.Sprintf("%s/models/%s:predict", p.Base, m), M{"instances": []any{M{"prompt": r["prompt"]}}, "parameters": M{"sampleCount": 1}}))
				for _, x := range ga(j["predictions"]) {
					xm := gm(x)
					mt := gs(xm["mimeType"])
					if mt == "" {
						mt = "image/png"
					}
					out = append(out, M{"mime": mt, "data": xm["bytesBase64Encoded"]})
				}
				return out
			}
			j := readJSON(post(ctx, p, fmt.Sprintf("%s/models/%s:generateContent", p.Base, m), M{"contents": []any{M{"parts": []any{M{"text": r["prompt"]}}}}, "generationConfig": M{"responseModalities": []any{"TEXT", "IMAGE"}}}))
			for _, x := range ga(at(j, "candidates", 0, "content", "parts")) {
				if id := gm(gm(x)["inlineData"]); id != nil {
					out = append(out, M{"mime": id["mimeType"], "data": id["data"]})
				}
			}
			return out
		},
		tts: func(ctx context.Context, p *Prov, r M) ([]byte, string) {
			voice := gs(r["voice"])
			if voice == "" {
				voice = "Kore"
			}
			j := readJSON(post(ctx, p, fmt.Sprintf("%s/models/%s:generateContent", p.Base, gmid(gs(r["model"]))), M{"contents": []any{M{"parts": []any{M{"text": r["text"]}}}},
				"generationConfig": M{"responseModalities": []any{"AUDIO"}, "speechConfig": M{"voiceConfig": M{"prebuiltVoiceConfig": M{"voiceName": voice}}}}}))
			d := gm(at(j, "candidates", 0, "content", "parts", 0, "inlineData"))
			if d == nil {
				throw("Respons tidak berisi audio")
			}
			pcm, _ := base64.StdEncoding.DecodeString(gs(d["data"]))
			rate := uint32(24000)
			if m := regexp.MustCompile(`rate=(\d+)`).FindStringSubmatch(gs(d["mimeType"])); m != nil {
				if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
					rate = uint32(n)
				}
			}
			return wav(pcm, rate), "audio/wav"
		},
		stt: func(ctx context.Context, p *Prov, r M) string {
			mt := strings.SplitN(gs(r["mime"]), ";", 2)[0]
			j := readJSON(post(ctx, p, fmt.Sprintf("%s/models/%s:generateContent", p.Base, gmid(gs(r["model"]))), M{"contents": []any{M{"parts": []any{
				M{"text": sttPrompt(gs(r["lang"]))},
				M{"inlineData": M{"mimeType": mt, "data": base64.StdEncoding.EncodeToString(r["audio"].([]byte))}}}}}}))
			var sb strings.Builder
			for _, x := range ga(at(j, "candidates", 0, "content", "parts")) {
				sb.WriteString(gs(gm(x)["text"]))
			}
			return sb.String()
		},
	},
}

func need(p *Prov, fn, what string) *Adapter {
	a := A[p.Type]
	ok := false
	switch fn {
	case "image":
		ok = a.image != nil
	case "tts":
		ok = a.tts != nil
	case "stt":
		ok = a.stt != nil
	}
	if !ok {
		throw("Tipe provider \"%s\" tidak mendukung %s", p.Type, what)
	}
	return a
}
