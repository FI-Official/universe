// Scan satu model: bisa dipakai atau tidak, gratis atau berbayar, dan kemampuan apa saja.
// Kemampuan hanya dinyatakan "bisa" bila ISI jawaban lolos verifikasi: bahan di folder scan/ dicocokkan dengan kunci.txt,
// atau tantangan acak buatan (angka di gambar, kode di PDF) yang tidak bisa ditebak.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const scanVer = 2 // hasil scan versi lama (tanpa verifikasi isi jawaban) dianggap belum discan

func scanDir() string {
	if d := os.Getenv("UNIVERSE_SCAN_DIR"); d != "" {
		return d
	}
	return filepath.Join(ROOT, "scan")
}

type ftype struct{ ext, mime string }
type fixt struct {
	name, mime, missing string
	buf                 []byte
}

var (
	imgTypes = []ftype{{"png", "image/png"}, {"jpg", "image/jpeg"}, {"jpeg", "image/jpeg"}, {"webp", "image/webp"}}
	audTypes = []ftype{{"mp3", "audio/mpeg"}, {"wav", "audio/wav"}, {"m4a", "audio/mp4"}, {"ogg", "audio/ogg"}, {"webm", "audio/webm"}, {"flac", "audio/flac"}}
)

func fixture(name string, types []ftype, max int64) fixt { // berkas contoh pengguna; {missing} bila tidak ada atau terlalu besar
	for _, t := range types {
		f := filepath.Join(scanDir(), name+"."+t.ext)
		if st, err := os.Stat(f); err == nil {
			if st.Size() > max {
				return fixt{missing: fmt.Sprintf("%s.%s terlalu besar (maks %.1f MB)", name, t.ext, float64(max)/1e6)}
			}
			b, _ := os.ReadFile(f)
			return fixt{name: name + "." + t.ext, mime: t.mime, buf: b}
		}
	}
	return fixt{missing: name + ".* belum ada di folder scan/"}
}

// scanPDF: PDF satu halaman berisi teks, untuk menguji pembacaan dokumen.
func scanPDF(text string) string {
	st := "BT /F1 18 Tf 20 50 Td (" + text + ") Tj ET"
	o := []string{"<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R] /Count 1 >>", "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 100] /Contents 4 0 R /Resources << /Font << /F1 5 0 R >> >> >>", fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(st), st), "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>"}
	out := "%PDF-1.4\n"
	var off []int
	for i, x := range o {
		off = append(off, len(out))
		out += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", i+1, x)
	}
	xref := fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(o)+1)
	for _, x := range off {
		xref += fmt.Sprintf("%010d 00000 n \n", x)
	}
	out += xref + fmt.Sprintf("trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF", len(o)+1, len(out))
	return base64.StdEncoding.EncodeToString([]byte(out))
}

// Urutan penting: pesan "kena batas" sering menyuruh "upgrade/billing", jadi batas diperiksa sebelum kata-kata berbayar.
var (
	reSTerms    = regexp.MustCompile(`(?i)terms[ _]acceptance|accept the terms|requires terms|model_terms_required`)
	reSBroke    = regexp.MustCompile(`(?i)HTTP 402|limit: 0\b|insufficient[_ ](quota|credits?|balance|funds)|out of credits|no credits|negative balance`)
	reSBusy     = regexp.MustCompile(`(?i)HTTP 429|rate.?limit|too many requests|quota|exhaust`)
	reSPaid     = regexp.MustCompile(`(?i)credit|balance|payment|billing|requires? (a )?(paid|billing|subscription)|paid (plan|tier)|upgrade`)
	reSAccess   = regexp.MustCompile(`(?i)HTTP 40[13]|unauthori[sz]ed|invalid.*key|permission|not allowed`)
	reSGone     = regexp.MustCompile(`(?i)model.{0,100}(not found|does not exist|decommissioned|no longer (available|supported))|models/\S+ is not found|model_not_found|model_decommissioned|not_found_error.{0,60}model|no such model|unknown model|not a valid model|no endpoints found for`)
	reSNet      = regexp.MustCompile(`(?i)operation was aborted|DEGRADED function|fetch failed|ECONN|ENOTFOUND|EAI_AGAIN|Timeout|HTTP 5\d\d|overload`)
	reSNoInput  = regexp.MustCompile(`(?i)(not|n't) (support|accept)|unsupported|not enabled|did not match any variant|failed to deserialize|at most 0|must be a string|multimodal|invalid (content|type|value)|unknown variant`)
	reSFiltered = regexp.MustCompile(`(?i)content safety|content[_ ]filter`) // penyaring provider: bukan bukti soal kemampuan
	// hanya bisa dipakai lewat cara panggil yang belum ada di Universe AI (Live, Interactions, klasifikasi, endpoint lain)
	reSUnsupported = regexp.MustCompile(`(?i)bidiGenerateContent|Interactions API|not supported for generateContent|404 page not found|classification models?|bukan model chat`)
	reScore        = regexp.MustCompile(`^[01]?\.\d+(e-?\d+)?$`) // model pengklasifikasi menjawab dengan angka skor
	reCannot       = regexp.MustCompile(`(?i)(can(no|')t|unable to|not able to) (hear|listen|process|access|play)|no audio|do(n't| not) (hear|see|have) .{0,30}audio|text[- ]based|tidak (bisa|dapat) (mendengar|memproses)`)
	reMaxTok       = regexp.MustCompile(`(?i)max_tokens|max_completion_tokens`)
)

func scanWhy(e string) string {
	switch {
	case reSTerms.MatchString(e):
		return "terms"
	case reSFiltered.MatchString(e):
		return "filtered"
	case reSBroke.MatchString(e):
		return "paid"
	case reSBusy.MatchString(e):
		return "busy"
	case reSPaid.MatchString(e):
		return "paid"
	case reSAccess.MatchString(e):
		return "access"
	case reSUnsupported.MatchString(e):
		return "unsupported"
	case reSGone.MatchString(e) && !strings.Contains(e, "not supported for"): // Gemini: model ada, tetapi bukan untuk chat
		return "gone"
	case reSNet.MatchString(e):
		return "net"
	}
	return "error"
}

var reRetrySec = regexp.MustCompile(`(?i)(?:try again|retry) in ([\d.]+)(ms|s)\b`)

// scanWait: batas per menit layak ditunggu sebentar lalu diulang sekali; batas harian atau jeda panjang tidak.
func scanWait(e string, hdr any) (time.Duration, bool) {
	if reDaily.MatchString(e) {
		return 0, false
	}
	d := BACKOFF[0]
	if m := reRetrySec.FindStringSubmatch(e); m != nil {
		n, _ := strconv.ParseFloat(m[1], 64)
		if strings.EqualFold(m[2], "s") {
			n *= 1000
		}
		d = time.Duration(n)*time.Millisecond + 500*time.Millisecond
	} else if l := strings.ToLower(e); strings.Contains(l, "try again in") || strings.Contains(l, "retry in") {
		return 0, false // jam atau menit
	} else if n := nf(hdr); n > 0 {
		d = time.Duration(n * float64(time.Second))
	}
	return d, d <= 20*time.Second
}

var reDaily = regexp.MustCompile(`(?i)per day|daily|\b(RPD|TPD)\b`)

// within: jalankan fn paling lama ms; lewat batas = galat Timeout (fn dibiarkan selesai sendiri di latar, seperti di JS).
func within[T any](ms time.Duration, fn func() T) T {
	type res struct {
		v   T
		err error
	}
	ch := make(chan res, 1)
	go func() {
		var r res
		r.err = try(func() { r.v = fn() })
		ch <- r
	}()
	select {
	case r := <-ch:
		if r.err != nil {
			panic(r.err)
		}
		return r.v
	case <-time.After(ms):
		throw("Timeout: model tidak menjawab dalam %g detik", ms.Seconds())
	}
	panic("tak tercapai")
}

// Gratis (true) / terbatas ("limited") / berbayar (false) / nil (belum pasti). Hanya dari bukti.
// Berhasil: biaya terpotong = berbayar; tertulis berbayar atau berbatas tetapi lolos = gratis terbatas (atau lewat paket pengguna); selain itu gratis.
// Gagal: saldo/paket ditolak = berbayar; kena batas = terbatas; sebab lain (persetujuan, akses, jaringan) bukan bukti soal bayar.
func scanLabel(r M, api any) any {
	if truthy(r["ok"]) {
		if nf(r["cost"]) > 0 {
			return false
		}
		if api == false || api == "limited" {
			return "limited"
		}
		return true
	}
	switch gs(r["kind"]) {
	case "paid":
		return false
	case "busy":
		return "limited"
	}
	return nil
}

type askRes struct {
	text, err string
	cost      any
	think     bool
}

// scanAsk: satu panggilan chat kecil; bila kena batas per menit, ditunggu lalu diulang sekali.
func scanAsk(p *Prov, model, content string, files []any) askRes {
	o := scanOnce(p, model, content, files)
	if o.err != "" && scanWhy(o.err) == "busy" {
		if d, ok := scanWait(o.err, p.rl["retry"]); ok {
			time.Sleep(d)
			o = scanOnce(p, model, content, files)
		}
	}
	return o
}

const scanTimeout = 45 * time.Second // model besar di provider gratis sering baru menjawab setelah 30 detik

func scanOnce(p *Prov, model, content string, files []any) askRes {
	ctx, cancel := context.WithTimeout(context.Background(), scanTimeout)
	defer cancel()
	o := askRes{}
	run := func(pr M) {
		msg := M{"role": "user", "content": content}
		if files != nil {
			msg["files"] = files
		}
		u, j := modelReq(p, M{"model": model, "messages": []any{msg}, "stream": false, "params": pr})
		modelRun(ctx, p, u, j, func(k string, v any) {
			switch k {
			case "text":
				o.text += gs(v)
			case "think":
				if truthy(v) {
					o.think = true
				}
			case "usage":
				if um := gm(v); um != nil {
					if um["cost"] != nil {
						o.cost = nf(um["cost"])
					}
					if nf(um["reasoning"]) > 0 {
						o.think = true
					}
				}
			case "error":
				o.err = gs(v)
			}
		}, true)
	}
	err := try(func() {
		e := try(func() { run(M{"maxTokens": 256}) })
		if e != nil && !reMaxTok.MatchString(e.Error()) {
			panic(e)
		}
		if e != nil || (strings.TrimSpace(o.text) == "" && (o.think || o.err == "" || reMaxTok.MatchString(o.err))) { // menolak max_tokens, atau jawaban kosong karena jatahnya habis
			o.text, o.err = "", ""
			run(M{})
		}
	})
	if err != nil {
		o.err = err.Error()
	}
	if ctx.Err() != nil && strings.TrimSpace(o.text) == "" {
		o.err = fmt.Sprintf("Timeout: model tidak menjawab dalam %g detik", scanTimeout.Seconds())
	}
	o.text = strings.TrimSpace(o.text)
	if o.think && o.text == "" && reEmptyOK.MatchString(o.err) {
		o.err = "" // model penalar menghabiskan 64 token untuk berpikir: tetap berfungsi
	}
	return o
}

func fileOf(name, mime string, b []byte) []any {
	return []any{M{"name": name, "mime": mime, "data": base64.StdEncoding.EncodeToString(b)}}
}

// answerKey: kunci jawaban bahan uji dari scan/kunci.txt, satu baris "nama = kata | kata lain".
func answerKey(name string) []string {
	b, _ := os.ReadFile(filepath.Join(scanDir(), "kunci.txt"))
	for _, l := range strings.Split(string(b), "\n") {
		k, v, ok := strings.Cut(l, "=")
		if ok && strings.TrimSpace(k) == name {
			return strings.Split(v, "|")
		}
	}
	return nil
}

func plain(s string) string { // hanya huruf dan angka, huruf kecil
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			return unicode.ToLower(r)
		}
		return -1
	}, s)
}

func hit(answer string, keys []string) bool {
	a := plain(answer)
	for _, k := range keys {
		if k = plain(k); k != "" && strings.Contains(a, k) {
			return true
		}
	}
	return false
}

// Angka 0-9 huruf 5x7, tiap baris 5 bit.
var digitFont = [10][7]uint8{
	{14, 17, 19, 21, 25, 17, 14}, {4, 12, 4, 4, 4, 4, 14}, {14, 17, 1, 2, 4, 8, 31}, {31, 2, 4, 2, 1, 17, 14}, {2, 6, 10, 18, 31, 2, 2},
	{31, 16, 30, 1, 1, 17, 14}, {6, 8, 16, 30, 17, 17, 14}, {31, 1, 2, 4, 8, 8, 8}, {14, 17, 17, 14, 17, 17, 14}, {14, 17, 17, 15, 1, 2, 12},
}

// digitsPNG: gambar angka hitam di latar putih, untuk tantangan Vision.
func digitsPNG(code string) []byte {
	const px, pad = 14, 40
	img := image.NewGray(image.Rect(0, 0, pad*2+px*(6*len(code)-1), pad*2+px*7))
	for i := range img.Pix {
		img.Pix[i] = 255
	}
	for n, c := range code {
		for y, row := range digitFont[c-'0'] {
			for x := 0; x < 5; x++ {
				if row&(16>>x) == 0 {
					continue
				}
				for dy := 0; dy < px; dy++ {
					for dx := 0; dx < px; dx++ {
						img.Pix[(pad+y*px+dy)*img.Stride+pad+(n*6+x)*px+dx] = 0
					}
				}
			}
		}
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

// scanRun: catatan satu kali scan. Tiap kemampuan berakhir "yes", "no" (ditolak atau salah jawab), atau "unknown" (tidak sempat diuji).
type scanRun struct {
	p                                        *Prov
	model                                    string
	tests, caps, no, unknown, costs, missing []any
}

func (s *scanRun) log(capName, name, res, say string) {
	say = strings.Join(strings.Fields(say), " ")
	if r := []rune(say); len(r) > 120 {
		say = string(r[:120]) + "…"
	}
	s.tests = append(s.tests, M{"cap": capName, "n": name, "r": res, "say": say})
}

func (s *scanRun) verdict(capName, res string) {
	switch res {
	case "yes":
		s.caps = append(s.caps, capName)
	case "no":
		s.no = append(s.no, capName)
	default:
		s.unknown = append(s.unknown, capName)
	}
}

func (s *scanRun) ask(q string, files []any) askRes {
	a := scanAsk(s.p, s.model, q, files)
	s.costs = append(s.costs, a.cost)
	return a
}

type challenge struct {
	label, name, mime, q, code string
	buf                        []byte
}

// blocked: ditolak karena batas, saldo, atau akses, jadi belum membuktikan apa pun tentang kemampuan.
func blocked(why string) bool {
	return why == "busy" || why == "paid" || why == "access" || why == "terms"
}

// input: uji satu kemampuan menerima berkas. Bahan pengguna dulu; bila tidak lolos kunci, tantangan acak yang menentukan.
func (s *scanRun) input(capName string, own fixt, question string, made *challenge) {
	res := "unknown"
	if own.buf != nil {
		a := s.ask(question, fileOf(own.name, own.mime, own.buf))
		key := answerKey(strings.TrimSuffix(own.name, filepath.Ext(own.name)))
		switch {
		case a.err != "":
			why := scanWhy(a.err)
			rejected := reSNoInput.MatchString(a.err)
			flaky := why == "net" || why == "filtered"
			if blocked(why) || (flaky && made == nil) {
				s.log(capName, own.name, "unknown", a.err)
				s.verdict(capName, "unknown") // tantangan akan kena batas yang sama
				return
			}
			if flaky { // bisa karena berkasnya besar atau tersaring: tantangan kecil yang menentukan
				s.log(capName, own.name, "unknown", a.err)
				break
			}
			s.log(capName, own.name, "no", a.err)
			if rejected {
				s.verdict(capName, "no")
				return
			}
			res = "no"
		case hit(a.text, key):
			s.log(capName, own.name, "yes", a.text)
			s.verdict(capName, "yes")
			return
		case made == nil && !reCannot.MatchString(a.text):
			// tanpa tantangan pengganti, jawaban yang tidak cocok bisa juga berarti kunci.txt tidak sesuai berkasnya: jangan divonis
			s.log(capName, own.name, "unknown", a.text)
		case len(key) > 0 || made == nil:
			s.log(capName, own.name, "no", a.text)
			res = "no"
		default:
			s.log(capName, own.name, "unknown", a.text) // tanpa kunci: jawaban ditampilkan, tidak menentukan
		}
	} else if made == nil { // tanpa bahan dan tanpa tantangan pengganti: tidak diuji
		s.missing = append(s.missing, own.missing)
		return
	}
	if made != nil {
		a := s.ask(made.q, fileOf(made.name, made.mime, made.buf))
		switch {
		case a.err != "":
			res = "unknown"
			if w := scanWhy(a.err); !blocked(w) && w != "net" && w != "filtered" {
				res = "no"
			}
			s.log(capName, made.label, res, a.err)
		case hit(a.text, []string{made.code}):
			res = "yes"
			s.log(capName, made.label, res, a.text)
		default:
			res = "no"
			s.log(capName, made.label, res, a.text)
		}
	}
	s.verdict(capName, res)
}

// chat: uji teks, lalu (bila teks jalan) gambar, dokumen, dan suara. Mengembalikan pesan galat bila teks gagal.
func (s *scanRun) chat() string {
	a := s.ask("What is 17 times 23? Answer with the number only.", nil)
	if a.err != "" || !(a.text != "" || a.think) {
		e := a.err
		if e == "" {
			e = "Jawaban kosong"
		}
		s.log("text", "soal hitung", "no", e)
		return e
	}
	// nama pengklasifikasi/embedding yang tidak bisa menghitung, atau jawabannya cuma skor: bukan model chat
	if g := guess(s.model); reScore.MatchString(a.text) || ((g == "other" || g == "embedding") && !strings.Contains(a.text, "391")) {
		e := "Model klasifikasi atau embedding, bukan model chat. Jawabannya: " + clipS(a.text, 80)
		s.log("text", "soal hitung", "no", e)
		return e
	}
	s.log("text", "soal hitung", "yes", a.text)
	s.verdict("text", "yes")
	if a.think {
		s.verdict("think", "yes")
	}
	code := fmt.Sprint(1000 + rand.Intn(9000))
	s.input("vision", fixture("gambar", imgTypes, 1500000), "What is in this image? Include any text written in it.",
		&challenge{"gambar angka acak", "angka.png", "image/png", "What number is shown in this image? Reply with the digits only.", code, digitsPNG(code)})
	code = fmt.Sprint(1000 + rand.Intn(9000))
	pdf, _ := base64.StdEncoding.DecodeString(scanPDF("KODE " + code))
	doc := fixture("dokumen", []ftype{{"pdf", "application/pdf"}}, 3000000)
	s.input("file", doc, "What is this document about? Answer in one short sentence.",
		&challenge{"PDF kode acak", "kode.pdf", "application/pdf", "What number follows the word KODE in this PDF? Reply with the digits only.", code, pdf})
	s.input("audio", fixture("suara", audTypes, 3000000), "Write the words spoken in this audio. Reply with the words only.", nil)
	return ""
}

// media: model khusus (buat gambar, teks ke suara, suara ke teks). Mengembalikan pesan galat bila gagal.
func (s *scanRun) media(kind string) string {
	var say string
	err := try(func() {
		switch kind {
		case "image":
			imgs := within(60*time.Second, func() []any {
				return needAd(s.p, "image").image(context.Background(), s.p, M{"model": s.model, "prompt": "A small red circle on a white background"})
			})
			if len(imgs) == 0 {
				throw("Model tidak menghasilkan gambar")
			}
			say = "gambar diterima"
		case "tts":
			buf := within(45*time.Second, func() []byte {
				b, _ := needAd(s.p, "tts").tts(context.Background(), s.p, M{"model": s.model, "text": "Hello"})
				return b
			})
			if len(buf) == 0 {
				throw("Model tidak menghasilkan suara")
			}
			say = fmt.Sprintf("suara %d KB", (len(buf)+1023)/1024)
		case "stt":
			au := fixture("suara", audTypes, 3000000)
			if au.buf == nil {
				s.missing = append(s.missing, au.missing)
				return
			}
			say = within(45*time.Second, func() string {
				return needAd(s.p, "stt").stt(context.Background(), s.p, M{"model": s.model, "audio": au.buf, "mime": au.mime})
			})
			if strings.TrimSpace(say) == "" {
				throw("Transkrip kosong")
			}
		}
	})
	name := map[string]string{"image": "buat gambar", "tts": "teks ke suara", "stt": "transkripsi"}[kind]
	if err != nil {
		s.log(kind, name, "no", err.Error())
		return err.Error()
	}
	if say != "" {
		s.log(kind, name, "yes", say)
		s.verdict(kind, "yes")
	}
	return ""
}

func scanModel(b M) M {
	p := prov(gs(b["provider"]))
	model := strings.TrimSpace(gs(b["model"]))
	kind := gs(b["kind"])
	if kind == "" {
		kind = "text"
	}
	if model == "" {
		throw("Nama model kosong")
	}
	if kind != "text" && kind != "image" && kind != "tts" && kind != "stt" {
		throw("Jenis model tidak bisa discan: %s", kind)
	}
	t0 := time.Now()
	p.rl = M{} // up() mengisi p.rl dari header batas pemakaian
	s := &scanRun{p: p, model: model, missing: []any{}}
	fail := ""
	if kind == "text" {
		fail = s.chat()
	} else {
		fail = s.media(kind)
		if fail == "" && len(s.caps) == 0 {
			return M{"skipped": true, "missing": s.missing}
		}
	}
	// Jenis dari nama bisa keliru: bila ditolak karena bukan itu jenisnya, coba jalur lain.
	if fail != "" && scanWhy(fail) == "error" { // "tidak ada" atau soal bayar/akses akan sama di jalur mana pun
		others := []string{"text"}
		if kind == "text" {
			others = nil
			if A[p.Type].stt != nil && fixture("suara", audTypes, 3000000).buf != nil {
				others = append(others, "stt")
			}
			if A[p.Type].tts != nil {
				others = append(others, "tts")
			}
		}
		for _, o := range others {
			alt := &scanRun{p: p, model: model, missing: []any{}}
			var e string
			if o == "text" {
				e = alt.chat()
			} else {
				e = alt.media(o)
			}
			s.costs = append(s.costs, alt.costs...)
			if e == "" && len(alt.caps) > 0 {
				alt.costs = s.costs
				alt.tests = append(s.tests, alt.tests...)
				s, fail = alt, ""
				break
			}
		}
	}
	out := M{"v": scanVer, "at": t0.UnixMilli(), "ms": time.Since(t0).Milliseconds(), "ok": fail == "", "tests": s.tests}
	for k, v := range map[string][]any{"caps": s.caps, "no": s.no, "unknown": s.unknown, "missing": s.missing} {
		if len(v) > 0 {
			out[k] = v
		}
	}
	sum, has := 0.0, false
	for _, c := range s.costs {
		if c != nil {
			sum += nf(c)
			has = true
		}
	}
	if has {
		out["cost"] = sum
	}
	if len(p.rl) > 0 {
		out["lim"] = p.rl
	}
	if fail != "" {
		out["err"] = fail
		out["kind"] = scanWhy(fail)
	}
	var api any
	var was M
	for _, m := range p.models() {
		if mm := gm(m); gs(mm["id"]) == model {
			api, was = mm["free"], gm(mm["scan"])
			break
		}
	}
	if api == false {
		out["listPaid"] = true
	}
	out["free"] = scanLabel(out, api)
	dlog("scan", M{"provider": p.Name, "model": model, "jenis": kind, "ms": out["ms"], "ok": out["ok"], "free": out["free"], "why": out["kind"], "caps": s.caps, "no": s.no, "unknown": s.unknown, "err": clipS(fail, 800), "tests": s.tests})
	return scanKeep(out, was)
}

// scanKeep: kemampuan yang sudah terbukti tidak hilang hanya karena kali ini kena batas atau jaringan putus.
func scanKeep(now, was M) M {
	if was == nil || nf(was["v"]) != scanVer || !truthy(was["ok"]) {
		return now
	}
	if !truthy(now["ok"]) {
		if w := gs(now["kind"]); w != "busy" && w != "net" && w != "filtered" {
			return now
		}
		o := cloneM(was)
		o["at"], o["tests"] = now["at"], now["tests"]
		if now["lim"] != nil {
			o["lim"] = now["lim"]
		}
		return o
	}
	left := []any{}
	for _, c := range ga(now["unknown"]) {
		proven := false
		for _, w := range ga(was["caps"]) {
			proven = proven || w == c
		}
		if proven {
			now["caps"] = append(ga(now["caps"]), c)
		} else {
			left = append(left, c)
		}
	}
	if delete(now, "unknown"); len(left) > 0 {
		now["unknown"] = left
	}
	return now
}

func needAd(p *Prov, fn string) *Adapter {
	a := A[p.Type]
	ok := (fn == "image" && a.image != nil) || (fn == "tts" && a.tts != nil) || (fn == "stt" && a.stt != nil)
	if !ok {
		throw("Tipe provider \"%s\" tidak mendukung ini", p.Type)
	}
	return a
}
