package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std/gostd"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestGoInterfaceArgumentCharges is the diagnostic of interop.md, Purity
// and authority (PURE-TIER-WIDEN): io.Copy is in the pure tier, so a copy
// from a strings.Reader into a bytes.Buffer needs no row, and a copy from a
// value of the Go interface io.Reader, whose Read is any Go's, charges
// go.Foreign at the call.
//
// Mutant it alone catches: pure-iface-arg-free (goIfaceArgs charges
// nothing).
func TestGoInterfaceArgumentCharges(t *testing.T) {
	src := `import go io
import go bytes
import go strings

func fromString(s string) int64 fails go.Error {
	let dst = go.New[bytes.Buffer]()
	try io.Copy(dst, strings.NewReader(s))
}

func fromReader(r io.Reader) int64 fails go.Error {
	let dst = go.New[bytes.Buffer]()
	try io.Copy(dst, r)
}
`
	f, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	_, ds := check.Check("main", []*syntax.File{f}, drvImporter{check.NewGoBindings(gostd.Binding)})
	if len(ds) != 1 || ds[0].Line != 12 || ds[0].Code != "S102" || !strings.Contains(ds[0].Message, "passes io.Reader as io.Reader (whose Read requires {go.Foreign}), requires go.Foreign") {
		t.Fatalf("want one S102 at line 12 naming io.Reader's Read, got %v", ds)
	}
}
