package main

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// node dan mesin Cactus ditiru; transkripsi asli diuji terpisah dengan model sungguhan.
func TestCactRoundTrip(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	old, oldRoot := DATA, ROOT
	DATA, ROOT = t.TempDir(), t.TempDir()
	defer func() { DATA, ROOT = old, oldRoot }()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	// argumen: run.cjs cactus.cjs model audio bahasa
	os.WriteFile(filepath.Join(bin, "node"), []byte("#!/bin/sh\ngrep -q BAGUS \"$3\" || exit 1\necho \"{\\\"text\\\":\\\"halo $5\\\"}\"\n"), 0o700)
	os.MkdirAll(cactDir(), 0o700)
	for _, f := range cactFiles {
		os.WriteFile(filepath.Join(cactDir(), f.name), []byte("x"), 0o600)
	}
	good, bad := filepath.Join(home, "arbo.cact"), filepath.Join(home, "rusak.cact")
	data := []byte("BAGUS <|id|>")
	os.WriteFile(good, data, 0o600)
	os.WriteFile(bad, []byte("sampah"), 0o600)

	if _, err := vAdd(context.Background(), bad); err == nil {
		t.Fatal("model rusak diterima")
	}
	if got, err := os.ReadFile(bad); err != nil || string(got) != "sampah" || len(vModels()) != 0 {
		t.Fatal("file rusak tidak dikembalikan", err)
	}
	m, err := vAdd(context.Background(), good)
	if err != nil || m["kind"] != "cactus" || m["lang"] != "id" {
		t.Fatal(m, err)
	}
	wav := append([]byte("RIFF"), make([]byte, 60)...)
	if s, err := vListen(context.Background(), gs(m["id"]), wav); err != nil || s != "halo id" {
		t.Fatal(s, err)
	}
	if moved, err := vRemove(gs(m["id"])); err != nil || moved == "" {
		t.Fatal(moved, err)
	}
	if got, err := os.ReadFile(good); err != nil || !bytes.Equal(got, data) {
		t.Fatal("file asli tidak kembali", err)
	}
}

// Mesin yang isinya berbeda dari yang dikunci tidak boleh terpasang, karena akan dijalankan node.
func TestCactInstallTolakIsiLain(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("bukan mesin asli")) }))
	defer s.Close()
	old, oldURL := DATA, cactURL
	DATA, cactURL = t.TempDir(), s.URL+"/"
	defer func() { DATA, cactURL = old, oldURL }()
	if err := cactInstall(context.Background(), io.Discard); err == nil {
		t.Fatal("diterima")
	}
	if _, err := os.Stat(cactDir()); err == nil {
		t.Fatal("ada sisa pasang")
	}
}
