// Package projects memindai struktur folder proyek Incode.
package projects

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Node: satu entri pohon. Folder selalu memuat "kids" (bisa kosong), berkas tidak, sama dengan versi JS.
type Node struct {
	Name string  `json:"name"`
	Dir  bool    `json:"dir,omitempty"`
	Kids *[]Node `json:"kids,omitempty"`
}

var skip = map[string]bool{"node_modules": true, ".git": true, "__pycache__": true, ".cache": true, ".venv": true}

// Tree memindai dir sedalam depth tingkat, paling banyak max entri, tanpa folder yang dilewati dan tanpa jalur di bawah forbid.
func Tree(dir string, depth, max int, forbid []string) []Node {
	n := 0
	return walk(dir, depth, &n, max, forbid)
}

func walk(dir string, depth int, n *int, max int, forbid []string) []Node {
	es, err := os.ReadDir(dir)
	if err != nil {
		return []Node{}
	}
	keep := es[:0]
	for _, e := range es {
		p := filepath.Join(dir, e.Name())
		bad := skip[e.Name()]
		for _, f := range forbid {
			if p == f || strings.HasPrefix(p, f+string(os.PathSeparator)) {
				bad = true
			}
		}
		if !bad {
			keep = append(keep, e)
		}
	}
	sort.SliceStable(keep, func(i, j int) bool {
		a, b := keep[i], keep[j]
		if a.IsDir() != b.IsDir() {
			return a.IsDir()
		}
		la, lb := strings.ToLower(a.Name()), strings.ToLower(b.Name())
		if la != lb {
			return la < lb
		}
		return a.Name() < b.Name()
	})
	out := []Node{}
	for _, e := range keep {
		if *n >= max {
			*n++
			continue
		}
		*n++
		if e.IsDir() {
			k := []Node{}
			if depth > 0 {
				k = walk(filepath.Join(dir, e.Name()), depth-1, n, max, forbid)
			}
			out = append(out, Node{Name: e.Name(), Dir: true, Kids: &k})
		} else {
			out = append(out, Node{Name: e.Name()})
		}
	}
	return out
}
