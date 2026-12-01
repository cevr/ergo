package residue

import (
	"github.com/cevr/ergo/internal/stage0/syntax"
	"testing"
)

// TestWireConstructTokens: the construct's three old forms are found, and
// the codec's and the transport's wire are not (the mutants: a pattern
// that misses a form, or one that reads the word).
func TestWireConstructTokens(t *testing.T) {
	for _, src := range []string{
		"with wire { Store: Mem{} } { f() }\n",
		"let App = wire { Store: Mem{} }\n",
		"let App = wire provides Account needs Config { Store: Mem{} }\n",
	} {
		if !wireConstruct.MatchString(syntax.TokenText(src)) {
			t.Errorf("%q: the old construct is not found", src)
		}
	}
	for _, src := range []string{
		"func Wire(x Port) int { x.N }\n",
		"let b = p.Wire([]byte{})\n",
		"with context { Store: Mem{} } { send(wire) }\n",
		"let wire = 1\n",
		"type Wire = Request\n",
	} {
		if at := wireConstruct.FindString(syntax.TokenText(src)); at != "" {
			t.Errorf("%q: found %q, which is not the construct", src, at)
		}
	}
}
