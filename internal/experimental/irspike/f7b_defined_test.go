package irspike

import "testing"

// TestIRDefinedMatchSource is the seeded property over values of types
// defined over a type that is not basic (F7 lane B, GenerateDefined): an
// array type's element by index, a function type's call, and the prelude
// Seq[int] passed on and called. Each program prints the same under both
// lowerings, and the functions that use them have IR bodies. A failing
// seed prints the Ergo source, both outcomes and its replay command.
//
// It builds Go because the decoder reads the element and the signature
// through the defined type, which only the patched compile checks, and a
// value called or read wrong shows only in the compiled program.
func TestIRDefinedMatchSource(t *testing.T) {
	f7Property(t, "TestIRDefinedMatchSource", GenerateDefined, definedFuncs...)
}
