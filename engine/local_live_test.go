package main

import (
	"context"
	"testing"
)

func TestPeredamDanLive(t *testing.T) {
	old, url := DATA, gtcrnURL
	DATA, gtcrnURL = t.TempDir(), "http://127.0.0.1:1/x" // unduhan pasti gagal
	defer func() { DATA, gtcrnURL = old, url }()
	if got := vClean(context.Background(), []byte("asli")); string(got) != "asli" {
		t.Fatal("peredam gagal harus mengembalikan audio asli")
	}
	wr(vFile(), M{"models": []any{M{"id": "a", "voice": "stt", "kind": "whisper"}}})
	if _, _, err := liveAcquire(context.Background(), "a"); err == nil {
		t.Fatal("model offline tidak boleh dijalankan sebagai server streaming")
	}
}
