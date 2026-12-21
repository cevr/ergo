package stage0front

import (
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/lower"
)

// TestIRSplitAddressesPlaces is the smallest repro of the 20e3b4fbe
// fallout (TAB-IR r2 in the LAND FIRST sweep): the IR split gave an IR
// body a variable of another package through a getter that returned its
// value, so the address of a table read took the address of a call's
// result, and the patched compile refused it ("ergoir: address of a
// non-place"; about 25 examples). Every "addr" of every IR body of the
// split reaches its root through indexes and fields, and the root is no
// call; and lzpack's IR names another package's declarations (the check
// is not vacuous).
//
// A package-level let is immutable, and another package's variable is
// read-only since 695b53528 (check/bindings.go: "Ergo has no mutable
// package state"; decided_messages_test pins "os.Args is another
// package's variable, read-only in Ergo"), so no address of a foreign
// variable exists to take: lzpack cannot reach the shape the guard used
// to demand. The guard counts the split's foreign names, and every
// address it walked, instead.
//
// The getter's branch is still live for the one form that reaches it: a
// foreign let declared with a type and no value (`let Name string`), which
// no example or std package declares. A fixture of two packages keeps the
// shape it promises supervised: the read is a place (a deref of the
// getter's call), never a bare call, and no IR body reads a name its own
// package does not hold.
func TestIRSplitAddressesPlaces(t *testing.T) {
	dir, err := filepath.Abs(filepath.Join("..", "..", "examples", "lzpack", "cmd", "lzpack"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := CheckDir(dir)
	if err != nil || len(a.Diagnostics) > 0 {
		t.Fatalf("lzpack does not check: %v %v", err, a.Diagnostics)
	}
	unit, err := analysisUnit(a, filepath.Join(dir, "main.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	files, _, rep, err := lower.LowerIRSplit(unit, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Reason != "" {
		t.Fatalf("lzpack: the IR split refuses: %s", rep.Reason)
	}
	addrs := 0
	for _, f := range files {
		if path.Base(f.Path) != lower.IRFileName {
			continue
		}
		var v any
		if err := json.Unmarshal(f.Data, &v); err != nil {
			t.Fatalf("%s: %v", f.Path, err)
		}
		irAddrs(v, func(x map[string]any) {
			addrs++
			root := x["x"]
			for {
				m, ok := root.(map[string]any)
				if !ok {
					return
				}
				switch m["k"] {
				case "index", "field":
					root = m["x"]
					continue
				case "call", "mcall", "pcall":
					t.Errorf("%s: the address of a call's result (%v), which is no place", f.Path, m["name"])
				case "deref":
					if c, ok := m["x"].(map[string]any); ok && c["k"] == "call" {
						t.Errorf("%s: an address reaches a call's result (%v), which is no place", f.Path, c["name"])
					}
				}
				return
			}
		})
	}
	if addrs == 0 {
		t.Fatal("lzpack: no IR body has an address: the check is vacuous")
	}
	if rep.IRForeign == 0 {
		t.Fatal("lzpack: no IR body names another package's declaration: the split did nothing to check")
	}

	t.Run("a foreign let with no value is read as a place", func(t *testing.T) {
		dir := t.TempDir()
		for name, src := range map[string]string{
			"ergo.mod":          "module placelookup\n",
			"rows/rows.ergo":    "// Package rows is the table.\n\nlet Name string\n",
			"cmd/app/main.ergo": "import placelookup/rows\n\nfunc main() needs Console {\n\tConsole.Println(rows.Name)\n}\n",
		} {
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		app := filepath.Join(dir, "cmd", "app")
		a, err := CheckDir(app)
		if err != nil || len(a.Diagnostics) > 0 {
			t.Fatalf("the fixture does not check: %v %v", err, a.Diagnostics)
		}
		unit, err := analysisUnit(a, filepath.Join(app, "main.ergo"))
		if err != nil {
			t.Fatal(err)
		}
		files, _, rep, err := lower.LowerIRSplit(unit, false)
		if err != nil || rep.Reason != "" {
			t.Fatalf("the fixture does not split: %v %q", err, rep.Reason)
		}
		getters := 0
		for _, f := range files {
			if path.Base(f.Path) != lower.IRFileName {
				continue
			}
			var ir struct {
				Funcs []any `json:"funcs"`
				Head  struct {
					Types []struct{ Name string } `json:"types"`
					Funcs []struct{ Name string } `json:"funcs"`
					Vars  []struct{ Name string } `json:"vars"`
				} `json:"head"`
			}
			if err := json.Unmarshal(f.Data, &ir); err != nil {
				t.Fatalf("%s: %v", f.Path, err)
			}
			own := map[string]bool{}
			for _, n := range ir.Head.Types {
				own[n.Name] = true
			}
			for _, n := range ir.Head.Funcs {
				own[n.Name] = true
			}
			for _, n := range ir.Head.Vars {
				own[n.Name] = true
			}
			irPlaces(t, f.Path, ir.Funcs, own, &getters)
		}
		if getters == 0 {
			t.Fatal("the fixture: no IR body reads another package's let through its getter: the branch is not exercised")
		}
	})
}

// irPlaces checks one IR file's bodies: every call of a getter (a "call"
// of an ergoGet* forwarder) is the operand of a deref, so the read is a
// place, and every "global" names a declaration the file's own package
// holds, so no foreign let is read as a copy.
func irPlaces(t *testing.T, file string, funcs []any, own map[string]bool, getters *int) {
	t.Helper()
	var walk func(v any, underDeref bool)
	walk = func(v any, underDeref bool) {
		switch v := v.(type) {
		case map[string]any:
			if v["k"] == "call" {
				if name, _ := v["name"].(string); strings.HasPrefix(name, "ergoGet") {
					if !underDeref {
						t.Errorf("%s: the read of another package's let is the value of %s's call, not a place (a deref of it)", file, name)
					} else {
						*getters++
					}
				}
			}
			if v["k"] == "global" {
				if name, _ := v["name"].(string); !own[name] {
					t.Errorf("%s: the body reads the name %s, which the file's own package does not hold: the foreign let is read as a copy", file, name)
				}
			}
			for key, e := range v {
				walk(e, key == "x" && v["k"] == "deref")
			}
		case []any:
			for _, e := range v {
				walk(e, false)
			}
		}
	}
	walk(funcs, false)
}

// irAddrs calls f on every "addr" expression of a decoded IR file.
func irAddrs(v any, f func(map[string]any)) {
	switch v := v.(type) {
	case map[string]any:
		if v["k"] == "addr" {
			f(v)
		}
		for _, e := range v {
			irAddrs(e, f)
		}
	case []any:
		for _, e := range v {
			irAddrs(e, f)
		}
	}
}
