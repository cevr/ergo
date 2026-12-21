package anchor

import (
	"strings"
	"testing"
)

const goSrc = `package p

// Close keeps x.
func (a A) Close() { x := 1 }

func (b *B[T]) Close() { x := 1 }

func F() int { return x + 1 }

func G() int { return x + 1 }

var (
	v = x + 1
)
`

const ergoSrc = `package p

import "std/fmt"

// Close keeps x.
func (a A) Close() { let x = 1 }

func (b own *B[T]) Close() { let x = 1 }

func F() int { x + 1 }

law Holds(a int) { x + 1 }

test Holds { x + 1 }

extern go example.com/m.H func H() int { x + 1 }
`

// TestLocate: a row anchored by its declaration finds its from inside that
// declaration's span (doc comment included), whatever else the file holds;
// a method is named with its receiver's type; without a declaration the
// from must be unique in the file. Mutants (testdata/mutants.json):
// anchor-ignores-receiver, anchor-file-wide-count, anchor-span-without-doc.
func TestLocate(t *testing.T) {
	for _, c := range []struct {
		file, src, decl, from string
		inside                string // the text right after from's offset, or "" for an error
	}{
		{"a.go", goSrc, "A.Close", "x := 1", "x := 1 }\n\nfunc (b"},
		{"a.go", goSrc, "B.Close", "x := 1", "x := 1 }\n\nfunc F"},
		{"a.go", goSrc, "F", "x + 1", "x + 1 }\n\nfunc G"},
		{"a.go", goSrc, "G", "x + 1", "x + 1 }\n\nvar"},
		{"a.go", goSrc, "v", "x + 1", "x + 1\n)"},
		{"a.go", goSrc, "A.Close", "keeps x", "keeps x.\nfunc (a"},
		{"a.go", goSrc, "", "x + 1", ""},
		{"a.go", goSrc, "H", "x + 1", ""},
		{"a.ergo", ergoSrc, "A.Close", "let x = 1", "let x = 1 }\n\nfunc (b"},
		{"a.ergo", ergoSrc, "B.Close", "let x = 1", "let x = 1 }\n\nfunc F"},
		{"a.ergo", ergoSrc, "Holds#law", "x + 1", "x + 1 }\n\ntest"},
		{"a.ergo", ergoSrc, "Holds#test", "x + 1", "x + 1 }\n\nextern"},
		{"a.ergo", ergoSrc, "H", "x + 1", "x + 1 }\n"},
		{"a.ergo", ergoSrc, "A.Close", "keeps x", "keeps x.\nfunc (a"},
		{"a.ergo", ergoSrc, "", "x + 1", ""},
		{"a.ergo", ergoSrc, "fmt", "std/fmt", ""},
		{"a.txt", "x + 1", "F", "x + 1", ""},
	} {
		at, err := Locate(c.file, []byte(c.src), c.decl, c.from)
		switch {
		case c.inside == "" && err == nil:
			t.Errorf("Locate(%s, %q, %q) = %d; want an error", c.file, c.decl, c.from, at)
		case c.inside != "" && err != nil:
			t.Errorf("Locate(%s, %q, %q): %v", c.file, c.decl, c.from, err)
		case c.inside != "" && !strings.HasPrefix(c.src[at:], c.inside):
			t.Errorf("Locate(%s, %q, %q) found %q; want %q", c.file, c.decl, c.from, c.src[at:min(len(c.src), at+len(c.inside))], c.inside)
		}
	}
}

// TestEnclosing: the migration names the declaration that holds a text, and
// refuses a text outside every named declaration or across two. Mutant:
// anchor-enclosing-across.
func TestEnclosing(t *testing.T) {
	for _, c := range []struct {
		file, src, text, want string
		ok                    bool
	}{
		{"a.go", goSrc, "return x + 1 }\n\nfunc G", "", false},
		{"a.go", goSrc, "func F() int", "F", true},
		{"a.go", goSrc, "package p", "", false},
		{"a.ergo", ergoSrc, "std/fmt", "", false},
		{"a.ergo", ergoSrc, "law Holds", "Holds#law", true},
	} {
		at := strings.Index(c.src, c.text)
		got, ok := Enclosing(c.file, []byte(c.src), at, len(c.text))
		if got != c.want || ok != c.ok {
			t.Errorf("Enclosing(%s, %q) = %q, %v; want %q, %v", c.file, c.text, got, ok, c.want, c.ok)
		}
	}
}

// TestApply: the edit is made at the located occurrence, not the first in
// the file. Mutant: anchor-apply-first.
func TestApply(t *testing.T) {
	out, err := Apply("a.go", []byte(goSrc), "G", "x + 1", "x - 1")
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(goSrc, "func G() int { return x + 1 }", "func G() int { return x - 1 }", 1); string(out) != want {
		t.Errorf("Apply edited the wrong occurrence:\n%s", out)
	}
}

// stepSrc and stepMinusSrc hold the same two line-wrapped bodies, one with
// a + b twice and one with a - b on the second line.
const stepSrc = `package p

func step(a int, b int) int {
	let x = a + b
	let y = a +
		b
	x * y
}
`

const stepMinusSrc = `package p

func step(a int, b int) int {
	let x = a + b
	let y = a -
		b
	x * y
}
`

// TestLocateSpanRespacedRefusesAmbiguousMatchInDecl: a declaration-anchored
// from whose exact text a formatter's rewrap or respace moved is recovered
// by its lexemes, with runs of whitespace between them equal, but only when
// they match once: two matches are ambiguous and are refused, never anchored
// on the first. The file-wide rule, a literal's own text and two fused
// identifier characters are never relaxed. Mutants (testdata/mutants.json):
// anchor-respaced-picks-first-match, anchor-respaced-relaxes-string-literal.
func TestLocateSpanRespacedRefusesAmbiguousMatchInDecl(t *testing.T) {
	if _, _, err := LocateSpan("p.ergo", []byte(stepSrc), "step", "a  +  b"); err == nil || err.Error() != "its from occurs 2 times in step of p.ergo" {
		t.Errorf("LocateSpan(step, %q) = %v; want its from occurs 2 times in step of p.ergo", "a  +  b", err)
	}
	// The one match that wraps is applied over its whole span, the
	// whitespace between its lexemes included.
	from, to := "a - b", "a * b"
	out, err := Apply("p.ergo", []byte(stepMinusSrc), "step", from, to)
	if err != nil {
		t.Fatal(err)
	}
	if want := strings.Replace(stepMinusSrc, "a -\n\t\tb", to, 1); string(out) != want {
		t.Errorf("Apply did not replace the wrapped span:\n%s", out)
	}
	// A literal's own spacing is its text, not whitespace between lexemes.
	const litSrc = "package p\n\nfunc lit() string {\n\t\"a  +  b\"\n}\n"
	if _, _, err := LocateSpan("p.ergo", []byte(litSrc), "lit", "\"a + b\""); err == nil {
		t.Errorf("LocateSpan(lit) recovered across a literal's spacing")
	}
	// Two fused identifier characters are one lexeme, not two.
	const fusedSrc = "package p\n\nfunc fused() int {\n\treturnx := 1\n\treturn returnx\n}\n"
	if _, _, err := LocateSpan("p.ergo", []byte(fusedSrc), "fused", "return x"); err == nil {
		t.Errorf("LocateSpan(fused) matched a fused identifier")
	}
	// Without a declaration there is no second pass.
	if _, _, err := LocateSpan("p.ergo", []byte(stepMinusSrc), "", from); err == nil {
		t.Errorf("LocateSpan(no decl) relaxed whitespace across the file")
	}
}
