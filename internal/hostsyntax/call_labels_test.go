package hostsyntax

import (
	"context"
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	linked "ergo.local/prototype/internal/linked/compiler"
	"ergo.local/prototype/internal/sketch/syntax"
)

// The call-label round trip (CALL-LABELS CL-01, CL-AC5's format half).
// Each seed writes a function whose body holds generated calls: each
// argument positional or labelled (`name: value`), its value a name, a
// literal, a nested call with labels of its own, or a lookalike whose
// colon is not a label's (a keyed record literal `R{X: a}`, a slice
// `xs[a:b]`, a map literal); the arguments on one line or one per line
// with a line comment after some, and an optional trailing block. The
// generator keeps the model: every call's arguments in written order, each
// a label or the kind of its positional value. The property:
//
//   - the Go tree (syntax.Parse, the decoder of compiler/syntax's rows)
//     holds the model: each labelled argument a *syntax.LabeledArg with
//     the label's name, span and colon, each positional one its value;
//   - the view (compiler/syntax's dump, through internal/linked) holds the
//     model's labels in the same order;
//   - the generated spelling is canonical: the formatter prints it back
//     byte for byte, comments included, and a spelling with the blanks
//     around each label's colon perturbed formats to it;
//   - a label outside a call's parentheses (`let v = (x: a)`) is still a
//     parse error: the colon has no new meaning there.
//
// It kills cl-format-sort, cl-format-label-dropped, cl-parse-label-as-key
// and cl-parse-label-off (compiler/syntax/testdata/mutants.json) and
// cl-decode-label-token (internal/sketch/syntax/testdata/mutants.json).
//
// Replay: go test -run '^TestCallLabelFormatRoundTrip$' ./internal/hostsyntax -args -cl.seed=N

var clSeed = flag.Uint64("cl.seed", 0, "run TestCallLabelFormatRoundTrip on this seed alone")

// clGen writes one program and keeps its model.
type clGen struct {
	r *rand.Rand
	// calls is each call's arguments in the order syntax.Inspect meets
	// the calls: "x:" for a label x, else the positional value's Go type.
	calls  [][]string
	labels []string // every label in written order
	// messy is the program with the label colons' blanks perturbed.
	messy strings.Builder
}

var clNames = []string{"x", "y", "from", "to", "s", "old", "repl", "body", "at"}

// value writes one argument's value and returns its canonical and messy
// spellings and its positional kind.
func (g *clGen) value(depth int) (string, string, string) {
	n := 6
	if depth > 1 {
		n = 4
	}
	switch g.r.IntN(n) {
	case 0:
		return "a", "a", "*syntax.Ident"
	case 1:
		return "1", "1", "*syntax.BasicLit"
	case 2:
		return "R{X: a}", "R{X: a}", "*syntax.CompositeLit"
	case 3:
		return "xs[a:b]", "xs[a:b]", "*syntax.SliceExpr"
	case 4:
		return "Map[string, int]{\"k\": 1}", "Map[string, int]{\"k\": 1}", "*syntax.CompositeLit"
	default:
		c, m := g.call(depth+1, false, "g")
		return c, m, "*syntax.CallExpr"
	}
}

// call writes a call of fun, single-line unless multi, and records it.
func (g *clGen) call(depth int, multi bool, fun string) (string, string) {
	at := len(g.calls)
	g.calls = append(g.calls, nil)
	nargs := g.r.IntN(4)
	if depth == 0 && nargs == 0 {
		nargs = 1
	}
	var canon, messy []string
	var comments []string
	for i := 0; i < nargs; i++ {
		// The label is recorded before the value is written: a nested
		// call's labels come after it in written order.
		labelled := g.r.IntN(2) == 0
		name := clNames[g.r.IntN(len(clNames))]
		if labelled {
			g.calls[at] = append(g.calls[at], name+":")
			g.labels = append(g.labels, name)
		}
		v, vm, kind := g.value(depth)
		if labelled {
			canon = append(canon, name+": "+v)
			messy = append(messy, name+[]string{":", " :", ":  ", " : "}[g.r.IntN(4)]+vm)
		} else {
			g.calls[at] = append(g.calls[at], kind)
			canon = append(canon, v)
			messy = append(messy, vm)
		}
		// A comment stands on its own line before its argument, where the
		// formatter aligns nothing.
		comment := ""
		if multi && g.r.IntN(2) == 0 {
			comment = fmt.Sprintf("\t\t// c%d\n", i)
		}
		comments = append(comments, comment)
	}
	if !multi || nargs == 0 {
		return fun + "(" + strings.Join(canon, ", ") + ")", fun + "(" + strings.Join(messy, ", ") + ")"
	}
	var c, m strings.Builder
	c.WriteString(fun + "(\n")
	m.WriteString(fun + "(\n")
	for i := range canon {
		c.WriteString(comments[i] + "\t\t" + canon[i] + ",\n")
		m.WriteString(comments[i] + "\t\t" + messy[i] + ",\n")
	}
	c.WriteString("\t)")
	m.WriteString("\t)")
	return c.String(), m.String()
}

// clProgram is seed's program, its messy spelling and its model.
func clProgram(seed uint64) (string, string, *clGen) {
	g := &clGen{r: rand.New(rand.NewPCG(seed, 0xc1))}
	var canon, messy strings.Builder
	canon.WriteString("func main() {\n")
	messy.WriteString("func main() {\n")
	for n := 1 + g.r.IntN(2); n > 0; n-- {
		c, m := g.call(0, g.r.IntN(3) == 0, "f")
		if g.r.IntN(4) == 0 {
			// The trailing block's work() is a call too, met after
			// the arguments' calls.
			g.calls = append(g.calls, []string{})
			c += " {\n\t\twork()\n\t}"
			m += " {\n\t\twork()\n\t}"
		}
		canon.WriteString("\t" + c + "\n")
		messy.WriteString("\t" + m + "\n")
	}
	canon.WriteString("}\n")
	messy.WriteString("}\n")
	return canon.String(), messy.String(), g
}

// clTreeModel is the model the Go tree holds: each call's arguments in
// Inspect order, and every label with its span checked against src.
func clTreeModel(t *testing.T, src string, f *syntax.File) ([][]string, []string) {
	t.Helper()
	var calls [][]string
	var labels []string
	syntax.Inspect(f, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.CallExpr:
			args := []string{}
			for _, a := range n.Args {
				if l, ok := a.(*syntax.LabeledArg); ok {
					args = append(args, l.Label+":")
					continue
				}
				args = append(args, fmt.Sprintf("%T", a))
			}
			calls = append(calls, args)
		case *syntax.LabeledArg:
			labels = append(labels, n.Label)
			if got := src[n.LabelPos:n.LabelEnd()]; got != n.Label {
				t.Errorf("the label %s spans %q", n.Label, got)
			}
			if src[n.Colon] != ':' {
				t.Errorf("the label %s's colon is at %d, which holds %q", n.Label, n.Colon, src[n.Colon])
			}
		}
		return true
	})
	return calls, labels
}

// clViewLabels is the labels the view's dump holds, in order.
func clViewLabels(dump string) []string {
	var out []string
	for _, line := range strings.Split(dump, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 || f[1] != "LabeledArg" {
			continue
		}
		for _, w := range f {
			if v, ok := strings.CutPrefix(w, "Label="); ok {
				out = append(out, v)
			}
		}
	}
	return out
}

// TestCallLabelFormatRoundTrip is the seeded property (see above).
func TestCallLabelFormatRoundTrip(t *testing.T) {
	n := uint64(300)
	first := uint64(1)
	if *clSeed != 0 {
		first, n = *clSeed, 1
	}
	reached := map[string]bool{}
	for seed := first; seed < first+n; seed++ {
		src, messy, g := clProgram(seed)
		replay := fmt.Sprintf("Replay: go test -run '^TestCallLabelFormatRoundTrip$' ./internal/hostsyntax -args -cl.seed=%d", seed)
		f, err := syntax.Parse(src)
		if err != nil {
			t.Fatalf("seed %d: does not parse: %v\n%s\n%s", seed, err, replay, src)
		}
		calls, labels := clTreeModel(t, src, f)
		if a, b := fmt.Sprint(calls), fmt.Sprint(g.calls); a != b {
			t.Fatalf("seed %d: the Go tree's arguments differ from the model\n%s\n--- source\n%s--- tree\n%s\n--- model\n%s", seed, replay, src, a, b)
		}
		if a, b := fmt.Sprint(labels), fmt.Sprint(g.labels); a != b {
			t.Fatalf("seed %d: the Go tree's labels differ from the model\n%s\n--- source\n%s--- tree\n%s\n--- model\n%s", seed, replay, src, a, b)
		}
		dump, err := linked.Parse(context.Background(), src)
		if err != nil {
			t.Fatalf("seed %d: the view failed: %v\n%s", seed, err, replay)
		}
		if a, b := fmt.Sprint(clViewLabels(dump)), fmt.Sprint(g.labels); a != b {
			t.Fatalf("seed %d: the view's labels differ from the model\n%s\n--- source\n%s--- view\n%s\n--- model\n%s", seed, replay, src, a, b)
		}
		out, err := Source(src)
		if err != nil || out != src {
			t.Fatalf("seed %d: not canonical (%v)\n%s\n--- source\n%s--- formatted\n%s", seed, err, replay, src, out)
		}
		if out, err := Source(messy); err != nil || out != src {
			t.Fatalf("seed %d: the perturbed spelling does not format to the canonical one (%v)\n%s\n--- perturbed\n%s--- formatted\n%s--- want\n%s", seed, err, replay, messy, out, src)
		}
		if len(g.labels) > 0 {
			reached["label"] = true
		}
		if strings.Contains(src, "//") {
			reached["comment"] = true
		}
		if strings.Contains(src, "R{X: a}") {
			reached["record lookalike"] = true
		}
		if strings.Contains(src, "g(") && strings.Contains(src, ": g(") {
			reached["nested labelled call"] = true
		}
	}
	if *clSeed == 0 && len(reached) < 4 {
		t.Errorf("the seeds never reach every case: %v", reached)
	}
	for _, refused := range []string{
		"func main() {\n\tlet v = (x: a)\n}\n",
		"func main() {\n\tx: a\n}\n",
	} {
		if _, err := syntax.Parse(refused); err == nil {
			t.Errorf("a label outside a call's parentheses parsed:\n%s", refused)
		}
	}
}
