package lower

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
)

var lawIndexSeed = flag.Uint64("lawindex.seed", 0, "run TestLawIndexAgreesWithModel on this seed alone")

// lawIndexCase is one generated program of TestLawIndexAgreesWithModel
// and what the model says of its one index t[j].
type lawIndexCase struct {
	src     string
	byLaw   bool   // j is a let of g's call (else of the refined type Slot)
	flow    string // where f also passes t: "" nowhere; "call", "let", "generic" (a []T at T = int), "closure" or "trailing" (a literal that captures t and passes it to a []int) through SliceBase; "slice" an element of a []Table (f keeps its source body)
	verdict string // the ledger's entry for the law: proved, validated, tested, stale or missing
	want    bool   // the run build reads t[j] unchecked
	side    string // the model's deciding fact, which the property counts
}

// genLawIndex draws a program: a refined slice type Table whose where
// bounds its length below by floor, and an index of it by a let of a
// refined integer type, or by a let of a call of g whose range law the
// ledger holds at some verdict. The model admits the unchecked read
// exactly when the index's range, by the type or by a proved and current
// law over g's own parameter type on a let never reassigned, lies in
// [0, floor).
func genLawIndex(seed uint64, n int) lawIndexCase {
	r := rand.New(rand.NewPCG(seed, uint64(n)))
	floor := 1 + r.IntN(6)
	var tableWhere string
	switch r.IntN(3) {
	case 0:
		tableWhere = fmt.Sprintf("len(it) == %d", floor)
	case 1:
		tableWhere = fmt.Sprintf("len(it) >= %d", floor)
	default:
		tableWhere = fmt.Sprintf("%d <= len(it) && len(it) <= %d", floor, floor+3)
	}
	c := lawIndexCase{byLaw: r.IntN(3) > 0}
	param := []string{"bool", "byte"}[r.IntN(2)]
	arg := map[string]string{"bool": "true", "byte": "byte(1)"}[param]
	var b strings.Builder
	fmt.Fprintf(&b, "type Table []int where %s\n\n", tableWhere)
	body := ""
	if c.byLaw {
		lo, hi := r.IntN(4)-1, r.IntN(floor+2)
		if r.IntN(2) == 0 {
			hi = floor + 1 - r.IntN(2) // the edge: at the floor, or one past it
		}
		if r.IntN(3) == 0 {
			lo = 0 // the edge of the low bound
		}
		var low, high string
		lowForm := r.IntN(4)
		switch lowForm {
		case 0:
			low = fmt.Sprintf("%d <= g(b)", lo)
		case 1:
			low = fmt.Sprintf("g(b) >= %d", lo)
		case 2:
			low = fmt.Sprintf("%d < g(b)", lo-1)
		default:
			low = fmt.Sprintf("g(b) > %d", lo-1)
		}
		switch r.IntN(4) {
		case 0:
			high = fmt.Sprintf("g(b) < %d", hi)
		case 1:
			high = fmt.Sprintf("g(b) <= %d", hi-1)
		case 2:
			high = fmt.Sprintf("%d > g(b)", hi)
		default:
			high = fmt.Sprintf("%d >= g(b)", hi-1)
		}
		mut := r.IntN(5) == 0
		c.verdict = []string{"proved", "proved", "validated", "tested", "stale", "missing"}[r.IntN(6)]
		fmt.Fprintf(&b, "func g(b %s) int {\n\t0\n}\n\nlaw GFits(b %s) {\n\t%s && %s\n}\n\n", param, param, low, high)
		if mut {
			body = "\tlet mut j = g(x)\n\tj = g(x)\n"
		} else {
			body = "\tlet j = g(x)\n"
		}
		c.want = !mut && c.verdict == "proved" && lo >= 0 && hi <= floor
		if !mut && c.verdict == "proved" && lo >= 0 && hi > floor {
			c.side = "a proved law past the floor"
		}
		if c.want && lo == 0 && lowForm == 2 {
			c.side = "an admitted law whose low bound is -1 < g"
		}
	} else {
		lo := r.IntN(4) - 1
		hi := lo + r.IntN(floor+1)
		fmt.Fprintf(&b, "type Slot int where %d <= it && it <= %d\n\n", lo, hi)
		body = fmt.Sprintf("\tlet j Slot = %d\n", lo)
		c.want = lo >= 0 && hi < floor
		if lo >= 0 && hi == floor {
			c.side = "a refined index one past the floor"
		}
	}
	tail := "\tt[j]\n"
	switch r.IntN(10) {
	case 0:
		c.flow = "call"
		fmt.Fprintf(&b, "func size(xs []int) int {\n\tlen(xs)\n}\n\n")
		tail = "\tt[j] + size(t)\n"
		c.side = "a refined value passed where its base is wanted"
	case 1:
		c.flow = "let"
		tail = "\tlet base []int = t\n\tt[j] + len(base)\n"
		c.side = "a refined value let as its base"
	case 2:
		c.flow = "generic"
		fmt.Fprintf(&b, "func count[T](xs []T) int {\n\tlen(xs)\n}\n\n")
		tail = "\tt[j] + count[int](t)\n"
		c.side = "a refined value where a generic slice is wanted"
	case 3:
		c.flow = "closure"
		fmt.Fprintf(&b, "func size(xs []int) int {\n\tlen(xs)\n}\n\n")
		tail = "\tlet h = func() int {\n\t\tsize(t)\n\t}\n\tt[j] + h()\n"
		c.side = "a closure that passes a captured refined value where its base is wanted"
	case 4:
		c.flow = "trailing"
		fmt.Fprintf(&b, "func size(xs []int) int {\n\tlen(xs)\n}\n\nfunc twice(f func() int) int {\n\tf() + f()\n}\n\n")
		tail = "\tt[j] + twice() {\n\t\tsize(t)\n\t}\n"
		c.side = "a trailing block that passes a refined value where its base is wanted"
	case 5:
		c.flow = "slice"
		tail = "\tlet ts = []Table{t}\n\tt[j] + len(ts)\n"
		c.side = "a refined value as an element of a slice of its type"
	}
	fmt.Fprintf(&b, "func f(t Table, x %s) int {\n%s%s}\n\n", param, body, tail)
	fmt.Fprintf(&b, "func main() needs Console {\n\tlet t = ParseTable([]int{1, 2, 3, 4, 5, 6, 7}) catch {\n\tcase Unsatisfied:\n\t\treturn\n\t}\n\tConsole.Println(\"\\(f(t, %s))\")\n}\n", arg)
	c.src = b.String()
	return c
}

// lawIndexLedger is the ledger the case's verdict gives for GFits.
func lawIndexLedger(u Unit, verdict string) *LedgerEvidence {
	entries := map[string]LedgerEntry{}
	var law *check.Law
	for _, l := range u.Package.Laws {
		if l.Name == "GFits" {
			law = l
		}
	}
	if law != nil && verdict != "missing" {
		d, _ := LawDigest(law, nil, check.Conversion{}, nil, "", nil)
		e := LedgerEntry{Law: "main.GFits", Verdict: "proved", By: "native", Digest: d}
		switch verdict {
		case "tested", "validated":
			e.Verdict = verdict
		case "stale":
			e.Digest = "h1:stale"
		}
		entries[e.Key()] = e
	}
	return NewLedgerEvidence(u.Package, nil, entries, nil)
}

// lawIndexIR lowers u through the IR path and reports whether f has an IR
// body, whether its IR reads through AddrAt and whether it converts
// through SliceBase.
func lawIndexIR(t *testing.T, u Unit, tests bool) (irBody, unchecked, base bool) {
	t.Helper()
	lower := LowerIR
	if tests {
		lower = LowerIRTests
	}
	files, rep, err := lower(u)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rep.IR {
		irBody = irBody || f == "f"
	}
	for _, f := range files {
		if f.Path == IRFileName {
			unchecked = strings.Contains(string(f.Data), `"AddrAt"`)
			base = strings.Contains(string(f.Data), `"SliceBase"`)
		}
	}
	return irBody, unchecked, base
}

// TestLawIndexAgreesWithModel is LAW-UNSAFE slice 1's seeded property
// (rangelaw.go): over drawn programs, the run build reads an index of a
// refined slice through AddrAt exactly when the model above proves it in
// range, by the index's refined type or by a range law the ledger holds
// proved and current; the test build and the reference
// factLowering=checked never do; f passes t where a []int is wanted
// through SliceBase in its IR body, and keeps its source body exactly
// when it passes t where a generic []T is wanted (refinedFlows). It checks
// the IR in process; no Go tool runs. A failing seed prints the program,
// both answers and its replay command. LU-CONV-2: a generic []T at
// T = int, a function literal and a trailing block take t through
// SliceBase too; t as an element of a []Table still keeps the source body.
//
// Mutants it alone catches (internal/sketch/lower/testdata/mutants.json):
// lawindex-low-unchecked (a law whose low bound is below 0 admits),
// lawindex-high-unchecked (a law whose high bound passes the floor
// admits), lawindex-tested-admits (lawClass is the value class, so a
// validated or tested entry may admit), lawindex-mut-let (a let mut is
// read as its first value), lawindex-le-off-by-one (`<= c` reads as `< c`),
// lawindex-type-span (a refined index's high end is not compared),
// lawindex-test-build (the test build takes the read),
// lawindex-refined-slice-refused (the IR refuses a refined slice type),
// lawindex-refined-flow-ungated (a body that puts a Table in a []Table,
// a place refinedFlows does not take, gets an IR body anyway; before
// LU-CONV-2 a []T was that place, which the Go IR decoder refused:
// "ergoir: argument: main.Table is not []int"), lu-conv-base-gated (a
// Table where a []int is wanted gates the body, as before LU-CONV),
// lu-conv-base-unconverted (it takes no SliceBase, which the decoder
// refuses), lu-conv2-generic-gated (a []T at T = int gates the body, as
// before LU-CONV-2) and lu-conv2-literal-gated (a function literal or a
// trailing block that holds a Table gates the body, as before LU-CONV-2).
func TestLawIndexAgreesWithModel(t *testing.T) {
	seeds := []uint64{1, 2, 3, 4}
	if *lawIndexSeed != 0 {
		seeds = []uint64{*lawIndexSeed}
	}
	kinds := map[string]int{}
	for _, seed := range seeds {
		for n := range 24 {
			c := genLawIndex(seed, n)
			fail := func(format string, args ...any) {
				t.Helper()
				t.Errorf("seed %d case %d: %s\n%s\nreplay: go test -run '^TestLawIndexAgreesWithModel$' ./internal/sketch/lower -args -lawindex.seed=%d", seed, n, fmt.Sprintf(format, args...), c.src, seed)
			}
			u := factsUnit(t, c.src)
			u.Rewrite = lawIndexLedger(u, c.verdict)
			body, got, base := lawIndexIR(t, u, false)
			if body == (c.flow == "slice") {
				fail("f has an IR body: %v; the model: %v (the IR passes a Table to a []int or a []T at int, in a body or a literal, not into a []Table)", body, c.flow != "slice")
				continue
			}
			if want := c.flow != "" && c.flow != "slice"; base != want {
				fail("f's IR converts t to []int through SliceBase: %v; the model: %v", base, want)
			}
			if c.flow == "slice" {
				kinds[c.side]++
				continue
			}
			if got != c.want {
				fail("the run build reads t[j] unchecked: %v; the model: %v", got, c.want)
			}
			kinds[fmt.Sprintf("law=%v want=%v", c.byLaw, c.want)]++
			kinds[c.side]++
			if n%6 == 0 {
				u.Rewrite = nil
				if _, got, _ := lawIndexIR(t, u, true); got {
					fail("the test build reads t[j] unchecked")
				}
				u.Rewrite = lawIndexLedger(u, c.verdict)
				saved := factLowering
				factLowering = "checked"
				_, got, _ := lawIndexIR(t, u, false)
				factLowering = saved
				if got {
					fail("the reference factLowering=checked reads t[j] unchecked")
				}
			}
		}
	}
	for _, k := range []string{"law=true want=true", "law=true want=false", "law=false want=true", "law=false want=false", "a proved law past the floor", "a refined index one past the floor", "a refined value passed where its base is wanted", "a refined value let as its base", "a refined value where a generic slice is wanted", "a closure that passes a captured refined value where its base is wanted", "a trailing block that passes a refined value where its base is wanted", "a refined value as an element of a slice of its type", "an admitted law whose low bound is -1 < g"} {
		if kinds[k] == 0 {
			t.Errorf("no drawn case is %s: the property misses that side (%v)", k, kinds)
		}
	}
}

// TestRangeLawEntry is the ledger's side of a range law (rangelaw.go):
// the check run's line `ok law GFits (proved: …)` gives the entry
// `law main.GFits proved by native h1:…` (LedgerEntries), with LawDigest's
// digest of the law and the function it bounds, so an edit of g's body
// makes it stale; and the run build's evidence admits the law at a site
// only while that entry is current.
//
// Mutants it alone catches: lawindex-entry-unwritten (LedgerEntries
// writes no range law's entry), lawindex-digest-law-only (the digest
// does not reach g's body), lawindex-topline-unparsed (the check run's
// line of a law at the package's top level keys no verdict).
func TestRangeLawEntry(t *testing.T) {
	src := "func g(b bool) int {\n\t0\n}\n\nlaw GFits(b bool) {\n\t0 <= g(b) && g(b) < 1\n}\n\nfunc main() needs Console {\n\tConsole.Println(\"\\(g(true))\")\n}\n"
	u := factsUnit(t, src)
	run := func([]File, []string) (string, error) { return "ok law GFits (proved: all 2 cases)\n", nil }
	ev, err := RewriteChecks(u, run)
	if err != nil {
		t.Fatal(err)
	}
	entries := LedgerEntries(u, nil, ev, nil)
	if len(entries) != 1 || entries[0].Key() != "main.GFits" || entries[0].Verdict != "proved" || entries[0].By != "native" {
		t.Fatalf("the ledger entries of the range law: %+v, want one, law main.GFits proved by native", entries)
	}
	edited := factsUnit(t, strings.Replace(src, "\t0\n}\n\nlaw", "\t0 + 0\n}\n\nlaw", 1))
	for _, c := range []struct {
		u    Unit
		want bool
	}{{u, true}, {edited, false}} {
		le := NewLedgerEvidence(c.u.Package, nil, map[string]LedgerEntry{entries[0].Key(): entries[0]}, nil)
		var law *check.Law
		for _, l := range c.u.Package.Laws {
			law = l
		}
		if ok, why := le.Admit(law, nil, RewriteInstance{Law: law}); ok != c.want {
			t.Errorf("Admit of GFits with the entry %q: %v (%s), want %v", entries[0].Line(), ok, why, c.want)
		}
	}
}
