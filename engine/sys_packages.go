// Daftar tools yang terpasang di Termux (paket dpkg) beserta info dan cara pakainya (menggantikan tools.js).
package main

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type runRes struct {
	out, err string
	ok       bool
}

func runCmd(cmd string, args []string, ms time.Duration) runRes {
	ctx, cancel := context.WithTimeout(context.Background(), ms)
	defer cancel()
	c := exec.CommandContext(ctx, cmd, args...)
	c.Env = append(os.Environ(), "LC_ALL=C", "NO_COLOR=1", "TERM=dumb")
	var o, e bytes.Buffer
	c.Stdout, c.Stderr = &o, &e // stdin tertutup (/dev/null): program yang menunggu masukan tidak menggantung
	err := c.Run()
	return runRes{o.String(), e.String(), err == nil}
}

var reTName = regexp.MustCompile(`(?i)^[a-z0-9][a-z0-9+.\-]{0,80}$`)

func clipT(s string, n int) string {
	if len(s) > n {
		return s[:n] + "\n…"
	}
	return s
}

// Cadangan bila dpkg tidak ada: nama program di PATH saja.
func scanPathTools() []any {
	seen := map[string]M{}
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		es, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range es {
			if _, ok := seen[e.Name()]; ok {
				continue
			}
			p := filepath.Join(d, e.Name())
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
				seen[e.Name()] = M{"name": e.Name(), "version": "", "summary": p}
			}
		}
	}
	names := make([]string, 0, len(seen))
	for n := range seen {
		names = append(names, n)
	}
	sort.Strings(names)
	out := []any{}
	for _, n := range names {
		out = append(out, seen[n])
	}
	return out
}
func termuxList() M {
	r := runCmd("dpkg-query", []string{"-W", "-f=${Package}\t${Version}\t${binary:Summary}\n"}, 15*time.Second)
	if r.ok && strings.TrimSpace(r.out) != "" {
		items := []M{}
		for _, l := range strings.Split(r.out, "\n") {
			if l == "" {
				continue
			}
			p := strings.SplitN(l, "\t", 3)
			for len(p) < 3 {
				p = append(p, "")
			}
			items = append(items, M{"name": p[0], "version": p[1], "summary": p[2]})
		}
		sort.SliceStable(items, func(i, j int) bool { return nameLess(gs(items[i]["name"]), gs(items[j]["name"])) })
		db := pkgDB()
		for _, x := range items {
			x["label"], x["why"] = pkgLabel(gs(x["name"]), db)
		}
		out := make([]any, len(items))
		for i, x := range items {
			out[i] = x
		}
		return M{"source": "dpkg", "items": out}
	}
	return M{"source": "path", "items": scanPathTools()}
}
func whichBin(name string) string {
	for _, d := range filepath.SplitList(os.Getenv("PATH")) {
		p := filepath.Join(d, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}

var reDF = regexp.MustCompile(`^([A-Za-z-]+):\s?(.*)$`)

// Info statis dari dpkg (cepat, tidak menjalankan program apa pun).
func termuxInfo(name string) M {
	if !reTName.MatchString(name) {
		throw("Nama paket tidak valid")
	}
	s := runCmd("dpkg-query", []string{"-s", name}, 4*time.Second)
	if !s.ok {
		exe := whichBin(name) // bukan paket dpkg, tapi mungkin program di PATH (mis. dipasang lewat npm/pip)
		if exe == "" {
			throw("Paket atau program tidak ditemukan: %s", name)
		}
		return M{"name": name, "version": "", "summary": "", "description": "", "homepage": "", "size": "", "depends": []any{}, "exes": []any{exe}, "main": exe}
	}
	f := map[string]string{}
	k := ""
	for _, l := range strings.Split(s.out, "\n") {
		if m := reDF.FindStringSubmatch(l); m != nil && !strings.HasPrefix(l, " ") {
			k = m[1]
			f[k] = m[2]
		} else if k != "" && strings.HasPrefix(l, " ") {
			t := strings.TrimSpace(l)
			if t == "." {
				t = ""
			}
			f[k] += "\n" + t
		}
	}
	files := strings.Split(runCmd("dpkg-query", []string{"-L", name}, 4*time.Second).out, "\n")
	exes := []any{}
	seen := map[string]bool{}
	for _, p := range files {
		if regexp.MustCompile(`/bin/[^/]+$`).MatchString(p) && !seen[p] {
			if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
				seen[p] = true
				exes = append(exes, p)
			}
		}
	}
	if len(exes) > 40 {
		exes = exes[:40]
	}
	desc := strings.SplitN(f["Description"], "\n", 2)
	summary, rest := desc[0], ""
	if len(desc) > 1 {
		rest = strings.TrimSpace(desc[1])
	}
	size := ""
	if f["Installed-Size"] != "" {
		size = f["Installed-Size"] + " KB"
	}
	deps := []any{}
	for _, d := range strings.Split(f["Depends"], ",") {
		d = strings.TrimSpace(d)
		if i := strings.IndexAny(d, " ("); i >= 0 {
			d = d[:i]
		}
		if d != "" && len(deps) < 20 {
			deps = append(deps, d)
		}
	}
	main := ""
	for _, e := range exes {
		if filepath.Base(gs(e)) == name {
			main = gs(e)
			break
		}
	}
	if main == "" && len(exes) > 0 {
		main = gs(exes[0])
	}
	return M{"name": name, "version": f["Version"], "summary": summary, "description": rest, "homepage": f["Homepage"], "size": size, "depends": deps, "exes": exes, "main": main}
}

// Menjalankan program asli (--version dan --help), jadi dipisah dari info statis dan hanya dipanggil pengguna lewat klik.
func termuxHelp(name string) M {
	i := termuxInfo(name)
	main := gs(i["main"])
	if main == "" {
		return M{"version": "", "help": "", "note": "Paket ini tidak punya perintah yang bisa dijalankan (mungkin library)."}
	}
	ch := make(chan runRes, 2)
	go func() { ch <- runCmd(main, []string{"--version"}, 3*time.Second) }()
	hr := runCmd(main, []string{"--help"}, 3*time.Second)
	vr := <-ch
	first := func(r runRes) string {
		if t := strings.TrimSpace(r.out); t != "" {
			return t
		}
		return strings.TrimSpace(r.err)
	}
	lines := func(s string, n int) string {
		l := strings.Split(s, "\n")
		if len(l) > n {
			l = l[:n]
		}
		return strings.Join(l, "\n")
	}
	note := ""
	if first(hr) == "" && first(vr) == "" {
		note = "Program ini tidak menjawab --version maupun --help. Coba: man " + name + " atau " + filepath.Base(main) + " -h"
	}
	return M{"exe": main, "version": clipT(lines(first(vr), 4), 400), "help": clipT(lines(first(hr), 45), 4000), "note": note}
}

// ---------- copot paket ----------
type pkgInfo struct {
	core bool     // Essential atau Priority: required menurut dpkg
	deps []string // Depends + Pre-Depends (tiap entri bisa "a | b")
}

// pkgCore: tanpa ini Termux atau apt tidak bisa dipakai lagi. Tidak bisa dicopot lewat Universe AI.
var pkgCore = map[string]bool{"apt": true, "bash": true, "coreutils": true, "dash": true, "dpkg": true, "termux-tools": true, "termux-exec": true,
	"termux-keyring": true, "termux-am": true, "termux-am-socket": true, "termux-core": true, "libandroid-support": true, "libandroid-posix-semaphore": true,
	"libc++": true, "openssl": true, "ca-certificates": true, "curl": true, "libcurl": true, "tar": true, "gzip": true, "xz-utils": true, "libbz2": true,
	"liblzma": true, "zlib": true, "sed": true, "grep": true, "findutils": true, "gawk": true, "diffutils": true, "procps": true, "util-linux": true,
	"readline": true, "ncurses": true, "debianutils": true, "gpgv": true}

// pkgUsed: dipakai fitur Universe AI. Boleh dicopot, tetapi fiturnya berhenti.
var pkgUsed = map[string]string{
	"golang": "membangun mesin Universe AI saat diperbarui", "llama-cpp": "menjalankan model lokal", "chromium": "browser headless untuk tangkapan layar Incode",
	"x11-repo": "sumber paket browser headless", "nodejs": "memeriksa sintaks JavaScript di Incode dan model suara .cact", "nodejs-lts": "memeriksa sintaks JavaScript di Incode dan model suara .cact",
	"git": "dipakai perintah git di Incode",
}

func pkgDB() map[string]pkgInfo {
	r := runCmd("dpkg-query", []string{"-W", "-f=${Package}\t${db:Status-Abbrev}\t${Essential}\t${Priority}\t${Depends}\t${Pre-Depends}\n"}, 15*time.Second)
	return parsePkgDB(r.out)
}

func parsePkgDB(out string) map[string]pkgInfo {
	db := map[string]pkgInfo{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Split(l, "\t")
		if len(f) < 6 || !strings.HasPrefix(f[1], "ii") { // hanya yang benar-benar terpasang
			continue
		}
		p := pkgInfo{core: f[2] == "yes" || f[3] == "required"}
		for _, d := range strings.Split(f[4]+","+f[5], ",") {
			if d = strings.TrimSpace(d); d != "" {
				p.deps = append(p.deps, d)
			}
		}
		db[f[0]] = p
	}
	return db
}

// pkgNeededBy: paket terpasang yang bergantung pada name (alternatif "a | b" tidak dihitung bila yang lain terpasang).
func pkgNeededBy(name string, db map[string]pkgInfo) []string {
	out := []string{}
	for n, p := range db {
		for _, d := range p.deps {
			hit, other := false, false
			for _, alt := range strings.Split(d, "|") {
				a := strings.TrimSpace(alt)
				if i := strings.IndexAny(a, " (:"); i >= 0 {
					a = a[:i]
				}
				if a == name {
					hit = true
				} else if _, ok := db[a]; ok {
					other = true
				}
			}
			if hit && !other && n != name {
				out = append(out, n)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// pkgLabel: locked (inti) > universe > used (dipakai paket lain) > safe.
func pkgLabel(name string, db map[string]pkgInfo) (string, string) {
	if pkgCore[name] || db[name].core {
		return "locked", "Bagian inti Termux. Kalau dicopot, Termux bisa rusak."
	}
	if why := pkgUsed[name]; why != "" {
		return "universe", "Dipakai Universe AI untuk " + why + "."
	}
	if by := pkgNeededBy(name, db); len(by) > 0 {
		list := strings.Join(by[:min(5, len(by))], ", ")
		if len(by) > 5 {
			list += " dan lainnya"
		}
		return "used", "Dibutuhkan " + strconv.Itoa(len(by)) + " paket: " + list + "."
	}
	return "safe", "Tidak ada paket lain yang membutuhkannya."
}

var reRemv = regexp.MustCompile(`(?m)^Remv (\S+)`)

// pkgPlan menyimulasikan pencopotan (apt-get -s): apa saja yang benar-benar akan ikut terhapus.
func pkgPlan(name string) (M, error) {
	db := pkgDB()
	if _, ok := db[name]; !ok || !reTName.MatchString(name) {
		return nil, errors.New("paket tidak terpasang")
	}
	sim := runCmd("apt-get", []string{"-s", "remove", "--", name}, 30*time.Second)
	if !sim.ok {
		dlog("pkg-plan", M{"name": name, "out": clipS(lastLines(sim.err+sim.out, 30), 3000)})
		return nil, errors.New("Dampak pencopotan tidak bisa dihitung. Rinciannya ada di log.")
	}
	label, why := pkgLabel(name, db)
	also := []any{}
	for _, m := range reRemv.FindAllStringSubmatch(sim.out, -1) {
		n := strings.SplitN(m[1], ":", 2)[0]
		if n == name {
			continue
		}
		also = append(also, n)
		switch l, _ := pkgLabel(n, db); {
		case l == "locked":
			label, why = "locked", "Pencopotan ini ikut menghapus "+n+", bagian inti Termux."
		case l == "universe" && label != "locked":
			label, why = "universe", "Pencopotan ini ikut menghapus "+n+", yang dipakai Universe AI."
		case label == "safe":
			label, why = "used", "Paket lain ikut terhapus."
		}
	}
	return M{"name": name, "label": label, "why": why, "also": also}, nil
}

var pkgMu sync.Mutex // satu pencopotan dalam satu waktu

// pkgRemove: yang tidak aman wajib dikonfirmasi dengan mengetik nama paketnya; yang inti selalu ditolak.
func pkgRemove(name, confirm string) (M, error) {
	if !pkgMu.TryLock() {
		return nil, errors.New("pencopotan lain masih berjalan")
	}
	defer pkgMu.Unlock()
	lmInst.Lock()
	busy := lmInst.running
	lmInst.Unlock()
	if busy {
		return nil, errors.New("unduhan paket masih berjalan. Tunggu selesai dulu")
	}
	plan, err := pkgPlan(name)
	if err != nil {
		return nil, err
	}
	switch {
	case plan["label"] == "locked":
		return nil, errors.New(gs(plan["why"]) + " Tidak bisa dicopot dari Universe AI.")
	case plan["label"] != "safe" && confirm != name:
		return nil, errors.New("ketik nama paketnya persis untuk melanjutkan")
	}
	r := runCmd("apt-get", []string{"remove", "-y", "--", name}, 5*time.Minute)
	dlog("pkg-remove", M{"name": name, "ok": r.ok, "also": plan["also"], "out": clipS(lastLines(r.err+r.out, 30), 3000)})
	if !r.ok {
		return nil, errors.New("Gagal mencopot " + name + ". Rinciannya ada di log.")
	}
	return M{"removed": append([]any{name}, ga(plan["also"])...)}, nil
}

func pkgAPI(w http.ResponseWriter, r *http.Request) bool {
	p, m := r.URL.Path, r.Method
	if !(p == "/api/pkg/plan" && m == "GET") && !(p == "/api/pkg/remove" && m == "POST") {
		return false
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		send(w, M{"error": "permintaan lintas situs ditolak"}, 403)
		return true
	}
	if !LOOPBACK {
		send(w, M{"error": noLoopback}, 403)
		return true
	}
	var out M
	var err error
	if m == "GET" {
		out, err = pkgPlan(r.URL.Query().Get("name"))
	} else {
		b := jbody(r)
		out, err = pkgRemove(gs(b["name"]), gs(b["confirm"]))
	}
	if err != nil {
		send(w, M{"error": err.Error()}, 400)
	} else {
		send(w, out)
	}
	return true
}
