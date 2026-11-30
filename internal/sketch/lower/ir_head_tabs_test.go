package lower

import (
	"regexp"
	"testing"

	"ergo.local/prototype/internal/sketch/lower/tabgen"
)

// tabDeclText matches a table the Go text declares (tabulate.go, tabDecl):
// its flags, its values, its fill and the function the fill calls.
var tabDeclText = regexp.MustCompile(`(?m)^var (\w+) \[[0-9]+\]\w+\.MemoFlag\n\nvar (\w+) \[[0-9]+\][^\n]*\n\nfunc (\w+)\(i int, [^\n]*\n\tv := (\w+)\(`)

// TestEveryTableHasOneHeadRecord: each memo table the IR lowering's Go
// text declares (tabulate.go) has exactly one Head.Tabs record of the
// IR files, naming its function, flags, values and fill, so a reader of
// the IR that keeps no table (the native route) reads Ready as false and
// a fill as the call. Seeded programs of tabgen (TestTabulatedAgree's),
// each with at least one table.
//
// Mutant: ir-head-tab-unrecorded (tabulate.go writes a table without its
// record).
func TestEveryTableHasOneHeadRecord(t *testing.T) {
	tables := 0
	for _, seed := range []uint64{1, 2, 3, 4, 5, 6} {
		src, _, _ := tabgen.Program(seed, map[string]bool{})
		files, _, err := LowerIR(factsUnit(t, src))
		if err != nil {
			t.Fatalf("seed %d: LowerIR: %v\n%s", seed, err, src)
		}
		var tabs []irHeadTab
		for _, f := range files {
			if h, ok := irHeadOf(f.Data); ok {
				tabs = append(tabs, h.Tabs...)
			}
		}
		seen := map[irHeadTab]int{}
		for _, tb := range tabs {
			seen[tb]++
		}
		declared := 0
		for _, f := range files {
			for _, m := range tabDeclText.FindAllStringSubmatch(string(f.Data), -1) {
				declared++
				want := irHeadTab{Flags: m[1], Vals: m[2], Fill: m[3], Func: m[4]}
				if seen[want] != 1 {
					t.Errorf("seed %d: the table %+v has %d head records, want 1 (records %+v)\n%s", seed, want, seen[want], tabs, src)
				}
			}
		}
		if declared != len(tabs) {
			t.Errorf("seed %d: %d tables declared, %d head records %+v\n%s", seed, declared, len(tabs), tabs, src)
		}
		tables += declared
	}
	if tables == 0 {
		t.Fatal("no seed's Go text declares a table: the law reaches nothing")
	}
}
