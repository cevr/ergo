package irspike

import "testing"

// TestIRAssertEqualityMatchesSource is the seeded property over asserts
// that compare values of types that are not basic and show their
// operands (B-ASSERTEQ, GenerateAssertEqual): records Go compares, a
// record its equality function compares, and unions against their
// variants and each other, with == and !=. The test builds of both paths
// report the same passes and failures, with the same texts, and every
// test gets an IR body. A failing seed prints the Ergo source, both
// outcomes and its replay command.
//
// It builds Go because the reports are the test binaries' output: the
// failure text is built by a generated helper only when an assert fails.
func TestIRAssertEqualityMatchesSource(t *testing.T) {
	testBuildsAgree(t, "TestIRAssertEqualityMatchesSource", GenerateAssertEqual, "ergoTest", assertEqualBodies, "FAIL ", "ok ")
}
