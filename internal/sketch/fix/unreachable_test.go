package fix_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	format "ergo.local/prototype/internal/hostsyntax"
	"ergo.local/prototype/internal/sketch/fix"
	"ergo.local/prototype/internal/sketchfront"
)

// The two bindings have identical spelling. The old prelude call is fixed
// before the following + can become part of its reason; the local callback
// and its call are unchanged. Running the pass again is a no-op.
func TestFixSelectsUnreachableBinding(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "main.ergo")
	const src = `func old(n int) int {
	Unreachable(/* why */ "no value") + n
}

func ordinary(Unreachable func(string) int) int {
	Unreachable("call the parameter")
}
`
	if ds := sketchfront.Check(src).Diagnostics; len(ds) != 0 {
		t.Fatalf("legacy source: %v", ds)
	}
	writeFile(t, p, src)
	opt := fix.Options{Paths: []string{dir}, Write: true}
	r, err := fix.RunUnreachable(opt)
	if err != nil || len(r.Written) != 1 {
		t.Fatalf("migration: %s (%v)", r.Text(), err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	if !strings.Contains(got, `(unreachable /* why */ "no value") + n`) ||
		!strings.Contains(got, `Unreachable("call the parameter")`) {
		t.Fatalf("wrong binding, grouping or comment after migration:\n%s", got)
	}
	if ds := sketchfront.Check(got).Diagnostics; len(ds) != 0 {
		t.Fatalf("fixed source: %v\n%s", ds, got)
	}
	canon, err := format.Source(got)
	if err != nil || canon != got {
		t.Fatalf("fixed text is not canonical: %v\n%s\n", err, canon)
	}
	again, err := fix.RunUnreachable(opt)
	if err != nil || len(again.Written) != 0 {
		t.Fatalf("not idempotent: %s (%v)", again.Text(), err)
	}

	// A single file named inside a module still has its sibling's binding.
	siblings := t.TempDir()
	writeFile(t, filepath.Join(siblings, "def.ergo"), "func Unreachable(s string) int { len(s) }\n")
	call := filepath.Join(siblings, "call.ergo")
	writeFile(t, call, "func ordinary() int { Unreachable(\"sibling\") }\n")
	assertUnchanged := func(path string) {
		t.Helper()
		r, err := fix.RunUnreachable(fix.Options{Paths: []string{path}})
		if err != nil || len(r.Written) != 0 {
			t.Fatalf("rewrote a package function when checking %s: %s (%v)", path, r.Text(), err)
		}
	}
	assertUnchanged(siblings)
	writeFile(t, filepath.Join(siblings, "ergo.mod"), "module demo\n")
	assertUnchanged(call)
	assertUnchanged(siblings)
}
