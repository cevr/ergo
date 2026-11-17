package lower

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// The failing owner's seeded property (FILTER-OWN; types.md, Bindings 2;
// ownedParam.failing). cut owns its slice (V5) and can fail after it
// writes it: it keeps the elements below lim in place and fails at the
// first element equal to bad, after it has moved the kept elements before
// it. viaCut consumes its slice into cut, so it is a failing owner too.
// Each seed writes one program that calls them on fresh slices, dead and
// live locals, a slice a catch arm reads, a let mut rebinding, and, through
// a borrow, a local's slice and a record field's (cutAt, cutVia, cutCell);
// half the calls fail. The generator is the reference model: every bind
// copies, so a failing call leaves its caller's slice whole. Lowered with
// the value rule and with the copying lowering "copy", both print the
// model's lines.
//
// A failure prints the seed, the Ergo source and both outputs.
// Replay: go test -run '^TestFailingOwnerAgrees$' ./internal/sketch/lower -args -failing.seed=N

var failingSeed = flag.Uint64("failing.seed", 0, "run TestFailingOwnerAgrees on this seed alone")

const failingPrelude = `type Bad { At int }

type Cell { S []int }

// cut owns s and fails after it writes it.
func cut(s []int, lim int, bad int) []int fails Bad {
	let mut out = s
	let mut k = 0
	for i in 0..len(out) {
		let x = out[i]
		if x == bad {
			return Bad{At: i}
		}
		if x < lim {
			out[k] = x
			k = k + 1
		}
	}
	out[0:k]
}

// viaCut consumes s into cut.
func viaCut(s []int, lim int, bad int) []int fails Bad { cut(s, lim, bad) }

// cutAt, cutVia and cutCell rebind a borrow's slice through a failing
// owner: its old value is copied, so a failure leaves it whole.
func cutAt(p *[]int, lim int, bad int) int fails Bad {
	*p = try cut(*p, lim, bad)
	ds(*p)
}

func cutVia(p *[]int, lim int, bad int) int fails Bad {
	*p = try viaCut(*p, lim, bad)
	ds(*p)
}

func cutCell(c *Cell, lim int, bad int) int fails Bad {
	c.S = try cut(c.S, lim, bad)
	ds(c.S)
}

// cutMut rebinds a let mut through cut and returns its digest, or fails.
func cutMut(s []int, lim int, bad int) int fails Bad {
	let mut xs = s
	xs = try cut(xs, lim, bad)
	len(xs) * 100 + ds(xs)
}

func ds(s []int) int {
	let mut t = len(s) * 1000
	for i, v in s {
		t = t + (i + 1) * v
	}
	t
}

`

// failingGen writes a failing-owner program and its model's output.
type failingGen struct {
	r       *rand.Rand
	b, want strings.Builder
	n       int
	reached map[string]bool
}

func (g *failingGen) line(s string) { g.b.WriteString("\t" + s + "\n") }

// cutModel is cut on a copy of s: the kept elements, or the index of the
// failing element.
func cutModel(s []int, lim, bad int) ([]int, int, bool) {
	var out []int
	for i, x := range s {
		if x == bad {
			return nil, i, false
		}
		if x < lim {
			out = append(out, x)
		}
	}
	return out, 0, true
}

func dsFailing(s []int) int {
	t := len(s) * 1000
	for i, v := range s {
		t += (i + 1) * v
	}
	return t
}

// slice is a slice of 2 to 6 small elements and its literal; a call that
// fails (half of them) puts bad after a kept element that moves.
func (g *failingGen) slice() ([]int, string, int, int) {
	s := make([]int, 2+g.r.IntN(5))
	for i := range s {
		s[i] = g.r.IntN(9)
	}
	lim := 2 + g.r.IntN(5)
	bad := 100
	if g.r.IntN(2) == 0 {
		// A dropped element, then a kept one that cut moves down, then bad.
		s = append(s, lim+1, 0, 77)
		bad = 77
	}
	parts := make([]string, len(s))
	for i, x := range s {
		parts[i] = fmt.Sprint(x)
	}
	return s, "[]int{" + strings.Join(parts, ", ") + "}", lim, bad
}

func (g *failingGen) name() string {
	g.n++
	return fmt.Sprintf("v%d", g.n)
}

// result prints the digest of a cut's result (call is a []int), or of
// []int{0 - at} when it fails at at.
func (g *failingGen) result(call string, s []int, lim, bad int) {
	r := g.name()
	g.line(fmt.Sprintf("let %s = %s catch {\n\tcase Bad as b:\n\t\t[]int{0 - b.At}\n\t}", r, call))
	g.line(fmt.Sprintf("Console.Println(\"\\(ds(%s))\")", r))
	out, at, ok := cutModel(s, lim, bad)
	if !ok {
		out = []int{-at}
	}
	fmt.Fprintf(&g.want, "%d\n", dsFailing(out))
	g.reached[map[bool]string{true: "succeeds", false: "fails"}[ok]] = true
}

// resultInt prints a borrow helper's digest (call is an int), or minus
// the failing index.
func (g *failingGen) resultInt(call string, s []int, lim, bad int) {
	r := g.name()
	g.line(fmt.Sprintf("let %s = %s catch {\n\tcase Bad as b:\n\t\t0 - b.At\n\t}", r, call))
	g.line(fmt.Sprintf("Console.Println(\"\\(%s)\")", r))
	out, at, ok := cutModel(s, lim, bad)
	if ok {
		fmt.Fprintf(&g.want, "%d\n", dsFailing(out))
		g.reached["succeeds"] = true
	} else {
		fmt.Fprintf(&g.want, "%d\n", -at)
		g.reached["fails"] = true
	}
}

func (g *failingGen) stmt() {
	s, lit, lim, bad := g.slice()
	switch g.r.IntN(8) {
	case 0:
		// A fresh argument.
		g.result(fmt.Sprintf("cut(%s, %d, %d)", lit, lim, bad), s, lim, bad)
		g.reached["fresh"] = true
	case 1:
		// A local dead after the call.
		x := g.name()
		g.line(fmt.Sprintf("let %s = %s", x, lit))
		g.result(fmt.Sprintf("cut(%s, %d, %d)", x, lim, bad), s, lim, bad)
		g.reached["dead"] = true
	case 2:
		// A local read again: whole after the call.
		x := g.name()
		g.line(fmt.Sprintf("let %s = %s", x, lit))
		g.result(fmt.Sprintf("viaCut(%s, %d, %d)", x, lim, bad), s, lim, bad)
		g.line(fmt.Sprintf("Console.Println(\"\\(ds(%s))\")", x))
		fmt.Fprintf(&g.want, "%d\n", dsFailing(s))
		g.reached["live"] = true
	case 3:
		// A catch arm reads the argument.
		x, r := g.name(), g.name()
		g.line(fmt.Sprintf("let %s = %s", x, lit))
		g.line(fmt.Sprintf("let %s = ds(cut(%s, %d, %d) catch {\n\tcase Bad:\n\t\t%s\n\t})", r, x, lim, bad, x))
		g.line(fmt.Sprintf("Console.Println(\"\\(%s)\")", r))
		if out, _, ok := cutModel(s, lim, bad); ok {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(out))
		} else {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(s))
		}
		g.reached["catch reads"] = true
	case 4, 5:
		// Through a borrow of a let mut: whole when the call fails.
		x := g.name()
		fn := "cutAt"
		if g.r.IntN(2) == 0 {
			fn = "cutVia"
		}
		g.line(fmt.Sprintf("let mut %s = %s", x, lit))
		g.resultInt(fmt.Sprintf("%s(&%s, %d, %d)", fn, x, lim, bad), s, lim, bad)
		g.line(fmt.Sprintf("Console.Println(\"\\(ds(%s))\")", x))
		if out, _, ok := cutModel(s, lim, bad); ok {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(out))
		} else {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(s))
		}
		g.reached["borrow "+fn] = true
	case 6:
		// Through a borrow of a record's field.
		x := g.name()
		g.line(fmt.Sprintf("let mut %s = Cell{S: %s}", x, lit))
		g.resultInt(fmt.Sprintf("cutCell(&%s, %d, %d)", x, lim, bad), s, lim, bad)
		g.line(fmt.Sprintf("Console.Println(\"\\(ds(%s.S))\")", x))
		if out, _, ok := cutModel(s, lim, bad); ok {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(out))
		} else {
			fmt.Fprintf(&g.want, "%d\n", dsFailing(s))
		}
		g.reached["borrow field"] = true
	default:
		// A let mut rebinding inside cutMut, on a local read again.
		x := g.name()
		g.line(fmt.Sprintf("let %s = %s", x, lit))
		r := g.name()
		g.line(fmt.Sprintf("let %s = cutMut(%s, %d, %d) catch {\n\tcase Bad as b:\n\t\t0 - b.At\n\t}", r, x, lim, bad))
		g.line(fmt.Sprintf("Console.Println(\"\\(%s) \\(ds(%s))\")", r, x))
		if out, at, ok := cutModel(s, lim, bad); ok {
			fmt.Fprintf(&g.want, "%d %d\n", len(out)*100+dsFailing(out), dsFailing(s))
		} else {
			fmt.Fprintf(&g.want, "%d %d\n", -at, dsFailing(s))
		}
		g.reached["rebind"] = true
	}
}

func failingProgram(seed uint64, reached map[string]bool) (src, want string) {
	g := &failingGen{r: rand.New(rand.NewPCG(seed, 0x6661696c)), reached: reached}
	for range 24 {
		g.stmt()
	}
	return failingPrelude + "func main() needs Console {\n" + g.b.String() + "}\n", g.want.String()
}

// failingPaths are the paths the fixed seeds must reach.
var failingPaths = []string{"succeeds", "fails", "fresh", "dead", "live", "catch reads", "borrow cutAt", "borrow cutVia", "borrow field", "rebind"}

// TestFailingOwnerAgrees is the seeded property (see above). It also
// checks the promised forms: under the rule cut and viaCut are failing
// owners, a dead or fresh argument reaches cut with no copy, and each
// borrow's slice is copied.
//
// It builds Go because it compares the runs of built programs with a
// model, and the question is behaviour at run time: what a caller's slice
// holds after a call that wrote it and failed. No in-process check
// observes that, and Ergo has no reference interpreter yet (test-speed T8).
func TestFailingOwnerAgrees(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3}
	if *failingSeed != 0 {
		seeds = []uint64{*failingSeed}
	}
	reached := map[string]bool{}
	type run struct {
		seed      uint64
		src, want string
		name      string
	}
	var runs []run
	var programs []*lowered
	for _, seed := range seeds {
		src, want := failingProgram(seed, reached)
		for _, mode := range []string{"", "copy"} {
			name := fmt.Sprintf("fo%d%s", seed, mode)
			if mode == "" {
				programs = append(programs, lowerValueMode(t, name, src, true))
			} else {
				programs = append(programs, lowerValueMode(t, name, src, true, mode))
			}
			runs = append(runs, run{seed, src, want, name})
		}
	}
	// The promised forms, under the rule (programs[0]) and the copying
	// reference (programs[1]).
	seen := map[string]bool{}
	for i, p := range programs {
		code := p.mainGo()
		rule := i%2 == 0
		if owned := strings.Contains(code, "func cutOwned("); owned != rule {
			t.Errorf("%s: cut lowers an owned body %v, want %v", p.name, owned, rule)
		}
		// A seed that never calls a helper has no Go function for it,
		// and cutCell is inlined at its calls; the runs check those.
		for _, fn := range []string{"cutAt", "cutVia", "cutCell"} {
			if !strings.Contains(code, "func "+fn+"(") {
				continue
			}
			seen[fn] = true
			if body := goFunc(t, code, fn); !strings.Contains(body, "Clone(") {
				t.Errorf("%s: %s hands its borrow's slice to a failing owner with no copy:\n%s", p.name, fn, body)
			}
		}
	}
	if (!seen["cutAt"] || !seen["cutVia"]) && *failingSeed == 0 {
		t.Errorf("the fixed seeds lower only the borrow helpers %v", seen)
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the failing-owner programs do not build (seeds %v)", seeds)
	}
	for _, r := range runs {
		out, stderr, code := runExe(t, exes[r.name])
		if out != r.want || code != 0 {
			t.Errorf("seed %d, %s: the program and the model differ\nReplay: go test -run '^TestFailingOwnerAgrees$' ./internal/sketch/lower -args -failing.seed=%d\n%s\n--- program (exit %d)\n%s%s\n--- model\n%s", r.seed, r.name, r.seed, r.src, code, out, stderr, r.want)
		}
	}
	if *failingSeed == 0 {
		for _, path := range failingPaths {
			if !reached[path] {
				t.Errorf("the fixed seeds never reach %q: %v", path, reached)
			}
		}
	}
}
