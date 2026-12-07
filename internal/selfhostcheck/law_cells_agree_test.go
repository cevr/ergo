package selfhostcheck

// The compact oracle program of scripts/corpuscells, run on both routes.
//
// scripts/corpuscells reads every multi-line string in a *_agree_test.go of
// this package as an oracle program, so lawCellsProgram is what gives the
// Law and Test cells (every assignment target, the narrowed local chain
// mask, and the single, nested and break loop exits) their oracle side.
// TestLawAndTestCellsAgree keeps the two routes agreeing on it, and names
// every obligation, so an edit that drops one fails here instead of only
// leaving a cell UNCOVERED.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// lawCellsProgram writes every Law and Test cell the counter names, and the
// narrowed local chain and depth-2 loop exit of a function beside them.
const lawCellsProgram = `
type CellRow {
	Name string,
	Sub  CellSub,
	M    Map[string, int],
}

type CellSub {
	Count int,
}

// CellShape writes the assignment, mask and loop-exit shapes a lowering
// has to name.
func CellShape(xs []int, n int64) int {
	let mut local = 0
	local = 1
	let mut row = CellRow{Name: "a", Sub: CellSub{Count: 0}, M: Map[string, int]{}}
	row.Name = "b"
	row.Sub.Count = 2
	row.M["k"] = 3
	let mut m = Map[string, int]{}
	m["a"] = 4
	let mut ys = []int{0}
	ys[0] = 5
	let plain = n & 255
	let narrow = uint8(n)
	let k = uint8(7)
	let masked = narrow & k
	let inline = narrow & uint8(3)
	for {
		if local > 0 {
			break
		}
	}
	for {
		if local > 1 {
			return local
		}
	}
	for {
		for {
			if local > 2 {
				return local + 1
			}
		}
	}
	local + int(plain) + int(masked) + int(inline) + ys[0] + m.Len() + row.Sub.Count
}

law CellLawLocal(x int) {
	let mut z = 0
	z = x
	z == x
}

law CellLawField(a int) {
	let mut row = CellRow{Name: "a", Sub: CellSub{Count: a}, M: Map[string, int]{}}
	row.Name = "b"
	row.Sub.Count = a + 1
	row.Name == "b" && row.Sub.Count == a + 1
}

law CellLawSlice(a int) {
	let mut xs = []int{0}
	xs[0] = a
	xs[0] == a
}

law CellLawMap(a int) {
	let mut m = Map[string, int]{}
	m["a"] = a
	m.Len() == 1
}

law CellLawRecordFieldMap(a int) {
	let mut row = CellRow{Name: "a", Sub: CellSub{Count: 0}, M: Map[string, int]{}}
	row.M["k"] = a
	row.M.Len() == 1
}

law CellLawPlain(a uint8) {
	let b = a & 255
	b == a
}

law CellLawNarrow(a uint8) {
	let k = uint8(7)
	let b = a & k
	b == a & 7
}

law CellLawSingle(n int) {
	for i in 0..3 {
		if i == n {
			return true
		}
	}
	true
}

law CellLawNested(n int) {
	for i in 0..3 {
		for j in 0..3 {
			if i + j == n {
				return true
			}
		}
	}
	true
}

law CellLawBreak(n int) {
	let mut total = 0
	for i in 0..3 {
		if i == n {
			break
		}
		total = total + 1
	}
	total >= 0
}

test CellTestLocal {
	let mut z = 0
	z = 1
	assert z == 1
}

test CellTestField {
	let mut row = CellRow{Name: "a", Sub: CellSub{Count: 0}, M: Map[string, int]{}}
	row.Name = "b"
	row.Sub.Count = 2
	assert row.Name == "b" && row.Sub.Count == 2
}

test CellTestSlice {
	let mut xs = []int{0}
	xs[0] = 2
	assert xs[0] == 2
}

test CellTestMap {
	let mut m = Map[string, int]{}
	m["a"] = 1
	assert m.Len() == 1
}

test CellTestRecordFieldMap {
	let mut row = CellRow{Name: "a", Sub: CellSub{Count: 0}, M: Map[string, int]{}}
	row.M["k"] = 3
	assert row.M.Len() == 1
}

test CellTestPlain {
	let n = uint8(5)
	let b = n & 255
	assert b == n
}

test CellTestNarrow {
	let n = uint8(5)
	let k = uint8(7)
	let b = n & k
	assert b == 5 & 7
}

test CellTestSingle {
	let mut total = 0
	for {
		if total > 0 {
			return
		}
		total = total + 1
	}
}

test CellTestNested {
	let mut total = 0
	for {
		for {
			if total > 0 {
				return
			}
			total = total + 1
		}
	}
}

test CellTestBreak {
	let mut total = 0
	for i in 0..3 {
		if i == 1 {
			break
		}
		total = total + 1
	}
	assert total == 1
}
`

// lawCellObligations is lawCellsProgram's obligations and the kind of
// declaration each is: the cells this program stands for are the ones the
// counter's table needs on its oracle side, so a program that loses one
// must not pass here.
var lawCellObligations = []struct{ name, kind string }{
	{"CellTestLocal", "test"},
	{"CellTestField", "test"},
	{"CellTestSlice", "test"},
	{"CellTestMap", "test"},
	{"CellTestRecordFieldMap", "test"},
	{"CellTestPlain", "test"},
	{"CellTestNarrow", "test"},
	{"CellTestSingle", "test"},
	{"CellTestNested", "test"},
	{"CellTestBreak", "test"},
	{"CellLawLocal", "law"},
	{"CellLawField", "law"},
	{"CellLawSlice", "law"},
	{"CellLawMap", "law"},
	{"CellLawRecordFieldMap", "law"},
	{"CellLawPlain", "law"},
	{"CellLawNarrow", "law"},
	{"CellLawSingle", "law"},
	{"CellLawNested", "law"},
	{"CellLawBreak", "law"},
}

// lawCellsSummary is nb2 laws' interpreter summary: the laws that hold, are
// refused, disagree, of all of them. (Its native summary line is not this
// one: a law without a native link is refused there, which this test does
// not run.)
var lawCellsSummary = regexp.MustCompile("(?m)^laws holds (\\d+) refused (\\d+) disagree (\\d+) of (\\d+)$")

// okObligations reads the "ok …" lines of an ergo test or nb2 asserts
// report into name → kind, which is "law" for "ok law NAME (…)" and "test"
// for "ok NAME (…)".
func okObligations(t *testing.T, out string) map[string]string {
	t.Helper()
	got := make(map[string]string)
	for _, line := range strings.Split(out, "\n") {
		name, found := strings.CutPrefix(line, "ok ")
		if !found {
			continue
		}
		kind := "test"
		if rest, isLaw := strings.CutPrefix(name, "law "); isLaw {
			kind, name = "law", rest
		}
		if i := strings.IndexByte(name, ' '); i >= 0 {
			name = name[:i]
		}
		if name == "" {
			t.Fatalf("report line %q has no obligation name:\n%s", line, out)
		}
		got[name] = kind
	}
	return got
}

// TestLawAndTestCellsAgree runs lawCellsProgram's obligations on the Go
// route (ergo test: the checker's evaluator runs each law's cases and each
// test body) and on the native route (nb2 laws and nb2 asserts: the
// checker's result lowered to mir and run by its interpreter), and requires
// the same verdict for each obligation. The question is what two
// independently lowered routes do with these shapes, and one route is a
// binary this checkout builds (nb2), so the checker's result in process
// cannot answer it: this is a full-tier test that builds and runs both.
func TestLawAndTestCellsAgree(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()

	cli := ergoCLI(t, ctx)
	dir := t.TempDir()
	src := filepath.Join(dir, "cells.ergo")
	if err := os.WriteFile(src, []byte(lawCellsProgram), 0o644); err != nil {
		t.Fatal(err)
	}
	nb2 := filepath.Join(dir, "nb2")
	if out, err := runCompilerUnder(t, ctx, 24<<30, cli, "build", "-o", nb2, "./nb2/cmd/nb2"); err != nil {
		t.Fatalf("build nb2: %v\n%s", err, out)
	}
	std := filepath.Join(repoRoot(), "std")

	out, err := runCompiler(t, ctx, cli, "test", src)
	if err != nil {
		t.Fatalf("ergo test %s: %v\n%s", src, err, out)
	}
	if !strings.Contains(out, "PASS") {
		t.Fatalf("ergo test %s printed no PASS:\n%s", src, out)
	}
	eval := okObligations(t, out)

	lawsOut, err := runCompiler(t, ctx, nb2, "laws", "-std", std, "-seed", "1", src)
	if err != nil {
		t.Fatalf("nb2 laws %s: %v\n%s", src, err, lawsOut)
	}
	assertsOut, err := runCompiler(t, ctx, nb2, "asserts", "-std", std, src)
	if err != nil {
		t.Fatalf("nb2 asserts %s: %v\n%s", src, err, assertsOut)
	}
	native := okObligations(t, assertsOut)

	want := make(map[string]string, len(lawCellObligations))
	tests, laws := 0, 0
	for _, o := range lawCellObligations {
		want[o.name] = o.kind
		if o.kind == "law" {
			laws++
		} else {
			tests++
		}
	}

	// The Go route reports every obligation with its kind, and no other.
	if len(eval) != len(want) {
		t.Errorf("ergo test reports %d obligations, the program has %d:\n%s", len(eval), len(want), out)
	}
	for name, kind := range want {
		got, ok := eval[name]
		if !ok {
			t.Errorf("ergo test does not report %s %s:\n%s", kind, name, out)
			continue
		}
		if got != kind {
			t.Errorf("ergo test reports %s as a %s, the program declares a %s", name, got, kind)
		}
	}
	for name := range eval {
		if _, ok := want[name]; !ok {
			t.Errorf("ergo test reports %s, which the program does not declare:\n%s", name, out)
		}
	}

	// The native route names each test and counts each law; a test or law
	// the native interpreter drops leaves its shape unproven.
	if len(native) != tests {
		t.Errorf("nb2 asserts reports %d tests, the program declares %d:\n%s", len(native), tests, assertsOut)
	}
	for name, kind := range want {
		if kind != "test" {
			continue
		}
		if _, ok := native[name]; !ok {
			t.Errorf("nb2 asserts does not report ok %s:\n%s", name, assertsOut)
		}
	}
	for name := range native {
		if want[name] != "test" {
			t.Errorf("nb2 asserts reports %s, which the program does not declare as a test:\n%s", name, assertsOut)
		}
	}

	m := lawCellsSummary.FindStringSubmatch(lawsOut)
	if m == nil {
		t.Fatalf("nb2 laws prints no summary line:\n%s", lawsOut)
	}
	num := func(i int) int {
		n, err := strconv.Atoi(m[i])
		if err != nil {
			t.Fatalf("nb2 laws summary field %d: %v", i, err)
		}
		return n
	}
	holds, refused, disagree, total := num(1), num(2), num(3), num(4)
	if refused != 0 || disagree != 0 || holds != laws || total != laws {
		t.Errorf("nb2 laws holds %d refused %d disagree %d of %d; want %d laws holding with no refusal or disagreement:\n%s",
			holds, refused, disagree, total, laws, lawsOut)
	}
}
