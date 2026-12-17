package check

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// TestLawCaseProvidesHarnessCapabilities is a property of the law case's
// grant to the build of the named context its law runs under
// (contextneeds.go, lawCaseProvides; rows.md, Capability rows 4; owner q277) against
// a reference model, over every needs row drawn from TestAmbient,
// TestLoopback, go.Foreign and two user capabilities C0 and C1, its header
// order shuffled by a seed from the row. The provider held holds a field
// and its Run calls Go exactly when the row lists go.Foreign, as a store
// over a folder does (README Gap 17). The model: the law runs under the
// context iff the row minus {TestAmbient, TestLoopback, go.Foreign} is
// empty, and its skip names exactly that rest. An Ergo test cannot hold
// this: the run or skip of a law under a context is the checker's plan,
// which no Ergo program can read, and an Ergo program of a skipped law
// fails its own run. The bug it holds fixed (MODULES-SQLITE-FILES q2): a
// context whose needs row was go.Foreign skipped its laws.
// Mutants: check-lawcontext-foreign-dropped, check-lawcontext-foreign-row-empty,
// check-lawcontext-foreign-whole-row.
func TestLawCaseProvidesHarnessCapabilities(t *testing.T) {
	caps := []string{"TestAmbient", "TestLoopback", "go.Foreign", "C0", "C1"}
	provided := map[string]bool{"TestAmbient": true, "TestLoopback": true, "go.Foreign": true}
	for mask := range 1 << len(caps) {
		var row, rest []string
		for i, c := range caps {
			if mask&(1<<i) != 0 {
				row = append(row, c)
				if !provided[c] {
					rest = append(rest, c)
				}
			}
		}
		r := rand.New(rand.NewPCG(uint64(mask), 0x1a3))
		r.Shuffle(len(row), func(i, j int) { row[i], row[j] = row[j], row[i] })
		foreign := slices.Contains(row, "go.Foreign")
		var b strings.Builder
		if foreign {
			b.WriteString("import go strings\n\n")
		}
		b.WriteString("type C0 { V0() int }\ntype C1 { V1() int }\n\n")
		b.WriteString("type Probe {\n\tRun() bool,\n\tlaw Runs() { Probe.Run() },\n}\n\n")
		b.WriteString("type held { dir string } implements Probe\n\n")
		if foreign {
			b.WriteString("func Run(h held) bool needs go.Foreign { strings.HasPrefix(h.dir, \"\") }\n\n")
		} else {
			b.WriteString("func Run(h held) bool { h.dir == h.dir }\n\n")
		}
		needs := ""
		if len(row) > 0 {
			needs = " needs " + strings.Join(row, " | ")
		}
		b.WriteString("let onFolder = context" + needs + " {\n\tProbe: held{dir: \"d\"},\n}\n\nfunc main() {}\n")
		src := b.String()
		pkg, diags := CheckSource(src)
		if len(diags) > 0 {
			t.Fatalf("row %v: diagnostics %v\nsource:\n%s", row, diags, src)
		}
		var under []LawContext
		for _, lr := range pkg.LawRuns {
			if lr.Law.Name == "Runs" {
				under = append(under, lr.Contexts...)
			}
		}
		if len(under) != 1 {
			t.Fatalf("row %v: %d runs under a context, want 1\nsource:\n%s", row, len(under), src)
		}
		got := under[0].Unrun
		if len(rest) == 0 {
			if got != "" {
				t.Errorf("row %v: skipped (%s), want run\nsource:\n%s", row, got, src)
			}
			continue
		}
		const head, tail = "context onFolder needs {", "} from the with site that builds it, which a law case does not provide"
		named, ok := strings.CutPrefix(got, head)
		named, ok2 := strings.CutSuffix(named, tail)
		names := strings.Split(named, " | ")
		slices.Sort(names)
		if !ok || !ok2 || !slices.Equal(names, rest) {
			t.Errorf("row %v: skip %q, want one naming exactly %v\nsource:\n%s", row, got, rest, src)
		}
	}
}
