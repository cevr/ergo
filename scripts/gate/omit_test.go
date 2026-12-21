package main

import (
	"slices"
	"strings"
	"testing"
)

// The omission is closed: only a directory omittable lists is omitted, only
// when it holds a package of the tree, and every package under it leaves.
func TestOmissionIsClosed(t *testing.T) {
	if _, err := omittedDirs("internal/stage0/lower"); err == nil {
		t.Fatal("an unlisted directory was omitted")
	}
	dirs, err := omittedDirs(" ./internal/experimental/irspike/ ,internal/experimental/irspike")
	if err != nil || !slices.Equal(dirs, []string{"internal/experimental/irspike"}) {
		t.Fatalf("omittedDirs: %v, %v", dirs, err)
	}
	const module = "example.test/m"
	packages := []string{module + "/cmd/a", module + "/internal/experimental/irspike", module + "/internal/experimental/irspike/sub", module + "/internal/experimental/irspikeish"}
	kept, err := withoutOmitted(module, packages, dirs)
	if err != nil || !slices.Equal(kept, []string{module + "/cmd/a", module + "/internal/experimental/irspikeish"}) {
		t.Fatalf("withoutOmitted: %v, %v", kept, err)
	}
	if _, err := withoutOmitted(module, []string{module + "/cmd/a"}, dirs); err == nil {
		t.Fatal("a directory with no package of the tree was omitted silently")
	}
}

// A run that omits packages records no whole gate: the full run after it
// runs its steps again instead of replaying the partial pass, and the
// partial run's last line says it is partial.
func TestOmittedRunRecordsNoWholeGate(t *testing.T) {
	root := fixture(t)
	counter := t.TempDir() + "/count"
	g := wholeFixture(t, root, []*Step{{Name: "counted", Argv: outsideCount(counter)}})
	g.partial = []string{"internal/experimental/irspike"}
	code, out := runWhole(t, g)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if code != 0 || strings.Contains(out, "recorded whole-gate key") || !strings.HasPrefix(lines[len(lines)-1], "gate: partial: omitted internal/experimental/irspike") {
		t.Fatalf("partial run exit %d:\n%s", code, out)
	}
	g.partial = nil
	code, out = runWhole(t, g)
	if code != 0 || countIn(t, counter) != 2 {
		t.Fatalf("the full run after a partial one exit %d, ran %d times; want a run, not a replay:\n%s", code, countIn(t, counter), out)
	}
}
