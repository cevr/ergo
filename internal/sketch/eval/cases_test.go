package eval

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/eval/casegen"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/runtime/testgen"
)

// TestCasePlansRun guards the generated-obligation seam that the scalar and
// collection models do not exercise: a property and law must run their first
// refuting case, not be silently left as generated-case support skips.
// Mutants: reseed-per-case, provider-case-reused, finite-cap-overflow,
// imported-provider-wrong (the native agreement property also guards arguments).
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
		src := p.Source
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
			if result.Name == "law Skips" {
				if result.Status != Skipped || result.Reason == "" {
					t.Fatalf("skip: %+v", result)
				}
				continue
			}
			if result.Name == "Nested" {
				if result.Status != Refuted || result.Case < 4 {
					t.Fatalf("nested generator: %+v", result)
				}
				continue
			}
			if k := p.First[result.Name]; k > 0 {
				if result.Status != Refuted || result.Case != k || result.Cases != k || len(result.Arguments) == 0 {
					t.Fatalf("seed %d: model first case %d; evaluator %+v\n%s\nreplay: ERGO_CASE_SEED=%d go test -run '^TestCasePlansRun$' ./internal/sketch/eval", seed, k, result, src, seed)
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

// TestByteLawsAreListed is LU-BYTE's acceptance: a law over a byte (or an
// int8) has 256 values, so its run lists them all and reaches "proved",
// not "tested" with 100 sampled cases; a refuting value is found at its
// place in the listing (b == 200 is case 201, x == -128 is case 1); two
// bytes (65536 cases) pass CaseCap and are sampled. Red at base: every
// law here was tested. Mutants: byte-domain-unlisted (Domain lists no
// byte), int8-domain-unsigned (int8 listed from 0).
func TestByteLawsAreListed(t *testing.T) {
	pkg := checked(t, `func slot(b byte) int {
	(int(b) * 37 + 11) % 64
}

law SlotFits(b byte) {
	0 <= slot(b) && slot(b) < 64
}

law Not200(b byte) {
	b != 200
}

law NotLowest(x int8) {
	x != -128
}

law Pair(a byte, b byte) {
	a == a && b == b
}
`)
	r, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"law SlotFits":  "Passed proved 256/256 0 []",
		"law Not200":    "Refuted 201/256 201 [{b 200}]",
		"law NotLowest": "Refuted 1/256 1 [{x -128}]",
		"law Pair":      "Passed tested 100/100 0 []",
	}
	for _, x := range r.Results {
		// A refuted result carries no evidence; its total says whether
		// the run listed the domain (256) or sampled it (100).
		status := map[Status]string{Passed: "Passed", Refuted: "Refuted"}[x.Status]
		got := fmt.Sprintf("%s %s %d/%d %d %v", status, x.Evidence, x.Cases, x.TotalCases, x.Case, x.Arguments)
		got = strings.Replace(got, "  ", " ", 1)
		if w, ok := want[x.Name]; !ok || got != w {
			t.Errorf("%s: %s, want %q (%+v)", x.Name, got, w, x)
		}
		delete(want, x.Name)
	}
	for name := range want {
		t.Errorf("no result for %s", name)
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
// package identity mistake.
func TestCaseProviderIdentity(t *testing.T) {
	for seed := 0; seed < 8; seed++ {
		imp := caseImports{}
		makePkg := func(path, src string) *check.Package {
			f, err := syntax.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			p, ds := check.Check(path, []*syntax.File{f}, imp)
			if len(ds) > 0 {
				t.Fatal(ds)
			}
			imp[path] = p
			return p
		}
		makePkg("contract", `type Reader { Read() int, law Holds() { Read() == 0 } }`)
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
		for _, p := range []*check.Package{a, b} {
			r, err := Run(p, DefaultBudget())
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range r.Results {
				seen[p.Path+": "+x.Name] = x.Status
			}
			all = append(all, r.Results...)
		}
		if seen["a: law contract.Reader.Holds for P"] != Passed || seen["b: law contract.Reader.Holds for P"] != Refuted {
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
		b.Steps = streamWork / 2
		report, err = Run(pkg, b)
		if err != nil || report.Results[0].Status != Incomplete || report.Steps > b.Steps {
			t.Fatalf("seed %d: bounded generation %+v %v", seed, report, err)
		}
	}
}
