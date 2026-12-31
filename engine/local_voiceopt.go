// Pengaturan per model suara. Pilihan yang tampil mengikuti kemampuan model yang terbaca dari filenya.
package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

var langNames = map[string]string{"id": "Indonesia", "en": "Inggris", "ms": "Melayu", "jv": "Jawa", "su": "Sunda", "zh": "Mandarin", "yue": "Kanton",
	"ja": "Jepang", "ko": "Korea", "ar": "Arab", "ru": "Rusia", "th": "Thai", "vi": "Vietnam", "fr": "Prancis", "de": "Jerman", "es": "Spanyol", "hi": "Hindi"}

var reLangTag = regexp.MustCompile(`(?m)^<([A-Z]{2})> (\d+)\r?$`)

func vModelDir(m M) string { return filepath.Join(vDir(), filepath.Base(gs(m["id"]))) }

// vTags: model transducer banyak bahasa (mis. PengChengStarling) menyimpan tanda bahasa <ID>, <EN>, … di tokens.txt.
func vTags(m M) map[string]int {
	out := map[string]int{}
	if k := gs(m["kind"]); k != "transducer" && k != "online_transducer" {
		return out
	}
	b, err := os.ReadFile(filepath.Join(vModelDir(m), gs(m["tokens"])))
	if err != nil {
		return out
	}
	for _, x := range reLangTag.FindAllStringSubmatch(string(b), -1) {
		out[strings.ToLower(x[1])], _ = strconv.Atoi(x[2])
	}
	return out
}

func choice(key, label, def, hint string, pairs ...[2]string) M {
	list := []any{}
	for _, p := range pairs {
		list = append(list, []any{p[0], p[1]})
	}
	return M{"key": key, "label": label, "def": def, "hint": hint, "choices": list}
}

func langChoices(codes []string, extra string) [][2]string {
	out := [][2]string{{"", "Otomatis"}}
	if extra != "" && langNames[extra] == "" {
		out = append(out, [2]string{extra, extra})
	}
	for _, c := range codes {
		out = append(out, [2]string{c, firstOr(langNames[c], c)})
	}
	return out
}

func firstOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

var whisperLangs = []string{"id", "en", "ms", "jv", "su", "zh", "ja", "ko", "ar", "ru", "th", "vi", "fr", "de", "es", "hi"}

// vOpts: daftar pengaturan yang didukung model ini.
func vOpts(m M) []M {
	out := []M{}
	if m["voice"] == "tts" {
		out = append(out, choice("speed", "Kecepatan bicara", "1", "", [2]string{"0.75", "Lambat"}, [2]string{"0.9", "Agak lambat"}, [2]string{"1", "Normal"}, [2]string{"1.15", "Agak cepat"}, [2]string{"1.3", "Cepat"}),
			choice("noise", "Ekspresi suara", "0.667", "Makin tinggi makin bervariasi, tapi bisa kurang jernih.", [2]string{"0.333", "Datar"}, [2]string{"0.667", "Normal"}, [2]string{"0.9", "Ekspresif"}),
			choice("noisew", "Variasi tempo", "0.8", "", [2]string{"0.4", "Teratur"}, [2]string{"0.8", "Normal"}, [2]string{"1.1", "Bervariasi"}))
		if meta, err := onnxMeta(filepath.Join(vModelDir(m), gs(m["model"]))); err == nil {
			if n, _ := strconv.Atoi(meta["n_speakers"]); n > 1 {
				sp := [][2]string{}
				for i := 0; i < min(n, 100); i++ {
					sp = append(sp, [2]string{strconv.Itoa(i), "#" + strconv.Itoa(i)})
				}
				out = append(out, choice("sid", "Pembicara", "0", "", sp...))
			}
		}
		return out
	}
	kind := gs(m["kind"])
	if tags := vTags(m); len(tags) > 0 {
		codes := []string{}
		for c := range tags {
			codes = append(codes, c)
		}
		sort.Strings(codes)
		def := ""
		if _, ok := tags["id"]; ok {
			def = "id"
		}
		out = append(out, choice("lang", "Bahasa suara", def, "Model ini banyak bahasa. Pilih bahasa yang Anda ucapkan agar hasilnya tidak berganti-ganti.", langChoices(codes, "")...))
	} else if kind == "whisper" || kind == "cactus" {
		out = append(out, choice("lang", "Bahasa suara", "", "", langChoices(whisperLangs, gs(m["lang"]))...))
	} else if kind == "sensevoice" {
		out = append(out, choice("lang", "Bahasa suara", "", "", langChoices([]string{"zh", "en", "ja", "ko", "yue"}, "")...),
			choice("itn", "Angka dan tanda baca", "false", "", [2]string{"false", "Mati"}, [2]string{"true", "Aktif"}))
	}
	if kind == "cactus" {
		return out
	}
	if kind == "transducer" || kind == "online_transducer" {
		out = append(out, choice("method", "Ketelitian", "greedy_search", "Teliti mencoba beberapa kemungkinan kata: sedikit lebih lambat.", [2]string{"greedy_search", "Cepat"}, [2]string{"modified_beam_search", "Teliti"}))
	}
	return append(out, choice("threads", "Thread CPU", "", "Bila transkripsi lambat, coba 2 atau 4.", [2]string{"", "Otomatis"}, [2]string{"1", "1"}, [2]string{"2", "2"}, [2]string{"4", "4"}, [2]string{"6", "6"}))
}

// vOpt: nilai tersimpan bila masih sah, selain itu bawaan. "lang" disimpan di m["lang"] (bentuk lama).
func vOpt(m M, key string) string {
	for _, o := range vOpts(m) {
		if o["key"] != key {
			continue
		}
		saved, ok := gm(m["opts"])[key]
		if key == "lang" {
			saved, ok = m["lang"]
		}
		if ok && validChoice(o, gs(saved)) {
			return gs(saved)
		}
		return gs(o["def"])
	}
	return ""
}

func validChoice(o M, v string) bool {
	for _, c := range ga(o["choices"]) {
		if gs(ga(c)[0]) == v {
			return true
		}
	}
	return false
}

func vSettings(ctx context.Context, id string, set M) error {
	vMu.Lock()
	defer vMu.Unlock()
	ms := vModels()
	for i, x := range ms {
		m := gm(x)
		if gs(m["id"]) != id {
			continue
		}
		n := cloneM(m)
		opts := cloneM(gm(m["opts"]))
		for _, o := range vOpts(m) {
			k := gs(o["key"])
			v, given := set[k]
			if !given {
				continue
			}
			if !validChoice(o, gs(v)) {
				return errors.New("pilihan pengaturan tidak dikenal")
			}
			if k == "lang" {
				n["lang"] = gs(v)
			} else {
				opts[k] = gs(v)
			}
		}
		n["opts"] = opts
		liveStop() // muat ulang dengan pengaturan baru
		if err := vTest(ctx, n); err != nil {
			return errors.New("model tidak bisa jalan dengan pengaturan itu, jadi tidak disimpan")
		}
		ms[i] = n
		wr(vFile(), M{"models": ms})
		return nil
	}
	return errors.New("model tidak ditemukan")
}

// ---------- tanda bahasa ----------
// Ekspor sherpa-onnx memulai decoder dengan token kosong (baris 0), padahal model ini dilatih memulai dengan tanda bahasa.
// Karena itu dibuat salinan decoder yang baris 0 embedding-nya diisi baris tanda bahasa. File asli tidak diubah.
func langDecoder(m M, code string, tag int) (string, error) {
	dir := vModelDir(m)
	dst := filepath.Join(dir, "lang-"+code+".onnx")
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	src, err := os.Open(filepath.Join(dir, gs(m["decoder"])))
	if err != nil {
		return "", err
	}
	defer src.Close()
	off, rows, width, err := embeddingAt(src)
	if err != nil {
		return "", err
	}
	if tag <= 0 || int64(tag) >= rows {
		return "", errors.New("tanda bahasa di luar tabel")
	}
	row := make([]byte, width*4)
	if _, err := src.ReadAt(row, off+int64(tag)*width*4); err != nil {
		return "", err
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".lang-")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	_, err = io.Copy(tmp, src)
	if err == nil {
		_, err = tmp.WriteAt(row, off)
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	return dst, os.Rename(tmp.Name(), dst)
}

// pbEach menelusuri field protobuf di rentang [off, end). val: nilai varint, atau panjang data yang mulai di pos.
func pbEach(f io.ReaderAt, off, end int64, fn func(field, wire, val uint64, pos int64)) error {
	bad := errors.New("bukan model ONNX yang utuh")
	for off < end {
		r := bufio.NewReaderSize(io.NewSectionReader(f, off, end-off), 32)
		tag, err := binary.ReadUvarint(r)
		if err != nil {
			return bad
		}
		var val uint64
		var skip int64
		n := int64(len(binary.AppendUvarint(nil, tag)))
		switch tag & 7 {
		case 0, 2:
			if val, err = binary.ReadUvarint(r); err != nil {
				return bad
			}
			n += int64(len(binary.AppendUvarint(nil, val)))
			if tag&7 == 2 {
				if val > uint64(end-off-n) {
					return bad
				}
				skip = int64(val)
			}
		case 1:
			skip = 8
		case 5:
			skip = 4
		default:
			return bad
		}
		fn(tag>>3, tag&7, val, off+n)
		off += n + skip
	}
	return nil
}

// embeddingAt: letak data tabel embedding (float32, baris x lebar) di file decoder.
func embeddingAt(f *os.File) (off, rows, width int64, err error) {
	st, err := f.Stat()
	if err != nil {
		return 0, 0, 0, err
	}
	err = pbEach(f, 0, st.Size(), func(field, wire, val uint64, pos int64) {
		if field != 7 || wire != 2 { // graf
			return
		}
		pbEach(f, pos, pos+int64(val), func(field, wire, val uint64, pos int64) {
			if field != 5 || wire != 2 || off > 0 { // initializer
				return
			}
			var dims []int64
			var dtype, size uint64
			var data int64
			name := ""
			pbEach(f, pos, pos+int64(val), func(field, wire, val uint64, pos int64) {
				switch {
				case field == 1 && wire == 0:
					dims = append(dims, int64(val))
				case field == 1 && wire == 2 && val < 64:
					b := make([]byte, val)
					f.ReadAt(b, pos)
					for len(b) > 0 {
						d, n := binary.Uvarint(b)
						if n <= 0 {
							break
						}
						dims, b = append(dims, int64(d)), b[n:]
					}
				case field == 2:
					dtype = val
				case field == 8 && val < 256:
					b := make([]byte, val)
					f.ReadAt(b, pos)
					name = string(b)
				case (field == 9 || field == 4) && wire == 2:
					data, size = pos, val
				}
			})
			if strings.HasSuffix(name, "embedding.weight") && dtype == 1 && len(dims) == 2 && data > 0 && size == uint64(dims[0]*dims[1]*4) {
				off, rows, width = data, dims[0], dims[1]
			}
		})
	})
	if err == nil && off == 0 {
		err = errors.New("tabel bahasa di decoder tidak dikenali")
	}
	return
}

// voiceList: model suara beserta pengaturan yang didukung dan nilainya sekarang.
func voiceList() []any {
	out := []any{}
	for _, x := range vModels() {
		m := cloneM(gm(x))
		opts := vOpts(m)
		for _, o := range opts {
			o["value"] = vOpt(m, gs(o["key"]))
		}
		m["settings"] = opts
		out = append(out, m)
	}
	return out
}

// ---------- bahasa untuk provider cloud ----------
func sttLang(code string) string {
	if langNames[code] == "" {
		return ""
	}
	return code
}

var langEnglish = map[string]string{"id": "Indonesian", "en": "English", "ms": "Malay", "jv": "Javanese", "su": "Sundanese", "zh": "Chinese", "yue": "Cantonese",
	"ja": "Japanese", "ko": "Korean", "ar": "Arabic", "ru": "Russian", "th": "Thai", "vi": "Vietnamese", "fr": "French", "de": "German", "es": "Spanish", "hi": "Hindi"}

func sttPrompt(code string) string {
	in := "in its original language"
	if l := langEnglish[code]; l != "" {
		in = "in " + l + " (the speaker is talking in " + l + ")"
	}
	return "Transcribe this audio verbatim " + in + ". Output only the transcript."
}
