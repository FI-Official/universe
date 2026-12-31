package main

import (
	"regexp"
	"sync"
	"time"
)

// ---------- scan ----------
// Scan semua model satu per satu di server, jadi tetap jalan walau browser ditutup. Hasil ditulis ke config.json paling cepat tiap 2 detik.
type scanState struct {
	Running  bool     `json:"running"`
	Stop     bool     `json:"stop"`
	Provider string   `json:"provider"`
	Total    int      `json:"total"`
	Done     int      `json:"done"`
	Current  string   `json:"current"`
	Ok       int      `json:"ok"`
	Free     int      `json:"free"`
	Missing  []string `json:"missing"`
	Error    string   `json:"error"`
	At       int64    `json:"at"`
}

var (
	SC   = scanState{Missing: []string{}}
	scMu sync.Mutex
	scTm sync.Mutex
)

func flushScan() {
	scTm.Lock()
	if scanT != nil {
		scanT.Stop()
		scanT = nil
	}
	scTm.Unlock()
	wr(CFGF, cfg())
}
func pendingScan() bool { scTm.Lock(); defer scTm.Unlock(); return scanT != nil }

func scanAll(pid string, list []M) {
	scMu.Lock()
	SC = scanState{Running: true, Provider: pid, Total: len(list), Missing: []string{}, At: now()}
	scMu.Unlock()
	miss := []string{}
	seen := map[string]bool{}
	for _, it := range list {
		scMu.Lock()
		stop := SC.Stop
		scMu.Unlock()
		if stop {
			break
		}
		id, kind := gs(it["id"]), gs(it["kind"])
		scMu.Lock()
		SC.Current = id
		scMu.Unlock()
		var rr M
		if err := try(func() { rr = scanModel(M{"provider": pid, "model": id, "kind": kind}) }); err != nil {
			rr = M{"at": now(), "ok": false, "kind": "error", "err": err.Error()}
		}
		for _, x := range ga(rr["missing"]) {
			if s := gs(x); !seen[s] {
				seen[s] = true
				miss = append(miss, s)
			}
		}
		if regexp.MustCompile(`HTTP 401\b`).MatchString(gs(rr["err"])) {
			scMu.Lock()
			SC.Error = "API key ditolak (401). Periksa API key provider lalu scan lagi."
			scMu.Unlock()
			break // key salah bukan bukti model berbayar
		}
		if !truthy(rr["skipped"]) {
			setScan(pid, id, rr)
			scTm.Lock()
			if scanT == nil {
				scanT = time.AfterFunc(2*time.Second, func() { safe(flushScan) })
			}
			scTm.Unlock()
			if truthy(rr["ok"]) {
				scMu.Lock()
				SC.Ok++
				if rr["free"] == true || rr["free"] == "limited" {
					SC.Free++
				}
				scMu.Unlock()
			}
		}
		scMu.Lock()
		SC.Done++
		SC.Missing = append([]string{}, miss...)
		scMu.Unlock()
	}
	if pendingScan() {
		flushScan()
	}
	scMu.Lock()
	SC.Running = false
	SC.Current = ""
	scMu.Unlock()
}
