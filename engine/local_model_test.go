package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
)

func tinyGGUF(arch string) []byte {
	var b bytes.Buffer
	le := func(v any) { binary.Write(&b, binary.LittleEndian, v) }
	str := func(s string) { le(uint64(len(s))); b.WriteString(s) }
	b.WriteString("GGUF")
	le(uint32(3))
	le(uint64(0))
	le(uint64(5))
	str("general.architecture")
	le(uint32(8))
	str(arch)
	str("tokenizer.ggml.tokens")
	le(uint32(9))
	le(uint32(8))
	le(uint64(2))
	str("a")
	str("b")
	for k, v := range map[string]uint32{".context_length": 32768, ".block_count": 18, ".attention.head_count": 4} {
		str(arch + k)
		le(uint32(4))
		le(v)
	}
	return b.Bytes()
}

func TestGGUF(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m.gguf")
	os.WriteFile(p, tinyGGUF("gemma3"), 0o600)
	g, err := ggufRead(p)
	if err != nil || g.Arch != "gemma3" || g.Ctx != 32768 || g.Layers != 18 {
		t.Fatal(g, err)
	}
	full := tinyGGUF("gemma3")
	for _, b := range [][]byte{nil, []byte("GGUF"), full[:len(full)-3], append([]byte("GGUF\x03\x00\x00\x00"), bytes.Repeat([]byte{0xff}, 40)...)} {
		os.WriteFile(p, b, 0o600)
		if _, err := ggufRead(p); err == nil {
			t.Fatal("file rusak harus ditolak", len(b))
		}
	}
}

func TestFit(t *testing.T) {
	const gb = 1 << 30
	for _, c := range []struct {
		need, total, avail float64
		want               string
	}{{1 * gb, 8 * gb, 4 * gb, "sanggup"}, {3.5 * gb, 8 * gb, 4 * gb, "mepet"}, {7 * gb, 8 * gb, 3 * gb, "tidak"}, {gb, 0, 0, "mepet"}} {
		if v, _ := lmVerdict(c.need, c.total, c.avail); v != c.want {
			t.Fatal(c, v)
		}
	}
}

func TestFileGuard(t *testing.T) {
	base := realPath(t.TempDir())
	home, app := filepath.Join(base, "home"), filepath.Join(base, "home", "universe")
	data := filepath.Join(app, "data")
	os.MkdirAll(data, 0o700)
	os.MkdirAll(filepath.Join(home, "a"), 0o755)
	os.MkdirAll(filepath.Join(home, "b"), 0o755)
	os.WriteFile(filepath.Join(home, "a", "f"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(home, "b", "f"), []byte("lama"), 0o600)
	os.WriteFile(filepath.Join(data, "config.json"), []byte("k"), 0o600)
	os.Symlink(data, filepath.Join(home, "pintas"))
	t.Setenv("HOME", home)
	oldD, oldR := DATA, ROOT
	DATA, ROOT = data, app
	defer func() { DATA, ROOT = oldD, oldR }()

	for _, p := range []string{"", "a/f", "/etc/passwd", home + "/../..", data, data + "/config.json", home + "/pintas/config.json"} {
		if _, err := fmResolve(p, true); err == nil {
			t.Fatal("harus ditolak:", p)
		}
	}
	bad := [][4]string{{"move", app, home + "/a", ""}, {"delete", home, "", ""}, {"copy", data + "/config.json", home + "/a", ""},
		{"move", home + "/a/f", data, ""}, {"move", home + "/a/f", app, ""}, {"move", home + "/a/f", home + "/b", ""}, // terakhir: tidak menimpa
		{"rename", home + "/a/f", "", "../x"}, {"mkdir", "", "/etc", "x"}, {"delete", home + "/a", "", ""}} // folder berisi
	for _, c := range bad {
		if _, err := fmOp(c[0], c[1], c[2], c[3]); err == nil {
			t.Fatal("harus ditolak:", c)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(home, "b", "f")); string(b) != "lama" {
		t.Fatal("file tujuan tertimpa")
	}
	if _, err := fmOp("copy", home+"/a", home+"/b", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := fmOp("move", home+"/a/f", home+"/b/a", ""); err == nil {
		t.Fatal("tujuan sudah ada")
	}
	if _, err := fmOp("rename", home+"/a/f", "", "g"); err != nil {
		t.Fatal(err)
	}
	if _, err := fmOp("delete", home+"/a/g", "", ""); err != nil {
		t.Fatal(err)
	}
	// menghapus tautan hanya menghapus tautannya, bukan folder data
	if _, err := fmOp("delete", home+"/pintas", "", ""); err == nil {
		if _, e := os.Stat(filepath.Join(data, "config.json")); e != nil {
			t.Fatal("data ikut terhapus")
		}
	}
}
