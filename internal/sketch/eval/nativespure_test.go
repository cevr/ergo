package eval

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/gofacts"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestPureGoCallsActOnlyOnTheLedger: a pure Go call runs at check time
// only on its package's guard line, current and validated, in the ledger
// the checker reads: a program's extern of strings.IndexByte (a guarded
// member) and std strings.IndexByte (a pure runtime/v1 body whose file
// imports strings) both run with the shipped ledger, and both skip when
// the ledger has no line for strings.
//
// Mutants it alone catches: evnative-member-gate-ignored,
// evnative-body-imports-ungated.
func TestPureGoCallsActOnlyOnTheLedger(t *testing.T) {
	saved := check.FactLedger
	t.Cleanup(func() { check.FactLedger = saved })
	key := gofacts.PureKey("strings")
	if e, ok := gofacts.Find(std.Ledger(), key); !ok || e.Verdict != "validated" {
		t.Fatalf("the shipped ledger has no validated line for %s", key)
	}
	var kept []string
	for _, l := range strings.Split(std.Ledger(), "\n") {
		if !strings.Contains(l, key+" ") {
			kept = append(kept, l)
		}
	}
	missing := strings.Join(kept, "\n")
	src := `import strings

extern go strings.IndexByte func indexByte(s string, c byte) int

law Member(s string) { indexByte(s, 0) < len(s) }

law Body(s string) { strings.IndexByte(s, 0) < len(s) }
`
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, ds := check.Check("main", []*syntax.File{f}, nil)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	for _, c := range []struct {
		name, ledger string
		want         Status
	}{
		{"shipped", std.Ledger(), Passed},
		{"missing", missing, Skipped},
	} {
		ledger := c.ledger
		check.FactLedger = func() string { return ledger }
		r, err := Run(pkg, DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		for _, res := range r.Results {
			if res.Status != c.want {
				t.Errorf("%s ledger: %s is %s (%s), want %s", c.name, res.Name, res.Status, res.Reason, c.want)
			}
		}
		if len(r.Results) != 2 {
			t.Errorf("%s ledger: %d results, want the two laws", c.name, len(r.Results))
		}
	}
}

// TestConcatChainCopiesOnce: a chain of string + is one concatenation,
// as Go's: a loop's out = out + line + "\n" costs about what
// out = out + whole does with whole made first, not the text so far twice.
// It counts steps at a small size, never time.
//
// Mutant it alone catches: evnative-concat-pairwise.
func TestConcatChainCopiesOnce(t *testing.T) {
	steps := func(body string) int64 {
		src := `func run() string {
	let mut out = ""
	for _ in 0..200 {
` + body + `
	}
	out
}

test Runs { assert len(run()) == 1000 }
`
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		pkg, ds := check.Check("main", []*syntax.File{f}, nil)
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		r, err := Run(pkg, DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Results) != 1 || r.Results[0].Status != Passed {
			t.Fatalf("%+v", r.Results)
		}
		return r.Results[0].Steps
	}
	chain := steps("\t\tout = out + \"abcd\" + \"\\n\"")
	whole := steps("\t\tlet line = \"abcd\" + \"\\n\"\n\t\tout = out + line")
	// The text so far is 100 000 bytes summed over the loop; a chain that
	// copied it twice would cost that much more than whole.
	if chain > whole+20_000 {
		t.Errorf("out = out + a + b took %d steps, out = out + line %d: the chain copies the text so far more than once", chain, whole)
	}
}
