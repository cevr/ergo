package lower

import (
	"fmt"
	"strings"
	"testing"
)

// allocsProgram counts its own allocations in a test (MX-P3 F6): the
// counter is testing.Allocs, which only the test's ambient makes.
const allocsProgram = `import testing

func step(n int) int {
	n * 2 + 1
}

let counted = context needs TestAmbient {
	testing.Allocs: testing.NewAllocCounter(),
}

test StepAllocatesNothing {
	with counted {
		let mut total = 0
		assert testing.Allocs.PerRun(100, func() { total = total + step(3) }) == 0
	}
}
`

// TestTestCountsItsAllocations: an Ergo test counts the heap allocations
// of a call with testing.Allocs under a context that needs TestAmbient: it
// checks, and its lowered test calls the counter's body, AllocsPerRun. A
// main that makes the counter is S102, since only the test runner gives
// TestAmbient. Mutant (stdlib mutants.json): f6-counter-ambient-free.
func TestTestCountsItsAllocations(t *testing.T) {
	u := checkPackage(t, "main", []pkgSource{{testSourcePath, allocsProgram}}, nil)
	files, _, err := LowerIRTests(u)
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, f := range files {
		all.Write(f.Data)
	}
	text := all.String()
	at := strings.Index(text, "func "+goHelper("ergoTestStepAllocatesNothing")+"(")
	if at < 0 {
		t.Fatalf("no lowered test StepAllocatesNothing:\n%s", text)
	}
	// The bodies are IR since ca9f42c6a1 (FLIP M11): their calls are the IR
	// file's, main.go holds only their declarations.
	bodies := irCallTexts(t, files)
	var every []string
	for _, calls := range bodies {
		every = append(every, calls...)
	}
	calls, called := strings.Join(bodies[goHelper("ergoTestStepAllocatesNothing")], " "), strings.Join(every, " ")
	if !strings.Contains(calls, "PerRun(") || !strings.Contains(called, "TestFolder") {
		t.Errorf("the test does not open its folder and count through testing.Allocs: its IR calls %s", calls)
	}
	if !strings.Contains(called, "AllocsPerRun(") {
		t.Errorf("no lowered file calls the counter's body AllocsPerRun:\n%s", text)
	}
	const outside = `import testing

func main() needs Console {
	let c = testing.NewAllocCounter()
	Console.Println("\(testing.PerRun(c, 1, func() {}))")
}
`
	q := lowerSource("allocsoutside", outside, true)
	if got := fmt.Sprint(q.diags); q.err != nil || !strings.Contains(got, "S102") || !strings.Contains(got, "TestAmbient") {
		t.Errorf("a main that makes the counter: err=%v diagnostics=%s, want S102 naming TestAmbient", q.err, got)
	}
}

// TestEmptyCallCountsNothing builds and runs a lowered test that counts an
// empty call (the law testing.Allocs.EmptyCallIsZero's statement): the
// counter's Go body takes its callback in the caller's environment, so the
// adapter the lowering makes adds no allocation the count would charge to
// the call. It counts, and never times. It builds Go because it runs the
// emitted test harness under go test: the count is that run's verdict, and
// no in-process check observes it. Mutant
// allocs-counter-allocates-per-run adds an allocation to the counter's own
// loop.
func TestEmptyCallCountsNothing(t *testing.T) {
	needsBuild(t)
	const src = `import testing

let counted = context needs TestAmbient {
	testing.Allocs: testing.NewAllocCounter(),
}

test EmptyCallAllocatesNothing {
	with counted {
		assert testing.Allocs.PerRun(10, func() {}) == 0
	}
}
`
	prog := lowerTestBuild(t, "allocszero", src)
	exes := buildAll(t, []*lowered{prog}, true)
	if exes == nil {
		return
	}
	stdout, stderr, code := runExe(t, exes["allocszero"])
	if code != 0 {
		t.Fatalf("the lowered test failed (exit %d):\n%s\n%s\nsrc:\n%s", code, stdout, stderr, src)
	}
}
