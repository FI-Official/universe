package search

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearch(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "a.json"), []byte(`{"id":"a","title":"Halo","messages":[{"content":"Kucing LUCU"}]}`), 0o600)
	os.WriteFile(filepath.Join(d, "b.json"), []byte(`{"id":"b","title":"x","messages":[{"content":"anjing"}]}`), 0o600)
	os.WriteFile(filepath.Join(d, "rusak.json"), []byte(`{`), 0o600)
	if r := Search(d, "kucing"); len(r) != 1 || r[0] != "a" {
		t.Fatalf("search: %v", r)
	}
}

func TestSearchArrayContentAndBadFiles(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "a.json"), []byte(`{"id":"a","title":"t","messages":[{"content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,AAAA"}},{"type":"text","text":"Gambar Kucing Oranye"}]}]}`), 0o600)
	os.WriteFile(filepath.Join(d, "b.json"), []byte(`{"id":"b","title":"t","messages":[{"content":"ada \"kutipan\" di sini"}]}`), 0o600)
	os.WriteFile(filepath.Join(d, "c.json"), []byte(`{"id":"c","title":"t","messages":[{"content":null},{"role":"x"}]}`), 0o600)
	os.WriteFile(filepath.Join(d, "d.json"), []byte(`bukan json`), 0o600)
	if r := Search(d, "kucing oranye"); len(r) != 1 || r[0] != "a" {
		t.Fatalf("array: %v", r)
	}
	if r := Search(d, `"kutipan"`); len(r) != 1 || r[0] != "b" { // QUERY berisi tanda kutip: lewat jalur tanpa saringan awal
		t.Fatalf("kutipan: %v", r)
	}
	if r := Search(d, "aaaa"); len(r) != 0 { // isi base64 bukan teks yang dicari
		t.Fatalf("base64 ikut tercari: %v", r)
	}
	if r := Search(d, "zzz"); len(r) != 0 {
		t.Fatalf("kosong: %v", r)
	}
}

func TestWorkersBounded(t *testing.T) {
	if n := workers(); n < 1 || n > 4 {
		t.Fatalf("workers=%d", n)
	}
}
