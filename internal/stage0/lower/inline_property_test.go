package lower

import (
	"flag"
	"fmt"
	"go/token"
	"go/types"
	"maps"
	"math/rand/v2"
	"strings"
	"testing"
)

// The seeded property of Ergo-side inlining (inline.go). Each seed writes
// one program over a let mut Box[int], a Box[string] and a let mut Map
// (OPT6: an owned parameter rebound and kept live (grow), std's
// maps.Update with a named pure callback, rebound and kept, and a named
// callback that is pure (triple) or not (viaTriple)). Its statements
// call small functions the rule inlines: a fallible generic read (at)
// caught in place, a callback update whose literal is substituted
// (update, bump), nested inlined calls (twice through pick through at),
// early returns (clampOr), an operand that reads a place a later
// inlined operand writes (diff, swapIn), a let mut read by value and written through
// a borrow in one call (keep), a by-value argument read after a later
// write (sumOf), dot calls on a place (b.clampAt) and on a borrow, and a
// call the rule refuses (a loop, total), and a body that returns its
// result early under a run-time condition and ends in an expression that
// is its failure, caught in place (tailFail: lastOf, lastMiss). The non-generic leaves (clampAt,
// sign) are left to Go's inliner (goLeaf); the helpers whose inlining a
// path checks (raw, swapIn, diff) are generic, so they stay inlined. The program ends in one of seven
// ways: with a division by zero in a named pure callback (apply, crash), normally, with a typed failure of main (try at), with a defect
// raised by an Unreachable three inlined calls deep (deep, mustAt), with
// an index defect in an inlined body inside an exit action (guarded), or
// with an index defect in an inlined body (deep, raw).
//
// Some statements, and sometimes the ending, sit in a loop of one
// iteration: a loop path, where the size test (OPT8) inlines the bodies
// it refuses elsewhere.
//
// The program runs under the new lowering, under the rule before the
// size test (inlineCostLowering "budget"), with every inlined failure at
// its call's join (failLowering "join"), with each growth guard copied
// at its inlined site (coldLowering "copy": pushOn, whose guard the rule
// writes as a call out of line, coldhead.go), under the IR lowering, whose
// inliner is a pass of its own (ir_forms_inline.go; its bodies printed as
// Go, IRGoText), and under the reference (inlineLowering "call"); stdout must equal the model's, a Go fold of the
// same statements, and the exit code and standard error (the typed
// failure, or the defect with its Ergo frames) must be the same under
// both. A failing seed prints the Ergo source, both outputs and its replay
// command. The fixed seeds reach every path in inlinePaths, the new
// lowering inlines calls and substitutes literals, and the reference does
// neither.

var inlineSeed = flag.Uint64("inline.seed", 0, "run TestInlineAgrees on this seed alone")

// inlinePaths are the generator's branches; the fixed seeds reach each.
var inlinePaths = []string{
	"pick-ok", "pick-missing", "bump-ok", "bump-missing", "clamp-neg", "clamp-hi", "clamp-in",
	"twice", "sign", "sumOf", "dot-place", "dot-borrow", "total", "strs", "print", "spill", "keep",
	"own-rebind", "own-kept", "update-named-rebind", "update-named-kept", "named-cb", "impure-cb",
	"end-normal", "end-fail", "end-unreachable", "end-index", "end-literal", "end-exit", "end-named", "loop",
	"cold-grow", "cold-room", "tail-fail-early-ok",
}

// irKnownWrong names the paths the "ir" mode's programs leave out: the IR
// lowering gives each a wrong value or a wrong defect report, by the cause written beside it. The
// change that fixes a cause removes its entry.
var irKnownWrong = map[string]string{
	"keep":          "splice (ir_forms_inline.go) puts a caller's local in place of a parameter the body only reads, though the body writes that local through another argument, a borrow of it",
	"spill":         "ordered (ir_order.go) gives an operand a temporary only when a later one writes statements, so Go may read a place after a later operand's call wrote it",
	"literal-frame": "a defect inside a function literal (the poke and guarded endings): the literal's Go frame is not at the position of its call, so the report's rule for such a frame (runtime/v1/exit.go, add) does not drop it and the report holds one frame too many",
}

const inlinePrelude = `import maps
import scope
import slices

// Stack's pushOn begins with a growth guard: inlined, the guard calls
// pushOn out of line (coldhead.go, BUN5-cold).
type Stack { words []int, top int }

func zerosN(n int) []int { slices.Repeat([]int{0}, n) }

func pushOn(s mut Stack, w int) {
	if s.top >= len(s.words) {
		s.words = slices.Concat(s.words, zerosN(len(s.words) + 1))
	}
	s.words[s.top] = w
	s.top = s.top + 1
}

func sdigest(s mut Stack) int {
	let mut d = s.top
	for i in 0..s.top {
		d = (d * 31 + s.words[i]) % 1000003
	}
	d
}

type Box[T] { items []T, n int }

// lastOf and lastMiss give v early and end in their failure: a parameter
// of the callee's own type parameter (which a call may make v's type too),
// and one of a declared variant. The site's error is still unset where
// they return v.
type Early { N int }

type Late { N int }

type Fate = Early | Late

func fateOf(n int) Fate {
	if n%2 == 0 { Early{N: n} } else { Late{N: n} }
}

func fateNum(f Fate) int {
	match f {
	case Early as e:
		e.N
	case Late as l:
		100 + l.N
	}
}

func lastOf[T, E](v T, e E, bad bool) T fails E {
	if !bad {
		return v
	}
	e
}

func lastMiss(v int, e Missing, bad bool) int fails Missing {
	if !bad {
		return v
	}
	e
}

// tailSame, tailTwo and tailMiss catch them in place, their arguments
// run-time values (a call of constants is folded). The loop keeps each a
// call, and puts the call inside it on a loop path.
func tailSame(v int, e int, bad bool) int {
	let mut d = 0
	for k in 0..2 {
		let r = lastOf[Fate, Fate](fateOf(v + k), fateOf(e + k), bad) catch {
		case Early as x:
			fateOf(x.N + 21)
		case Late as x:
			fateOf(x.N + 41)
		}
		d = d * 5000 + fateNum(r)
	}
	d
}

func tailTwo(v int, e int, bad bool) int {
	let mut d = 0
	for k in 0..2 {
		let r = lastOf[int, Fate](v + k, fateOf(e + k), bad) catch {
		case Early as x:
			x.N + 1000
		case Late as x:
			x.N + 2000
		}
		d = d * 5000 + r
	}
	d
}

func tailMiss(v int, e int, bad bool) int {
	let mut d = 0
	for k in 0..2 {
		let r = lastMiss(v + k, Missing{At: e + k}, bad) catch {
		case Missing as x:
			x.At + 3000
		}
		d = d * 5000 + r
	}
	d
}

type Missing { At int }

func at[T](b mut Box[T], i int) T fails Missing {
	if i < 0 || i >= len(b.items) {
		return Missing{At: i}
	}
	b.items[i]
}

func update[T](b mut Box[T], i int, f func(v mut T)) fails Missing {
	if i < 0 || i >= len(b.items) {
		return Missing{At: i}
	}
	f(&b.items[i])
}

func pick(b mut Box[int], i int) int {
	at(b, i) catch {
	case Missing:
		-1
	}
}

// atVia and bumpVia return a fallible call's result and error as their
// own (OPT9: a return of a call's error, which jumps to its site's
// failure label only when it failed; bumpVia's other failing return keeps
// that label); bumpSlow has a loop, so it stays a call. safeAt declares a failure it never returns (its site has no
// failure label to place).
func atVia(b mut Box[int], i int) int fails Missing {
	at(b, i)
}

func bumpSlow(b mut Box[int], i int) fails Missing {
	for x in b.items {
		if x == -12345 {
			return Missing{At: x}
		}
	}
	if i < 0 || i >= len(b.items) {
		return Missing{At: i}
	}
	b.items[i] = b.items[i] + 1
}

func bumpVia(b mut Box[int], i int) fails Missing {
	if i == -77 {
		return Missing{At: i}
	}
	bumpSlow(b, i)
}

func safeAt(b mut Box[int], i int) int fails Missing {
	clampAt(b, i)
}

func bump(b mut Box[int], i int, d int) {
	update(b, i, func(v mut int) { *v = *v * 3 % 1009 + d }) catch {
	case Missing:
		b.n = b.n + 1
	}
}

func twice(b mut Box[int], i int) int {
	let x = pick(b, i)
	x + pick(b, i + 1)
}

func clampAt(b mut Box[int], i int) int {
	if i < 0 {
		return 0
	}
	if i >= len(b.items) {
		return b.n
	}
	b.items[i]
}

func clampOr[T](b mut Box[T], i int, d T) T {
	if i < 0 {
		return d
	}
	if i >= len(b.items) {
		return d
	}
	b.items[i]
}

func sign(x int) int {
	if x < 0 {
		return -1
	} else if x > 0 {
		return 1
	}
	0
}

func sumOf[T](b Box[T], w func(x T) int) int {
	w(b.items[0]) + b.n
}

func total(b mut Box[int]) int {
	let mut s = 0
	for x in b.items {
		s = s + x
	}
	s
}

func mustAt(b mut Box[int], i int) int {
	at(b, i) catch {
	case Missing:
		Unreachable("no item \(i)")
	}
}

func raw[T](b mut Box[T], i int) T { b.items[i] }

func deep(b mut Box[int], i int, unreachable bool) int {
	if unreachable {
		return mustAt(b, i) + 1
	}
	raw(b, i) + 1
}

func poke(b mut Box[int], i int, k int) {
	update(b, i, func(v mut int) {
		*v = 100 / k
	}) catch {
	case Missing:
	}
}

func swapIn[T](b mut Box[T], i int, v T) T {
	let old = b.items[i]
	b.items[i] = v
	old
}

func diff[T number](x T, y T) T { x - y }

func keep[T](v T, p mut T, w T) T {
	*p = w
	v
}

type Probe = Hit{At int} | Lost{At int}

type Pn { v int }
type Pw { s string }
type Po { c string }
type Ps { at int }

// Ptok is a union Go holds as an interface: a variable of a variant
// passed to weigh is not of its parameter's Go type, so it is converted,
// not substituted (inline-subst-type).
type Ptok = Pn | Pw | Po | Ps

func weigh[T](t Ptok, d T) int {
	match t {
	case Pn as n:
		n.v
	case _:
		0
	}
}

func probeAt[T](p Probe, b mut Box[T]) int {
	match p {
	case Hit as h:
		h.At + b.n
	case Lost:
		-1
	}
}

func guarded(b mut Box[int]) {
	scope.OnExit() {
		let _ = deep(b, 9, false)
	}
}

func digest(b mut Box[int]) int {
	let mut d = b.n
	for x in b.items {
		d = (d * 31 + x) % 1000003
	}
	d
}

// grow owns m (values.go, V5): inlined, it takes m as passed where the
// call hands it over, and a copy where m stays live.
func grow(m Map[int, int], k int) Map[int, int] {
	let mut c = m
	c[k] = k * 2 + 1
	c
}

func bumpOpt(old Option[int]) int {
	match old {
	case Some[int] as v:
		v.Value + 7
	case None:
		300
	}
}

func triple(x int) int { x * 3 % 1009 }

// viaTriple calls a function value: not pure, so an inlined body does not
// call it directly.
func viaTriple(x int) int {
	let h = triple
	h(x)
}

func crash(x int) int { 100 / (x - x) }

func apply(b mut Box[int], i int, f func(x int) int) int {
	if i < 0 || i >= len(b.items) {
		return -1
	}
	f(b.items[i])
}

func dmap(m Map[int, int]) int {
	let mut d = 0
	for k, v in m {
		d = d + k * 7 + v
	}
	d
}
`

// inlineGen writes one program and its model.
type inlineGen struct {
	r       *rand.Rand
	b       strings.Builder
	want    strings.Builder
	items   []int
	n       int
	strs    []string
	mm      map[int]int
	reached map[string]bool
	names   int
	// without names the paths the program leaves out (irKnownWrong).
	without map[string]string
	// words and room model the program's Stack st: its pushed words and
	// the length of its column.
	words []int
	room  int
}

// coldPush writes a push on st (pushOn, whose growth guard is a cold
// head) from its own stream, and runs it on the model.
func (g *inlineGen) coldPush(r *rand.Rand) {
	k := r.IntN(50)
	if r.IntN(2) == 0 {
		g.line(fmt.Sprintf("pushOn(&st, %d)", k))
	} else {
		// An operand the body binds to a local: the out-of-line call
		// passes the local.
		g.line(fmt.Sprintf("pushOn(&st, b.n + %d)", k))
		k += g.n
	}
	if len(g.words) >= g.room {
		g.room += g.room + 1
		g.reached["cold-grow"] = true
	} else {
		g.reached["cold-room"] = true
	}
	g.words = append(g.words, k)
}

// tailFail writes a call of a function that catches in place a body
// which returns its result early and ends in its failure (tailSame,
// tailTwo, tailMiss), from its own stream, and runs it on the model.
func (g *inlineGen) tailFail(r *rand.Rand) {
	v, e, rem := r.IntN(20), r.IntN(20), r.IntN(3)
	bad := g.items[0]%3 == rem
	fate := func(n int) int { return n + n%2*100 }
	form := r.IntN(3)
	d := 0
	for k := range 2 {
		n := e + k // the failure's number
		switch {
		case !bad && form == 0:
			d = d*5000 + fate(v+k)
		case !bad:
			d = d*5000 + v + k
		case form == 0:
			d = d*5000 + fate(n+21+n%2*20)
		case form == 1:
			d = d*5000 + n + 1000 + n%2*1000
		default:
			d = d*5000 + n + 3000
		}
	}
	name := []string{"tailSame", "tailTwo", "tailMiss"}[form]
	g.line(fmt.Sprintf("Console.Println(\"\\(%s(%d, %d, b.items[0] %% 3 == %d))\")", name, v, e, rem))
	g.out("%d", d)
	if !bad {
		g.reached["tail-fail-early-ok"] = true
	}
}

// sdigest is the model of the program's sdigest.
func (g *inlineGen) sdigest() int {
	d := len(g.words)
	for _, x := range g.words {
		d = (d*31 + x) % 1000003
	}
	return d
}

// dmap is the model of the program's dmap.
func dmap(m map[int]int) int {
	d := 0
	for k, v := range m {
		d += k*7 + v
	}
	return d
}

// mapStmt writes one statement over the Map mm (grow, maps.Update) or a
// named callback (apply), and runs it on the model.
func (g *inlineGen) mapStmt(which int) {
	k := g.r.IntN(5)
	switch which {
	case 0:
		g.line(fmt.Sprintf("mm = grow(mm, %d)", k))
		g.mm[k] = k*2 + 1
		g.line("Console.Println(\"\\(dmap(mm))\")")
		g.out("%d", dmap(g.mm))
		g.reached["own-rebind"] = true
	case 1:
		// The argument stays live and is written after the call.
		v := g.name("g")
		g.line(fmt.Sprintf("let %s = grow(mm, %d)", v, k))
		g.line(fmt.Sprintf("mm[%d] = 5", k+10))
		kept := maps.Clone(g.mm)
		kept[k] = k*2 + 1
		g.mm[k+10] = 5
		g.line(fmt.Sprintf("Console.Println(\"\\(dmap(%s)) \\(dmap(mm))\")", v))
		g.out("%d %d", dmap(kept), dmap(g.mm))
		g.reached["own-kept"] = true
	case 2:
		up := maps.Clone(g.mm)
		if old, ok := up[k]; ok {
			up[k] = old + 7
		} else {
			up[k] = 300
		}
		if g.r.IntN(2) == 0 {
			g.line(fmt.Sprintf("mm = maps.Update(mm, %d, bumpOpt)", k))
			g.mm = up
			g.line("Console.Println(\"\\(dmap(mm))\")")
			g.out("%d", dmap(g.mm))
			g.reached["update-named-rebind"] = true
		} else {
			v := g.name("u")
			g.line(fmt.Sprintf("let %s = maps.Update(mm, %d, bumpOpt)", v, k))
			g.line(fmt.Sprintf("Console.Println(\"\\(dmap(%s)) \\(dmap(mm))\")", v))
			g.out("%d %d", dmap(up), dmap(g.mm))
			g.reached["update-named-kept"] = true
		}
	default:
		i := g.index()
		f, path := "triple", "named-cb"
		if g.r.IntN(2) == 0 {
			f, path = "viaTriple", "impure-cb"
		}
		g.line(fmt.Sprintf("Console.Println(\"\\(apply(&b, %d, %s))\")", i, f))
		if v, ok := g.at(i); ok {
			g.out("%d", v*3%1009)
		} else {
			g.out("-1")
		}
		g.reached[path] = true
	}
}

// leftOut reports that the program leaves path out, and writes its lines
// blank: every other statement keeps its line, which a defect's report
// names.
func (g *inlineGen) leftOut(path string, lines int) bool {
	if _, out := g.without[path]; !out {
		return false
	}
	for range lines {
		g.line("")
	}
	return true
}

func (g *inlineGen) line(s string) { g.b.WriteString("\t" + s + "\n") }

func (g *inlineGen) out(format string, args ...any) {
	fmt.Fprintf(&g.want, format+"\n", args...)
}

func (g *inlineGen) name(base string) string {
	g.names++
	return fmt.Sprintf("%s%d", base, g.names)
}

// index is an index in range or out of it, either side.
func (g *inlineGen) index() int { return []int{-1, 0, 1, 2, 3, 5}[g.r.IntN(6)] }

func (g *inlineGen) at(i int) (int, bool) {
	if i < 0 || i >= len(g.items) {
		return 0, false
	}
	return g.items[i], true
}

func (g *inlineGen) pick(i int) int {
	if v, ok := g.at(i); ok {
		return v
	}
	return -1
}

func (g *inlineGen) digest() int {
	d := g.n
	for _, x := range g.items {
		d = (d*31 + x) % 1000003
	}
	return d
}

func (g *inlineGen) stmt() {
	switch n := g.r.IntN(18); n {
	case 14, 15, 16, 17:
		g.mapStmt(n - 14)
	case 0:
		i := g.index()
		g.line(fmt.Sprintf("Console.Println(\"\\(pick(&b, %d))\")", i))
		g.out("%d", g.pick(i))
		if _, ok := g.at(i); ok {
			g.reached["pick-ok"] = true
		} else {
			g.reached["pick-missing"] = true
		}
		// The failures of atVia's inlined body, a returned call's error,
		// at a catch whose value is named (failJump), and into a let mut;
		// safeAt never fails.
		a, m, s := g.name("a"), g.name("m"), g.name("s")
		g.line(fmt.Sprintf("let %s = atVia(&b, %d) catch {\n\tcase Missing:\n\t\t-2\n\t}", a, i))
		g.line(fmt.Sprintf("let mut %s = 0", m))
		g.line(fmt.Sprintf("%s = atVia(&b, %d) catch {\n\tcase Missing:\n\t\t-3\n\t}", m, i+1))
		g.line(fmt.Sprintf("let %s = safeAt(&b, %d) catch {\n\tcase Missing:\n\t\t-4\n\t}", s, i))
		g.line(fmt.Sprintf("Console.Println(\"\\(%s) \\(%s) \\(%s)\")", a, m, s))
		via := func(i, d int) int {
			if v, ok := g.at(i); ok {
				return v
			}
			return d
		}
		g.out("%d %d %d", via(i, -2), via(i+1, -3), g.clamp(i))
		g.line(fmt.Sprintf("bumpVia(&b, %d) catch {\n\tcase Missing:\n\t\tb.n = b.n + 1\n\t}", i))
		if _, ok := g.at(i); ok {
			g.items[i]++
		} else {
			g.n++
		}
	case 1:
		i, d := g.index(), g.r.IntN(50)
		g.line(fmt.Sprintf("bump(&b, %d, %d)", i, d))
		if _, ok := g.at(i); ok {
			g.items[i] = g.items[i]*3%1009 + d
			g.reached["bump-ok"] = true
		} else {
			g.n++
			g.reached["bump-missing"] = true
		}
	case 2:
		i := g.index()
		g.line(fmt.Sprintf("Console.Println(\"\\(clampAt(&b, %d))\")", i))
		switch v, ok := g.at(i); {
		case i < 0:
			g.out("0")
			g.reached["clamp-neg"] = true
		case !ok:
			g.out("%d", g.n)
			g.reached["clamp-hi"] = true
		default:
			g.out("%d", v)
			g.reached["clamp-in"] = true
		}
	case 3:
		i := g.index()
		v := g.name("t")
		g.line(fmt.Sprintf("let %s = twice(&b, %d)", v, i))
		g.line(fmt.Sprintf("Console.Println(\"\\(%s)\")", v))
		g.out("%d", g.pick(i)+g.pick(i+1))
		g.reached["twice"] = true
	case 4:
		x := g.r.IntN(7) - 3
		g.line(fmt.Sprintf("Console.Println(\"\\(sign(%d) + sign(pick(&b, 0) - %d))\")", x, x))
		s := func(x int) int {
			switch {
			case x < 0:
				return -1
			case x > 0:
				return 1
			}
			return 0
		}
		g.out("%d", s(x)+s(g.pick(0)-x))
		g.reached["sign"] = true
	case 5:
		// The by-value argument is read before the write that follows.
		v, c := g.name("s"), g.r.IntN(9)+1
		g.line(fmt.Sprintf("let %s = sumOf(b, func(x int) int { x * %d })", v, c))
		want := 0
		if len(g.items) > 0 {
			want = g.items[0]*c + g.n
		}
		g.line("b.items[0] = b.items[0] + 1000")
		g.items[0] += 1000
		g.line(fmt.Sprintf("Console.Println(\"\\(%s)\")", v))
		g.out("%d", want)
		g.reached["sumOf"] = true
	case 6:
		i := g.index()
		g.line(fmt.Sprintf("Console.Println(\"\\(b.clampOr(%d, -5))\")", i))
		g.out("%d", g.clampOr(i))
		g.reached["dot-place"] = true
	case 7:
		i := g.index()
		p := g.name("p")
		g.line(fmt.Sprintf("let %s = &b", p))
		g.line(fmt.Sprintf("Console.Println(\"\\(%s.clampOr(%d, -5) + %s.clampOr(%d, -5))\")", p, i, p, i+1))
		g.out("%d", g.clampOr(i)+g.clampOr(i+1))
		g.reached["dot-borrow"] = true
	case 8:
		g.line("Console.Println(\"\\(total(&b))\")")
		t := 0
		for _, x := range g.items {
			t += x
		}
		g.out("%d", t)
		g.reached["total"] = true
	case 9:
		i := []int{0, 1, 4}[g.r.IntN(3)]
		w := g.name("w")
		g.line(fmt.Sprintf("let %s = at(&ws, %d) catch {\n\tcase Missing:\n\t\t\"none\"\n\t}", w, i))
		g.line("Console.Println(" + w + ")")
		if i < len(g.strs) {
			g.out("%s", g.strs[i])
		} else {
			g.out("none")
		}
		g.reached["strs"] = true
	case 12:
		// The first operand reads a place the second one, an inlined
		// call, writes: the operand is evaluated first, as the call's is.
		v := g.r.IntN(20)
		if g.leftOut("spill", 1) {
			return
		}
		g.line(fmt.Sprintf("Console.Println(\"\\(diff(b.items[0], swapIn(&b, 0, %d)))\")", v))
		g.out("0")
		g.items[0] = v
		g.reached["spill"] = true
	case 13:
		// A let mut read by value and written through a borrow in one
		// call: the parameter keeps the value it had at the call.
		c, k, w := g.name("c"), g.r.IntN(20), g.r.IntN(20)+20
		if !g.leftOut("keep", 3) {
			g.line(fmt.Sprintf("let mut %s = %d", c, k))
			g.line(fmt.Sprintf("let k%s = keep(%s, &%s, %d)", c, c, c, w))
			g.line(fmt.Sprintf("Console.Println(\"\\(k%s) \\(%s)\")", c, c))
			g.out("%d %d", k, w)
			g.reached["keep"] = true
		}
		// A variant operand of a union parameter: its Go type is not the
		// parameter's, so it is converted, not substituted.
		h := g.name("h")
		g.line(fmt.Sprintf("let %s = Hit{At: %d}", h, k))
		g.line(fmt.Sprintf("Console.Println(\"\\(probeAt(%s, &b))\")", h))
		g.out("%d", k+g.n)
		pn := g.name("pn")
		g.line(fmt.Sprintf("let %s = Pn{v: %d}", pn, w))
		g.line(fmt.Sprintf("Console.Println(\"\\(weigh(%s, 0))\")", pn))
		g.out("%d", w)
	case 10:
		v := g.r.IntN(20)
		g.line(fmt.Sprintf("b.items = b.items.Append(%d)", v))
		g.items = append(g.items, v)
	default:
		g.line("Console.Println(\"\\(digest(&b))\")")
		g.out("%d", g.digest())
		g.reached["print"] = true
	}
}

func (g *inlineGen) clampOr(i int) int {
	if v, ok := g.at(i); ok {
		return v
	}
	return -5
}

func (g *inlineGen) clamp(i int) int {
	v, ok := g.at(i)
	switch {
	case i < 0:
		return 0
	case !ok:
		return g.n
	}
	return v
}

// inlineProgram is the program, the model's stdout and how it ends.
func inlineProgram(seed uint64, reached map[string]bool) (src, want string) {
	return inlineProgramWithout(seed, reached, nil)
}

// inlineProgramWithout is inlineProgram without the given paths.
func inlineProgramWithout(seed uint64, reached map[string]bool, without map[string]string) (src, want string) {
	g := &inlineGen{r: rand.New(rand.NewPCG(seed, 0x494e4c4e)), reached: reached, without: without}
	g.items = []int{4, 7, 1}
	g.strs = []string{"a", "bc"}
	g.line("let mut b = Box[int]{items: []int{4, 7, 1}, n: 0}")
	g.line("let mut ws = Box[string]{items: []string{\"a\", \"bc\"}, n: 0}")
	g.line("ws.n = 1")
	g.line("let mut mm = Map[int, int]{}")
	g.line("mm[0] = 1")
	g.line("mm = maps.Update(mm, 0, bumpOpt)")
	g.mm = map[int]int{0: 8}
	// A separate stream puts a statement on a loop path (a loop of one
	// iteration), where the size test inlines the larger bodies (OPT8),
	// and keeps the statements each fixed seed writes.
	loops := rand.New(rand.NewPCG(seed, 0x4c4f4f50))
	// A third stream writes the pushes on st, so the other statements
	// stay those each fixed seed wrote before them.
	cold := rand.New(rand.NewPCG(seed, 0x434f4c44))
	// A fourth writes the bodies that end in their failure (tailFail).
	tails := rand.New(rand.NewPCG(seed, 0x5441494c))
	g.line("let mut st = Stack{words: []int{}, top: 0}")
	for range 24 {
		if tails.IntN(4) == 0 {
			tail := func() { g.tailFail(tails) }
			if tails.IntN(2) == 0 {
				g.onLoop(tail)
			} else {
				tail()
			}
		}
		if cold.IntN(2) == 0 {
			push := func() { g.coldPush(cold) }
			if cold.IntN(2) == 0 {
				g.onLoop(push)
			} else {
				push()
			}
		}
		if loops.IntN(3) == 0 {
			g.onLoop(g.stmt)
		} else {
			g.stmt()
		}
	}
	g.line("Console.Println(\"\\(digest(&b)) \\(dmap(mm)) \\(sdigest(&st))\")")
	g.out("%d %d %d", g.digest(), dmap(g.mm), g.sdigest())
	end := func() {
		g.ending(seed)
	}
	if loops.IntN(2) == 0 {
		g.onLoop(end)
	} else {
		end()
	}
	return inlinePrelude + "func main() fails Missing needs Console {\n" + g.b.String() + "}\n", g.want.String()
}

// onLoop writes the statements of write inside a loop that runs once.
func (g *inlineGen) onLoop(write func()) {
	v := g.name("once")
	g.line("let mut " + v + " = true")
	g.line("for " + v + " {")
	g.line(v + " = false")
	write()
	g.line("}")
	g.reached["loop"] = true
}

// ending writes the end of the program.
func (g *inlineGen) ending(seed uint64) {
	switch seed % 7 { // each ending in any seven consecutive seeds
	case 0:
		g.reached["end-normal"] = true
	case 6:
		// A division by zero in a named pure function an inlined body
		// calls directly.
		g.line("Console.Println(\"\\(apply(&b, 0, crash))\")")
		g.reached["end-named"] = true
	case 5:
		// An index defect in an inlined body inside an exit action: the
		// Go closure around the action calls it at the position of the
		// inlined call, which the report writes once.
		if g.leftOut("literal-frame", 1) {
			return
		}
		g.line("guarded(&b)")
		g.reached["end-exit"] = true
	case 4:
		// A division by zero in a literal substituted into an inlined
		// body, itself inlined.
		if g.leftOut("literal-frame", 1) {
			return
		}
		g.line("poke(&b, 0, 0)")
		g.reached["end-literal"] = true
	case 1:
		g.line("let x = try at(&b, 9)")
		g.line("Console.Println(\"\\(x)\")")
		g.reached["end-fail"] = true
	case 2:
		g.line("Console.Println(\"\\(deep(&b, 9, true))\")")
		g.reached["end-unreachable"] = true
	default:
		g.line("Console.Println(\"\\(deep(&b, 9, false))\")")
		g.reached["end-index"] = true
	}
}

// lowerInlineMode lowers src under the new lowering, or under the
// reference (ref: inlineLowering "call"), and returns the lowering's
// counts.
func lowerInlineMode(t *testing.T, name, src string, ref bool) (*lowered, knownStats) {
	t.Helper()
	saved, savedHook := inlineLowering, statsHook
	defer func() { inlineLowering, statsHook = saved, savedHook }()
	inlineLowering = ""
	if ref {
		inlineLowering = "call"
	}
	var stats knownStats
	statsHook = func(s knownStats) { stats = s }
	return mustLower(t, name, src), stats
}

// lowerInlineIR lowers src to IR bodies, printed as Go, and fails when the
// IR inliner copied no call.
func lowerInlineIR(t *testing.T, name, src string, imp types.Importer) *lowered {
	t.Helper()
	files, report, err := LowerIR(factsUnit(t, src))
	if err != nil {
		t.Fatalf("%s: LowerIR: %v\n%s", name, err, src)
	}
	if report.Inlined == 0 {
		t.Errorf("%s: the IR lowering inlined nothing: %+v", name, report)
	}
	printed, err := IRGoText(files, imp)
	if err != nil {
		t.Fatalf("%s: IRGoText: %v\n%s", name, err, src)
	}
	return &lowered{name: name, src: src, files: printed}
}

// TestInlineAgrees is the seeded property (see above).
//
// It builds Go because the question is the run of each program, its
// defect report included: the report reads Go's traceback of the built
// program, which no in-process check produces.
func TestInlineAgrees(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4, 5, 6, 7, 8}
	if *inlineSeed != 0 {
		seeds = []uint64{*inlineSeed}
	}
	reached := map[string]bool{}
	type run struct {
		seed      uint64
		src, want string
		// The program and the model's stdout of the mode "ir".
		irSrc, irWant string
	}
	var runs []run
	var programs []*lowered
	// Six lowerings of each program: the rule (""), the rule before
	// OPT8's size test ("budget", inlineCostLowering), every inlined
	// failure at its call's join ("join", failLowering; OPT9) and no
	// inlining ("ref", inlineLowering "call").
	// A fifth, "cold", inlines growth guards as written (coldLowering
	// "copy", BUN5-cold).
	// A sixth, "ir", is the route `ergo build` takes: the IR bodies, which
	// the IR's own inliner writes (inlineBodies), of the same program
	// without the paths of irKnownWrong; its runs are compared with those
	// of that program under the rule ("").
	modes := []string{"", "budget", "join", "cold", "ir", "ref"}
	imp, err := goExportImporter(t, token.NewFileSet(), []string{runtimeImport, taskImport})
	if err != nil {
		t.Fatal(err)
	}
	stats := map[string]*knownStats{}
	for _, m := range modes {
		stats[m] = &knownStats{}
	}
	for _, seed := range seeds {
		src, want := inlineProgram(seed, reached)
		irSrc, irWant := inlineProgramWithout(seed, map[string]bool{}, irKnownWrong)
		runs = append(runs, run{seed, src, want, irSrc, irWant})
		for _, m := range modes {
			if m == "ir" {
				programs = append(programs, lowerInlineIR(t, fmt.Sprintf("in%d%s", seed, m), irSrc, imp))
				text, _ := lowerInlineMode(t, fmt.Sprintf("in%dirtext", seed), irSrc, false)
				programs = append(programs, text)
				continue
			}
			saved, savedFail, savedCold := inlineCostLowering, failLowering, coldLowering
			if m == "budget" {
				inlineCostLowering = "budget"
			}
			if m == "join" {
				failLowering = "join"
			}
			if m == "cold" {
				coldLowering = "copy"
			}
			p, s := lowerInlineMode(t, fmt.Sprintf("in%d%s", seed, m), src, m == "ref")
			inlineCostLowering, failLowering, coldLowering = saved, savedFail, savedCold
			stats[m].ColdCalls += s.ColdCalls
			stats[m].Inlined += s.Inlined
			stats[m].Substituted += s.Substituted
			stats[m].FailsAround += s.FailsAround
			stats[m].FailsJoined += s.FailsJoined
			stats[m].AliasesAround += s.AliasesAround
			stats[m].TriesAround += s.TriesAround
			programs = append(programs, p)
		}
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the inline programs do not build (seeds %v)", seeds)
	}
	for _, r := range runs {
		name := fmt.Sprintf("in%d", r.seed)
		out, stderr, code := runExe(t, exes[name])
		for _, m := range modes[1:] {
			refOut, refErr, refCode := runExe(t, exes[name+m])
			src, want := r.src, r.want
			out, stderr, code := out, stderr, code
			if m == "ir" {
				src, want = r.irSrc, r.irWant
				out, stderr, code = runExe(t, exes[name+"irtext"])
			}
			if out != want || refOut != want || stderr != refErr || code != refCode {
				t.Errorf("seed %d: the lowering and the %s lowering or the model differ\nReplay: go test -run '^TestInlineAgrees$' ./internal/stage0/lower -args -inline.seed=%d\n%s\n--- inlined (exit %d)\n%s%s\n--- %s (exit %d)\n%s%s\n--- model\n%s", r.seed, m, r.seed, src, code, out, stderr, m, refCode, refOut, refErr, want)
			}
		}
	}
	t.Logf("seeds %v: new %+v, budget %+v, reference %+v", seeds, *stats[""], *stats["budget"], *stats["ref"])
	if *inlineSeed != 0 {
		return
	}
	for _, path := range inlinePaths {
		if !reached[path] {
			t.Errorf("the fixed seeds never reach %q: %v", path, reached)
		}
	}
	if s := stats[""]; s.Inlined == 0 || s.Substituted == 0 {
		t.Errorf("the new lowering inlined nothing: %+v", *s)
	}
	// The size test refuses sites the budget rule takes (off a loop path).
	if stats["budget"].Inlined <= stats[""].Inlined {
		t.Errorf("the size test refused no site: new %+v, budget %+v", *stats[""], *stats["budget"])
	}
	if s := stats["ref"]; s.Inlined != 0 || s.Substituted != 0 {
		t.Errorf("the reference lowering inlined: %+v", *s)
	}
	// The failure labels (failJump): the new lowering places each kind,
	// the join reference none.
	if s := stats[""]; s.FailsAround == 0 || s.FailsJoined == 0 || s.AliasesAround == 0 || s.TriesAround == 0 {
		t.Errorf("the new lowering does not place every kind of failure label: around %d (named catches %d, tries %d), joined %d",
			s.FailsAround, s.AliasesAround, s.TriesAround, s.FailsJoined)
	}
	if s := stats["join"]; s.FailsAround+s.FailsJoined != 0 {
		t.Errorf("the join reference placed failure labels: %+v", *s)
	}
}
