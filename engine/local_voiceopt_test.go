package main

import (
	"context"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func pb(field byte, data ...[]byte) []byte {
	var body []byte
	for _, d := range data {
		body = append(body, d...)
	}
	return append(binary.AppendUvarint([]byte{field<<3 | 2}, uint64(len(body))), body...)
}

func TestTandaBahasaDanPengaturan(t *testing.T) {
	old := DATA
	DATA = t.TempDir()
	defer func() { DATA = old }()
	m := M{"id": "x", "voice": "stt", "kind": "online_transducer", "decoder": "decoder.onnx", "tokens": "tokens.txt"}
	dir := vModelDir(m)
	os.MkdirAll(dir, 0o700)
	os.WriteFile(filepath.Join(dir, "tokens.txt"), []byte("<blk> 0\n<EN> 1\n<ID> 2\n"), 0o600)
	raw := []byte{}
	for _, v := range []float32{0, 0, 1, 1, 2, 2} { // 3 baris x 2
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(v))
	}
	tensor := pb(5, []byte{0x08, 3, 0x08, 2, 0x10, 1}, pb(8, []byte("decoder.embedding.weight")), pb(9, raw))
	onnx := pb(7, tensor)
	os.WriteFile(filepath.Join(dir, "decoder.onnx"), onnx, 0o600)

	if got := vOpt(m, "lang"); got != "id" {
		t.Fatal("bawaan model banyak bahasa harus id:", got)
	}
	auto := cloneM(m)
	auto["lang"] = ""
	if vOpt(auto, "lang") != "" {
		t.Fatal("pilihan Otomatis harus dihormati")
	}
	p, err := langDecoder(m, "id", 2)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(p)
	src, _ := os.ReadFile(filepath.Join(dir, "decoder.onnx"))
	start := len(onnx) - len(raw)
	if string(got[start:start+8]) != string(raw[16:24]) || string(got[start+8:]) != string(raw[8:]) {
		t.Fatal("baris 0 harus berisi baris tanda bahasa, lainnya tetap")
	}
	if string(src) != string(onnx) {
		t.Fatal("file asli tidak boleh berubah")
	}
	wr(vFile(), M{"models": []any{m}})
	if vSettings(context.Background(), "x", M{"threads": "999"}) == nil {
		t.Fatal("nilai di luar daftar harus ditolak")
	}
}
