package irspike

import "testing"

// TestIRHostCallbacksMatchSource is the seeded property over Go calls that
// take a known variant's callback (GB-CALLBACK, GenerateHostCallback):
// each program prints the same under both lowerings, every wrapper's
// known variant has an IR body (its generic Go call a "pcall" with Go's
// type arguments, its callback passed as it is), and the IR calls each
// variant. The uniform wrappers, called with a bound literal, keep their
// source bodies and their adapters, so both conventions run on the same
// values. The sorts are Go functions that write their slice in place
// (GBX2, GB-CALLBACK-2): their variants' IR passes Go the operand the
// value rule gives and takes the written slice as the value, so a kept
// argument prints unchanged. joined passes a live []string to Go's
// strings.Join and its variadic filepath.Join (the operand spread, the
// decoder's dots), and prints it after. A failing seed prints the Ergo source, both
// outcomes and its replay command.
//
// It builds Go because the decoder instantiates each Go function at the
// IR's type arguments and checks the plain callback against Go's
// parameter type, and the source form compiles the variant's fallback
// body: only a compiled and run program shows that both took the
// callback and gave its answers.
//
// Mutants only it kills (testdata/mutants.json): gbcb-known-host-refused,
// gbcb-host-targs-fixed, gbcb-host-callback-adapted,
// gbcb-text-plain-adapted, gbcb2-ir-writes-refused,
// gbcb2-ir-writes-value-unwritten, gbcb2-owned-variant-refused.
func TestIRHostCallbacksMatchSource(t *testing.T) {
	known := []string{"findKnown", "hasKnown", "inOrderKnown", "mostKnown", "leastKnown", "sameKnown", "orderKnown", "searchKnown", "sortedKnown", "stableKnown"}
	lyProperty(t, "TestIRHostCallbacksMatchSource", GenerateHostCallback, append(known, "joined"), append(known, "joined")...)
}
