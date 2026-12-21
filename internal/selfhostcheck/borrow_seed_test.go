package selfhostcheck

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// borrowProgram is the seeded program of the overlapping-borrow draws of
// TestCompilerCheckAgrees (as "borrow seed N"): calls two(&xs[a], &xs[b])
// under random guards, with indexes that are constants, immutable
// parameters, a let mut, fields of an immutable record and fields read
// through a borrow. The Go checker's borrows.go is the reference: a seed
// whose S108 sites differ is a site of the ratchet, and borrowProgram(N)
// replays it. It catches the guard mutants of compiler/check/diag
// overlap.ergo (testdata/mutants.json, r4-overlap-*) that the fixture
// L8-captures.neg.ergo leaves alive.
func borrowProgram(seed uint32) string {
	r := rand.New(rand.NewPCG(uint64(seed), 0x626f72726f77))
	idx := []string{"0", "1", "i", "j", "m", "w.i", "w.j", "p.i", "k"}
	pick := func() string { return idx[r.IntN(len(idx))] }
	var b strings.Builder
	b.WriteString("type C { n int }\n\ntype W { i int, j int }\n\n")
	b.WriteString("func two(a mut C, b mut C) {\n\ta.n += 1\n\tb.n += 2\n}\n\n")
	b.WriteString("func run(i int, j int, k int, w W, p mut W) int {\n")
	b.WriteString("\tlet mut m = i\n\tm = m + k\n")
	b.WriteString("\tlet mut xs = []C{C{n: 1}, C{n: 2}, C{n: 3}}\n")
	// stmt writes a statement about the pair (x, y): most calls inside a
	// guard of the pair borrow at the pair, so the guard decides them.
	var stmt func(depth int, indent, x, y string)
	stmt = func(depth int, indent, x, y string) {
		cx, cy := x, y
		if r.IntN(3) == 0 {
			cx, cy = pick(), pick()
		}
		if r.IntN(2) == 0 {
			cx, cy = cy, cx
		}
		guard := x + " " + "%s" + " " + y
		switch c := r.IntN(6); {
		case c == 0 || depth > 2:
			b.WriteString(indent + fmt.Sprintf("two(&xs[%s], &xs[%s])", cx, cy) + "\n")
		case c == 1:
			op := []string{"!=", "=="}[r.IntN(2)]
			join := []string{"", " && i >= 0", " || false"}[r.IntN(3)]
			b.WriteString(indent + "if " + fmt.Sprintf(guard, op) + join + " {\n")
			stmt(depth+1, indent+"\t", x, y)
			b.WriteString(indent + "}\n")
		case c == 2:
			op := []string{"!=", "=="}[r.IntN(2)]
			b.WriteString(indent + "if " + fmt.Sprintf(guard, op) + " {\n" + indent + "\tm = m + 1\n" + indent + "} else {\n")
			stmt(depth+1, indent+"\t", x, y)
			b.WriteString(indent + "}\n")
		case c == 3:
			op := []string{"==", "!="}[r.IntN(2)]
			b.WriteString(indent + "if " + fmt.Sprintf(guard, op) + " {\n" + indent + "\treturn 0\n" + indent + "}\n")
			stmt(depth+1, indent, x, y)
		default:
			stmt(depth+1, indent, x, y)
			stmt(depth+1, indent, pick(), pick())
		}
	}
	for n := 1 + r.IntN(3); n > 0; n-- {
		stmt(0, "\t", pick(), pick())
	}
	b.WriteString("\txs[0].n + m + w.i + p.j + j\n}\n\nfunc main() {}\n")
	return b.String()
}
