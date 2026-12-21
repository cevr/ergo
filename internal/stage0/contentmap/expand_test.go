package contentmap_test

import (
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

// memberMapper is a package whose mapper declares the derive's target and
// a function Run (or Touch on Shared, when the payload says so).
const memberMapper = `import content

type Shared {}

func Members(input content.ContentInput) content.MappedErgo {
	let on = if input.Bytes.Text() == "shared" { "func Touch(s Shared) int { 2 }\n" } else { "func Run(q " + input.Target + ") int { 1 }\n" }
	content.MappedErgo{
		Source: "type " + input.Target + " {}\n\n" + on,
		Spans:  content.SourceSpanMap{Entries: []content.SpanMapping{}},
		Diags:  []content.MapperDiag{},
		Digest: []byte{},
	}
}

func plan(payload string) content.Plan {
	let _ = Shared
	content.Plan{Mapper: Members, MediaKind: "x", Bytes: payload.Bytes(), Companions: []content.CompanionAsset{}}
}
`

// The smallest repro of the derive pre-check that keyed functions by bare
// name: two inline derives in one package, each generating Run on its own
// type, which types.md Methods 3 and the checker accept, were refused
// ("Run is already declared in this package: the derive of B generates
// it"). Mutant: cmap-derive-collision-bare-name.
func TestTwoDerivesEachGenerateRunOnTheirOwnType(t *testing.T) {
	imp := &testImporter{pkgs: map[string]*check.Package{}}
	src := memberMapper + `
type A derive plan("a")
type B derive plan("b")

func main() {
	let _ = A.Run() + B.Run()
}
`
	if _, ds := checkPkg(t, imp, "members", map[string]string{"m.ergo": src}, check.Options{}); len(ds) != 0 {
		t.Fatalf("two derives generating Run on their own types: %s", diagMsgs(ds))
	}
}

// Two derives that generate the same function on one type are still
// refused at the second derive, by the message that names it. Mutant:
// cmap-derive-collision-members-never-collide.
func TestSameMethodGeneratedTwiceOnOneTypeIsRefused(t *testing.T) {
	imp := &testImporter{pkgs: map[string]*check.Package{}}
	src := memberMapper + `
type A derive plan("shared")
type B derive plan("shared")

func main() {}
`
	_, ds := checkPkg(t, imp, "twice", map[string]string{"m.ergo": src}, check.Options{})
	if want := "Touch is already declared in this package: the derive of B generates it"; len(ds) == 0 || !strings.Contains(diagMsgs(ds), want) {
		t.Fatalf("got %q, want %q", diagMsgs(ds), want)
	}
}
