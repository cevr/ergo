package lower

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// The hand-over's seeded property (OWN1; handover.go). Each seed writes a
// program over a record Bag{Items []int, N int} that grows, shares, cuts
// and rebinds values through every site the three shortcuts decide:
//
//   - push(b, v), an Append on a parameter's field: a one-extender site
//     (own-lineage), called on the newest value of a line of pushes and on
//     an older one (two extenders of one array), on a cut b.Items[0:k] and
//     on a let mut root;
//   - the same Append written inline on a let that stays live;
//   - grow(b, v), an Append on a field of a let mut copy that is dead after
//     it (own-field);
//   - doc = slices.Concat(doc, x.Items) on a let mut root, and Concat on a
//     dead local and on a live let (own-consume, and its refusal);
//   - writes of an element of a let mut root that took a pushed value, so
//     a root that shared a one-extender array shows it.
//
// The generator is also the model: it runs each statement on Go values
// with value semantics (every bind copies) and computes the line the
// program prints. The program is lowered three ways: the rule (the run
// build, which takes the shortcuts), the copying lowering (valueLowering
// "copy", the reference, which takes none) and the test build, whose
// checking forms copy and poison; the first two print the model's line,
// and the test build's test asserts it.
//
// A failure prints the seed, the Ergo source and both outputs.
// Replay: go test -run '^TestHandoverAgrees$' ./internal/sketch/lower -args -handover.seed=N
var handoverSeed = flag.Uint64("handover.seed", 0, "run TestHandoverAgrees on this seed alone")

// hbag is a model Bag.
type hbag struct {
	items []int
	n     int
}

func (b hbag) copy() hbag { return hbag{items: append([]int(nil), b.items...), n: b.n} }

// hdig is the program's dig on the model: the length and a hash of xs.
func hdig(xs []int) string {
	s := 0
	for _, x := range xs {
		s = (s*31 + x) % 1000003
	}
	return fmt.Sprintf("%d/%d", len(xs), s)
}

// handoverGen writes one program and runs it on the model.
type handoverGen struct {
	r       *rand.Rand
	b       strings.Builder
	out     strings.Builder // the model's output
	bags    []hbag          // the lets b0, b1, … of run
	m       hbag            // the root m
	doc     []int           // the root doc
	store   []hbag          // the root st's bags
	reads   int             // the lets r1, r2, … of the store's reads
	reached map[string]bool
}

func (g *handoverGen) line(s string) { g.b.WriteString("\t" + s + "\n") }

// bind adds the let b<len> = expr with the model value v.
func (g *handoverGen) bind(expr string, v hbag) {
	g.line(fmt.Sprintf("let b%d = %s", len(g.bags), expr))
	g.bags = append(g.bags, v.copy())
}

func (g *handoverGen) pick() int {
	// The newest bindings most often, so lines of pushes grow long.
	n := len(g.bags)
	if g.r.IntN(3) > 0 {
		return n - 1 - g.r.IntN(min(n, 2))
	}
	return g.r.IntN(n)
}

func (g *handoverGen) print(name string, xs []int) {
	g.line(fmt.Sprintf("out = out + dig(%s) + \" \"", name))
	g.out.WriteString(hdig(xs) + " ")
}

func (g *handoverGen) stmt() {
	i := g.pick()
	src := g.bags[i]
	v := g.r.IntN(90) + 1
	push := func(b hbag, v int) hbag {
		return hbag{items: append(append([]int(nil), b.items...), v), n: b.n + 1}
	}
	ring := func(b hbag, v int) hbag {
		b = b.copy()
		if len(b.items) < 4 {
			b.items = append(b.items, v)
			return b
		}
		b.items[b.n%4] = v
		b.n++
		return b
	}
	arm := func(b hbag, v int) hbag {
		if v%2 == 0 {
			return push(b, v)
		}
		return push(b, v+1)
	}
	mk := func(b hbag, v int) hbag {
		if v%3 == 0 {
			return b.copy()
		}
		return hbag{items: append(append([]int(nil), b.items...), v), n: b.n}
	}
	// The threaded helpers (thread.go) on the model.
	tadd := func(x int, b hbag) hbag {
		return hbag{items: append(append([]int(nil), b.items...), x), n: b.n + 1}
	}
	tset := func(x int, b hbag) hbag {
		b = b.copy()
		if len(b.items) > 0 {
			b.items[0] = x
		}
		return b
	}
	tstep := func(x int, b hbag) (int, hbag) {
		if x%3 == 0 {
			return b.n, b
		}
		b = tadd(x, b)
		if x%3 == 1 {
			return len(b.items), b
		}
		b.n += x
		return b.n, b
	}
	tswap := func(x int, b hbag) (int, hbag) {
		b.n++
		return b.n, hbag{items: append(append([]int(nil), b.items...), x), n: b.n * 10}
	}
	tshare := func(x int, b hbag) (int, hbag) {
		f := -1
		if len(b.items) > 0 {
			f = b.items[0]
		}
		return f, tset(x, b)
	}
	switch k := g.r.IntN(35); k {
	case 33:
		// The threaded helpers as Modify and Update literals.
		g.reached["thread via a Ref"] = true
		g.line(fmt.Sprintf("out = out + viaRef(b%d, %d) + \" \"", i, v))
		b := src.copy()
		a, b := tstep(v, b)
		c, b := tswap(v, b)
		d, b := tshare(v+1, b)
		b = tadd(v, b)
		g.out.WriteString(fmt.Sprintf("%d,%d,%d,%s,%d ", a, c, d, hdig(b.items), b.n))
		// And the record update and the length reads of viaSpread (V1),
		// with no draw, so every other case keeps its seeds.
		g.reached["spread keeps a part"] = true
		helper := "viaSpread"
		if v%2 == 1 {
			helper = "viaSpreadRead"
		}
		g.line(fmt.Sprintf("out = out + %s(b%d, %d) + \" \"", helper, i, v))
		pa := append([]int(nil), src.items...)
		pb := append(append([]int(nil), src.items...), v)
		var alive []int
		for _, y := range pa {
			alive = append(alive, y+v)
		}
		qa, qb := append([]int(nil), alive...), append([]int(nil), pb...)
		if len(qb) > 0 {
			qb[0] = 900 + v
		}
		if len(qa) > 0 {
			qa[0] = 800 + v
		}
		g.out.WriteString(fmt.Sprintf("%s,%s,%s,%s,%d,1,2", hdig(pa), hdig(pb), hdig(qa), hdig(qb), len(alive)))
		if v%2 == 1 {
			g.out.WriteString("," + hdig(alive))
		}
		g.out.WriteString(" ")
		// And a store through a borrow of an owned parameter (V5).
		g.line(fmt.Sprintf("out = out + viaShelf(b%d, %d) + \" \"", i, v))
		box0, box1 := append([]int(nil), src.items...), []int{800 + v, v + 1}
		if len(box0) > 0 {
			box0[0] = 700 + v
		}
		g.out.WriteString(fmt.Sprintf("%s,%s,%s ", hdig(src.items), hdig(box0), hdig(box1)))
		// And EX5a's natural step, owned through its returns (V6).
		g.line(fmt.Sprintf("out = out + viaSettle(b%d, %d) + \" \"", i, v))
		settle := func(b hbag, x int) (int, hbag) {
			if x%5 == 0 {
				return 0, b.copy()
			}
			if x%7 == 0 {
				return 1, b.copy()
			}
			items := append([]int(nil), b.items...)
			if len(items) > 0 {
				items[0] = x
			}
			return b.n, hbag{items: append(items, x), n: b.n}
		}
		sk, sc := settle(src, v)
		sk2, sd := settle(hbag{items: []int{v, v + 1}, n: 2}, v+1)
		g.out.WriteString(fmt.Sprintf("%s,%d,%s,%d,%s ", hdig(src.items), sk, hdig(sc.items), sk2, hdig(sd.items)))
		// And a cell read lent and plain between owned Updates (V6).
		g.line(fmt.Sprintf("out = out + viaLend(b%d, %d) + \" \"", i, v))
		sum := func(xs []int) int {
			s := 0
			for _, x := range xs {
				s += x
			}
			return s
		}
		held := append(append([]int(nil), src.items...), v)
		lt1, snapped := sum(held), append([]int(nil), held...)
		held[0] = 900 + v
		lt2 := sum(held)
		held[len(held)-1] = 700 + v
		g.out.WriteString(fmt.Sprintf("%d,%d,%d,%s,%s ", lt1, lt2, sum(held), hdig(snapped), hdig(src.items)))
		// And reads that keep a part of the cell stay plain (V6).
		g.line(fmt.Sprintf("out = out + viaKept(%d) + \" \"", v))
		g.out.WriteString(fmt.Sprintf("%s,%s ", hdig([]int{v, v}), hdig([]int{v})))
	case 34:
		// The threaded helpers called on a let mut.
		g.reached["thread via a call"] = true
		u := tadd(v, tset(v, src))
		u.n += v + 1 // tbump twice
		// tsplit
		u.n++
		w := u.copy()
		w.n += v
		n := w.n
		n1, zb := n+len(w.items), hbag{items: w.items, n: w.n + n}
		// tpick
		zb.n++
		if v%2 == 0 {
			zb.n += 2 * v
		} else {
			zb.n += v + 1
		}
		g.bind(fmt.Sprintf("viaCall(b%d, %d)", i, v), hbag{items: zb.items, n: zb.n + n1 + zb.n})
	case 31:
		// A let mut of a live slice in a loop that reads it again.
		g.reached["loop take"] = true
		g.line(fmt.Sprintf("out = out + loopTake(b%d.Items, %d) + \" \"", i, v))
		xs := append(append([]int(nil), src.items...), v)
		for j := range 2 {
			g.out.WriteString(hdig(xs) + ";")
			c := append([]int(nil), xs...)
			if len(c) > 0 {
				c[0] = v + j
			}
			g.out.WriteString(hdig(c) + ";")
		}
		g.out.WriteString(" ")
	case 32:
		// A kept read in a return whose later operand writes the root.
		g.reached["return keeps a read"] = true
		g.bind(fmt.Sprintf("Bag{N: 0, Items: retKeep(b%d.Items, %d)}", i, v), hbag{items: append([]int(nil), src.items...)})
	case 26:
		// A window of the root kept in a let, then the root written.
		g.reached["window kept"] = true
		k := g.r.IntN(len(g.m.items) + 1)
		g.bind(fmt.Sprintf("Bag{N: 0, Items: slices.Slice(m.Items, 0, %d)}", k), hbag{items: append([]int(nil), g.m.items[:k]...)})
		if len(g.m.items) > 0 {
			g.line(fmt.Sprintf("m.Items[0] = %d", v))
			g.m.items[0] = v
		}
	case 27:
		// A window a pure call keeps (keep returns it): copied.
		g.reached["window kept by a call"] = true
		k := g.r.IntN(len(g.m.items) + 1)
		g.bind(fmt.Sprintf("Bag{N: 0, Items: keep(slices.Slice(m.Items, 0, %d))}", k), hbag{items: append([]int(nil), g.m.items[:k]...)})
		if len(g.m.items) > 0 {
			g.line(fmt.Sprintf("m.Items[0] = %d", v))
			g.m.items[0] = v
		}
	case 28:
		// pop and popDig through a borrow, then an Append on the root.
		k := g.r.IntN(len(g.m.items) + 1)
		w := append([]int(nil), g.m.items[k:]...)
		if g.r.IntN(2) == 0 {
			g.reached["window popped"] = true
			g.bind(fmt.Sprintf("Bag{N: 0, Items: pop(&m, %d)}", k), hbag{items: w})
		} else {
			g.reached["window read"] = true
			g.line(fmt.Sprintf("out = out + popDig(&m, %d) + \" \"", k))
			g.out.WriteString(hdig(w) + " ")
		}
		g.m.items = append(append([]int(nil), g.m.items[:k]...), v)
		g.line(fmt.Sprintf("m.Items = m.Items.Append(%d)", v))
	case 29, 30:
		// A window read by a call whose later operand writes the root:
		// the call reads the window as it was.
		g.reached["window read in flight"] = true
		k := g.r.IntN(len(g.m.items) + 1)
		g.line(fmt.Sprintf("out = out + digAfter(slices.Slice(m.Items, 0, %d), set0(&m, %d)) + \" \"", k, v))
		g.out.WriteString(hdig(g.m.items[:k]) + " ")
		if len(g.m.items) > 0 {
			g.m.items[0] = v
		}
	case 25:
		// A one-extender site on a parameter the hand-over does not own:
		// m takes both's result fresh only if c's array is not extended in
		// place (the token matches bX, both's last result).
		g.reached["root both"] = true
		x := hbag{items: append(append([]int(nil), src.items...), v), n: 0}
		g.bind(fmt.Sprintf("both(b0, b%d, %d)", i, v), x)
		n := len(g.bags) - 1
		g.line(fmt.Sprintf("m = both(m, b%d, %d)", n, v+1))
		g.m = hbag{items: append(append([]int(nil), x.items...), v+1), n: g.m.n}
		g.line(fmt.Sprintf("m.Items[0] = %d", v+7))
		g.m.items[0] = v + 7
	case 21:
		// A body fresh from unshared arguments (freshAll) through match
		// arms, rebinding the root, then a write through it.
		g.reached["root threads arms"] = true
		g.line(fmt.Sprintf("m = arm(m, %d)", v))
		g.m = arm(g.m, v)
		g.line(fmt.Sprintf("m.Items[0] = %d", v+3))
		g.m.items[0] = v + 3
	case 22:
		g.reached["arm on a live let"] = true
		g.bind(fmt.Sprintf("arm(b%d, %d)", i, v), arm(src, v))
	case 23:
		// A parameter owned through its fields and returned whole on one
		// path (fieldOwned).
		g.reached["root mk"] = true
		g.line(fmt.Sprintf("m = mk(m, %d)", v))
		g.m = mk(g.m, v)
		if len(g.m.items) > 0 {
			g.line(fmt.Sprintf("m.Items[0] = %d", v+5))
			g.m.items[0] = v + 5
		}
	case 24:
		g.reached["mk on a live let"] = true
		g.bind(fmt.Sprintf("mk(b%d, %d)", i, v), mk(src, v))
	case 20:
		g.reached["trim through a borrow"] = true
		g.line("trim(&m)")
		if len(g.m.items) > 0 {
			g.m.items = g.m.items[:len(g.m.items)-1]
		}
	case 17:
		// A reslice of the root into itself shares the root's own array
		// (storeread.go, own-reslice); an Append and a write follow.
		g.reached["root reslices"] = true
		k := g.r.IntN(len(g.m.items) + 1)
		g.line(fmt.Sprintf("m.Items = m.Items[0:%d]", k))
		g.line(fmt.Sprintf("m.Items = m.Items.Append(%d)", v))
		g.line(fmt.Sprintf("m.Items[0] = %d", v+1))
		g.m.items = append(append([]int(nil), g.m.items[:k]...), v)
		g.m.items[0] = v + 1
	case 18:
		// A cut of a let is no reslice of the root: it is copied.
		g.reached["root takes a let's cut"] = true
		k := g.r.IntN(len(src.items) + 1)
		g.line(fmt.Sprintf("m.Items = b%d.Items[0:%d]", i, k))
		g.m.items = append([]int(nil), src.items[:k]...)
		if k > 0 {
			g.line(fmt.Sprintf("m.Items[0] = %d", v))
			g.m.items[0] = v
		}
	case 19:
		g.reached["let keeps the root"] = true
		g.bind("Bag{Items: m.Items, N: 0}", hbag{items: g.m.items})
	case 14:
		g.reached["store add"] = true
		g.line(fmt.Sprintf("st.bags = st.bags.Append(b%d)", i))
		g.store = append(g.store, src.copy())
	case 15:
		// A read of a store element through a borrow, a write of the
		// store, then a read of the let (storeread.go, own-read).
		if len(g.store) == 0 {
			return
		}
		j := g.r.IntN(len(g.store))
		kind := []string{"Kind", "Item", "Push", "Pass", "Method", "WinLoop", "WinAround"}[g.reads%7]
		g.reads++
		g.reached["peek "+kind] = true
		g.line(fmt.Sprintf("out = out + peek%s(&st, %d, %d) + \" \"", kind, j, v))
		e := &g.store[j]
		if kind == "WinAround" && len(e.items) > 0 {
			e.items[0] = v
			v++
		}
		b := e.copy()
		switch kind {
		case "WinLoop":
			if len(e.items) > 0 {
				e.items[0] = v + 1
			}
		case "Kind":
			e.n += v
		case "Push":
			e.items = append(append([]int(nil), e.items...), v)
		default:
			if len(e.items) > 0 {
				e.items[0] = v
			}
		}
		g.out.WriteString(hdig(b.items) + fmt.Sprintf(",%d ", b.n))
	case 16:
		// The same through the let mut root st itself.
		if len(g.store) == 0 {
			return
		}
		j := g.r.IntN(len(g.store))
		g.reached["root read then write"] = true
		g.reads++
		n := g.reads
		g.line(fmt.Sprintf("let r%d = st.bags[%d]", n, j))
		b := g.store[j].copy()
		if g.r.IntN(2) == 0 {
			g.line(fmt.Sprintf("st.bags[%d].N = %d", j, v))
			g.store[j].n = v
		} else if len(g.store[j].items) > 0 {
			g.line(fmt.Sprintf("st.bags[%d].Items[0] = %d", j, v))
			g.store[j].items[0] = v
		}
		g.line(fmt.Sprintf("out = out + dig(r%d.Items) + \",\\(r%d.N) \"", n, n))
		g.out.WriteString(hdig(b.items) + fmt.Sprintf(",%d ", b.n))
	case 12:
		g.reached["ring on a live let"] = true
		g.bind(fmt.Sprintf("ring(b%d, %d)", i, v), ring(src, v))
	case 13:
		g.reached["root rings"] = true
		g.line(fmt.Sprintf("m = ring(m, %d)", v))
		g.m = ring(g.m, v)
	case 11:
		// Two extenders of the newest value: the second must copy.
		g.reached["branch"] = true
		i = len(g.bags) - 1
		src = g.bags[i]
		g.bind(fmt.Sprintf("push(b%d, %d)", i, v), push(src, v))
		g.bind(fmt.Sprintf("push(b%d, %d)", i, v+1), push(src, v+1))
	case 0, 1, 2:
		g.reached["push"] = true
		g.bind(fmt.Sprintf("push(b%d, %d)", i, v), push(src, v))
	case 3:
		g.reached["inline append on a live let"] = true
		g.bind(fmt.Sprintf("Bag{N: b%d.N + 1, Items: b%d.Items.Append(%d)}", i, i, v), push(src, v))
	case 4:
		g.reached["grow"] = true
		g.bind(fmt.Sprintf("grow(b%d, %d)", i, v), push(src, v))
	case 5:
		if len(src.items) == 0 {
			return
		}
		g.reached["cut"] = true
		k := g.r.IntN(len(src.items) + 1)
		g.bind(fmt.Sprintf("Bag{N: 0, Items: b%d.Items[0:%d]}", i, k), hbag{items: src.items[:k]})
	case 6:
		g.reached["root takes a push"] = true
		g.line(fmt.Sprintf("m = push(b%d, %d)", i, v))
		g.m = push(src, v)
		if len(g.m.items) > 0 {
			j := g.r.IntN(len(g.m.items))
			g.line(fmt.Sprintf("m.Items[%d] = %d", j, 500+v))
			g.m.items[j] = 500 + v
		}
	case 7:
		g.reached["root pushes"] = true
		g.line(fmt.Sprintf("m = push(m, %d)", v))
		g.m = push(g.m, v)
	case 8:
		g.reached["concat on a root"] = true
		g.line(fmt.Sprintf("doc = slices.Concat(doc, b%d.Items)", i))
		g.doc = append(g.doc, src.items...)
		if len(g.doc) > 0 {
			j := g.r.IntN(len(g.doc))
			g.line(fmt.Sprintf("doc[%d] = %d", j, 700+v))
			g.doc[j] = 700 + v
		}
	case 9:
		g.reached["concat on a live let"] = true
		j := g.pick()
		g.bind(fmt.Sprintf("Bag{N: 0, Items: slices.Concat(b%d.Items, b%d.Items)}", i, j), hbag{items: append(append([]int(nil), src.items...), g.bags[j].items...)})
	case 10:
		g.reached["concat on a dead local"] = true
		n := len(g.bags)
		g.line(fmt.Sprintf("let t%d = []int{%d, %d}", n, v, v+1))
		g.bind(fmt.Sprintf("Bag{N: 0, Items: slices.Concat(t%d, b%d.Items)}", n, i), hbag{items: append([]int{v, v + 1}, src.items...)})
	}
	if g.r.IntN(3) == 0 {
		j := g.r.IntN(len(g.bags))
		g.print(fmt.Sprintf("b%d.Items", j), g.bags[j].items)
	}
}

// handoverProgram is seed's program and the line it must print.
func handoverProgram(seed uint64, reached map[string]bool) (string, string) {
	g := &handoverGen{r: rand.New(rand.NewPCG(seed, 0x6f776e31)), reached: reached}
	g.b.WriteString(`import slices
import sync

type Bag { Items []int, N int }

func dig(xs []int) string {
	let mut s = 0
	for x in xs {
		s = (s * 31 + x) % 1000003
	}
	"\(len(xs))/\(s)"
}

// push extends a parameter's field: a one-extender site.
func push(b Bag, v int) Bag {
	Bag{Items: b.Items.Append(v), N: b.N + 1}
}

// grow extends a field of its own copy, dead after the Append.
func grow(b Bag, v int) Bag {
	let mut c = b
	c.N = c.N + 1
	Bag{N: c.N, Items: c.Items.Append(v)}
}

// ring takes its parameter over through its fields (handover.go,
// fieldOwned): a ring of four slots, as GP's ring-copy.
func ring(b Bag, v int) Bag {
	if len(b.Items) < 4 {
		return Bag{Items: b.Items.Append(v), N: b.N}
	}
	let mut items = b.Items
	items[b.N % 4] = v
	Bag{Items: items, N: b.N + 1}
}

// A store of bags, read through a borrow (storeread.go, own-read): each
// peek reads an element into a let, writes the store, then reads the let.
type Store { bags []Bag }

func show(b Bag) string {
	"\(dig(b.Items)),\(b.N)"
}

// The write is to a scalar field: the let needs no copy.
func peekKind(s *Store, i int, v int) string {
	let b = s.bags[i]
	s.bags[i].N = s.bags[i].N + v
	show(b)
}

// The write is to an element of the slice the let holds: it must copy.
func peekItem(s *Store, i int, v int) string {
	let b = s.bags[i]
	if len(s.bags[i].Items) > 0 {
		s.bags[i].Items[0] = v
	}
	show(b)
}

// An Append in place on the element's field.
func peekPush(s *Store, i int, v int) string {
	let b = s.bags[i]
	s.bags[i].Items = s.bags[i].Items.Append(v)
	show(b)
}

func poke(s *Store, i int, v int) {
	if len(s.bags[i].Items) > 0 {
		s.bags[i].Items[0] = v
	}
}

// The borrow passed on writes the element's slice.
func peekPass(s *Store, i int, v int) string {
	let b = s.bags[i]
	poke(s, i, v)
	show(b)
}

func set(s *Store, i int, v int) {
	if len(s.bags[i].Items) > 0 {
		s.bags[i].Items[0] = v
	}
}

// A pointer method on the borrow writes the element's slice.
func peekMethod(s *Store, i int, v int) string {
	let b = s.bags[i]
	s.set(i, v)
	show(b)
}

// head views a bag's items: a pure call that keeps its parameter only in
// its result, a window (alias.go).
func head(b Bag) []int {
	b.Items[0:len(b.Items)]
}

// The window is read in a loop that writes its slice after the read: the
// next pass reads it again, so it is copied (storeread.go, deadFor).
func peekWinLoop(s *Store, i int, v int) string {
	let w = head(s.bags[i])
	let mut r = ""
	for j in 0..2 {
		r = dig(w)
		if len(s.bags[i].Items) > 0 {
			s.bags[i].Items[0] = v + j
		}
	}
	"\(r),\(s.bags[i].N)"
}

// The slice is written before the window is made and after its last
// read: the window needs no copy (deadFor; wf10 C0b's binder).
func peekWinAround(s *Store, i int, v int) string {
	if len(s.bags[i].Items) > 0 {
		s.bags[i].Items[0] = v
	}
	let w = head(s.bags[i])
	let r = dig(w)
	if len(s.bags[i].Items) > 0 {
		s.bags[i].Items[0] = v + 1
	}
	"\(r),\(s.bags[i].N)"
}

// loopTake binds a let mut of xs in a loop that reads xs again on its
// next pass, before the bind: the bind is not xs's last use, so c is a
// copy (values.go, freshPath; FLAT-WHY's loop rule is only for a use
// that ends the frame).
func loopTake(xs0 []int, v int) string {
	let mut xs = xs0
	xs = xs.Append(v)
	let mut out = ""
	for j in 0..2 {
		out = out + dig(xs) + ";"
		let mut c = xs
		if len(c) > 0 {
			c[0] = v + j
		}
		out = out + dig(c) + ";"
	}
	out
}

func firstOf(a []int, n int) []int {
	a
}

func poke0(p *[]int, v int) int {
	if len(*p) > 0 {
		(*p)[0] = v
	}
	v
}

// retKeep returns a kept read of xs whose call's later operand writes
// xs, all in one return statement: the write runs after the read, so the
// read is copied (values.go, later).
func retKeep(xs0 []int, v int) []int {
	let mut xs = xs0
	return firstOf(xs, poke0(&xs, v))
}

// arm pushes in one of two arms: its result is fresh when b is unshared
// (freshAll; endingReturn's last values).
func arm(b Bag, v int) Bag {
	if v % 2 == 0 {
		push(b, v)
	} else {
		push(b, v + 1)
	}
}

// both extends c's field, keeping b's count: a one-extender site on a
// parameter other than the one a rebinding m = both(m, …) hands over.
func both(b Bag, c Bag, v int) Bag {
	Bag{Items: c.Items.Append(v), N: b.N}
}

// mk takes its parameter over through its fields and returns it whole on
// one path (fieldOwned).
func mk(b Bag, v int) Bag {
	if v % 3 == 0 {
		return b
	}
	let mut items = b.Items
	items = items.Append(v)
	Bag{Items: items, N: b.N}
}

// pop cuts the window [k, len) off a borrowed field and keeps it; the
// field's next Append writes the slot the window starts at, so the window
// is copied (gobody.go, goBodyView; wf10 DF1).
func pop(b *Bag, k int) []int {
	let w = slices.Slice(b.Items, k, len(b.Items))
	b.Items = b.Items[0:k]
	w
}

// popDig reads the window and keeps nothing of it: no copy.
func popDig(b *Bag, k int) string {
	let s = dig(slices.Slice(b.Items, k, len(b.Items)))
	b.Items = b.Items[0:k]
	s
}

// keep returns its parameter: a pure call that keeps the window.
func keep(xs []int) []int {
	xs
}

// set0 writes the first item of a borrowed field.
func set0(b *Bag, v int) int {
	if len(b.Items) > 0 {
		b.Items[0] = v
	}
	v
}

// digAfter reads its window after its second operand ran.
func digAfter(xs []int, v int) string {
	dig(xs)
}

// trim reslices a borrowed field into itself: no copy (own-reslice).
func trim(b *Bag) {
	if len(b.Items) > 0 {
		b.Items = b.Items[:len(b.Items)-1]
	}
}

// tadd and its kin thread a Bag through a let mut (thread.go): a call
// takes the pointer variant where its caller's Bag is unshared.
func tadd(x int, t Bag) Bag {
	let mut u = t
	u.Items = u.Items.Append(x)
	u.N += 1
	u
}

func tset(x int, t Bag) Bag {
	let mut u = t
	if len(u.Items) > 0 {
		u.Items[0] = x
	}
	u
}

func tfin(x int, t Bag) (int, Bag) {
	let mut u = t
	u.N += x
	(u.N, u)
}

// tstep exits three ways: early with u, after a pointer call, and by a
// tail call on u.
func tstep(x int, t Bag) (int, Bag) {
	let mut u = t
	if x % 3 == 0 {
		return (u.N, u)
	}
	u = tadd(x, u)
	if x % 3 == 1 {
		return (len(u.Items), u)
	}
	tfin(x, u)
}

// tswap's exit is a new Bag, stored through the pointer.
func tswap(x int, t Bag) (int, Bag) {
	let mut u = t
	u.N += 1
	(u.N, Bag{Items: u.Items.Append(x), N: u.N * 10})
}

func first(xs []int) int {
	if len(xs) > 0 {
		return xs[0]
	}
	-1
}

// tshare keeps u's items in another let before a call on u: the call's
// operand is a copy, so keep still holds the old first item.
func tshare(x int, t Bag) (int, Bag) {
	let mut u = t
	let keep = u.Items
	u = tset(x, u)
	(first(keep), u)
}

// viaRef runs the threaded helpers as the literals of a Modify and an
// Update: the cell's in-place body calls their pointer variants.
func viaRef(b Bag, x int) string {
	let r = sync.NewRef[Bag](b)
	let a = sync.Modify(r, func(t Bag) (int, Bag) { tstep(x, t) })
	let c = sync.Modify(r, func(t Bag) (int, Bag) { tswap(x, t) })
	let d = sync.Modify(r, func(t Bag) (int, Bag) { tshare(x + 1, t) })
	r.Update(func(t Bag) Bag { tadd(x, t) })
	let e = r.Get()
	"\(a),\(c),\(d)," + dig(e.Items) + ",\(e.N)"
}

// A shelf stores bags through a borrow: shelve's b is read once, as a
// field of the literal its Append stores, so b is owned (V5) and a caller
// copies only an argument it keeps (LY's ui.Fill).
type Box { B Bag }

type Shelf { boxes []Box }

func shelve(s *Shelf, b Bag) {
	s.boxes = s.boxes.Append(Box{B: b})
}

// viaShelf shelves a live b and a fresh literal, then writes each stored
// bag: b must not change.
func viaShelf(b Bag, x int) string {
	let mut s = Shelf{boxes: []Box{}}
	shelve(&s, b)
	shelve(&s, Bag{Items: []int{x, x + 1}, N: 0})
	if len(s.boxes[0].B.Items) > 0 {
		s.boxes[0].B.Items[0] = 700 + x
	}
	s.boxes[1].B.Items[0] = 800 + x
	dig(b.Items) + "," + dig(s.boxes[0].B.Items) + "," + dig(s.boxes[1].B.Items)
}

// settle is EX5a's credits step in its natural form (V6): a refusal
// returns b whole, before and after a let mut takes b.Items, a loop reads
// the scalar b.N, and the end is an update of b. b is owned, so a caller
// passes it unshared.
func settle(b Bag, x int) (int, Bag) {
	if x % 5 == 0 {
		return (0, b)
	}
	let mut items = b.Items
	if x % 7 == 0 {
		return (1, b)
	}
	if len(items) > 0 {
		items[0] = x
	}
	items = items.Append(x)
	// A read of a scalar field in a loop, as outbox's settle searches.
	let mut k = 0
	for _ in 0..2 {
		k = k + b.N
	}
	(k / 2, Bag{..b, Items: items})
}

// viaSettle runs settle on a live b and on a fresh literal.
func viaSettle(b Bag, x int) string {
	let (k, c) = settle(b, x)
	let (k2, d) = settle(Bag{Items: []int{x, x + 1}, N: 2}, x + 1)
	dig(b.Items) + ",\(k)," + dig(c.Items) + ",\(k2)," + dig(d.Items)
}

// total reads the cell through a lent read (V6, refown.go): its range
// keeps nothing of the value.
func total(r sync.Ref[Bag]) int {
	let mut s = 0
	for y in r.Get().Items {
		s = s + y
	}
	s
}

// snap returns the value it reads: a plain Get, which the cell marks
// shared.
func snap(r sync.Ref[Bag]) Bag {
	r.Get()
}

// scan writes the cell in place while its lent read still ranges over the
// value: the owned Update must copy first.
func scan(r sync.Ref[Bag], x int) int {
	let mut s = 0
	let mut first = true
	for y in r.Get().Items {
		if first {
			first = false
			r.Update(func(t Bag) Bag {
				let mut u = t
				if len(u.Items) > 0 {
					u.Items[len(u.Items) - 1] = 700 + x
				}
				u
			})
		}
		s = s + y
	}
	s
}

// viaLend reads a cell lent and plain between owned Updates.
func viaLend(b Bag, x int) string {
	let r = sync.NewRef[Bag](b)
	r.Update(func(t Bag) Bag { Bag{Items: t.Items.Append(x), N: t.N} })
	let t1 = total(r)
	let s = snap(r)
	r.Update(func(t Bag) Bag {
		let mut u = t
		if len(u.Items) > 0 {
			u.Items[0] = 900 + x
		}
		u
	})
	let t2 = scan(r, x)
	let t3 = total(r)
	"\(t1),\(t2),\(t3)," + dig(s.Items) + "," + dig(b.Items)
}

// lastRow keeps an element of its range: the element holds a slice, so
// the read stays a plain Get.
func lastRow(r sync.Ref[[][]int]) []int {
	let mut keep = []int{}
	for row in r.Get() {
		keep = row
	}
	keep
}

// pick keeps the result of a pure call on its read, which holds a slice:
// the read stays a plain Get.
func pick(r sync.Ref[Map[string, []int]]) []int {
	match r.Get().Get("k") {
	case Some as s:
		s.Value
	case None:
		[]int{}
	}
}

// viaKept writes each cell in place after a read kept a part of it.
func viaKept(x int) string {
	let rows = sync.NewRef[[][]int]([][]int{[]int{1, 2}})
	rows.Update(func(t [][]int) [][]int { t.Append([]int{x, x}) })
	let kept = lastRow(rows)
	rows.Update(func(t [][]int) [][]int {
		let mut u = t
		u[len(u) - 1][0] = 900 + x
		u
	})
	let m = sync.NewRef[Map[string, []int]](Map[string, []int]{"k": []int{x}})
	m.Update(func(t Map[string, []int]) Map[string, []int] {
		let mut u = t
		u["j"] = []int{0}
		u
	})
	let p = pick(m)
	m.Update(func(t Map[string, []int]) Map[string, []int] {
		let mut u = t
		match u.Get("k") {
		case Some as s:
			let mut xs = s.Value
			xs[0] = 900 + x
			u["k"] = xs
		case None:
		}
		u
	})
	dig(kept) + "," + dig(p)
}

type Pair { A []int, B []int }

// viaSpread updates a live let: the update keeps B, which shares b's
// array, and copies it alone (V1, valueFacts.baseParts), and replaces A
// with a let mut that only a later len reads (lengthRead), so q takes it
// with no copy. A Map taken by a root that writes it is read after by
// len, which a Put through the root would change.
func viaSpread(b Bag, x int) string {
	let p = Pair{A: b.Items, B: b.Items.Append(x)}
	let mut alive = []int{}
	for y in p.A {
		alive = alive.Append(y + x)
	}
	let mut q = Pair{..p, A: alive}
	if len(q.B) > 0 {
		q.B[0] = 900 + x
	}
	if len(q.A) > 0 {
		q.A[0] = 800 + x
	}
	let mut ms = Map[int, int]{}
	ms[1] = x
	let mut mw = ms
	mw[2] = x
	dig(p.A) + "," + dig(p.B) + "," + dig(q.A) + "," + dig(q.B) + ",\(len(alive)),\(len(ms)),\(len(mw))"
}

// viaSpreadRead is viaSpread whose let mut is read again by dig, which
// sees the write through q.A unless q took a copy.
func viaSpreadRead(b Bag, x int) string {
	let p = Pair{A: b.Items, B: b.Items.Append(x)}
	let mut alive = []int{}
	for y in p.A {
		alive = alive.Append(y + x)
	}
	let mut q = Pair{..p, A: alive}
	if len(q.B) > 0 {
		q.B[0] = 900 + x
	}
	if len(q.A) > 0 {
		q.A[0] = 800 + x
	}
	dig(p.A) + "," + dig(p.B) + "," + dig(q.A) + "," + dig(q.B) + ",\(len(alive)),1,2," + dig(alive)
}

// tbump takes the Bag first, so it lowers to a Go method: its pointer
// variant is a method on *Bag.
func tbump(t Bag, x int) Bag {
	let mut u = t
	u.N += x
	u
}

// tsplit binds a call's result with a let pattern, then overwrites u: the
// call's operand is a copy and w its own value. viaCall's let of tsplit
// has u dead after it: w is u's storage.
func tsplit(x int, t Bag) (int, Bag) {
	let mut u = t
	u.N += 1
	let (n, w) = tfin(x, u)
	u = Bag{Items: []int{}, N: n}
	(n + len(w.Items), Bag{Items: w.Items, N: w.N + u.N})
}

// tpick binds tlast's result with a let pattern in one arm of an if; the
// other arm uses u later in the source, but never after it: w is u's
// storage.
func tlast(x int, t Bag) (int, Bag) {
	let mut u = t
	u.N += x * 2
	(u.N, u)
}

func tpick(x int, t Bag) (int, Bag) {
	let mut u = t
	u.N += 1
	if x % 2 == 0 {
		let (n, w) = tlast(x, u)
		(n, w)
	} else {
		tfin(x + 1, u)
	}
}

func viaCall(b Bag, x int) Bag {
	let mut u = b
	u = tset(x, u)
	u = tadd(x, u)
	u = tbump(u, x)
	u = u.tbump(1)
	let (n, w) = tsplit(x, u)
	let (m, z) = tpick(x, w)
	Bag{Items: z.Items, N: z.N + n + m}
}

func run() string {
	let mut out = ""
	let mut st = Store{bags: []Bag{}}
	let mut m = Bag{Items: []int{}, N: 0}
	let mut doc = []int{}
	let b0 = Bag{Items: []int{}, N: 0}
`)
	g.bags = []hbag{{items: []int{}}}
	g.m = hbag{items: []int{}}
	for range 180 {
		g.stmt()
	}
	// The roots are written at least once, whatever the seed drew (the
	// checker refuses a let mut never reassigned).
	g.line("doc = doc.Append(0)")
	g.doc = append(g.doc, 0)
	for i, b := range g.bags {
		g.print(fmt.Sprintf("b%d.Items", i), b.items)
	}
	g.print("m.Items", g.m.items)
	g.print("doc", g.doc)
	want := g.out.String()
	g.b.WriteString("\tout\n}\n\nfunc main() needs Console {\n\tConsole.Println(run())\n}\n\n")
	g.b.WriteString(fmt.Sprintf("test Agrees {\n\tassert run() == %q\n}\n", want))
	return g.b.String(), want + "\n"
}

// TestHandoverAgrees is the seeded property (see above).
//
// It builds Go because it compares the runs of built programs with a
// model: the question is the values the program computes at run time,
// where an in-place write either shows through another binding or does
// not; no in-process check observes that, and Ergo has no reference
// interpreter yet (test-speed T8).
func TestHandoverAgrees(t *testing.T) {
	needsBuild(t)
	seeds := []uint64{1, 2, 3, 4}
	if *handoverSeed != 0 {
		seeds = []uint64{*handoverSeed}
	}
	reached := map[string]bool{}
	type run struct {
		seed      uint64
		src, want string
		name      string
		test      bool
	}
	var runs []run
	var programs []*lowered
	for _, seed := range seeds {
		src, want := handoverProgram(seed, reached)
		name := fmt.Sprintf("ho%d", seed)
		programs = append(programs, lowerValueMode(t, name, src, true))
		runs = append(runs, run{seed, src, want, name, false})
		programs = append(programs, lowerValueMode(t, name+"copy", src, true, "copy"))
		runs = append(runs, run{seed, src, want, name + "copy", false})
		programs = append(programs, lowerTestBuild(t, name+"test", src))
		runs = append(runs, run{seed, src, want, name + "test", true})
	}
	// The rule takes every shortcut somewhere: else the property proves
	// nothing about it.
	for _, form := range []string{"ergo.LineageAppend(", "ergo.SlicesConcatOwned[", "ringOwned(", "mkOwned(", "ergo.AppendPoison(", "ergo.LineageAppendCheck(", "taddPtr(", "tsetPtr(", "tfinPtr(", "tstepPtr(", "tswapPtr(", "tsharePtr(", "tbumpPtr(", "tsplitPtr(", "tlastPtr(", "tpickPtr("} {
		found := false
		for _, p := range programs {
			if strings.Contains(p.mainGo(), form) {
				found = true
			}
		}
		if !found {
			t.Errorf("no lowering of seeds %v calls %s", seeds, form)
		}
	}
	// own-read is taken where it may be and refused where it may not
	// (programs[0] is the rule's lowering of the first seed).
	body := func(src, name string) string {
		// A function whose first parameter is a borrow lowers to a method.
		i := strings.Index(src, "func "+name+"(")
		if i < 0 {
			i = strings.Index(src, ") "+name+"(")
		}
		if i < 0 {
			return ""
		}
		end := strings.Index(src[i:], "\nfunc ")
		if end < 0 {
			return src[i:]
		}
		return src[i : i+end]
	}
	// The record update copies its kept part alone, and takes the let mut
	// that only len reads again with no copy (V1).
	if b := body(programs[0].mainGo(), "viaSpread"); b == "" || strings.Contains(b, "ergoClonePair(") || strings.Contains(b, "Clone(alive)") {
		t.Errorf("the rule's viaSpread copies the whole base or alive:\n%s", b)
	}
	// shelve owns its b, so a fresh argument reaches its body uncopied (V5).
	if !strings.Contains(programs[0].mainGo(), "shelveOwned(") {
		t.Errorf("the rule does not own shelve's b")
	}
	// total's read of the cell is lent (V6).
	if !strings.Contains(programs[0].mainGo(), "RefGetLent(") {
		t.Errorf("the rule lends no read of a cell")
	}
	// pick keeps a Map value the pure Get returns, a union that holds a
	// slice, and lastRow keeps a row of its range: their reads stay plain.
	// The owned Updates of viaKept copy the row and the Map value they
	// write (a write through a part of a held value copies that part), so
	// the value law cannot see a lent read here; this is the promised fact
	// (mutants v6-lent-pure-result-any, v6-lent-range-elem-any).
	for _, name := range []string{"pick", "lastRow"} {
		if b := body(programs[0].mainGo(), name); b == "" || strings.Contains(b, "RefGetLent(") {
			t.Errorf("the rule lends %s's read, whose result it keeps:\n%s", name, b)
		}
	}
	// settle owns its b through its returns (V6).
	if !strings.Contains(programs[0].mainGo(), "settleOwned(") {
		t.Errorf("the rule does not own settle's b")
	}
	for name, copies := range map[string]bool{"peekKind": false, "peekItem": true, "peekPass": true, "trim": false, "peekWinLoop": true, "peekWinAround": false} {
		b := body(programs[0].mainGo(), name)
		if b == "" || strings.Contains(b, "Clone") != copies {
			var named []string
			for _, l := range strings.Split(programs[0].mainGo(), "\n") {
				if strings.Contains(l, name) {
					named = append(named, l)
				}
			}
			t.Errorf("the rule's %s copies %v, want %v:\n%s\n%s", name, !copies, copies, b, strings.Join(named, "\n"))
		}
	}
	exes := buildAll(t, programs, true)
	if exes == nil {
		t.Fatalf("the hand-over programs do not build (seeds %v)", seeds)
	}
	for _, r := range runs {
		out, stderr, code := runExe(t, exes[r.name])
		if r.test {
			if code != 0 {
				t.Errorf("seed %d, %s: the test build's assertion of the model fails (exit %d)\nReplay: go test -run '^TestHandoverAgrees$' ./internal/sketch/lower -args -handover.seed=%d\n%s\n--- test run\n%s%s", r.seed, r.name, code, r.seed, r.src, out, stderr)
			}
			continue
		}
		if out != r.want || code != 0 {
			t.Errorf("seed %d, %s: the program and the value model differ\nReplay: go test -run '^TestHandoverAgrees$' ./internal/sketch/lower -args -handover.seed=%d\n%s\n--- program (exit %d)\n%s%s\n--- model\n%s", r.seed, r.name, r.seed, r.src, code, out, stderr, r.want)
		}
	}
	if *handoverSeed == 0 {
		for _, s := range []string{"push", "branch", "ring on a live let", "root rings", "inline append on a live let", "grow", "cut", "root takes a push", "root pushes", "concat on a root", "concat on a live let", "concat on a dead local", "store add", "peek Kind", "peek Item", "peek Push", "peek Pass", "peek Method", "peek WinLoop", "peek WinAround", "root read then write", "root reslices", "root takes a let's cut", "let keeps the root", "trim through a borrow", "root threads arms", "arm on a live let", "root mk", "mk on a live let", "root both", "window kept", "window kept by a call", "window popped", "window read", "window read in flight", "loop take", "return keeps a read", "thread via a Ref", "spread keeps a part", "thread via a call"} {
			if !reached[s] {
				t.Errorf("seeds %v never write %q", seeds, s)
			}
		}
	}
}
