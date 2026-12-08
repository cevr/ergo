package eval

import (
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/eval/casegen"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/runtime/testgen"
)

// TestCasePlansRun guards the generated-obligation seam that the scalar and
// collection models do not exercise: a property and law must run their first
// refuting case, not be silently left as generated-case support skips.
// Mutants: reseed-per-case, provider-case-reused, finite-cap-overflow,
// imported-provider-wrong (the native agreement property also guards arguments),
// lgf-noop-func-not-drawn, lgf-noop-preflight-refuses, skip-as-pass, and
// check's lgf-noopfunc-ungeneratable. A law over a function type with no
// generator is a check error (LAW-UNFED), held by check's
// TestUnfedLawIsAnError. A law over an operation type no binding serves is
// skipped (runLawTarget's why), and the generated package carries one so
// the skip is observed: a skip is never a pass.
func TestCasePlansRun(t *testing.T) {
	first, last := uint64(1), uint64(12)
	if s := os.Getenv("ERGO_CASE_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, last = n, n
	}
	for offset := uint64(0); offset <= last-first; offset++ {
		seed := first + offset
		p := casegen.Generate(seed)
		// An operation type no binding serves: its law is skipped, and
		// the pool pays it nothing (it stops before its steps), so the
		// generated package observes the skip (skip-as-pass).
		src := p.Source + "\ntype Unbound { Spin() int, law Spins() { Spin() > 0 } }\n"
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		pkg, ds := check.Check("main", []*syntax.File{f}, nil)
		if len(ds) != 0 {
			t.Fatal(ds)
		}
		b := DefaultBudget()
		b.Seed = seed
		r, err := Run(pkg, b)
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		for _, result := range r.Results {
			seen[result.Name] = true
			if result.Name == "Nested" {
				if result.Status != Refuted || result.Case < 4 {
					t.Fatalf("nested generator: %+v", result)
				}
				continue
			}
			if result.Name == "law Unbound.Spins" {
				if result.Status != Skipped {
					t.Fatalf("seed %d: %s is %s (%s), want skipped: a law no binding serves is never a pass\n%s\nreplay: ERGO_CASE_SEED=%d go test -run '^TestCasePlansRun$' ./internal/stage0/eval", seed, result.Name, result.Status, result.Reason, src, seed)
				}
				continue
			}
			if k := p.First[result.Name]; k > 0 {
				if result.Status != Refuted || result.Case != k || result.Cases != k || len(result.Arguments) == 0 {
					t.Fatalf("seed %d: model first case %d; evaluator %+v\n%s\nreplay: ERGO_CASE_SEED=%d go test -run '^TestCasePlansRun$' ./internal/stage0/eval", seed, k, result, src, seed)
				}
			} else if result.Status != Passed {
				t.Fatalf("seed %d: %+v\n%s", seed, result, src)
			}
			if result.Name == "law Domain" {
				evidence, cases := "proved", 256
				if seed%2 != 0 {
					evidence, cases = "tested", 100
				}
				if result.Evidence != evidence || result.Cases != cases {
					t.Fatalf("seed %d: finite cap: %+v", seed, result)
				}
			}
		}
		for name := range p.First {
			if !seen[name] {
				t.Fatalf("missing %s in %+v", name, r.Results)
			}
		}
	}
}

type caseImports map[string]*check.Package

func (m caseImports) Import(path string) (*check.Package, error) {
	if p := m[path]; p != nil {
		return p, nil
	}
	return check.Std.Import(path)
}

// TestCaseProviderIdentity guards the cross-package binding. Each provider
// package declares implements contract.Reader, so its own run binds the
// imported law (Laws 10, EXC1); package a also imports a package, sorted first, with a
// function of the same short name. Mutant imported-provider-wrong dispatches
// the binding to that package's Read. Local-only laws cannot observe that
// package identity mistake. Package c runs contract's law over a provider
// whose field only contracttest builds: mutant evlaw-builder-of-law-package
// asks the law's package for the builder and skips it.
func TestCaseProviderIdentity(t *testing.T) {
	for seed := 0; seed < 8; seed++ {
		imp := caseImports{}
		makeTest := func(path, src string, under *check.Package) *check.Package {
			f, err := syntax.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			p, ds := check.CheckTest(path, []*syntax.File{f}, imp, under)
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			imp[path] = p
			return p
		}
		makePkg := func(path, src string) *check.Package { return makeTest(path, src, nil) }
		contract := makePkg("contract", `type Reader { Read() int, law Holds() { Read() == 0 } }
type Inner { Get() int }
type Cell { Got() int, law Kept() { Got() != 0 } }`)
		// contracttest's builder of contract.Inner is seen by the package
		// that imports it, not by contract, whose law runs there: Box's
		// field is drawn by it (MX-EVLAW, mutant evlaw-builder-of-law-package).
		makeTest("contracttest", fmt.Sprintf(`import contract
type Held { N int } implements contract.Inner
func NewHeld() Held { Held{N: %d} }
func Get(h Held) int { h.N }`, seed%2), contract)
		c := makePkg("c", `import contract
import contracttest
type Box { r contract.Inner } implements contract.Cell
func Got(b Box) int { b.r.Get() }
func h() contracttest.Held { contracttest.NewHeld() }`)
		makePkg("alt", `type Q {}
func Read(q Q) int { 1 }`)
		a := makePkg("a", fmt.Sprintf(`import alt
import contract
type P {} implements contract.Reader
func Read(p P) int { 0 }
func q() alt.Q { alt.Q }
law Own() { %d >= 0 }`, seed))
		b := makePkg("b", `import contract
type P {} implements contract.Reader
func Read(p P) int { 1 }`)
		seen := map[string]Status{}
		var all []Result
		for _, p := range []*check.Package{a, b, c} {
			r, err := Run(p, DefaultBudget())
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range r.Results {
				seen[p.Path+": "+x.Name] = x.Status
			}
			all = append(all, r.Results...)
		}
		kept := Passed
		if seed%2 == 0 {
			kept = Refuted
		}
		if seen["a: law contract.Reader.Holds for P"] != Passed || seen["b: law contract.Reader.Holds for P"] != Refuted || seen["c: law contract.Cell.Kept for Box"] != kept {
			t.Fatalf("seed %d: bindings %+v", seed, all)
		}
	}
}

// TestCaseBudgetStopsGeneration guards generator-fuel-ignored. A public run's
// total work must at least pay the independent stream's draw/allocation charge;
// the scalar/copy budget properties do not draw strings. No exact interpreter
// instruction count or wall-clock bound is pinned.
func TestCaseBudgetStopsGeneration(t *testing.T) {
	pkg := checked(t, `test Words(s string) { assert true }`)
	for seed := uint64(1); seed <= 12; seed++ {
		r := testgen.New(seed, "Words")
		var streamWork int64
		r.Charge = func(n int64) { streamWork += n }
		for k := 1; k <= 100; k++ {
			r.Start(k)
			_ = r.Str()
		}
		b := DefaultBudget()
		b.Seed = seed
		report, err := Run(pkg, b)
		if err != nil {
			t.Fatal(err)
		}
		if report.Results[0].Status != Passed || report.Steps < streamWork {
			t.Fatalf("seed %d: stream work %d, report %+v", seed, streamWork, report)
		}
		// The budget is each case's (TP-BUILT-FAST): 100 cases of a
		// half share each cannot pay the stream's work.
		b.Steps = streamWork / 2 / 100
		report, err = Run(pkg, b)
		if err != nil || report.Results[0].Status != Incomplete || report.Steps > b.Steps*100 {
			t.Fatalf("seed %d: bounded generation %+v %v", seed, report, err)
		}
	}
}
