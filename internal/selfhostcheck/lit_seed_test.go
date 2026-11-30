package selfhostcheck

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// literalProgram is the seeded program of the function-literal draws of
// TestCompilerCheckAgrees (as "literal seed N"): calls of generic callees
// whose row parameters (the needs row R and the fails row E) and value
// parameter T a function
// literal or a named function binds, in tail, let and typed-let
// positions of functions whose result is an int or a string. The
// literal's open rows are what it writes and what its trys raise (the Go
// checker's call.go funcLit), so the call's result type is checked
// against its context: a silent miss (fleet: serve2(func…) typed nothing,
// so an int went into a string unreported) is a missing site of the
// ratchet, and literalProgram(N) replays it. It catches the mutants
// r9-literal-row-needs, r9-literal-row-fails and r9-try-once
// (compiler/check/expr testdata/mutants.json) and r9-lit-infallible
// (compiler/check/rows), on every Go checker S108 it draws.
func literalProgram(seed uint32) string {
	r := rand.New(rand.NewPCG(uint64(seed), 0x6c69746572))
	var b strings.Builder
	b.WriteString("type A {}\ntype B {}\n\n")
	b.WriteString("func failA() int fails A { A }\nfunc failB() int fails B { B }\n")
	b.WriteString("func one(n int) int { n }\n\n")
	b.WriteString("func serve[R](h func(n int) int needs R) int needs R { h(1) }\n")
	b.WriteString("func serveOwn[R](h own func(n int) int needs R) int needs R { h(1) }\n")
	b.WriteString("func run[E](f func() int fails E) int fails E { try f() }\n")
	b.WriteString("func keep[T, E](f func() T fails E) T fails E { try f() }\n")
	b.WriteString("func both[T, E, R](f func() T fails E needs R) T fails E needs R { try f() }\n\n")
	body := func(result string) string {
		if result == "string" {
			return []string{`{ "x" }`, "{\n\t\tlet q = try failA()\n\t\tif q > 0 { \"a\" } else { \"b\" }\n\t}"}[r.IntN(2)]
		}
		return []string{"{ 3 }", "{ try failA() }", "{ try failB() }", "{\n\t\tlet q = try failB()\n\t\tq + 1\n\t}"}[r.IntN(4)]
	}
	call := func() (string, bool) {
		switch r.IntN(5) {
		case 0:
			if r.IntN(3) == 0 {
				return "serve(one)", false
			}
			return "serve(func(n int) int { n + 1 })", false
		case 1:
			return "serveOwn(func(n int) int { n })", false
		case 2:
			return "run(func() int " + body("int") + ")", true
		case 3:
			res := []string{"int", "string"}[r.IntN(2)]
			return "keep(func() " + res + " " + body(res) + ")", true
		default:
			res := []string{"int", "string"}[r.IntN(2)]
			return "both(func() " + res + " " + body(res) + ")", true
		}
	}
	for i := 0; i < 2+r.IntN(4); i++ {
		result := []string{"int", "string"}[r.IntN(2)]
		fmt.Fprintf(&b, "func r%d() %s fails A | B {\n", i, result)
		c, fails := call()
		if fails {
			c = "try " + c
		}
		zero := map[string]string{"int": "0", "string": `""`}[result]
		switch r.IntN(3) {
		case 0:
			b.WriteString("\t" + c + "\n")
		case 1:
			b.WriteString("\tlet v = " + c + "\n\tv\n")
		default:
			ty := []string{"int", "string"}[r.IntN(2)]
			b.WriteString("\tlet v " + ty + " = " + c + "\n\tlet _ = v\n\t" + zero + "\n")
		}
		b.WriteString("}\n\n")
	}
	b.WriteString("func main() {}\n")
	return b.String()
}
