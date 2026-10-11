package compiler

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// spike-where prototype: the where-dispatch fixtures check on both targets,
// and every negative fixture is refused at compile time with EF160 or the
// existing template-layout refusal (callables as type arguments, EF127).
func TestWhereDispatchFixtures(t *testing.T) {
	root := filepath.Join("..", "..", "examples", "where")
	demo, err := os.ReadFile(filepath.Join(root, "sort-and-key.ef"))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"go", "js"} {
		if r := CompileFor(string(demo), target); !r.Checked {
			t.Fatalf("%s: demo refused: %v", target, r.Diagnostics)
		}
	}
	want := map[string]string{
		"missing-method.ef":  "EF160",
		"wrong-signature.ef": "EF160",
		"function-key.ef":    "EF127",
		"file-key.ef":        "EF160",
		"effect-key.ef":      "EF160",
		"orphan-method.ef":   "EF160",
		"unpropagated.ef":    "EF160",
	}
	for name, code := range want {
		source, err := os.ReadFile(filepath.Join(root, "negative", name))
		if err != nil {
			t.Fatal(err)
		}
		for _, target := range []string{"go", "js"} {
			r := CompileFor(string(source), target)
			found := false
			for _, d := range r.Diagnostics {
				found = found || d.Code == code
			}
			if r.Checked || !found {
				t.Errorf("%s %s: want %s, got checked=%v %v", name, target, code, r.Checked, r.Diagnostics)
			}
		}
	}
	if !strings.Contains(string(demo), "where T.compare") {
		t.Fatal("demo lost its where clause")
	}
}
