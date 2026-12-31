package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAppLogo(t *testing.T) {
	old := ROOT
	ROOT = t.TempDir()
	defer func() { ROOT = old }()
	get := func() (int, string) {
		w := httptest.NewRecorder()
		serve(w, "/applogo")
		return w.Code, w.Header().Get("Content-Type")
	}
	if c, _ := get(); c != 404 {
		t.Fatalf("tanpa berkas: %d", c)
	}
	put := func(s string) { os.WriteFile(filepath.Join(ROOT, "logo.img"), []byte(s), 0o644) }
	put("\x89PNG\r\n\x1a\nxxxx")
	if c, ct := get(); c != 200 || ct != "image/png" {
		t.Fatalf("png: %d %s", c, ct)
	}
	put(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)
	if c, _ := get(); c != 404 {
		t.Fatalf("svg harus ditolak: %d", c)
	}
}
