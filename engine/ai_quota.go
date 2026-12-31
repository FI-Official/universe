// Kuota per provider. Tiga sumber, dan setiap angka diberi label asalnya:
//  1. terdeteksi : header, API batas, atau galat 429 dari provider (lihat limits.go).
//  2. balance : saldo dari API provider (DeepSeek, OpenRouter, Moonshot). Nyata, hanya untuk provider yang menyediakannya.
//  3. rules   : batas yang DIISI PENGGUNA (mis. 1 jt token / 7 hari), dihitung dari buku pemakaian Universe AI (data/usage.jsonl).
//     Hanya pemakaian lewat Universe AI yang tercatat; pemakaian di luar Universe AI tidak terlihat.
//
// Tidak ada angka karangan: provider tanpa sumber (1) atau (2) dan tanpa aturan buatan pengguna dilaporkan "belum diatur".
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- buku pemakaian ----------
type qEnt struct {
	T  int64  `json:"t"`
	P  string `json:"p"`
	M  string `json:"m"`
	I  int    `json:"i"`
	O  int    `json:"o"`
	NU bool   `json:"nu,omitempty"` // provider tidak melaporkan token; permintaan tetap dihitung, token tidak ditebak
}

var (
	qMu   sync.Mutex
	qLog  []qEnt
	qInit bool
	reMdl = regexp.MustCompile(`/models/([^:/?]+)`)
)

func qFile() string { return filepath.Join(DATA, "usage.jsonl") }

func qLoad() { // qMu harus terkunci
	if qInit {
		return
	}
	qInit = true
	if DATA == "" {
		return
	}
	b, err := os.ReadFile(qFile())
	if err != nil {
		return
	}
	cut, dropped := time.Now().AddDate(0, 0, -40).UnixMilli(), false
	var keep []string
	for _, ln := range strings.Split(string(b), "\n") {
		var e qEnt
		if ln == "" || json.Unmarshal([]byte(ln), &e) != nil {
			continue
		}
		if e.T < cut {
			dropped = true
			continue
		}
		qLog = append(qLog, e)
		keep = append(keep, ln)
	}
	if dropped { // simpan 40 hari terakhir saja
		_ = os.WriteFile(qFile()+".tmp", []byte(strings.Join(keep, "\n")+"\n"), 0o600)
		_ = os.Rename(qFile()+".tmp", qFile())
	}
}

func qSnap() []qEnt {
	qMu.Lock()
	defer qMu.Unlock()
	qLoad()
	return qLog[:len(qLog):len(qLog)]
}

func qRecord(prov, model string, in, out float64, nu bool) {
	if prov == "" {
		return
	}
	e := qEnt{time.Now().UnixMilli(), prov, model, int(in), int(out), nu}
	qMu.Lock()
	defer qMu.Unlock()
	qLoad()
	qLog = append(qLog, e)
	if DATA == "" {
		return
	}
	b, _ := json.Marshal(e)
	if fh, err := os.OpenFile(qFile(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		fh.Write(append(b, '\n'))
		fh.Close()
	}
}

func qModelOf(j M, u string) string {
	if m := gs(j["model"]); m != "" {
		return m
	}
	if g := reMdl.FindStringSubmatch(u); g != nil { // Gemini: model ada di URL
		return g[1]
	}
	return ""
}

// ---------- aturan buatan pengguna ----------
type qRule struct {
	ID, Prov, Scope, Model, Unit, Period string
	Limit                                float64
}

var qPeriods = map[string]time.Duration{"min": time.Minute, "hour": time.Hour, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour}
var qPerLabel = map[string]string{"min": "menit", "hour": "jam", "24h": "24 jam", "7d": "7 hari", "30d": "30 hari", "day": "hari", "dayutc": "hari (UTC)", "month": "bulan"}

func qRules(prov string) []qRule {
	var out []qRule
	for _, rv := range ga(at(cfg(), "settings", "quota", "rules")) {
		r := gm(rv)
		lim := nf(r["limit"])
		if gs(r["provider"]) != prov || !(lim > 0) {
			continue
		}
		q := qRule{gs(r["id"]), prov, gs(r["scope"]), gs(r["model"]), gs(r["unit"]), gs(r["period"]), lim}
		if q.Scope != "model" && q.Scope != "each" {
			q.Scope = "provider"
		}
		if q.Unit != "request" {
			q.Unit = "token"
		}
		if _, ok := qPerLabel[q.Period]; !ok {
			q.Period = "day"
		}
		if q.Scope == "model" && q.Model == "" {
			continue
		}
		out = append(out, q)
	}
	return out
}

// qWindow: awal jendela dan waktu reset. Jendela bergulir (rolling) tidak punya reset tunggal.
func qWindow(period string, now time.Time) (start, reset time.Time, rolling bool) {
	if d, ok := qPeriods[period]; ok {
		return now.Add(-d), time.Time{}, true
	}
	switch period {
	case "dayutc":
		u := now.UTC()
		s := time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
		return s, s.AddDate(0, 0, 1), false
	case "month":
		s := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
		return s, s.AddDate(0, 1, 0), false
	}
	s := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	return s, s.AddDate(0, 0, 1), false
}

type qMeter struct {
	R            qRule
	Model        string
	Used, Left   float64
	Pct, Rate    float64 // Rate: per menit, dari 30 menit terakhir
	Start, Reset time.Time
	Rolling      bool
	Unknown      int // panggilan tanpa data token (tidak ikut dihitung pada batas token)
}

func qCalc(snap []qEnt, r qRule, model string, now time.Time) qMeter {
	st, rs, roll := qWindow(r.Period, now)
	m := qMeter{R: r, Model: model, Start: st, Reset: rs, Rolling: roll}
	t0, r30, oldest := st.UnixMilli(), now.Add(-30*time.Minute).UnixMilli(), int64(0)
	recent := 0.0
	for _, e := range snap {
		if e.P != r.Prov || e.T < t0 || (r.Scope != "provider" && e.M != model) {
			continue
		}
		v := 1.0
		if r.Unit == "token" {
			if e.NU {
				m.Unknown++
				continue
			}
			v = float64(e.I + e.O)
		}
		m.Used += v
		if oldest == 0 || e.T < oldest {
			oldest = e.T
		}
		if e.T >= r30 {
			recent += v
		}
	}
	if roll && oldest > 0 {
		m.Reset = time.UnixMilli(oldest).Add(now.Sub(st)) // saat pemakaian tertua keluar dari jendela: mulai longgar
	}
	m.Left, m.Pct, m.Rate = math.Max(0, r.Limit-m.Used), m.Used/r.Limit*100, recent/30
	return m
}

func qMetersFor(snap []qEnt, r qRule, now time.Time) []qMeter {
	if r.Scope != "each" {
		return []qMeter{qCalc(snap, r, r.Model, now)}
	}
	st, _, _ := qWindow(r.Period, now)
	seen, ms := map[string]bool{}, []string{}
	for _, e := range snap {
		if e.P == r.Prov && e.T >= st.UnixMilli() && e.M != "" && !seen[e.M] {
			seen[e.M] = true
			ms = append(ms, e.M)
		}
	}
	sort.Strings(ms)
	if len(ms) == 0 {
		return []qMeter{qCalc(snap, r, "", now)}
	}
	var out []qMeter
	for _, m := range ms {
		out = append(out, qCalc(snap, r, m, now))
	}
	return out
}

func qNum(f float64) string {
	switch {
	case f >= 1e6:
		return strings.TrimSuffix(strconv.FormatFloat(f/1e6, 'f', 1, 64), ".0") + " jt"
	case f >= 1e3:
		return strings.TrimSuffix(strconv.FormatFloat(f/1e3, 'f', 1, 64), ".0") + " rb"
	}
	return strconv.FormatFloat(f, 'f', 0, 64)
}
func qUnit(r qRule) string {
	if r.Unit == "request" {
		return "permintaan"
	}
	return "token"
}

// ---------- saldo dari API provider ----------
var (
	balMu sync.Mutex
	balC  = map[string]M{}
)

func balKind(p *Prov) string {
	u, err := url.Parse(p.Base)
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	switch {
	case h == "deepseek.com" || strings.HasSuffix(h, ".deepseek.com"):
		return "deepseek"
	case h == "openrouter.ai" || strings.HasSuffix(h, ".openrouter.ai"):
		return "openrouter"
	case strings.Contains(h, "moonshot"):
		return "moonshot"
	}
	return ""
}

func balFetch(p *Prov) M {
	k := balKind(p)
	if k == "" {
		return nil
	}
	u, _ := url.Parse(p.Base)
	org := u.Scheme + "://" + u.Host
	res := M{"kind": k, "at": float64(time.Now().UnixMilli()), "verified": true}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := try(func() {
		lines := []any{}
		switch k {
		case "deepseek": // GET /user/balance: is_available + balance_infos[{currency,total_balance,granted_balance,topped_up_balance}]
			j := readJSON(up(ctx, p, org+"/user/balance"))
			res["avail"] = j["is_available"] != false
			for _, b := range ga(j["balance_infos"]) {
				m := gm(b)
				lines = append(lines, fmt.Sprintf("Saldo %s %s (isi ulang %s, hadiah %s)", gs(m["currency"]), gs(m["total_balance"]), gs(m["topped_up_balance"]), gs(m["granted_balance"])))
			}
		case "openrouter": // GET /api/v1/key: limit, limit_remaining (null = tanpa batas dolar), usage, usage_daily
			d := gm(readJSON(up(ctx, p, org+"/api/v1/key"))["data"])
			if d == nil {
				throw("format tanggapan tidak dikenali")
			}
			res["avail"] = d["limit_remaining"] == nil || nf(d["limit_remaining"]) > 0
			if d["limit_remaining"] != nil {
				lines = append(lines, fmt.Sprintf("Sisa batas kunci $%.4f dari $%.2f", nf(d["limit_remaining"]), nf(d["limit"])))
			} else {
				lines = append(lines, "Kunci ini tanpa batas dolar sendiri")
			}
			if f := gm(d["free_model_daily_requests"]); f != nil {
				res["rows"] = []any{M{"metric": "free", "period": "dayutc", "limit": nf(f["limit"]), "left": nf(f["remaining"])}}
			}
			if bg := gm(d["effective_budget"]); bg != nil && bg["remaining_usd"] != nil {
				lines = append(lines, fmt.Sprintf("Sisa anggaran $%.2f dari $%.2f", nf(bg["remaining_usd"]), nf(bg["limit_usd"])))
			}
			lines = append(lines, fmt.Sprintf("Terpakai hari ini (UTC) $%.4f, total $%.4f", nf(d["usage_daily"]), nf(d["usage"])))
			if d["is_free_tier"] == true {
				lines = append(lines, "Akun tingkat gratis (model :free punya batas harian sendiri)")
			}
		case "moonshot": // GET /v1/users/me/balance: data.available_balance (format dari dokumentasi, belum diuji dengan akun nyata)
			res["verified"] = false
			bu := org + "/v1/users/me/balance"
			if strings.HasSuffix(strings.TrimRight(p.Base, "/"), "/v1") {
				bu = strings.TrimRight(p.Base, "/") + "/users/me/balance"
			}
			d := gm(readJSON(up(ctx, p, bu))["data"])
			if d == nil || d["available_balance"] == nil {
				throw("format tanggapan tidak dikenali")
			}
			res["avail"] = nf(d["available_balance"]) > 0
			lines = append(lines, fmt.Sprintf("Saldo tersedia %v (tunai %v, voucher %v)", d["available_balance"], d["cash_balance"], d["voucher_balance"]))
		}
		res["lines"] = lines
	}); err != nil {
		delete(res, "avail")
		res["err"] = clipS(redact(err.Error()), 300)
	}
	return res
}

func balGet(id string, maxAge time.Duration) M {
	balMu.Lock()
	b := balC[id]
	balMu.Unlock()
	if b != nil && time.Since(time.UnixMilli(int64(nf(b["at"])))) < maxAge {
		return b
	}
	p := provOK(id)
	if p == nil {
		return nil
	}
	b = balFetch(p)
	if b != nil {
		balMu.Lock()
		balC[id] = b
		balMu.Unlock()
	}
	return b
}
func balPeek(id string) M {
	balMu.Lock()
	defer balMu.Unlock()
	return balC[id]
}

// quotaPreheat: baca saldo provider rantai Incode sekali di awal (cache 10 menit), supaya penjaga punya data.
func quotaPreheat(ids []string) {
	seen := map[string]bool{}
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			try(func() { balGet(id, 10*time.Minute) })
		}
	}
}

// ---------- penjaga ----------
type qVerdict struct {
	Low, Hard bool // Hard: sudah habis, ringkasan oleh model itu sendiri tidak ada gunanya
	Why       string
	Until     time.Time
}

func quotaGuardOn(I M) bool { return I["quotaGuard"] != false }
func quotaSwitchPct(I M) float64 {
	if v := nf(I["quotaSwitchPct"]); v >= 10 && v <= 100 {
		return v
	}
	return 90
}

// quotaLow: apakah model ini sebaiknya diganti sebelum giliran berikutnya? perTurn = perkiraan token satu giliran, perIn = token masukan giliran terakhir.
func quotaLow(prov, model string, perTurn, perIn, swPct float64) qVerdict {
	now, snap := time.Now(), qSnap()
	var first qVerdict
	hit := func(v qVerdict) bool {
		if !first.Low {
			first = v
		}
		return v.Hard
	}
	for _, r := range qRules(prov) {
		if r.Scope == "model" && r.Model != model {
			continue
		}
		m := qCalc(snap, r, model, now)
		low := m.Pct >= swPct || (r.Unit == "token" && m.Left < 1.5*perTurn) || (r.Unit == "request" && m.Left <= 1)
		if low && hit(qVerdict{true, m.Pct >= 100 || m.Left < perTurn && r.Unit == "token", fmt.Sprintf("kuota terpakai %.0f%% (batas %s %s per %s)", math.Min(m.Pct, 999), qNum(r.Limit), qUnit(r), qPerLabel[r.Period]), m.Reset}) {
			return first
		}
	}
	if l := liveGet(prov, model); l != nil {
		ok := func(rk string) bool { // data header masih berlaku: jendelanya belum reset, atau tanpa info reset baru ≤90 dtk
			if t := nf(l[rk]); t > 0 {
				return float64(now.UnixMilli()) < t
			}
			return now.UnixMilli()-int64(nf(l["at"])) < 90000
		}
		long := func(rk string) (time.Time, bool) { // reset lebih dari 90 dtk: batas per menit yang pulih cepat tidak layak ganti model
			t := time.UnixMilli(int64(nf(l[rk])))
			return t, nf(l[rk]) > 0 && t.Sub(now) > 90*time.Second
		}
		if v, has := l["rpmLeft"]; has && v != nil && nf(v) <= 1 && ok("rpmReset") {
			if t, lg := long("rpmReset"); lg && hit(qVerdict{true, true, "sisa permintaan menurut provider habis", t}) {
				return first
			}
		}
		if v, has := l["tpmLeft"]; has && v != nil && nf(v) < math.Max(2000, perIn*1.5) && ok("tpmReset") {
			if t, lg := long("tpmReset"); lg && hit(qVerdict{true, false, "sisa token menurut provider hampir habis", t}) {
				return first
			}
		}
	}
	if b := balPeek(prov); b != nil && time.Since(time.UnixMilli(int64(nf(b["at"])))) < 10*time.Minute && b["avail"] == false {
		hit(qVerdict{true, true, "saldo provider habis (menurut API provider)", now.Add(time.Hour)})
	}
	return first
}

// ---------- API ----------
func qSum(snap []qEnt, prov string, from time.Time) M {
	in, out, req, nu := 0, 0, 0, 0
	for _, e := range snap {
		if e.P == prov && e.T >= from.UnixMilli() {
			in, out, req = in+e.I, out+e.O, req+1
			if e.NU {
				nu++
			}
		}
	}
	return M{"in": in, "out": out, "req": req, "nu": nu}
}

func qMs(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return float64(t.UnixMilli())
}

func quotaOne(pm M, snap []qEnt, now time.Time) M {
	id := gs(pm["id"])
	o := M{"id": id, "name": gs(pm["name"]), "type": gs(pm["type"])}
	kind, bk := "", ""
	if p := provOK(id); p != nil {
		kind, bk = provKind(p.Base), balKind(p)
	}
	o["canBalance"], o["balKind"] = bk != "", bk
	o["kind"], o["note"], o["probe"] = kind, limNotes[kind], limProbeKind(kind)
	o["limits"] = limModels(id)
	if b := balPeek(id); b != nil {
		o["balance"] = b
	}
	ms, top := []any{}, 0.0
	for _, r := range qRules(id) {
		for _, m := range qMetersFor(snap, r, now) {
			top = math.Max(top, m.Pct)
			eta := any(nil)
			if m.Rate > 0 && m.Left > 0 && m.Left/m.Rate <= 7*24*60 { // perkiraan lebih dari 7 hari dari laju 30 menit tidak bermakna
				eta = math.Round(m.Left / m.Rate)
			}
			ms = append(ms, M{"rule": r.ID, "scope": r.Scope, "model": m.Model, "unit": r.Unit, "period": r.Period, "limit": r.Limit, "used": m.Used, "left": m.Left, "pct": math.Round(m.Pct*10) / 10, "start": qMs(m.Start), "reset": qMs(m.Reset), "rolling": m.Rolling, "unknown": m.Unknown, "etaMin": eta})
		}
	}
	o["meters"], o["maxPct"] = ms, top
	d0 := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	o["usage"] = M{"today": qSum(snap, id, d0), "d7": qSum(snap, id, now.AddDate(0, 0, -7)), "d30": qSum(snap, id, now.AddDate(0, 0, -30))}
	type mt struct {
		m       string
		in, out int
		n       int
	}
	agg := map[string]*mt{}
	for _, e := range snap {
		if e.P == id && e.T >= now.AddDate(0, 0, -7).UnixMilli() && e.M != "" {
			a := agg[e.M]
			if a == nil {
				a = &mt{m: e.M}
				agg[e.M] = a
			}
			a.in, a.out, a.n = a.in+e.I, a.out+e.O, a.n+1
		}
	}
	l := []*mt{}
	for _, a := range agg {
		l = append(l, a)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].in+l[i].out > l[j].in+l[j].out })
	tm := []any{}
	for i, a := range l {
		if i == 8 {
			break
		}
		tm = append(tm, M{"model": a.m, "in": a.in, "out": a.out, "req": a.n})
	}
	o["models"] = tm
	return o
}

func quotaAPI(w http.ResponseWriter, r *http.Request) bool {
	p, m := r.URL.Path, r.Method
	switch {
	case p == "/api/quota" && m == "GET":
		snap, now := qSnap(), time.Now()
		out := []any{}
		for _, pv := range ga(cfg()["providers"]) {
			if pm := gm(pv); gs(pm["id"]) != "" {
				out = append(out, quotaOne(pm, snap, now))
			}
		}
		since := any(nil)
		if len(snap) > 0 {
			since = float64(snap[0].T)
		}
		send(w, M{"providers": out, "now": float64(now.UnixMilli()), "since": since})
	case p == "/api/quota/refresh" && m == "POST": // baca saldo dari API provider sekarang (bila provider menyediakannya)
		id := gs(jbody(r)["provider"])
		pv := provOK(id)
		if pv == nil {
			send(w, M{"error": "Provider belum dipilih atau tidak ditemukan"}, 400)
			return true
		}
		b := balGet(id, 0)
		o := quotaOne(pv.raw, qSnap(), time.Now())
		o["refreshed"] = b != nil
		send(w, o)
	case p == "/api/quota/probe" && m == "POST": // deteksi batas satu model (lihat limProbe)
		j := jbody(r)
		pv, model := provOK(gs(j["provider"])), gs(j["model"])
		if pv == nil || model == "" {
			send(w, M{"error": "Provider atau model belum dipilih"}, 400)
			return true
		}
		e := limProbe(pv, model)
		o := quotaOne(pv.raw, qSnap(), time.Now())
		o["probeErr"] = e
		send(w, o)
	default:
		return false
	}
	return true
}
