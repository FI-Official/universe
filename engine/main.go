// Universe AI: titik masuk (menggantikan index.js). Satu binary Go melayani UI (public/) dan seluruh API secara langsung,
// tanpa Node dan tanpa proses perantara. Jalankan: sh start.sh   atau   engine/universe-engine
package main

import (
	"os"
	"path/filepath"
)

// rootDir: folder proyek (berisi public/). Urutan: UNIVERSE_ROOT, folder induk dari engine/ tempat binary berada, folder kerja.
func rootDir() string {
	if r := os.Getenv("UNIVERSE_ROOT"); r != "" {
		a, _ := filepath.Abs(r)
		return a
	}
	has := func(d string) bool { _, err := os.Stat(filepath.Join(d, "public", "index.html")); return err == nil }
	if exe, err := os.Executable(); err == nil {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		for _, d := range []string{filepath.Dir(filepath.Dir(exe)), filepath.Dir(exe)} {
			if has(d) {
				return d
			}
		}
	}
	wd, _ := os.Getwd()
	for _, d := range []string{wd, filepath.Dir(wd)} {
		if has(d) {
			return d
		}
	}
	return wd
}

func main() {
	ROOT = rootDir()
	PUB, LOGO = filepath.Join(ROOT, "public"), filepath.Join(ROOT, "logo")
	start()
}
