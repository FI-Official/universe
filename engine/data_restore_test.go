package main

import (
	"archive/zip"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRestore(t *testing.T) {
	oldR, oldD := ROOT, DATA
	defer func() { ROOT, DATA = oldR, oldD }()
	base := t.TempDir()
	t.Setenv("HOME", base)
	ROOT = filepath.Join(base, "project", "universe")
	DATA = filepath.Join(ROOT, "data")
	put := func(f, s string) {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(f string) string { b, _ := os.ReadFile(f); return string(b) }
	mk := func(files map[string]string) string {
		p := filepath.Join(base, "c.zip")
		fh, _ := os.Create(p)
		z := zip.NewWriter(fh)
		for n, s := range files {
			w, _ := z.Create(n)
			w.Write([]byte(s))
		}
		z.Close()
		fh.Close()
		return p
	}
	stage := func(p string) (msg any) {
		defer func() { msg = recover() }()
		stageRestore(p)
		return
	}
	put(filepath.Join(DATA, "config.json"), `{"lama":1}`)
	put(filepath.Join(DATA, "runtime", "alat"), "tetap")
	web := filepath.Join(base, "project", "web")
	put(filepath.Join(web, "index.html"), "punyaku")
	os.MkdirAll(filepath.Join(base, "luar"), 0o755)
	os.Symlink(filepath.Join(base, "luar"), filepath.Join(web, "tautan"))

	// bukan cadangan: ditolak, data tidak berubah
	put(filepath.Join(base, "rusak"), "bukan zip")
	for _, p := range []string{filepath.Join(base, "rusak"), mk(map[string]string{"data/chats/a.json": "{}"})} {
		if stage(p) == nil {
			t.Fatal("harus ditolak")
		}
		applyRestore()
		if read(filepath.Join(DATA, "config.json")) != `{"lama":1}` {
			t.Fatal("data berubah padahal ditolak")
		}
	}

	if m := stage(mk(map[string]string{
		"data/config.json": `{"baru":1}`, "data/chats/a.json": "{}",
		"data/projects.json": `[{"id":"p1","name":"web","path":"/tidak/ada"},{"id":"p2","name":"universe","path":"/x"}]`,
		"data/runtime/jahat": "x", "data/chats/../runtime/jahat2": "x", "data/../../jahat3": "x", "data/asing": "x",
		"project/web/index.html": "dari cadangan", "project/web/baru.txt": "baru", "project/web/tautan/jahat4": "x",
		"project/web/../../jahat5": "x", "project/universe/engine/jahat.go": "x",
	})); m != nil {
		t.Fatal(m)
	}
	applyRestore()
	for f, want := range map[string]string{
		filepath.Join(DATA, "config.json"): `{"baru":1}`, filepath.Join(DATA, restoreOld, "config.json"): `{"lama":1}`,
		filepath.Join(DATA, "runtime", "alat"): "tetap", filepath.Join(web, "index.html"): "punyaku", filepath.Join(web, "baru.txt"): "baru",
	} {
		if got := read(f); got != want {
			t.Errorf("%s = %q, mau %q", f, got, want)
		}
	}
	if s := read(filepath.Join(DATA, "projects.json")); !strings.Contains(s, web) || strings.Contains(s, `"universe"`) {
		t.Errorf("projects.json: %s", s)
	}
	filepath.Walk(base, func(p string, _ os.FileInfo, _ error) error {
		if strings.Contains(filepath.Base(p), "jahat") || filepath.Base(p) == "asing" {
			t.Errorf("tidak boleh ada: %s", p)
		}
		return nil
	})
	applyRestore() // tanpa penanda: tidak melakukan apa-apa
	if read(filepath.Join(DATA, "config.json")) != `{"baru":1}` {
		t.Error("terpasang dua kali")
	}

	r := httptest.NewRequest("POST", "/api/restore", strings.NewReader("x"))
	r.RemoteAddr, r.Host = "192.168.1.5:9", "localhost:8787"
	r.Header.Set("Content-Type", "application/zip")
	w := httptest.NewRecorder()
	if restoreAPI(w, r); w.Code != 403 {
		t.Errorf("dari jaringan: %d", w.Code)
	}
}
