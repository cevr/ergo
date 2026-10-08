package compiler

import "testing"

func TestComparisonLookaheadStopsAtFunctionBoundary(t *testing.T) {
	const source = `fn less(left: i64, right: i64) -> bool {
    left < right
}
fn greater(value: i64) -> bool {
    value > (0)
}
effect fn main() -> string {
    if less(1, 2) {
        if greater(1) { "ok" } else { "bad" }
    } else { "bad" }
}`
	for _, target := range []string{"go", "js"} {
		t.Run(target, func(t *testing.T) {
			r := CompileFor(source, target)
			if !r.Checked {
				t.Fatalf("independent comparison functions were rejected: %+v", r.Diagnostics)
			}
		})
	}
}

func TestGenericLookaheadDoesNotMutateParserState(t *testing.T) {
	tokens, _, diagnostics := lex("Call<T>()")
	if len(diagnostics) != 0 {
		t.Fatal(diagnostics)
	}
	types := map[string]*sourceType{"prior": {Application: "prior"}}
	angles := map[int]bool{77: true}
	p := &parser{tokens: tokens, at: 1, types: types, genericAngles: angles, absent: &absentScan{}}
	if !p.genericApplicationAhead() {
		t.Fatal("bounded generic probe rejected a call application")
	}
	if p.at != 1 || len(types) != 1 || types["prior"] == nil || len(angles) != 1 || !angles[77] {
		t.Fatalf("generic probe mutated parser state: at=%d types=%v angles=%v", p.at, types, angles)
	}
}

func TestGenericLookaheadRefusesMoreThanEightArguments(t *testing.T) {
	const source = `fn bad() -> i64 {
    Box<A, B, C, D, E, F, G, H, I>()
}`
	if result := Compile(source); result.Checked || len(result.Diagnostics) == 0 {
		t.Fatalf("generic application over the argument bound was admitted: %+v", result.Diagnostics)
	}
}
