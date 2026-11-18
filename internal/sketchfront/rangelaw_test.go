package sketchfront

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/build"
	"ergo.local/prototype/internal/sketch/lower"
)

// rangeLawProgram is LAW-UNSAFE's example (lower/rangelaw.go): a user's
// table of 64 slots indexed by slot(k), which the law SlotFits bounds
// over every Key (a listed domain, so ergo test proves it).
const rangeLawProgram = `type Table []int where len(it) == 64

type Key int where 0 <= it && it <= 255

func slot(k Key) int {
	(int(k) * 37 + 11) % 64
}

law SlotFits(k Key) {
	0 <= slot(k) && slot(k) < 64
}

func score(t Table, data []Key) int {
	let mut s = 0
	for k in data {
		let j = slot(k)
		s = s + t[j]
	}
	s
}

func main() needs Console {
	let t = ParseTable([]int{}) catch {
	case Unsatisfied:
		return
	}
	Console.Println("\(score(t, []Key{}))")
}
`

// TestRangeLawLedgerDrivesBuild is LAW-UNSAFE's acceptance, in process:
// ergo test's ledger writer (UpdateLedger) runs the range law and writes
// `law main.SlotFits proved by native …`; the run build on the IR path
// reads it and loads t[j] through runtime/v1's AddrAt, a user's law
// reaching the unchecked load as std's would; a second ergo test changes
// nothing; with the law deleted, the writer prunes its entry and the build
// keeps Go's check. The law's run is a stand-in printing its proved line,
// as the native run does (lower's TestRangeLawEntry holds that line's
// reading). Red at base: the build had no IR body for score (a refined
// slice type fell back to the text emitter) and no range-law entry.
//
// Mutants it alone catches: lawindex-pruned (the writer prunes a
// package-level law's entry its package still declares), lawindex-no-ledger
// (a unit with only a range law reads no ledger).
func TestRangeLawLedgerDrivesBuild(t *testing.T) {
	saved, savedChecks := compilerIdentity, lawChecks
	compilerIdentity = func() (string, error) { return "test", nil }
	lawChecks = func(BuildRequest, func() (build.Input, error)) func([]lower.File, []string) (string, error) {
		return func(_ []lower.File, laws []string) (string, error) {
			var b strings.Builder
			for _, l := range laws {
				b.WriteString("ok law " + l + " (proved: all 256 cases)\n")
			}
			return b.String(), nil
		}
	}
	defer func() { compilerIdentity, lawChecks = saved, savedChecks }()
	path := filepath.Join(t.TempDir(), lower.LedgerFile)
	update := func(src string) int {
		t.Helper()
		n, err := UpdateLedger(checked(t, src), BuildRequest{Mode: build.ModeBuild, Source: "/ergo-test/ledger.ergo", Ledger: path})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	unchecked := func(src string) bool {
		t.Helper()
		a := checked(t, src)
		unit, err := analysisUnit(a, "/ergo-test/ledger.ergo")
		if err != nil {
			t.Fatal(err)
		}
		_, files, err := lowerWithLedger(a, unit, BuildRequest{Mode: build.ModeBuild, Source: "/ergo-test/ledger.ergo", Ledger: path, IR: true}, false)
		if err != nil {
			t.Fatal(err)
		}
		if files == nil {
			files, _, err = lower.LowerIR(unit)
			if err != nil {
				t.Fatal(err)
			}
		}
		for _, f := range files {
			if f.Path == lower.IRFileName {
				return strings.Contains(string(f.Data), `"AddrAt"`)
			}
		}
		t.Fatal("the build wrote no IR file")
		return false
	}
	if n := update(rangeLawProgram); n != 1 {
		t.Fatalf("ergo test wrote %d entries, want 1 (law main.SlotFits)", n)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "law main.SlotFits proved by native h1:") {
		t.Fatalf("the ledger holds\n%s\nwant law main.SlotFits proved by native", data)
	}
	if !unchecked(rangeLawProgram) {
		t.Errorf("the run build with the ledger\n%s\nchecks t[j]; want AddrAt", data)
	}
	if n := update(rangeLawProgram); n != 0 {
		t.Errorf("a second ergo test changed %d entries, want 0", n)
	}
	noLaw := strings.Replace(rangeLawProgram, "law SlotFits(k Key) {\n\t0 <= slot(k) && slot(k) < 64\n}\n", "", 1)
	if n := update(noLaw); n != 1 {
		t.Errorf("ergo test with the law deleted changed %d entries, want 1 (pruned)", n)
	}
	if unchecked(noLaw) {
		t.Error("the run build with no law reads t[j] unchecked")
	}
}
