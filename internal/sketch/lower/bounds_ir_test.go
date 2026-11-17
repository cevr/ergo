package lower

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestBoundsFactsIRAgree is the bounds facts' property on the IR path
// (FLIP F5; ir_bounds.go): on every generated program of the bounds
// property (bounds_property_test.go), each function takes an IR body, and
// the IR reads unchecked exactly the sites the emitter's text reads
// unchecked. TestBoundsFactsSound proves the emitter's sites sound against
// the reference model, so equal sites carry that proof to the IR; a site
// the IR takes that the emitter does not is a fact the IR kept past a
// write or a branch, and one it misses is a proof lost. It lowers in
// process. It catches the ledger's mutants f5-ir-while-keeps-fact,
// f5-ir-assign-keeps-fact, f5-ir-if-fact-leaks, f5-ir-cond-no-fact,
// f5-ir-let-no-fact, f5-ir-proved-index-checked, f5-ir-proved-cut-checked
// and f5-ir-builder-locals-unstable.
//
// Replay: go test -run '^TestBoundsFactsIRAgree$' ./internal/sketch/lower -args -bounds.seed=N
func TestBoundsFactsIRAgree(t *testing.T) {
	if factLowering == "checked" {
		t.Skip("the reference lowering writes no unchecked site")
	}
	sites := 0
	seeds := boundsSeedList()
	if *boundsSeed == 0 {
		// In process, so more seeds than the built property: 36 and 48
		// index by a let whose facts its value gave (assumeLet).
		seeds = append(seeds[:len(seeds):len(seeds)], 36, 48)
	}
	for _, seed := range seeds {
		c := boundsProgram(seed)
		src := c.source(nil)
		text := mustLower(t, fmt.Sprintf("bounds%d", seed), src)
		want := uncheckedSites(text.mainGo())
		got, ir := irUncheckedSites(t, src)
		for _, f := range c.fns {
			if !ir[f.name] {
				t.Fatalf("seed %d: %s took no IR body\n%s\nreplay: %s", seed, f.name, f.source(), boundsReplay(seed))
			}
			for n := range want[f.name] {
				sites++
				if !got[f.name][n] {
					t.Errorf("seed %d: %s's site r%d is unchecked as text, checked on IR\n%s\nreplay: %s", seed, f.name, n, f.source(), boundsReplay(seed))
				}
			}
			for n := range got[f.name] {
				if !want[f.name][n] {
					t.Errorf("seed %d: %s's site r%d is unchecked on IR, checked as text\n%s\nreplay: %s", seed, f.name, n, f.source(), boundsReplay(seed))
				}
			}
		}
	}
	if sites == 0 && *boundsSeed == 0 {
		t.Fatal("no site is unchecked as text: the property compares nothing")
	}
	t.Logf("%d unchecked sites agree", sites)
}

// irUncheckedSites lowers src with IR bodies and reads, from the IR file,
// the sites each function reads through an unchecked helper: the def of a
// local rN whose value is rt.ByteAt, StringAt, StringN or *rt.AddrAt. ir
// names the functions that took an IR body.
func irUncheckedSites(t *testing.T, src string) (sites map[string]map[int]bool, ir map[string]bool) {
	t.Helper()
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, diags := check.Check("main", []*syntax.File{file}, nil)
	if len(diags) > 0 {
		t.Fatalf("%v\n%s", diags, src)
	}
	files, report, err := LowerIR(Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}})
	if err != nil {
		t.Fatalf("LowerIR: %v\n%s", err, src)
	}
	var irf irFile
	for _, f := range files {
		if f.Path == IRFileName {
			if err := json.Unmarshal(f.Data, &irf); err != nil {
				t.Fatal(err)
			}
		}
	}
	ir = map[string]bool{}
	for _, name := range report.IR {
		ir[name] = true
	}
	local := regexp.MustCompile(`^r(\d+)$`)
	sites = map[string]map[int]bool{}
	for _, fn := range irf.Funcs {
		m := map[int]bool{}
		sites[fn.Name] = m
		// A local's index counts the parameters first, which Locals does
		// not list: the first local a def declares is Locals[0].
		base := -1
		var first func([]*irStmt)
		first = func(list []*irStmt) {
			for _, s := range list {
				if (s.K == "def" || s.K == "var") && (base < 0 || s.Local < base) {
					base = s.Local
				}
				first(s.Then)
				first(s.Else)
				first(s.Body)
			}
		}
		first(fn.Body)
		var walk func([]*irStmt)
		walk = func(list []*irStmt) {
			for _, s := range list {
				if k := s.Local - base; s.K == "def" && s.X != nil && k >= 0 && k < len(fn.Locals) && uncheckedForm(s.X) {
					if g := local.FindStringSubmatch(fn.Locals[k].Name); g != nil {
						n, _ := strconv.Atoi(g[1])
						m[n] = true
					}
				}
				walk(s.Then)
				walk(s.Else)
				walk(s.Body)
				for _, c := range s.Cases {
					walk(c.Body)
				}
			}
		}
		walk(fn.Body)
	}
	return sites, ir
}

// uncheckedForm reports x, a call of an unchecked helper of runtime/v1.
func uncheckedForm(x *irExpr) bool {
	if x.K == "deref" && x.X != nil {
		x = x.X
	}
	if x.K != "pcall" || x.T != runtimeImport {
		return false
	}
	switch x.Name {
	case "ByteAt", "StringAt", "StringN", "AddrAt":
		return true
	}
	return false
}
