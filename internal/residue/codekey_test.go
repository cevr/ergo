package residue

import (
	"slices"
	"testing"
)

// TestCodeReachIsWhatTheCodeCanRun: a kept answer is keyed by the code
// that made it, so the reach of a function must hold every declaration it
// can run and every module package those select from: a function it
// calls, a type's methods once the type is named, a method by the name a
// selector spells (an interface call), an import its file names in no
// selector, and the package's initializers. Mutants:
// residue-codekey-no-methods (a type reaches none of its methods),
// residue-codekey-no-selected-method (a selector reaches no method).
func TestCodeReachIsWhatTheCodeCanRun(t *testing.T) {
	src := map[string][]byte{
		"a.go": []byte(`package p

import (
	"m/viacall"
	bb "m/other"
	"m/viamethod"
	"m/viaselect"
)

type V struct{}

func (V) Run() { viamethod.F() }

type U struct{}

func (U) Pick() { viaselect.F() }

func Root() { helper(); var x interface{ Pick() }; x.Pick() }

func helper() { var v V; _ = v; viacall.F() }

func Other() { bb.G() }
`),
		"b.go": []byte(`package p

import (
	_ "m/blank"
	"m/atinit"
)

var _ = atinit.X
`),
	}
	g := readCodeGraph(src, "m")
	imports := func(roots ...string) []string {
		var out []string
		for _, d := range g.reach(roots) {
			out = append(out, g.Decls[d].Imports...)
		}
		return sortedCopy(out)
	}
	want := []string{"atinit", "blank", "viacall", "viamethod", "viaselect"}
	if got := imports("Root"); !slices.Equal(got, want) {
		t.Errorf("Root reaches the packages %v, want %v", got, want)
	}
	if got := imports("Other"); !slices.Contains(got, "other") || slices.Contains(got, "viacall") {
		t.Errorf("Other reaches the packages %v, want other and not viacall", got)
	}
}
