package main

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestClassAndIncodeRule(t *testing.T) {
	for p, want := range map[float64]string{268e6: "kecil", 4e9: "medium", 8e9: "besar"} {
		if got := lmClass(p, 0); got != want {
			t.Fatal(p, got)
		}
	}
	for _, c := range []struct {
		cls   string
		think bool
		ok    bool
	}{{"kecil", true, false}, {"medium", false, false}, {"medium", true, true}, {"besar", true, true}} {
		if lmIncodeOK(M{"cls": c.cls, "think": c.think}) != c.ok {
			t.Fatal(c)
		}
	}
	// templat penalaran dan jumlah parameter terbaca dari GGUF
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) { le(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	le(uint32(3))
	le(uint64(1))
	le(uint64(2))
	str("general.architecture")
	le(uint32(8))
	str("qwen3")
	str("tokenizer.chat_template")
	le(uint32(8))
	str("{{'<think>'}}")
	str("blk.0.weight")
	le(uint32(2))
	le(uint64(3000))
	le(uint64(1000000))
	le(uint32(0))
	le(uint64(0))
	p := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(p, b.Bytes(), 0o600)
	g, err := ggufRead(p)
	if err != nil || !g.Think || g.Params != 3e9 {
		t.Fatal(g, err)
	}
}

func TestPiperConvertAndOnnxMeta(t *testing.T) {
	tokens, meta, err := piperConvert([]byte(`{"audio":{"sample_rate":22050},"espeak":{"voice":"id"},"num_speakers":1,"phoneme_id_map":{"a":[2],"_":[0]," ":[3],"aɪ":[4]}}`))
	if err != nil || tokens != "_ 0\na 2\n  3\n" || meta["sample_rate"] != "22050" {
		t.Fatalf("%q %v %v", tokens, meta, err)
	}
	p := filepath.Join(t.TempDir(), "m.onnx")
	model := []byte{0x08, 0x08, 0x3a, 0x03, 1, 2, 3} // ir_version=8, graph 3 byte
	os.WriteFile(p, append(model, onnxMetaBytes(meta)...), 0o600)
	got, err := onnxMeta(p)
	if err != nil || got["sample_rate"] != "22050" || got["comment"] != "piper" {
		t.Fatal(got, err)
	}
	os.WriteFile(p, []byte("<html>"), 0o600)
	if _, err := onnxMeta(p); err == nil {
		t.Fatal("HTML diterima sebagai ONNX")
	}
}

func TestUntarAndDetect(t *testing.T) {
	mk := func(name, link string) []byte {
		var b bytes.Buffer
		w := tar.NewWriter(&b)
		h := &tar.Header{Name: name, Mode: 0o600, Size: 1, Typeflag: tar.TypeReg}
		if link != "" {
			h.Size, h.Typeflag, h.Linkname = 0, tar.TypeSymlink, link
		}
		w.WriteHeader(h)
		if link == "" {
			w.Write([]byte("x"))
		}
		w.Close()
		return b.Bytes()
	}
	for _, bad := range [][]byte{mk("../x", ""), mk("a/l", "../../etc"), mk("l", "/etc/passwd")} {
		if untar(bytes.NewReader(bad), t.TempDir()) == nil {
			t.Fatal("isi berbahaya diterima")
		}
	}
	d := t.TempDir()
	for _, n := range []string{"tiny-encoder.onnx", "tiny-encoder.int8.onnx", "tiny-decoder.int8.onnx", "tiny-tokens.txt"} {
		if err := untar(bytes.NewReader(mk("w/"+n, "")), d); err != nil {
			t.Fatal(err)
		}
	}
	m, err := vDetect(d)
	if err != nil || m["voice"] != "stt" || !strings.HasSuffix(gs(m["encoder"]), "int8.onnx") {
		t.Fatal(m, err)
	}
	if s, err := sherpaText("x.wav\n{\"lang\":\"\",\"text\":\" halo \"}\n"); err != nil || s != "halo" {
		t.Fatal(s, err)
	}
}

// Alur penuh Piper dengan program sherpa tiruan: tambah, bicara, keluarkan; file asli kembali persis.
func TestVoicePiperRoundTrip(t *testing.T) {
	home := t.TempDir()
	old, oldRoot := DATA, ROOT
	DATA, ROOT = t.TempDir(), t.TempDir()
	defer func() { DATA, ROOT = old, oldRoot }()
	t.Setenv("HOME", home)
	bin := filepath.Join(rtDir(), "x", "bin")
	os.MkdirAll(bin, 0o700)
	fake := "#!/bin/sh\nfor a; do case $a in --output-filename=*) printf RIFFdata > \"${a#*=}\";; esac; done\n"
	os.WriteFile(filepath.Join(bin, "sherpa-onnx-offline-tts"), []byte(fake), 0o700)
	os.WriteFile(filepath.Join(bin, "sherpa-onnx-offline"), []byte("#!/bin/sh\necho '{\"text\":\"hai\"}' >&2\n"), 0o700)
	model := []byte{0x08, 0x08, 0x3a, 0x03, 1, 2, 3}
	cfg := []byte(`{"audio":{"sample_rate":22050},"espeak":{"voice":"id"},"phoneme_id_map":{"a":[1]}}`)
	p := filepath.Join(home, "omar.onnx")
	os.WriteFile(p, model, 0o600)
	os.WriteFile(p+".json", cfg, 0o600)
	m, err := vAdd(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	if a, err := vSpeak(context.Background(), gs(m["id"]), "--halo"); err != nil || string(a) != "RIFFdata" {
		t.Fatal(string(a), err)
	}
	if _, err := vRemove(gs(m["id"])); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(p); err != nil || !bytes.Equal(got, model) {
		t.Fatal("file asli tidak kembali persis", got, err)
	}
	if got, _ := os.ReadFile(p + ".json"); !bytes.Equal(got, cfg) {
		t.Fatal("json tidak kembali")
	}
}

func TestPkgLabel(t *testing.T) {
	db := parsePkgDB("bash\tii \tyes\t\t\t\nlibfoo\tii \tno\toptional\t\t\nfoo\tii \tno\toptional\tlibfoo (>= 1), bash\t\nbar\tii \tno\toptional\tmissing | foo\t\nold\trc \tno\toptional\tbar\t\n")
	for name, want := range map[string]string{"bash": "locked", "libfoo": "used", "foo": "used", "bar": "safe"} {
		if got, _ := pkgLabel(name, db); got != want {
			t.Fatal(name, got)
		}
	}
}

// Penjaga pencopotan: inti ditolak, tidak aman wajib ketik nama, aman langsung.
func TestPkgRemoveGuard(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "dpkg-query"), []byte("#!/bin/sh\nprintf 'bash\\tii \\tyes\\t\\t\\t\\nlibfoo\\tii \\tno\\toptional\\t\\t\\nfoo\\tii \\tno\\toptional\\tlibfoo\\t\\nsolo\\tii \\tno\\toptional\\t\\t\\n'\n"), 0o700)
	os.WriteFile(filepath.Join(d, "apt-get"), []byte("#!/bin/sh\nfor a; do n=$a; done\necho \"Remv $n [1]\"\n[ $n = libfoo ] && echo 'Remv foo [1]'\nexit 0\n"), 0o700)
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	if _, err := pkgRemove("bash", "bash"); err == nil {
		t.Fatal("paket inti bisa dicopot")
	}
	if _, err := pkgRemove("libfoo", ""); err == nil {
		t.Fatal("paket yang dibutuhkan dicopot tanpa konfirmasi")
	}
	if r, err := pkgRemove("libfoo", "libfoo"); err != nil || len(ga(r["removed"])) != 2 {
		t.Fatal(r, err)
	}
	if _, err := pkgRemove("solo", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := pkgRemove("-y", "-y"); err == nil {
		t.Fatal("nama tidak sah diterima")
	}
}

// Model kecil pencatat memory memakai proses sendiri hanya bila model lain sedang dimuat.
func TestNoteTakerSlot(t *testing.T) {
	old := DATA
	DATA = t.TempDir()
	CFGF = filepath.Join(DATA, "config.json")
	defer func() { DATA = old; CFGF = filepath.Join(old, "config.json") }()
	wr(CFGF, M{"memory": M{"provider": lmID, "model": "mini"}})
	lmSave([]any{M{"id": "mini", "cls": "kecil"}, M{"id": "big", "cls": "medium"}})
	if lmSlot("mini") != &lm || lmSlot("big") != &lm {
		t.Fatal("tanpa model lain dimuat harus memakai proses utama")
	}
	lm.cmd, lm.id = &exec.Cmd{}, "big"
	defer func() { lm.cmd, lm.id = nil, "" }()
	if lmSlot("mini") != &lmSide || lmSlot("big") != &lm {
		t.Fatal("pencatat kecil harus memakai proses samping")
	}
}

// Unduhan gagal: GUI menerima pesan singkat, bukan keluaran perintah.
func TestInstallErrorIsShort(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "pkg"), []byte("#!/bin/sh\necho 'E: rahasia mentah'\nexit 1\n"), 0o700)
	t.Setenv("PATH", d+":"+os.Getenv("PATH"))
	old := DATA
	DATA = d
	defer func() { DATA = old }()
	if err := lmInstall("llama"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200; i++ {
		s := gm(lmStatus()["install"])
		if !truthy(s["running"]) {
			if e := gs(s["err"]); !strings.HasPrefix(e, "Unduhan gagal") || strings.Contains(e, "rahasia") || s["log"] != nil {
				t.Fatal(s)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("unduhan tidak selesai")
}

func TestSherpaLewati2x(t *testing.T) {
	old := DATA
	DATA = t.TempDir()
	defer func() { DATA = old }()
	put := func(v string) {
		d := filepath.Join(rtDir(), "sherpa-onnx-v"+v+"-x", "bin")
		os.MkdirAll(d, 0o700)
		os.WriteFile(filepath.Join(d, "sherpa-onnx-offline-tts"), nil, 0o700)
	}
	put("2.0.3")
	if p := sherpaBin("sherpa-onnx-offline-tts"); p != "" {
		t.Fatal("runtime 2.x tidak boleh dipakai:", p)
	}
	put("1.13.8")
	if sherpaBin("sherpa-onnx-offline-tts") == "" {
		t.Fatal("runtime 1.x tidak ditemukan")
	}
}

func TestDetectJenisSTT(t *testing.T) {
	onnx := func(kv map[string]string) []byte { return append([]byte{0x3a, 0}, onnxMetaBytes(kv)...) } // graf kosong (field 7) + metadata
	plain := onnx(nil)
	for _, c := range []struct {
		kind  string
		files map[string][]byte
	}{
		{"whisper", map[string][]byte{"a-encoder.onnx": plain, "a-decoder.onnx": plain}},
		{"transducer", map[string][]byte{"encoder.onnx": plain, "decoder.onnx": plain, "joiner.onnx": plain}},
		{"moonshine", map[string][]byte{"preprocess.onnx": plain, "encode.int8.onnx": plain, "uncached_decode.int8.onnx": plain, "cached_decode.int8.onnx": plain}},
		{"moonshine2", map[string][]byte{"encoder_model.ort": nil, "decoder_model_merged.ort": nil}},
		{"sensevoice", map[string][]byte{"model.onnx": onnx(map[string]string{"model_type": "sense_voice_ctc"})}},
		{"omnilingual", map[string][]byte{"model.int8.onnx": onnx(map[string]string{"model_type": "omnilingual-asr"})}},
		{"", map[string][]byte{"model.onnx": onnx(map[string]string{"model_type": "tidak-dikenal"})}},
		{"online_transducer", map[string][]byte{"encoder.onnx": onnx(map[string]string{"decode_chunk_len": "32"}), "decoder.onnx": plain, "joiner.onnx": plain}},
		{"online_transducer", map[string][]byte{"encoder.onnx": onnx(map[string]string{"window_size": "25", "chunk_shift": "16"}), "decoder.onnx": plain, "joiner.onnx": plain}},
		{"online_paraformer", map[string][]byte{"encoder.onnx": onnx(map[string]string{"model_type": "paraformer"}), "decoder.onnx": plain}},
		{"online_zipformer", map[string][]byte{"model.onnx": onnx(map[string]string{"model_type": "zipformer2", "decode_chunk_len": "32"})}},
		{"online_nemo", map[string][]byte{"model.onnx": onnx(map[string]string{"model_type": "EncDecCTCModelBPE", "window_size": "25", "chunk_shift": "16"})}},
	} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "tokens.txt"), nil, 0o600)
		for n, b := range c.files {
			os.WriteFile(filepath.Join(dir, n), b, 0o600)
		}
		m, err := vDetect(dir)
		if c.kind == "" {
			if err == nil {
				t.Fatal("harus ditolak:", m)
			}
			continue
		}
		if err != nil || m["kind"] != c.kind {
			t.Fatal(c.kind, m, err)
		}
		for _, f := range sttFlags[c.kind] { // tiap opsi sherpa-onnx harus menunjuk file yang ada
			if _, err := os.Stat(filepath.Join(dir, gs(m[f[1]]))); gs(m[f[1]]) == "" || err != nil {
				t.Fatal(c.kind, "file", f[1], "tidak ada:", m[f[1]])
			}
		}
	}
}

func TestOnnxLepas(t *testing.T) {
	home := t.TempDir()
	old, oldRoot := DATA, ROOT
	DATA, ROOT = t.TempDir(), t.TempDir()
	defer func() { DATA, ROOT = old, oldRoot }()
	t.Setenv("HOME", home)
	bin := filepath.Join(rtDir(), "x", "bin")
	os.MkdirAll(bin, 0o700)
	os.WriteFile(filepath.Join(bin, "sherpa-onnx-offline"), []byte("#!/bin/sh\necho '{\"text\":\"hai\"}'\n"), 0o700)
	os.WriteFile(filepath.Join(bin, "sherpa-onnx-offline-tts"), []byte("#!/bin/sh\n"), 0o700)
	dl := filepath.Join(home, "unduhan")
	os.MkdirAll(dl, 0o700)
	put := func(n string) string {
		p := filepath.Join(dl, n)
		os.WriteFile(p, []byte(n), 0o600)
		return p
	}
	put("tiny-encoder.onnx")
	dec := put("tiny-decoder.int8.onnx")
	tok := put("tiny-tokens.txt")
	other := put("lain.onnx")

	// Dipilih dari bagian decoder: encoder ikut, file lain tidak disentuh.
	m, err := vAdd(context.Background(), dec)
	if err != nil || m["kind"] != "whisper" || m["voice"] != "stt" || len(ga(m["origins"])) != 2 {
		t.Fatal(m, err)
	}
	for _, p := range []string{tok, other} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("tidak boleh pindah:", p)
		}
	}
	if _, err := vRemove(gs(m["id"])); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dec, filepath.Join(dl, "tiny-encoder.onnx")} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal("tidak kembali:", p)
		}
	}
	// Satu file tanpa metadata yang dikenali: ditolak dan tetap di tempatnya.
	if _, err := vAdd(context.Background(), other); err == nil {
		t.Fatal("diterima")
	}
	if _, err := os.Stat(other); err != nil || len(vModels()) != 0 {
		t.Fatal("file tidak dikembalikan", err)
	}
	// Tanpa tokens.txt.
	os.Remove(tok)
	if _, err := vAdd(context.Background(), dec); err == nil || !strings.Contains(err.Error(), "tokens.txt") {
		t.Fatal(err)
	}
}

func TestCekPilihanFile(t *testing.T) {
	home := t.TempDir()
	old, oldRoot := DATA, ROOT
	DATA, ROOT = t.TempDir(), t.TempDir()
	defer func() { DATA, ROOT = old, oldRoot }()
	t.Setenv("HOME", home)
	put := func(dir, n string, b []byte) string {
		p := filepath.Join(home, dir, n)
		os.MkdirAll(filepath.Dir(p), 0o700)
		os.WriteFile(p, b, 0o600)
		return p
	}
	plain := []byte{0x08, 0x08, 0x3a, 0x03, 1, 2, 3} // ONNX utuh tanpa metadata sherpa
	whisper := append(append([]byte{}, plain...), onnxMetaBytes(map[string]string{"model_type": "whisper-tiny"})...)
	enc, dec := put("a", "tiny-encoder.onnx", whisper), put("b", "tiny-decoder.onnx", plain)
	tok := put("b", "tiny-tokens.txt", []byte("a 0"))
	ctc := put("c", "encoder_ctc_int8.onnx", plain)
	ctcDec := put("c", "decoder_model_int8.onnx", plain)
	say := func(ok bool, part string, paths ...string) {
		t.Helper()
		r := vCheck("stt", paths)
		if truthy(r["ok"]) != ok || !strings.Contains(gs(r["msg"]), part) {
			t.Fatal(r)
		}
	}
	say(false, `"decoder"`, enc)
	say(false, "tokens.txt", enc, dec)
	say(true, "tiny-tokens.txt", enc, dec, tok) // boleh beda folder
	say(false, "bukan ekspor sherpa-onnx", ctc)
	say(false, "bukan ekspor sherpa-onnx", ctc, ctcDec)
	say(false, "Centang file modelnya", tok)
	say(false, "satu file itu saja", put("d", "x.cact", plain), tok)
	v := put("e", "v.onnx", plain)
	if r := vCheck("tts", []string{v}); truthy(r["ok"]) || !strings.Contains(gs(r["msg"]), "v.onnx.json") {
		t.Fatal(r)
	}
}
