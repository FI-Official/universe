// Package search mencari teks di riwayat chat (berkas JSON per chat) secara paralel dan terbatas.
package search

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// workers: jumlah pekerja paralel, paling banyak 4 (HP berinti sedikit dan RAM terbatas).
func workers() int {
	n := runtime.NumCPU()
	if n > 4 {
		n = 4
	}
	if n < 1 {
		n = 1
	}
	return n
}

// contentText mengambil teks dari isi pesan: string biasa, atau array bagian ({"type":"text","text":...}) seperti format multimodal.
// Bagian non-teks (gambar, suara, berkas base64) dilewati: tidak ada yang bisa dicari di dalamnya.
func contentText(c any) string {
	switch v := c.(type) {
	case string:
		return v
	case []any:
		var parts []string
		for _, p := range v {
			switch x := p.(type) {
			case string:
				parts = append(parts, x)
			case map[string]any:
				if t, ok := x["text"].(string); ok {
					parts = append(parts, t)
				}
			}
		}
		return strings.Join(parts, "\n")
	}
	return ""
}

// Search mengembalikan id chat di dir (berkas *.json) yang judul atau isinya memuat q (tanpa membedakan huruf besar/kecil).
func Search(dir, q string) []string {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	q = strings.ToLower(q)
	plain := !strings.ContainsAny(q, "\"\\") && !strings.ContainsFunc(q, func(r rune) bool { return r < 0x20 })
	var mu sync.Mutex
	out := []string{}
	var wg sync.WaitGroup
	sem := make(chan struct{}, workers())
	for _, f := range files {
		wg.Add(1)
		sem <- struct{}{}
		go func(f string) {
			defer func() { <-sem; wg.Done() }()
			b, err := os.ReadFile(f)
			if err != nil {
				fmt.Fprintln(os.Stderr, "lewati", filepath.Base(f)+":", err)
				return
			}
			// saringan awal: teks mentah tanpa QUERY pasti tidak cocok (hanya berlaku bila QUERY tidak berisi karakter yang di-escape JSON)
			if plain && !bytes.Contains(bytes.ToLower(b), []byte(q)) {
				return
			}
			var c struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Messages []struct {
					Content any `json:"content"`
				} `json:"messages"`
			}
			if err := json.Unmarshal(b, &c); err != nil || c.ID == "" {
				fmt.Fprintln(os.Stderr, "lewati", filepath.Base(f)+": bukan chat yang valid")
				return
			}
			var sb strings.Builder
			sb.WriteString(c.Title + "\n")
			for i, m := range c.Messages {
				if i > 0 {
					sb.WriteByte('\n')
				}
				sb.WriteString(contentText(m.Content))
			}
			if strings.Contains(strings.ToLower(sb.String()), q) {
				mu.Lock()
				out = append(out, c.ID)
				mu.Unlock()
			}
		}(f)
	}
	wg.Wait()
	return out
}
