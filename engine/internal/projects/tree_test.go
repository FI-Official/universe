package projects

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestTree(t *testing.T) {
	p := t.TempDir()
	os.MkdirAll(filepath.Join(p, "src"), 0o700)
	os.MkdirAll(filepath.Join(p, "node_modules"), 0o700)
	os.WriteFile(filepath.Join(p, "z.txt"), nil, 0o600)
	os.WriteFile(filepath.Join(p, "src", "m.js"), nil, 0o600)
	tr := Tree(p, 8, 3000, nil)
	if len(tr) != 2 || tr[0].Name != "src" || !tr[0].Dir || (*tr[0].Kids)[0].Name != "m.js" || tr[1].Name != "z.txt" {
		t.Fatalf("tree: %+v", tr)
	}
	if tr = Tree(p, 8, 1, nil); len(tr) != 1 {
		t.Fatalf("batas jumlah: %+v", tr)
	}
}

func TestTreeForbidden(t *testing.T) {
	p := t.TempDir()
	os.MkdirAll(filepath.Join(p, "data"), 0o700)
	os.WriteFile(filepath.Join(p, "data", "config.json"), nil, 0o600)
	os.WriteFile(filepath.Join(p, "a.txt"), nil, 0o600)
	tr := Tree(p, 8, 3000, []string{filepath.Join(p, "data")})
	if len(tr) != 1 || tr[0].Name != "a.txt" {
		t.Fatalf("folder data tidak boleh ikut: %+v", tr)
	}
}

func TestTreeEmptyDirAndJSONShape(t *testing.T) {
	d := t.TempDir()
	os.MkdirAll(filepath.Join(d, "kosong"), 0o700)
	os.WriteFile(filepath.Join(d, "a.txt"), nil, 0o600)
	want := `[{"name":"kosong","dir":true,"kids":[]},{"name":"a.txt"}]`
	for _, depth := range []int{8, 0} { // kedalaman habis: folder tetap punya kids kosong
		b, _ := json.Marshal(Tree(d, depth, 3000, nil))
		if string(b) != want {
			t.Fatalf("depth %d: %s", depth, b)
		}
	}
}
