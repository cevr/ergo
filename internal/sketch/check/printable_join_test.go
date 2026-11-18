package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// TestPrintableJoins: printable written before comparable, ordered or
// number joins it (types.md, Text forms 6; DTF2b): the parameter keys a
// Map and prints, a type argument must be both, and printable joins no
// operation type, whose witness would be a second one.
//
// Mutant it kills (check ledger): dtf-join-satisfies (an argument that
// is comparable and not printable is admitted).
func TestPrintableJoins(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"keys a Map", "func Keyed[K printable comparable](a K) string { literal(Map[K, int]{a: 1}) }\n", ""},
		{"argument not printable", "func Keyed[K printable comparable](a K) string { literal(a) }\n\nfunc Pass[U comparable](u U) string { Keyed(u) }\n", "U is not printable"},
		{"an operation type", "type Valid {\n\tCheck() bool,\n}\n\nfunc Show[T printable Valid](v T) string { literal(v) }\n", "printable joins comparable, ordered or number, not Valid"},
	} {
		f, err := syntax.Parse(c.src + "\nfunc main() {}\n")
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		_, diags := check.Check("main", []*syntax.File{f}, nil)
		var got []string
		for _, d := range diags {
			got = append(got, d.Message)
		}
		switch {
		case c.want == "" && len(got) > 0:
			t.Errorf("%s: %v", c.name, got)
		case c.want != "" && (len(got) == 0 || !strings.Contains(strings.Join(got, "\n"), c.want)):
			t.Errorf("%s: diagnostics %v, want one saying %q", c.name, got, c.want)
		}
	}
}
