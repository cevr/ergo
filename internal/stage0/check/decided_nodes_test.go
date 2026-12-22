package check_test

import ()

// decidedFamilies is every node and field family the decided parser builds
// (spec D3; merge round step 3): each has at least one row in
// TestDecidedNodes, with its verdict, so a family without one fails the
// test. A family the 196a checker reads is checked; any other is S109
// naming its stage, with no S108 or S104 beside it (round 6 review M2).
var decidedFamilies = []string{
	"import path", "import go", "import std",
	"let", "let mut", "let without value", "let pattern", "let tuple pattern",
	"package let pattern", "package let tuple pattern",
	"context declaration", "context header", "context literal", "inline context header", "context entries",
	"with", "with parentheses", "with several contexts",
	"record type", "operation type", "law", "union", "variant in place", "machine",
	"defined type", "refinement", "type parameters", "ordered constraint",
	"fails and needs", "escaping", "tuple type", "tuple value", "Map type",
	"first-parameter function", "extern",
	"test", "assert", "skip",
	"if value", "match value", "value match", "type match", "tuple subject",
	"record pattern", "as pattern", "nested as pattern",
	"catch arm", "catch-all binding", "or pattern",
	"for in", "for pattern", "for tuple pattern", "counting range", "range value", "for condition",
	"assignment", "break and continue",
	"function literal", "untyped parameter",
	"interpolation", "float literal",
	"core forms", "doc comments", "value-tied facts",
}

// A decidedCase is one row of TestDecidedNodes: its family, its name, its
// source and its verdict, each "code:line", sorted as the checker reports
// them.
type decidedCase struct {
	family string
	name   string
	src    string
	want   []string
}

// decidedCases are the rows of TestDecidedNodes; TestDecidedNodeInventory
// reads the trees they parse to.
var decidedCases = []decidedCase{
	{"import path", "an unquoted import path", `
import timeout
func f() timeout.Expired { return timeout.Expired }
func main() {}
`, nil},
	{"import go", "a Go import reads its binding", `
import go strings
func main() { let _ = strings.ToUpper("a") }
`, nil},
	{"import std", "an import of a std module", `
import task
func main() { let t = task.Go() { 1 }; t.Stop() }
`, nil},
	{"import go", "a refused import adds no cascade", `
import go task
type Bang {}
func a() { task.Go() { b() }; return Bang }
func b() { return a() }
func F() fails Bang { return b() }
func main() {}
`, []string{"S104:2"}},
	{"let", "let names a value", `
func f() int64 {
	let x int64 = 1
	let y = x + 1
	return y
}
func main() {}
`, nil},
	{"core forms", "die statement and defects signature", `
type Fault { Code int }
func boom(n int) int defects {
	die Fault{Code: n}
}
func main() {}
`, nil},
	{"let mut", "let mut is assigned", `
func f() int64 {
	let mut x int64 = 1
	x += 2
	return x
}
func main() {}
`, nil},
	{"let without value", "let with a type and no value takes the zero value", `
func f() int64 {
	let x int64
	return x
}
func main() {}
`, nil},
	{"let pattern", "a record pattern after let destructures irrefutably", `
type P { X int, Y int }
func f(p P) int {
	let P{X: x, Y: y} = p
	return x + y
}
func main() {}
`, nil},
	{"let tuple pattern", "a tuple pattern after let, and its value is checked", `
func f() int {
	let (a, b) = (1, undefinedName)
	return a + b
}
func main() {}
`, []string{"S104:3"}},
	{"package let pattern", "a package-level record pattern checks its value", `
type P { X int, Y int }
let P{X: a, Y: b} = P{X: 1, Y: "no"}
func f() int { return a + b }
func main() {}
`, []string{"S108:3"}},
	{"package let tuple pattern", "a package-level tuple pattern is never accepted unchecked", `
let (a, b) = (1, undefinedName)
func main() {}
`, []string{"S104:2"}},
	{"context declaration", "a named context's fails row covers a fallible provider", `
type Missing {}
type Ticker { Now() int64 }
type Fixed { t int64 } implements Ticker
func Now(f Fixed) int64 { return f.t }
func open() Fixed fails Missing { return Fixed{t: 1} }
let W = context fails Missing { Ticker: try open() }
func f() int64 fails Missing { return with try W { Ticker.Now() } }
func main() {}
`, nil},
	{"context header", "a named context's needs", `
type Ticker { Now() int64 }
type Log { Write(s string) }
type Fixed { t int64 } implements Ticker
func Now(f Fixed) int64 { return f.t }
let W = context needs Log { Ticker: Fixed{t: 1} }
func main() {}
`, []string{"S109:6"}},
	{"context literal", "a local context (E5): checked at its let, built at its with; a literal elsewhere is S108, with no cascade", `
type Ticker { Now() int64 }
type Fixed { t int64 } implements Ticker
func Now(f Fixed) int64 { return f.t }
func f() int64 {
	let w = context { Ticker: Fixed{t: 1} }
	return with w { Ticker.Now() }
}
func g() int64 { return use(context { Ticker: Fixed{t: 2} }) }
func use(n int64) int64 { n }
func main() {}
`, []string{"S108:9"}},
	{"inline context header", "an inline context's fails clause is refused", `
type Missing {}
func f() { with context fails Missing {} {} }
`, []string{"S109:3"}},
	{"context entries", "an entry of two keys, an embedding and a replace", `
type Ticker { Now() int64 }
type Timer { Now() int64 }
type Fixed { t int64 } implements Ticker, Timer
func Now(f Fixed) int64 { return f.t }
let Base = context { Ticker, Timer: Fixed{t: 1} }
let W = context { replace Ticker: Fixed{t: 2}, Base }
func f() int64 { return with W { Ticker.Now() + Timer.Now() } }
func main() {}
`, nil},
	{"with", "with W { … } discharges W's capabilities", `
type Log { Write(s string) }
type Quiet {} implements Log
func Write(q Quiet, s string) {}
let W = context { Log: Quiet }
func f() { with W { Log.Write("x") } }
func main() {}
`, nil},
	{"with parentheses", "with (W)", `
type Log { Write(s string) }
type Quiet {} implements Log
func Write(q Quiet, s string) {}
let W = context { Log: Quiet }
func f() { with (W) { Log.Write("x") } }
func main() {}
`, nil},
	{"with several contexts", "with A, B is with A { with B { … } } (E5)", `
type Log { Write(s string) }
type Quiet {} implements Log
func Write(q Quiet, s string) {}
let A = context { Log: Quiet }
let B = context { Log: Quiet }
func f() { with A, B { Log.Write("x") } }
func main() {}
`, nil},
	{"record type", "a record and an empty record", `
type P { X int "x_coord", Y int }
type E {}
func f() P { _ = E; return P{X: 1, Y: 2} }
func main() {}
`, nil},
	{"record type", "a record includes another's fields", `
type P { X int, Y int }
type Q { ..P, Z int }
func f() Q { return Q{X: 1, Y: 2, Z: 3} }
func main() {}
`, nil},
	{"operation type", "an operation type as a capability", `
type Log { Write(s string) }
func f() needs Log { Log.Write("x") }
func main() {}
`, nil},
	{"operation type", "a type declares the operation types it implements, and an operation type includes another", `
type Named { Name() string }
type Tagged { ..Named, Tag() int }
type P { n string } implements Tagged
func Name(p P) string { p.n }
func Tag(p P) int { 1 }
func f() Named { P{n: "x"} }
func main() {}
`, nil},
	{"operation type", "a type set constrains a generic function (CONSTRAINTS C1)", `
type Count { ~int | int64 }
func Sum[T Count](a T, b T) T { a + b }
func main() { _ = Sum(1, 2) }
`, nil},
	{"operation type", "a documented test harness member", harnessLib, nil},
	{"law", "a law in an operation type", `
type Monoid {
	Combine(a int, b int) int,
	law Assoc(a int, b int, c int) {
		assert true
		Combine(Combine(a, b), c) == Combine(a, Combine(b, c))
	},
}
func main() {}
`, nil},
	{"union", "a union of declared records", `
type A {}
type B {}
type U = A | B
func f(u U) int {
	match u {
	case A:
		return 1
	case B:
		return 2
	}
}
func main() {}
`, nil},
	{"variant in place", "a variant declared in a union", `
type U = Paid{ ID string } | Pending{}
func main() {}
`, nil},
	{"machine", "a machine type", `
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Enter{Open}
	case Open:
		return Done{"open"}
	}
}
type Breaker machine[State, Signal] {
	initial: Closed,
	step:    step,
}
func main() {}
`, nil},
	{"defined type", "a defined type and its conversion", `
type Celsius float64
type Name string
func f(n int) Name { return Name("\(n)") }
func g() Celsius { return Celsius(1.5) }
func main() {}
`, nil},
	{"type parameters", "bracket kinds by position", `
func pass[A, E, R](f func() A fails E needs R) A fails E needs R { return try f() }
func main() {}
`, nil},
	{"type parameters", "a bracket parameter of two kinds", `
func k[E](a E) needs E { return }
func main() {}
`, []string{"S108:2"}},
	{"ordered constraint", "ordered is checked (stage E1): > is defined on T", `
func max[T ordered](a T, b T) T {
	if a > b {
		return a
	}
	return b
}
func f() int { return max(1, 2) }
func main() {}
`, nil},
	{"fails and needs", "a written row", `
type Bang {}
type Log { Write(s string) }
func f() int fails Bang needs Log {
	Log.Write("x")
	return Bang
}
func main() {}
`, nil},
	{"fails and needs", "the mode word own (EXM1, q168)", `
type R {} implements Closer
func Close(r own R) {}
type Holder { r R }
func keep(r own R) Holder { Holder{r: r} }
func main() {}
`, nil},
	{"escaping", "own before a parameter's function type (196e, q168)", `
func f(g own func(int) int) int { return g(1) }
func main() {}
`, nil},
	{"escaping", "a pure parameter (STD-NOPRIV NP3a; rows.md, Footprints 6)", `
func apply(g pure func(int) int) int { g(1) }
func twice(x int) int { x * 2 }
func main() { let _ = apply(twice) }
`, nil},
	{"escaping", "an entry's send type (STD-NOPRIV NP3b; runtime.md, Machines and actors 14)", `
func pass(send entry func(n int)) { send(1) }
func main() {}
`, nil},
	{"tuple type", "a tuple result type", `
func pair() (int, string) { return pair() }
func main() {}
`, nil},
	{"tuple value", "a tuple value", `
func f() { _ = (1, "a") }
func main() {}
`, nil},
	{"Map type", "append and delete are library calls", `
func f(m Map[string, int64], xs []int64) []int64 {
	m.Delete("a")
	return xs.Append(1).Append(2)
}
func main() {}
`, nil},
	{"Map type", "a Map with a provider", `
type Fold {} implements Hashing[string]
func Hash(_ Fold, k string) uint64 { hash(k) }
func Equal(_ Fold, a string, b string) bool { a == b }
func f(m Map[string, int, Fold]) int { len(m) }
func main() {}
`, nil},
	{"Map type", "append checks its elements", `
func f(xs []int64) []int64 { return xs.Append("a") }
func main() {}
`, []string{"S108:2"}},
	{"Map type", "delete checks its key", `
func f(m Map[string, int64]) { m.Delete(1) }
func main() {}
`, []string{"S108:2"}},
	{"Map type", "append is only called", `
func f(xs []int64) { let g = xs.Append }
func main() {}
`, []string{"S104:2"}},
	{"first-parameter function", "x.f(a) reaches f on x's type", `
type Door { open bool }
func knock(d Door, n int) bool { return d.open }
func f(d Door) bool { return d.knock(1) }
func main() {}
`, nil},
	{"extern", "an extern go binding", `
extern go example.com/door.Fail func fail() int
func f() int { return fail() }
func main() {}
`, []string{"S109:2"}},
	{"extern", "binding declarations: a host type, a method and a constant (interop.md; checked from IG2)", `
extern go example.com/door.Door type Door { Open bool }
extern go example.com/door.Door.Knock func (d *Door) Knock() int
extern go example.com/door.Max let Max int
func main() {}
`, []string{"S109:2", "S109:3", "S109:4"}},
	{"test", "test declaration", `
test Adds {
	assert 1 + 1 == 2
}
func main() {}
`, nil},
	{"skip", "skip in a function body (runtime.md, Tests 4: S108 outside a test or law)", `
func f() {
	skip "no host"
}
func main() {}
`, []string{"S108:3"}},
	{"assert", "assert in a function body (196l: S108 outside a test or law)", `
func f() {
	assert true
}
func main() {}
`, []string{"S108:3"}},
	{"if value", "an if in value position yields its branch (D-C2)", `
func f(c bool) int {
	let x = if c { 1 } else { 2 }
	return x
}
func main() {}
`, nil},
	{"match value", "a match in value position yields its arm (D-C2)", `
func f(n int) int {
	let x = match n {
	case 1: 10
	case _: 20
	}
	return x
}
func main() {}
`, nil},
	{"value match", "a match over literal patterns", `
func f(n int) int {
	match n {
	case 1:
		return 10
	case _:
		return 20
	}
}
func main() {}
`, nil},
	{"type match", "as binds the variant", `
type A { X int }
type B {}
type U = A | B
func f(u U) int {
	match u {
	case A as a:
		return a.X
	case B:
		return 0
	}
}
func main() {}
`, nil},
	{"as pattern", "as under _ binds the subject", `
type A {}
type B {}
type U = A | B
func g(u U) int { return 1 }
func f(u U) int {
	match u {
	case A:
		return 0
	case _ as rest:
		return g(rest)
	}
}
func main() {}
`, nil},
	{"as pattern", "an unread as binding", `
type A {}
type B {}
type U = A | B
func f(u U) int {
	match u {
	case A as a:
		return 1
	case B:
		return 0
	}
}
func main() {}
`, []string{"S110:7"}},
	{"tuple subject", "as in a tuple case", `
type A { X int }
type B {}
type U = A | B
func f(u U, v U) int {
	match (u, v) {
	case (A as a, A):
		return a.X
	case _:
		return 0
	}
}
func main() {}
`, nil},
	{"record pattern", "record pattern", `
type A { X int }
type B {}
type U = A | B
func f(u U) int {
	match u {
	case A{X: x}:
		return x
	case B:
		return 0
	}
}
func main() {}
`, nil},
	{"nested as pattern", "as in a case of several patterns", `
type A {}
type B {}
type U = A | B
func f(u U) int {
	match u {
	case A as a, B as b:
		return 0
	}
}
func main() {}
`, []string{"S108:7", "S108:7"}},
	{"or pattern", "nested alternatives in a match's and a catch's patterns (FK7a), and a let's and a for's (FK7b)", `
type A {}
type B {}
type U = A | B
type Bang { N int }
type W = Lo{N int} | Hi{N int}
func load() int fails Bang { 1 }
func f(u U, n int) int {
	let k = load() catch {
	case Bang{N: 1 | 2}: 0
	case Bang: 1
	}
	match (u, n) {
	case (A | B, 0): k
	case _: 2
	}
}
func g(w W, ws []W) int {
	let mut t = 0
	for Lo{m} | Hi{m} in ws {
		t = t + m
	}
	let Lo{n} | Hi{n} = w
	n + t
}
func main() {}
`, nil},
	{"catch arm", "catch arm with as", `
type NotFound { ID string }
type Gone {}
func load() int fails NotFound | Gone { return 1 }
func f() string {
	let n = load() catch {
	case NotFound as e:
		return e.ID
	case Gone:
		return "gone"
	}
	return "ok \(n)"
}
func main() {}
`, nil},
	{"catch-all binding", "case err: binds the row value (D-C3)", `
type Gone {}
func load() int fails Gone { return 1 }
func f() int fails Gone {
	return load() catch {
	case err:
		return err
	}
}
func main() {}
`, nil},
	{"for in", "element and index bindings", `
func f(xs []int64, m Map[string, int64]) int64 {
	let mut s int64 = 0
	for x in xs {
		s += x
	}
	for i, x in xs {
		s += x + int64(i)
	}
	for v in m {
		s += v
	}
	return s
}
func main() {}
`, nil},
	{"for pattern", "a record pattern after for; its body is checked", `
type P { X int, Y int }
func f(ps []P) int {
	let mut s = 0
	for P{X: x, Y: y} in ps {
		s += x + y + undefinedA
	}
	return s
}
func main() {}
`, []string{"S104:6"}},
	{"for tuple pattern", "a tuple pattern after for over int elements", `
func f(xs []int) int {
	let mut s = 0
	for (a, b) in xs {
		s += a + b
	}
	return s
}
func main() {}
`, []string{"S108:4"}},
	{"counting range", "counting range", `
func sum(n int64) int64 {
	let mut s int64 = 0
	for i in 0..n {
		s += i
	}
	return s
}
func main() {}
`, nil},
	{"counting range", "a range's bounds are integers", `
func f() {
	for i in "a".."b" {
		let _ = i
	}
}
func main() {}
`, []string{"S108:3"}},
	{"range value", "range value", `
func f() int {
	let r = 1..2
	r.End
}
func main() {}
`, nil},
	{"for condition", "for with a condition and for alone", `
func f() int {
	let mut n = 0
	for n < 3 {
		n += 1
	}
	for {
		return n
	}
}
func main() {}
`, nil},
	{"assignment", "= and op=", `
func f() int {
	let mut n = 1
	n = 2
	n *= 3
	return n
}
func main() {}
`, nil},
	{"break and continue", "break and continue in a loop", `
func f(xs []int) int {
	let mut s = 0
	for x in xs {
		if x < 0 {
			continue
		}
		if x > 9 {
			break
		}
		s += x
	}
	return s
}
func main() {}
`, nil},
	{"function literal", "a typed function literal", `
func f() int {
	let g = func(a int, b int) int { return a + b }
	return g(1, 2)
}
func main() {}
`, nil},
	{"function literal", "a trailing function literal (L-tb)", `
func apply(n int, h func(int) int) int { h(n) }
func f() int {
	apply(2) func(x int) int { return x + 1 }
}
func main() {}
`, nil},
	{"untyped parameter", "an untyped function literal parameter with no expected type is S108 (D-E1)", `
func f() { _ = func(x) {} }
func main() {}
`, []string{"S108:2"}},
	{"interpolation", "interpolation is a string", `
func label(n int, ok bool) string { return "n = \(n), ok = \(ok), \("s"), \(7)" }
func main() {}
`, nil},
	{"interpolation", "interpolation reads each value", `
type Bang {}
func g() int fails Bang { return 1 }
func label() string { return "g = \(g())" }
func main() {}
`, []string{"S105:4"}},
	{"interpolation", "interpolation through try", `
type Bang {}
func g() int fails Bang { return 1 }
func label() string fails Bang { return "g = \(try g())" }
func main() {}
`, nil},
	{"float literal", "a float literal takes a float type; two literals take their defaults", `
func f() float64 {
	let x float64 = 1.5
	let y = 2.5e-1 + 1.0
	return x * y * 2.0
}
func main() {}
`, nil},
	{"float literal", "a float constant an integer cannot hold", `
func f() int { return 1.5 }
func main() {}
`, []string{"S108:2"}},
	// Round 7 review T2: the node types and fields the inventory
	// (TestDecidedNodeInventory) found no row building.
	{"mut operation", "a constraint's mut operation, called on x mut T", `
type Counter { mut Bump() int }
type Tally { n int } implements Counter
func Bump(t mut Tally) int { t.n }
func twice[C Counter](c mut C) int { c.Bump() + c.Bump() }
func main() {
	let mut t = Tally{n: 0}
	let _ = twice(&t)
}
`, nil},
	{"fails and needs", "try passes a failure on", `
type Bang {}
func g() int fails Bang { return 1 }
func f() int fails Bang {
	let n = try g()
	return n + 1
}
func main() {}
`, nil},
	{"core forms", "the expressions and statements Go shares", `
type P { X int, Y int }
func g(p mut P) int { return p.X }
func f(xs []int, m Map[string, int]) int {
	let mut p = P{X: 1, Y: 2}
	p.X = -(g(&p) + 1)
	let q = P{..p, Y: 3}
	let ys = xs[1:2:3]
	let zs = xs[:1]
	let n = ys[0] + len(m) + len(zs)
	if n > 0 && !(n == 3) {
		return n
	} else if n < 0 {
		return 0
	}
	for x in xs {
		if x > 1 {
			break
		}
		continue
	}
	g(&p)
	return len(ys) + q.Y
}
func main() {}
`, nil},
	{"core forms", "a fixed array (196y)", `
func f(a [3]int) int { a[0] + len(a) }
func main() {
	let mut b = [3]int{1, 2, 3}
	b[1] = f(b)
	_ = b
}
`, nil},
	{"core forms", "a generic operation (GENERIC-OP)", `
type Foldable[T] {
	Fold[A](z A, f func(acc A, x T) A) A,
}
func main() {}
`, nil},
	{"core forms", "fail statement", `
type Boom {}
func f() int fails Boom {
	fail Boom
}
func main() {}
`, nil},
	{"doc comments", "a doc comment on each declaration that keeps one", `
// The timeout module.
import timeout

// Ticker reads the time.
type Ticker {
	// Now is the time.
	Now() int64,
}

// Fixed is a clock.
type Fixed {
	// t is the time.
	t int64,
} implements Ticker

// Now reads f.
func Now(f Fixed) int64 { return f.t }

// fail is one.
func fail() int { return 1 }

// W provides Ticker.
let W = context {
	// The fixed clock.
	Ticker: Fixed{t: 1},
}

// n is one.
let n = 1

// f reads W.
func f() int64 { return with W { Ticker.Now() } + int64(n) + int64(fail()) }
func g() timeout.Expired { return timeout.Expired }
func main() {}
`, nil},
	{"import path", "an import alias for a name clash (D-D7)", `
import t timeout
func timeout() int { return 1 }
func f() t.Expired { return t.Expired }
func main() {}
`, nil},
	{"test", "a documented test with parameters", `
// Adds holds for every x.
test Adds(x int) {
	assert x + 0 == x
}
func main() {}
`, nil},
	{"type parameters", "a generic record type", `
type Box[T] { V T }
func f(b Box[int]) int { return b.V }
func main() {}
`, nil},
	{"variant in place", "a generic variant declared in place", `
type Opt[T] = Has[T]{ V T } | Empty{}
func main() {}
`, nil},
	{"inline context header", "an inline context's needs", `
type Ticker { Now() int64 }
type Log { Write(s string) }
type Fixed { t int64 } implements Ticker
func Now(f Fixed) int64 { return f.t }
func f() int64 needs Log { return with context needs Log { Ticker: Fixed{t: 1} } { Ticker.Now() } }
func main() {}
`, []string{"S109:6"}},
	{"refinement", "a refined type and a law parameter's where", `
type Port int where 1 <= it && it <= 65535
law DivMod(a int, b int where b != 0) { (a / b) * b + a % b == a }
func main() {}
`, nil},
	{"refinement", "a derived type: a pattern content mapper (content-mappers.md, patterns.md)", `
import regex

type Date derive regex.Pattern(` + "`(?<Year>[0-9]{4})-(?<Month>[0-9]{2})`" + `)
func Year(s string) string fails NoMatch { try ParseDate(s).Year }
func main() {}
`, nil},
	{"refinement", "a by-name codec pair and its derived round-trip law", `
type Host { name string }
type BadHost { Text string }
func ParseHost(s string) Host fails BadHost {
	if s == "" { return BadHost{Text: s} }
	Host{name: s}
}
func Wire(h Host) string { h.name }
func main() {}
`, nil},
	{"law", "a documented law", `
type Monoid {
	Combine(a int, b int) int,
	// Assoc groups either way.
	law Assoc(a int, b int, c int) { Combine(Combine(a, b), c) == Combine(a, Combine(b, c)) },
}
func main() {}
`, nil},
	{"law", "a rewrite law with a guard (types.md, Laws 14)", `
type Counter {
	Add(n int),
	Even() bool,
	law Joins(a int, b int) when Even() == true { Add(a); Add(b) } == { Add(a + b) },
}
func main() {}
`, nil},
	{"law", "a top-level rewrite law over functions (types.md, Laws 14)", `
func twice(s string) string { s + s }
func half(s string) string { s[:len(s) / 2] }
law HalfTwice(s string) { half(twice(s)) } == { s }
func main() {}
`, nil},
	{"law", "a rewrite law over function parameters, with type parameters of its own (types.md, Laws 14; FUSION)", `
func Transform[T, U, E, R](xs []T, f func(x T) U fails E needs R) []U fails E needs R {
	let mut out = []U{}
	for x in xs {
		out = out.Append(try f(x))
	}
	out
}
law TransformFuses[T, U, V comparable](xs []T, f func(x T) U, g func(x U) V) { Transform(Transform(xs, f), g) } == { Transform(xs, func(x T) V { g(f(x)) }) }
func main() {}
`, nil},
	{"law", "a top-level law with pins and one over a table (types.md, Laws 16 and 17)", `
let rows = []int{1, 2}
law Pinned(a int, b int) { a + b == b + a } pin { (1, 2), }
law Listed(v int) over rows source "by hand" { v > 0 }
func main() {}
`, nil},
	{"law", "a documented top-level law", `
func add(a int, b int) int { a + b }
// AddCommutes: the order of the operands does not matter.
law AddCommutes(a int, b int) {
	assert true
	add(a, b) == add(b, a)
}
func main() {}
`, nil},
	{"law", "an existential law with always and sometimes statements", `
law CanHit sometimes(x int) {
	always x == x
	sometimes x > 0
	x > 0
}
func main() {}
`, nil},
	{"law", "a type with laws and no operations", `
func add(a int, b int) int { a + b }
type AddLaws {
	law AddCommutes(a int, b int) { add(a, b) == add(b, a) },
}
func main() {}
`, []string{"S108:3"}},
	{"machine", "a machine type with documented entries", `
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Enter{Open}
	case Open:
		return Done{"open"}
	}
}
type Breaker machine[State, Signal] {
	// The breaker starts closed.
	initial: Closed,
	// step decides each signal.
	step:    step,
}
func main() {}
`, nil},
	{"machine", "a machine type with laws (MU6)", `
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Enter{Open}
	case Open:
		return Done{"open"}
	}
}
type Breaker machine[State, Signal] {
	initial: Closed,
	step:    step,

	law Opens reaches Open,
	law Stays never reaches Open,
	law Trips path [Closed, Open],
	law Shut always shut,
	law Trips2 sometimes open,
	law Steps(s State, e Signal) { true },
}
func shut(s State) bool { s == Closed }
func open(s State) bool { s == Open }
func main() {}
`, nil},
	{"machine", "a machine type with a fairness entry and a liveness law", `
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Enter{Open}
	case Open:
		return Done{"open"}
	}
}
type Breaker machine[State, Signal] {
	initial: Closed,
	step:    step,
	fair weak Trip,

	law Opens leadsto shut open,
}
func shut(s State) bool { s == Closed }
func open(s State) bool { s == Open }
func main() {}
`, nil},
	{"core forms", "a function declares the operation type it implements", `
type Sized { Size() int }
func Size[T](xs []T) int implements Sized { 0 }
func main() {}
`, nil},
	{"machine", "a machine type with an after entry", `
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Emit{Open, "tripped"}
	case Open:
		return Done{"open"}
	}
}
func timer(s State) Option[Timeout[Signal]] {
	match s {
	case Closed:
		return None
	case Open:
		return Some{Timeout{5s, Trip}}
	}
}
type Breaker machine[State, Signal] {
	initial: Closed,
	step:    step,
	after:   timer,
}
func main() {}
`, nil},
	{"machine", "a machine type with a work entry", `
import machines
type Closed {}
type Open {}
type State = Closed | Open
type Trip {}
type Signal = Trip
func step(s State, sig Signal) Decision[State, string] {
	match s {
	case Closed:
		return Emit{Open, "tripped"}
	case Open:
		return Done{"open"}
	}
}
func probe(s State) Option[machines.Work[Signal]] {
	match s {
	case Closed:
		return Some{machines.Do(func() Trip { Trip })}
	case Open:
		return None
	}
}
func leave(s State) Option[func()] { None }
type Breaker machine[State, Signal] {
	initial: Closed,
	step:    step,
	work:    probe,
	exit:    leave,
}
func main() {}
`, nil},
	{"value-tied facts", "signature fact clauses wait for VF-1-FACTS-CHECK r2", `
type Box { V int }
type Ref { ID int }
type Stale {}
func Live(b Box, x Ref) bool { b.V == x.ID }
func Valid(b Box) bool { b.V >= 0 }
func Done(n int) bool { n >= 0 }
func Update(a mut Box, r Ref, x Ref) int fails Stale given Valid(*a) keeps Live(*a, x) when x != r gives Done(it) {
	a.V = 1
	1
}
func main() {}
`, []string{"S109:8", "S109:8", "S109:8"}},
	{"value-tied facts", "record where waits for VF-1-FACTS-CHECK r2", `
type Ascending { xs []int } where len(it.xs) >= 0
func main() {}
`, []string{"S109:2"}},
}
