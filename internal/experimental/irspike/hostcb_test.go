package irspike

import "testing"

// TestIRHostCallbacksMatchSource is the seeded property over Go calls that
// take a known variant's callback (GB-CALLBACK, GenerateHostCallback):
// each program prints the same under both lowerings, every wrapper's
// known variant has an IR body (its generic Go call a "pcall" with Go's
// type arguments, its callback passed as it is), and the IR calls each
// variant. The uniform wrappers, called with a bound literal, keep their
// source bodies and their adapters, so both conventions run on the same
// values. A failing seed prints the Ergo source, both outcomes and its
// replay command.
//
// It builds Go because the decoder instantiates each Go function at the
// IR's type arguments and checks the plain callback against Go's
// parameter type, and the source form compiles the variant's fallback
// body: only a compiled and run program shows that both took the
// callback and gave its answers.
//
// Mutants only it kills (testdata/mutants.json): gbcb-known-host-refused,
// gbcb-host-targs-reversed, gbcb-host-callback-adapted,
// gbcb-text-plain-adapted.
func TestIRHostCallbacksMatchSource(t *testing.T) {
	lyProperty(t, "TestIRHostCallbacksMatchSource", GenerateHostCallback,
		[]string{"findKnown", "hasKnown", "inOrderKnown", "mostKnown", "leastKnown", "sameKnown", "orderKnown", "searchKnown"},
		"findKnown", "hasKnown", "inOrderKnown", "mostKnown", "leastKnown", "sameKnown", "orderKnown", "searchKnown")
}
