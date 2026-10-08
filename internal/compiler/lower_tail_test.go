package compiler

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Effra has neither arithmetic nor recursive data, so a pure function reaches
// a depth of 10^6 by counting in binary over bool parameters: a ripple-carry
// increment whose every transition is one self call. A counter of n bits makes
// 2^n-1 calls before every bit is set.

// rippleCounter lowers one increment of an n-bit counter named b0..b(n-1) into
// nested ifs. call receives the next bit values (source expressions) and
// returns the tail expression for them; done is the all-ones result.
func rippleCounter(bits int, done string, call func(next []string) string) string {
	var build func(bit int) string
	build = func(bit int) string {
		if bit == bits {
			return done
		}
		// Bit is clear: it becomes set and every lower bit (all set) clears.
		clear := make([]string, 0, bits)
		for lower := 0; lower < bit; lower++ {
			clear = append(clear, "false")
		}
		clear = append(clear, "true")
		for rest := bit + 1; rest < bits; rest++ {
			clear = append(clear, fmt.Sprintf("b%d", rest))
		}
		return fmt.Sprintf("if b%d { %s } else { %s }", bit, build(bit+1), call(clear))
	}
	return build(0)
}

func counterParams(bits int) string {
	parts := make([]string, bits)
	for i := range parts {
		parts[i] = fmt.Sprintf("b%d: bool", i)
	}
	return strings.Join(parts, ", ")
}

func counterZero(bits int) string {
	return strings.TrimSuffix(strings.Repeat("false, ", bits), ", ")
}

// deepTailSource is a pure self tail call through an if ladder inside a match
// arm: Tick increments, Tock re-enters with the same bits, so it makes
// 2*(2^bits-1) calls.
func deepTailSource(bits int) string {
	tick := rippleCounter(bits, `"done"`, func(next []string) string {
		return "spin(Phase.Tock {}, " + strings.Join(next, ", ") + ")"
	})
	names := make([]string, bits)
	for i := range names {
		names[i] = fmt.Sprintf("b%d", i)
	}
	return fmt.Sprintf(`enum Phase { Tick; Tock }

fn spin(phase: Phase, %s) -> string {
    match phase {
        Phase.Tick => %s
        Phase.Tock => spin(Phase.Tick {}, %s)
    }
}

effect fn main() -> string {
    spin(Phase.Tick {}, %s)
}
`, counterParams(bits), tick, strings.Join(names, ", "), counterZero(bits))
}

const jsPrintMain = `console.log(await Effect.runPromise(__ef_function_main()));`

// jsHosts are the JavaScript engines a generated library module must behave
// the same on. Bun (JavaScriptCore) implements proper tail calls in strict
// code, so only Node (V8) exposes a missing loop as a stack overflow.
var jsHosts = []string{"bun", "node"}

// runJSHost runs a library module's probe under one host and reports the
// failure instead of ending the test, so a limit can be asserted.
func runJSHost(t *testing.T, host, source, assertions string) (string, error) {
	t.Helper()
	r := CompileFor(source, "js")
	if !r.Checked {
		t.Fatalf("js target: %+v", r.Diagnostics)
	}
	js, _, err := r.Emit(false)
	if err != nil {
		t.Fatal(err)
	}
	return runJSHostModule(t, host, js, assertions)
}

func runJSHostModule(t *testing.T, host, js, assertions string) (string, error) {
	t.Helper()
	path, err := exec.LookPath(host)
	if err != nil {
		t.Fatalf("%s is required for backend conformance tests", host)
	}
	dir := writeJSModule(t, map[string]string{"probe.mjs": withProbeImports(js) + "\n" + assertions})
	main, err := filepath.Abs(filepath.Join(dir, "probe.mjs"))
	if err != nil {
		t.Fatal(err)
	}
	args := []string{main}
	if host == "node" {
		args = []string{"--preserve-symlinks", "--preserve-symlinks-main", main}
	}
	output, err := exec.Command(path, args...).CombinedOutput()
	return string(output), err
}

func TestDeepSelfTailRecursionRunsOnBothTargets(t *testing.T) {
	// 2^19-1 increments, two calls each: more than 10^6 nested calls.
	source := deepTailSource(19)
	runGenericDataNative(t, source, "done\n")
	for _, host := range jsHosts {
		output, err := runJSHost(t, host, source, jsPrintMain)
		if err != nil || output != "done\n" {
			t.Fatalf("%s deep tail recursion: %v\n%.400s", host, err, output)
		}
	}
}

// runOnEveryHost runs source's main on native Go and on each JavaScript host
// and requires the same output from all of them.
func runOnEveryHost(t *testing.T, source, want string) {
	t.Helper()
	runGenericDataNative(t, source, want)
	for _, host := range jsHosts {
		output, err := runJSHost(t, host, source, jsPrintMain)
		if err != nil || output != want {
			t.Fatalf("%s: %v\n%.400s", host, err, output)
		}
	}
}

// rotationSource rotates three strings through an n-bit counter. Each call
// passes the old b and c forward and builds the new c from the old a and b, so
// a call that reassigned a parameter before evaluating every argument would
// change the result. The arguments are also if and match expressions that read
// the parameters.
func rotationSource(bits int) string {
	call := rippleCounter(bits, "a + b + c", func(next []string) string {
		return fmt.Sprintf(`rot(b, if flag { c } else { a }, match step { Step.Even => a + b; Step.Odd => b + c }, flip(step), %s)`, strings.Join(next, ", "))
	})
	return fmt.Sprintf(`enum Step { Even; Odd }
fn flip(step: Step) -> Step {
    match step {
        Step.Even => Step.Odd {}
        Step.Odd => Step.Even {}
    }
}
fn rot(a: string, b: string, c: string, step: Step, %s) -> string {
    let flag = b == c
    %s
}
effect fn main() -> string {
    rot("a", "b", "c", Step.Even {}, %s)
}
`, counterParams(bits), call, counterZero(bits))
}

// rotationExpected replays rotationSource with ordinary Go variables, taking
// every argument from the previous iteration's values.
func rotationExpected(bits int) string {
	a, b, c, even := "a", "b", "c", true
	for count := 1<<bits - 1; count > 0; count-- {
		flag := b == c
		next := c
		if !flag {
			next = a
		}
		third := b + c
		if even {
			third = a + b
		}
		a, b, c, even = b, next, third, !even
	}
	return a + b + c
}

func TestTailCallArgumentsAreEvaluatedBeforeParametersChange(t *testing.T) {
	for _, bits := range []int{1, 2, 4} {
		t.Run(fmt.Sprint(bits), func(t *testing.T) {
			runOnEveryHost(t, rotationSource(bits), rotationExpected(bits)+"\n")
		})
	}
}

// nonTailSource keeps its self call out of tail position: the result is
// prefixed after the call returns, so the function cannot become a loop.
func nonTailSource(bits int) string {
	body := rippleCounter(bits, `"done"`, func(next []string) string {
		return `"x" + deep(` + strings.Join(next, ", ") + `)`
	})
	return fmt.Sprintf(`fn deep(%s) -> string {
    %s
}
effect fn main() -> string {
    deep(%s)
}
`, counterParams(bits), body, counterZero(bits))
}

func TestNonTailSelfCallStaysRecursive(t *testing.T) {
	small := nonTailSource(3)
	runOnEveryHost(t, small, strings.Repeat("x", 7)+"done\n")
	r := CompileFor(small, "js")
	if lowerTail(r.Find("deep").function(t, r)) != nil {
		t.Fatal("a call whose result is used was planned as a tail call")
	}
	js, _, err := r.Emit(false)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(js, "while (true)") {
		t.Fatalf("non-tail recursion was lowered to a loop:\n%s", js)
	}
	native, _, err := emitGoApplication(CompileFor(small, "go"), GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(native, "for {") {
		t.Fatalf("non-tail recursion was lowered to a loop:\n%s", native)
	}
	// Known limit, not a bug: the pass does not turn general recursion into
	// iteration, so a deep non-tail recursion still exhausts a V8 stack.
	output, err := runJSHost(t, "node", nonTailSource(19), jsPrintMain)
	if err == nil || !strings.Contains(output, "Maximum call stack size exceeded") {
		t.Fatalf("expected the documented stack limit on Node, got %v\n%.300s", err, output)
	}
}

// function is the checked function a symbol names.
func (s *Symbol) function(t *testing.T, r *Result) *Function {
	t.Helper()
	for _, f := range r.Program.Functions {
		if f.Name == s.Name {
			return f
		}
	}
	t.Fatalf("no function %s", s.Name)
	return nil
}

const tailVoidAndDataSource = `import Data "effra/data"

fn pick(first: Data.Option<string>, second: Data.Option<string>, again: bool) -> string {
    if again {
        match first {
            Data.Option.Some { value } => value
            Data.Option.None => "none"
        }
    } else {
        pick(second, first, true)
    }
}
fn settle(done: bool) -> void {
    if done {
        void
    } else {
        settle(true)
    }
}
effect fn main() -> string {
    settle(false)
    let kept = pick(Data.Option.Some { value: "kept" }, Data.Option<string>.None {}, true)
    let swapped = pick(Data.Option.Some { value: "lost" }, Data.Option<string>.None {}, false)
    kept + " " + swapped
}
`

func TestTailLoopsHandleVoidResultsAndGenericDataParameters(t *testing.T) {
	runOnEveryHost(t, tailVoidAndDataSource, "kept none\n")
	for _, name := range []string{"pick", "settle"} {
		r := CompileFor(tailVoidAndDataSource, "go")
		if lowerTail(r.Find(name).function(t, r)) == nil {
			t.Fatalf("%s has a self tail call but was not planned as a loop", name)
		}
	}
}

const tailSelectivitySource = `error Stop
fn even(n: bool) -> bool {
    if n {
        true
    } else {
        odd(true)
    }
}
fn odd(n: bool) -> bool {
    if n {
        false
    } else {
        even(true)
    }
}
fn inner(n: bool) -> bool {
    if n {
        true
    } else {
        inner(true) == true
    }
}
fn branches(n: bool) -> bool {
    let unused = n
    if n {
        true
    } else {
        branches(true)
    }
}
effect fn recurse(n: bool) -> bool {
    if n {
        true
    } else {
        run recurse(true)
    }
}
effect fn main() -> bool {
    let reached = even(false) == inner(false)
    let loop = branches(false)
    run recurse(false)
}
`

func TestOnlyPureDirectSelfTailCallsArePlanned(t *testing.T) {
	r := CompileFor(tailSelectivitySource, "go")
	if !r.Checked {
		t.Fatalf("%+v", r.Diagnostics)
	}
	for name, want := range map[string]bool{
		"even":     false, // mutual recursion stays recursive
		"odd":      false,
		"inner":    false, // the call feeds an operator
		"branches": true,
		"recurse":  false, // effect functions are out of scope
		"main":     false,
	} {
		if got := lowerTail(r.Find(name).function(t, r)) != nil; got != want {
			t.Errorf("%s planned as a loop = %v, want %v", name, got, want)
		}
	}
	native, _, err := emitGoApplication(r, GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(native, "for {"); got != 1 {
		t.Fatalf("expected exactly one generated loop (branches), got %d:\n%s", got, native)
	}
	js, _, err := r.Emit(false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(js, "while (true)"); got != 1 {
		t.Fatalf("expected exactly one generated loop (branches), got %d", got)
	}
}

func TestParametersCannotBeShadowed(t *testing.T) {
	// The loop gives each iteration fresh parameter bindings, so the lowering
	// has no shadowing to preserve: a local may not reuse a parameter's name.
	r := Compile(`fn f(n: string, m: string) -> string {
    let n = n + "!"
    if m == "" {
        n
    } else {
        f(n, "")
    }
}`)
	if r.Checked || len(r.Diagnostics) == 0 || r.Diagnostics[0].Code != "EF101" {
		t.Fatalf("shadowing a parameter was admitted: %+v", r.Diagnostics)
	}
}

const tailGoldenSource = `fn settle(a: string, b: string, done: bool) -> string {
    if done {
        a + b
    } else {
        settle(b, a + b, true)
    }
}
effect fn main() -> string {
    settle("x", "y", false)
}
`

const tailGoldenJS = `const __ef_function_settle = (__ef_arg_a, __ef_arg_b, __ef_arg_done) => {
while (true) {
const __ef_local_a = __ef_arg_a;
const __ef_local_b = __ef_arg_b;
const __ef_local_done = __ef_arg_done;
if (__ef_local_done) {
return (__ef_local_a + __ef_local_b);
} else {
{
const __ef_next_a = __ef_local_b;
const __ef_next_b = (__ef_local_a + __ef_local_b);
const __ef_next_done = true;
__ef_arg_a = __ef_next_a;
__ef_arg_b = __ef_next_b;
__ef_arg_done = __ef_next_done;
continue;
}
}
}
};
`

const tailGoldenGo = `func efFunction_settle(efArg_a string, efArg_b string, efArg_done bool) string {
	for {
		efLocal_a := efArg_a
		_ = efLocal_a
		efLocal_b := efArg_b
		_ = efLocal_b
		efLocal_done := efArg_done
		_ = efLocal_done
		if efLocal_done {
			efTemp1 := efLocal_a
			return (efTemp1 + efLocal_b)
		} else {
			efTemp2 := efLocal_b
			efTemp3 := efLocal_a
			efTemp4 := (efTemp3 + efLocal_b)
			efTemp5 := true
			efArg_a = efTemp2
			efArg_b = efTemp4
			efArg_done = efTemp5
			continue
		}
	}
}
`

// The goldens pin the shape the lowering must keep: every argument is
// evaluated into a temporary, left to right, before any parameter is
// reassigned, and the body reads per-iteration bindings.
func TestTailLoopEmissionGolden(t *testing.T) {
	js, _, err := CompileFor(tailGoldenSource, "js").Emit(false)
	if err != nil {
		t.Fatal(err)
	}
	if start := strings.Index(js, "const __ef_function_settle"); start < 0 || !strings.HasPrefix(js[start:], tailGoldenJS) {
		t.Fatalf("JavaScript loop changed:\n%s", js)
	}
	native, _, err := emitGoApplication(CompileFor(tailGoldenSource, "go"), GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	if start := strings.Index(native, "func efFunction_settle"); start < 0 || !strings.HasPrefix(native[start:], tailGoldenGo) {
		t.Fatalf("Go loop changed:\n%s", native)
	}
}
