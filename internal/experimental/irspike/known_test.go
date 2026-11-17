package irspike

import (
	"testing"

	"ergo.local/prototype/internal/sketch/lower"
)

// TestIRKnownCallsMatchSource is the seeded property over known calls
// (IR-FORMS IRF-3, GenerateKnownCall): each program prints the same,
// exits the same and fails with the same defect line under the source
// lowering and the IR, and the IR bodies call the empty-row variants of
// the user combinators and of std's (IRF-3a). A failing seed prints the
// Ergo source, both outcomes and its replay command.
//
// It builds Go because a variant that drops a literal's write to a
// captured local, swallows a failure, or moves a defect shows only in the
// compiled program's output and exit.
func TestIRKnownCallsMatchSource(t *testing.T) {
	var texts []string
	if lower.KnownCallsOn() {
		texts = []string{"mapAllPure", "keepAllPure", "sumByPure", "findIdxPure", "TransformPure", "FilterPure", "FoldPure"}
	}
	if lower.PlacedCallsOn() {
		// IRF-3b: the literals that fail or need Console go to placed
		// copies (FoldAt_i1 is placedSum's); a recursive callee has none.
		texts = append(texts, "mapAllAt_i", "FoldAt_i", "!walkDownAt_i")
	}
	lyProperty(t, "TestIRKnownCallsMatchSource", GenerateKnownCall, texts, "pipeline", "stdPipeline", "mapAllPure", "sumByPure", "placedSum")
}
