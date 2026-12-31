// Transkripsi langsung (kata demi kata) untuk model streaming, dan peredam bising sebelum transkripsi.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// ---------- peredam bising (GTCRN, 0,5 MB) ----------
var gtcrnURL = "https://github.com/k2-fsa/sherpa-onnx/releases/download/speech-enhancement-models/gtcrn_simple.onnx"
var gtcrnSHA = "e77603ac0c23dac3227dd2d7135b3a585cbee2679048aecfa886657d3ae1b534"
var gtcrnMu sync.Mutex

func gtcrnModel(ctx context.Context) (string, error) {
	gtcrnMu.Lock()
	defer gtcrnMu.Unlock()
	p := filepath.Join(DATA, "runtime", "gtcrn_simple.onnx")
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", gtcrnURL, nil)
	if err != nil {
		return "", err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if sum := sha256.Sum256(b); res.StatusCode != 200 || hex.EncodeToString(sum[:]) != gtcrnSHA {
		return "", errors.New("unduhan peredam bising tidak cocok")
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return "", err
	}
	return p, os.Rename(p+".tmp", p)
}

// vClean meredam bising. Bila gagal, audio asli dipakai: transkripsi tidak boleh ikut gagal.
func vClean(ctx context.Context, wav []byte) []byte {
	out, err := func() ([]byte, error) {
		model, err := gtcrnModel(ctx)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(vDir(), 0o700); err != nil {
			return nil, err
		}
		tmp, err := os.MkdirTemp(vDir(), ".run-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(tmp)
		in, out := filepath.Join(tmp, "in.wav"), filepath.Join(tmp, "out.wav")
		if err := os.WriteFile(in, wav, 0o600); err != nil {
			return nil, err
		}
		if _, err := sherpaRun(ctx, "sherpa-onnx-offline-denoiser", "--speech-denoiser-gtcrn-model="+model, "--input-wav="+in, "--output-wav="+out); err != nil {
			return nil, err
		}
		return os.ReadFile(out)
	}()
	if err != nil {
		dlog("denoise", M{"err": err.Error()})
		return wav
	}
	return out
}

// ---------- server streaming ----------
const liveIdle = 3 * time.Minute // memuat ulang model besar di HP bisa 20 detik

var live struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	id    string
	port  string
	exit  chan struct{}
	users int
	timer *time.Timer
}

// liveKill dipanggil dengan live.mu terkunci.
func liveKill() {
	if live.cmd != nil {
		live.cmd.Process.Kill()
		<-live.exit
		live.cmd, live.id = nil, ""
	}
}

func liveStop() {
	live.mu.Lock()
	defer live.mu.Unlock()
	liveKill()
}

// liveAcquire memastikan server streaming model id hidup. Model tetap di memori selama dipakai dan liveIdle sesudahnya.
// Catatan: program sherpa-onnx ini tidak punya opsi alamat (selalu 0.0.0.0), karena itu umurnya dibuat pendek.
func liveAcquire(ctx context.Context, id string) (port string, release func(), err error) {
	m, err := vUse(id, "stt")
	if err != nil {
		return "", nil, err
	}
	if !strings.HasPrefix(gs(m["kind"]), "online_") {
		return "", nil, errors.New("model ini bukan model streaming")
	}
	live.mu.Lock()
	defer live.mu.Unlock() // permintaan lain menunggu selama model dimuat
	if live.cmd != nil {
		select {
		case <-live.exit:
			live.cmd = nil
		default:
		}
	}
	if live.cmd == nil || live.id != id {
		liveKill()
		if err := liveStart(ctx, m); err != nil {
			liveKill()
			return "", nil, err
		}
	}
	live.users++
	if live.timer != nil {
		live.timer.Stop()
	}
	return live.port, func() {
		live.mu.Lock()
		defer live.mu.Unlock()
		if live.users--; live.users == 0 {
			live.timer = time.AfterFunc(liveIdle, func() {
				live.mu.Lock()
				defer live.mu.Unlock()
				if live.users == 0 {
					liveKill()
				}
			})
		}
	}, nil
}

func liveStart(ctx context.Context, m M) error {
	bin := sherpaBin("sherpa-onnx-online-websocket-server")
	if bin == "" {
		return errors.New("runtime suara belum terpasang")
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	port := strconv.Itoa(ln.Addr().(*net.TCPAddr).Port)
	ln.Close()
	args := append([]string{"--port=" + port, "--log-file=" + os.DevNull, "--num-work-threads=1", "--num-io-threads=1", "--max-batch-size=1"}, sttArgs(m)...)
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), sherpaEnv(bin))
	log := &tailBuf{}
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} // mati bersama Universe AI
	exit, started := make(chan struct{}), make(chan error, 1)
	go func() {
		runtime.LockOSThread() // Pdeathsig mengikuti thread pembuat
		err := cmd.Start()
		started <- err
		if err == nil {
			cmd.Wait()
		}
		close(exit)
	}()
	if err := <-started; err != nil {
		return err
	}
	live.cmd, live.id, live.port, live.exit, live.users = cmd, gs(m["id"]), port, exit, 0
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline) && ctx.Err() == nil; {
		if c, err := net.Dial("tcp", "127.0.0.1:"+port); err == nil {
			c.Close()
			return nil
		}
		select {
		case <-exit:
			dlog("live-stt", M{"err": "server berhenti", "out": clipS(log.String(), 2000)})
			return errors.New("model streaming gagal dimuat. Rinciannya ada di log.")
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("model streaming terlalu lama dimuat")
}

// liveProxy meneruskan WebSocket browser ke server streaming.
func liveProxy(w http.ResponseWriter, r *http.Request, id string) {
	port, release, err := liveAcquire(r.Context(), id)
	if err != nil {
		send(w, M{"error": err.Error()}, 400)
		return
	}
	defer release()
	httputil.NewSingleHostReverseProxy(&url.URL{Scheme: "http", Host: "127.0.0.1:" + port}).ServeHTTP(w, r)
}
