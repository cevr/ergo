// Package ownrun is the generator and reference model of the release run
// tests (#197 L8 B1; resources R5-R10, R21, R41, R43): lower's
// TestOwnershipRunModel and TestStaticReleaseAgrees run its programs on
// the text lowering, and irspike's TestIRGuaranteeModel on the IR. It
// holds test support only: no product code imports it.
package ownrun

import (
	"fmt"
	"math/rand/v2"
	"strings"
)

// orKind is a generated statement's kind.
type orKind uint8

const (
	orOpen   orKind = iota // let v = open(id, bad), or give(id, bad); mut marks let mut
	orUse                  // use(v)
	orMove                 // let v = w
	orClose                // v.Close()
	orKeep                 // keep(v): the callee takes v and releases it at its end
	orAssign               // v = open(id, bad), v a let mut (R41)
	orTemp                 // use(open(id, bad)), a temporary (R43)
	orIf                   // if n > cond { body } else { els }; head picks a try header
	orFor                  // for i in 0..loops { body }, with breakAt and contAt
	orFail                 // try fail(cond): fails when n > cond
	orBoom                 // boom(cond): a defect when n > cond
	orStop                 // the stop point: push to q, wait on hang
	orAgg                  // a value built of parts, a later one may leave (parts.go)
	orReturn               // if n > cond { return n }
	orQLoop                // for rV in qK.Values() { … }: each element owned (Q7)
	orOnExit               // scope.OnExit() { … }: an exit action on run's frame (Guarantees only)
)

// exitSpin is the count of the polling loop an exit action or a Close
// runs before it prints, in Guarantees' programs: more than one poll
// period of an amortized back edge (POLL-AMORT polls once per 1024), so
// the loop reaches a poll while a stop is pending, which its mask ignores.
const exitSpin = 5000

type orStmt struct {
	kind      orKind
	v, w      int // variables
	id        int
	bad, give bool
	mut       bool
	cond      int
	body, els []orStmt
	head      orHead // orIf: how the branch is written
	loops     int
	breakAt   int // -1 for none
	contAt    int // -1 for none
	agg       *orAggStmt
	q         int       // orQLoop: the queue's parameter number
	elems     []orEntry // orQLoop: the queue's elements, in push order
}

// orHead is how an orIf is written. A try that starts a header shares its
// node with the header (the if condition, the match subject): the header's
// temporaries and the try's failure edge must not share a release entry.
type orHead uint8

const (
	orHeadCmp   orHead = iota // if n > cond
	orHeadTry                 // if try above(n, cond)
	orHeadMatch               // match try side(n, cond) { case Hi: … case Lo: … }
)

// orGen generates an admitted body: it tracks each variable's state as
// the checker does (owned, moved, maybe) and uses only owned ones.
type orGen struct {
	r        *rand.Rand
	nextV    int
	nextID   int
	state    map[int]int // 0 owned, 1 moved, 2 maybe
	mut      map[int]bool
	scopes   [][]int
	stop     bool // the case has a stop point (top level, once)
	depth    int
	queues   []orStmt // the queue loops, by queue number (no stop case has one)
	stopCase bool
	n        int  // run's argument
	guar     bool // Guarantees: exit actions, spins and polling releases
	kinds    int  // the statement kinds a draw picks from
	spin     int  // Guarantees: the stop case's spin shape (spinShapes)
	exits    int  // Guarantees: exit actions placed at depth 1
}

func (g *orGen) owned() []int {
	var out []int
	for _, s := range g.scopes {
		for _, v := range s {
			if g.state[v] == 0 {
				out = append(out, v)
			}
		}
	}
	return out
}

func (g *orGen) declare(mut bool) int {
	v := g.nextV
	g.nextV++
	g.state[v] = 0
	g.mut[v] = mut
	g.scopes[len(g.scopes)-1] = append(g.scopes[len(g.scopes)-1], v)
	return v
}

func (g *orGen) id() int { g.nextID++; return g.nextID }

func (g *orGen) bad() bool { return g.r.IntN(7) == 0 }

func (g *orGen) block(n int) []orStmt {
	g.scopes = append(g.scopes, nil)
	g.depth++
	var out []orStmt
	for i := 0; i < n; i++ {
		out = append(out, g.stmt())
	}
	g.depth--
	g.scopes = g.scopes[:len(g.scopes)-1]
	return out
}

// snapshot and join are the generator's view of a branch's states.
func (g *orGen) snapshot() map[int]int {
	m := map[int]int{}
	for k, v := range g.state {
		m[k] = v
	}
	return m
}

func (g *orGen) join(a, b map[int]int) {
	for k := range g.state {
		x, y := a[k], b[k]
		switch {
		case x == y:
			g.state[k] = x
		default:
			g.state[k] = 2
		}
	}
}

func (g *orGen) stmt() orStmt {
	owned := g.owned()
	var muts []int
	for _, s := range g.scopes {
		for _, v := range s {
			if g.mut[v] && g.state[v] != 2 {
				muts = append(muts, v)
			}
		}
	}
	for {
		switch k := orKind(g.r.IntN(g.kinds)); k {
		case orAgg:
			return orStmt{kind: orAgg, agg: g.aggregate()}
		case orReturn:
			if g.r.IntN(3) != 0 {
				continue
			}
			return orStmt{kind: orReturn, cond: g.r.IntN(5)}
		case orQLoop:
			if g.stopCase || g.depth > 2 {
				continue
			}
			return g.queueLoop()
		case orOpen:
			mut := g.r.IntN(3) == 0
			s := orStmt{kind: orOpen, id: g.id(), bad: g.bad(), give: g.r.IntN(3) == 0, mut: mut}
			s.v = g.declare(mut)
			return s
		case orUse, orClose, orKeep, orMove:
			if len(owned) == 0 {
				continue
			}
			w := owned[g.r.IntN(len(owned))]
			switch k {
			case orUse:
				return orStmt{kind: orUse, w: w}
			case orMove:
				g.state[w] = 1
				s := orStmt{kind: orMove, w: w}
				s.v = g.declare(false)
				return s
			default:
				g.state[w] = 1
				return orStmt{kind: k, w: w}
			}
		case orAssign:
			if len(muts) == 0 {
				continue
			}
			v := muts[g.r.IntN(len(muts))]
			g.state[v] = 0
			return orStmt{kind: orAssign, v: v, id: g.id(), bad: g.bad()}
		case orTemp:
			return orStmt{kind: orTemp, id: g.id(), bad: g.bad()}
		case orIf:
			if g.depth > 2 {
				continue
			}
			s := orStmt{kind: orIf, cond: g.r.IntN(4), head: orHead(g.r.IntN(3))}
			before := g.snapshot()
			s.body = g.block(1 + g.r.IntN(3))
			then := g.snapshot()
			g.state = before
			g.state = g.snapshot()
			if g.r.IntN(2) == 0 {
				s.els = g.block(1 + g.r.IntN(2))
			}
			g.join(then, g.state)
			return s
		case orFor:
			if g.depth > 2 {
				continue
			}
			s := orStmt{kind: orFor, loops: 1 + g.r.IntN(3), breakAt: -1, contAt: -1}
			if g.r.IntN(2) == 0 {
				s.breakAt = g.r.IntN(s.loops)
			}
			if g.r.IntN(2) == 0 {
				s.contAt = g.r.IntN(s.loops)
			}
			// The body hands off nothing from outside (a second iteration
			// would use it after the hand-off): it sees no outer variable.
			saved := g.scopes
			g.scopes = nil
			s.body = g.block(1 + g.r.IntN(3))
			g.scopes = saved
			return s
		case orFail, orBoom:
			if g.r.IntN(3) != 0 {
				continue
			}
			return orStmt{kind: k, cond: g.r.IntN(5)}
		case orStop:
			if !g.stop || g.depth != 1 {
				continue
			}
			if g.guar && len(g.owned()) == 0 && g.exits == 0 {
				continue // Guarantees' stop releases something (I2)
			}
			g.stop = false
			if g.guar {
				// The task spins in a loop only the stop ends (spin).
				return orStmt{kind: orStop, cond: g.spin}
			}
			return orStmt{kind: orStop}
		case orOnExit:
			if !g.guar || g.depth > 3 {
				continue
			}
			if g.depth == 1 {
				g.exits++
			}
			s := orStmt{kind: orOnExit, id: g.id(), bad: g.bad()}
			if g.r.IntN(2) == 0 {
				s.loops = exitSpin
			}
			return s
		}
	}
}

// Generate is the program of one seed and its expected output.
func Generate(seed int) (string, string) { return generate(seed, false) }

// Guarantees is Generate's program with the dynamic guarantees that the
// IR must keep beside the releases (irspike TestIRGuaranteeModel): an
// exit action at any depth, registered on run's frame (one last-first
// list with its owned values, runtime.md Exit actions), some raising a
// defect and some running a polling loop first; a Close that runs a
// polling loop before it prints; and a stop point whose task then spins
// in a loop that only the stop ends, in one of four shapes (spinShapes).
// A release that runs while the stop is pending runs masked to its end
// (I2), and the stop is seen at a back edge (I1).
func Guarantees(seed int) (string, string) { return generate(seed, true) }

func generate(seed int, guar bool) (string, string) {
	kinds := 15
	if guar {
		kinds = 16
	}
	for sub := 0; ; sub++ {
		r := rand.New(rand.NewPCG(uint64(seed), uint64(sub)))
		stop := r.IntN(3) == 0
		spin := 0
		if guar {
			// Half of Guarantees' seeds stop, each spin shape in turn.
			stop, spin = seed%2 == 0, 1+(seed/2)%4
		}
		n := 1 + r.IntN(4)
		g := &orGen{r: r, state: map[int]int{}, mut: map[int]bool{}, stop: stop, stopCase: stop, n: n, guar: guar, kinds: kinds, spin: spin}
		body := g.block(3 + r.IntN(6))
		if stop && g.stop {
			continue // no stop point was placed
		}
		m := &orModel{n: n, queues: g.queues}
		want, reached := m.run(body, stop)
		if stop && !reached {
			continue // the body ended before its stop point
		}
		if seed%4 == 0 && !m.replaced {
			// One seed in four runs a reassignment of a value still
			// owned (R41), which a free draw reaches about once in fifty
			// programs.
			continue
		}
		return orSource(body, n, stop, g.queues, guar), want
	}
}

const orPrelude = `type Res { id int, bad bool } implements Closer

type Bad { n int }

func Close(r Res) needs Console {
	Console.Println("close \(r.id)")
	if r.bad {
		Unreachable("close \(r.id)")
	}
}

func open(id int, bad bool) Res needs Console {
	Console.Println("open \(id)")
	Res{id: id, bad: bad}
}

func give(id int, bad bool) Res needs Console {
	let r = open(id, bad)
	use(r)
	return r
}

func use(r Res) needs Console {
	Console.Println("use \(r.id)")
}

func keep(r own Res) needs Console {
	Console.Println("keep \(r.id)")
}

func fail(n int, c int) fails Bad {
	if n > c {
		return Bad{n: n}
	}
}

type Hi {}

type Lo {}

type Side = Hi | Lo

func above(n int, c int) bool fails Bad {
	if c < 0 {
		return Bad{n: n}
	}
	n > c
}

func side(n int, c int) Side fails Bad {
	if try above(n, c) {
		return Hi
	}
	Lo
}

func skip() {}

func boom(n int, c int) {
	if n > c {
		Unreachable("boom")
	}
}

`

// preludeClose is orPrelude's Close; guarClose is Guarantees' Close: it runs a
// polling loop before it prints, so a release that runs while a stop is
// pending prints its line only when its mask holds (I2).
const preludeClose = `func Close(r Res) needs Console {
	Console.Println("close \(r.id)")
`

var guarClose = fmt.Sprintf(`func Close(r Res) needs Console {
	let mut j = 0
	for _ in 0..%d {
		j = (j * 31 + r.id) %% 1000003
	}
	if j >= 0 {
		Console.Println("close \(r.id)")
	}
`, exitSpin)

// spinShapes are the loops a stopped task spins in, spinK for the stop
// point's cond K: one that only a stop ends, each in a frame that polls
// (it needs Console). Their iterations end: spin1 in an if whose arm
// breaks (the back-edge poll follows the if), spin2 in a continue (the
// poll precedes the continue; the body's last statement is a break),
// spin3 in a plain statement of a counted loop, spin4 in an if whose arm
// returns (an if with no else does not terminate, ir_end.go).
const spinShapes = `func spin1(n int) needs Console {
	let mut k = n
	for {
		k = k + 1
		if k < 0 {
			break
		}
	}
	Console.Println("spun \(k)")
}

func spin2(n int) needs Console {
	let mut k = n
	for {
		k = k + 1
		if k > 0 {
			continue
		}
		break
	}
	Console.Println("spun \(k)")
}

func spin3(n int) needs Console {
	let mut k = n
	for i in 0..4611686018427387904 {
		k = (k * 31 + i) % 1000003
	}
	Console.Println("spun \(k)")
}

func spin4(n int) needs Console {
	let mut k = n
	for {
		k = k + 1
		if k < 0 {
			Console.Println("spun \(k)")
			return
		}
	}
}

`

// orHasExit reports an exit action in list.
func orHasExit(list []orStmt) bool {
	for _, s := range list {
		if s.kind == orOnExit || orHasExit(s.body) || orHasExit(s.els) {
			return true
		}
	}
	return false
}

func orSource(body []orStmt, n int, stop bool, queues []orStmt, guar bool) string {
	var b strings.Builder
	if stop {
		b.WriteString("import queue\nimport task\n")
	} else if len(queues) > 0 {
		b.WriteString("import queue\n")
	}
	if orHasExit(body) {
		b.WriteString("import scope\n")
	}
	if stop || len(queues) > 0 || orHasExit(body) {
		b.WriteString("\n")
	}
	if guar {
		b.WriteString(strings.Replace(orPrelude, preludeClose, guarClose, 1))
		b.WriteString(spinShapes)
	} else {
		b.WriteString(orPrelude)
	}
	b.WriteString(orPartsPrelude)
	if len(queues) > 0 {
		b.WriteString(orQueuePrelude)
	}
	var qparams, qargs string
	for k := range queues {
		qparams += fmt.Sprintf(", q%d queue.Queue[Res]", k)
		qargs += fmt.Sprintf(", q%d", k)
	}
	if stop {
		b.WriteString("func run(n int, q queue.Queue[int], hang queue.Queue[int]) int fails Bad | queue.Closed needs Console {\n")
	} else {
		b.WriteString("func run(n int" + qparams + ") int fails Bad needs Console {\n")
	}
	orWrite(&b, body, 1, orAssigned(body, map[int]bool{}))
	b.WriteString("\tn\n}\n\n")
	if stop {
		fmt.Fprintf(&b, `func main() needs Console {
	let q = queue.New[int](1)
	let hang = queue.New[int](1)
	let t = task.Go() { run(%d, q, hang) }
	let _ = q.Pop() catch {
	case queue.Closed:
		0
	}
	t.Stop()
	Console.Println("stopped")
}
`, n)
	} else {
		b.WriteString("func main() needs Console {\n")
		// Each queue loop's queue is main's: filled and ended before run,
		// lent to run, and what run leaves in it is released at main's end.
		for k, q := range queues {
			fmt.Fprintf(&b, "\tlet q%d = queue.New[Res](%d)\n", k, len(q.elems))
			for _, e := range q.elems {
				fmt.Fprintf(&b, "\tfill(q%d, %d, %v)\n", k, e.id, e.bad)
			}
			fmt.Fprintf(&b, "\tq%d.End()\n", k)
		}
		fmt.Fprintf(&b, `	let v = run(%d%s) catch {
	case Bad:
		Console.Println("failure")
		-1
	}
	Console.Println("value \(v)")
}
`, n, qargs)
	}
	return b.String()
}

// orAssigned collects the variables a body reassigns: the only ones its
// let writes mut.
func orAssigned(list []orStmt, into map[int]bool) map[int]bool {
	for _, s := range list {
		if s.kind == orAssign {
			into[s.v] = true
		}
		orAssigned(s.body, into)
		orAssigned(s.els, into)
	}
	return into
}

func orWrite(b *strings.Builder, list []orStmt, depth int, muts map[int]bool) {
	ind := strings.Repeat("\t", depth)
	for _, s := range list {
		switch s.kind {
		case orOpen:
			let := "let"
			if muts[s.v] {
				let = "let mut"
			}
			fn := "open"
			if s.give {
				fn = "give"
			}
			fmt.Fprintf(b, "%s%s r%d = %s(%d, %v)\n", ind, let, s.v, fn, s.id, s.bad)
		case orUse:
			fmt.Fprintf(b, "%suse(r%d)\n", ind, s.w)
		case orMove:
			fmt.Fprintf(b, "%slet r%d = r%d\n", ind, s.v, s.w)
		case orClose:
			fmt.Fprintf(b, "%sr%d.Close()\n", ind, s.w)
		case orKeep:
			fmt.Fprintf(b, "%skeep(r%d)\n", ind, s.w)
		case orAssign:
			fmt.Fprintf(b, "%sr%d = open(%d, %v)\n", ind, s.v, s.id, s.bad)
		case orTemp:
			fmt.Fprintf(b, "%suse(open(%d, %v))\n", ind, s.id, s.bad)
		case orIf:
			if s.head == orHeadMatch {
				fmt.Fprintf(b, "%smatch try side(n, %d) {\n%scase Hi:\n", ind, s.cond, ind)
				orWrite(b, s.body, depth+1, muts)
				fmt.Fprintf(b, "%scase Lo:\n", ind)
				orWrite(b, s.els, depth+1, muts)
				if s.els == nil {
					fmt.Fprintf(b, "%s\tskip()\n", ind)
				}
				fmt.Fprintf(b, "%s}\n", ind)
				continue
			}
			if s.head == orHeadTry {
				fmt.Fprintf(b, "%sif try above(n, %d) {\n", ind, s.cond)
			} else {
				fmt.Fprintf(b, "%sif n > %d {\n", ind, s.cond)
			}
			orWrite(b, s.body, depth+1, muts)
			if s.els != nil {
				fmt.Fprintf(b, "%s} else {\n", ind)
				orWrite(b, s.els, depth+1, muts)
			}
			fmt.Fprintf(b, "%s}\n", ind)
		case orFor:
			i := fmt.Sprint("i", depth)
			if s.contAt < 0 && s.breakAt < 0 {
				i = "_"
			}
			fmt.Fprintf(b, "%sfor %s in 0..%d {\n", ind, i, s.loops)
			if s.contAt >= 0 {
				fmt.Fprintf(b, "%s\tif %s == %d {\n%s\t\tcontinue\n%s\t}\n", ind, i, s.contAt, ind, ind)
			}
			orWrite(b, s.body, depth+1, muts)
			if s.breakAt >= 0 {
				fmt.Fprintf(b, "%s\tif %s == %d {\n%s\t\tbreak\n%s\t}\n", ind, i, s.breakAt, ind, ind)
			}
			fmt.Fprintf(b, "%s}\n", ind)
		case orFail:
			fmt.Fprintf(b, "%stry fail(n, %d)\n", ind, s.cond)
		case orBoom:
			fmt.Fprintf(b, "%sboom(n, %d)\n", ind, s.cond)
		case orStop:
			if s.cond > 0 {
				// "stopping" before the push: main waits in Pop, so no stop is
				// pending yet, and every line after it runs after the stop.
				fmt.Fprintf(b, "%sConsole.Println(\"stopping\")\n%stry q.Push(1)\n%sspin%d(n)\n", ind, ind, ind, s.cond)
				continue
			}
			fmt.Fprintf(b, "%stry q.Push(1)\n%slet _ = try hang.Pop()\n", ind, ind)
		case orOnExit:
			fmt.Fprintf(b, "%sscope.OnExit() {\n", ind)
			if s.loops > 0 {
				fmt.Fprintf(b, "%s\tlet mut j = 0\n%s\tfor _ in 0..%d {\n%s\t\tj = (j * 31 + %d) %% 1000003\n%s\t}\n%s\tif j >= 0 {\n%s\t\tConsole.Println(\"exit %d\")\n%s\t}\n", ind, ind, s.loops, ind, s.id, ind, ind, ind, s.id, ind)
			} else {
				fmt.Fprintf(b, "%s\tConsole.Println(\"exit %d\")\n", ind, s.id)
			}
			if s.bad {
				fmt.Fprintf(b, "%s\tUnreachable(\"exit %d\")\n", ind, s.id)
			}
			fmt.Fprintf(b, "%s}\n", ind)
		case orAgg:
			s.agg.write(b, ind)
		case orReturn:
			fmt.Fprintf(b, "%sif n > %d {\n%s\treturn n\n%s}\n", ind, s.cond, ind, ind)
		case orQLoop:
			orWriteQueueLoop(b, s, depth, muts)
		}
	}
}

// orModel is the reference: run's frame list as a stack of entries, the
// single-task part of ownership.qnt. A scope end inside the frame
// releases its own entries, last first, and a defect there leaves the
// frame; leaving the frame releases every entry left, last first, each
// after an earlier defect.
type orModel struct {
	n      int
	out    []string
	stack  []*orEntry
	vars   map[int]*orEntry
	scope  map[int]int // variable -> its declaring scope
	nextSc int
	defect bool
	queues []orStmt    // the queue loops' queues, by number
	left   [][]orEntry // what each queue still holds
	// replaced is set when an assignment replaced a value still owned
	// (R41): the run releases the old value at the assignment.
	replaced bool
	// top is the scope of run's body: an exit action registers on run's
	// frame, whose list is that scope's, last first with its owned values
	// (runtime.md Exit actions 5).
	top int
}

type orEntry struct {
	id    int
	bad   bool
	scope int
	// parts is a tuple's or record's parts, released last first by its
	// generated release (B2), each after an earlier defect (R9).
	parts []*orEntry
	// silent marks a value whose release writes no line (a Snk: only its
	// defect shows).
	silent bool
	// exit marks an exit action (Guarantees): its run writes "exit ID".
	exit bool
}

// orExit is how a statement list ends.
type orExit uint8

const (
	exNormal orExit = iota
	exBreak
	exContinue
	exFail   // a typed failure leaves the frame
	exDefect // a defect leaves the frame
	exStop   // the stop point: the task is stopped there
	exReturn // a return leaves the frame with its value
)

func (m *orModel) say(f string, a ...any) { m.out = append(m.out, fmt.Sprintf(f, a...)) }

// release ends one entry: it reports a defect.
func (m *orModel) release(e *orEntry) bool {
	if e.parts != nil {
		bad := false
		for i := len(e.parts) - 1; i >= 0; i-- {
			bad = m.release(e.parts[i]) || bad
		}
		return bad
	}
	switch {
	case e.exit:
		m.say("exit %d", e.id)
	case !e.silent:
		m.say("close %d", e.id)
	}
	if e.bad {
		m.defect = true
		return true
	}
	return false
}

func (m *orModel) push(e *orEntry) { m.stack = append(m.stack, e) }

func (m *orModel) remove(e *orEntry) {
	for i := len(m.stack) - 1; i >= 0; i-- {
		if m.stack[i] == e {
			m.stack = append(m.stack[:i], m.stack[i+1:]...)
			return
		}
	}
}

// endScope releases the entries of scope sc, last first; a defect leaves
// the frame at once.
func (m *orModel) endScope(sc int) bool {
	for i := len(m.stack) - 1; i >= 0; i-- {
		e := m.stack[i]
		if e.scope != sc {
			continue
		}
		m.stack = append(m.stack[:i], m.stack[i+1:]...)
		if m.release(e) {
			return true
		}
	}
	return false
}

func (m *orModel) acquire(v, id int, bad bool, sc int) {
	e := &orEntry{id: id, bad: bad, scope: sc}
	m.push(e)
	m.vars[v] = e
	m.scope[v] = sc
}

// run executes the body and returns the expected output, and whether the
// stop point was reached.
func (m *orModel) run(body []orStmt, stop bool) (string, bool) {
	m.vars, m.scope = map[int]*orEntry{}, map[int]int{}
	// main fills each queue first.
	for _, q := range m.queues {
		for _, e := range q.elems {
			m.say("open %d", e.id)
		}
		m.left = append(m.left, append([]orEntry(nil), q.elems...))
	}
	m.top = m.nextSc + 1 // the scope m.block opens next
	x := m.block(body)
	reached := x == exStop
	// The frame's End: every entry left, last first.
	for i := len(m.stack) - 1; i >= 0; i-- {
		m.release(m.stack[i])
	}
	m.stack = nil
	switch {
	case m.defect || x == exDefect:
	case stop:
		m.say("stopped")
	case x == exFail:
		m.say("failure")
		m.say("value -1")
	default:
		m.say("value %d", m.n)
	}
	// main's End: each queue, last made first, releases what it still
	// holds, last entered first.
	for k := len(m.left) - 1; k >= 0; k-- {
		for i := len(m.left[k]) - 1; i >= 0; i-- {
			m.release(&m.left[k][i])
		}
	}
	if m.defect || x == exDefect {
		m.say("defect")
	}
	return strings.Join(m.out, "\n") + "\n", reached
}

func (m *orModel) block(list []orStmt) orExit {
	m.nextSc++
	sc := m.nextSc
	x := m.stmts(list, sc)
	if x == exNormal && m.endScope(sc) {
		return exDefect
	}
	return x
}

func (m *orModel) stmts(list []orStmt, sc int) orExit {
	for _, s := range list {
		if x := m.stmt(s, sc); x != exNormal {
			return x
		}
	}
	return exNormal
}

func (m *orModel) stmt(s orStmt, sc int) orExit {
	switch s.kind {
	case orOpen:
		m.say("open %d", s.id)
		if s.give {
			// give owns its local and returns it: its frame ends with
			// nothing else to release.
			m.say("use %d", s.id)
		}
		m.acquire(s.v, s.id, s.bad, sc)
	case orUse:
		m.say("use %d", m.vars[s.w].id)
	case orMove:
		// The old entry ends and the new owner registers its own, on top.
		e := m.vars[s.w]
		m.vars[s.w] = nil
		m.remove(e)
		m.acquire(s.v, e.id, e.bad, sc)
	case orClose:
		e := m.vars[s.w]
		m.vars[s.w] = nil
		m.remove(e)
		if m.release(e) {
			return exDefect
		}
	case orKeep:
		e := m.vars[s.w]
		m.vars[s.w] = nil
		m.remove(e)
		m.say("keep %d", e.id)
		if m.release(e) { // keep's frame releases it at its end
			return exDefect
		}
	case orAssign:
		m.say("open %d", s.id)
		ne := &orEntry{id: s.id, bad: s.bad, scope: m.scope[s.v]}
		m.push(ne) // the new value is owned before the old one is released
		old := m.vars[s.v]
		m.vars[s.v] = ne
		if old != nil {
			m.replaced = true
			m.remove(old)
			if m.release(old) {
				return exDefect
			}
		}
	case orTemp:
		m.say("open %d", s.id)
		e := &orEntry{id: s.id, bad: s.bad, scope: -1}
		m.push(e)
		m.say("use %d", s.id)
		m.remove(e)
		if m.release(e) {
			return exDefect
		}
	case orIf:
		if m.n > s.cond {
			return m.block(s.body)
		}
		if s.els != nil {
			return m.block(s.els)
		}
	case orFor:
		for i := 0; i < s.loops; i++ {
			if i == s.contAt {
				continue
			}
			m.nextSc++
			isc := m.nextSc
			x := m.stmts(s.body, isc)
			if x != exNormal {
				return x
			}
			if i == s.breakAt {
				if m.endScope(isc) {
					return exDefect
				}
				break
			}
			if m.endScope(isc) {
				return exDefect
			}
		}
	case orFail:
		if m.n > s.cond {
			return exFail
		}
	case orBoom:
		if m.n > s.cond {
			return exDefect
		}
	case orStop:
		if s.cond > 0 {
			m.say("stopping")
		}
		return exStop
	case orOnExit:
		// Registered on run's frame wherever it stands; it runs when run
		// ends, on every exit, masked (a defect in it joins the exit, and
		// the rest of the list still runs).
		m.push(&orEntry{id: s.id, bad: s.bad, scope: m.top, exit: true})
	case orAgg:
		return m.aggregate(s.agg, sc)
	case orReturn:
		if m.n > s.cond {
			return exReturn
		}
	case orQLoop:
		return m.queueLoop(s)
	}
	return exNormal
}

// Reassign is the hand-written case of a let mut reassigned while it still
// owns its value: few seeds reach it (3 of 48, and none with a use between
// the reassignment and the frame's end), so this body does. The old value
// is released at the assignment, before the next use (R41; mutant L8-B1
// "a reassignment does not release the old value", OPT9 r2).
func Reassign() (string, string) {
	body := []orStmt{
		{kind: orOpen, v: 1, id: 1, mut: true},
		{kind: orUse, w: 1},
		{kind: orAssign, v: 1, id: 2},
		{kind: orUse, w: 1},
	}
	want, _ := (&orModel{n: 1}).run(body, false)
	return orSource(body, 1, false, nil, false), want
}
