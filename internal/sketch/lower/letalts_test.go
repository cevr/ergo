package lower

import (
	"regexp"
	"strings"
	"testing"
)

// lineDirective is a Go line directive, or the position a defect message
// names: where a statement stands in the source, which a let and its match
// place differently.
var lineDirective = regexp.MustCompile(`/\*line [^*]*\*/|//line .*| at [0-9]+:[0-9]+`)

// funcF is the Go of the source function f in a lowered main.go, without
// its line directives: the declaration tables and positions around it
// count the source's lines, which the two spellings place differently.
func funcF(goText string) string {
	start := strings.Index(goText, "\nfunc f(")
	if start < 0 {
		return ""
	}
	rest := goText[start+1:]
	if end := strings.Index(rest, "\n}\n"); end >= 0 {
		rest = rest[:end+3]
	}
	return lineDirective.ReplaceAllString(rest, "")
}

// TestLetAlternativesLowerAsTheMatch: a let's alternatives lower to the Go
// of the match they mean, the rest of the block its arm, and a for's to
// that match on each element (grammar.md, Expressions 6, FK7b; the decoder's
// letAlternatives and forAlternatives). The for's element name is the
// decoder's own, so the written loop's is renamed before the comparison.
func TestLetAlternativesLowerAsTheMatch(t *testing.T) {
	const types = "type Wide = Small{N int} | Big{N int}\n\ntype Part = Left{} | Right{}\n\ntype Holder = OnLeft{P Left} | OnRight{P Right}\n\n"
	const main = "\nfunc main() needs Console {\n\tConsole.Println(\"\\(f(Big{2}, []Wide{Small{1}}, OnRight{Right}))\")\n}\n"
	cases := []struct{ name, let, match string }{
		{"top", "func f(w Wide, ws []Wide, h Holder) int {\n\tlet Small{n} | Big{n} = w\n\tlet k = n + 1\n\tk\n}\n",
			"func f(w Wide, ws []Wide, h Holder) int {\n\tmatch w {\n\tcase Small{n}, Big{n}:\n\t\tlet k = n + 1\n\t\tk\n\t}\n}\n"},
		{"nested", "func f(w Wide, ws []Wide, h Holder) int {\n\tlet p = (w, 3)\n\tlet (Small{n} | Big{n}, m) = p\n\tn + m\n}\n",
			"func f(w Wide, ws []Wide, h Holder) int {\n\tlet p = (w, 3)\n\tmatch p {\n\tcase (Small{n}, m), (Big{n}, m):\n\t\tn + m\n\t}\n}\n"},
		{"join", "func f(w Wide, ws []Wide, h Holder) int {\n\tlet OnLeft{p} | OnRight{p} = h\n\tmatch p {\n\tcase Left:\n\t\t1\n\tcase Right:\n\t\t2\n\t}\n}\n",
			"func f(w Wide, ws []Wide, h Holder) int {\n\tmatch h {\n\tcase OnLeft{p}, OnRight{p}:\n\t\tmatch p {\n\t\tcase Left:\n\t\t\t1\n\t\tcase Right:\n\t\t\t2\n\t\t}\n\t}\n}\n"},
		{"last", "func f(w Wide, ws []Wide, h Holder) int {\n\tif ws.Len() > 0 {\n\t\tlet Small{_} | Big{_} = w\n\t}\n\t1\n}\n",
			"func f(w Wide, ws []Wide, h Holder) int {\n\tif ws.Len() > 0 {\n\t\tmatch w {\n\t\tcase Small{_}, Big{_}:\n\t\t}\n\t}\n\t1\n}\n"},
		{"for", "func f(w Wide, ws []Wide, h Holder) int {\n\tlet mut t = 0\n\tfor Small{n} | Big{n} in ws {\n\t\tt = t + n\n\t}\n\tt\n}\n",
			"func f(w Wide, ws []Wide, h Holder) int {\n\tlet mut t = 0\n\tfor element in ws {\n\t\tmatch element {\n\t\tcase Small{n}, Big{n}:\n\t\t\tt = t + n\n\t\t}\n\t}\n\tt\n}\n"},
	}
	for _, c := range cases {
		let := mustLower(t, c.name+"-let", types+c.let+main)
		match := mustLower(t, c.name+"-match", types+c.match+main)
		got := strings.ReplaceAll(funcF(let.mainGo()), "for__element", "element")
		want := funcF(match.mainGo())
		if want == "" {
			t.Fatalf("%s: no func f in\n%s", c.name, match.mainGo())
		}
		if got != want {
			t.Errorf("%s: the let lowers to\n%s\nand the match it means to\n%s", c.name, got, want)
		}
	}
}
