package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- satu permintaan ke model ----------
// modelReq menyusun (dan memvalidasi) permintaan, modelRun menjalankannya dan mengirim event.
func modelReq(p *Prov, b M) (string, M) {
	r := cloneM(b)
	r["params"] = params(b)
	r["stream"] = b["stream"] != false
	u, j := A[p.Type].chat(p, r)
	return u, merge(j, jparse(p.raw["body"], "Extra body"))
}

// Penyebab umum provider gratis gagal, semuanya ditangani di sini: koneksi menggantung tanpa data (IDLE), error yang
// dikirim di dalam respons 200 / di tengah stream, jawaban kosong, system prompt ditolak (Gemma dll.), dan batas
// sementara (429/503/jaringan) yang cukup diulang sebentar lagi.
var (
	IDLE      = envDur("UNIVERSE_IDLE_MS", 120000)
	BACKOFF   = envList("UNIVERSE_RETRY_MS", "1500,4000")
	reTrans   = regexp.MustCompile(`(?i)HTTP (408|429|502|503|504)\b|fetch failed|terminated|ECONN|ETIMEDOUT|EAI_AGAIN|socket|kosong`)
	reQuota   = regexp.MustCompile(`(?i)quota|credit|billing|insufficient|limit: 0|exhaust|TIMEOUT|Timeout`) // kuota habis atau provider macet: diulang beberapa detik lagi tidak akan menolong
	reH400    = regexp.MustCompile(`HTTP 400`)
	reSys     = regexp.MustCompile(`(?i)system|developer|instruction`)
	reThinkE  = regexp.MustCompile(`(?i)think`)
	reEmptyOK = regexp.MustCompile(`(?i)kosong`)
)

func envDur(k string, def int) time.Duration {
	if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
		return time.Duration(v) * time.Millisecond
	}
	return time.Duration(def) * time.Millisecond
}
func envList(k, def string) []time.Duration {
	s := os.Getenv(k)
	if s == "" {
		s = def
	}
	var o []time.Duration
	for _, x := range strings.Split(s, ",") {
		n, _ := strconv.Atoi(strings.TrimSpace(x))
		o = append(o, time.Duration(n)*time.Millisecond)
	}
	return o
}
func nap(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
func foldSystem(j M) bool { // beberapa model menolak role system: gabungkan ke pesan pengguna pertama
	var sys string
	msgs := ga(j["messages"])
	if len(msgs) > 0 && gs(gm(msgs[0])["role"]) == "system" {
		sys = gs(gm(msgs[0])["content"])
		msgs = msgs[1:]
		j["messages"] = msgs
	} else {
		sys = gs(at(j, "systemInstruction", "parts", 0, "text"))
	}
	if sys == "" {
		return false
	}
	if _, ok := j["messages"]; ok && len(msgs) > 0 {
		f := gm(msgs[0])
		if arr := ga(f["content"]); f["content"] != nil && arr != nil {
			f["content"] = append([]any{M{"type": "text", "text": sys + "\n\n"}}, arr...)
		} else {
			f["content"] = sys + "\n\n" + gs(f["content"])
		}
	} else if c := ga(j["contents"]); len(c) > 0 {
		delete(j, "systemInstruction")
		f := gm(c[0])
		f["parts"] = append([]any{M{"text": sys + "\n\n"}}, ga(f["parts"])...)
	}
	return true
}

type emitFn func(k string, v any)

type thinkCapKey struct{}

// withThinkCap: batas detik model boleh "berpikir" tanpa mengeluarkan teks (0 = mati). Dibaca modelRun.
func withThinkCap(ctx context.Context, sec float64) context.Context {
	return context.WithValue(ctx, thinkCapKey{}, time.Duration(sec*float64(time.Second)))
}

// modelRun: once1 = tanpa ulang otomatis (dipakai scan). Galat dilempar sebagai panic.
func modelRun(ctx context.Context, p *Prov, u string, j M, emit emitFn, once1 bool) {
	t0, us, emErr, fin := time.Now(), M{}, "", ""
	chars, thought, say := 0, false, "" // bentuk jawaban: berguna saat "jawaban kosong"; isinya hanya bila pengguna mengizinkan
	emit0 := emit
	emit = func(k string, v any) {
		switch k {
		case "usage":
			for a, b := range gm(v) {
				us[a] = b
			}
		case "error":
			emErr = gs(v)
		case "text":
			chars += len(gs(v))
			if len(say) < 400 && devContent() {
				say += gs(v)
			}
		case "think":
			thought = thought || truthy(v)
		}
		emit0(k, v)
	}
	defer func() { // satu baris log per panggilan model: siapa, berapa lama, token, galat asli
		r := recover()
		f := M{"provider": gs(p.raw["name"]), "type": p.Type, "model": gs(j["model"]), "ms": time.Since(t0).Milliseconds(), "in": us["in"], "out": us["out"], "max": firstTruthy(j["max_tokens"], at(j, "generationConfig", "maxOutputTokens")), "fin": fin}
		if f["model"] == "" {
			f["model"] = clipS(strings.SplitN(u, "?", 2)[0], 120)
		}
		f["chars"], f["think"] = chars, thought
		if say != "" {
			f["say"] = clipS(say, 400)
		}
		if r != nil {
			f["err"] = dclip(fmt.Sprint(r), 800)
		} else if emErr != "" {
			f["err"] = dclip(emErr, 800)
		}
		dlog("model", f)
		if tk := nf(us["in"]) + nf(us["out"]); r == nil && (emErr == "" || tk > 0) { // sampai ke provider: masuk buku pemakaian (kuota)
			qRecord(p.ID, qModelOf(j, u), nf(us["in"]), nf(us["out"]), tk == 0)
		}
		if r != nil {
			panic(r)
		}
	}()
	a := A[p.Type]
	got, bad, noThink := false, false, false
	var once func()
	once = func() {
		cctx, cancel := context.WithCancel(ctx)
		defer cancel()
		var idle bool
		var mu sync.Mutex
		wait := IDLE
		if p.ID == lmID {
			wait = 5 * IDLE // HP lambat: muat model + membaca prompt bisa lama sebelum kata pertama
		}
		t := time.AfterFunc(wait, func() { mu.Lock(); idle = true; mu.Unlock(); cancel() })
		defer t.Stop()
		poke := func() { t.Reset(wait) }
		// idle timer direset oleh token pikiran, jadi model yang hanya berpikir tak pernah kena Timeout; ini batas khusus berpikir
		var thinkCut bool
		var tc *time.Timer
		if d, _ := ctx.Value(thinkCapKey{}).(time.Duration); d > 0 {
			tc = time.AfterFunc(d, func() { mu.Lock(); thinkCut = true; mu.Unlock(); cancel() })
			defer tc.Stop()
		}
		out := func(jj M) {
			if f := firstTruthy(at(jj, "choices", 0, "finish_reason"), at(jj, "candidates", 0, "finishReason"), at(jj, "delta", "stop_reason")); f != nil {
				fin = gs(f) // alasan berhenti: "length"/MAX_TOKENS = terpotong batas token
			}
			er := jj["error"]
			if !truthy(er) {
				er = at(jj, "choices", 0, "error")
			}
			if truthy(er) {
				m := gs(er)
				if _, isStr := er.(string); !isStr {
					m = gs(gm(er)["message"])
					if m == "" {
						m = string(jenc(er))
					}
				}
				if !got {
					throw("%s", m)
				}
				bad = true
				emit("error", m)
				return
			}
			for _, e := range a.events(jj) {
				if truthy(e.v) {
					if e.k == "text" || e.k == "image" {
						got = true
						if tc != nil {
							tc.Stop()
						}
					} else if e.k == "error" {
						bad = true
					}
					emit(e.k, e.v)
				}
			}
		}
		err := try(func() {
			r := post(cctx, p, u, j)
			defer r.Body.Close()
			if strings.Contains(r.Header.Get("Content-Type"), "text/event-stream") { // pakai tipe balasan, bukan flag kita (extra body bisa mengubahnya)
				e := sseEach(r.Body, func(d string) bool {
					poke()
					if d == "[DONE]" {
						return false
					}
					v, err := jdec([]byte(d))
					if err != nil {
						return true
					}
					if m := gm(v); m != nil {
						out(m)
					}
					return true
				})
				if e != nil {
					throw("terminated")
				}
			} else {
				b, e := io.ReadAll(r.Body)
				if e != nil {
					throw("terminated")
				}
				v, e := jdec(b)
				if e != nil {
					throw("Unexpected token dalam respons JSON: %v", e)
				}
				if m := gm(v); m != nil {
					out(m)
				}
			}
			if !got && !bad && ctx.Err() == nil {
				throw("Model mengembalikan jawaban kosong")
			}
		})
		mu.Lock()
		wasIdle, cut := idle, thinkCut && !got
		mu.Unlock()
		if err != nil {
			if cut && ctx.Err() == nil {
				throw("Timeout: model berpikir lebih dari %g detik tanpa menjawab", ctx.Value(thinkCapKey{}).(time.Duration).Seconds())
			}
			if wasIdle {
				throw("Timeout: provider tidak mengirim data selama %g detik", wait.Seconds())
			}
			panic(err)
		}
	}
	folded := false
	for n := 0; ; n++ {
		err := try(once)
		if err == nil {
			return
		}
		m := err.Error()
		if ctx.Err() != nil || got {
			panic(err)
		}
		if !folded && reH400.MatchString(m) && reSys.MatchString(m) && foldSystem(j) {
			folded = true
			n--
			continue
		}
		if !noThink && reH400.MatchString(m) && reThinkE.MatchString(m) && at(j, "generationConfig", "thinkingConfig") != nil {
			noThink = true
			delete(gm(j["generationConfig"]), "thinkingConfig") // model ini tidak mendukung ringkasan pikiran
			n--
			continue
		}
		if !once1 && n < len(BACKOFF) && reTrans.MatchString(m) && !reQuota.MatchString(m) {
			nap(ctx, BACKOFF[n])
			continue
		}
		panic(err)
	}
}
