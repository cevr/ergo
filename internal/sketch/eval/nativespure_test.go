package eval

import (
	"strconv"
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
// member) runs with the shipped ledger and skips when the ledger has no
// line for strings.
//
// Mutant it alone catches: evnative-member-gate-ignored.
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
	src := `extern go strings.IndexByte func indexByte(s string, c byte) int

law Member(s string) { indexByte(s, 0) < len(s) }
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
		if len(r.Results) != 1 {
			t.Errorf("%s ledger: %d results, want the law", c.name, len(r.Results))
		}
	}
}

// TestLinesWorkIsLinear: std strings.Lines takes a line at a time with
// strings.IndexByte, whose work is the bytes it reads, not the whole rest
// of the text each call: four times the lines cost about four times the
// steps, not sixteen. It counts steps at small sizes, never time.
//
// Mutant it alone catches: evnative-indexbyte-reads-all.
func TestLinesWorkIsLinear(t *testing.T) {
	steps := func(n int) int64 {
		src := `import strings

func count(n int) int {
	let text = strings.Repeat("abcdefgh\n", n)
	let mut k = 0
	for _ in strings.Lines(text) {
		k = k + 1
	}
	k
}

test Counts { assert count(` + strconv.Itoa(n) + `) == ` + strconv.Itoa(n) + ` }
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
	small, big := steps(100), steps(400)
	if big > 6*small {
		t.Errorf("400 lines took %d steps, 100 lines %d: the line walk is not linear", big, small)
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
