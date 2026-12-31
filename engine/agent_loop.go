// Incode (menggantikan agent.js): agen coding yang berjalan di server. Model memanggil alat dengan blok teks <tool ...>, jadi cocok
// untuk model/provider apa pun (tanpa fitur function-calling). Setiap alat punya izin: ask | allow | off.
package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"time"
)

// incodeRun: satu giliran Incode. Galat dilempar sebagai panic dan dilaporkan chatH sebagai event error.
func incodeRun(b M, j *job) {
	I := gm(at(cfg(), "settings", "incode"))
	emit := j.emit
	sig := j.ctx
	var chain []slot
	for _, mv := range ga(I["models"]) {
		m := gm(mv)
		if gs(m["provider"]) != "" && gs(m["model"]) != "" && len(chain) < 2 { // UI hanya menampilkan 2 slot; slot ke-3 tersembunyi pernah memakai model yang tidak dipilih pengguna
			chain = append(chain, slot{gs(m["provider"]), gs(m["model"])})
		}
	}
	uniq := chain[:0:0]
	for _, m := range chain { // model kembar dihitung satu
		dup := false
		for _, y := range uniq {
			if y == m {
				dup = true
			}
		}
		if !dup {
			uniq = append(uniq, m)
		}
	}
	chain = uniq
	if len(chain) == 0 {
		throw("Belum ada model Incode. Pilih 1 sampai 3 model di Pengaturan > Incode.")
	}
	ok := chain[:0:0]
	for _, m := range chain {
		if m.provider != lmID || lmIncodeOK(lmFind(m.model)) {
			ok = append(ok, m)
		}
	}
	if chain = ok; len(chain) == 0 {
		throw("%s Pilih model lain di Pengaturan > Incode.", lmIncodeRule)
	}
	var pj M
	if pid := gs(b["project"]); pid != "" {
		pj = projGet(pid)
	}
	if pj == nil {
		throw("Pilih atau buat proyek dulu (menu Incode di sidebar).")
	}
	cwd := gs(pj["path"])
	if st, err := os.Stat(cwd); err != nil || !st.IsDir() {
		throw("Folder proyek tidak ada: %s", cwd)
	}
	off := []string{}
	for _, k := range catNames {
		if gs(at(I, "perms", k)) == "off" {
			off = append(off, CAT_NAME[k])
		}
	}
	ch := projTakeChanges(gs(pj["id"]))
	files := projFlat(pj)
	un := []string{}
	for _, u := range ga(b["unsaved"]) {
		if len(un) < 50 {
			un = append(un, gs(u))
		}
	}
	gmem := gm(cfg()["memory"])
	pm := gm(pj["memory"])
	var mem []M // memory proyek; memory umum ikut hanya bila proyek memilih 'all'. Dibatasi 40 catatan terbaru agar hemat token.
	if md := gs(gmem["mode"]); md != "" && md != "off" {
		if pm["scope"] == "all" {
			for _, i := range ga(gmem["items"]) {
				mem = append(mem, gm(i))
			}
		}
		for _, i := range ga(pm["items"]) {
			mem = append(mem, gm(i))
		}
		if len(mem) > 40 {
			mem = mem[len(mem)-40:]
		}
	}
	extraP := []string{"Project: " + gs(pj["name"])}
	if ins := gs(pj["instructions"]); ins != "" {
		extraP = append(extraP, "Custom instructions from the user for this project (always follow them; they come from the project owner):\n"+ins)
	}
	if len(mem) > 0 {
		l := make([]string, len(mem))
		for i, m := range mem {
			l[i] = "- " + gs(m["text"])
		}
		extraP = append(extraP, "Long-term memory (use when relevant; do not mention it unless asked):\n"+strings.Join(l, "\n"))
	}
	if len(files) > 0 {
		f := files
		if len(f) > 200 {
			f = f[:200]
		}
		extraP = append(extraP, "Files now (max 200 shown):\n"+strings.Join(f, "\n"))
	} else {
		extraP = append(extraP, "The project folder is empty.")
	}
	if len(ch) > 0 {
		l := make([]string, len(ch))
		for i, c := range ch {
			l[i] = fmt.Sprintf("- %s (%s)", gs(c["path"]), gs(c["op"]))
		}
		extraP = append(extraP, "Changes since last turn (saved by the user in the editor):\n"+strings.Join(l, "\n"))
	}
	if len(un) > 0 {
		extraP = append(extraP, fmt.Sprintf("The user has UNSAVED edits in the editor for: %s. You cannot see those edits; the files on disk are the old version.", strings.Join(un, ", ")))
	}
	system := systemPrompt(cwd, off, strings.Join(extraP, "\n\n"), envInfo(cwd))
	if s := gs(b["system"]); s != "" {
		system = s + "\n\n" + system
	}
	max := int(math.Min(math.Max(orDefault(nf(I["maxSteps"]), 25), 1), 100))
	// batas per langkah: waktu berpikir tanpa teks (detik) dan token keluaran. 0 = mati. Nilai param pengguna yang lebih kecil tetap dipakai.
	lim := func(k string, d float64) float64 { // kunci ada (termasuk 0 = mati) dipakai apa adanya; kosong = bawaan
		if v, ok := I[k]; ok && v != nil && gs(v) != "" {
			return math.Max(nf(v), 0)
		}
		return d
	}
	thinkSec, stepTok := lim("thinkSec", 300), lim("stepTokens", 32000)
	prm := M{}
	for k, v := range gm(b["params"]) {
		prm[k] = v
	}
	if mt := nf(prm["maxTokens"]); stepTok > 0 && (mt <= 0 || mt > stepTok) {
		prm["maxTokens"] = stepTok
	}
	sig = withThinkCap(sig, thinkSec)
	rounds := 0
	if I["verify"] != false {
		rounds = int(math.Min(math.Max(orDefault(nf(I["verifyRounds"]), 2), 0), 5))
	}
	nudged, vr, fmtBad, pn := false, 0, 0, 0 // pn: dorongan karena hanya berjanji
	lab := func(m slot) string {             // model sama di provider berbeda: sebut providernya
		c := 0
		for _, y := range chain {
			if y.model == m.model {
				c++
			}
		}
		if c > 1 {
			n := m.provider
			if p := provOK(m.provider); p != nil && p.Name != "" {
				n = p.Name
			}
			return m.model + " · " + n
		}
		return m.model
	}
	base := append([]any(nil), ga(b["messages"])...)
	msgs := append([]any(nil), base...)
	waits := map[slot]int{}
	use := M{"in": 0.0, "out": 0.0}
	var skipped []int
	for i, m := range chain {
		if isBad(m) {
			skipped = append(skipped, i)
		}
	}
	dead := map[int]bool{}
	var qIDs []string
	for _, m := range chain {
		qIDs = append(qIDs, m.provider)
	}
	quotaPreheat(qIDs)          // saldo provider (bila ada) dibaca sekali di awal
	for _, i := range skipped { // dicoret karena kuota, tapi kuota sudah longgar lagi (batas dinaikkan / jendela lewat): pakai lagi
		if bd, _ := badGet(chain[i]); strings.HasPrefix(bd.reason, "kuota") || strings.HasPrefix(bd.reason, "saldo") || strings.HasPrefix(bd.reason, "sisa") {
			if !quotaLow(chain[i].provider, chain[i].model, 6000, 2000, quotaSwitchPct(I)).Low {
				badDel(chain[i])
			}
		}
	}
	skipped = skipped[:0]
	for i, m := range chain {
		if isBad(m) {
			skipped = append(skipped, i)
		}
	}
	if len(skipped) < len(chain) { // semua model pernah gagal: tetap dicoba lagi
		for _, i := range skipped {
			dead[i] = true
		}
	}
	x := &xctx{j: j, cwd: cwd}
	cur := 0
	for i := range chain {
		if !dead[i] {
			cur = i
			break
		}
	}
	lastSay, nearOut := "", false
	lastTurn := M{}
	emit("use", M{"provider": chain[cur].provider, "model": chain[cur].model}) // label model pada pesan = model yang benar-benar dipakai, bukan slot pertama
	for i := range chain {
		if dead[i] {
			bd, _ := badGet(chain[i])
			emit("skip", M{"model": lab(chain[i]), "reason": bd.reason, "left": math.Max(1, math.Ceil(time.Until(bd.until).Minutes()))})
		}
	}
	coolMin := 5.0 // jeda model bermasalah: dapat diatur di pengaturan Incode (menit, bawaan 5; 0 = tanpa jeda)
	if v, ok := I["cooldownMin"]; ok && v != nil {
		coolMin = nf(v)
	}
	cool := time.Duration(math.Max(coolMin, 0) * float64(time.Minute))
	mark := func(i int, reason string) {
		dead[i] = true
		if cool > 0 {
			badSet(chain[i], time.Now().Add(cool), reason)
		}
	}

	// ---- Peran tambahan: Vision (pembaca) dan Pemformat. Keduanya memanggil model sekali jalan (tanpa alat). ----
	slotOk := func(m M) bool {
		if gs(m["provider"]) == lmID && !lmIncodeOK(lmFind(gs(m["model"]))) {
			return false
		}
		return gs(m["provider"]) != "" && gs(m["model"]) != "" && provOK(gs(m["provider"])) != nil
	}
	var vchain []slot
	for _, mv := range ga(I["vision"]) {
		if m := gm(mv); slotOk(m) && len(vchain) < 2 {
			s := slot{gs(m["provider"]), gs(m["model"])}
			dup := false
			for _, y := range vchain {
				if y == s {
					dup = true
				}
			}
			if !dup {
				vchain = append(vchain, s)
			}
		}
	}
	var fmtM *slot
	if f := gm(I["format"]); f != nil && slotOk(f) {
		fmtM = &slot{gs(f["provider"]), gs(f["model"])}
	}
	oneShot := func(m slot, system string, messages []any, ms time.Duration) string {
		sctx, cancel := context.WithTimeout(sig, ms)
		defer cancel()
		var out, er string
		if err := try(func() {
			p := prov(m.provider)
			u, js := modelReq(p, M{"model": m.model, "system": system, "messages": messages, "params": M{}, "stream": false})
			modelRun(sctx, p, u, js, func(t string, v any) {
				if t == "text" {
					out += gs(v)
				} else if t == "error" {
					er = gs(v)
				}
			}, true)
		}); err != nil {
			if sctx.Err() != nil && !j.aborted() {
				er = "Timeout: model tidak merespons"
			} else {
				er = err.Error()
			}
		}
		if er != "" {
			throw("%s", er)
		}
		return out
	}
	askVision := func(prompt string, files []any, system string) visRes { // slot 1, lalu 2 bila gagal; model yang baru gagal dijeda seperti model Pekerja
		var last error
		for _, m := range vchain {
			if j.aborted() {
				break
			}
			if isBad(m) {
				other := false
				for _, y := range vchain {
					if y != m && !isBad(y) {
						other = true
					}
				}
				if other {
					continue
				}
			}
			var t string
			err := try(func() {
				t = stripTools(oneShot(m, system, []any{M{"role": "user", "content": prompt, "files": files}}, 60*time.Second))
				if strings.TrimSpace(t) == "" {
					throw("jawaban kosong")
				}
			})
			if err == nil {
				return visRes{t, m.model}
			}
			last = err
			reason := why(err.Error())
			if cool > 0 {
				badSet(m, time.Now().Add(cool), reason)
			}
			emit("vision", M{"state": "fail", "model": m.model, "reason": reason, "next": len(vchain) > 1})
		}
		if last == nil {
			last = fmt.Errorf("Vision tidak tersedia")
		}
		panic(last)
	}
	lm := lastMsg(base)
	x.request = clip(gs(lm["content"]), 800)
	if len(vchain) > 0 {
		x.vision = askVision
	}
	if lm != nil && gs(lm["role"]) == "user" && len(ga(lm["files"])) > 0 && len(vchain) > 0 { // lampiran dibaca Vision dulu; Pekerja menerima ringkasannya, bukan gambarnya
		var ns []string
		for _, f := range ga(lm["files"]) {
			n := gs(gm(f)["name"])
			if n == "" {
				n = "berkas"
			}
			ns = append(ns, n)
		}
		names := strings.Join(ns, ", ")
		emit("vision", M{"state": "start", "names": names})
		if err := try(func() {
			c := gs(lm["content"])
			if c == "" {
				c = "(no text)"
			}
			r := askVision(fmt.Sprintf("User request:\n%s\n\nRead the attached file(s) (%s) and report everything a programmer needs to do the request: for screenshots or designs the layout, colors, fonts, spacing, texts and any visible bug; for error screenshots the exact error text; for documents the text, requirements and tables. Be factual and complete; do not guess; do not write code unless it is visible. Reply in the user's language, max 400 words.", c, names), ga(lm["files"]), "You are the eyes of a coding agent. You only read and describe images and documents.")
			nm := cloneM(lm)
			nm["content"] = strings.TrimSpace(fmt.Sprintf("%s\n\n[Hasil pembacaan Vision atas lampiran: %s (dibaca oleh %s). Pakai ini sebagai isi lampiran; kamu tidak melihat gambarnya sendiri.]\n%s", gs(lm["content"]), names, r.model, r.text))
			delete(nm, "files")
			base[len(base)-1] = nm
			msgs[len(msgs)-1] = nm
			emit("vision", M{"state": "done", "model": r.model, "summary": clip(r.text, 1500)})
		}); err != nil {
			emit("vision", M{"state": "failed", "error": clip(err.Error(), 200)}) // lampiran tetap dikirim apa adanya ke Pekerja
		}
		if j.aborted() {
			return
		}
	}
	deliver := func(text string) { // jawaban akhir dirapikan Pemformat; gagal = jawaban asli tetap tampil
		if fmtM == nil || strings.TrimSpace(text) == "" {
			emit("text", text)
			return
		}
		emit("format", M{"state": "start", "model": fmtM.model})
		var out string
		if err := try(func() {
			rp := x.reportOf()
			parts := []string{"User request:\n" + x.request, "Worker's raw final answer:\n" + clip(text, 5000)}
			if fl := ga(rp["files"]); len(fl) > 0 {
				l := []string{}
				for _, fv := range fl {
					f := gm(fv)
					d := ""
					if n := len(ga(f["edits"])); n > 0 {
						d = fmt.Sprintf("%d edits", n)
					} else {
						ks := []string{}
						for _, k := range ga(f["kinds"]) {
							ks = append(ks, gs(k))
						}
						d = fmt.Sprintf("%s, %s lines", strings.Join(ks, "/"), gs(f["lines"]))
					}
					l = append(l, fmt.Sprintf("- %s (%s)", gs(f["path"]), d))
				}
				parts = append(parts, "Files changed:\n"+strings.Join(l, "\n"))
			}
			if cl := ga(rp["cmds"]); len(cl) > 0 {
				l := []string{}
				for _, cv := range cl {
					c := gm(cv)
					e := "ok"
					if truthy(c["exit"]) {
						e = "exit " + gs(c["exit"])
					}
					l = append(l, fmt.Sprintf("- %s -> %s", gs(c["cmd"]), e))
				}
				parts = append(parts, "Commands run:\n"+strings.Join(l, "\n"))
			}
			out = strings.TrimSpace(oneShot(*fmtM, FSYS, []any{M{"role": "user", "content": strings.Join(parts, "\n\n")}}, 60*time.Second))
			if out == "" {
				throw("jawaban kosong")
			}
		}); err != nil {
			if j.aborted() {
				return
			}
			emit("format", M{"state": "fail", "model": fmtM.model, "error": clip(err.Error(), 200)})
			emit("text", text)
			return
		}
		emit("raw", text)
		emit("format", M{"state": "done", "model": fmtM.model})
		emit("text", out)
	}

	// Susun ulang percakapan: permintaan pengguna + serah-terima (ringkasan dan catatan pekerjaan), bukan seluruh riwayat panjang. Hemat token dan bersih bagi model berikutnya.
	rebuild := func(from, reason, ai string) string {
		if len(x.ledger) == 0 && ai == "" {
			msgs = append([]any(nil), base...)
			return ""
		}
		parts := []string{fmt.Sprintf("[SERAH-TERIMA] Tugas ini sedang dikerjakan %s dan terhenti: %s. Lanjutkan dari titik ini. Jangan mengulang pekerjaan yang sudah OK; baca berkas yang diubah bila perlu, perbaiki yang gagal, periksa hasilnya, lalu selesaikan.", from, reason)}
		if ai != "" {
			parts = append(parts, fmt.Sprintf("Ringkasan dari %s:\n%s", from, ai))
		}
		parts = append(parts, ledgerText(x.ledger, lastSay))
		brief := strings.Join(parts, "\n\n")
		last := lastMsg(base)
		if last == nil {
			last = M{"role": "user", "content": ""}
		}
		nm := cloneM(last)
		nm["role"] = "user"
		nm["content"] = gs(last["content"]) + "\n\n" + brief
		var nb []any
		if len(base) > 0 {
			nb = append(nb, base[:len(base)-1]...)
		}
		msgs = append(nb, nm)
		return brief
	}
	// Model yang akan berhenti karena token hampir habis masih bisa diminta menulis ringkasan; masukannya kecil (catatan pekerjaan saja), jadi murah.
	aiSummary := func(m slot) string {
		sctx, cancel := context.WithTimeout(sig, 30*time.Second)
		defer cancel()
		out := ""
		try(func() {
			p := prov(m.provider)
			u, js := modelReq(p, M{"model": m.model, "system": "You write handoff notes for another AI that will continue a coding task. Reply in the user's language, max 200 words: goal, what is done, what is left, known bugs or errors, exact next steps. No tool blocks.",
				"messages": []any{M{"role": "user", "content": fmt.Sprintf("Request:\n%s\n\n%s", clipS(gs(lastMsg(base)["content"]), 1500), ledgerText(x.ledger, lastSay))}}, "params": M{}, "stream": false})
			modelRun(sctx, p, u, js, func(t string, v any) {
				if t == "text" {
					out += gs(v)
				}
			}, true)
		})
		return clipS(stripTools(out), 1500)
	}
	// Pengganti: slot berikutnya yang belum dicoret (1 → 2 → 3). Model yang sudah gagal tidak pernah dicoba lagi pada tugas ini.
	nextSlot := func(from int) int {
		n := len(chain)
		for k := 1; k < n; k++ {
			if i := (from + k) % n; !dead[i] {
				return i
			}
		}
		return -1
	}
	hasBackup := func() bool {
		for i := range chain {
			if i != cur && !dead[i] {
				return true
			}
		}
		return false
	}
	var lastErr string // galat asli penyebab pergantian (alasan di kartu hanya golongannya)
	switchTo := func(next int, reason, ai string) {
		brief := rebuild(lab(chain[cur]), reason, ai)
		emit("switch", M{"from": lab(chain[cur]), "to": lab(chain[next]), "provider": chain[next].provider, "model": chain[next].model, "reason": reason, "err": dclip(lastErr, 400), "pause": math.Round(cool.Minutes()), "resumed": brief != ""})
		if brief != "" {
			emit("handoff", M{"from": lab(chain[cur]), "to": lab(chain[next]), "summary": clip(brief, 3000), "ai": ai != ""})
		}
		cur = next
		nudged, fmtBad, pn = false, 0, 0
		x.reads = nil // model baru tidak melihat bacaan sebelumnya
	}
	finish := func(head, note string) {
		l := ledgerText(x.ledger, lastSay)
		emit("handoff", M{"from": lab(chain[cur]), "to": nil, "summary": clip(l, 3000), "reason": head})
		emit("text", head+"\n\n"+l+"\n\n"+note)
	}

	defer func() {
		if len(x.changes) > 0 || func() bool {
			for _, e := range x.ledger {
				if e.name == "run_command" {
					return true
				}
			}
			return false
		}() {
			emit("report", x.reportOf())
		}
		if nf(use["in"]) > 0 || nf(use["out"]) > 0 {
			emit("usage", use)
		}
	}()

	reTagAny := regexp.MustCompile(`<tool\b`)
	for step := 0; step < max; step++ {
		var limit int
		ent := gm(nil)
		if p := provOK(chain[cur].provider); p != nil {
			for _, m := range p.models() {
				if mm := gm(m); gs(mm["id"]) == chain[cur].model {
					ent = mm
				}
			}
		}
		if truthy(ent["ctx"]) {
			limit = int(math.Floor(nf(ent["ctx"]) * 0.7))
		} else {
			limit = 90000 // sisakan ruang untuk jawaban
		}
		outWhy, outHard, outUntil := "token hampir habis", false, time.Time{}
		if !nearOut && quotaGuardOn(I) { // penjaga kuota: aturan pengguna, header provider, saldo
			perTurn := math.Max(6000, math.Max(nf(lastTurn["in"])+nf(lastTurn["out"]), (nf(use["in"])+nf(use["out"]))/float64(step+1)))
			if v := quotaLow(chain[cur].provider, chain[cur].model, perTurn, nf(lastTurn["in"]), quotaSwitchPct(I)); v.Low {
				nearOut, outWhy, outHard, outUntil = true, v.Why, v.Hard, v.Until
				if nextSlot(cur) < 0 {
					dlog("agent", M{"chat": j.chatId, "ev": "kuota-tanpa-cadangan", "model": lab(chain[cur]), "why": v.Why})
				}
			}
		}
		if nearOut { // batas token model ini hampir habis (menurut header provider): ringkas dan serahkan ke slot berikutnya sebelum kehabisan di tengah kerja
			nearOut = false
			if next := nextSlot(cur); next >= 0 {
				ai := ""
				if !outHard { // sudah habis total: model ini tak bisa menulis ringkasan, pakai catatan pekerjaan saja
					ai = aiSummary(chain[cur])
				}
				if j.aborted() {
					return
				}
				mark(cur, outWhy)
				if !outUntil.IsZero() { // sampai kuotanya pulih (maksimal 12 jam), bukan jeda biasa
					badSet(chain[cur], time.Now().Add(min(time.Until(outUntil), 12*time.Hour)), outWhy)
				}
				dlog("agent", M{"chat": j.chatId, "ev": "kuota-ganti", "model": lab(chain[cur]), "why": outWhy})
				switchTo(next, outWhy, ai)
			}
		} else if sizeOf(system, msgs) > limit && len(x.ledger) > 0 && float64(sizeOf(system, base)) < float64(limit)*0.8 { // riwayat sudah mendekati batas konteks: padatkan, model yang sama lanjut
			before := sizeOf(system, msgs)
			rebuild(lab(chain[cur]), "riwayat percakapan hampir memenuhi batas konteks", "")
			emit("compact", M{"before": before, "after": sizeOf(system, msgs), "model": lab(chain[cur])})
		}
		var reply string
		var turn M
		var p *Prov
		for { // satu giliran; bila model gagal, pindah ke slot berikutnya dengan ringkasan serah-terima
			er := ""
			reply, turn = "", M{}
			e := try(func() {
				p = prov(chain[cur].provider)
				p.rl = M{}
				u, js := modelReq(p, M{"model": chain[cur].model, "system": system, "messages": msgs, "params": prm, "stream": true})
				modelRun(sig, p, u, js, func(t string, v any) {
					switch t {
					case "text":
						reply += gs(v)
						emit("say", gs(v))
					case "think":
						emit("think", v)
					case "usage":
						for k, vv := range gm(v) {
							turn[k] = vv
						}
					case "error":
						er = gs(v)
					}
				}, hasBackup()) // ada cadangan: gagal cepat tanpa mengulang dengan jeda, langsung pindah
			})
			if e != nil && !j.aborted() {
				er = e.Error()
			}
			if j.aborted() {
				return
			}
			if er == "" && strings.TrimSpace(stripTools(reply)) == "" && !looksTool(reply) && len(parseTools(reply)) == 0 {
				er = "jawaban kosong: model tidak menulis teks maupun memanggil alat" // jangan dianggap selesai
			}
			if er == "" && nudged && x.n == 0 && isPromise(reply) && hasBackup() {
				er = "Model tidak memanggil alat: hanya menjanjikan langkah" // sudah didorong sekali, tetap tidak bertindak: coba model lain
			}
			if er == "" && fmtBad >= 2 && looksTool(reply) && len(parseTools(reply)) == 0 && hasBackup() {
				er = "Model tidak memanggil alat: format alat salah dua kali" // sudah didorong dua kali, tetap salah: model lain
			}
			if er == "" {
				break
			}
			reason := why(er)
			lastErr = er
			isSoft := soft[reason]
			mark(cur, reason) // bermasalah sekali = tidak dipakai lagi; model yang tersisa yang diandalkan
			if next := nextSlot(cur); next >= 0 {
				switchTo(next, reason, "")
				continue
			}
			// Tidak ada model lain. Hanya bila model terakhir ini kena batas sementara, tunggu sebentar lalu coba lagi (maksimal 2 kali); selain itu hentikan dengan ringkasan.
			if isSoft && waits[chain[cur]] < 2 {
				waits[chain[cur]]++
				ms := restMs()
				if p != nil && p.rl != nil {
					if r := time.Duration(nf(p.rl["retry"]) * float64(time.Second)); r > ms {
						ms = r
					}
				}
				if ms > maxWait {
					ms = maxWait
				}
				emit("wait", M{"model": lab(chain[cur]), "secs": math.Ceil(ms.Seconds()), "reason": reason})
				nap(sig, ms)
				if j.aborted() {
					return
				}
				delete(dead, cur)
				badDel(chain[cur])
				nudged = false
				continue
			}
			finish(fmt.Sprintf("Semua model Incode gagal. Terakhir %s: %s", lab(chain[cur]), er), "Isi saldo atau ganti API key, atau pilih model lain di Pengaturan > Incode, lalu kirim \"lanjutkan\". Pekerjaan di atas sudah tersimpan di proyek.")
			return
		}
		lastTurn = turn
		use["in"] = nf(use["in"]) + nf(turn["in"])
		use["out"] = nf(use["out"]) + nf(turn["out"])
		lim := M{}
		if p != nil && p.rl != nil {
			lim = p.rl
		}
		_, hasTpm := lim["tpmLeft"]
		_, hasRpm := lim["rpmLeft"]
		nearOut = (hasTpm && nf(lim["tpmLeft"]) < math.Max(2000, nf(turn["in"])*1.5)) || (hasRpm && nf(lim["rpmLeft"]) <= 1) // sisa kuota tak cukup untuk giliran berikutnya
		if s := stripTools(reply); s != "" {
			lastSay = s
		}
		calls := parseTools(reply)
		if len(calls) == 0 && !reTagAny.MatchString(reply) && !looksTool(reply) {
			if pn < 2 && step < max-1 && isPromise(reply) { // model hanya berjanji ("saya akan melihat…") lalu berhenti: dorong sekali
				nudged = true
				pn++
				dlog("agent", M{"chat": j.chatId, "ev": "dorong-janji", "model": lab(chain[cur]), "reply": dclip(reply, 200)})
				msgs = append(msgs, M{"role": "assistant", "content": reply}, M{"role": "user", "content": "Jangan hanya menjelaskan rencana. Lakukan langkah itu sekarang dengan menulis blok <tool ...> yang sesuai."})
				continue
			}
			v := verdict(x.ledger)                                                                                                                 // gerbang verifikasi: perubahan harus diperiksa, dan bug yang ketahuan harus diperbaiki sebelum tugas dianggap selesai
			if vr < rounds && !x.halt && step < max-1 && v.changed && (!v.verified || v.failing || v.web) && gs(at(I, "perms", "exec")) != "off" { // terminal mati: tidak ada yang bisa dijalankan untuk memeriksa, jangan buang langkah
				vr++
				why2 := "perubahan belum diuji"
				if v.failing {
					t := ""
					if v.end != nil {
						t = tail(v.end.out, 160)
						if t == "" {
							t = v.end.target
						}
					}
					why2 = "perintah terakhir gagal: " + t
				}
				emit("verify", M{"round": vr, "of": rounds, "why": why2})
				pre := "You changed files but have not verified them. "
				if v.failing {
					o := ""
					if v.end != nil {
						o = tail(v.end.out, 800)
					}
					pre = fmt.Sprintf("Your last command failed:\n%s\n\nFind the cause and fix it with tools, then run it again. ", o)
				}
				if v.web {
					pre += "You changed a web page: call view_page on it and check the result against the request. "
				}
				msgs = append(msgs, M{"role": "assistant", "content": reply}, M{"role": "user", "content": pre + "Before finishing: run the project or a check suited to it (syntax check, tests, build, or a short run), and re-read the user's request to confirm every requirement is met. If anything fails or is missing, fix it with tools and verify again. Only when everything works, answer WITHOUT any tool block with a short summary."})
				continue
			}
			bad := verdict(x.ledger)
			un := unapplied(x.ledger) // jawaban model bisa mengaku sudah mengubah berkas padahal penulisan ditolak atau gagal: tampilkan fakta dari catatan alat
			txt := strings.TrimSpace(reply)
			if txt == "" {
				txt = "(model tidak memberi jawaban)"
			}
			if bad.changed && bad.failing {
				t, o := "", ""
				if bad.end != nil {
					t, o = tail(bad.end.target, 80), tail(bad.end.out, 300)
				}
				txt += fmt.Sprintf("\n\n⚠ Pemeriksaan terakhir masih gagal (%s): %s\nKirim pesan lanjutan untuk meneruskan perbaikan.", t, o)
			}
			if len(un) > 0 {
				l := []string{}
				for _, e := range un {
					t := e.target
					if t == "" {
						t = "(path kosong)"
					}
					l = append(l, fmt.Sprintf("%s (%s)", t, tail(e.out, 120)))
				}
				txt += fmt.Sprintf("\n\n⚠ Berkas ini TIDAK berhasil diubah: %s. Bila jawaban di atas menyebut perubahan pada berkas itu, perubahan tersebut belum terjadi. Kirim \"lanjutkan\" untuk mencoba lagi.", strings.Join(l, ", "))
			}
			dlog("agent", M{"chat": j.chatId, "ev": "selesai-tanpa-alat", "model": lab(chain[cur]), "langkah": step, "tool": x.n, "reply": dclip(txt, 200)})
			deliver(txt)
			return
		}
		msgs = append(msgs, M{"role": "assistant", "content": reply})
		if len(calls) > 0 {
			pn = 0
		}
		if len(calls) == 0 {
			fmtBad++
			m := "Your tool call was not understood (invalid, cut off, or a different syntax such as DSML/function_calls/JSON). Write it again using exactly this format, e.g. <tool name=\"read_file\" path=\"FILE\" start=\"1\" end=\"200\" /> or <tool name=\"write_file\" path=\"FILE\">content</tool>."
			if isCut(reply) {
				m = CUT_MSG
			}
			msgs = append(msgs, M{"role": "user", "content": m})
			continue
		}
		out := []string{}
		for _, c := range calls {
			out = append(out, x.runTool(c))
			if j.aborted() {
				return
			}
		}
		if isCut(reply) {
			out = append(out, fmt.Sprintf("<tool_result name=\"system\">\n%s\n</tool_result>", CUT_MSG))
		}
		msgs = append(msgs, M{"role": "user", "content": strings.Join(out, "\n\n")})
	}
	emit("text", fmt.Sprintf("Batas %d langkah tercapai.\n\n%s\n\nKirim pesan lanjutan untuk meneruskan.", max, ledgerText(x.ledger, lastSay)))
}
