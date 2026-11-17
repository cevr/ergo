package fix

import (
	"flag"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
)

var spellSeed = flag.Int64("spell.seed", 0, "replay one seed of TestSpellingKeepsTypes")

// spellElem is an element type of a generated site: its name, a value
// and its zero.
type spellElem struct{ name, value, zero string }

var spellElems = []spellElem{
	{"int", "1", "0"},
	{"int64", "1", "0"},
	{"string", `"a"`, `""`},
	{"bool", "true", "false"},
}

// spellCase is one generated site: its declarations, and the texts its
// function holds after the fix (want) and does not (gone). fixed names
// the case for the reach check; "" when the context does not fix it.
type spellCase struct {
	decls      string
	want, gone []string
	fixed      string
}

// spellSite generates the site k over the element type e. Each is a
// function fK; a site whose context fixes the type arguments expects the
// short form, one whose short form would take another type expects the
// long form kept.
func spellSite(r *rand.Rand, k int, e spellElem) spellCase {
	t, v, z := e.name, e.value, e.zero
	f := fmt.Sprintf("f%d", k)
	some := "Some[" + t + "]"
	short := []string{"Some{Value: " + v + "}"}
	long := []string{some + "{"}
	switch r.Intn(15) {
	case 0:
		return spellCase{fmt.Sprintf("func %s() Option[%s] {\n\treturn %s{Value: %s}\n}\n", f, t, some, v), short, long, "return"}
	case 1:
		return spellCase{fmt.Sprintf("func %s() Option[%s] {\n\t%s{Value: %s}\n}\n", f, t, some, v), short, long, "tail"}
	case 2:
		return spellCase{fmt.Sprintf("func %s() Option[%s] {\n\tlet x Option[%s] = %s{Value: %s}\n\tx\n}\n", f, t, t, some, v), short, long, "typed let"}
	case 3:
		return spellCase{fmt.Sprintf("func take%d(o Option[%s]) Option[%s] {\n\to\n}\n\nfunc %s() Option[%s] {\n\ttake%d(%s{Value: %s})\n}\n", k, t, t, f, t, k, some, v), short, long, "argument"}
	case 4:
		return spellCase{fmt.Sprintf("func %s() Box[Option[%s]] {\n\tBox[Option[%s]]{V: %s{Value: %s}}\n}\n", f, t, t, some, v), []string{"Box{V: Some{Value: " + v + "}}"}, []string{"]]{", some}, "field"}
	case 5:
		return spellCase{fmt.Sprintf("func %s() []Option[%s] {\n\t[]Option[%s]{%s{Value: %s}, None}\n}\n", f, t, t, some, v), short, long, "slice element"}
	case 6:
		return spellCase{fmt.Sprintf("func %s(o Option[%s]) bool {\n\to == %s{Value: %s}\n}\n", f, t, some, v), short, long, "operand of =="}
	case 7:
		c := spellCase{decls: fmt.Sprintf("func %s() int {\n\tlet x = %s{Value: %s}\n\tlet _ = keep(x)\n\t0\n}\n", f, some, v)}
		if t == "int64" {
			// 1 alone is an int: the short form is a Some[int], which
			// checks here too.
			c.want = []string{some + "{Value: 1}"}
			c.fixed = ""
		}
		return c
	case 13:
		c := spellCase{decls: fmt.Sprintf("func %s() Option[%s] {\n\tlet x = %s{Value: %s}\n\tx\n}\n", f, t, some, v)}
		if t == "int64" {
			// The short form is a Some[int], which the result refuses:
			// the change is undone in this function alone.
			c.want = []string{some + "{Value: 1}"}
		}
		return c
	case 14:
		// The binder names a package function, which an as binder may
		// reuse and a pattern name may not: the field form is refused,
		// and the arm only drops its type arguments.
		h := fmt.Sprintf("hit%d", k)
		return spellCase{fmt.Sprintf("func %s() int {\n\t0\n}\n\nfunc %s(o Option[%s]) %s {\n\tmatch o {\n\tcase %s as %s:\n\t\t%s.Value\n\tcase None:\n\t\t%s\n\t}\n}\n", h, f, t, t, some, h, h, z), []string{"case Some as " + h + ":", h + ".Value"}, []string{some}, "field form refused"}
	case 8:
		return spellCase{fmt.Sprintf("func %s(o Option[%s]) %s {\n\tmatch o {\n\tcase %s as s:\n\t\ts.Value\n\tcase None:\n\t\t%s\n\t}\n}\n", f, t, t, some, z), []string{"case Some{Value: s}:\n\t\ts\n"}, []string{some, "s.Value"}, "field pattern"}
	case 9:
		return spellCase{fmt.Sprintf("func %s(o Option[%s]) Option[%s] {\n\tmatch o {\n\tcase %s as s:\n\t\ts\n\tcase None:\n\t\tNone\n\t}\n}\n", f, t, t, some), []string{"case Some as s:"}, []string{some}, "arm read whole"}
	case 10:
		return spellCase{fmt.Sprintf("func %s(s Step[%s]) %s {\n\tmatch s {\n\tcase Go[%s] as g:\n\t\tg.To\n\tcase Halt:\n\t\t%s\n\t}\n}\n", f, t, t, t, z), []string{"case Go as g:"}, []string{"Go["}, "variant arm"}
	case 11:
		return spellCase{fmt.Sprintf("func %s(s Step[%s]) %s {\n\tmatch s {\n\tcase Go[%s]{To: x}:\n\t\tx\n\tcase Halt:\n\t\t%s\n\t}\n}\n", f, t, t, t, z), []string{"case Go{To: x}:"}, []string{"Go["}, "record pattern"}
	default:
		return spellCase{fmt.Sprintf("func %s(w Two[%s, string]) int {\n\tmatch w {\n\tcase Box[%s], Pair[%s, string]:\n\t\t1\n\t}\n}\n", f, t, t, t), []string{"case Box, Pair:"}, []string{"Box[", "Pair["}, "variants listed"}
	}
}

const spellTypes = `type Box[T] { V T }

type Pair[A, B] { L A, R B }

type Go[T] { To T }

type Halt {}

type Step[T] = Go[T] | Halt

type Two[A, B] = Box[A] | Pair[A, B]

func keep[T](x T) T {
	x
}

func main() {
}
`

// TestSpellingKeepsTypes is OPTION-ONE's property: a generated program of
// literals and arms of generic records and variants, each written long,
// in every context that fixes the type arguments (a result, a typed let,
// an argument, a field, a slice element, an operand of ==, a match on an
// Option, a union and a tuple-free list of variants, a record pattern)
// and in one that does not (an untyped let of an int64 payload). Checked:
// the fixed program checks; every literal and every arm pattern of every
// function has the type it had, in order; each fixed site is written
// short and an Option arm read only as s.Value binds the payload, unless
// its binder names a package function (a pattern name may not), where the
// arm only drops its type arguments; the site whose short form would be
// another type stays long; fix twice is fix once. Mutants
// (testdata/mutants.json, option-one-*): the type check of a change
// skipped, a diagnostic undoing every change, an arm list's variants not
// shortened, a record pattern not shortened, the payload reads not
// rewritten, an edit's shift not counted, the refused field form's
// fallback dropped.
func TestSpellingKeepsTypes(t *testing.T) {
	seeds, first := 40, int64(1)
	if *spellSeed != 0 {
		first, seeds = *spellSeed, 1
	}
	reached := map[string]int{}
	for s := first; s < first+int64(seeds); s++ {
		r := rand.New(rand.NewSource(s))
		var b strings.Builder
		b.WriteString(spellTypes)
		var cases []spellCase
		for k := range 3 + r.Intn(6) {
			c := spellSite(r, k, spellElems[r.Intn(len(spellElems))])
			cases = append(cases, c)
			b.WriteString("\n" + c.decls)
		}
		src := b.String()
		replay := fmt.Sprintf("replay: go test -run 'TestSpellingKeepsTypes' ./internal/sketch/fix -spell.seed=%d", s)
		before, diags := spellShapes(src)
		if len(diags) > 0 {
			t.Fatalf("seed %d: the generated program does not check: %v\n%s\n%s", s, diags, src, replay)
		}
		out, _, _ := Spell(src)
		after, diags := spellShapes(out)
		if len(diags) > 0 {
			t.Fatalf("seed %d: the fixed program does not check: %v\n--- before\n%s--- after\n%s%s", s, diags, src, out, replay)
		}
		for fn, want := range before {
			if got := after[fn]; got != want {
				t.Errorf("seed %d: %s's literals and patterns changed type:\n  before %s\n  after  %s\n--- before\n%s--- after\n%s%s", s, fn, want, got, src, out, replay)
			}
		}
		for k, c := range cases {
			body := funcText(out, fmt.Sprintf("f%d", k))
			ok := true
			for _, w := range c.want {
				if !strings.Contains(body, w) {
					ok = false
					t.Errorf("seed %d: f%d (%s) does not hold %q:\n%s\n%s", s, k, c.fixed, w, body, replay)
				}
			}
			for _, g := range c.gone {
				if strings.Contains(body, g) {
					ok = false
					t.Errorf("seed %d: f%d (%s) still holds %q:\n%s\n%s", s, k, c.fixed, g, body, replay)
				}
			}
			if ok && c.fixed != "" {
				reached[c.fixed]++
			}
			if ok && c.fixed == "" && len(c.want) > 0 {
				reached["kept long"]++
			}
		}
		if again, sites, _ := Spell(out); len(sites) > 0 || again != out {
			t.Errorf("seed %d: fix twice is not fix once: %d more changes\n%s", s, len(sites), replay)
		}
	}
	if *spellSeed == 0 {
		for _, what := range []string{"return", "tail", "typed let", "argument", "field", "slice element", "operand of ==", "field pattern", "arm read whole", "variant arm", "record pattern", "variants listed", "field form refused", "kept long"} {
			if reached[what] == 0 {
				t.Errorf("no seed reached %q: %v", what, reached)
			}
		}
	}
}

// spellShapes checks src and returns, per function, the types of its
// literals and its type and record patterns in source order, and the
// diagnostics.
func spellShapes(src string) (map[string]string, []string) {
	a := sketchfront.Check(src)
	var diags []string
	for _, d := range a.Diagnostics {
		diags = append(diags, fmt.Sprintf("%d:%d %s", d.Span.Line, d.Span.Column, d.Message))
	}
	r := a.Root()
	if len(diags) > 0 || r.Package == nil {
		return nil, append(diags, "not checked")
	}
	info := r.Package.Info
	out := map[string]string{}
	for _, d := range r.Files[0].Syntax.Decls {
		fd, ok := d.(*syntax.FuncDecl)
		if !ok {
			continue
		}
		var seq []string
		syntax.Inspect(fd, func(n syntax.Node) bool {
			e, ok := n.(syntax.Expr)
			if !ok {
				return true
			}
			if p := info.Patterns[e]; p != nil {
				if p.Kind == check.PatTypeTest || p.Kind == check.PatRecord {
					seq = append(seq, "pattern "+typeKey(p.Type))
				}
				return true
			}
			if _, ok := e.(*syntax.CompositeLit); ok {
				seq = append(seq, "literal "+typeKey(info.Types[e]))
			}
			return true
		})
		out[fd.Name.Name] = strings.Join(seq, "; ")
	}
	return out, nil
}

// funcText is the text of the function name in src, up to the next
// declaration.
func funcText(src, name string) string {
	i := strings.Index(src, "func "+name+"(")
	if i < 0 {
		return ""
	}
	rest := src[i:]
	if j := strings.Index(rest[1:], "\nfunc "); j >= 0 {
		return rest[:j+1]
	}
	return rest
}
