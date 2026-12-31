// Melihat halaman web yang dibuat Incode (menggantikan shot.js): tangkapan layar lewat browser headless (bila terpasang)
// + pemeriksaan struktur tanpa browser.
package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

var browserCands = []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome", "brave-browser", "microsoft-edge"}

// UNIVERSE_BROWSER: path browser sendiri (juga dipakai tes).
func browserPath() string {
	if b := os.Getenv("UNIVERSE_BROWSER"); b != "" {
		return b
	}
	for _, c := range browserCands {
		if p := whichBin(c); p != "" {
			return p
		}
	}
	return ""
}

func shoot(bin, file, out string, w, h int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, bin, "--headless", "--disable-gpu", "--no-sandbox", "--hide-scrollbars", "--virtual-time-budget=4000", fmt.Sprintf("--window-size=%d,%d", w, h), "--screenshot="+out, "file://"+file)
	c.Env = append(os.Environ(), "TERM=dumb")
	c.Run()
	st, err := os.Stat(out)
	return err == nil && st.Size() > 0
}

// nodeCheck: periksa sintaks JS dengan `node --check` bila node terpasang; tanpa node, pemeriksaan ini dilewati.
func nodeCheck(code, ext string) string {
	node := whichBin("node")
	if node == "" {
		return ""
	}
	tmp := filepath.Join(os.TempDir(), fmt.Sprintf("universe-chk-%d-%d%s", os.Getpid(), time.Now().UnixNano(), ext))
	os.WriteFile(tmp, []byte(code), 0o600)
	defer os.Remove(tmp)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	var e bytes.Buffer
	c := exec.CommandContext(ctx, node, "--check", tmp)
	c.Stderr = &e
	if c.Run() == nil {
		return ""
	}
	for _, l := range strings.Split(e.String(), "\n") {
		if strings.Contains(l, "Error") {
			return l
		}
	}
	return "kesalahan sintaks"
}

var (
	reID1    = regexp.MustCompile(`\bid\s*=\s*["']([^"']+)["']`)
	reTitleH = regexp.MustCompile(`(?i)<title[^>]*>\s*\S`)
	reViewp  = regexp.MustCompile(`(?i)<meta[^>]+name=["']viewport["']`)
	reH1     = regexp.MustCompile(`(?i)<h1\b`)
	reImg    = regexp.MustCompile(`(?i)<img\b[^>]*>`)
	reAlt    = regexp.MustCompile(`\balt=`)
	reRef    = regexp.MustCompile(`(?i)<(?:script|link|img|source|video|audio)\b[^>]*?\b(?:src|href)\s*=\s*["']([^"']+)["'][^>]*>`)
	reAbs    = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9+.-]*:|//|#)`)
	reScript = regexp.MustCompile(`(?i)<script\b([^>]*)>([\s\S]*?)</script>`)
	reSrc    = regexp.MustCompile(`\bsrc\s*=`)
	reType   = regexp.MustCompile(`(?i)type\s*=\s*["']([^"']*)`)
	reModule = regexp.MustCompile(`(?i)type\s*=\s*["']module`)
	reGetId  = regexp.MustCompile(`getElementById\(\s*["']([^"']+)["']\s*\)|querySelector(?:All)?\(\s*["']#([\w-]+)["']\s*\)`)
	reDyn    = regexp.MustCompile(`createElement|innerHTML|\.id\s*=`)
	reStyle  = regexp.MustCompile(`(?i)<style\b[^>]*>([\s\S]*?)</style>`)
	reLinkSt = regexp.MustCompile(`(?i)<link\b[^>]*rel=["']stylesheet["'][^>]*href=["']([^"']+)["']`)
	reCmt    = regexp.MustCompile(`/\*[\s\S]*?\*/`)
)

// shotInspect: pemeriksaan struktur, tidak butuh browser. Mengembalikan teks ringkas berisi temuan.
func shotInspect(file string) string {
	hb, err := os.ReadFile(file)
	must(err)
	html := string(hb)
	dir := filepath.Dir(file)
	out := []string{}
	add := func(s string) { out = append(out, "- "+s) }
	ids := map[string]bool{}
	var ids2 []string
	for _, m := range reID1.FindAllStringSubmatch(html, -1) {
		ids[m[1]] = true
		ids2 = append(ids2, m[1])
	}
	if !reTitleH.MatchString(html) {
		add("tidak ada <title>")
	}
	if !reViewp.MatchString(html) {
		add(`tidak ada <meta name="viewport"> (tampilan ponsel bisa salah ukuran)`)
	}
	if h1 := len(reH1.FindAllString(html, -1)); h1 != 1 {
		add(fmt.Sprintf("jumlah <h1> = %d (idealnya 1)", h1))
	}
	noAlt := 0
	for _, t := range reImg.FindAllString(html, -1) {
		if !reAlt.MatchString(t) {
			noAlt++
		}
	}
	if noAlt > 0 {
		add(fmt.Sprintf("%d gambar tanpa atribut alt", noAlt))
	}
	type sc struct {
		name, code string
		mod        bool
	}
	var codes []sc
	for _, m := range reRef.FindAllStringSubmatch(html, -1) {
		u := regexp.MustCompile(`[?#]`).Split(m[1], 2)[0]
		if u == "" || reAbs.MatchString(m[1]) {
			continue
		}
		p := filepath.Join(dir, u)
		if strings.HasPrefix(u, "/") {
			p = filepath.Join(dir, u[1:])
		}
		if _, err := os.Stat(p); err != nil {
			add("berkas tidak ditemukan: " + m[1])
		} else if regexp.MustCompile(`(?i)<script`).MatchString(m[0]) {
			b, _ := os.ReadFile(p)
			codes = append(codes, sc{filepath.Base(p), string(b), reModule.MatchString(m[0])})
		}
	}
	for _, m := range reScript.FindAllStringSubmatch(html, -1) {
		if reSrc.MatchString(m[1]) || strings.TrimSpace(m[2]) == "" {
			continue
		}
		if t := reType.FindStringSubmatch(m[1]); t != nil { // type selain module/text/javascript (mis. JSON) tidak diperiksa
			lt := strings.ToLower(t[1])
			if !strings.HasPrefix(lt, "module") && !strings.HasPrefix(lt, "text/javascript") {
				continue
			}
		}
		codes = append(codes, sc{"<script> di HTML", m[2], reModule.MatchString(m[1])})
	}
	for _, c := range codes {
		ext := ".js"
		if c.mod {
			ext = ".mjs"
		}
		if e := nodeCheck(c.code, ext); e != "" {
			add(fmt.Sprintf("sintaks JS salah di %s: %s", c.name, clipS(e, 160)))
		}
		for _, m := range reGetId.FindAllStringSubmatch(c.code, -1) {
			id := m[1]
			if id == "" {
				id = m[2]
			}
			if !ids[id] && !reDyn.MatchString(c.code) {
				add(fmt.Sprintf("%s mencari #%s tetapi tidak ada elemen ber-id itu di HTML", c.name, id))
			}
		}
	}
	type cs struct{ name, css string }
	var css []cs
	for _, m := range reStyle.FindAllStringSubmatch(html, -1) {
		css = append(css, cs{"<style> di HTML", m[1]})
	}
	for _, m := range reLinkSt.FindAllStringSubmatch(html, -1) {
		b, _ := os.ReadFile(filepath.Join(dir, regexp.MustCompile(`[?#]`).Split(m[1], 2)[0]))
		css = append(css, cs{m[1], string(b)})
	}
	for _, c := range css {
		s := reCmt.ReplaceAllString(c.css, "")
		if o, cl := strings.Count(s, "{"), strings.Count(s, "}"); o != cl {
			add(fmt.Sprintf("kurung kurawal CSS tidak seimbang di %s ({=%d, }=%d)", c.name, o, cl))
		}
	}
	var dup []string
	seen := map[string]bool{}
	for i, x := range ids2 {
		first := -1
		for j, y := range ids2 {
			if y == x {
				first = j
				break
			}
		}
		if first != i && !seen[x] {
			seen[x] = true
			dup = append(dup, x)
		}
	}
	if len(dup) > 0 {
		add("id ganda: " + strings.Join(dup, ", "))
	}
	if len(out) == 0 {
		return "Pemeriksaan struktur: tidak ada masalah yang terdeteksi (judul, viewport, berkas rujukan, sintaks JS, kurung CSS, id)."
	}
	if len(out) > 15 {
		out = out[:15]
	}
	return "Temuan pemeriksaan struktur:\n" + strings.Join(out, "\n")
}

type shotRes struct{ label, file, name string }

// shotShots: tangkapan layar ponsel dan desktop. nil, false = tidak ada browser; hasil kosong = browser gagal.
func shotShots(file, dir, tag string) ([]shotRes, bool) {
	bin := browserPath()
	if bin == "" {
		return nil, false
	}
	os.MkdirAll(dir, 0o755)
	res := []shotRes{}
	for _, s := range []struct {
		label string
		w, h  int
	}{{"ponsel 390x844", 390, 844}, {"desktop 1280x800", 1280, 800}} {
		out := filepath.Join(dir, fmt.Sprintf("%s-%d.png", tag, s.w))
		if shoot(bin, file, out, s.w, s.h) {
			res = append(res, shotRes{s.label, out, filepath.Base(out)})
		}
	}
	// simpan paling banyak 40 tangkapan terakhir
	es, _ := os.ReadDir(dir)
	type fe struct {
		n string
		t time.Time
	}
	var all []fe
	for _, e := range es {
		if st, err := e.Info(); err == nil {
			all = append(all, fe{e.Name(), st.ModTime()})
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].t.After(all[j].t) })
	if len(all) > 40 {
		for _, f := range all[40:] {
			os.Remove(filepath.Join(dir, f.n))
		}
	}
	return res, true
}
