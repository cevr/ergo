package lower

import (
	"flag"
	"fmt"
	"maps"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The value rule's seeded property (value-rule; common.md, lowering rule).
// Each seed writes two programs over Maps, slices, a record of both and a
// slice of Maps. They bind, copy, write and read the values through every
// path the rule covers: a let and a let mut bind, a field and an element
// read, an argument whose callee copies and writes it, a function result,
// a record update, a function literal's and a task's capture, a write in a
// non-escaping literal, Append and Delete in place and on a value that
// stays live, a whole reassignment, and a read kept in a loop that writes
// after it. The generator is also the reference interpreter: it runs each
// statement on a model with value semantics (every bind copies) and writes
// the line the program must print.
//
//   - The shared program uses every path, owned parameters (V5) included:
//     a rebinding x = upM(x, k), in a loop and on a field, an argument
//     that stays live, and a rebinding whose callback reads the binding.
//     It also calls maps.Update with a named callback (rebinding, on a
//     field, and on a Map that stays live): bumpOpt, and, on a rebinding,
//     bumpVia, which passes its Option on. It rebinds slices through
//     generated user functions, some of which hand the old value over
//     (V7, values_hand_test.go). Lowered with the rule, with the copying
//     lowering "copy" (the rule without owned parameters and hand-over) and with
//     every call a Go call (inlineLowering "call"), all three print the
//     model's lines. After it, the
//     program makes Refs of Maps (V6) from literals and bindings, and
//     changes them with literals that write in place, delete, keep a
//     share (idM), read through a pure call (sizes), call an owned helper
//     with two returns (putPair), return from two arms, return the value
//     twice ((m, m)) or store a binding, with the plain functions upRef and
//     dupM, and with Get and Set; then it prints every binding and Ref. The
//     copying lowering, which hands nothing over, is the reference.
//   - The unshared program writes only through let mut roots bound from
//     literals and reads them only to print, so no write is shared. Lowered
//     with the rule and with the reference (valueLowering "alias"), both
//     print the model's lines: the rule changes no program that shares
//     nothing.
//
// Purity: next and putM are pure (no environment in their Go) and each
// call prints what the model says, so equal arguments give equal results,
// where the alias lowering gave a growing count.
//
// A failure prints the seed, the Ergo source and both outputs.
// Replay: go test -run '^TestValueRuleAgrees$' ./internal/stage0/lower -args -value.seed=N

var valueSeed = flag.Uint64("value.seed", 0, "run TestValueRuleAgrees on this seed alone")

// vkind is a generated value's type.
type vkind int

const (
	kMap   vkind = iota // Map[int, int]
	kSlice              // []int
	kBox                // Box{M Map[int, int], S []int}
	kMaps               // []Map[int, int]
)

var kindDigest = []string{"dm", "ds", "db", "dms"}

// mval is a model value: m and s for a Map, a slice or a Box, ms for a
// slice of Maps.
type mval struct {
	m  map[int]int
	s  []int
	ms []map[int]int
}

func (v mval) copy() mval {
	out := mval{m: maps.Clone(v.m), s: slices.Clone(v.s)}
	for _, m := range v.ms {
		out.ms = append(out.ms, maps.Clone(m))
	}
	if v.ms != nil && out.ms == nil {
		out.ms = []map[int]int{}
	}
	return out
}

// keyOf is a key of m, the smallest, when m has one and the coin says
// so, else a random key: an Update then sees Some as often as None.
func (g *valueGen) keyOf(m map[int]int) int {
	if len(m) > 0 && g.r.IntN(2) == 0 {
		return slices.Min(slices.Collect(maps.Keys(m)))
	}
	return g.r.IntN(9)
}

// bumpModel is maps.Update(m, k, bumpOpt) on the model, in place.
func bumpModel(m map[int]int, k int) {
	if v, ok := m[k]; ok {
		m[k] = v + 7
	} else {
		m[k] = 300
	}
}

func dmModel(m map[int]int) int {
	t := len(m) * 1000
	for k, v := range m {
		t += k*7 + v*13
	}
	return t
}

func dsModel(s []int) int {
	t := len(s) * 1000
	for i, v := range s {
		t += (i + 1) * v
	}
	return t
}

func (v mval) digest(k vkind) int {
	switch k {
	case kMap:
		return dmModel(v.m)
	case kSlice:
		return dsModel(v.s)
	case kBox:
		return dmModel(v.m)*3 + dsModel(v.s)
	}
	t := len(v.ms) * 1000
	for i, m := range v.ms {
		t += (i + 1) * dmModel(m)
	}
	return t
}

// vbind is a binding of main.
type vbind struct {
	name    string
	kind    vkind
	mut     bool
	written bool
	val     mval
}

type valueGen struct {
	r       *rand.Rand
	shared  bool
	binds   []*vbind
	b       strings.Builder
	want    strings.Builder
	n       int
	reached map[string]bool
	pending []func() // prints of closures and tasks, run at the end
	turn    int      // the moves written so far, which pick the next one's form (no draw)
	kturn   int      // the kept-argument calls written so far (KEEP1), likewise
	rturn   int      // repeatStmt's calls so far, which pick its turns (no draw)
	aturn   int      // armsStmt's calls so far, which pick its turns (no draw)
	eturn   int      // entryStmt's calls so far, which pick its turns (no draw)
	oturn   int      // the kMaps writes written so far, every third a move over a kept part (moveOver)
	refs    []*vref
	h       *rand.Rand // the draws of the hand-over statements (values_hand_test.go)
	f       *rand.Rand // handFork's own draws, apart from g.h (values_hand_test.go)
	hands   []handFn
	boxes   []boxFn
	forked  bool // handFork wrote its program
}

// vref is a sync.Ref[Map[int, int]] of main and the model of its value.
type vref struct {
	name string
	m    map[int]int
}

const refFn = "func(m Map[int, int]) "

// refStmt writes one statement over the Refs (V6) and runs it on the
// model: a Ref owns its value, so no binding outside it sees a write made
// through it, and a value the Ref keeps is never one a binding sees
// written. The literal sites take the value over and write it in place;
// the functions upRef and dupM take the plain call.
func (g *valueGen) refStmt() {
	maps1 := func(b *vbind) bool { return b.kind == kMap }
	r := g.refs
	if len(r) == 0 || g.r.IntN(8) == 0 {
		x, v, how := g.source(kMap)
		name := g.fresh()
		g.line(fmt.Sprintf("let %s = cell(%s)", name, x))
		g.refs = append(g.refs, &vref{name: name, m: v.m})
		g.reached["ref new "+how] = true
		return
	}
	ref := r[g.r.IntN(len(r))]
	k, v := g.r.IntN(9), g.r.IntN(9)
	keep := func(kind string, m map[int]int) {
		name := g.fresh()
		g.binds = append(g.binds, &vbind{name: name, kind: kMap, val: mval{m: maps.Clone(m)}})
		g.reached["ref "+kind] = true
		_ = name
	}
	switch g.r.IntN(14) {
	case 12:
		// The in-place form (refown.go, inPlaceLit): u is the held value
		// from the first statement to the last.
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(int, Map[int, int]) { let mut u = m\n\t\tu[%d] = %d\n\t\t(len(u), u) })", g.n+1, ref.name, refFn, k, v))
		ref.m[k] = v
		fmt.Fprintf(&g.want, "%d\n", len(ref.m))
		g.line(fmt.Sprintf("Console.Println(\"\\(v%d)\")", g.n+1))
		g.n++
		g.reached["ref in place"] = true
	case 13:
		// m read after u's write: u's binding copies, so the literal is
		// not in place.
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(int, Map[int, int]) { let mut u = m\n\t\tu[%d] = %d\n\t\t(dm(m), u) })", g.n+1, ref.name, refFn, k, v))
		fmt.Fprintf(&g.want, "%d\n", dmModel(ref.m))
		g.line(fmt.Sprintf("Console.Println(\"\\(v%d)\")", g.n+1))
		g.n++
		ref.m[k] = v
		g.reached["ref read after the bind"] = true
	case 0:
		g.line(fmt.Sprintf("%s.Update(%sMap[int, int] { let mut u = m\n\t\tu[%d] = %d\n\t\tu })", ref.name, refFn, k, v))
		ref.m[k] = v
		g.reached["ref own write"] = true
	case 1:
		g.line(fmt.Sprintf("%s.Update(%sMap[int, int] { m.Delete(%d) })", ref.name, refFn, k))
		delete(ref.m, k)
		g.reached["ref own delete"] = true
	case 2:
		g.line(fmt.Sprintf("let v%d = %s.Get()", g.n+1, ref.name))
		keep("get", ref.m)
	case 3:
		b := g.pick(maps1)
		if b == nil {
			return
		}
		g.line(fmt.Sprintf("%s.Set(%s)", ref.name, b.name))
		ref.m = maps.Clone(b.val.m)
		g.reached["ref set"] = true
	case 4:
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(Map[int, int], Map[int, int]) { (m, m) })", g.n+1, ref.name, refFn))
		keep("modify both", ref.m)
	case 5:
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(int, Map[int, int]) { let kept = idM(m)\n\t\tlet mut u = m\n\t\tu[%d] = %d\n\t\t(dm(kept), u) })", g.n+1, ref.name, refFn, k, v))
		fmt.Fprintf(&g.want, "%d\n", dmModel(ref.m))
		g.line(fmt.Sprintf("Console.Println(\"\\(v%d)\")", g.n+1))
		g.n++
		ref.m[k] = v
		g.reached["ref kept"] = true
	case 6:
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s([]int, Map[int, int]) { let s = sizes(m)\n\t\tlet mut u = m\n\t\tu[%d] = %d\n\t\t(s, u) })", g.n+1, ref.name, refFn, k, v))
		fmt.Fprintf(&g.want, "%d\n", dsModel([]int{len(ref.m)}))
		g.line(fmt.Sprintf("Console.Println(\"\\(ds(v%d))\")", g.n+1))
		g.n++
		ref.m[k] = v
		g.reached["ref pure read"] = true
	case 7:
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(int, Map[int, int]) { putPair(m, %d) })", g.n+1, ref.name, refFn, k))
		fmt.Fprintf(&g.want, "%d\n", len(ref.m))
		g.line(fmt.Sprintf("Console.Println(\"\\(v%d)\")", g.n+1))
		g.n++
		if k <= 4 {
			ref.m[k] = k + 500
		}
		g.reached["ref owned helper"] = true
	case 8:
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, %s(int, Map[int, int]) {\n\t\tif %d > 4 {\n\t\t\treturn (1, m)\n\t\t}\n\t\tlet mut u = m\n\t\tu[%d] = %d\n\t\t(2, u)\n\t})", g.n+1, ref.name, refFn, k, k, v))
		want := 2
		if k > 4 {
			want = 1
		} else {
			ref.m[k] = v
		}
		fmt.Fprintf(&g.want, "%d\n", want)
		g.line(fmt.Sprintf("Console.Println(\"\\(v%d)\")", g.n+1))
		g.n++
		g.reached["ref arms"] = true
	case 9:
		if g.r.IntN(2) == 0 {
			g.line(fmt.Sprintf("%s.Update(upRef)", ref.name))
			ref.m[9] = 900
			g.reached["ref plain update"] = true
			return
		}
		g.line(fmt.Sprintf("let v%d = sync.Modify(%s, dupM)", g.n+1, ref.name))
		keep("plain modify", ref.m)
	case 10:
		b := g.pick(maps1)
		if b == nil {
			return
		}
		g.line(fmt.Sprintf("%s.Update(%sMap[int, int] { %s })", ref.name, refFn, b.name))
		ref.m = maps.Clone(b.val.m)
		g.reached["ref store outside"] = true
	default:
		g.line(fmt.Sprintf("Console.Println(\"\\(sync.Modify(%s, %s(int, Map[int, int]) { (dm(m), m) }))\")", ref.name, refFn))
		fmt.Fprintf(&g.want, "%d\n", dmModel(ref.m))
		g.reached["ref print"] = true
	}
}

const valuePrelude = `import maps
import slices
import sync
import task

type Box { M Map[int, int], S []int }

let calls = Map[int, int]{}

// next copies the package let and writes the copy: pure.
func next(n int) int {
	let mut c = calls
	c[len(c)] = n
	len(c)
}

// putM copies its argument and writes the copy: pure.
func putM(m Map[int, int], k int) int {
	let mut c = m
	c[k] = k
	dm(c)
}

func putS(s []int, v int) int {
	let mut c = s
	c = c.Append(v)
	if len(c) > 1 {
		c[0] = v
	}
	ds(c)
}

// viewS writes through std's Slice of s, whose Go body returns a part of
// s, so the bind copies it (gobody.go: only a body that makes its result
// gives a fresh one).
func viewS(s []int, v int) int {
	let mut c = slices.Slice(s, 0, 1)
	c[0] = v
	ds(c)
}

// roomS builds its result in the slice WithCapacity's Go body makes,
// which the bind takes with no copy.
func roomS(s []int, v int) []int {
	let mut c = slices.WithCapacity[int](len(s) + 1)
	for x in s {
		c = c.Append(x)
	}
	c.Append(v)
}

func idM(m Map[int, int]) Map[int, int] { m }

func idB(b Box) Box { b }

// growB gives b's Map and b's slice grown by v (update.go): its base and
// the field it sets are apart, so b = growB(b, v) hands b over (V7).
func growB(b Box, v int) Box {
	Box{..b, S: b.S.Append(v)}
}

// auditB owns b with field lets around its bind (ownedBind): s keeps b.S,
// which growB's write through at reaches, so s is copied; m takes b.M
// late, since nothing reads at.M before Box{..at, M: m} replaces it
// (fieldflow.go).
func auditB(b Box, k int) Box {
	let s = b.S
	let mut at = b
	let mut m = b.M
	m[k] = len(s)
	at = growB(at, k)
	at = Box{..at, M: m}
	at
}

func freshM(k int) Map[int, int] {
	let mut m = Map[int, int]{}
	m[k] = k * 2
	m
}

// upM, upS and upF own their first parameter (values.go, V5): a caller
// passes it unshared, and a rebinding x = upM(x, k) hands it over.
func upM(m Map[int, int], k int) Map[int, int] {
	let mut c = m
	c[k] = k + 100
	c
}

func upS(s []int, v int) []int {
	let mut c = s
	c = c.Append(v)
	c[0] = v
	c
}

// upF calls f after it writes: f's capture of the caller's binding sees
// the old value.
func upF(m Map[int, int], k int, f func() int) Map[int, int] {
	let mut c = m
	c[k] = k + 200
	c[k + 1] = f()
	c
}

// bumpOpt is maps.Update's callback, which the inlined Update calls
// directly (inline.go).
func bumpOpt(old Option[int]) int {
	match old {
	case Some[int] as v:
		v.Value + 7
	case None:
		300
	}
}

// bumpVia passes its Option on to bumpOpt.
func bumpVia(old Option[int]) int { bumpOpt(old) }

// bumpAt passes its parameter to maps.Update: a copy at the call, and the
// prelude imports maps in every program.
func bumpAt(m Map[int, int], k int) Map[int, int] {
	maps.Update(m, k, bumpOpt)
}

// peekM reads m after it writes its copy: m is not owned.
func peekM(m Map[int, int], k int) int {
	let mut c = m
	c[k] = k + 300
	dm(c) + dm(m)
}

// upJ reads m in a callback apply runs, which ends before the bind: it
// owns m (values.go, joinedBefore).
func upJ(m Map[int, int], k int) Map[int, int] {
	apply(func(j int) {
		let _ = len(m) + j
	})
	let mut c = m
	c[k] = k + 400
	c
}

// peekJ binds a literal that reads m and calls it after its write: the
// literal may run after the bind, so m is not owned.
func peekJ(m Map[int, int], k int) int {
	let g = func() int { dm(m) }
	let mut c = m
	c[k] = k + 500
	dm(c) + g()
}

// cell is a Ref that holds m (V6: NewRef stores a value shared outside).
func cell(m Map[int, int]) sync.Ref[Map[int, int]] { sync.NewRef[Map[int, int]](m) }

// sizes is pure, and its result reaches no Map type of its argument, so
// its call keeps nothing of m.
func sizes(m Map[int, int]) []int { []int{len(m)} }

// putPair owns m, and returns it from two returns, as fstest's write does.
func putPair(m Map[int, int], k int) (int, Map[int, int]) {
	let at = len(m)
	let mut u = m
	if k > 4 {
		return (at, u)
	}
	u[k] = k + 500
	(at, u)
}

// upRef and dupM are Ref functions that are not literals: the plain call.
func upRef(m Map[int, int]) Map[int, int] {
	let mut c = m
	c[9] = 900
	c
}

func dupM(m Map[int, int]) (Map[int, int], Map[int, int]) { (m, m) }

// takeS and dropS move through a borrow (V7): a take, then a reslice.
func takeS(p mut []int, v int) []int {
	let got = *p
	*p = []int{v}
	got
}

func dropS(p mut []int) {
	if len(*p) > 1 {
		*p = (*p)[1:]
	}
}

// overM moves src whole into n past headM's kept part of it (moveOver,
// wf10 ST X1): e is copied instead, so the write through n misses it.
func headM(ms []Map[int, int]) Map[int, int] {
	if len(ms) == 0 {
		return Map[int, int]{}
	}
	ms[0]
}

func overM(ms []Map[int, int], k int, v int) int {
	let r = sync.NewRef[[]Map[int, int]](ms)
	sync.Modify(r, func(all []Map[int, int]) (int, []Map[int, int]) {
		let e = headM(all)
		let mut n = all
		if len(n) > 0 {
			n[0][k] = v
		}
		(dm(e) * 7 + dms(n), n)
	})
}

// Uses split across arms (OWN1 arms, exclusive): a use in one arm of a
// match or an if never follows one in another arm, unless a loop runs
// the statement again (armsS, loopCell); the subject and an if's condition run
// before every arm (subjS, condS);
// each arm of splitM moves all past headM's kept part.
func optS(s []int) Option[[]int] { Some[[]int]{Value: s} }

func armsS(xs []int, n int, mode int) int {
	let mut cur = xs
	cur = cur.Append(mode)
	let kept = sync.NewRef[[]int]([]int{})
	for i in 0..n {
		match (i + mode) % 3 {
		case 0:
			kept.Set(cur)
		case 1:
			if len(cur) > 0 {
				cur[0] = cur[0] + i + 1
			} else {
				cur = cur.Append(i)
			}
		case _:
			cur = cur.Append(i)
		}
	}
	ds(kept.Get()) * 3 + ds(cur)
}

func subjS(xs []int, k int) int {
	let mut cur = xs
	match optS(cur) {
	case Some[[]int] as h:
		if len(cur) > 0 {
			cur[0] = k
		}
		ds(h.Value) * 3 + ds(cur)
	case None:
		0
	}
}

// loopCell's literal returns all from one arm of a match in a loop whose
// other arm stored it in side on an earlier pass: the cell must not take
// it as unshared, or the next owned Update writes side's slice.
func loopCell(xs []int, n int) int {
	let r = sync.NewRef[[]int](xs)
	let side = sync.NewRef[[]int]([]int{})
	r.Update(func(all []int) []int {
		for i in 0..n {
			match i % 2 {
			case 0:
				side.Set(all)
			case _:
				return all
			}
		}
		[]int{7}
	})
	r.Update(func(all []int) []int {
		let mut c = all
		if len(c) > 0 {
			c[0] = 99
		}
		c
	})
	ds(side.Get()) * 3 + ds(r.Get())
}

// condS keeps cur in r from an if's condition, then writes cur in its
// branch: the condition runs before the branch, so the Set must copy.
func stashS(r sync.Ref[[]int], s []int) bool {
	r.Set(s)
	len(s) > 0
}

func condS(xs []int, k int) int {
	let r = sync.NewRef[[]int]([]int{})
	let mut cur = xs
	cur = cur.Append(k)
	if stashS(r, cur) {
		cur[0] = k + 50
	}
	ds(r.Get()) * 3 + ds(cur)
}

func splitM(ms []Map[int, int], k int, v int, deny bool) int {
	let r = sync.NewRef[[]Map[int, int]](ms)
	let got = sync.Modify(r, func(all []Map[int, int]) (int, []Map[int, int]) {
		let e = headM(all)
		match deny {
		case true:
			let mut opened = all
			if len(opened) > 0 {
				opened[0][k] = v
			}
			(dm(e), opened)
		case false:
			let mut next = all
			next = next.Append(Map[int, int]{k: v})
			next[0][k] = v + 1
			(dm(e) * 3, next)
		}
	})
	got * 7 + dms(r.Get())
}

// note1, pick and flushS keep nothing of their slice (KEEP1), and print,
// so none is pure: note1 passes it to pick in a literal, pick matches it
// and prints its part's digest, and flushS hands its borrow's slice to
// note1, then writes and clears it.
type Pick = One{S []int} | Num{N int}

func note1(s []int) needs Console {
	// The loop keeps it a Go call (inline.go: a loop amortizes its call).
	let mut i = 0
	for i < 1 {
		i += 1
		pick(One{S: s})
	}
}

func pick(p Pick) needs Console {
	match p {
	case One as o:
		Console.Println("\(ds(o.S))")
	case Num as t:
		Console.Println("\(t.N)")
	}
}

func flushS(p mut []int) needs Console {
	note1(*p)
	if len(*p) > 0 {
		(*p)[0] = 0
	}
	*p = (*p)[0:0]
}

// note2 and note3 print the digest of s after something the call runs
// first: k, an operand, or f, which may write s's root (KEEP1).
func note2(s []int, k int) needs Console {
	let mut i = 0
	for i < 1 {
		Console.Println("\(ds(s) + k)")
		i += 1
	}
}

func note3(s []int, f func()) needs Console {
	let mut i = 0
	for i < 1 {
		f()
		Console.Println("\(ds(s))")
		i += 1
	}
}

// viaF hands note3 its borrow's slice and f, which may write the slice's
// root: note3 sees the slice as it was passed.
func viaF(p mut []int, f func()) needs Console {
	note3(*p, f)
	if len(*p) > 0 {
		(*p)[0] = 0
	}
}

// holdP prints, so it is not pure, and keeps s in the function it returns.
func holdP(s []int) (func() int) needs Console {
	Console.Println("held")
	func() int { ds(s) }
}

// peekW writes through p, which is s's own root at its call, before it
// reads s: s is the value passed.
func peekW(s []int, p mut []int) int needs Console {
	Console.Println("peek")
	if len(*p) > 0 {
		(*p)[0] = 77
	}
	ds(s)
}

// stashF keeps s in a function it stores in a field through a borrow,
// not in its result.
type Hold { F func() int }

func stashF(s []int, h mut Hold) needs Console {
	Console.Println("stash")
	h.F = func() int { ds(s) }
}

// hold keeps s in the function it returns.
func hold(s []int) func() int { func() int { ds(s) } }

// A Map a pure call makes from a part of its argument holds its own value: a
// write to the argument after the call, or through a binding it was moved to,
// is not seen through the Map's entries.
type Row { L []int }

func rowM(xs []Row) Map[int, Row] {
	let first = xs[0]
	Map[int, Row]{0: first}
}

func rowMs(xs []Row) []Map[int, Row] { []Map[int, Row]{Map[int, Row]{0: xs[0]}} }

func gridM(xs [][]int) Map[int, []int] { Map[int, []int]{0: xs[0]} }

func putRowM(xs []Row) Map[int, Row] { Map[int, Row]{}.Put(0, xs[0]) }

func setGenericM[T](xs []T) Map[int, T] {
	let mut m = Map[int, T]{}
	m[0] = xs[0]
	m
}

func viaRowM(xs []Row) Map[int, Row] { rowM(xs) }

func assignGenericM[T](empty T, xs []T) Map[int, T] {
	let mut cur = empty
	cur = xs[0]
	Map[int, T]{0: cur}
}

func recRowM(xs [][]int) Map[int, Row] { Map[int, Row]{0: Row{L: xs[0]}} }

func rowOf(m Map[int, Row]) int {
	match m.Get(0) {
	case Some[Row] as r:
		ds(r.Value.L)
	case None:
		-1
	}
}

func gridOf(m Map[int, []int]) int {
	match m.Get(0) {
	case Some[[]int] as r:
		ds(r.Value)
	case None:
		-1
	}
}

// A pure call that reads an element whose type holds a Map from a mut
// parameter without putting any part of the parameter into a Map copies
// the result, never the whole parameter (interpSliceAtMut).
type Cell { L []int, Box Map[int, Cell] }
type Shelf { Cells []Cell }

func shelfAt(s Shelf, i int) Cell {
	let mut at = i
	for at < 0 {
		at = at + 1
	}
	s.Cells[at]
}

func shelfAtMut(i int, s mut Shelf) Cell {
	let mut at = i
	for at < 0 {
		at = at + 1
	}
	shelfAt(*s, at)
}

// crossS stores a slice of one place into another place and into another
// binding: neither is a reslice (V7), so the write after reaches neither.
type Two { A []int, B []int }

func crossS(p mut Two) int {
	p.A = p.B[1:]
	let mut c = []int{}
	c = p.B[1:]
	p.B[1] = 9
	p.A[0] * 10 + c[0]
}

func apply(f func(k int)) {
	f(3)
	f(4)
}

func dm(m Map[int, int]) int {
	let mut t = len(m) * 1000
	for k, v in m {
		t = t + k * 7 + v * 13
	}
	t
}

func ds(s []int) int {
	let mut t = len(s) * 1000
	for i, v in s {
		t = t + (i + 1) * v
	}
	t
}

func db(b Box) int { dm(b.M) * 3 + ds(b.S) }

func dms(ms []Map[int, int]) int {
	let mut t = len(ms) * 1000
	for i, m in ms {
		t = t + (i + 1) * dm(m)
	}
	t
}

`

func (g *valueGen) line(s string) { g.b.WriteString("\t" + s + "\n") }

// print prints the digest of the expression x of kind k, which the model
// says is d.
func (g *valueGen) print(x string, k vkind, d int) {
	g.line(fmt.Sprintf("Console.Println(\"\\(%s(%s))\")", kindDigest[k], x))
	fmt.Fprintf(&g.want, "%d\n", d)
}

func (g *valueGen) fresh() string {
	g.n++
	return fmt.Sprintf("v%d", g.n)
}

// literal is a literal of kind k with random content, and its model.
func (g *valueGen) literal(k vkind) (string, mval) {
	mapLit := func() (string, map[int]int) {
		m := map[int]int{}
		var parts []string
		for range g.r.IntN(3) {
			key, v := g.r.IntN(9), g.r.IntN(9)
			if _, dup := m[key]; dup {
				continue
			}
			m[key] = v
			parts = append(parts, fmt.Sprintf("%d: %d", key, v))
		}
		return "Map[int, int]{" + strings.Join(parts, ", ") + "}", m
	}
	sliceLit := func() (string, []int) {
		s := []int{}
		var parts []string
		for range 1 + g.r.IntN(3) {
			v := g.r.IntN(9)
			s = append(s, v)
			parts = append(parts, fmt.Sprint(v))
		}
		return "[]int{" + strings.Join(parts, ", ") + "}", s
	}
	switch k {
	case kMap:
		x, m := mapLit()
		return x, mval{m: m}
	case kSlice:
		x, s := sliceLit()
		return x, mval{s: s}
	case kBox:
		xm, m := mapLit()
		xs, s := sliceLit()
		return "Box{M: " + xm + ", S: " + xs + "}", mval{m: m, s: s}
	}
	var parts []string
	ms := []map[int]int{}
	for range 1 + g.r.IntN(2) {
		x, m := mapLit()
		parts = append(parts, x)
		ms = append(ms, m)
	}
	return "[]Map[int, int]{" + strings.Join(parts, ", ") + "}", mval{ms: ms}
}

func (g *valueGen) pick(ok func(*vbind) bool) *vbind {
	var c []*vbind
	for _, b := range g.binds {
		if ok(b) {
			c = append(c, b)
		}
	}
	if len(c) == 0 {
		return nil
	}
	return c[g.r.IntN(len(c))]
}

// source is an expression of kind k read from the program's bindings and
// its model value (a copy), or a literal.
func (g *valueGen) source(k vkind) (string, mval, string) {
	if !g.shared {
		x, v := g.literal(k)
		return x, v, "literal"
	}
	switch g.r.IntN(9) {
	case 0:
		x, v := g.literal(k)
		return x, v, "literal"
	case 1, 2:
		if b := g.pick(func(b *vbind) bool { return b.kind == k }); b != nil {
			return b.name, b.val.copy(), "binding"
		}
	case 3, 7:
		// A field of a Box, or an element of a slice of Maps.
		switch k {
		case kMap:
			if b := g.pick(func(b *vbind) bool { return b.kind == kBox }); b != nil && g.r.IntN(2) == 0 {
				return b.name + ".M", mval{m: maps.Clone(b.val.m)}, "field"
			}
			if b := g.pick(func(b *vbind) bool { return b.kind == kMaps && len(b.val.ms) > 0 }); b != nil {
				return b.name + "[0]", mval{m: maps.Clone(b.val.ms[0])}, "element"
			}
		case kSlice:
			if b := g.pick(func(b *vbind) bool { return b.kind == kBox }); b != nil {
				return b.name + ".S", mval{s: slices.Clone(b.val.s)}, "field"
			}
		}
	case 4:
		// A function result that shares its argument, or a fresh one.
		switch k {
		case kMap:
			if b := g.pick(func(b *vbind) bool { return b.kind == kMap }); b != nil && g.r.IntN(2) == 0 {
				return "idM(" + b.name + ")", b.val.copy(), "result"
			}
			key := g.r.IntN(9)
			return fmt.Sprintf("freshM(%d)", key), mval{m: map[int]int{key: key * 2}}, "fresh result"
		case kBox:
			if b := g.pick(func(b *vbind) bool { return b.kind == kBox }); b != nil {
				return "idB(" + b.name + ")", b.val.copy(), "result"
			}
		}
	case 5, 8:
		// Append or Delete on a value that stays live.
		switch k {
		case kSlice:
			if b := g.pick(func(b *vbind) bool { return b.kind == kSlice }); b != nil {
				v := g.r.IntN(9)
				out := b.val.copy()
				out.s = append(out.s, v)
				return fmt.Sprintf("%s.Append(%d)", b.name, v), out, "append live"
			}
		case kMap:
			if b := g.pick(func(b *vbind) bool { return b.kind == kMap }); b != nil {
				key := g.r.IntN(9)
				out := b.val.copy()
				if key%2 == 0 { // no new draw: the seeds keep their paths
					out.m[key] = key + 300
					return fmt.Sprintf("%s.Put(%d, %d)", b.name, key, key+300), out, "put live"
				}
				delete(out.m, key)
				return fmt.Sprintf("%s.Delete(%d)", b.name, key), out, "delete live"
			}
		case kMaps:
			if b := g.pick(func(b *vbind) bool { return b.kind == kMaps }); b != nil {
				if m := g.pick(func(m *vbind) bool { return m.kind == kMap }); m != nil {
					out := b.val.copy()
					out.ms = append(out.ms, maps.Clone(m.val.m))
					return fmt.Sprintf("%s.Append(%s)", b.name, m.name), out, "append element"
				}
			}
		}
	case 6:
		// A record update that keeps a field of its base.
		if k == kBox {
			if b := g.pick(func(b *vbind) bool { return b.kind == kBox }); b != nil {
				xs, s := g.literal(kSlice)
				return "Box{.." + b.name + ", S: " + xs + "}", mval{m: maps.Clone(b.val.m), s: s.s}, "update"
			}
		}
	}
	x, v := g.literal(k)
	return x, v, "literal"
}

// stmt writes one generated statement and runs it on the model.
func (g *valueGen) stmt() {
	switch g.r.IntN(10) {
	case 0, 1, 2:
		k := vkind(g.r.IntN(4))
		mut := g.r.IntN(2) == 0
		x, v, how := g.source(k)
		name := g.fresh()
		kw := "let"
		if mut {
			// A let mut that nothing writes is S110: the keyword is
			// decided when the program is written (valueProgram).
			kw = "\x00" + name + "\x00"
		}
		g.line(kw + " " + name + " = " + x)
		g.reached["source "+how], g.reached["bind"] = true, true
		b := &vbind{name: name, kind: k, mut: mut, val: v}
		g.binds = append(g.binds, b)
		g.print(name, k, b.val.digest(k))
	case 3, 4:
		g.write()
		g.hand()
		g.sortStmt()
		g.armsStmt()
		g.repeatStmt()
		g.entryStmt()
	case 5:
		b := g.pick(func(b *vbind) bool { return true })
		if b == nil {
			return
		}
		g.print(b.name, b.kind, b.val.digest(b.kind))
		if g.shared && b.kind == kMap {
			key := g.r.IntN(20)
			c := maps.Clone(b.val.m)
			c[key] = key
			for range 2 {
				g.line(fmt.Sprintf("Console.Println(\"\\(putM(%s, %d))\")", b.name, key))
				fmt.Fprintf(&g.want, "%d\n", dmModel(c))
			}
			g.reached["argument"] = true
			// An owned parameter's argument stays live: it is copied,
			// and the binding prints unchanged. peekM reads its
			// parameter after its write, so it owns nothing.
			key = g.r.IntN(9)
			up := maps.Clone(b.val.m)
			up[key] = key + 100
			g.line(fmt.Sprintf("Console.Println(\"\\(dm(upM(%s, %d)))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(up))
			g.print(b.name, b.kind, b.val.digest(b.kind))
			peek := maps.Clone(b.val.m)
			peek[key] = key + 300
			g.line(fmt.Sprintf("Console.Println(\"\\(peekM(%s, %d))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(peek)+dmModel(b.val.m))
			// A read in a callback that ended before the bind (upJ) and
			// one in a literal that runs after the write (peekJ).
			joined := maps.Clone(b.val.m)
			joined[key] = key + 400
			g.line(fmt.Sprintf("Console.Println(\"\\(dm(upJ(%s, %d)))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(joined))
			late := maps.Clone(b.val.m)
			late[key] = key + 500
			g.line(fmt.Sprintf("Console.Println(\"\\(peekJ(%s, %d))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(late)+dmModel(b.val.m))
			g.print(b.name, b.kind, b.val.digest(b.kind))
			g.reached["own live"] = true
			// maps.Update on a Map that stays live: a copy is updated.
			key = g.keyOf(b.val.m)
			upd := maps.Clone(b.val.m)
			bumpModel(upd, key)
			g.line(fmt.Sprintf("Console.Println(\"\\(dm(maps.Update(%s, %d, bumpOpt)))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(upd))
			g.line(fmt.Sprintf("Console.Println(\"\\(dm(bumpAt(%s, %d)))\")", b.name, key))
			fmt.Fprintf(&g.want, "%d\n", dmModel(upd))
			g.print(b.name, b.kind, b.val.digest(b.kind))
			g.reached["update live"] = true
		}
		if g.shared && b.kind == kSlice {
			v := g.r.IntN(9)
			c := append(slices.Clone(b.val.s), v)
			if len(c) > 1 {
				c[0] = v
			}
			g.line(fmt.Sprintf("Console.Println(\"\\(putS(%s, %d))\")", b.name, v))
			fmt.Fprintf(&g.want, "%d\n", dsModel(c))
			// A std result that shares its argument, and one its Go
			// body makes (gobody.go); no new draw, so the seeds keep
			// their paths.
			g.line(fmt.Sprintf("Console.Println(\"\\(viewS(%s, %d)) \\(ds(roomS(%s, %d)))\")", b.name, v, b.name, v))
			fmt.Fprintf(&g.want, "%d %d\n", dsModel([]int{v}), dsModel(append(slices.Clone(b.val.s), v)))
			g.reached["argument"] = true
		}
	case 6:
		if !g.shared {
			return // next shares the package let under the reference
		}
		g.line("Console.Println(\"\\(next(7))\")")
		g.want.WriteString("1\n")
		g.reached["pure"] = true
	case 7:
		// A capture: a function literal or a task reads the value now; it
		// is called or waited for at the end. A binding that may be written
		// is not captured: a task that captures a let mut written after it
		// is S108 (types.md, Function values 3; TestCaptureRuleModel).
		b := g.pick(func(b *vbind) bool { return !b.mut })
		if b == nil {
			return
		}
		name := g.fresh()
		d := b.val.digest(b.kind)
		if g.r.IntN(2) == 0 {
			g.line(fmt.Sprintf("let %s = func() int { %s(%s) }", name, kindDigest[b.kind], b.name))
			g.pending = append(g.pending, func() {
				g.line(fmt.Sprintf("Console.Println(\"\\(%s())\")", name))
				fmt.Fprintf(&g.want, "%d\n", d)
			})
			g.reached["closure"] = true
		} else {
			g.line(fmt.Sprintf("let %s = task.Go() { %s(%s) }", name, kindDigest[b.kind], b.name))
			g.pending = append(g.pending, func() {
				g.line(fmt.Sprintf("Console.Println(\"\\(%s.Wait())\")", name))
				fmt.Fprintf(&g.want, "%d\n", d)
			})
			g.reached["task"] = true
		}
	case 8:
		// A read kept in a loop that writes the root after it.
		if !g.shared {
			return
		}
		b := g.pick(func(b *vbind) bool { return b.mut && b.kind == kMap })
		if b == nil {
			return
		}
		kept := g.fresh()
		g.line("for i in 0..2 {")
		g.line(fmt.Sprintf("\tlet %s = %s", kept, b.name))
		g.line(fmt.Sprintf("\t%s[50 + i] = i", b.name))
		g.line(fmt.Sprintf("\tConsole.Println(\"\\(dm(%s))\")", kept))
		g.line("}")
		for i := range 2 {
			fmt.Fprintf(&g.want, "%d\n", dmModel(b.val.m))
			b.val.m[50+i] = i
		}
		b.written = true
		g.reached["loop kept"] = true
	case 9:
		// A write in a non-escaping literal.
		b := g.pick(func(b *vbind) bool { return b.mut && b.kind == kMap })
		if b == nil {
			return
		}
		v := g.r.IntN(9)
		g.line(fmt.Sprintf("apply(func(k int) { %s[k] = %d })", b.name, v))
		b.val.m[3], b.val.m[4] = v, v
		b.written = true
		g.reached["literal write"] = true
	}
}

// reassignSource is the value of a whole reassignment of b: a source that
// is not b itself (go vet refuses x = x).
func (g *valueGen) reassignSource(b *vbind) (string, mval, string) {
	x, v, how := g.source(b.kind)
	if x == b.name {
		x, v = g.literal(b.kind)
		how = "literal"
	}
	return x, v, how
}

// write writes through a let mut root and runs the write on the model.
func (g *valueGen) write() {
	b := g.pick(func(b *vbind) bool {
		return b.mut && (b.kind != kMaps || len(b.val.ms) > 0) && (b.kind != kBox || len(b.val.s) > 0)
	})
	if b == nil {
		return
	}
	b.written = true
	v := g.r.IntN(9)
	switch b.kind {
	case kMap:
		switch g.r.IntN(9) {
		case 7:
			// maps.Update with a named callback, rebinding the Map.
			key := g.keyOf(b.val.m)
			g.line(fmt.Sprintf("%s = maps.Update(%s, %d, bumpOpt)", b.name, b.name, key))
			bumpModel(b.val.m, key)
			g.reached["update rebind"] = true
		case 8:
			// The same with a callback that has no comma-ok variant.
			key := g.keyOf(b.val.m)
			g.line(fmt.Sprintf("%s = maps.Update(%s, %d, bumpVia)", b.name, b.name, key))
			bumpModel(b.val.m, key)
			g.reached["update rebind option"] = true
		case 4:
			// A rebinding hands the old value to an owned parameter.
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("%s = upM(%s, %d)", b.name, b.name, key))
			b.val.m[key] = key + 100
			g.reached["own rebind"] = true
		case 5:
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("for i in 0..3 {\n\t\t%s = upM(%s, i + %d)\n\t}", b.name, b.name, key))
			for i := range 3 {
				b.val.m[i+key] = i + key + 100
			}
			g.reached["own loop"] = true
		case 6:
			if !g.shared {
				return // the reference shares upF's write with the capture
			}
			// The callback reads the binding the call rebinds: it is
			// not handed over, so the callback sees the old value.
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("%s = upF(%s, %d, func() int { dm(%s) })", b.name, b.name, key, b.name))
			old := dmModel(b.val.m)
			b.val.m[key] = key + 200
			b.val.m[key+1] = old
			g.reached["own capture"] = true
		case 0:
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("%s[%d] = %d", b.name, key, v))
			b.val.m[key] = v
			g.reached["write map"] = true
		case 1:
			key := g.r.IntN(9)
			// The parity of v, already drawn, picks Put or Delete, so the
			// seeds draw what they drew before Put and reach every path.
			if v%2 == 0 {
				g.line(fmt.Sprintf("for i in 0..3 {\n\t\t%s = %s.Put(i + %d, %d)\n\t}", b.name, b.name, key, v))
				for i := range 3 {
					b.val.m[i+key] = v
				}
				g.reached["put in place"] = true
				break
			}
			g.line(fmt.Sprintf("%s = %s.Delete(%d)", b.name, b.name, key))
			delete(b.val.m, key)
			g.reached["delete in place"] = true
		case 2:
			g.line(fmt.Sprintf("for i in 0..3 {\n\t\t%s[i + 10] = i + %d\n\t}", b.name, v))
			for i := range 3 {
				b.val.m[i+10] = i + v
			}
			g.reached["write loop"] = true
		default:
			x, nv, how := g.reassignSource(b)
			g.line(b.name + " = " + x)
			b.val = nv
			g.reached["source "+how], g.reached["reassign"] = true, true
		}
	case kSlice:
		switch g.r.IntN(4) {
		case 3:
			g.line(fmt.Sprintf("%s = upS(%s, %d)", b.name, b.name, v))
			b.val.s = append(b.val.s, v)
			b.val.s[0] = v
			g.reached["own slice"] = true
		case 0:
			i := g.r.IntN(len(b.val.s))
			g.line(fmt.Sprintf("%s[%d] = %d", b.name, i, v))
			b.val.s[i] = v
			g.reached["write slice"] = true
			g.moveSlice(b, v)
			g.keepSlice(b, v)
		case 1:
			g.line(fmt.Sprintf("for i in 0..3 {\n\t\t%s = %s.Append(i + %d)\n\t}", b.name, b.name, v))
			for i := range 3 {
				b.val.s = append(b.val.s, i+v)
			}
			g.reached["append in place"] = true
		default:
			x, nv, how := g.reassignSource(b)
			g.line(b.name + " = " + x)
			b.val = nv
			g.reached["source "+how], g.reached["reassign"] = true, true
		}
	case kBox:
		switch g.r.IntN(5) {
		case 4:
			key := g.keyOf(b.val.m)
			g.line(fmt.Sprintf("%s.M = maps.Update(%s.M, %d, bumpOpt)", b.name, b.name, key))
			bumpModel(b.val.m, key)
			g.reached["update field"] = true
		case 3:
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("%s.M = upM(%s.M, %d)", b.name, b.name, key))
			b.val.m[key] = key + 100
			g.reached["own field"] = true
		case 0:
			key := g.r.IntN(9)
			g.line(fmt.Sprintf("%s.M[%d] = %d", b.name, key, v))
			b.val.m[key] = v
			g.reached["write field map"] = true
		case 1:
			if len(b.val.s) > 0 {
				g.line(fmt.Sprintf("%s.S[0] = %d", b.name, v))
				b.val.s[0] = v
			}
			g.reached["write field slice"] = true
			g.moveField(b, v)
		default:
			// v, already drawn, picks the form, so the seeds keep their
			// paths: a field write, a record update of b itself, or one
			// through a body that returns one (update.go).
			switch v % 3 {
			case 1:
				if v == 7 {
					// A let keeps b.S, which the update below writes, and
					// another takes b.M until a record update gives it
					// back (fieldflow.go: an apart read, a late take).
					k, m := g.fresh(), g.fresh()
					g.line(fmt.Sprintf("let %s = %s.S", k, b.name))
					g.line(fmt.Sprintf("let mut %s = %s.M", m, b.name))
					g.line(fmt.Sprintf("%s[%d] = %d", m, v, v))
					g.line(fmt.Sprintf("%s = Box{..%s, M: %s}", b.name, b.name, m))
					g.later(k, slices.Clone(b.val.s))
					b.val.m[v] = v
					g.reached["update field lets"] = true
				}
				g.line(fmt.Sprintf("%s = Box{..%s, S: %s.S.Append(%d)}", b.name, b.name, b.name, v))
				g.reached["update self"] = true
			case 2:
				if v >= 5 {
					// An owned parameter with field lets (ownedBind).
					g.line(fmt.Sprintf("%s = auditB(%s, %d)", b.name, b.name, v))
					b.val.m[v] = len(b.val.s)
					g.reached["update owned lets"] = true
				} else {
					g.line(fmt.Sprintf("%s = growB(%s, %d)", b.name, b.name, v))
				}
				g.reached["update handed"] = true
			default:
				g.line(fmt.Sprintf("%s.S = %s.S.Append(%d)", b.name, b.name, v))
				g.reached["append field"] = true
			}
			b.val.s = append(b.val.s, v)
		}
	case kMaps:
		if len(b.val.ms) == 0 {
			return
		}
		key := g.r.IntN(9)
		if g.shared {
			// A move past a kept part (moveOver), in turn: no new draw;
			// the write below keeps the binding a let mut.
			if g.oturn++; g.oturn%3 == 0 {
				e, n := maps.Clone(b.val.ms[0]), b.val.copy()
				n.ms[0][key] = v
				g.printInt(fmt.Sprintf("overM(%s, %d, %d)", b.name, key, v), dmModel(e)*7+n.digest(kMaps))
				g.reached["move over a kept part"] = true
			}
		}
		g.line(fmt.Sprintf("%s[0][%d] = %d", b.name, key, v))
		b.val.ms[0][key] = v
		g.reached["write element"] = true
	}
}

// later prints t at the end of main, with the model value old: a write
// to the place t was taken from must not reach it.
func (g *valueGen) later(t string, old []int) {
	g.pending = append(g.pending, func() { g.print(t, kSlice, mval{s: old}.digest(kSlice)) })
}

// moveSlice takes or reslices the slice binding b through a borrow or as
// a root (V7), in turn (no new draw, so the seeds keep their paths); the
// shared program only, since the alias reference shares a take.
func (g *valueGen) moveSlice(b *vbind, v int) {
	if !g.shared {
		return
	}
	g.turn++
	switch g.turn % 3 {
	case 0:
		t := g.fresh()
		g.line(fmt.Sprintf("let %s = takeS(&%s, %d)", t, b.name, v))
		g.later(t, slices.Clone(b.val.s))
		b.val.s = []int{v}
		g.reached["move take borrow"] = true
	case 1:
		g.line(fmt.Sprintf("dropS(&%s)", b.name))
		if len(b.val.s) > 1 {
			b.val.s = slices.Clone(b.val.s[1:])
		}
		g.reached["move reslice borrow"] = true
	default:
		// The slice keeps one element at least: a later write picks one.
		from := min(1, len(b.val.s)-1)
		g.line(fmt.Sprintf("%s = %s[%d:]", b.name, b.name, from))
		b.val.s = slices.Clone(b.val.s[from:])
		g.reached["move reslice root"] = true
	}
}

// moveField takes the slice field of the Box binding b, with a write
// between the read and the overwrite, another place's overwrite or none,
// or reslices it (V7), in turn.
func (g *valueGen) moveField(b *vbind, v int) {
	if !g.shared {
		return
	}
	g.turn++
	switch g.turn % 4 {
	case 3:
		if len(b.val.s) == 0 {
			return
		}
		// Not a take: the overwrite after the read is another place's,
		// so the write after it reaches the place's old value.
		t := g.fresh()
		g.line(fmt.Sprintf("let %s = %s.S", t, b.name))
		g.line(fmt.Sprintf("%s.M = Map[int, int]{%d: %d}", b.name, v, v))
		g.line(fmt.Sprintf("%s.S[0] = %d", b.name, v+1))
		g.later(t, slices.Clone(b.val.s))
		b.val.m = map[int]int{v: v}
		b.val.s[0] = v + 1
		g.reached["move other place"] = true
	case 0:
		t := g.fresh()
		g.line(fmt.Sprintf("let %s = %s.S", t, b.name))
		g.line(fmt.Sprintf("%s.S = []int{%d, %d}", b.name, v, v+1))
		g.later(t, slices.Clone(b.val.s))
		b.val.s = []int{v, v + 1}
		g.reached["move take"] = true
	case 1:
		if len(b.val.s) == 0 {
			return
		}
		// Not a take: the write between the two reaches the place's old
		// value, which t must not see.
		t := g.fresh()
		g.line(fmt.Sprintf("let %s = %s.S", t, b.name))
		g.line(fmt.Sprintf("%s.S[0] = %d", b.name, v+1))
		g.line(fmt.Sprintf("%s.S = []int{%d}", b.name, v))
		g.later(t, slices.Clone(b.val.s))
		b.val.s = []int{v}
		g.reached["move kept"] = true
	default:
		from := max(0, min(1, len(b.val.s)-1))
		g.line(fmt.Sprintf("%s.S = %s.S[%d:]", b.name, b.name, from))
		b.val.s = slices.Clone(b.val.s[from:])
		g.reached["move reslice"] = true
	}
}

// armsStmt calls, every third call in turn, armsS, subjS, loopCell or splitM (uses
// split across arms) on the last binding of its kind, from a counter, not
// a draw, so the seeds keep their paths; the model runs each on copies.
func (g *valueGen) armsStmt() {
	if !g.shared {
		return
	}
	if g.aturn++; g.aturn%3 != 0 {
		return
	}
	t := g.aturn / 3
	last := func(k vkind) *vbind {
		var b *vbind
		for _, x := range g.binds {
			if x.kind == k {
				b = x
			}
		}
		return b
	}
	// armsS runs at least three passes, from arm 0 or arm 2, so a Set
	// comes before a write in another arm (a later pass).
	k, n, mode := t%9, 3+(t/4)%2, 2*((t/4)%2)
	switch t % 4 {
	case 0:
		b := last(kSlice)
		if b == nil {
			return
		}
		cur, kept := append(slices.Clone(b.val.s), mode), []int{}
		for i := range n {
			switch (i + mode) % 3 {
			case 0:
				kept = slices.Clone(cur)
			case 1:
				if len(cur) > 0 {
					cur[0] += i + 1
				} else {
					cur = append(cur, i)
				}
			default:
				cur = append(cur, i)
			}
		}
		g.printInt(fmt.Sprintf("armsS(%s, %d, %d)", b.name, n, mode), dsModel(kept)*3+dsModel(cur))
		g.reached["arms loop"] = true
	case 1:
		b := last(kSlice)
		if b == nil {
			return
		}
		h, cur := slices.Clone(b.val.s), slices.Clone(b.val.s)
		if len(cur) > 0 {
			cur[0] = k
		}
		g.printInt(fmt.Sprintf("subjS(%s, %d)", b.name, k), dsModel(h)*3+dsModel(cur))
		g.reached["arms subject"] = true
		// And an if's condition, which runs before its branch too.
		side := append(slices.Clone(b.val.s), k)
		c := slices.Clone(side)
		c[0] = k + 50
		g.printInt(fmt.Sprintf("condS(%s, %d)", b.name, k), dsModel(side)*3+dsModel(c))
		g.reached["arms condition"] = true
	case 2:
		b := last(kSlice)
		if b == nil {
			return
		}
		side, cell := []int{}, []int{7}
		if n >= 1 {
			side = slices.Clone(b.val.s)
		}
		if n >= 2 {
			cell = slices.Clone(b.val.s)
		}
		if len(cell) > 0 {
			cell[0] = 99
		}
		g.printInt(fmt.Sprintf("loopCell(%s, %d)", b.name, n), dsModel(side)*3+dsModel(cell))
		g.reached["arms loop return"] = true
	default:
		b := last(kMaps)
		if b == nil {
			return
		}
		all, v, deny := b.val.copy().ms, 10+t%7, t%2 == 0
		e := map[int]int{}
		if len(all) > 0 {
			e = maps.Clone(all[0])
		}
		got := dmModel(e) * 3
		if deny {
			if len(all) > 0 {
				all[0][k] = v
			}
			got = dmModel(e)
		} else {
			all = append(all, map[int]int{k: v})
			all[0][k] = v + 1
		}
		g.printInt(fmt.Sprintf("splitM(%s, %d, %d, %v)", b.name, k, v, deny), got*7+mval{ms: all}.digest(kMaps))
		g.reached["arms move"] = true
	}
}

// repeatStmt writes, every third call, a slices.Repeat of a literal and a
// constant count (repeat.go, PA3's filled form), bound to a let mut that a
// write changes, then printed; and Repeat of a binding (the call form). It
// counts its calls instead of drawing, so the seeds keep their paths.
func (g *valueGen) repeatStmt() {
	if g.rturn++; g.rturn%3 != 0 {
		return
	}
	t := g.rturn / 3
	m, n, k := 1+t%3, t%5, t%9
	lit, elts := make([]string, m), make([]int, m)
	for i := range m {
		elts[i] = k + i
		lit[i] = strconv.Itoa(k + i)
	}
	r := g.fresh()
	g.line(fmt.Sprintf("let mut %s = slices.Repeat([]int{%s}, %d)", r, strings.Join(lit, ", "), n))
	want := slices.Repeat(elts, n)
	if len(want) > 0 {
		g.line(fmt.Sprintf("%s[%d] = 77", r, len(want)-1))
		want[len(want)-1] = 77
	} else {
		g.line(fmt.Sprintf("%s = %s.Append(77)", r, r))
		want = append(want, 77)
	}
	g.print(r, kSlice, mval{s: want}.digest(kSlice))
	g.reached["repeat literal"] = true
	for _, b := range g.binds {
		if b.kind == kSlice {
			g.printInt(fmt.Sprintf("ds(slices.Repeat(%s, %d))", b.name, n), dsModel(slices.Repeat(b.val.s, n)))
			g.reached["repeat binding"] = true
			break
		}
	}
}

// entryStmt makes, every second call, a Map or a list of Maps from an element
// of a list (rowM, rowMs, gridM), writes the element's slice after it, through
// the list or through the let mut the list moved to, and prints both. It counts
// its calls instead of drawing, so the seeds keep their paths.
func (g *valueGen) entryStmt() {
	if g.eturn++; !g.shared || g.eturn%2 != 0 {
		return
	}
	t := g.eturn / 2
	k := t % 9
	was, now := dsModel([]int{k, k + 1}), dsModel([]int{77, k + 1})
	xs, m := g.fresh(), g.fresh()
	if t%3 == 2 {
		ys := g.fresh()
		g.line(fmt.Sprintf("let mut %s = [][]int{[]int{0, %d}}", xs, k+1))
		g.line(fmt.Sprintf("%s[0][0] = %d", xs, k))
		g.line(fmt.Sprintf("let %s = gridM(%s)", m, xs))
		g.line(fmt.Sprintf("let mut %s = %s", ys, xs))
		g.line(fmt.Sprintf("%s[0][0] = 77", ys))
		g.printInt(fmt.Sprintf("gridOf(%s)", m), was)
		g.printInt(fmt.Sprintf("ds(%s[0])", ys), now)
		g.reached["entry of a moved list"] = true
		ax, am := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = []Row{Row{L: []int{%d, %d}}}", ax, k, k+1))
		g.line(fmt.Sprintf("let %s = assignGenericM[Row](Row{L: []int{}}, %s)", am, ax))
		g.line(fmt.Sprintf("%s[0].L[0] = 77", ax))
		g.printInt(fmt.Sprintf("rowOf(%s)", am), was)
		g.printInt(fmt.Sprintf("ds(%s[0].L)", ax), now)
		g.reached["entry through assigned local"] = true
		rx, rm := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = [][]int{[]int{%d, %d}}", rx, k, k+1))
		g.line(fmt.Sprintf("let %s = recRowM(%s)", rm, rx))
		g.line(fmt.Sprintf("%s[0][0] = 77", rx))
		g.printInt(fmt.Sprintf("rowOf(%s)", rm), was)
		g.printInt(fmt.Sprintf("ds(%s[0])", rx), now)
		g.reached["entry through record literal field"] = true
		return
	}
	made, read := "rowM", m
	if t%3 == 0 {
		made, read = "rowMs", m+"[0]"
	}
	g.line(fmt.Sprintf("let mut %s = []Row{Row{L: []int{%d, %d}}}", xs, k, k+1))
	g.line(fmt.Sprintf("let %s = %s(%s)", m, made, xs))
	g.line(fmt.Sprintf("%s[0].L[0] = 77", xs))
	g.printInt(fmt.Sprintf("rowOf(%s)", read), was)
	g.printInt(fmt.Sprintf("ds(%s[0].L)", xs), now)
	g.reached["entry of a list, "+made] = true
	if t%3 == 0 {
		px, pm := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = []Row{Row{L: []int{%d, %d}}}", px, k, k+1))
		g.line(fmt.Sprintf("let %s = putRowM(%s)", pm, px))
		g.line(fmt.Sprintf("%s[0].L[0] = 77", px))
		g.printInt(fmt.Sprintf("rowOf(%s)", pm), was)
		g.printInt(fmt.Sprintf("ds(%s[0].L)", px), now)
		g.reached["entry via Put"] = true
		vx, vm := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = []Row{Row{L: []int{%d, %d}}}", vx, k, k+1))
		g.line(fmt.Sprintf("let %s = viaRowM(%s)", vm, vx))
		g.line(fmt.Sprintf("%s[0].L[0] = 77", vx))
		g.printInt(fmt.Sprintf("rowOf(%s)", vm), was)
		g.printInt(fmt.Sprintf("ds(%s[0].L)", vx), now)
		g.reached["entry via callee"] = true
	}
	if t%3 == 1 {
		sh, c := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = Shelf{Cells: []Cell{Cell{L: []int{%d, %d}, Box: Map[int, Cell]{}}}}", sh, k, k+1))
		g.line(fmt.Sprintf("let %s = shelfAtMut(0, &%s)", c, sh))
		g.line(fmt.Sprintf("%s.Cells[0].L[0] = 77", sh))
		g.printInt(fmt.Sprintf("ds(%s.L)", c), was)
		g.printInt(fmt.Sprintf("ds(%s.Cells[0].L)", sh), now)
		g.reached["element of a borrow holding a Map"] = true
		sx, sm := g.fresh(), g.fresh()
		g.line(fmt.Sprintf("let mut %s = []Row{Row{L: []int{%d, %d}}}", sx, k, k+1))
		g.line(fmt.Sprintf("let %s = setGenericM[Row](%s)", sm, sx))
		g.line(fmt.Sprintf("%s[0].L[0] = 77", sx))
		g.printInt(fmt.Sprintf("rowOf(%s)", sm), was)
		g.printInt(fmt.Sprintf("ds(%s[0].L)", sx), now)
		g.reached["entry via Map index assignment"] = true
	}
}

// printInt prints the int expression x, which the model says is d.
func (g *valueGen) printInt(x string, d int) {
	g.line(fmt.Sprintf("Console.Println(\"\\(%s)\")", x))
	fmt.Fprintf(&g.want, "%d\n", d)
}

// keepSlice calls functions on the slice binding b, a let mut, that keep
// nothing of it (note1, flushS), write its root during the call (peekW),
// or keep it (hold), two in turn; a write to b follows each. The shared
// program only.
func (g *valueGen) keepSlice(b *vbind, v int) {
	if !g.shared {
		return
	}
	turn := g.kturn
	g.kturn++
	if turn%2 == 0 {
		if len(b.val.s) > 0 {
			k := g.fresh()
			g.line(fmt.Sprintf("let %s = hold(%s)", k, b.name))
			g.line(fmt.Sprintf("%s[0] = %d", b.name, v+2))
			d := dsModel(b.val.s)
			g.pending = append(g.pending, func() { g.printInt(k+"()", d) })
			b.val.s[0] = v + 2
			g.reached["keep held"] = true
		}
		g.line(fmt.Sprintf("note1(%s)", b.name))
		fmt.Fprintf(&g.want, "%d\n", dsModel(b.val.s))
		g.reached["keep none"] = true
		return
	}
	k := g.fresh()
	g.line(fmt.Sprintf("let %s = peekW(%s, &%s)", k, b.name, b.name))
	fmt.Fprintf(&g.want, "peek\n")
	d := dsModel(b.val.s)
	g.pending = append(g.pending, func() { g.printInt(k, d) })
	if len(b.val.s) > 0 {
		b.val.s[0] = 77
	}
	g.reached["keep written in call"] = true
	// The same on a slice no other frame names, written during the call
	// and then kept in another root's field.
	sw := g.fresh()
	g.line(fmt.Sprintf("let mut %s = []int{%d, 1, 2}", sw, v))
	k2 := g.fresh()
	g.line(fmt.Sprintf("let %s = peekW(%s, &%s)", k2, sw, sw))
	fmt.Fprintf(&g.want, "peek\n")
	d2 := dsModel([]int{v, 1, 2})
	g.pending = append(g.pending, func() { g.printInt(k2, d2) })
	h2 := g.fresh()
	g.line(fmt.Sprintf("let mut %s = Hold{F: func() int { 0 }}", h2))
	g.line(fmt.Sprintf("stashF(%s, &%s)", sw, h2))
	fmt.Fprintf(&g.want, "stash\n")
	g.line(fmt.Sprintf("%s[1] = 6", sw))
	d3 := dsModel([]int{77, 1, 2})
	g.pending = append(g.pending, func() { g.printInt(h2+".F()", d3) })
	g.reached["keep alone"] = true
	if len(b.val.s) > 0 {
		// A function operand writes the root during the call.
		g.line(fmt.Sprintf("viaF(&%s, func() { %s[0] = 9 })", b.name, b.name))
		fmt.Fprintf(&g.want, "%d\n", dsModel(b.val.s))
		b.val.s[0] = 0
		g.reached["keep fn operand"] = true
		// A local frame writes it after the read, before the call.
		k := g.fresh()
		g.line(fmt.Sprintf("let %s = func() int {\n\t\t%s[0] = 8\n\t\t0\n\t}", k, b.name))
		g.line(fmt.Sprintf("note2(%s, %s())", b.name, k))
		fmt.Fprintf(&g.want, "%d\n", dsModel(b.val.s))
		b.val.s[0] = 8
		g.reached["keep frame write"] = true
		// An impure function keeps it in the function it returns.
		h := g.fresh()
		g.line(fmt.Sprintf("let %s = holdP(%s)", h, b.name))
		fmt.Fprintf(&g.want, "held\n")
		g.line(fmt.Sprintf("%s[0] = %d", b.name, v+3))
		d := dsModel(b.val.s)
		g.pending = append(g.pending, func() { g.printInt(h+"()", d) })
		b.val.s[0] = v + 3
		g.reached["keep held impure"] = true
		// An impure function keeps it in a field of another root.
		hs := g.fresh()
		g.line(fmt.Sprintf("let mut %s = Hold{F: func() int { 0 }}", hs))
		g.line(fmt.Sprintf("stashF(%s, &%s)", b.name, hs))
		fmt.Fprintf(&g.want, "stash\n")
		g.line(fmt.Sprintf("%s[0] = %d", b.name, v+4))
		ds := dsModel(b.val.s)
		g.pending = append(g.pending, func() { g.printInt(hs+".F()", ds) })
		b.val.s[0] = v + 4
		g.reached["keep stashed"] = true
	}
	g.line(fmt.Sprintf("flushS(&%s)", b.name))
	fmt.Fprintf(&g.want, "%d\n", dsModel(b.val.s))
	b.val.s = []int{}
	g.reached["keep flush"] = true
}

// takes writes a Take (PRIM-3) from each Map binding, after the drawn
// statements, so it draws nothing and the seeds keep their paths: from a
// let mut, the rest rebound to it, which takes the key in place; from a
// let, the rest with the source live, which keeps the key. Each prints the
// rest and the source as the model has them.
func (g *valueGen) takes() {
	for _, b := range g.binds {
		if b.kind != kMap {
			continue
		}
		key := 0 // no draw: the smallest key, or one m does not have
		if len(b.val.m) > 0 {
			key = slices.Min(slices.Collect(maps.Keys(b.val.m)))
		}
		rest := g.fresh()
		g.line(fmt.Sprintf("let _, %s = %s.Take(%d)", rest, b.name, key))
		out := maps.Clone(b.val.m)
		delete(out, key)
		if b.mut {
			g.line(fmt.Sprintf("%s = %s", b.name, rest))
			b.val.m = out
			b.written = true
			g.reached["take in place"] = true
		} else {
			g.reached["take live"] = true
		}
		g.line(fmt.Sprintf("Console.Println(\"\\(dm(%s)) \\(dm(%s))\")", rest, b.name))
		fmt.Fprintf(&g.want, "%d %d\n", dmModel(out), dmModel(b.val.m))
	}
}

// valueProgram writes the program of seed, shared or not, and the lines
// it must print.
func valueProgram(seed uint64, shared bool, reached map[string]bool) (src, want string) {
	salt := uint64(0x76616c)
	if shared {
		salt++
	}
	g := &valueGen{r: rand.New(rand.NewPCG(seed, salt)), shared: shared, reached: reached, h: rand.New(rand.NewPCG(seed, salt+0x68)), f: rand.New(rand.NewPCG(seed, salt+0x66))}
	hands := ""
	if shared {
		hands = g.handFuncs()
		g.handFork()
	}
	for range 60 {
		g.stmt()
	}
	for _, f := range g.pending {
		f()
	}
	g.takes()
	if shared {
		g.line("let mut two = Two{A: []int{}, B: []int{1, 2, 3}}")
		g.line("Console.Println(\"\\(crossS(&two))\")")
		fmt.Fprintf(&g.want, "%d\n", 22)
		// The Refs (V6), then every binding and Ref as the model has it:
		// a write through a Ref changes no binding.
		for range 30 {
			g.refStmt()
		}
		for _, b := range g.binds {
			g.print(b.name, b.kind, b.val.digest(b.kind))
		}
		for _, ref := range g.refs {
			g.line(fmt.Sprintf("Console.Println(\"\\(dm(%s.Get()))\")", ref.name))
			fmt.Fprintf(&g.want, "%d\n", dmModel(ref.m))
		}
		// No rebinding wrote the package let base (V7).
		g.print("base", kSlice, dsModel(handBase))
		g.print("bbase", kBox, handBoxBase.digest(kBox))
	}
	g.line("Console.Println(\"\\(len(calls))\")")
	g.want.WriteString("0\n")
	g.line("let last = task.Go() { len(calls) + 1 }")
	g.line("Console.Println(\"\\(last.Wait())\")")
	g.want.WriteString("1\n")
	body := g.b.String()
	for _, b := range g.binds {
		kw := "let"
		if b.written {
			kw = "let mut"
		}
		body = strings.ReplaceAll(body, "\x00"+b.name+"\x00", kw)
	}
	return valuePrelude + hands + "func main() needs Console {\n" + body + "}\n", g.want.String()
}

// lowerValueMode lowers src with the value rule or with the reference
// "alias"; a mode names another lowering: "copy", the rule without owned
// parameters, or "call", the rule with no Ergo inlining (inlineLowering
// "call").
func lowerValueMode(t *testing.T, name, src string, rule bool, mode ...string) *lowered {
	t.Helper()
	saved, savedInline := valueLowering, inlineLowering
	defer func() {
		valueLowering, inlineLowering = saved, savedInline
	}()
	valueLowering, inlineLowering = "", ""
	switch {
	case !rule:
		valueLowering = "alias"
	case len(mode) > 0 && mode[0] == "call":
		inlineLowering = "call"
	case len(mode) > 0:
		valueLowering = mode[0]
	}
	return mustLower(t, name, src)
}

// TestValueRuleAgrees is the seeded property (see above).
//
// It builds Go because it compares the runs of built programs with a
// reference (another lowering, a fold, or Go's own package), and the
// question is behaviour at run time; no in-process check observes that, and
// Ergo has no reference interpreter yet (test-speed T8).
func TestValueRuleAgrees(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4, 5, 6}
	if *valueSeed != 0 {
		seeds = []uint64{*valueSeed}
	}
	reached := map[string]bool{}
	type run struct {
		seed      uint64
		src, want string
		name      string
	}
	var runs []run
	var programs []*lowered
	var moves, copyMoves, unkept, copyUnkept int
	for _, seed := range seeds {
		src, want := valueProgram(seed, true, reached)
		name := fmt.Sprintf("vr%dshared", seed)
		savedHook := statsHook
		statsHook = func(s knownStats) { moves, unkept = moves+s.Moves, unkept+s.Unkept }
		programs = append(programs, lowerValueMode(t, name, src, true))
		runs = append(runs, run{seed, src, want, name})
		// The copying lowering, the reference of owned parameters and of
		// moves (V7): it moves nothing.
		statsHook = func(s knownStats) { copyMoves, copyUnkept = copyMoves+s.Moves, copyUnkept+s.Unkept }
		programs = append(programs, lowerValueMode(t, name+"copy", src, true, "copy"))
		statsHook = savedHook
		runs = append(runs, run{seed, src, want, name + "copy"})
		// Every call a Go call (inlineLowering "call"): owned bodies
		// called, the reference of the owned parameters an inlined body
		// takes (inline.go).
		programs = append(programs, lowerValueMode(t, name+"call", src, true, "call"))
		runs = append(runs, run{seed, src, want, name + "call"})
		usrc, uwant := valueProgram(seed, false, reached)
		for _, rule := range []bool{true, false} {
			name := fmt.Sprintf("vr%dunshared%v", seed, rule)
			programs = append(programs, lowerValueMode(t, name, usrc, rule))
			runs = append(runs, run{seed, usrc, uwant, name})
		}
	}
	if unkept == 0 || copyUnkept != 0 {
		t.Errorf("unkept arguments (KEEP1): %d under the rule (want some), %d under the copying reference (want none)", unkept, copyUnkept)
	}
	// The promised form of an unkept argument: flushS hands its slice to
	// note1 with no copy; the copying reference copies it.
	for i, p := range programs[:2] {
		line := ""
		for _, l := range strings.Split(goFunc(t, p.mainGo(), "flushS"), "\n") {
			if strings.Contains(l, "note1(") {
				line = l
			}
		}
		if copied := strings.Contains(line, "Clone("); line == "" || copied != (i == 1) {
			t.Errorf("%s: flushS's call of note1 copies %v, want %v (KEEP1): %q", p.name, copied, i == 1, line)
		}
	}
	if moves == 0 || copyMoves != 0 {
		t.Errorf("moves (V7): %d under the rule (want some), %d under the copying reference (want none)", moves, copyMoves)
	}
	// The promised form of a move: no copy at the take or the reslice
	// through a borrow; the copying reference copies at both.
	for i, p := range programs[:2] {
		for _, fn := range []string{"takeS", "dropS"} {
			if copied := strings.Contains(goFunc(t, p.mainGo(), fn), "Clone("); copied != (i == 1) {
				t.Errorf("%s: %s copies %v, want %v (V7):\n%s", p.name, fn, copied, i == 1, goFunc(t, p.mainGo(), fn))
			}
		}
	}
	for _, p := range programs[:1] {
		for _, fn := range []string{"next", "putM"} {
			if body := goFunc(t, p.mainGo(), fn); strings.Contains(strings.SplitN(body, "\n", 2)[0], "*Env") {
				t.Errorf("%s is not lowered pure:\n%s", fn, body)
			}
		}
		if body := goFunc(t, p.mainGo(), "shelfAtMut"); strings.Contains(body, goHelper("ergoCloneShelf")) || !strings.Contains(body, goHelper("ergoCloneCell")) {
			t.Errorf("%s: shelfAtMut copies the Shelf argument instead of the Cell result:\n%s", p.name, body)
		}
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the value programs do not build (seeds %v)", seeds)
	}
	for _, r := range runs {
		out, stderr, code := runExe(t, exes[r.name])
		if out != r.want || code != 0 {
			t.Errorf("seed %d, %s: the program and the value model differ\nReplay: go test -run '^TestValueRuleAgrees$' ./internal/stage0/lower -args -value.seed=%d\n%s\n--- program (exit %d)\n%s%s\n--- model\n%s", r.seed, r.name, r.seed, r.src, code, out, stderr, r.want)
		}
	}
	t.Logf("seeds %v: %d paths reached", seeds, len(reached))
	if *valueSeed == 0 {
		for _, path := range valuePaths {
			if !reached[path] {
				t.Errorf("the fixed seeds never reach %q: %v", path, reached)
			}
		}
	}
}

// TestValueRuleForkedLiveSliceRefutesInPlaceReturn is the guard of
// handFork (values_hand_test.go): the seeded program keeps two results of
// one returned appender over one live slice with spare capacity and
// prints both and the source, so the value rule, which clips the
// appender, agrees with the value model, and the mutant
// "return-appender-in-place", which marks it in place as the refused head
// cc01ec6653 did, makes the second append write the spare slot the first
// result holds. It builds Go because the difference is two results
// sharing one array's spare slot at run time, which no in-process check of
// the emitted text observes.
func TestValueRuleForkedLiveSliceRefutesInPlaceReturn(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4, 5, 6}
	if *valueSeed != 0 {
		seeds = []uint64{*valueSeed}
	}
	type run struct {
		seed      uint64
		name      string
		src, want string
	}
	var rule []*lowered
	var ruleRuns []run
	reached := map[string]bool{}
	for _, seed := range seeds {
		src, want := valueProgram(seed, true, reached)
		name := fmt.Sprintf("vfr%d", seed)
		rule = append(rule, lowerValueMode(t, name, src, true))
		ruleRuns = append(ruleRuns, run{seed, name, src, want})
	}
	if !reached["hand fork"] {
		t.Fatalf("the generated programs never reach a hand fork: %v", reached)
	}
	exes := buildAll(t, rule, true)
	if exes == nil {
		t.Fatalf("the value rule's fork programs do not build (seeds %v)", seeds)
	}
	for _, r := range ruleRuns {
		if out, stderr, code := runExe(t, exes[r.name]); out != r.want || code != 0 {
			t.Errorf("seed %d, %s: the value rule and the value model differ (exit %d)\nReplay: go test -run '^TestValueRuleForkedLiveSliceRefutesInPlaceReturn$' ./internal/stage0/lower -args -value.seed=%d\n%s%s\n--- program\n%s\n--- model\n%s", r.seed, r.name, code, r.seed, out, stderr, r.src, r.want)
		}
	}
	// The mutant is lowered from the same programs and must differ.
	saved := valueMutant
	valueMutant = "return-appender-in-place"
	var mutant []*lowered
	var mutantRuns []run
	for _, r := range ruleRuns {
		name := "vfm" + strings.TrimPrefix(r.name, "vfr")
		mutant = append(mutant, lowerValueMode(t, name, r.src, true))
		mutantRuns = append(mutantRuns, run{r.seed, name, r.src, r.want})
	}
	valueMutant = saved
	mexes := buildAll(t, mutant, true)
	if mexes == nil {
		t.Fatalf("the mutant's fork programs do not build (seeds %v)", seeds)
	}
	for _, r := range mutantRuns {
		if out, _, code := runExe(t, mexes[r.name]); out == r.want && code == 0 {
			t.Errorf("seed %d, %s: the mutant return-appender-in-place prints the value model's output, so the fork did not refute it\n%s", r.seed, r.name, r.src)
		}
	}
}

// valuePaths are the paths the fixed seeds must reach.
var valuePaths = []string{
	"bind", "reassign", "source literal", "source binding", "source field", "source element", "source result", "source fresh result",
	"source append live", "source delete live", "source put live", "source append element", "source update",
	"argument", "pure", "closure", "task", "loop kept", "literal write",
	"write map", "delete in place", "take live", "take in place", "put in place", "write loop", "write slice", "append in place",
	"write field map", "write field slice", "append field", "write element", "update self", "update handed",
	"update field lets", "update owned lets",
	"own rebind", "own loop", "own capture", "own slice", "own field", "own live",
	"update rebind", "update rebind option", "update field", "update live",
	"ref new literal", "ref new binding", "ref own write", "ref own delete", "ref get", "ref set", "ref modify both",
	"ref kept", "ref pure read", "ref owned helper", "ref arms", "ref in place", "ref read after the bind", "ref plain update", "ref plain modify",
	"ref store outside", "ref print",
	"move take", "move kept", "move other place", "move reslice", "move take borrow", "move reslice borrow", "move reslice root",
	"move over a kept part", "arms loop", "arms subject", "arms condition", "arms loop return", "arms move", "repeat literal", "repeat binding",
	"keep none", "keep written in call", "keep held", "keep flush", "keep fn operand", "keep frame write", "keep held impure", "keep stashed", "keep alone",
	"hand rebind", "hand field", "hand loop", "hand second", "sort live", "sort dead", "hand dot", "hand dot loop", "hand fork",
	"move take", "move kept", "move other place", "move reslice", "move take borrow", "move reslice borrow", "move reslice root",
	"keep none", "keep written in call", "keep held", "keep flush", "keep fn operand", "keep frame write", "keep held impure", "keep stashed", "keep alone",
}
