package main

import (
	"archive/zip"
	"bytes"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBackup(t *testing.T) {
	oldR, oldD, oldL := ROOT, DATA, LOOPBACK
	defer func() { ROOT, DATA, LOOPBACK = oldR, oldD, oldL }()
	base := t.TempDir()
	ROOT, LOOPBACK = filepath.Join(base, "universe"), false // server terbuka ke jaringan
	DATA = filepath.Join(ROOT, "data")
	proj := filepath.Join(base, "project", "web")
	put := func(f, s string) {
		os.MkdirAll(filepath.Dir(f), 0o755)
		if err := os.WriteFile(f, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	put(filepath.Join(DATA, "config.json"), "kunci-rahasia")
	put(filepath.Join(DATA, "models", "m.gguf"), "model")
	put(filepath.Join(DATA, "runtime", "besar"), "program")
	put(filepath.Join(DATA, "projects.json"), `[{"id":"p1","name":"web","path":"`+proj+`"}]`)
	put(filepath.Join(proj, "index.html"), "<p>")
	put(filepath.Join(proj, "node_modules", "x.js"), "x")
	os.Symlink(filepath.Join(DATA, "config.json"), filepath.Join(proj, "tautan"))
	get := func(q, remote, host, site string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/backup"+q, nil)
		r.RemoteAddr, r.Host = remote, host
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		if !backupAPI(w, r) {
			t.Fatal("tidak ditangani")
		}
		return w
	}
	for _, c := range [][3]string{{"192.168.1.5:9", "localhost:8787", "same-origin"}, {"127.0.0.1:9", "jahat.example", "same-origin"}, {"127.0.0.1:9", "localhost:8787", "cross-site"}} {
		if w := get("", c[0], c[1], c[2]); w.Code != 403 || bytes.Contains(w.Body.Bytes(), []byte("kunci-rahasia")) {
			t.Fatalf("%v harus ditolak: %d", c, w.Code)
		}
	}
	w := get("", "127.0.0.1:9", "localhost:8787", "same-origin")
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, f := range z.File {
		r, _ := f.Open()
		b, _ := io.ReadAll(r)
		got[f.Name] = string(b)
	}
	for n, v := range map[string]string{"data/config.json": "kunci-rahasia", "data/models/m.gguf": "model", "project/web/index.html": "<p>"} {
		if got[n] != v {
			t.Errorf("%s = %q", n, got[n])
		}
	}
	for _, n := range []string{"data/runtime/besar", "project/web/node_modules/x.js", "project/web/tautan"} {
		if _, ok := got[n]; ok {
			t.Errorf("%s tidak boleh ikut", n)
		}
	}
	if got["BACA-SAYA.txt"] == "" || len(got) != 5 {
		t.Errorf("isi: %d berkas", len(got))
	}
}
