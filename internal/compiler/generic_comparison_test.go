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
