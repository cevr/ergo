package lower

import (
	"path"
	"slices"
	"strings"
	"testing"
)

// TestIRSplitKeepsOwnPackages is the property that the IR path's split
// (LowerIRSplit, the default build's) gives each of a program's own Ergo
// packages its own Go package (GP-SPLIT-OWN). It runs on genSplitProgram's
// programs, whose packages use one another's generic types (base.Box) and
// variables (base.N) from bodies the IR lowers. Before GP-SPLIT-OWN a body
// that used a generic type or a variable of another package made the
// whole program one Go package (calc: "an IR body uses the generic type
// Option of another package"; fk-domains: "... the variable Catalog ...").
// Mutants split-own-generic-refused and split-own-var-refused (the old
// refusals) fail it. It checks in process: the split's report and files.
func TestIRSplitKeepsOwnPackages(t *testing.T) {
	for seed := uint64(1); seed <= 6; seed++ {
		g := genSplitProgram(seed)
		u := g.check(t)
		for _, tests := range []bool{false, true} {
			files, _, rep, err := LowerIRSplit(u, tests)
			if err != nil {
				t.Fatal(err)
			}
			var own []string
			for _, f := range files {
				if d := path.Dir(f.Path); strings.HasPrefix(d, splitDir+"/") && strings.HasSuffix(f.Path, ".go") && !slices.Contains(own, d) {
					own = append(own, d)
				}
			}
			if rep.Reason != "" || len(own) != len(g.libs) || rep.IRForeign == 0 {
				t.Fatalf("seed %d tests=%v: %d own Go packages %v for %d Ergo packages, report %+v (want no reason and IR bodies that use other packages' names)\nreplay: go test -run TestIRSplitKeepsOwnPackages ./internal/sketch/lower", seed, tests, len(own), own, len(g.libs), rep)
			}
		}
	}
}
