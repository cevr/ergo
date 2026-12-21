package main

import (
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// prodFixture writes every shape the counter names, so a classifier that
// loses one leaves its cell out of the table.
const prodFixture = `
type Rec {
	m Map[string, int],
	a Sub,
}

type Sub {
	b int,
}

func work(r Rec, xs []int, pp mut int, n int64) {
	let mut local = Map[string, int]{}
	local["a"] = 1
	r.m["b"] = 2
	r.a.b = 5
	xs[1] = 3
	*pp = 4
	let mut z = 0
	z = 1
	let plain = n & 255
	let narrow = uint8(n)
	let k = uint8(7)
	let bound = narrow & k
	let inline = narrow & uint8(3)
	let widened = uint64(uint32(n)) & 255
	for {
		break
	}
	for {
		if n > 0 {
			continue
		}
	}
	for {
		return
	}
	for {
		for {
			return
		}
	}
	for {
		try work(r, xs, pp, n)
	}
}
`

// oracleFixture writes the covered half of prodFixture and none of the
// shapes the production corpus writes without the oracle.
const oracleFixture = `
func work(n int64) {
	let mut z = 0
	z = 1
	let mut m = Map[string, int]{}
	m["a"] = 1
	let xs = []int{1, 2}
	xs[0] = 2
	let plain = n & 255
	let narrow = uint8(n)
	let k = uint8(7)
	let bound = narrow & k
	for {
		break
	}
	for {
		return
	}
	for {
		for {
			return
		}
	}
}

// more binds the same local names as work: each declaration's narrowness is
// its own, so both masks are narrowed local chains.
func more(n int64) {
	let narrow = uint8(n)
	let k = uint8(7)
	let bound = narrow & k
}
`

func parseFixture(t *testing.T, src string) *syntax.File {
	t.Helper()
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatalf("fixture does not parse: %v", err)
	}
	if len(f.Decls) == 0 {
		t.Fatalf("fixture parsed to no declarations")
	}
	return f
}

func TestCorpusCellsTableDeterministicAndFindsUncoveredCells(t *testing.T) {
	prod := []*syntax.File{parseFixture(t, prodFixture)}
	oracle := []*syntax.File{parseFixture(t, oracleFixture)}

	first := Build(prod, oracle)
	second := Build(prod, oracle)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("two builds of the same corpus differ:\nfirst:\n%s\nsecond:\n%s", dump(first), dump(second))
	}
	if len(first) == 0 {
		t.Fatal("the table is empty")
	}
	for i := 1; i < len(first); i++ {
		if first[i-1].Key() >= first[i].Key() {
			t.Fatalf("rows are not sorted by key: %q then %q", first[i-1].Key(), first[i].Key())
		}
	}
	rows := map[string]Row{}
	for _, r := range first {
		rows[r.Key()] = r
		if r.Prod == 0 && r.Oracle == 0 {
			t.Fatalf("cell %s is counted in neither corpus", r.Key())
		}
		if want := r.Prod > 0 && r.Oracle == 0; r.Uncovered() != want {
			t.Fatalf("cell %s: uncovered=%v, want %v", r.Key(), r.Uncovered(), want)
		}
		if want := "COVERED"; r.Uncovered() {
			want = "UNCOVERED"
			if r.Status() != want {
				t.Fatalf("cell %s: status %q, want %q", r.Key(), r.Status(), want)
			}
		} else if r.Status() != want {
			t.Fatalf("cell %s: status %q, want %q", r.Key(), r.Status(), want)
		}
	}

	for _, c := range []struct{ key, status string }{
		{"AssignTarget/Func/Local", "COVERED"},
		{"AssignTarget/Func/MapIndex", "COVERED"},
		{"AssignTarget/Func/SliceIndex", "COVERED"},
		{"BitwiseMask/Func/PlainUnsigned", "COVERED"},
		{"BitwiseMask/Func/NarrowedLocalChain", "COVERED"},
		{"LoopExit/Func/TopLevelBreakContinue", "COVERED"},
		{"LoopExit/Func/SingleForEarlyReturnOrTry", "COVERED"},
		{"LoopExit/Func/NestedDepth2ForEarlyReturnOrTry", "COVERED"},
		{"AssignTarget/Func/RecordFieldMapIndex", "UNCOVERED"},
		{"AssignTarget/Func/NestedField", "UNCOVERED"},
		{"AssignTarget/Func/Deref", "UNCOVERED"},
	} {
		r, ok := rows[c.key]
		if !ok {
			t.Fatalf("missing cell %s; table:\n%s", c.key, dump(first))
		}
		if r.Status() != c.status {
			t.Fatalf("cell %s: status %q, want %q (prod=%d oracle=%d)", c.key, r.Status(), c.status, r.Prod, r.Oracle)
		}
	}

	// The real repository: the table must build, twice alike, and hold a
	// well-formed row per observed cell.
	c, err := Load(repoRoot(t), nil)
	if err != nil {
		t.Fatalf("load the repository corpora: %v", err)
	}
	if len(c.Prod) == 0 || len(c.Oracle) == 0 {
		t.Fatalf("empty corpus: prod=%d oracle=%d programs", len(c.Prod), len(c.Oracle))
	}
	a := Build(c.Prod, c.Oracle)
	b := Build(c.Prod, c.Oracle)
	if !reflect.DeepEqual(a, b) {
		t.Fatalf("two builds of the repository corpus differ")
	}
	if len(a) == 0 {
		t.Fatal("the repository table is empty")
	}
	for i, r := range a {
		if i > 0 && a[i-1].Key() >= r.Key() {
			t.Fatalf("repository rows are not sorted by key: %q then %q", a[i-1].Key(), r.Key())
		}
		if r.Prod == 0 && r.Oracle == 0 {
			t.Fatalf("repository cell %s is counted in neither corpus", r.Key())
		}
		if r.Uncovered() != (r.Prod > 0 && r.Oracle == 0) {
			t.Fatalf("repository cell %s: bad uncovered flag", r.Key())
		}
	}
}

// repoRoot is the repository the test runs in, from this file's path.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

// dump renders the table for a failure message.
func dump(rows []Row) string {
	var b strings.Builder
	for _, r := range rows {
		b.WriteString(r.Key())
		b.WriteString(" ")
		b.WriteString(r.Status())
		b.WriteString("\n")
	}
	return b.String()
}
