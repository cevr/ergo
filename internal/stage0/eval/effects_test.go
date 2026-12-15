package eval

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestEvalEffectsAgreeWithModel is the effect property of ORACLE O1
// (AGENTS.md, Tests: a seeded property against an independent reference
// model). Each seed generates a test whose body runs a sequence of
// effects through capabilities: Put, Get and Delete of an operation type
// Store whose provider keeps its cells in a sync.Ref; functions that need
// Store and io.Stdout and so take the providers of their caller; an
// operation value (a Table passed as a Store parameter); nested withs that
// rebind Store to a new provider, to the outer one again, to a named
// context's provider and to a local context's; and draws of a seeded
// Random. Every line is written through io.Stdout to an io.Recorder. The
// model is a Go interpreter of the same steps over Go maps: a stack of
// stores, the scale each store multiplies by, and a PCG of the same seed.
// The test asserts the recorder's text equals the model's; the member law
// DeleteAfterPut runs against Table and under the named context Doubled
// (types.md, Laws 10). The evaluator must pass all three obligations. A failing seed prints the Ergo source, the
// result and the replay command.
//
// Mutants only it kills (testdata/mutants.json): oracle-o1-skips-effect,
// oracle-o1-outer-binding-wins, oracle-o1-with-binding-leaks,
// oracle-o1-callee-loses-caps, oracle-o1-member-law-unbound,
// oracle-o1-context-law-unbound, oracle-o1-ops-table-dropped,
// oracle-o1-named-entry-sees-caller, oracle-o1-native-ref-update-lost,
// tbf-context-law-one-case (a run cut to the context law's need per case:
// the law has 100 cases' steps).
func TestEvalEffectsAgreeWithModel(t *testing.T) {
	n := 120
	if testing.Short() {
		n = 40
	}
	first := uint64(0)
	if s := os.Getenv("ERGO_EVAL_EFFECT_SEED"); s != "" {
		v, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, n = v, 1
	}
	reached := map[string]bool{}
	for seed := first; seed < first+uint64(n); seed++ {
		g := &effectGen{r: rand.New(rand.NewPCG(seed, 0x0e)), seed: seed, reached: reached}
		src := g.program()
		pkg := checked(t, src)
		rep, err := Run(pkg, DefaultBudget())
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, src)
		}
		for _, res := range rep.Results {
			if res.Status != Passed {
				t.Fatalf("seed %d: %s is %s (%s at %s:%d)\n%s\nreplay: ERGO_EVAL_EFFECT_SEED=%d go test -run TestEvalEffectsAgreeWithModel ./internal/stage0/eval",
					seed, res.Name, res.Status, res.Reason, res.Site.File, res.Site.Line, src, seed)
			}
		}
		names := map[string]bool{}
		for _, res := range rep.Results {
			names[res.Name] = true
		}
		for _, want := range []string{"Effects", "law Store.DeleteAfterPut for Table", "law Store.DeleteAfterPut under Doubled", "law Store.DeleteAfterPut under Keyed", "law Random.IntNInRange under Keyed"} {
			if !names[want] {
				t.Fatalf("seed %d: no obligation %s in %+v", seed, want, rep.Results)
			}
		}
		// The step budget is each case's (TP-BUILT-FAST): cut to the
		// context law's own need per case, the law still passes.
		for _, res := range rep.Results {
			if res.Name != "law Store.DeleteAfterPut under Doubled" || res.TotalCases < 2 {
				continue
			}
			b := DefaultBudget()
			b.Steps = (res.Steps + int64(res.TotalCases) - 1) / int64(res.TotalCases)
			// Only the law under test: the package pool gives the first
			// obligation b.Steps for each of its cases (the others would
			// spend the pool first).
			b.Select = func(name string) bool { return name == res.Name }
			cut, err := Run(pkg, b)
			if err != nil {
				t.Fatalf("seed %d: %v", seed, err)
			}
			for _, c := range cut.Results {
				if c.Name == res.Name && c.Status != Passed {
					t.Fatalf("seed %d: with %d steps a case, %s is %s (%s); it needs %d steps over %d cases\nreplay: ERGO_EVAL_EFFECT_SEED=%d go test -run TestEvalEffectsAgreeWithModel ./internal/stage0/eval",
						seed, b.Steps, c.Name, c.Status, c.Reason, res.Steps, res.TotalCases, seed)
				}
				if c.Name == res.Name {
					reached["context-law-cut"] = true
				}
			}
		}
	}
	if n > 1 {
		for _, k := range append(effectForms, "context-law-cut") {
			if !reached[k] {
				t.Fatalf("the seeds never reached the form %s (reached %v)", k, reached)
			}
		}
	}
}

// effectForms lists every step a run of seeds must reach.
var effectForms = []string{"put", "show", "bump", "drop", "via", "draw", "with-inline", "with-outer", "with-named", "with-local", "with-keyed", "missing"}

const effectPrelude = `import io
import rand
import strconv
import sync

type Missing { Key string }

type Store {
	Put(k string, v int),
	Get(k string) int fails Missing,
	Delete(k string) fails Missing,

	// DeleteAfterPut: a key put is there to delete.
	law DeleteAfterPut(k string, v int) { DeleteAfterPutHolds(k, v) },
}

type Table { cells sync.Ref[Map[string, int]], scale int } implements Store

func NewTable() Table { Scaled(1) }

func Scaled(by int) Table { Table{cells: sync.NewRef[Map[string, int]](Map[string, int]{}), scale: by} }

func Put(t Table, k string, v int) {
	t.cells.Update(func(m Map[string, int]) Map[string, int] { m.Put(k, v*t.scale) })
}

func Get(t Table, k string) int fails Missing {
	match t.cells.Get().Get(k) {
	case Some[int] as s:
		s.Value
	case None:
		Missing{Key: k}
	}
}

func Delete(t Table, k string) fails Missing {
	let found = sync.Modify(t.cells, func(m Map[string, int]) (bool, Map[string, int]) {
		if m.Get(k) == None {
			return (false, m)
		}
		(true, m.Delete(k))
	})
	if !found {
		return Missing{Key: k}
	}
}

func DeleteAfterPutHolds(k string, v int) bool needs Store {
	Store.Put(k, v)
	Store.Delete(k) catch {
	case Missing:
		return false
	}
	true
}

let Doubled = context { Store: Scaled(2) }

// Keyed's Store is built from the Random it binds before it.
let Keyed = context { Random: rand.Seeded(7), Store: Drawn() }

func Drawn() Table needs Random { Scaled(2 + Random.IntN(3)) }

func say(line string) needs io.Stdout { io.Stdout.Println(line) }

func show(k string) needs Store | io.Stdout {
	let v = Store.Get(k) catch {
	case Missing as m:
		say("missing " + m.Key)
		return
	}
	say(k + "=" + strconv.Itoa(v))
}

func bump(k string) needs Store {
	let v = Store.Get(k) catch {
	case Missing:
		0
	}
	Store.Put(k, v+1)
}

func drop(k string) needs Store | io.Stdout {
	Store.Delete(k) catch {
	case Missing as m:
		say("no " + m.Key)
	}
}

func via(s Store, k string, v int) { s.Put(k, v) }
`

// effectStore is the model of one Table: its cells and its scale.
type effectStore struct {
	cells map[string]int
	scale int
}

type effectGen struct {
	r       *rand.Rand
	seed    uint64
	b       strings.Builder
	out     []string
	stack   []*effectStore // the Store bound now, last
	outer   *effectStore   // the test's Table t
	draws   *rand.Rand     // the model of rand.Seeded
	reached map[string]bool
}

var effectKeys = []string{"a", "b", "c"}

func (g *effectGen) program() string {
	g.outer = &effectStore{cells: map[string]int{}, scale: 1}
	g.stack = []*effectStore{g.outer}
	rseed := g.r.Uint64N(1000)
	g.draws = rand.New(rand.NewPCG(rseed, randSeedHi))
	g.b.WriteString(effectPrelude)
	g.b.WriteString("\ntest Effects {\n\tlet out = io.NewRecorder()\n\tlet t = NewTable()\n")
	g.b.WriteString("\tlet local = context { Store: Scaled(5) }\n")
	fmt.Fprintf(&g.b, "\twith context { Store: t, io.Stdout: out, Random: rand.Seeded(%d) } {\n", rseed)
	g.steps(2, 4+g.r.IntN(8))
	g.b.WriteString("\t}\n")
	text := strings.Join(g.out, "")
	fmt.Fprintf(&g.b, "\tassert out.Text() == %s\n}\n", strconv.Quote(text))
	return g.b.String()
}

func (g *effectGen) top() *effectStore { return g.stack[len(g.stack)-1] }

func (g *effectGen) line(depth int, format string, args ...any) {
	g.b.WriteString(strings.Repeat("\t", depth))
	fmt.Fprintf(&g.b, format, args...)
	g.b.WriteByte('\n')
}

func (g *effectGen) say(s string) { g.out = append(g.out, s+"\n") }

func (g *effectGen) steps(depth, n int) {
	for i := 0; i < n; i++ {
		g.step(depth)
	}
}

func (g *effectGen) step(depth int) {
	k := effectKeys[g.r.IntN(len(effectKeys))]
	v := g.r.IntN(20) - 5
	kinds := []string{"put", "put", "show", "show", "bump", "drop", "via", "draw"}
	if depth < 4 {
		kinds = append(kinds, "with-inline", "with-outer", "with-named", "with-local", "with-keyed")
	}
	kind := kinds[g.r.IntN(len(kinds))]
	g.reached[kind] = true
	s := g.top()
	switch kind {
	case "put":
		g.line(depth, "Store.Put(%q, %d)", k, v)
		s.cells[k] = v * s.scale
	case "show":
		g.line(depth, "show(%q)", k)
		if x, ok := s.cells[k]; ok {
			g.say(k + "=" + strconv.Itoa(x))
		} else {
			g.reached["missing"] = true
			g.say("missing " + k)
		}
	case "bump":
		g.line(depth, "bump(%q)", k)
		s.cells[k] = (s.cells[k] + 1) * s.scale
	case "drop":
		g.line(depth, "drop(%q)", k)
		if _, ok := s.cells[k]; ok {
			delete(s.cells, k)
		} else {
			g.reached["missing"] = true
			g.say("no " + k)
		}
	case "via":
		g.line(depth, "via(t, %q, %d)", k, v)
		g.outer.cells[k] = v
	case "draw":
		g.line(depth, "say(strconv.Itoa(Random.IntN(%d)))", v+10)
		g.say(strconv.Itoa(g.draws.IntN(v + 10)))
	default:
		var inner *effectStore
		switch kind {
		case "with-inline":
			scale := 2 + g.r.IntN(3)
			g.line(depth, "with context { Store: Scaled(%d) } {", scale)
			inner = &effectStore{cells: map[string]int{}, scale: scale}
		case "with-outer":
			g.line(depth, "with context { Store: t } {")
			inner = g.outer
		case "with-named":
			g.line(depth, "with Doubled {")
			inner = &effectStore{cells: map[string]int{}, scale: 2}
		case "with-local":
			g.line(depth, "with local {")
			inner = &effectStore{cells: map[string]int{}, scale: 5}
		case "with-keyed":
			// Keyed's Drawn draws from Keyed's own Random, not the test's.
			// The block's draws continue Keyed's stream.
			g.line(depth, "with Keyed {")
			keyed := rand.New(rand.NewPCG(7, randSeedHi))
			inner = &effectStore{cells: map[string]int{}, scale: 2 + keyed.IntN(3)}
			saved := g.draws
			g.draws = keyed
			defer func() { g.draws = saved }()
			// A with builds only the entries its block reaches
			// (resources.md, What a with acquires 1): this use of Store
			// makes the block build Drawn, which draws first.
			g.line(depth+1, "Store.Put(%q, 0)", "z")
		}
		g.stack = append(g.stack, inner)
		g.steps(depth+1, 1+g.r.IntN(4))
		g.stack = g.stack[:len(g.stack)-1]
		g.line(depth, "}")
		// After the block the outer binding is back: show it.
		g.line(depth, "show(%q)", k)
		if x, ok := g.top().cells[k]; ok {
			g.say(k + "=" + strconv.Itoa(x))
		} else {
			g.say("missing " + k)
		}
	}
}

// TestWithAcquisitionMasksTaskStop: a stop arriving while a with's resource
// provider is being constructed still completes the constructor, registers
// the built provider, and runs its Close exactly once before the stop leaves
// the with, without entering the block (resources.md R7, R8; runtime.md I2).
// The parent pops the value the constructor's first Push waits to deliver,
// then Stop lands while the constructor's ready Pop is its next interruption
// point; the assertion holds the stop is masked there. Mutant only it kills
// (testdata/mutants.json): eval-with-acquire-unmasked. An Ergo test cannot
// pin this: Ergo runs the lowered runtime's masked Scope.WithAcquire
// (rt.AcquireInto), while this is the check-time evaluator's own step, which
// only Run in internal/stage0/eval reaches.
func TestWithAcquisitionMasksTaskStop(t *testing.T) {
	pkg := checked(t, `import queue
import sync
import task

let journal = sync.NewRef[[]string]([]string{})

func say(s string) { journal.Update(func(xs []string) []string { xs.Append(s) }) }

type Cap { Use() }

type Res { name string } implements Cap, Closer

func Use(r Res) { say("use") }
func Close(r Res) { say("close") }

func makeRes(sig queue.Queue[int], ready queue.Queue[int]) Res {
	sig.Push(1) catch {
	case queue.Closed:
		return Res{name: "closed"}
	}
	let _ = ready.Pop() catch {
	case queue.Closed:
		return Res{name: "closed"}
	}
	say("construct")
	Res{name: "ok"}
}

test Masks {
	journal.Set([]string{})
	let sig = queue.New[int](0)
	let ready = queue.New[int](1)
	try ready.Push(1)
	let kid = task.Go() {
		with context { Cap: makeRes(sig, ready) } {
			say("body")
			Cap.Use()
		}
	}
	let _ = try sig.Pop()
	kid.Stop()
	assert journal.Get() == []string{"construct", "close"}
}
`)
	rep, err := Run(pkg, DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Results) != 1 {
		t.Fatalf("the evaluator ran %d obligations, not the probe's 1: %+v", len(rep.Results), rep.Results)
	}
	for _, r := range rep.Results {
		if r.Status != Passed {
			t.Errorf("%s: %s (%s at %s:%d)", r.Name, r.Status, r.Reason, r.Site.File, r.Site.Line)
		}
	}
}
