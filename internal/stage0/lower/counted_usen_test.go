package lower

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/eval"
)

// TestCountedUseNBelowZeroFaults is the smallest repro of a fixed bug
// (CHECKED-CONVERSION): dense.UseN added uint32(n) to the count, so a
// negative n past the count wrapped it to about four billion holders and
// the value never left the set. Add gives a count of 0, so UseN of -2 is
// -2. The count is now the checked conversion
// of the int sum (types.md, Conversions 5): below zero is the defect. Run
// in process by the evaluator. Mutant only it kills
// (internal/stage0/lower/testdata/mutants.json): dense-usen-wraps.
func TestCountedUseNBelowZeroFaults(t *testing.T) {
	const src = `import dense

func main() needs Console {
	let mut c = dense.NewCounted[string]()
	let id = c.Add("a")
	c.UseN(id, -2)
	Console.Println("\(c.Uses(id))")
}
`
	const want = "panic: conversion at counted.ergo:47:24: -2 does not fit uint32"
	prog := mustLower(t, "counted_usen", src)
	got, err := eval.RunMain(prog.pkg, eval.DefaultBudget(), eval.Process{})
	if err != nil || got.Status != 2 || got.Stdout != "" || !strings.HasPrefix(got.Stderr, want) {
		t.Fatalf("evaluator: %+v, error %v; want status 2 and stderr from %q", got, err, want)
	}
}
