package compiler

import (
	"strings"
	"testing"
)

// Spike #134 option H, round 3: one probe per law of note §6.8 that the
// prototype can express, and the review 2 probes (M2, M3, M4, m2, m3). A law
// probe runs on both targets and requires both outputs to be equal; a side
// condition is probed by its static refusal. Resource-lifetime probes are
// Go-only because Files and Runtime are native-only services.

const lawPrelude = `error Bad
error Deadline
effect fn fast(label: string) -> string { label }
effect fn slow(label: string) -> string uses { Clock } {
    run Clock.sleep(1s)
    label
}
effect fn hang() -> string uses { Clock } {
    run Clock.sleep(600s)
    "never"
}
effect fn bad() -> string raises { Bad } { fail Bad }
effect fn failSoon() -> string raises { Bad } uses { Clock } {
    run Clock.sleep(5ms)
    fail Bad
}
effect fn failLate() -> string raises { Bad } uses { Clock } {
    run Clock.sleep(1s)
    fail Bad
}
effect fn after(limit: i64, value: string) -> string uses { Clock } {
    run Clock.sleep(limit)
    value
}
effect fn deadlineOr(work: Effect<string, {}, { Clock }>, limit: i64, fallback: string) -> string uses { Clock } {
    race {
        fork work
        fork after(limit, fallback)
    }
}
effect fn main() -> void raises { Bad } {
    provide Clock = LiveClock, Console = Stdout {
        run program()
    }
}
`

// lawRun runs prelude+body on both targets, requires equal outputs, and
// returns the lines.
func lawRun(t *testing.T, body string) []string {
	t.Helper()
	source := lawPrelude + body
	goOut := spike134RunGo(t, source)
	jsOut := spike134RunJS(t, source)
	if goOut != jsOut {
		t.Fatalf("targets disagree: go %q, js %q", goOut, jsOut)
	}
	return strings.Split(strings.TrimSuffix(goOut, "\n"), "\n")
}

// lawPairs asserts that consecutive output lines are equal in pairs: each
// pair is a law's left side and right side.
func lawPairs(t *testing.T, lines []string, want ...string) {
	t.Helper()
	if len(lines) != 2*len(want) {
		t.Fatalf("got %d lines %q, want %d pairs %q", len(lines), lines, len(want), want)
	}
	for i, w := range want {
		if lines[2*i] != w || lines[2*i+1] != w {
			t.Fatalf("pair %d = %q / %q, want %q on both sides", i, lines[2*i], lines[2*i+1], w)
		}
	}
}

func lawRefused(t *testing.T, body, code, fragment string) {
	t.Helper()
	if d := spike134Diagnostics(lawPrelude + body); !spike134Has(d, code, fragment) {
		t.Fatalf("want %s %q for\n%s\ngot %+v", code, fragment, body, d)
	}
}

func lawAdmitted(t *testing.T, body string) {
	t.Helper()
	if r := CompileFor(lawPrelude+body, "go"); !r.Checked {
		t.Fatalf("refused:\n%s\n%+v", body, r.Diagnostics)
	}
}

// K1 first completion, K3 abandonment and K4 symmetry: the first arm to
// complete wins, success or failure; a loser's typed failure is abandoned;
// swapping the arms keeps the result. The latch-controlled arm-reversal test
// of the classification is runtime/effra/race_test.go (m7); K2 (loser cleanup
// precedes publication) is its "race completed before cleanup" assertion.
func TestSpike134LawsRaceK1K3K4(t *testing.T) {
	lines := lawRun(t, `
effect fn successLeft() -> string uses { Clock } { race { fork fast("fast") fork slow("slow") } }
effect fn successRight() -> string uses { Clock } { race { fork slow("slow") fork fast("fast") } }
effect fn failureLeft() -> string raises { Bad } uses { Clock } { race { fork failSoon() fork slow("slow") } }
effect fn failureRight() -> string raises { Bad } uses { Clock } { race { fork slow("slow") fork failSoon() } }
effect fn abandonedLeft() -> string raises { Bad } uses { Clock } { race { fork failLate() fork after(5ms, "abandoned") } }
effect fn abandonedRight() -> string raises { Bad } uses { Clock } { race { fork after(5ms, "abandoned") fork failLate() } }
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run successLeft())
    run Console.log(run successRight())
    run Console.log(run failureLeft().catch<Bad>("failure won"))
    run Console.log(run failureRight().catch<Bad>("failure won"))
    run Console.log(run abandonedLeft())
    run Console.log(run abandonedRight())
}
`)
	lawPairs(t, lines, "fast", "failure won", "abandoned")
	// K3 is a run-time law; statically the loser's row stays declared,
	// because either arm may win.
	lawRefused(t, `effect fn r() -> string uses { Clock } { race { fork failLate() fork after(5ms, "x") } }
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF107", "Bad")
}

// K5 identity, with its side conditions (review 2, M2; review 3, Minor 1):
// `race { fork w  fork never() }` behaves as `run w` in value and failure
// when w's result holds no owned value; its rows are w's rows united with
// never's. Every blocking primitive today charges a row (hang() uses Clock),
// so no empty-row never exists and the probe asserts the union: the race
// needs Clock where `run w` needs nothing. An arm whose result is owned is
// refused statically (EF123).
func TestSpike134LawK5Identity(t *testing.T) {
	lines := lawRun(t, `
effect fn plainSuccess() -> string { run fast("w") }
effect fn raceSuccess() -> string uses { Clock } { race { fork fast("w") fork hang() } }
effect fn plainFailure() -> string raises { Bad } { run bad() }
effect fn raceFailure() -> string raises { Bad } uses { Clock } { race { fork bad() fork hang() } }
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run plainSuccess())
    run Console.log(run raceSuccess())
    run Console.log(run plainFailure().catch<Bad>("caught"))
    run Console.log(run raceFailure().catch<Bad>("caught"))
}
`)
	lawPairs(t, lines, "w", "caught")
	// Same rows: dropping raises { Bad } is EF107 on both sides.
	lawRefused(t, `effect fn plainFailure() -> string { run bad() }
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF107", "Bad")
	lawRefused(t, `effect fn raceFailure() -> string uses { Clock } { race { fork bad() fork hang() } }
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF107", "Bad")
	// The requirement rows are a union: never's Clock joins w's empty row.
	lawAdmitted(t, `effect fn plainSuccess() -> string { run fast("w") }
effect fn program() -> void uses { Console } { run Console.log("x") }`)
	if d := spike134Diagnostics(lawPrelude + `effect fn raceSuccess() -> string { race { fork fast("w") fork hang() } }
effect fn program() -> void uses { Console } { run Console.log("x") }`); !spike134Has(d, "EF108", "Clock") {
		t.Fatalf("the race's rows must include never's Clock: %+v", d)
	}
	// Side condition: an owned result cannot leave the arm.
	lawRefused(t, `effect fn openNever() -> File raises { IoError } uses { Files, Clock } {
    run Clock.sleep(600s)
    run Files.openRead("x")
}
effect fn owned() -> string raises { IoError } uses { Files, Clock } {
    let file = race { fork Files.openRead("x") fork openNever() }
    run Files.readText(file)
}
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF123", "")
}

// K12 fork/join, with its side conditions (review 2, M2): `scope { let c =
// fork w; run c }` behaves as `run w` (same value, failure and rows) when w's
// result holds no owned value; an owned result is EF123.
func TestSpike134LawK12ForkJoin(t *testing.T) {
	lines := lawRun(t, `
effect fn plainSuccess() -> string { run fast("w") }
effect fn joinedSuccess() -> string { scope { let c = fork fast("w"); run c } }
effect fn plainFailure() -> string raises { Bad } { run bad() }
effect fn joinedFailure() -> string raises { Bad } { scope { let c = fork bad(); run c } }
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run plainSuccess())
    run Console.log(run joinedSuccess())
    run Console.log(run plainFailure().catch<Bad>("caught"))
    run Console.log(run joinedFailure().catch<Bad>("caught"))
}
`)
	lawPairs(t, lines, "w", "caught")
	lawRefused(t, `effect fn joinedFailure() -> string { scope { let c = fork bad(); run c } }
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF107", "Bad")
	// Review 2 probe p4b: forking an acquisition and using the File it
	// returns is refused, because the File is owned by the child.
	lawRefused(t, `effect fn owned() -> string raises { IoError } uses { Files } {
    scope {
        let c = fork Files.openRead("x")
        let file = run c
        run Files.readText(file)
    }
}
effect fn program() -> void uses { Console } { run Console.log("x") }`, "EF123", "")
}

// K12's resource side condition (Go only): resources that w acquires without
// returning them are released when the child completes, before the join
// returns; under `run w` they stay with the caller's owner until it closes.
func TestSpike134LawK12ResourceLifetime(t *testing.T) {
	source := `effect fn readOnly() -> string raises { IoError } uses { Files } {
    let file = run Files.openRead("../../examples/fixture.txt")
    run Files.readText(file)
}
effect fn direct() -> string raises { IoError } uses { Files, Runtime } {
    scope {
        let text = run readOnly()
        run Runtime.inspect()
    }
}
effect fn joined() -> string raises { IoError } uses { Files, Runtime } {
    scope {
        let child = fork readOnly()
        let text = run child
        run Runtime.inspect()
    }
}
effect fn program() -> void raises { IoError } uses { Files, Runtime, Console } {
    run Console.log("direct " + run direct())
    run Console.log("joined " + run joined())
}
effect fn main() -> void raises { IoError } {
    provide Files = LiveFiles, Runtime = RuntimeLive, Console = Stdout {
        run program()
    }
}
`
	lines := strings.Split(strings.TrimSpace(spike134RunGo(t, source)), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"resourceCount":1`) || !strings.Contains(lines[1], `"resourceCount":0`) || !strings.Contains(lines[1], `"state":"Done"`) {
		t.Fatalf("resource lifetime: want the direct owner to hold the file and the joined owner not to, got %q", lines)
	}
}

// K7 nested deadlines, library form: the earlier deadline wins in either
// nesting order, on one shared clock.
func TestSpike134LawK7NestedDeadlines(t *testing.T) {
	lines := lawRun(t, `
effect fn innerFirst() -> string uses { Clock } { run deadlineOr(deadlineOr(slow("work"), 5ms, "inner"), 1s, "outer") }
effect fn outerFirst() -> string uses { Clock } { run deadlineOr(deadlineOr(slow("work"), 1s, "inner"), 5ms, "outer") }
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run innerFirst())
    run Console.log(run outerFirst())
}
`)
	if len(lines) != 2 || lines[0] != "inner" || lines[1] != "outer" {
		t.Fatalf("nested deadlines: %q", lines)
	}
}

// K8 scope nesting: `scope { scope { body } }` behaves as `scope { body }`.
func TestSpike134LawK8ScopeNesting(t *testing.T) {
	lines := lawRun(t, `
effect fn single() -> string raises { Bad } { scope { let c = fork bad(); run c.catch<Bad>("caught") } }
effect fn nested() -> string raises { Bad } { scope { scope { let c = fork bad(); run c.catch<Bad>("caught") } } }
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run single())
    run Console.log(run nested())
}
`)
	lawPairs(t, lines, "caught")
}

// K9 provide/catch commute, positive case: with a plan whose build, release
// and cleanup raise nothing, moving the catch across the provision boundary
// keeps the result. Review 3, Minor 6: the probe covers both header shapes,
// and the layer header goes through the provision owner (a merged layer
// whose node depends on another node, built and released by the plan).
// Construction and release are not observable here: static layers select
// only pure implementation constructors (EF135 refuses effect factories), so
// no build step or release can log, and that part of the law is
// source-argued from the lowering (provision owner, LIFO release). The
// counterexample (a failing release, or a finalizer that observes the body's
// exit) has no surface spelling in the prototype, because Effra has no user
// finalizers; it is the condition of the law.
func TestSpike134LawK9ProvideCatch(t *testing.T) {
	lines := lawRun(t, `
service Store {
    effect fn label() -> string
}
service Name {
    effect fn get() -> string raises { Bad }
}
impl Memory for Store {
    effect fn label() -> string { "store" }
}
impl Failing for Name {
    effect fn get() -> string raises { Bad } { fail Bad }
}
impl FailingOverStore for Name uses { Store } {
    effect fn get() -> string raises { Bad } {
        let label = run Store.label()
        fail Bad
    }
}
layer Shared {
    Store = Memory
}
layer Plan provides { Name } {
    merge Shared;
    Name = FailingOverStore
}
effect fn catchInside() -> string {
    provide Name = Failing {
        run Name.get().catch<Bad>("caught")
    }
}
effect fn provideOnly() -> string raises { Bad } {
    provide Name = Failing {
        run Name.get()
    }
}
effect fn layerCatchInside() -> string {
    provide Plan {
        run Name.get().catch<Bad>("caught by layer")
    }
}
effect fn layerProvideOnly() -> string raises { Bad } {
    provide Plan {
        run Name.get()
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run catchInside())
    run Console.log(run provideOnly().catch<Bad>("caught"))
    run Console.log(run layerCatchInside())
    run Console.log(run layerProvideOnly().catch<Bad>("caught by layer"))
}
`)
	lawPairs(t, lines, "caught", "caught by layer")
}

// K10 shadowing: the inner provider wins.
func TestSpike134LawK10Shadowing(t *testing.T) {
	lines := lawRun(t, `
service Name {
    effect fn get() -> string
}
impl Outer for Name {
    effect fn get() -> string { "outer" }
}
impl Inner for Name {
    effect fn get() -> string { "inner" }
}
effect fn innerBlock() -> string uses { Name } {
    provide Name = Inner {
        run Name.get()
    }
}
effect fn shadowed() -> string {
    provide Name = Outer {
        run innerBlock()
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run shadowed())
}
`)
	if len(lines) != 1 || lines[0] != "inner" {
		t.Fatalf("shadowing: %q", lines)
	}
}

// K13 interrupt, three cases: after a success it is a no-op; a running child
// whose shutdown is interruption only is stopped and the interruption is
// normalised away; a retained failure is raised.
func TestSpike134LawK13Interrupt(t *testing.T) {
	lines := lawRun(t, `
effect fn afterSuccess() -> string {
    scope {
        let c = fork fast("value")
        let v = run c
        interrupt c
        v
    }
}
effect fn running() -> string uses { Clock } {
    scope {
        let c = fork hang()
        interrupt c
        "stopped"
    }
}
effect fn retained() -> string raises { Bad } uses { Clock } {
    scope {
        let c = fork bad()
        run Clock.sleep(20ms)
        interrupt c
        "not raised"
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run afterSuccess())
    run Console.log(run running())
    run Console.log(run retained().catch<Bad>("raised"))
}
`)
	if strings.Join(lines, ",") != "value,stopped,raised" {
		t.Fatalf("interrupt cases: %q", lines)
	}
}

// K16 owned fork: an unjoined child is interrupted when its owner block
// ends; it never runs past the block.
func TestSpike134LawK16OwnedFork(t *testing.T) {
	lines := lawRun(t, `
effect fn tick() -> void uses { Clock, Console } {
    run Clock.sleep(50ms)
    run Console.log("child outlived its block")
}
effect fn owner() -> string uses { Clock, Console } {
    scope {
        let c = fork tick()
        "block ended"
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run owner())
    run Clock.sleep(100ms)
    run Console.log("after")
}
`)
	if strings.Join(lines, ",") != "block ended,after" {
		t.Fatalf("owned fork: %q", lines)
	}
}

// M3 and K17: one provide contract for every header. A provide block owns
// its body whether its header names a layer or only service entries, so a
// resource acquired in the body cannot escape either shape (EF123), and both
// run when nothing escapes. K17: the service-entry block behaves as a scope
// around the library provision (today's `.provide<S>` stands in for the
// proposed `.provideService<S>`).
func TestSpike134ProvideBlockIsAlwaysAnOwner(t *testing.T) {
	const files = `layer FileLayer {
    Files = LiveFiles
}
`
	for _, header := range []string{"Files = LiveFiles", "FileLayer"} {
		escape := files + `effect fn escape() -> string raises { IoError } {
    let file = provide ` + header + ` {
        run Files.openRead("x")
    }
    "escaped"
}
effect fn program() -> void uses { Console } { run Console.log("x") }`
		lawRefused(t, escape, "EF123", "")
	}
	source := files + `effect fn readIt() -> string raises { IoError } uses { Files } {
    let file = run Files.openRead("../../examples/fixture.txt")
    run Files.readText(file)
}
effect fn byEntry() -> string raises { IoError } {
    provide Files = LiveFiles {
        run readIt()
    }
}
effect fn byLayer() -> string raises { IoError } {
    provide FileLayer {
        run readIt()
    }
}
effect fn byLibrary() -> string raises { IoError } {
    scope {
        run readIt().provide<Files>(LiveFiles)
    }
}
effect fn program() -> void raises { IoError } uses { Console } {
    run Console.log(run byEntry())
    run Console.log(run byLayer())
    run Console.log(run byLibrary())
}
effect fn main() -> void raises { IoError } {
    provide Console = Stdout {
        run program()
    }
}
`
	out := spike134RunGo(t, source)
	if out != strings.Repeat("scoped file read complete\n\n", 3) {
		t.Fatalf("provide shapes disagree: %q", out)
	}
}

// Review 3, Minor 2: a provide block owns its body, so a fork directly in it
// is legal (probe p1). The service-entry block lowers by K17, so any body is
// admitted; the child's provision reaches it through the block.
func TestSpike134ProvideBodyOwnsAFork(t *testing.T) {
	lines := lawRun(t, `
effect fn tick() -> string uses { Console } {
    run Console.log("tick")
    "ticked"
}
effect fn loose() -> string uses { Clock, Console } {
    run Clock.sleep(600s)
    run Console.log("child outlived its provide block")
    "late"
}
effect fn owner() -> string uses { Clock } {
    provide Console = Stdout {
        let h = fork tick()
        let unjoined = fork loose()
        let v = run h
        run Console.log("joined " + v)
        v
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run owner())
    run Console.log("after")
}
`)
	if strings.Join(lines, ",") != "tick,joined ticked,ticked,after" {
		t.Fatalf("fork in a provide body: %q", lines)
	}
}

// Review 4, Minor 2: the K17 lowering of a service-only provide block is
// hygienic. The provider is resolved at the header, so a body local spelled
// like the provider does not change the provision; the inner block of a
// nesting still wins (K10). Both targets print the same.
func TestSpike134ProvideBlockResolvesItsProviderAtTheHeader(t *testing.T) {
	const silent = `impl Silent for Console {
    effect fn log(message: string) -> void { void }
}
`
	for _, c := range []struct{ name, body, want string }{
		{"a body local spelled like the provider", `effect fn main() -> void {
    provide Console = Stdout {
        let Stdout = Silent
        run Console.log("visible")
    }
}
`, "visible\n"},
		{"control: a body local with another name", `effect fn main() -> void {
    provide Console = Stdout {
        let Other = Silent
        run Console.log("visible")
    }
}
`, "visible\n"},
		{"the inner block wins", `effect fn main() -> void {
    provide Console = Stdout {
        provide Console = Silent {
            run Console.log("hidden")
        }
        run Console.log("outer")
    }
}
`, "outer\n"},
		{"an inner local spelled like the outer binding's provider", `effect fn main() -> void {
    provide Console = Stdout {
        provide Console = Silent {
            let Stdout = Silent
            run Console.log("hidden")
        }
        let Silent = Stdout
        run Console.log("outer")
    }
}
`, "outer\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := silent + c.body
			goOut, jsOut := spike134RunGo(t, source), spike134RunJS(t, source)
			if goOut != c.want || jsOut != c.want {
				t.Fatalf("go %q, js %q, want %q", goOut, jsOut, c.want)
			}
		})
	}
}

// Review 5, Major 1: the K17 lowering provides the block's service to every
// recipe the body runs, handle joins included, with no exception by name or
// binding. Round 5 left `run c` unwrapped for any c some `let c = fork`
// bound anywhere in the body, so a recipe sharing a handle's name in a
// sibling or nested block ran under an ambient provider (`leak`). Every case
// runs under an ambient Stdout and prints the same on both targets.
func TestSpike134ProvideBlockWrapsEveryRun(t *testing.T) {
	const silent = `impl Silent for Console {
    effect fn log(message: string) -> void { void }
}
effect fn noisy() -> string uses { Console } {
    run Console.log("outer-fork")
    "noisy"
}
`
	for _, c := range []struct{ name, f, want string }{
		{"review 5 P1: a recipe named like a handle forked in a nested block", `    provide Console = Silent {
        let u = scope {
            let c = fork Console.log("forked")
            run c
        }
        let c = Console.log("leak")
        run c
    }`, "done\n"},
		{"review 5 P3: a recipe named like a handle forked in a sibling block", `    provide Console = Silent {
        let u = scope {
            let c = fork Console.log("forked")
            run c
        }
        let w = scope {
            let c = Console.log("leak2")
            run c
        }
    }`, "done\n"},
		{"control: the recipe renamed", `    provide Console = Silent {
        let u = scope {
            let c = fork Console.log("forked")
            run c
        }
        let d = Console.log("leak")
        run d
    }`, "done\n"},
		{"a handle forked outside the block and joined inside", `    let r = scope {
        let h = fork noisy()
        provide Console = Silent {
            let v = run h
            run Console.log(v)
        }
    }`, "outer-fork\ndone\n"},
		{"today's join and interrupt spellings", `    provide Console = Silent {
        let a = fork Console.log("a")
        let b = fork Console.log("b")
        run a.join()
        interrupt b
    }`, "done\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			source := silent + "effect fn f() -> void uses { Console } {\n" + c.f + "\n    run Console.log(\"done\")\n}\neffect fn main() -> void {\n    run f().provide<Console>(Stdout)\n}\n"
			goOut, jsOut := spike134RunGo(t, source), spike134RunJS(t, source)
			if goOut != c.want || jsOut != c.want {
				t.Fatalf("go %q, js %q, want %q", goOut, jsOut, c.want)
			}
		})
	}
}

// Review 4, Minor 2 and review 5, Minor 2: a service-only provide block is
// one provision boundary for lint. The header yields the block's one
// provision fact of each service, whatever the body runs, and every
// generated per-recipe provision (handle joins included, review 5 Major 1)
// folds its requirements into it. So EFL002 fires exactly once when no
// recipe in the block needs the service, including a body that runs no
// recipe at all, and never while some recipe does. Lint facts are the same
// on both targets.
func TestSpike134ProvideBlockIsOneProvisionForLint(t *testing.T) {
	const owner = `effect fn tick() -> string uses { Console } {
    run Console.log("tick")
    "ticked"
}
effect fn owner() -> string uses { Clock } {
    provide Console = Stdout {
        let h = fork tick()
        run Clock.sleep(1ms)
        let v = run h
        run Console.log("joined " + v)
        v
    }
}
effect fn program() -> void uses { Clock, Console } {
    run Console.log(run owner())
}
`
	r := CompileFor(lawPrelude+owner, "go")
	if !r.Checked {
		t.Fatalf("refused: %+v", r.Diagnostics)
	}
	var wrappedJoins, generated int
	mentionsH := func(e *Expr) bool {
		found := false
		var walk func(x *Expr)
		walk = func(x *Expr) {
			if x == nil || found {
				return
			}
			if x.Kind == "name" && x.Name == "h" {
				found = true
			}
			walk(x.Left)
			walk(x.Right)
			for _, a := range x.Args {
				walk(a)
			}
		}
		walk(e)
		return found
	}
	var visit func(e *Expr)
	visitBlock := func(b *Block) {
		if b == nil {
			return
		}
		for _, s := range b.Statements {
			visit(s.Value)
			visit(s.Payload)
		}
	}
	visit = func(e *Expr) {
		if e == nil {
			return
		}
		if e.Kind == "provide" && e.provideBlock != 0 {
			generated++
			if mentionsH(e.Left) {
				wrappedJoins++
			}
		}
		visit(e.Left)
		visit(e.Right)
		for _, a := range e.Args {
			visit(a)
		}
		visitBlock(e.Then)
		visitBlock(e.Else)
		for _, arm := range e.Arms {
			visitBlock(arm.Body)
		}
	}
	for _, function := range r.Program.Functions {
		if function.Name == "owner" {
			visitBlock(function.Body)
		}
	}
	// tick() under fork, Clock.sleep, the join of h and Console.log.
	if wrappedJoins != 1 || generated != 4 {
		t.Fatalf("want every run wrapped, the handle join included (four generated provisions), got wrapped joins=%d generated=%d", wrappedJoins, generated)
	}
	lines := lawRun(t, owner)
	if strings.Join(lines, ",") != "tick,joined ticked,ticked" {
		t.Fatalf("output %q", lines)
	}
	for _, c := range []struct {
		name, source string
		findings     int
	}{
		{"some recipe needs the service", owner, 0},
		{"no recipe needs the service", `effect fn quiet() -> string {
    provide Console = Stdout {
        let a = run fast("a")
        let b = run fast("b")
        a + b
    }
}
effect fn program() -> void uses { Clock, Console } {
    run Console.log(run quiet())
}
`, 1},
		{"a body that runs no recipe", `effect fn empty() -> void {
    provide Console = Stdout { void }
}
effect fn program() -> void uses { Clock, Console } {
    run empty()
    run Console.log("x")
}
`, 1},
		{"a body of pure lets", `effect fn pure() -> void {
    provide Console = Stdout {
        let a = 1
        void
    }
}
effect fn program() -> void uses { Clock, Console } {
    run pure()
    run Console.log("x")
}
`, 1},
		{"a body of only a handle join", `effect fn tick() -> string uses { Console } {
    run Console.log("tick")
    "ticked"
}
effect fn joins() -> string uses { Console } {
    scope {
        let h = fork tick()
        provide Console = Stdout {
            run h
        }
    }
}
effect fn program() -> void uses { Clock, Console } {
    run Console.log(run joins())
}
`, 1},
	} {
		for _, target := range []string{"go", "js"} {
			t.Run(c.name+"/"+target, func(t *testing.T) {
				r := CompileFor(lawPrelude+c.source, target)
				if !r.Checked {
					t.Fatalf("refused: %+v", r.Diagnostics)
				}
				findings := 0
				for _, d := range r.Lint(false).LintDiagnostics {
					if d.Code == "EFL002" {
						findings++
					}
				}
				if findings != c.findings {
					t.Fatalf("want %d EFL002, got %d: %+v", c.findings, findings, r.Lint(false).LintDiagnostics)
				}
			})
		}
	}
}

// Provision-lifetime workers are not part of option H (re-plan decision 1):
// review 3 found the round-3 layer `fork w(args)` entry unsound. Its code is
// kept behind EFFRA_SPIKE134_WORKERS=1 so the follow-up unit (U-workers)
// starts from reproducible failures. Without the flag the entry is refused.
func TestSpike134WorkerEntryIsNotPartOfOptionH(t *testing.T) {
	if d := spike134Diagnostics(workerProgram); !spike134Has(d, "EF002", "U-workers") {
		t.Fatalf("a layer worker entry must be refused without the flag: %+v", d)
	}
}

// workerProgram is the round-3 K18 program (review 2, M4): a layer `fork
// w(args)` entry starts after the build publishes, lives while the provided
// body runs, is interrupted when the body ends, and its failure surfaces at
// the provide edge on a normal close. Recorded for U-workers.
const workerProgram = `error Bad
service Log {
    effect fn note() -> string
}
impl LogLive for Log {
    effect fn note() -> string { "log" }
}
effect fn heartbeat(label: string) -> void uses { Clock, Console } {
    run Console.log(label)
    run Clock.sleep(600s)
    run Console.log("worker outlived its provision")
}
effect fn crash() -> void raises { Bad } uses { Clock } {
    run Clock.sleep(1ms)
    fail Bad
}
layer App provides { Log } {
    Log = LogLive;
    fork heartbeat("worker started")
}
layer Crashing provides { Log } raises { Bad } {
    Log = LogLive;
    fork crash()
}
effect fn appBody() -> void uses { Clock, Console, Log } {
    run Clock.sleep(20ms)
    run Console.log("program " + run Log.note())
}
effect fn useApp() -> void uses { Clock, Console } {
    provide App {
        run appBody()
    }
}
effect fn crashingBody() -> string uses { Clock, Log } {
    run Clock.sleep(20ms)
    run Log.note()
}
effect fn useCrashing() -> string raises { Bad } uses { Clock } {
    provide Crashing {
        run crashingBody()
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run useApp()
    run Console.log("after provision")
    run Console.log(run useCrashing().catch<Bad>("worker failed"))
}
effect fn main() -> void raises { Bad } {
    provide Clock = LiveClock, Console = Stdout {
        run program()
    }
}
`

// TestSpike134RecordedWorkerPrototype keeps the round-3 behaviour visible
// for U-workers. It is not evidence that workers are sound: see the
// known-failing probes below.
func TestSpike134RecordedWorkerPrototype(t *testing.T) {
	t.Setenv("EFFRA_SPIKE134_WORKERS", "1")
	want := "worker started\nprogram log\nafter provision\nworker failed\n"
	if got := spike134RunGo(t, workerProgram); got != want {
		t.Fatalf("go worker output %q, want %q", got, want)
	}
	if got := spike134RunJS(t, workerProgram); got != want {
		t.Fatalf("js worker output %q, want %q", got, want)
	}
	// The worker's failures are the layer's construction failures: a
	// declared layer raises must cover them, and a provide site must declare
	// them.
	undeclaredLayer := strings.Replace(workerProgram, "layer Crashing provides { Log } raises { Bad } {", "layer Crashing provides { Log } raises { } {", 1)
	if d := spike134Diagnostics(undeclaredLayer); !spike134Has(d, "EF134", "Bad") {
		t.Fatalf("worker failure outside the layer's raises admitted: %+v", d)
	}
	undeclaredSite := strings.Replace(workerProgram, "effect fn useCrashing() -> string raises { Bad } uses { Clock } {", "effect fn useCrashing() -> string uses { Clock } {", 1)
	if d := spike134Diagnostics(undeclaredSite); !spike134Has(d, "EF107", "Bad") {
		t.Fatalf("worker failure undeclared at the provide site admitted: %+v", d)
	}
	// The worker's requirements are the layer's inputs: without Clock at
	// the provide site the program is refused.
	missing := strings.Replace(workerProgram, "effect fn useApp() -> void uses { Clock, Console } {", "effect fn useApp() -> void uses { Console } {", 1)
	if d := spike134Diagnostics(missing); len(d) == 0 {
		t.Fatal("worker requirement not charged to the provide site")
	}
}

// spike134RunBoth runs source on both targets and returns each output with
// its exit status, without failing on a non-zero exit.
func spike134RunBoth(t *testing.T, source string) (string, string) {
	t.Helper()
	goResult := CompileFor(source, "go")
	if !goResult.Checked {
		t.Fatalf("go check: %+v", goResult.Diagnostics)
	}
	dir, err := emitGoForRun(goResult)
	if err != nil {
		t.Fatal(err)
	}
	goOut, err := runGoSource(dir)
	if err != nil {
		t.Fatal(err)
	}
	jsResult := CompileFor(source, "js")
	if !jsResult.Checked {
		t.Fatalf("js check: %+v", jsResult.Diagnostics)
	}
	entry, _, err := jsResult.Emit(true)
	if err != nil {
		t.Fatal(err)
	}
	jsOut, err := runJSSource(t, entry)
	if err != nil {
		t.Fatal(err)
	}
	return goOut, jsOut
}

// Known-failing probe w1 (review 3, B1), recorded for U-workers. The checker
// admits a program whose layer worker fails while the provided body fails:
// the provision owner joins both causes, which no row declares, and the
// program dies with an uncaught composite cause on both targets although
// every label is caught. The same shape with a scope child is EF107. This
// test asserts the defect, so it fails once U-workers repairs it (a refusal
// or a declared failure policy); U-workers then inverts it.
func TestSpike134KnownFailingW1WorkerCompositeIsUncaught(t *testing.T) {
	t.Setenv("EFFRA_SPIKE134_WORKERS", "1")
	const crash = `error Bad
error Other
service Log { effect fn note() -> string }
impl LogLive for Log { effect fn note() -> string { "log" } }
effect fn crash() -> void raises { Bad } uses { Clock } {
    run Clock.sleep(1ms)
    fail Bad
}
effect fn failingBody() -> string raises { Other } uses { Clock, Log } {
    run Clock.sleep(20ms)
    fail Other
}
effect fn program() -> void uses { Clock, Console } {
    let v = run useIt().catch<Bad>("caught bad").catch<Other>("caught other")
    run Console.log(v)
}
effect fn main() -> void {
    provide Clock = LiveClock, Console = Stdout { run program() }
}
`
	w1 := crash + `layer Crashing provides { Log } raises { Bad } {
    Log = LogLive;
    fork crash()
}
effect fn useIt() -> string raises { Bad, Other } uses { Clock } {
    provide Crashing { run failingBody() }
}
`
	if d := spike134Diagnostics(w1); len(d) != 0 {
		t.Fatalf("w1 is no longer admitted (U-workers repaired B1?): %+v", d)
	}
	goOut, jsOut := spike134RunBoth(t, w1)
	for target, out := range map[string]string{"go": goOut, "js": jsOut} {
		if !strings.HasSuffix(out, "|exit=1") || !strings.Contains(out, "Bad") || !strings.Contains(out, "Other") {
			t.Fatalf("%s: want the uncaught Bad + Other composite, got %q", target, out)
		}
	}
	// Control w2: the same failures with an ordinary scope child are refused.
	w2 := crash + `effect fn useIt() -> string raises { Bad, Other } uses { Clock } {
    scope {
        let w = fork crash()
        run failingBody().provide<Log>(LogLive)
    }
}
`
	if d := spike134Diagnostics(w2); !spike134Has(d, "EF107", "composite") {
		t.Fatalf("control w2 must be refused with EF107 composite: %+v", d)
	}
}

// Known-failing probe w5 (review 3, Major 3), recorded for U-workers. A
// worker entry reached through a diamond of merges starts once per path:
// "base worker started" prints twice on both targets, while the shared node
// is built once by declaration identity. Providing Base directly (w6) starts
// it once. This test asserts the defect; U-workers inverts it.
func TestSpike134KnownFailingW5WorkerDiamondStartsTwice(t *testing.T) {
	t.Setenv("EFFRA_SPIKE134_WORKERS", "1")
	const common = `service Log { effect fn note() -> string }
service Other { effect fn note() -> string }
impl LogLive for Log { effect fn note() -> string { "log" } }
impl OtherLive for Other { effect fn note() -> string { "other" } }
effect fn heartbeat(label: string) -> void uses { Console } { run Console.log(label) }
layer Base provides { Log } { Log = LogLive; fork heartbeat("base worker started") }
layer Left provides { Log } { merge Base }
layer Right provides { Log, Other } { merge Base; Other = OtherLive }
layer Top provides { Log, Other } { merge Left; merge Right }
effect fn body() -> string uses { Clock, Log } {
    run Clock.sleep(30ms)
    run Log.note()
}
effect fn main() -> void {
    provide Clock = LiveClock, Console = Stdout { run program() }
}
`
	w5 := common + `effect fn useIt() -> string uses { Clock, Console } { provide Top { run body() } }
effect fn program() -> void uses { Clock, Console } { run Console.log(run useIt()) }
`
	w6 := common + `effect fn useIt() -> string uses { Clock, Console } { provide Base { run body() } }
effect fn program() -> void uses { Clock, Console } { run Console.log(run useIt()) }
`
	for name, c := range map[string]struct {
		source string
		starts int
	}{"w5 diamond": {w5, 2}, "w6 direct": {w6, 1}} {
		goOut, jsOut := spike134RunBoth(t, c.source)
		for target, out := range map[string]string{"go": goOut, "js": jsOut} {
			if got := strings.Count(out, "base worker started"); got != c.starts {
				t.Fatalf("%s on %s: the worker started %d times, recorded %d: %q", name, target, got, c.starts, out)
			}
		}
	}
}

// Review 2, m2 (probe p3): racing a fork handle races the observation, not
// the child. The losing arm is the join, so the child keeps running and can
// be joined afterwards.
func TestSpike134RacingAHandleRacesItsObservation(t *testing.T) {
	lines := lawRun(t, `
effect fn observed() -> string uses { Clock } {
    scope {
        let child = fork slow("child finished")
        let first = race {
            fork child
            fork after(5ms, "deadline")
        }
        first + " / " + run child
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run observed())
}
`)
	if len(lines) != 1 || lines[0] != "deadline / child finished" {
		t.Fatalf("racing a handle: %q", lines)
	}
}

// Review 2, m3 (probe p7): the handle reading follows the type, not the
// binder: a handle bound through an if joins with run; selecting or aliasing
// a handle moves it and keeps it a handle (it can still be interrupted); and
// a handle passed where a recipe is expected is its join recipe.
func TestSpike134HandleReadingFollowsTypes(t *testing.T) {
	lines := lawRun(t, `
effect fn choose(left: bool) -> string {
    scope {
        let child = if left { fork fast("left") } else { fork fast("right") }
        run child
    }
}
effect fn asRecipe() -> string uses { Clock } {
    scope {
        let child = fork fast("joined as a recipe")
        run deadlineOr(child, 1s, "deadline")
    }
}
effect fn selected(left: bool) -> string {
    scope {
        let a = fork fast("selected a")
        let b = fork fast("selected b")
        let chosen = if left { a } else { b }
        let alias = chosen
        let v = run alias
        interrupt chosen
        v
    }
}
effect fn program() -> void raises { Bad } uses { Clock, Console } {
    run Console.log(run choose(true))
    run Console.log(run choose(false))
    run Console.log(run asRecipe())
    run Console.log(run selected(true))
    run Console.log(run selected(false))
}
`)
	if strings.Join(lines, ",") != "left,right,joined as a recipe,selected a,selected b" {
		t.Fatalf("handle reading: %q", lines)
	}
}
