package main

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode"
)

var CAT = map[string]string{"list_dir": "read", "read_file": "read", "search": "read", "system_info": "read", "write_file": "write", "edit_file": "write", "run_command": "exec", "web_search": "web", "web_fetch": "web", "view_page": "read"}
var catNames = []string{"read", "write", "exec", "web"}
var CAT_NAME = map[string]string{"read": "membaca", "write": "menulis", "exec": "terminal", "web": "web"}

// Perkiraan kualitas untuk coding + desain UI/UX dari nama model (makin besar makin baik). Dipakai memilih model pengganti.
var top = []struct {
	re *regexp.Regexp
	s  int
}{
	{regexp.MustCompile(`opus|fable|mythos`), 100},
	{regexp.MustCompile(`sonnet|gpt-5|gpt-4\.1|codex|\bo[34]\b|gemini[\w.-]*pro|grok-[4-9]`), 90},
	{regexp.MustCompile(`claude|kimi|qwen[\w.-]*(coder|max|235b|3)|deepseek|glm-[4-9]|minimax|devstral|codestral|command-a|mistral-large|llama[\w.-]*(405|maverick)`), 75},
	{regexp.MustCompile(`gemini|gpt-4o|llama|qwen|mistral|gemma|grok`), 55},
}
var reSmall = regexp.MustCompile(`mini|nano|lite|small|haiku|flash-8b|(^|[-_/])[1378]b\b`)

func rank(id string) int {
	id = strings.ToLower(id)
	base := 30
	for _, t := range top {
		if t.re.MatchString(id) && t.s > base {
			base = t.s
		}
	}
	if reSmall.MatchString(id) {
		return base - 25
	}
	return base
}

// Galat yang pantas dijawab dengan pindah model: kuota/saldo/batas pemakaian habis, provider bermasalah, model tidak ada.
var (
	reSwitch  = regexp.MustCompile(`(?i)HTTP (402|404|429|5\d\d)\b|quota|rate.?limit|too many requests|insufficient|credit|billing|exceed|exhaust|overload|capacity|limit: 0|out of tokens|token.{0,20}(limit|habis)`)
	rePromise = regexp.MustCompile(`(?i)\b(akan|mari|perlu|terlebih dahulu|dulu|lalu|kemudian|selanjutnya|sekarang saya|will|let me|i'll|first|then|next)\b|:\s*$`)
	reDone    = regexp.MustCompile(`(?i)\b(selesai|berhasil|sudah (?:dibuat|diubah|diperbaiki|saya)|done|finished|completed)\b`)
)

// mustFile: galat berkas yang dimengerti model (bukan teks mentah sistem) dengan arah perbaikan.
var (
	reW9      = regexp.MustCompile(`(?i)tool choice is none|model called a tool`)
	reFileHdr = regexp.MustCompile(`^[ \t]*(?:FULL FILE CONTENT|ISI BERKAS LENGKAP|\(write the complete text of the file here)[^\n]*\n`)
)

func mustFile(err error, path string) {
	switch {
	case err == nil:
	case os.IsNotExist(err):
		throw("Berkas atau folder tidak ada: %s. Cek namanya dengan list_dir pada folder induknya (huruf besar/kecil berpengaruh).", path)
	case os.IsPermission(err):
		throw("Tidak ada izin sistem untuk mengakses: %s", path)
	default:
		must(err)
	}
}

func isPromise(r string) bool {
	return len([]rune(r)) < 600 && rePromise.MatchString(r) && !reDone.MatchString(r)
} // jawaban berupa janji, bukan hasil

var (
	reW1    = regexp.MustCompile(`tidak memanggil alat`)
	reW2    = regexp.MustCompile(`HTTP 404`)
	reThink = regexp.MustCompile(`berpikir lebih dari`)
	reW3    = regexp.MustCompile(`(?i)Timeout`)
	reW4    = regexp.MustCompile(`(?i)kosong`)
	reW5    = regexp.MustCompile(`HTTP (401|403)`)
	reW6    = regexp.MustCompile(`(?i)rate.?limit|too many|HTTP 429`)
	reW7    = regexp.MustCompile(`(?i)quota|credit|billing`)
	reW8    = regexp.MustCompile(`(?i)HTTP 5\d\d|overload|capacity|fetch failed|terminated|ECONN`)
)

func why(e string) string {
	switch {
	case reW1.MatchString(e):
		return "tidak mengikuti format alat"
	case reW2.MatchString(e):
		return "model tidak ditemukan"
	case reThink.MatchString(e):
		return "terlalu lama berpikir tanpa menjawab"
	case reW3.MatchString(e):
		return "provider tidak merespons"
	case reW9.MatchString(e):
		return "model tidak cocok dengan Incode (memanggil alat bawaan)"
	case reW4.MatchString(e):
		return "jawaban kosong"
	case reW5.MatchString(e):
		return "API key ditolak"
	case reW6.MatchString(e) && !reW7.MatchString(e):
		return "kena batas pemakaian"
	case reW8.MatchString(e):
		return "provider bermasalah"
	case reSwitch.MatchString(e):
		return "kuota atau saldo habis"
	}
	return "model gagal"
}

var (
	reTool    = regexp.MustCompile(`<tool\s+((?:[^>"']|"[^"]*"|'[^']*')*?)\s*(?:/>|>([\s\S]*?)</tool>)`) // atribut sadar tanda kutip: pattern="=>" tidak memutus tag
	reFence   = regexp.MustCompile("^\\s*```[\\w+#.-]*\\r?\\n([\\s\\S]*?)\\r?\\n```\\s*$")               // model sering membungkus isi berkas dengan ```
	reDSML    = regexp.MustCompile(`[ \t]*</?\s*(?:[|｜]|DSML\b)[\s\S]*$`)                                // format panggilan alat milik DeepSeek: dari tag pertama sampai akhir adalah panggilan, bukan teks untuk pembaca
	reAttr    = regexp.MustCompile(`([\w-]+)=(?:"([^"]*)"|'([^']*)'|([^\s"'<>=]+))`)                     // nilai tanpa kutip (name=list_dir) juga diterima
	reOpenTag = regexp.MustCompile(`<tool\b(?:[^>"']|"[^"]*"|'[^']*')*>`)
	reCloseT  = regexp.MustCompile(`</tool>`)
	reFnTag   = regexp.MustCompile(`(?m)^[ \t]*(?:<tool_call>\s*)?<function=(\w+)>`)
	reParEq   = regexp.MustCompile(`<parameter=(\w+)>`)
	reInvoke  = regexp.MustCompile(`(?m)^[ \t]*<invoke name="\w+">[\s\S]*$`)
	reBare    = regexp.MustCompile(`(?m)^[ \t]*<(read_file|list_dir|search|view_page|web_search|web_fetch|system_info)((?:\s+(?:path|pattern|query|url|start|end|question)="[^"\n]*")+)\s*/>`)
)

func trimNl(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "\r\n"), "\n")
	if strings.HasSuffix(s, "\r\n") {
		return s[:len(s)-2]
	}
	return strings.TrimSuffix(s, "\n")
}
func unfence(s string) string {
	if m := reFence.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return s
}

// normCalls: format panggilan alat model lain diubah ke bentuk yang dikenal parser.
// <function=NAMA><parameter=k> menjadi <invoke>; <read_file path="x" /> (hanya alat baca) menjadi <tool ...>.
func normCalls(t string) string {
	if reOpenTag.MatchString(t) { // sudah format resmi: isinya tidak boleh diutak-atik
		return t
	}
	if reFnTag.MatchString(t) {
		t = reFnTag.ReplaceAllString(t, `<invoke name="$1">`)
		t = reParEq.ReplaceAllString(t, `<parameter name="$1">`)
		return strings.ReplaceAll(t, "</function>", "</invoke>")
	}
	return reBare.ReplaceAllString(t, `<tool name="$1"$2 />`)
}

func stripTools(t string) string {
	if n := normCalls(t); n != t {
		t = reInvoke.ReplaceAllString(n, "")
	}
	t = reTool.ReplaceAllString(t, "")
	t = reDSML.ReplaceAllString(t, "")
	return strings.TrimSpace(t)
}
func attrsOf(s string) map[string]string { // model sering memakai tanda kutip tunggal
	m := map[string]string{}
	for _, x := range reAttr.FindAllStringSubmatchIndex(s, -1) {
		v := ""
		if x[4] >= 0 {
			v = s[x[4]:x[5]]
		} else if x[6] >= 0 {
			v = s[x[6]:x[7]]
		} else if x[8] >= 0 {
			v = strings.TrimSuffix(s[x[8]:x[9]], "/")
		}
		m[s[x[2]:x[3]]] = v
	}
	return m
}

// Blok alat yang terpotong (batas keluaran model habis sebelum </tool>) tidak dijalankan; model harus tahu supaya tidak mengirim ulang seluruh berkas.
func isCut(t string) bool {
	n := 0
	for _, x := range reOpenTag.FindAllString(t, -1) {
		if !strings.HasSuffix(x, "/>") {
			n++
		}
	}
	return n > len(reCloseT.FindAllString(t, -1))
}

type tcall struct {
	name  string
	attrs map[string]string
	body  string
}

func (c tcall) attr(k string) string { return c.attrs[k] }

var (
	reTagOld   = regexp.MustCompile(`(?i)<(old|old_string|old_str|oldtext|search|find)>([\s\S]*?)</(?:old|old_string|old_str|oldtext|search|find)>`)
	reTagNew   = regexp.MustCompile(`(?i)<(new|new_string|new_str|newtext|replace|replacement)>([\s\S]*?)</(?:new|new_string|new_str|newtext|replace|replacement)>`)
	reSR       = regexp.MustCompile(`<{3,}\s*SEARCH\r?\n([\s\S]*?)\r?\n?={3,}\r?\n([\s\S]*?)\r?\n?>{3,}\s*REPLACE`)
	reOpenSR   = regexp.MustCompile(`(?i)<(old|old_string|search)>([\s\S]*?)<(?:new|new_string|replace)>([\s\S]*)$`)
	reOpenNew  = regexp.MustCompile(`(?i)<(new|new_string|replace)>([\s\S]*)$`)
	reLeakNew  = regexp.MustCompile(`(?i)</tool>(\s*<(?:new|new_string|replace)>)`)
	reOpenOld  = regexp.MustCompile(`(?i)<(?:old|old_string|search)>`)
	reCloseOld = regexp.MustCompile(`(?i)</(?:old|old_string|search)>`)
	reOldEnd   = regexp.MustCompile(`(?i)</(old|old_string|search)>\s*$`)
	reNewEnd   = regexp.MustCompile(`(?i)</(new|new_string|replace)>\s*$`)
)

// editOf: model menulis penggantian dengan banyak gaya: <old>/<new>, tag lain (<search>/<replace>, <old_string>), blok SEARCH/REPLACE, atau atribut. Semua diterima.
func editOf(c tcall) (string, string, bool) {
	o, n, ok := editOf0(c)
	return cleanPart(o), cleanPart(n), ok
}

var reStray = regexp.MustCompile(`(?im)^[ \t]*</?(?:tool_file_content|file_content|tool_result|tool_use|tool)\b[^>]*>[ \t]*\r?\n?`)

// cleanPart: model sering menyisipkan tag bocoran (</tool_file_content>, <tool_result>) atau memulai panggilan alat berikutnya di dalam isi <old>/<new>. Bagian itu bukan isi berkas.
func cleanPart(s string) string {
	if i := strings.Index(s, "<tool name="); i >= 0 {
		s = s[:i]
	}
	return reStray.ReplaceAllString(s, "")
}

func editOf0(c tcall) (string, string, bool) {
	pick := func(names ...string) (string, bool) {
		for _, k := range names {
			if v, ok := c.attrs[k]; ok {
				return v, true
			}
		}
		return "", false
	}
	ao, ok1 := pick("old", "old_string", "old_str", "search", "find")
	an, ok2 := pick("new", "new_string", "new_str", "replace", "replacement")
	if ok1 && ok2 {
		return ao, an, true
	}
	to, tn := reTagOld.FindStringSubmatch(c.body), reTagNew.FindStringSubmatch(c.body)
	if to != nil && tn != nil {
		return to[2], tn[2], true
	}
	if sr := reSR.FindStringSubmatch(c.body); sr != nil {
		return sr[1], sr[2], true
	}
	if to != nil { // penutup </new> hilang (model menutup dengan </tool>)
		if m := reOpenNew.FindStringSubmatch(c.body); m != nil {
			return to[2], reNewEnd.ReplaceAllString(m[2], ""), true
		}
	}
	if o := reOpenSR.FindStringSubmatch(c.body); o != nil { // penutup </old> hilang
		return reOldEnd.ReplaceAllString(o[2], ""), reNewEnd.ReplaceAllString(o[3], ""), true
	}
	return "", "", false
}

type loc struct {
	n         int
	from, end int
	to, hint  string
	loose     bool
}

var reCRLF = regexp.MustCompile(`\r?\n`)

func lead(s string) string { return s[:len(s)-len(strings.TrimLeftFunc(s, unicode.IsSpace))] }
func tr(s string) string   { return strings.TrimSpace(s) }

// locate: cari <old> di berkas: persis dulu; bila gagal, abaikan CRLF, spasi di ujung baris, dan beda indentasi (salah salin paling umum model).
func locate(src, o, n string) loc {
	crlf := strings.Contains(src, "\r\n")
	fit := func(s string) string {
		if crlf {
			return reCRLF.ReplaceAllString(s, "\r\n")
		}
		return s
	}
	k, i := 0, -1
	if o != "" {
		i = strings.Index(src, o)
	}
	for j := i; j >= 0; {
		k++
		nx := strings.Index(src[j+len(o):], o)
		if nx < 0 {
			break
		}
		j = j + len(o) + nx
	}
	if k > 0 {
		return loc{n: k, from: i, end: i + len(o), to: fit(n)}
	}
	L := strings.Split(src, "\n")
	O := strings.Split(o, "\n")
	for x := range O {
		O[x] = strings.TrimSuffix(O[x], "\r")
	}
	var hits []int
	if tr(o) != "" {
		for a := 0; a+len(O) <= len(L); a++ {
			all := true
			for j, x := range O {
				if tr(L[a+j]) != tr(x) {
					all = false
					break
				}
			}
			if all {
				hits = append(hits, a)
			}
		}
	}
	if len(hits) != 1 {
		first, at := "", -1
		has := false
		for _, x := range O {
			if tr(x) != "" {
				first, has = x, true
				break
			}
		}
		if has {
			for idx, l := range L {
				if tr(l) == tr(first) {
					at = idx
					break
				}
			}
		}
		if len(hits) > 0 {
			return loc{n: len(hits)}
		}
		if at >= 0 {
			s := at
			if s < 1 {
				s = 1
			}
			return loc{hint: fmt.Sprintf("Teks <old> tidak ditemukan utuh: baris pertamanya ada di baris %d, tetapi baris sesudahnya berbeda. Baca lagi (read_file start=\"%d\" end=\"%d\") dan salin persis, atau pakai <old> yang lebih pendek (1-3 baris).", at+1, s, at+len(O)+3)}
		}
		return loc{hint: "Teks <old> tidak ditemukan: baris pertamanya tidak ada di berkas. Baca berkasnya lagi dan salin persis."}
	}
	a := hits[0]
	last := a + len(O) - 1
	li, lo := lead(L[a]), lead(O[0])
	re := func(x string) string { // samakan indentasi dengan berkas
		switch {
		case tr(x) == "":
			return x
		case strings.HasPrefix(li, lo):
			return li[len(lo):] + x
		case strings.HasPrefix(lo, li) && strings.HasPrefix(x, lo[len(li):]):
			return x[len(lo)-len(li):]
		}
		return x
	}
	off := 0
	for j := 0; j < a; j++ {
		off += len(L[j]) + 1
	}
	end := off
	for j := a; j <= last; j++ {
		end += len(L[j])
		if j < last {
			end++
		}
	}
	if strings.HasSuffix(L[last], "\r") {
		end-- // pertahankan CRLF di ujung baris terakhir
	}
	ns := strings.Split(n, "\n")
	for x := range ns {
		ns[x] = re(ns[x])
	}
	return loc{n: 1, from: off, end: end, to: fit(strings.Join(ns, "\n")), loose: true}
}

// Sebagian model (DeepSeek, dll.) menulis panggilan alat dengan format aslinya: <｜DSML｜invoke name="read_file"><｜DSML｜parameter name="path">a.js</｜DSML｜parameter> atau varian yang kacau.
// Dibaca dengan toleran: tag mana pun yang memuat name="<nama alat>" dianggap satu panggilan; parameter anak mengisi atribut, isi berkas, atau perintah.
var (
	paramMap = map[string]string{"content": "content", "body": "content", "command": "command", "cmd": "command", "file_path": "path", "filepath": "path", "filename": "path", "query": "pattern"}
	reEdge   = regexp.MustCompile(`</?\s*(?:[|｜]|[^<>\n]*DSML)[^<>\n]*>|</\s*(?:parameter|invoke|function_calls)\s*>|<\s*(?:parameter|invoke)\s+name=[^<>\n]*>`)
	reParam  = regexp.MustCompile(`<[^<>\n]*?\bparameter\s+name\s*=\s*["']?([\w-]+)["']?[^<>\n]*>`)
	reOldK   = regexp.MustCompile(`^(old|old_?str(ing)?|old_?text|search)$`)
	reNewK   = regexp.MustCompile(`^(new|new_?str(ing)?|new_?text|replace)$`)
	reCmdPre = regexp.MustCompile(`(?i)^\s*command\s*[:=]\s*`)
	reTagLs  *regexp.Regexp
)

func init() {
	names := make([]string, 0, len(CAT))
	for k := range CAT {
		names = append(names, k)
	}
	sort.Strings(names)
	reTagLs = regexp.MustCompile(`<[^<>\n]*?\bname=["']?(` + strings.Join(names, "|") + `)["']?([^<>]*?)(/?)>`)
}

func trimEdgeNl(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "\r\n"), "\n")
	return strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
}
func parseLoose(text string) []tcall {
	hits := reTagLs.FindAllStringSubmatchIndex(text, -1)
	if len(hits) > 10 {
		hits = hits[:10]
	}
	out := []tcall{}
	for i, m := range hits {
		end := len(text)
		if i+1 < len(hits) {
			end = hits[i+1][0]
		}
		seg := text[m[1]:end]
		name := text[m[2]:m[3]]
		attrs := map[string]string{"name": name}
		for k, v := range attrsOf(text[m[4]:m[5]]) {
			attrs[k] = v
		}
		body := ""
		var aold, anew *string
		for _, p := range reParam.FindAllStringSubmatchIndex(seg, -1) {
			rest := seg[p[1]:]
			e := reEdge.FindStringIndex(rest)
			k := strings.ToLower(seg[p[2]:p[3]])
			v := rest
			if e != nil {
				v = rest[:e[0]]
			}
			v = trimEdgeNl(v)
			switch {
			case paramMap[k] == "content":
				body = v
			case paramMap[k] == "command":
				if name == "run_command" {
					body = v
				}
			case reOldK.MatchString(k):
				vv := v
				aold = &vv
			case reNewK.MatchString(k):
				vv := v
				anew = &vv
			default:
				key := paramMap[k]
				if key == "" {
					key = k
				}
				attrs[key] = strings.TrimSpace(v)
			}
		}
		if name == "edit_file" && aold != nil {
			nn := ""
			if anew != nil {
				nn = *anew
			}
			body = "<old>" + *aold + "</old><new>" + nn + "</new>"
		}
		if name == "run_command" && body == "" {
			body = attrs["command"]
			if body == "" { // tanpa tag parameter: sisa teks setelah tag adalah perintahnya
				body = strings.TrimSpace(reCmdPre.ReplaceAllString(reEdge.ReplaceAllString(seg, ""), ""))
			}
		}
		out = append(out, tcall{name, attrs, body})
	}
	return out
}

var reLooks = regexp.MustCompile(`(?i)DSML|<\s*[|｜]|<function=\w+>|\binvoke\s+name=|function_calls|\bparameter\s+name="`)

func looksTool(t string) bool { return reLooks.MatchString(t) } // penanda format alat asing; name="search" saja bisa berasal dari kode HTML biasa
// fixLeak: model menulis <old>…</tool><new>…</tool></tool> (penutup salah). Penutup </tool> sebelum <new> dibaca sebagai </old>.
func fixLeak(t string) string {
	locs := reLeakNew.FindAllStringSubmatchIndex(t, -1)
	if locs == nil {
		return t
	}
	var sb strings.Builder
	last := 0
	for _, l := range locs {
		o := reOpenOld.FindAllStringIndex(t[:l[0]], -1)
		if len(o) == 0 {
			continue
		}
		seg := t[o[len(o)-1][1]:l[0]]
		if reCloseOld.MatchString(seg) || strings.Contains(strings.ToLower(seg), "<tool") {
			continue
		}
		sb.WriteString(t[last:l[0]])
		sb.WriteString("</old>")
		last = l[0] + len("</tool>")
	}
	sb.WriteString(t[last:])
	return sb.String()
}

func parseTools(text string) []tcall {
	text = normCalls(fixLeak(text))
	var std []tcall
	for _, m := range reTool.FindAllStringSubmatch(text, 10) {
		a := attrsOf(m[1])
		std = append(std, tcall{a["name"], a, m[2]})
	}
	if len(std) > 0 || !looksTool(text) {
		return std
	}
	return parseLoose(text)
}

// Pemasangan paket (pkg/apt/pip/npm/…): selalu perlu izin pengguna, apa pun mode terminalnya. Hasil: daftar paket (teks) atau "" bila bukan pemasangan.
var (
	INSTALL = []*regexp.Regexp{
		regexp.MustCompile(`^(?:sudo\s+)?(?:pkg|apt|apt-get)\s+(?:-\S+\s+)*(?:install|reinstall|upgrade|full-upgrade|dist-upgrade)\b(.*)$`),
		regexp.MustCompile(`^(?:pip3?|python3?\s+-m\s+pip)\s+install\b(.*)$`),
		regexp.MustCompile(`^(?:npm|yarn|pnpm|bun)\s+(?:install|i|add|ci)\b(.*)$`),
		regexp.MustCompile(`^(?:gem|cargo|go)\s+(?:install|get)\b(.*)$`),
		regexp.MustCompile(`^dpkg\s+-i\b(.*)$`),
	}
	reSplitCmd = regexp.MustCompile(`&&|\|\||;|\n|\|`)
	reEnvPre   = regexp.MustCompile(`^(?:\w+=\S*\s+)+`)
)

func installOf(cmd string) string {
	var out []string
	for _, x := range reSplitCmd.Split(cmd, -1) {
		x = reEnvPre.ReplaceAllString(strings.TrimSpace(x), "")
		for _, r := range INSTALL {
			if m := r.FindStringSubmatch(x); m != nil {
				var ws []string
				for _, w := range strings.Fields(m[1]) {
					if !strings.HasPrefix(w, "-") {
						ws = append(ws, w)
					}
				}
				j := strings.Join(ws, " ")
				if j == "" {
					j = "(dependensi proyek)"
				}
				out = append(out, j)
				break
			}
		}
	}
	return strings.Join(out, ", ")
}

// pkill -f / pgrep -f cocok dengan baris perintah shell yang menjalankannya, jadi mematikan dirinya sendiri (exit -). Huruf pertama pola dikurungi: "[p]ython" tidak cocok dengan teks "[p]ython" itu sendiri.
// RE2 tanpa backreference: satu regex per jenis kutip (", ', tanpa).
func selfRe(q string) *regexp.Regexp {
	return regexp.MustCompile(`\b(pkill|pgrep)((?:\s+-[A-Za-z0-9]+)*\s+-[A-Za-z0-9]*f[A-Za-z0-9]*(?:\s+-[A-Za-z0-9]+)*\s+)` + q + `([A-Za-z0-9][^"'\n;&|]*?)` + q + `(\s|;|&|\||$)`)
}

var reSelfKill = []struct {
	q  string
	re *regexp.Regexp
}{{`"`, selfRe(`"`)}, {`'`, selfRe(`'`)}, {``, selfRe(``)}}

func selfSafe(cmd string) string {
	for _, k := range reSelfKill {
		cmd = k.re.ReplaceAllStringFunc(cmd, func(m string) string {
			g := k.re.FindStringSubmatch(m)
			return g[1] + g[2] + k.q + "[" + g[3][:1] + "]" + g[3][1:] + k.q + g[4]
		})
	}
	return cmd
}

// stdin tertutup: tanpa -y, pkg/apt berhenti menunggu jawaban.
var (
	reAutoYes = regexp.MustCompile(`\b(pkg|apt|apt-get)(\s+(?:-\S+\s+)*)(install|reinstall|upgrade|full-upgrade|dist-upgrade)\b`)
	reHasYes  = regexp.MustCompile(`\s(?:-y|--yes|-qq)\b`)
)

func autoYes(cmd string) string {
	var sb strings.Builder
	last := 0
	for _, m := range reAutoYes.FindAllStringSubmatchIndex(cmd, -1) {
		rest := cmd[m[1]:]
		if i := strings.IndexAny(rest, ";&|\n"); i >= 0 {
			rest = rest[:i]
		}
		if reHasYes.MatchString(rest) {
			continue
		}
		sb.WriteString(cmd[last:m[1]])
		sb.WriteString(" -y")
		last = m[1]
	}
	sb.WriteString(cmd[last:])
	return sb.String()
}
func clip(s string, n ...int) string {
	l := 20000
	if len(n) > 0 {
		l = n[0]
	}
	r := []rune(s)
	if len(r) <= l {
		return s
	}
	h, t := int(float64(l)*0.4), int(float64(l)*0.6)
	return string(r[:h]) + fmt.Sprintf("\n… [%d karakter dipotong] …\n", len(r)-l) + string(r[len(r)-t:])
}
func tail(t string, n int) string {
	t = strings.TrimSpace(t)
	r := []rune(t)
	if len(r) > n {
		return "…" + string(r[len(r)-n:])
	}
	return t
}
