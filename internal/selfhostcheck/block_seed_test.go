package selfhostcheck

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// blockProgram is the seeded program of the trailing-block draws of
// TestCompilerCheckAgrees (as "block seed N"): calls f(a) { block } of
// local functions whose final parameter is a function with a closed error
// row (each, boom, plain) or one row parameter (retry[E]), in tail, let,
// try and return positions and against a let of another type, with blocks that fail, nest further trailing
// calls or yield a constant. The Go checker's call.go blockLit is the
// reference: a seed whose S101 and S105 sites differ is a site of the
// ratchet, and blockProgram(N) replays it. It catches the rows mutants
// r5-block-* (compiler/check/rows and compiler/check/expr testdata/mutants.json), which the
// fixtures leave alive.
func blockProgram(seed uint32) string {
	r := rand.New(rand.NewPCG(uint64(seed), 0x626c6f636b))
	errs := []string{"A", "B", "C"}
	var b strings.Builder
	b.WriteString("type A {}\ntype B {}\ntype C {}\n\n")
	b.WriteString("func failA() int fails A { A }\nfunc failB() int fails B { B }\nfunc failC() int fails C { C }\n\n")
	b.WriteString("func each(n int, f func() int fails A) int fails A { try f() + n }\n")
	b.WriteString("func plain(n int, f func() int) int { f() + n }\n")
	b.WriteString("func retry[E](n int, f func() int fails E) int fails E | B { try f() + n }\n")
	b.WriteString("func boom(n int, f func() int) int fails C { f() + n }\n")
	// keep's result is its block's tail type (compiler/check/expr
	// blockResult), an int here: `let v bool = keep(…) { … }` is S108.
	b.WriteString("func keep[T, E](n int, f func() T fails E) T fails E { try f() }\n\n")
	var block func(depth int) string
	call := func(depth int) string {
		name := []string{"each", "plain", "retry", "boom", "keep"}[r.IntN(5)]
		return fmt.Sprintf("%s(%d) %s", name, r.IntN(9), block(depth+1))
	}
	block = func(depth int) string {
		c := r.IntN(6)
		if depth > 2 {
			c = r.IntN(2)
		}
		switch c {
		case 0:
			return fmt.Sprintf("{ %d }", r.IntN(9))
		case 1:
			return fmt.Sprintf("{ try fail%s() }", errs[r.IntN(3)])
		case 2:
			return fmt.Sprintf("{ fail%s() }", errs[r.IntN(3)])
		case 3:
			return "{ try " + call(depth) + " }"
		case 4:
			return "{ " + call(depth) + " }"
		default:
			return fmt.Sprintf("{\n\t\tlet q = try fail%s()\n\t\tq + 1\n\t}", errs[r.IntN(3)])
		}
	}
	for i := 0; i < 2+r.IntN(4); i++ {
		var row []string
		for _, e := range errs {
			if r.IntN(2) == 0 {
				row = append(row, e)
			}
		}
		fails := ""
		if len(row) > 0 {
			fails = " fails " + strings.Join(row, " | ")
		}
		fmt.Fprintf(&b, "func r%d() int%s {\n", i, fails)
		switch r.IntN(6) {
		case 5:
			b.WriteString("\tlet v bool = " + call(0) + "\n\tif v { 1 } else { 0 }\n")
		case 0:
			b.WriteString("\t" + call(0) + "\n")
		case 1:
			b.WriteString("\tlet v = try " + call(0) + "\n\tv\n")
		case 2:
			b.WriteString("\tlet v = " + call(0) + "\n\tv\n")
		case 3:
			b.WriteString("\treturn try " + call(0) + "\n")
		default:
			b.WriteString("\tlet v = plain(1) { 2 }\n\tv + try " + call(0) + "\n")
		}
		b.WriteString("}\n\n")
	}
	b.WriteString("func main() {}\n")
	return b.String()
}
