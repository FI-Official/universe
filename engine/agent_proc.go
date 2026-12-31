package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// ---------- proses ----------
var (
	liveMu sync.Mutex
	BG     = map[int]bool{} // proses latar (server) yang sengaja dibiarkan hidup; dimatikan saat Universe AI berhenti
	LIVE   = map[int]bool{} // semua proses yang sedang berjalan (bukan hanya yang dilepas ke latar): tidak boleh yatim saat Universe AI berhenti
)

func killGrp(pid int) {
	if syscall.Kill(-pid, syscall.SIGKILL) != nil {
		syscall.Kill(pid, syscall.SIGKILL)
	}
}
func killAll() {
	liveMu.Lock()
	defer liveMu.Unlock()
	for p := range BG {
		killGrp(p)
	}
	for p := range LIVE {
		killGrp(p)
	}
}
func onSignal(f func()) {
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() { <-ch; f() }()
}

var reReady = regexp.MustCompile(`(?i)(listening|running|serving|started|ready|available)\b[^\n]{0,80}(https?://|localhost|127\.0\.0\.1|0\.0\.0\.0|:\d{2,5})|Local:\s+http|Serving HTTP on|Ctrl[-+]C to (quit|stop)|Press CTRL\+C`)

type shOpt struct {
	idle   int // detik tanpa keluaran yang dianggap macet
	server bool
	live   func(string)
}
type shRes struct {
	code *int
	out  string
	why  string
	bg   bool
	pid  int
}

func sigName(s syscall.Signal) string {
	switch s {
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGPIPE:
		return "SIGPIPE"
	case syscall.SIGABRT:
		return "SIGABRT"
	}
	return "SIG" + strconv.Itoa(int(s))
}
func ip(i int) *int { return &i }

// sh: jalankan proses dalam grupnya sendiri (waktu habis/stop mematikan semua anak proses, bukan hanya sh).
func sh(file string, args []string, cwd string, sig context.Context, ms time.Duration, o shOpt) shRes {
	cmd := exec.Command(file, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "TERM=dumb", "CI=1", "DEBIAN_FRONTEND=noninteractive", "NO_COLOR=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	pr, pw, err := os.Pipe()
	if err != nil {
		return shRes{out: "\n" + err.Error()}
	}
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pr.Close()
		pw.Close()
		return shRes{out: "\n" + err.Error()}
	}
	pw.Close()
	pid := cmd.Process.Pid
	liveMu.Lock()
	LIVE[pid] = true
	liveMu.Unlock()
	var mu sync.Mutex
	var outB []byte
	seen := time.Now()
	armed := false
	readyC := make(chan struct{}, 1)
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		buf := make([]byte, 8192)
		for {
			n, err := pr.Read(buf)
			if n > 0 {
				mu.Lock()
				outB = append(outB, buf[:n]...)
				seen = time.Now()
				if len(outB) > 200000 {
					outB = append([]byte(nil), outB[len(outB)-100000:]...)
				}
				cur := string(outB)
				arm := o.server && !armed && reReady.MatchString(cur)
				if arm {
					armed = true
				}
				mu.Unlock()
				if o.live != nil {
					o.live(cur)
				}
				if arm {
					readyC <- struct{}{}
				}
			}
			if err != nil {
				return
			}
		}
	}()
	exitC := make(chan *os.ProcessState, 1)
	go func() { st, _ := cmd.Process.Wait(); exitC <- st }()
	why := ""
	stop := func(r string) {
		if why == "" {
			why = r
		}
		killGrp(pid)
	}
	timeout := time.NewTimer(ms)
	defer timeout.Stop()
	var tick <-chan time.Time
	if o.idle > 0 {
		t := time.NewTicker(2 * time.Second)
		defer t.Stop()
		tick = t.C
	}
	var srvC <-chan time.Time
	var sigC <-chan struct{}
	if sig != nil {
		sigC = sig.Done()
	}
	output := func() string { mu.Lock(); defer mu.Unlock(); return string(outB) }
	for {
		select {
		case <-sigC:
			stop("dihentikan")
			sigC = nil
		case <-timeout.C:
			stop(fmt.Sprintf("waktu habis %d dtk", int(math.Round(ms.Seconds()))))
		case <-tick:
			mu.Lock()
			idle := time.Since(seen) > time.Duration(o.idle)*time.Second
			mu.Unlock()
			if idle {
				stop(fmt.Sprintf("tidak ada keluaran %d dtk", o.idle))
			}
		case <-readyC:
			srvC = time.After(1500 * time.Millisecond) // masih hidup 1,5 detik sesudah "siap": itu server
		case <-srvC:
			liveMu.Lock()
			BG[pid] = true
			liveMu.Unlock()
			go func() {
				<-exitC
				liveMu.Lock()
				delete(BG, pid)
				delete(LIVE, pid)
				liveMu.Unlock()
			}()
			return shRes{code: ip(0), out: output(), why: why, bg: true, pid: pid}
		case st := <-exitC:
			select {
			case <-readerDone:
			case <-time.After(150 * time.Millisecond): // proses latar yang masih memegang pipa tidak boleh membuat kita menunggu
			}
			var code *int
			if ws, ok := st.Sys().(syscall.WaitStatus); ok {
				if ws.Signaled() {
					if why == "" {
						why = "dihentikan sinyal " + sigName(ws.Signal()) + "; bila perintah memakai pkill -f atau kill, pastikan tidak mematikan shell-nya sendiri"
					}
				} else {
					code = ip(ws.ExitStatus())
				}
			}
			liveMu.Lock()
			delete(LIVE, pid)
			liveMu.Unlock()
			pr.Close()
			return shRes{code: code, out: output(), why: why, pid: pid}
		}
	}
}

func shSimple(file string, args []string, cwd string, sig context.Context, ms time.Duration) shRes {
	return sh(file, args, cwd, sig, ms, shOpt{})
}

var _ = filepath.Join
