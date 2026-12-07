package check_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestOwnProviderConversionOfAResource is the smallest repro of the
// "ergo fix" panic of 2026-12-07 (FIX-RELEASE-PASS-LEAVES-A-CHECKING-TREE):
// once a type with a Close says "implements Closer", a local of that type
// named as the provider of a with for an operation type that includes
// Closer is converted to it in a lent position, and convertedAt had no
// rule for it ("mem converts a resource to Transport in a position with no
// ownership rule"). The rule (resources R23): the with borrows the place
// for its block and the local stays its owner, so the local is still
// usable after the with, and a hand-off of it inside the block is still
// refused.
func TestOwnProviderConversionOfAResource(t *testing.T) {
	const decls = "type Transport {\n\t..Closer,\n\tSend(s string),\n}\n" +
		"type Mem {} implements Transport, Closer\n" +
		"func Send(_ Mem, s string) {}\n" +
		"func Close(_ Mem) {}\n" +
		"func Talk() needs Transport { Transport.Send(\"x\") }\n" +
		"func Keep(_ own Mem) {}\n"
	check1 := func(body string) []check.Diagnostic {
		t.Helper()
		f, err := syntax.Parse(decls + body)
		if err != nil {
			t.Fatal(err)
		}
		_, ds := check.Check("main", []*syntax.File{f}, nil)
		return ds
	}
	// The local is lent to the with and still owned after it.
	if ds := check1("func main() {\n\tlet mem = Mem\n\twith context { Transport: mem } { Talk() }\n\tKeep(mem)\n}\n"); len(ds) != 0 {
		t.Errorf("a with lending a converted local: want no diagnostic, got %v", ds)
	}
	// The block cannot hand the owner off while the with borrows it.
	ds := check1("func main() {\n\tlet mem = Mem\n\twith context { Transport: mem } {\n\t\tTalk()\n\t\tKeep(mem)\n\t}\n}\n")
	if len(ds) == 0 || !strings.Contains(ds[0].Message, "mem") {
		t.Errorf("a hand-off of the lent provider inside its with: want a refusal naming mem, got %v", ds)
	}
}
