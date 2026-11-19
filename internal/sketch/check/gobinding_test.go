package check_test

import (
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std/gostd"
)

// TestGoStdBindingsCheckClean resolves every declaration of every embedded
// binding of Go's standard library, as a use of each would: a binding that
// ergo bind go wrote checks clean (IG1's acceptance, moved to IG2 with the
// checker that reads bindings). Mutant it alone catches: a binding form
// the checker does not read (a receiver, a host field type, go.Ref, a Go
// import alias such as gocontext).
func TestGoStdBindingsCheckClean(t *testing.T) {
	set := check.NewGoBindings(nil)
	paths := gostd.Paths()
	if len(paths) == 0 {
		t.Fatal("no embedded binding")
	}
	for _, path := range paths {
		if !set.ResolveAll(path) {
			t.Errorf("%s: listed but has no binding", path)
		}
	}
	// One line per distinct message, with its count and first place.
	first, count := map[string]string{}, map[string]int{}
	var order []string
	for _, d := range set.Diagnostics() {
		msg := d[strings.Index(d, " ")+1:]
		msg = msg[strings.Index(msg, " ")+1:]
		if count[msg] == 0 {
			first[msg] = d
			order = append(order, msg)
		}
		count[msg]++
	}
	for _, msg := range order {
		t.Errorf("%d× %s", count[msg], first[msg])
	}
}

// TestGoTotalLineIsBare reads the total line (GO-NOPANIC): only gobind
// writes it, and only as `// ergo:total`, a derived fact with no level
// word; a vouched or otherwise suffixed line is S108 at the declaration.
// Mutant it alone catches: nopanic-total-loose (any text after the marker
// read as the fact).
func TestGoTotalLineIsBare(t *testing.T) {
	const target = "extern go math/bits.Mul64 "
	for _, c := range []struct{ name, line, want string }{
		{"bare", "// ergo:total", ""},
		{"vouched", "// ergo:total (vouched: reviewed)", "the `// ergo:total` line above Mul64 is not `// ergo:total`"},
	} {
		set := check.NewGoBindings(func(path string) (string, bool) {
			b, ok := gostd.Binding(path)
			if path == "math/bits" && ok {
				b = strings.Replace(b, target, c.line+"\n"+target, 1)
			}
			return b, ok
		})
		if !set.ResolveAll("math/bits") {
			t.Fatal("no binding of math/bits")
		}
		var got []string
		for _, d := range set.Diagnostics() {
			if strings.Contains(d, "ergo:total") {
				got = append(got, d)
			}
		}
		switch {
		case c.want == "" && len(got) > 0:
			t.Errorf("%s: %q", c.name, got)
		case c.want != "" && (len(got) != 1 || !strings.Contains(got[0], c.want)):
			t.Errorf("%s: got %q, want one diagnostic with %q", c.name, got, c.want)
		}
	}
}
