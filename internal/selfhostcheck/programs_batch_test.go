package selfhostcheck

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestGoProgramLinesBatchAgreesWithPerTarget is the law of
// goProgramLinesBatch: a multi-target run gives each target exactly the
// diagnostics a run of that target alone gives -- the same map of lines --
// over a module that checks clean, a module with a diagnostic, a folder of
// .ergo files in no module, a target nested in another target's folder,
// and a target that fails to load. A document goes to the innermost target
// whose folder holds it, and a target that prints no document is re-run, so
// the shortest-root and the dropped E_LOAD fallback mutants of
// testdata/mutants.json halt here. Four clean targets in runs of two also
// take two processes where per-target runs take four.
//
// It builds Go because the multi-target --json stream exists only in the
// Go CLI's own process: the Ergo-side program checker and the agreement
// over it are tested elsewhere.
func TestGoProgramLinesBatchAgreesWithPerTarget(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	ergo := ergoCLI(t, ctx)
	dir, err := os.MkdirTemp(repoRoot(), ".selfhostcheck-batch-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	files := map[string]string{
		"clean/ergo.mod":     "module clean\n",
		"clean/lib.ergo":     "func Add(a int, b int) int {\n\ta + b\n}\n",
		"diagnosed/ergo.mod": "module diagnosed\n",
		"diagnosed/lib.ergo": "func Bad() int {\n\t\"nope\"\n}\n",
		"plain/a.ergo":       "func Add(a int, b int) int {\n\ta + b\n}\n",
		"nest/a.ergo":        "func A() int { 1 }\n",
		"nest/sub/b.ergo":    "func Bad() int {\n\t\"nope\"\n}\n",
		"unreadable/a.ergo":  "func A() int { 1 }\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(filepath.Join(dir, "unreadable", "a.ergo"), 0); err != nil {
		t.Fatal(err)
	}
	targets := make([]string, 0, 6)
	for _, name := range []string{"clean/...", "diagnosed/...", "nest", "nest/sub", "plain", "unreadable"} {
		targets = append(targets, rel(filepath.Join(dir, name)))
	}
	sort.Strings(targets)
	want := map[string][]checkLine{}
	for _, tg := range targets {
		want[tg] = goProgramLines(t, ctx, ergo, tg)
	}
	// The fixtures the law turns on: a diagnostic the batch must deliver
	// whole, and a load failure only the fallback reports.
	diagnosed := rel(filepath.Join(dir, "diagnosed")) + "/..."
	if got := want[diagnosed]; len(got) == 0 || got[0].Code != "S108" {
		t.Fatalf("%s: per-target run reports %v, want the S108 diagnostic", diagnosed, got)
	}
	unreadable := rel(filepath.Join(dir, "unreadable"))
	if got := want[unreadable]; len(got) != 1 || got[0].Code != "E_LOAD" {
		t.Fatalf("%s: per-target run reports %v, want one E_LOAD line", unreadable, got)
	}
	got := goProgramLinesBatch(t, ctx, ergo, targets, 2)
	if len(got) != len(want) {
		t.Fatalf("batch reports %d targets, per-target runs report %d:\n%s", len(got), len(want), programLinesDiff(want, got))
	}
	for _, tg := range targets {
		lines, ok := got[tg]
		if !ok || !reflect.DeepEqual(lines, want[tg]) {
			t.Fatalf("batch differs from per-target runs:\n%s", programLinesDiff(want, got))
		}
	}
	// Spawn count: four clean targets in runs of two must take two
	// processes where per-target runs take four.
	clean := []string{rel(filepath.Join(dir, "clean/...")), rel(filepath.Join(dir, "nest")), rel(filepath.Join(dir, "nest/sub")), rel(filepath.Join(dir, "plain"))}
	sort.Strings(clean)
	wrapper := filepath.Join(dir, "ergo-count")
	countFile := filepath.Join(dir, "spawns")
	script := "#!/bin/sh\nprintf x >> \"$ERGO_TEST_COUNT\"\nexec \"$ERGO_TEST_REAL\" \"$@\"\n"
	if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ERGO_TEST_COUNT", countFile)
	t.Setenv("ERGO_TEST_REAL", ergo)
	spawns := func() int {
		t.Helper()
		seen, err := os.ReadFile(countFile)
		if err != nil {
			t.Fatal(err)
		}
		return len(seen)
	}
	if err := os.WriteFile(countFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	goProgramLinesBatch(t, ctx, wrapper, clean, 2)
	if n := spawns(); n != 2 {
		t.Fatalf("batch of two over %d clean targets ran %d processes, want 2", len(clean), n)
	}
	if err := os.WriteFile(countFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tg := range clean {
		goProgramLines(t, ctx, wrapper, tg)
	}
	if n := spawns(); n != len(clean) {
		t.Fatalf("per-target runs over %d clean targets ran %d processes, want %d", len(clean), n, len(clean))
	}
}

// TestCancelledGoCheckIsNotALoadFailure is the law mutant
// selfhostcheck-cancelled-check-is-e-load kills that no other test
// catches: a Go check whose ctx is already cancelled and whose ergo
// writes nothing reports the cut -- "the Go check of TARGET was stopped
// by the test's deadline" -- never an E_LOAD line. Removing the ctx
// check in stoppedByDeadline (testdata/mutants.json) turns the cancelled
// run back into the E_LOAD fallback and this test fails. It is a Go
// test because goProgramLines/goProgramLinesChunk are this package's Go
// harness, not Ergo code an Ergo law could name. It builds no Go -- its
// ergo is a shell script that writes nothing -- so it calls no
// needsBuild, and this package's TestMain (testinputs.Main) forces no
// build either; it waits for nothing.
func TestCancelledGoCheckIsNotALoadFailure(t *testing.T) {
	fake := filepath.Join(t.TempDir(), "ergo")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	target := "examples"
	want := "the Go check of " + target + " was stopped by the test's deadline"
	out, err := goProgramLinesResult(t, ctx, fake, target)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("cancelled Go check of %s reports lines=%v err=%v, want the cut %q", target, out, err, want)
	}
	for _, l := range out {
		if l.Code == "E_LOAD" {
			t.Fatalf("cancelled Go check of %s reports %v, want no E_LOAD line", target, l)
		}
	}
	got, ok, cerr := goProgramLinesChunk(t, ctx, fake, []string{target})
	if cerr == nil || !strings.Contains(cerr.Error(), want) || ok || got != nil {
		t.Fatalf("cancelled Go check chunk of %s reports got=%v ok=%v err=%v, want the cut %q", target, got, ok, cerr, want)
	}
}

// programLinesDiff prints each target whose per-target and batch lines
// differ, per-target first.
func programLinesDiff(want, got map[string][]checkLine) string {
	var b strings.Builder
	keys := make([]string, 0, len(want))
	for k := range want {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if lines, ok := got[k]; ok && reflect.DeepEqual(lines, want[k]) {
			continue
		}
		fmt.Fprintf(&b, "%s:\n  per-target: %v\n  batch:      %v\n", k, want[k], got[k])
	}
	for k, lines := range got {
		if _, ok := want[k]; !ok {
			fmt.Fprintf(&b, "%s: only in the batch: %v\n", k, lines)
		}
	}
	return b.String()
}
