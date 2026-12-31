// Model Suara→Teks .cact (Cactus Whistle, mis. ArboASR) lewat mesin Cactus WebAssembly yang dijalankan Node.js.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

//go:embed local_cactus_run.js
var cactRunJS []byte

// Mesin dikunci ke satu commit. Isinya dicocokkan dulu dengan sidik jari, karena akan dijalankan node.
var cactURL = "https://raw.githubusercontent.com/ARBO-TEAM/arbo-asr-id-demo/c1b18e32446465d07d0af732e49df42e8f2d3269/"

var cactFiles = []struct{ src, name, sum string }{
	{"cactus.js", "cactus.cjs", "707341e44776ab0eb8dfc8f6a579ed5ac41e2ffc6419a18012f61619a6dfc70c"},
	{"cactus.wasm", "cactus.wasm", "6fb6cb41145cd51fd8af97644cd684fbdd434d4d3ce261881df58cbaef5b67f7"},
}

func cactDir() string { return filepath.Join(DATA, "runtime", "cactus") }

func cactReady() bool {
	for _, f := range cactFiles {
		if _, err := os.Stat(filepath.Join(cactDir(), f.name)); err != nil {
			return false
		}
	}
	return whichBin("node") != ""
}

func cactInstall(ctx context.Context, log io.Writer) error {
	tmp := cactDir() + ".tmp"
	os.RemoveAll(tmp)
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		return err
	}
	for _, f := range cactFiles {
		fmt.Fprintf(log, "Mengunduh %s\n", cactURL+f.src)
		req, err := http.NewRequestWithContext(ctx, "GET", cactURL+f.src, nil)
		if err != nil {
			return err
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
		res.Body.Close()
		if err != nil {
			return err
		}
		if res.StatusCode != 200 {
			return fmt.Errorf("unduhan gagal: HTTP %d", res.StatusCode)
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != f.sum {
			return errors.New("file mesin Cactus tidak cocok dengan sidik jarinya")
		}
		if err := os.WriteFile(filepath.Join(tmp, f.name), b, 0o600); err != nil {
			return err
		}
	}
	os.RemoveAll(cactDir())
	return os.Rename(tmp, cactDir())
}

// cactRun mentranskripsi file WAV in. tmp adalah folder kerja sementara milik pemanggil.
func cactRun(ctx context.Context, m M, tmp, in string) (string, error) {
	if !cactReady() {
		return "", errors.New("mesin Cactus belum terpasang. Buka Pengaturan > Model lokal > Tambah model lokal > Suara → Teks (.cact)")
	}
	run := filepath.Join(tmp, "run.cjs")
	if err := os.WriteFile(run, cactRunJS, 0o600); err != nil {
		return "", err
	}
	model := filepath.Join(vDir(), filepath.Base(gs(m["id"])), gs(m["model"]))
	out, err := voiceExec(ctx, "cactus", nil, whichBin("node"), run, filepath.Join(cactDir(), "cactus.cjs"), model, in, gs(m["lang"]))
	if err != nil {
		return "", err
	}
	return sherpaText(out)
}

// vAddCact: file .cact dipindahkan (mv) ke data Universe AI, seperti GGUF. Dikembalikan bila gagal dicoba.
func vAddCact(ctx context.Context, p string, size int64) (M, error) {
	if !cactReady() {
		return nil, errors.New("unduh mesin Cactus dulu")
	}
	if size > 512<<20 {
		return nil, errors.New("file .cact ini terlalu besar untuk model suara-ke-teks")
	}
	src, err := fmSource(p)
	if err != nil {
		return nil, err
	}
	if !sameDev(src, vDir()) && diskFree(vDir()) < uint64(size)+100<<20 {
		return nil, errors.New("ruang penyimpanan Termux tidak cukup")
	}
	weights, err := os.ReadFile(src)
	if err != nil {
		return nil, err
	}
	lang := "" // otomatis, kecuali model memang punya token bahasa Indonesia
	if bytes.Contains(weights, []byte("<|id|>")) {
		lang = "id"
	}
	id := vID(strings.TrimSuffix(filepath.Base(src), filepath.Ext(src)))
	dir := filepath.Join(vDir(), id)
	if err := os.Mkdir(dir, 0o700); err != nil {
		return nil, err
	}
	m := M{"id": id, "voice": "stt", "kind": "cactus", "from": "cact", "model": "model.cact", "origin": src, "size": float64(size), "lang": lang}
	if err := sysCmd("mv", "-n", "--", src, filepath.Join(dir, "model.cact")); err != nil {
		os.Remove(dir)
		return nil, err
	}
	if err := vTest(ctx, m); err != nil {
		if back := cactGiveBack(m, src); back != nil {
			return nil, back
		}
		return nil, errors.New("file .cact ini tidak bisa dipakai sebagai model Suara→Teks. Rinciannya ada di log.")
	}
	return m, nil
}

// cactGiveBack memindahkan model.cact ke dst lalu membuang foldernya bila sudah kosong.
func cactGiveBack(m M, dst string) error {
	dir := filepath.Join(vDir(), filepath.Base(gs(m["id"])))
	model := filepath.Join(dir, "model.cact")
	if _, err := os.Stat(model); err == nil {
		if err := sysCmd("mv", "-n", "--", model, dst); err != nil {
			return err
		}
	}
	os.Remove(dir)
	return nil
}
