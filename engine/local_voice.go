// Model suara lokal (Suara→Teks dan Teks→Suara) lewat sherpa-onnx, build resmi untuk Termux (android-aarch64).
// Runtime diunduh sesuai kebutuhan ke data/runtime/sherpa; model disimpan di data/voice/<id>/.
package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/bzip2"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Alamat tetap (versi dikunci). Klien tidak pernah mengirim alamat unduhan.
// Jangan naikkan ke 2.x: espeak-ng dibuang di sana, semua suara Piper gagal.
var (
	sherpaURL = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/sherpa-onnx-v1.13.8-android-aarch64-termux-shared.tar.bz2"
	espeakURL = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/espeak-ng-data.tar.bz2"
)

var vMu sync.Mutex    // daftar di data/voice.json
var vRunMu sync.Mutex // satu proses suara dalam satu waktu (hemat RAM)

func rtDir() string { return filepath.Join(DATA, "runtime", "sherpa") }
func vDir() string  { return filepath.Join(DATA, "voice") }
func vFile() string { return filepath.Join(DATA, "voice.json") }

func vModels() []any {
	if DATA == "" {
		return nil
	}
	return ga(gm(rd(vFile(), M{}))["models"])
}
func vFind(id string) M {
	for _, m := range vModels() {
		if gs(gm(m)["id"]) == id {
			return gm(m)
		}
	}
	return nil
}

// ---------- ekstrak .tar.bz2 dengan aman ----------
const unpackMax = 2 << 30

// untar menulis isi tar ke dst. Nama yang keluar dari dst ditolak; tautan dibuat paling akhir agar tidak bisa ditembus saat menulis.
func untar(r io.Reader, dst string) error {
	tr := tar.NewReader(r)
	var total int64
	type link struct{ path, to string }
	links := []link{}
	inside := func(p string) bool { return p == dst || strings.HasPrefix(p, dst+string(os.PathSeparator)) }
	for n := 0; ; n++ {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return errors.New("arsip rusak atau belum selesai diunduh")
		}
		if n > 20000 {
			return errors.New("arsip berisi terlalu banyak file")
		}
		p := filepath.Join(dst, h.Name)
		if filepath.IsAbs(h.Name) || !inside(p) {
			return errors.New("arsip berisi nama file berbahaya")
		}
		switch h.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(p, 0o700); err != nil {
				return err
			}
		case tar.TypeReg:
			if total += h.Size; total > unpackMax {
				return errors.New("isi arsip terlalu besar")
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
				return err
			}
			f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(h.Mode)&0o700|0o600)
			if err != nil {
				return err
			}
			_, err = io.Copy(f, tr)
			if e := f.Close(); err == nil {
				err = e
			}
			if err != nil {
				return err
			}
		case tar.TypeSymlink:
			if filepath.IsAbs(h.Linkname) || !inside(filepath.Join(filepath.Dir(p), h.Linkname)) {
				return errors.New("arsip berisi tautan berbahaya")
			}
			links = append(links, link{p, h.Linkname})
		}
	}
	for _, l := range links {
		os.MkdirAll(filepath.Dir(l.path), 0o700)
		if err := os.Symlink(l.to, l.path); err != nil && !os.IsExist(err) {
			return err
		}
	}
	return nil
}

// ---------- runtime ----------
func sherpaBin(name string) string {
	found := ""
	filepath.WalkDir(rtDir(), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		// Runtime 2.x yang sudah terunduh dianggap belum ada, supaya bisa diunduh ulang dari GUI.
		if d.IsDir() && (d.Name() == "espeak-ng-data" || strings.HasPrefix(d.Name(), "sherpa-onnx-v2.")) {
			return fs.SkipDir
		}
		if !d.IsDir() && d.Name() == name {
			found = p
			return fs.SkipAll
		}
		return nil
	})
	return found
}

func fetchUnpack(ctx context.Context, url, dst string, log io.Writer) error {
	fmt.Fprintf(log, "Mengunduh %s\n", url)
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("unduhan gagal: HTTP %d", res.StatusCode)
	}
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return err
	}
	fmt.Fprintf(log, "Ukuran %.1f MB, mengekstrak…\n", float64(res.ContentLength)/(1<<20))
	return untar(bzip2.NewReader(res.Body), dst)
}

func sherpaInstall(ctx context.Context, log io.Writer) error {
	tmp := rtDir() + ".tmp"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := fetchUnpack(ctx, sherpaURL, tmp, log); err != nil {
		return err
	}
	if err := fetchUnpack(ctx, espeakURL, tmp, log); err != nil {
		return err
	}
	os.RemoveAll(rtDir())
	return os.Rename(tmp, rtDir())
}

// sherpaRun menjalankan program sherpa-onnx dengan pustaka bawaannya (Android mengabaikan RPATH).
func sherpaRun(ctx context.Context, name string, args ...string) (string, error) {
	bin := sherpaBin(name)
	if bin == "" {
		return "", errors.New("runtime suara belum terpasang. Buka Pengaturan > Model lokal lalu unduh runtime suara")
	}
	return voiceExec(ctx, name, []string{sherpaEnv(bin)}, bin, args...)
}

func sherpaEnv(bin string) string {
	return "LD_LIBRARY_PATH=" + filepath.Join(filepath.Dir(filepath.Dir(bin)), "lib") + ":" + os.Getenv("LD_LIBRARY_PATH")
}

// sttArgs: opsi sherpa-onnx untuk memuat model Suara→Teks.
func sttArgs(m M) []string {
	dir := filepath.Join(vDir(), filepath.Base(gs(m["id"])))
	args := []string{"--tokens=" + filepath.Join(dir, gs(m["tokens"])), "--num-threads=" + firstOr(vOpt(m, "threads"), vThreads())}
	lang, decoder := vOpt(m, "lang"), ""
	if tag := vTags(m)[lang]; lang != "" && tag > 0 {
		var err error
		if decoder, err = langDecoder(m, lang, tag); err != nil {
			dlog("lang-decoder", M{"err": err.Error()}) // tetap jalan tanpa tanda bahasa
		}
	}
	for _, f := range sttFlags[gs(m["kind"])] {
		path := filepath.Join(dir, gs(m[f[1]]))
		if f[1] == "decoder" && decoder != "" {
			path = decoder
		}
		args = append(args, f[0]+"="+path)
	}
	if vOpt(m, "method") == "modified_beam_search" {
		args = append(args, "--decoding-method=modified_beam_search")
	}
	if m["kind"] == "sensevoice" {
		args = append(args, "--sense-voice-language="+firstOr(lang, "auto"), "--sense-voice-use-itn="+vOpt(m, "itn"))
	}
	return args
}

// voiceExec menjalankan satu program suara dan mengembalikan seluruh keluarannya (hasil panjang tidak terpotong).
func voiceExec(ctx context.Context, name string, env []string, bin string, args ...string) (string, error) {
	vRunMu.Lock()
	defer vRunMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = append(os.Environ(), env...)
	buf := &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = buf, buf
	cmd.WaitDelay = 3 * time.Second
	if err := cmd.Run(); err != nil {
		dlog("voice-run", M{"program": name, "err": err.Error(), "out": clipS(lastLines(buf.String(), 30), 3000)})
		return "", errors.New("Model suara gagal dijalankan. Rinciannya ada di log.")
	}
	return buf.String(), nil
}

// ---------- ONNX: metadata ----------
// onnxMeta membaca metadata_props (field 14) di tingkat teratas ModelProto tanpa memuat grafnya.
func onnxMeta(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	bad := errors.New("bukan model ONNX yang utuh")
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	out, graph := map[string]string{}, false
	for off := int64(0); off < st.Size(); {
		if _, err := f.Seek(off, io.SeekStart); err != nil {
			return nil, bad
		}
		r := bufio.NewReaderSize(f, 32)
		tag, err := binary.ReadUvarint(r)
		if err != nil {
			return nil, bad
		}
		val, err := binary.ReadUvarint(r) // nilai varint, atau panjang untuk tipe 2
		wire, field := tag&7, tag>>3
		if err != nil || (wire != 0 && wire != 2) {
			return nil, bad
		}
		pos, _ := f.Seek(0, io.SeekCurrent)
		off = pos - int64(r.Buffered())
		if wire != 2 {
			continue
		}
		if val > uint64(st.Size()-off) {
			return nil, bad
		}
		if field == 7 {
			graph = true
		}
		if field == 14 && val < 1<<20 {
			b := make([]byte, val)
			if _, err := f.ReadAt(b, off); err != nil {
				return nil, bad
			}
			kv := map[uint64]string{}
			for len(b) > 0 {
				t, n := binary.Uvarint(b)
				if n <= 0 || t&7 != 2 {
					break
				}
				l, m := binary.Uvarint(b[n:])
				if m <= 0 || l > uint64(len(b)-n-m) {
					break
				}
				kv[t>>3] = string(b[n+m : n+m+int(l)])
				b = b[n+m+int(l):]
			}
			out[kv[1]] = kv[2]
		}
		off += int64(val)
	}
	if !graph {
		return nil, bad
	}
	return out, nil
}

// onnxMetaBytes menyusun entri metadata untuk ditempel di ujung file (protobuf menggabungkan field berulang).
func onnxMetaBytes(kv map[string]string) []byte {
	keys := make([]string, 0, len(kv))
	for k := range kv {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	field := func(dst []byte, tag byte, v string) []byte {
		return append(binary.AppendUvarint(append(dst, tag), uint64(len(v))), v...)
	}
	var out []byte
	for _, k := range keys {
		out = field(out, 0x72, string(field(field(nil, 0x0a, k), 0x12, kv[k])))
	}
	return out
}

// piperConvert membaca konfigurasi Piper dan menghasilkan isi tokens.txt serta metadata yang dibutuhkan sherpa-onnx.
func piperConvert(cfgJSON []byte) (tokens string, meta map[string]string, err error) {
	var c struct {
		Audio struct {
			SampleRate int `json:"sample_rate"`
		} `json:"audio"`
		Espeak struct {
			Voice string `json:"voice"`
		} `json:"espeak"`
		Language struct {
			Name string `json:"name_english"`
		} `json:"language"`
		PhonemeType string           `json:"phoneme_type"`
		NumSpeakers int              `json:"num_speakers"`
		IDs         map[string][]int `json:"phoneme_id_map"`
	}
	if json.Unmarshal(cfgJSON, &c) != nil || c.Audio.SampleRate <= 0 || len(c.IDs) == 0 || c.Espeak.Voice == "" {
		return "", nil, errors.New("file .json ini bukan konfigurasi suara Piper yang lengkap")
	}
	if c.PhonemeType == "text" {
		return "", nil, errors.New("suara Piper bertipe teks (tanpa espeak) belum didukung")
	}
	syms := []string{}
	for s, v := range c.IDs {
		if len([]rune(s)) == 1 && len(v) > 0 && s != "\n" { // sherpa menolak token lebih dari satu karakter
			syms = append(syms, s)
		}
	}
	sort.Slice(syms, func(i, j int) bool { return c.IDs[syms[i]][0] < c.IDs[syms[j]][0] })
	var b strings.Builder
	for _, s := range syms {
		fmt.Fprintf(&b, "%s %d\n", s, c.IDs[s][0])
	}
	lang := c.Language.Name
	if lang == "" {
		lang = c.Espeak.Voice
	}
	return b.String(), map[string]string{"model_type": "vits", "comment": "piper", "language": lang, "voice": c.Espeak.Voice,
		"has_espeak": "1", "n_speakers": strconv.Itoa(max(1, c.NumSpeakers)), "sample_rate": strconv.Itoa(c.Audio.SampleRate)}, nil
}

// ---------- mengenali isi model ----------
// sttFlags: jenis model Suara→Teks -> pasangan {opsi sherpa-onnx, kunci file di manifes}.
var sttFlags = map[string][][2]string{
	"whisper":       {{"--whisper-encoder", "encoder"}, {"--whisper-decoder", "decoder"}},
	"transducer":    {{"--encoder", "encoder"}, {"--decoder", "decoder"}, {"--joiner", "joiner"}},
	"moonshine":     {{"--moonshine-preprocessor", "preprocessor"}, {"--moonshine-encoder", "encoder"}, {"--moonshine-uncached-decoder", "uncached"}, {"--moonshine-cached-decoder", "cached"}},
	"moonshine2":    {{"--moonshine-encoder", "encoder"}, {"--moonshine-merged-decoder", "merged"}},
	"sensevoice":    {{"--sense-voice-model", "model"}},
	"nemo_ctc":      {{"--nemo-ctc-model", "model"}},
	"zipformer_ctc": {{"--zipformer-ctc-model", "model"}},
	"paraformer":    {{"--paraformer", "model"}},
	"wenet_ctc":     {{"--wenet-ctc-model", "model"}},
	"omnilingual":   {{"--omnilingual-asr-model", "model"}},
	// Model streaming: dijalankan program "sherpa-onnx", bukan "sherpa-onnx-offline".
	"online_transducer": {{"--encoder", "encoder"}, {"--decoder", "decoder"}, {"--joiner", "joiner"}},
	"online_paraformer": {{"--paraformer-encoder", "encoder"}, {"--paraformer-decoder", "decoder"}},
	"online_zipformer":  {{"--zipformer2-ctc-model", "model"}},
	"online_nemo":       {{"--nemo-ctc-model", "model"}},
}

// sttTypes: model satu file dikenali dari metadata model_type di dalam .onnx-nya, bukan dari nama folder.
var sttTypes = map[string]string{"sense_voice_ctc": "sensevoice", "EncDecCTCModel": "nemo_ctc", "EncDecCTCModelBPE": "nemo_ctc",
	"EncDecHybridRNNTCTCBPEModel": "nemo_ctc", "zipformer2_ctc": "zipformer_ctc", "paraformer": "paraformer", "wenet_ctc": "wenet_ctc", "omnilingual-asr": "omnilingual"}

// Ekspor streaming menyimpan ukuran potongan audionya di metadata (icefall: decode_chunk_len, NeMo: window_size + chunk_shift).
func isStreaming(meta map[string]string) bool {
	return meta["decode_chunk_len"] != "" || (meta["window_size"] != "" && meta["chunk_shift"] != "")
}

// singleKind: jenis model satu file menurut metadatanya ("" = tidak dikenali).
func singleKind(meta map[string]string) string {
	kind := sttTypes[meta["model_type"]]
	switch {
	case !isStreaming(meta):
		return kind
	case kind == "nemo_ctc":
		return "online_nemo"
	case meta["model_type"] == "zipformer2":
		return "online_zipformer"
	}
	return ""
}

// vDetect mencari susunan yang dikenal di dalam dir: model Suara→Teks (lihat sttFlags) atau VITS/Piper (model, tokens).
func vDetect(dir string) (M, error) {
	var onnx, tokens []string
	espeak, lexicon := "", ""
	kokoro := false
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		n := strings.ToLower(d.Name())
		rel, _ := filepath.Rel(dir, p)
		switch {
		case d.IsDir() && n == "espeak-ng-data":
			espeak = rel
			return fs.SkipDir
		case d.IsDir():
		case strings.HasSuffix(n, ".onnx"), strings.HasSuffix(n, ".ort"):
			onnx = append(onnx, rel)
		case strings.HasSuffix(n, "tokens.txt"):
			tokens = append(tokens, rel)
		case n == "lexicon.txt":
			lexicon = rel
		case n == "voices.bin":
			kokoro = true
		}
		return nil
	})
	sort.Strings(onnx)
	pick := func(kind string) string { // utamakan versi int8 (lebih ringan)
		got := ""
		for _, p := range onnx {
			b := strings.ToLower(filepath.Base(p))
			if strings.Contains(b, kind) && (got == "" || strings.Contains(b, "int8")) {
				got = p
			}
		}
		return got
	}
	if len(tokens) == 0 || len(onnx) == 0 {
		return nil, errors.New("tidak ada file model .onnx dan tokens.txt yang dikenali")
	}
	stt := func(kind string, files M) (M, error) {
		files["voice"], files["kind"], files["tokens"] = "stt", kind, tokens[0]
		return files, nil
	}
	enc, dec := pick("encoder"), pick("decoder")
	if pre, un := pick("preprocess"), pick("uncached_decode"); pre != "" && un != "" { // Moonshine v1
		cached := strings.Replace(un, "uncached_decode", "cached_decode", 1)
		return stt("moonshine", M{"preprocessor": pre, "encoder": pick("encode"), "uncached": un, "cached": cached})
	}
	if merged := pick("decoder_model_merged"); merged != "" && enc != "" { // Moonshine v2
		return stt("moonshine2", M{"encoder": enc, "merged": merged})
	}
	if enc != "" && dec != "" {
		j := pick("joiner")
		meta, _ := onnxMeta(filepath.Join(dir, enc))
		switch {
		case j == "" && meta["model_type"] == "paraformer": // paraformer dua file hanya ada versi streaming
			return stt("online_paraformer", M{"encoder": enc, "decoder": dec})
		case j == "":
			return stt("whisper", M{"encoder": enc, "decoder": dec})
		case isStreaming(meta):
			return stt("online_transducer", M{"encoder": enc, "decoder": dec, "joiner": j})
		}
		return stt("transducer", M{"encoder": enc, "decoder": dec, "joiner": j})
	}
	if model := pick(""); strings.HasSuffix(model, ".onnx") {
		if meta, err := onnxMeta(filepath.Join(dir, model)); err == nil && singleKind(meta) != "" {
			return stt(singleKind(meta), M{"model": model})
		}
	}
	if kokoro || (espeak == "" && lexicon == "" && !strings.Contains(strings.ToLower(filepath.Base(dir)), "piper")) {
		return nil, errors.New("jenis model ini belum didukung. Lihat daftar di bagian Format yang didukung")
	}
	return M{"voice": "tts", "kind": "vits", "model": onnx[0], "tokens": tokens[0], "espeak": espeak, "lexicon": lexicon}, nil
}

// ---------- tambah, hapus, atur ----------
func vID(name string) string {
	base := strings.Trim(reModelID.ReplaceAllString(strings.ToLower(name), "-"), "-.")
	if base == "" {
		base = "suara"
	}
	id := base
	for i := 2; vFind(id) != nil || lmFind(id) != nil; i++ {
		id = base + "-" + strconv.Itoa(i)
	}
	return id
}

// vTest membuktikan model benar-benar jalan sebelum disebut siap.
func vTest(ctx context.Context, m M) error {
	if m["voice"] == "tts" {
		_, err := vSynth(ctx, m, "tes")
		return err
	}
	wav := make([]byte, 44+16000) // 0,5 detik hening, 16 kHz mono 16-bit
	copy(wav, "RIFF")
	binary.LittleEndian.PutUint32(wav[4:], uint32(len(wav)-8))
	copy(wav[8:], "WAVEfmt ")
	for off, v := range map[int]uint32{16: 16, 20: 1 | 1<<16, 24: 16000, 28: 32000, 32: 2 | 16<<16, 40: 16000} {
		binary.LittleEndian.PutUint32(wav[off:], v)
	}
	copy(wav[36:], "data")
	if m["kind"] == "cactus" { // hening dilewati mesinnya; nada pendek memaksa transkripsi benar-benar jalan
		for i := 44; i+1 < len(wav); i += 2 {
			v := int16(1000)
			if i/40%2 == 0 {
				v = -v
			}
			binary.LittleEndian.PutUint16(wav[i:], uint16(v))
		}
	}
	_, err := vTranscribe(ctx, m, wav)
	return err
}

func vAdd(ctx context.Context, path string) (M, error) { return vAddFiles(ctx, "", []string{path}) }

func vAddFiles(ctx context.Context, use string, paths []string) (M, error) {
	plan, err := vPlan(use, paths)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(plan.main)
	if err != nil {
		return nil, errors.New("file tidak ditemukan")
	}
	vMu.Lock()
	defer vMu.Unlock()
	if err := os.MkdirAll(vDir(), 0o700); err != nil {
		return nil, err
	}
	var m M
	switch {
	case plan.kind == "cact":
		m, err = vAddCact(ctx, plan.main, st.Size())
	case sherpaBin("sherpa-onnx-offline") == "":
		err = errors.New("unduh runtime suara dulu")
	case plan.kind == "archive":
		m, err = vAddArchive(ctx, plan.main, st.Size())
	case plan.kind == "piper":
		m, err = vAddPiper(ctx, plan.main, st.Size())
	default:
		m, err = vAddOnnx(ctx, plan)
	}
	if err != nil {
		return nil, err
	}
	wr(vFile(), M{"models": append(vModels(), m)})
	return m, nil
}

func vAddArchive(ctx context.Context, p string, size int64) (M, error) {
	if float64(diskFree(vDir())) < float64(size)*3+100<<20 {
		return nil, errors.New("ruang penyimpanan Termux tidak cukup untuk mengekstrak arsip ini")
	}
	id := vID(strings.TrimPrefix(filepath.Base(p)[:len(filepath.Base(p))-len(".tar.bz2")], "sherpa-onnx-"))
	dir := filepath.Join(vDir(), id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			os.RemoveAll(dir) // hanya hasil ekstrak kita; arsip asli tidak disentuh
		}
	}()
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if err := untar(bzip2.NewReader(f), dir); err != nil {
		return nil, err
	}
	m, err := vDetect(dir)
	if err != nil {
		return nil, err
	}
	m["id"], m["size"], m["origin"], m["from"] = id, float64(size), p, "archive"
	if m["kind"] == "whisper" && !strings.Contains(id, ".en") { // hanya Whisper yang menerima pilihan bahasa
		m["lang"] = "id"
	}
	if err := vTest(ctx, m); err != nil {
		return nil, err
	}
	ok = true
	return m, nil
}

// vAddPiper: model.onnx + model.onnx.json (mis. ArboTTS). File dipindahkan (mv), lalu metadata ditempel di ujung.
func vAddPiper(ctx context.Context, p string, size int64) (M, error) {
	cfgPath := p + ".json"
	if _, err := os.Stat(cfgPath); err != nil {
		cfgPath = p[:len(p)-len(".onnx")] + ".json"
	}
	cfgBytes, err := os.ReadFile(cfgPath)
	if err != nil || len(cfgBytes) > 1<<20 {
		return nil, errors.New("file konfigurasi .onnx.json harus ada di folder yang sama")
	}
	tokens, meta, err := piperConvert(cfgBytes)
	if err != nil {
		return nil, err
	}
	have, err := onnxMeta(p)
	if err != nil {
		return nil, err
	}
	src, err := fmSource(p)
	if err != nil {
		return nil, err
	}
	jsrc, err := fmSource(cfgPath)
	if err != nil {
		return nil, err
	}
	if !sameDev(src, vDir()) && diskFree(vDir()) < uint64(size)+100<<20 {
		return nil, errors.New("ruang penyimpanan Termux tidak cukup")
	}
	id := vID(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
	dir := filepath.Join(vDir(), id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	m := M{"id": id, "voice": "tts", "kind": "vits", "from": "piper", "model": "model.onnx", "tokens": "tokens.txt", "origin": src, "originCfg": jsrc, "size": float64(size), "origSize": float64(size)}
	undo := func() { vGiveBack(m, src, jsrc) }
	if err := os.WriteFile(filepath.Join(dir, "tokens.txt"), []byte(tokens), 0o600); err != nil {
		undo()
		return nil, err
	}
	dst := filepath.Join(dir, "model.onnx")
	if err := sysCmd("mv", "-n", "--", src, dst); err != nil {
		undo()
		return nil, err
	}
	if err := sysCmd("mv", "-n", "--", jsrc, filepath.Join(dir, "config.json")); err != nil {
		undo()
		return nil, err
	}
	if have["sample_rate"] == "" {
		f, err := os.OpenFile(dst, os.O_APPEND|os.O_WRONLY, 0o600)
		if err == nil {
			_, err = f.Write(onnxMetaBytes(meta))
			if e := f.Close(); err == nil {
				err = e
			}
		}
		if err != nil {
			undo()
			return nil, err
		}
	}
	if err := vTest(ctx, m); err != nil {
		undo()
		return nil, err
	}
	return m, nil
}

// ---------- Suara→Teks dari file .onnx/.ort lepas ----------

// isPiper: .onnx ini punya konfigurasi suara Piper di sebelahnya (jadi Teks→Suara).
func isPiper(p string) bool {
	for _, c := range []string{p + ".json", strings.TrimSuffix(p, filepath.Ext(p)) + ".json"} {
		if b, err := os.ReadFile(c); err == nil && bytes.Contains(b, []byte(`"phoneme_id_map"`)) {
			return true
		}
	}
	return false
}

// onnxParts: susunan model yang terdiri dari beberapa file. Urutan cek penting karena namanya saling memuat.
var onnxParts = []struct {
	part   string
	others []string
}{
	{"uncached_decode", []string{"preprocess", "encode", "cached_decode"}},
	{"cached_decode", []string{"preprocess", "encode", "uncached_decode"}},
	{"preprocess", []string{"encode", "uncached_decode", "cached_decode"}},
	{"decoder_model_merged", []string{"encoder_model"}},
	{"encoder_model", []string{"decoder_model_merged"}},
	{"encoder", []string{"decoder", "joiner"}},
	{"decoder", []string{"encoder", "joiner"}},
	{"joiner", []string{"encoder", "decoder"}},
	{"encode", []string{"preprocess", "uncached_decode", "cached_decode"}},
}

// onnxPartName: bagian model menurut nama filenya ("" = model satu file).
func onnxPartName(name string) string {
	for _, g := range onnxParts {
		if strings.Contains(name, g.part) {
			return g.part
		}
	}
	return ""
}

// onnxSet melengkapi file yang dicentang: bagian model lain dan tokens.txt dicari di folder yang sama.
// File lain di folder itu (mis. Download yang campur) tidak disentuh.
func onnxSet(models []string, tokens string) ([]string, string, error) {
	dir, name := filepath.Dir(models[0]), filepath.Base(models[0])
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, "", err
	}
	have, toks := map[string]bool{}, []string{}
	for _, e := range es {
		if e.Type().IsRegular() {
			have[e.Name()] = true
			if strings.HasSuffix(e.Name(), "tokens.txt") {
				toks = append(toks, e.Name())
			}
		}
	}
	found := func(n string) string { // nama persis, atau pasangannya yang int8/non-int8
		ext := filepath.Ext(n)
		alt := strings.TrimSuffix(n, ext) + ".int8" + ext
		if strings.Contains(n, ".int8.") {
			alt = strings.Replace(n, ".int8.", ".", 1)
		}
		for _, c := range []string{n, alt} {
			if have[c] {
				return c
			}
		}
		return ""
	}
	checked := map[string]bool{}
	for _, m := range models {
		checked[onnxPartName(filepath.Base(m))] = true
	}
	files, prefix := append([]string{}, models...), strings.TrimSuffix(name, filepath.Ext(name))+"-"
	for _, g := range onnxParts {
		i := strings.Index(name, g.part)
		if i < 0 {
			continue
		}
		prefix = name[:i]
		for _, o := range g.others {
			if checked[o] {
				continue
			}
			if f := found(name[:i] + o + name[i+len(g.part):]); f != "" {
				files = append(files, filepath.Join(dir, f))
			} else if o != "joiner" {
				return nil, "", fmt.Errorf("Kurang file bagian \"%s\". Centang juga file itu (model ini terdiri dari beberapa file)", o)
			}
		}
		break
	}
	if tokens == "" {
		for _, c := range []string{prefix + "tokens.txt", "tokens.txt"} {
			if have[c] {
				tokens = filepath.Join(dir, c)
				break
			}
		}
	}
	if tokens == "" && len(toks) == 1 {
		tokens = filepath.Join(dir, toks[0])
	}
	if tokens == "" {
		return nil, "", errors.New("Kurang tokens.txt. Unduh dari halaman model yang sama, lalu centang juga")
	}
	for _, f := range files { // bobot eksternal model besar
		for _, w := range []string{f + ".data", strings.TrimSuffix(f, filepath.Ext(f)) + ".weights"} {
			if st, err := os.Stat(w); err == nil && st.Mode().IsRegular() {
				files = append(files, w)
			}
		}
	}
	return files, tokens, nil
}

// notSherpa menolak ekspor .onnx yang bukan untuk sherpa-onnx, supaya pengguna tidak disuruh mencari file
// pelengkap yang percuma. Ekspor sherpa-onnx selalu memberi model_type pada model satu file dan pada encoder.
func notSherpa(path string, alone bool) error {
	name := filepath.Base(path)
	part := onnxPartName(name)
	single := part == "" && alone
	if strings.HasSuffix(strings.ToLower(name), ".ort") || (!single && part != "encoder") {
		return nil
	}
	meta, err := onnxMeta(path)
	switch {
	case err != nil && single:
		return fmt.Errorf("%s rusak atau unduhannya belum selesai", name)
	case err != nil:
		return nil
	case single && singleKind(meta) != "", !single && meta["model_type"] != "":
		return nil
	}
	return fmt.Errorf("%s bukan ekspor sherpa-onnx, jadi belum bisa dipakai. Menambah file json atau tokens tidak akan mengubahnya. Cari versi sherpa-onnx dari model ini", name)
}

type voicePlan struct {
	kind   string // cact, archive, piper, onnx
	main   string
	files  []string // yang akan dipindahkan atau dipakai
	tokens string
}

// vPlan memeriksa file yang dicentang dan menjelaskan apa yang kurang. Tidak mengubah apa pun.
// use: "stt", "tts", atau "" (ditentukan dari filenya).
func vPlan(use string, paths []string) (voicePlan, error) {
	var whole, models, texts, jsons, extra []string
	for _, p := range paths {
		p, err := fmResolve(p, false)
		if err != nil {
			return voicePlan{}, err
		}
		if st, err := os.Stat(p); err != nil || !st.Mode().IsRegular() {
			return voicePlan{}, errors.New("file tidak ditemukan")
		}
		switch low := strings.ToLower(p); {
		case strings.HasSuffix(low, ".cact"), strings.HasSuffix(low, ".tar.bz2"):
			whole = append(whole, p)
		case strings.HasSuffix(low, ".onnx"), strings.HasSuffix(low, ".ort"):
			models = append(models, p)
		case strings.HasSuffix(low, ".txt"):
			texts = append(texts, p)
		case strings.HasSuffix(low, ".json"):
			jsons = append(jsons, p)
		case strings.HasSuffix(low, ".data"), strings.HasSuffix(low, ".weights"):
			extra = append(extra, p)
		default:
			return voicePlan{}, errors.New("format belum didukung. Pakai .cact, .onnx, .ort, atau arsip .tar.bz2")
		}
	}
	if len(whole) > 0 {
		if len(paths) > 1 {
			return voicePlan{}, errors.New("File .cact atau .tar.bz2 sudah lengkap. Centang satu file itu saja")
		}
		p := whole[0]
		if strings.HasSuffix(strings.ToLower(p), ".cact") {
			if use == "tts" {
				return voicePlan{}, errors.New("File .cact di sini hanya untuk Suara → Teks")
			}
			return voicePlan{kind: "cact", main: p, files: whole}, nil
		}
		return voicePlan{kind: "archive", main: p, files: whole}, nil
	}
	if len(models) == 0 {
		return voicePlan{}, errors.New("Centang file modelnya dulu (.onnx, .ort, .cact, atau .tar.bz2)")
	}
	first := models[0]
	piper := strings.HasSuffix(strings.ToLower(first), ".onnx") && isPiper(first)
	if use == "tts" || (use == "" && piper) {
		name := filepath.Base(first)
		if len(models) > 1 {
			return voicePlan{}, errors.New("Suara Piper hanya satu file .onnx. Lepas centang yang lain")
		}
		if !piper {
			return voicePlan{}, fmt.Errorf("Kurang file konfigurasi \"%s.json\". Simpan di folder yang sama dengan %s", name, name)
		}
		return voicePlan{kind: "piper", main: first, files: models}, nil
	}
	if piper {
		return voicePlan{}, errors.New("Ini suara Piper. Tambahkan lewat Teks → Suara")
	}
	for _, m := range models {
		if err := notSherpa(m, len(models) == 1); err != nil {
			return voicePlan{}, err
		}
	}
	tokens := ""
	for _, t := range texts {
		if tokens == "" || strings.HasSuffix(t, "tokens.txt") {
			tokens = t
		}
	}
	files, tokens, err := onnxSet(models, tokens)
	if err != nil {
		return voicePlan{}, err
	}
	seen := map[string]bool{"tokens.txt": true}
	all := []string{}
	for _, f := range append(files, extra...) {
		if b := filepath.Base(f); !seen[b] {
			seen[b] = true
			all = append(all, f)
		} else if !contains(all, f) {
			return voicePlan{}, fmt.Errorf("Ada dua file bernama %s. Centang satu saja", b)
		}
	}
	return voicePlan{kind: "onnx", main: first, files: all, tokens: tokens}, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// pathList: daftar file dari permintaan ("paths", atau satu "path").
func pathList(b M) []string {
	out := []string{}
	for _, x := range ga(b["paths"]) {
		out = append(out, gs(x))
	}
	if p := gs(b["path"]); p != "" && len(out) == 0 {
		out = append(out, p)
	}
	return out
}

// vCheck: jawaban untuk layar pilih file. need = mesin yang belum terpasang.
func vCheck(use string, paths []string) M {
	p, err := vPlan(use, paths)
	if err != nil {
		return M{"ok": false, "msg": err.Error()}
	}
	need := ""
	switch {
	case p.kind == "cact" && !cactReady():
		need = "cactus"
	case p.kind != "cact" && (sherpaBin("sherpa-onnx-offline") == "" || sherpaBin("sherpa-onnx-offline-tts") == ""):
		need = "voice"
	}
	names := []string{}
	for _, f := range p.files {
		names = append(names, filepath.Base(f))
	}
	if p.tokens != "" {
		names = append(names, filepath.Base(p.tokens))
	}
	if p.kind == "piper" {
		names = append(names, "konfigurasi .json")
	}
	return M{"ok": true, "msg": "Siap: " + strings.Join(names, ", "), "need": need}
}

// vAddOnnx: file model dipindahkan (mv), tokens.txt disalin karena bisa dipakai bersama model lain.
func vAddOnnx(ctx context.Context, plan voicePlan) (M, error) {
	first, err := fmSource(plan.main)
	if err != nil {
		return nil, err
	}
	files, tokens := plan.files, plan.tokens
	var size int64
	for i, f := range files {
		if files[i], err = fmSource(f); err != nil {
			return nil, err
		}
		st, err := os.Stat(files[i])
		if err != nil {
			return nil, err
		}
		size += st.Size()
	}
	if tokens, err = fmResolve(tokens, true); err != nil {
		return nil, err
	}
	words, err := os.ReadFile(tokens)
	if err != nil {
		return nil, err
	}
	if !sameDev(first, vDir()) && diskFree(vDir()) < uint64(size)+100<<20 {
		return nil, errors.New("ruang penyimpanan Termux tidak cukup")
	}
	base := strings.TrimSuffix(filepath.Base(first), filepath.Ext(first))
	if base == "model" || base == "model.int8" || len(files) > 1 {
		base = filepath.Base(filepath.Dir(first)) // nama folder lebih berarti daripada "model" atau "encoder"
		switch strings.ToLower(base) {
		case "download", "downloads", "home", "0":
			base = "model-suara" // folder umum, namanya tidak menjelaskan apa pun
		}
	}
	id := vID(strings.TrimPrefix(base, "sherpa-onnx-"))
	dir := filepath.Join(vDir(), id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	origins := []any{}
	for _, f := range files {
		origins = append(origins, f)
	}
	m := M{"id": id, "voice": "stt", "from": "onnx", "origins": origins, "size": float64(size)}
	fail := func(err error) (M, error) {
		if back := onnxGiveBack(m, files); back != nil {
			return nil, back
		}
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(dir, "tokens.txt"), words, 0o600); err != nil {
		return fail(err)
	}
	for _, f := range files {
		if err := sysCmd("mv", "-n", "--", f, filepath.Join(dir, filepath.Base(f))); err != nil {
			return fail(err)
		}
	}
	got, err := vDetect(dir)
	if err == nil && got["voice"] != "stt" {
		err = errors.New("ini bukan model Suara→Teks yang dikenali")
	}
	if err != nil {
		return fail(err)
	}
	for k, x := range got {
		m[k] = x
	}
	if m["kind"] == "whisper" && !strings.Contains(id, ".en") {
		m["lang"] = "id"
	}
	if err := vTest(ctx, m); err != nil {
		return fail(errors.New("model ini tidak bisa dijalankan. Pakai ekspor .onnx khusus sherpa-onnx. Rinciannya ada di log."))
	}
	return m, nil
}

// onnxGiveBack memindahkan file model ke tujuan (urutannya sama dengan origins), lalu membuang salinan tokens.
func onnxGiveBack(m M, dst []string) error {
	dir := filepath.Join(vDir(), filepath.Base(gs(m["id"])))
	for i, o := range ga(m["origins"]) {
		f := filepath.Join(dir, filepath.Base(gs(o)))
		if _, err := os.Stat(f); err == nil {
			if err := sysCmd("mv", "-n", "--", f, dst[i]); err != nil {
				return err
			}
		}
	}
	os.Remove(filepath.Join(dir, "tokens.txt"))
	copies, _ := filepath.Glob(filepath.Join(dir, "lang-??.onnx")) // salinan buatan kita
	for _, f := range copies {
		os.Remove(f)
	}
	os.Remove(dir) // hanya bila sudah kosong
	return nil
}

// vGiveBack mengembalikan file Piper persis seperti semula (metadata tempelan dipotong) ke tujuan.
func vGiveBack(m M, dst, jdst string) error {
	dir := filepath.Join(vDir(), filepath.Base(gs(m["id"])))
	model, conf := filepath.Join(dir, "model.onnx"), filepath.Join(dir, "config.json")
	if _, err := os.Stat(model); err == nil {
		if st, err := os.Stat(model); err == nil && st.Size() > int64(nf(m["origSize"])) {
			if err := os.Truncate(model, int64(nf(m["origSize"]))); err != nil {
				return err
			}
		}
		if err := sysCmd("mv", "-n", "--", model, dst); err != nil {
			return err
		}
	}
	if _, err := os.Stat(conf); err == nil {
		if err := sysCmd("mv", "-n", "--", conf, jdst); err != nil {
			return err
		}
	}
	os.Remove(filepath.Join(dir, "tokens.txt"))
	os.Remove(dir) // hanya bila sudah kosong
	return nil
}

func vRemove(id string) (string, error) {
	vMu.Lock()
	defer vMu.Unlock()
	m := vFind(id)
	if m == nil || id == "" || id != filepath.Base(id) || strings.HasPrefix(id, ".") {
		return "", errors.New("model tidak ditemukan")
	}
	liveStop() // server streaming tidak boleh memegang file yang akan dipindahkan
	moved := ""
	if m["from"] == "piper" {
		dst, jdst := gs(m["origin"]), gs(m["originCfg"])
		free := func(p string) bool { _, err := os.Lstat(p); return err != nil && dirExists(filepath.Dir(p)) }
		if !free(dst) || !free(jdst) {
			dst, jdst = filepath.Join(homeDir(), id+".onnx"), filepath.Join(homeDir(), id+".onnx.json")
		}
		if !free(dst) || !free(jdst) {
			return "", errors.New("tidak bisa mengembalikan: " + dst + " sudah ada")
		}
		if err := vGiveBack(m, dst, jdst); err != nil {
			return "", err
		}
		moved = dst
	} else if m["from"] == "onnx" {
		free := func(p string) bool { _, err := os.Lstat(p); return err != nil && dirExists(filepath.Dir(p)) }
		dst := []string{}
		for _, o := range ga(m["origins"]) {
			to := gs(o)
			if !free(to) {
				to = filepath.Join(homeDir(), id+"-"+filepath.Base(to))
			}
			if !free(to) {
				return "", errors.New("tidak bisa mengembalikan: " + to + " sudah ada")
			}
			dst = append(dst, to)
		}
		if err := onnxGiveBack(m, dst); err != nil {
			return "", err
		}
		if len(dst) > 0 {
			moved = dst[0]
		}
	} else if m["from"] == "cact" {
		dst := gs(m["origin"])
		free := func(p string) bool { _, err := os.Lstat(p); return err != nil && dirExists(filepath.Dir(p)) }
		if !free(dst) {
			dst = filepath.Join(homeDir(), id+".cact")
		}
		if !free(dst) {
			return "", errors.New("tidak bisa mengembalikan: " + dst + " sudah ada")
		}
		if err := cactGiveBack(m, dst); err != nil {
			return "", err
		}
		moved = dst
	} else if err := os.RemoveAll(filepath.Join(vDir(), id)); err != nil {
		return "", err
	}
	keep := []any{}
	for _, x := range vModels() {
		if gs(gm(x)["id"]) != id {
			keep = append(keep, x)
		}
	}
	wr(vFile(), M{"models": keep})
	return moved, nil
}

// ---------- pakai ----------
func vThreads() string { return strconv.Itoa(min(4, runtime.NumCPU())) }

func vSynth(ctx context.Context, m M, text string) ([]byte, error) {
	dir := filepath.Join(vDir(), filepath.Base(gs(m["id"])))
	tmp, err := os.MkdirTemp(vDir(), ".run-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	out := filepath.Join(tmp, "out.wav")
	espeak := filepath.Join(rtDir(), "espeak-ng-data")
	if e := gs(m["espeak"]); e != "" {
		espeak = filepath.Join(dir, e)
	}
	args := []string{"--vits-model=" + filepath.Join(dir, gs(m["model"])), "--vits-tokens=" + filepath.Join(dir, gs(m["tokens"])), "--num-threads=" + vThreads(), "--output-filename=" + out}
	if v, err := strconv.ParseFloat(vOpt(m, "speed"), 64); err == nil && v > 0 {
		args = append(args, "--vits-length-scale="+strconv.FormatFloat(1/v, 'f', 3, 64))
	}
	args = append(args, "--vits-noise-scale="+vOpt(m, "noise"), "--vits-noise-scale-w="+vOpt(m, "noisew"), "--sid="+firstOr(vOpt(m, "sid"), "0"))
	if l := gs(m["lexicon"]); l != "" {
		args = append(args, "--vits-lexicon="+filepath.Join(dir, l))
	} else {
		args = append(args, "--vits-data-dir="+espeak)
	}
	// Spasi di depan: teks yang diawali "--" tidak boleh terbaca sebagai opsi.
	if _, err := sherpaRun(ctx, "sherpa-onnx-offline-tts", append(args, " "+strings.ReplaceAll(text, "\x00", ""))...); err != nil {
		return nil, err
	}
	return os.ReadFile(out)
}

func vTranscribe(ctx context.Context, m M, wav []byte) (string, error) {
	if len(wav) < 44 || string(wav[:4]) != "RIFF" {
		return "", errors.New("audio harus berformat WAV")
	}
	tmp, err := os.MkdirTemp(vDir(), ".run-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	in := filepath.Join(tmp, "in.wav")
	if err := os.WriteFile(in, wav, 0o600); err != nil {
		return "", err
	}
	if m["kind"] == "cactus" {
		return cactRun(ctx, m, tmp, in)
	}
	args := sttArgs(m)
	if l := vOpt(m, "lang"); l != "" && m["kind"] == "whisper" {
		args = append(args, "--whisper-language="+l)
	}
	// shortcut: Whisper di sherpa-onnx hanya memproses 30 detik pertama; potong per bagian bila rekaman panjang dibutuhkan.
	bin := "sherpa-onnx-offline"
	if strings.HasPrefix(gs(m["kind"]), "online_") {
		bin = "sherpa-onnx"
	}
	log, err := sherpaRun(ctx, bin, append(args, in)...)
	if err != nil {
		return "", err
	}
	return sherpaText(log)
}

// sherpaText mengambil "text" dari baris JSON hasil sherpa-onnx.
func sherpaText(log string) (string, error) {
	for _, ln := range strings.Split(log, "\n") {
		var r struct {
			Text *string `json:"text"`
		}
		if ln = strings.TrimSpace(ln); strings.HasPrefix(ln, "{") && json.Unmarshal([]byte(ln), &r) == nil && r.Text != nil {
			return strings.TrimSpace(*r.Text), nil
		}
	}
	return "", errors.New("hasil transkripsi tidak terbaca")
}

func vUse(id, voice string) (M, error) {
	m := vFind(id)
	if m == nil || m["voice"] != voice {
		return nil, errors.New("model suara lokal tidak ditemukan")
	}
	return m, nil
}

func vSpeak(ctx context.Context, id, text string) ([]byte, error) {
	m, err := vUse(id, "tts")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("teks kosong")
	}
	return vSynth(ctx, m, clipS(text, 4000))
}

func vListen(ctx context.Context, id string, wav []byte) (string, error) {
	m, err := vUse(id, "stt")
	if err != nil {
		return "", err
	}
	return vTranscribe(ctx, m, wav)
}
