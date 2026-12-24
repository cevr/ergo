package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The gate's Ergo-side twin is the root ergo.work's task gate (the fast
// tier's steps) and task gate-full (gate and the full tier's own steps),
// which bin/ergo-self task runs (docs/specs/workspace.md, WS-6). This test
// holds the two declarations together: it reads the Go gate's own step
// table (gateSteps), which only a Go test in this package can read, so no
// Ergo test can do it.

// taskGateGoOnly are the gate's steps that are not go test and have no
// step in task gate, each with the reason it stays with the Go gate.
var taskGateGoOnly = map[string]string{
	"gofmt":                   "formats Go source; it leaves with the Go files (R5)",
	"go vet":                  "vets Go source; it leaves with the Go files (R5)",
	"go vet every GOOS":       "vets Go source for every GOOS; it leaves with the Go files (R5)",
	"build bin/ergo":          "builds stage 0 by Go, into the gate's cache; bin/ergo-self task runs on a built bin/ergo",
	"build bin/ergo-self":     "builds the tool task gate runs on: it is built before the task starts (scripts/build-ergo.sh)",
	"coverage store backtest": "replays the Go gate's coverage store (scripts/gate -backtest): it tests the Go gate itself",
	"provenance analyzer":     "analyzes stage 0's Go checker (tools/provenance): it leaves with internal/stage0",
	"sizes":                   "counts the Go packages' sizes (internal/sizes): it leaves with the Go files",
	"examples (default)":      "the Go runner (scripts/examples) holds the legs the ledgers' example killers and gate.sh use; task gate runs the fast tier's programs as gate-example-PROGRAM steps (TestTaskGateExamplesAreTheFastTier)",
	"examples (full tier)":    "the modules' full-tier packages and the default programs outside the fast tier wait on a steps-from line of ergo.work; the Go runner runs them",
}

// taskWorkWords are a work-file line's words as compiler/driver's
// lexWorkLine reads them: blanks separate words, "..." (with backslash
// escapes) and backquoted text are one word each, and // outside them
// starts a comment.
func taskWorkWords(line string) []string {
	var out []string
	for i := 0; i < len(line); {
		c := line[i]
		switch {
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case strings.HasPrefix(line[i:], "//"):
			return out
		case c == '"' || c == '`':
			var b strings.Builder
			for i++; i < len(line) && line[i] != c; i++ {
				if c == '"' && line[i] == '\\' && i+1 < len(line) {
					i++
				}
				b.WriteByte(line[i])
			}
			i++
			out = append(out, b.String())
		default:
			start := i
			for i < len(line) && line[i] != ' ' && line[i] != '\t' && line[i] != '\r' && !strings.HasPrefix(line[i:], "//") {
				i++
			}
			out = append(out, line[start:i])
		}
	}
	return out
}

// taskWorkWord is w as a work-file line writes it: bare when it can be.
func taskWorkWord(w string) string {
	if w != "" && !strings.ContainsAny(w, " \t\"'`$;|&()<>*?#") && !strings.Contains(w, "//") {
		return w
	}
	if !strings.Contains(w, "`") {
		return "`" + w + "`"
	}
	return fmt.Sprintf("%q", w)
}

// TestTaskGateParity: every gate step that is not go test has a step of
// the root ergo.work's task gate with the same argv (task gate when the
// fast tier runs it, task gate-full when only the full tier does: its
// task line or an after line names the step), with a
// memory line when the gate runs it alone (MemoryHeavy), or is one of
// taskGateGoOnly; and every row of taskGateGoOnly names such a step.
func TestTaskGateParity(t *testing.T) {
	root := checkoutRoot(t)
	steps, err := gateSteps(root)
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(root, "ergo.work"))
	if err != nil {
		t.Fatal(err)
	}
	argvTask := map[string]string{}
	memory := map[string]string{}
	after := map[string][]string{}
	for _, line := range strings.Split(string(text), "\n") {
		words := taskWorkWords(line)
		switch {
		case len(words) == 3 && words[0] == "task" && (words[1] == "gate" || words[1] == "gate-full"):
			// A tier's own step is one of its steps, as its after lines are.
			after[words[1]] = append(after[words[1]], words[2])
		case len(words) >= 3 && words[0] == "task":
			argvTask[strings.Join(words[2:], "\x00")] = words[1]
		case len(words) == 3 && words[0] == "memory":
			memory[words[1]] = words[2]
		case len(words) >= 3 && words[0] == "after":
			after[words[1]] = append(after[words[1]], words[2:]...)
		}
	}
	name := regexp.MustCompile("[^a-z0-9]+")
	var missing []string
	seen := map[string]bool{}
	for _, step := range steps {
		if len(step.Argv) >= 2 && step.Argv[0] == "go" && step.Argv[1] == "test" {
			continue
		}
		seen[step.Name] = true
		tier := "gate-full"
		if step.Class == classFast {
			tier = "gate"
		}
		task, ok := argvTask[strings.Join(step.Argv, "\x00")]
		if !ok {
			if _, goOnly := taskGateGoOnly[step.Name]; goOnly {
				continue
			}
			var words []string
			for _, w := range step.Argv {
				words = append(words, taskWorkWord(w))
			}
			task = "gate-" + strings.Trim(name.ReplaceAllString(strings.ToLower(step.Name), "-"), "-")
			missing = append(missing, fmt.Sprintf("task %s %s\nafter %s %s", task, strings.Join(words, " "), tier, task))
			continue
		}
		if !slices.Contains(after[tier], task) {
			t.Errorf("%s (%s) is in the %s tier; no after %s line names %s", step.Name, task, map[string]string{"gate": "fast", "gate-full": "full"}[tier], tier, task)
		}
		if tier == "gate-full" && slices.Contains(after["gate"], task) {
			t.Errorf("%s (%s) runs in the full tier only; after gate names it", step.Name, task)
		}
		if step.MemoryHeavy && memory[task] == "" {
			t.Errorf("%s runs alone in the gate (MemoryHeavy); ergo.work has no memory %s line", step.Name, task)
		}
	}
	if len(missing) > 0 {
		t.Errorf("gate steps with no step in ergo.work's task gate and no taskGateGoOnly row; declare them:\n%s", strings.Join(missing, "\n"))
	}
	for n := range taskGateGoOnly {
		if !seen[n] {
			t.Errorf("taskGateGoOnly names %q, which is no gate step that is not go test", n)
		}
	}
}

// taskGateExampleGoRun are the fast tier's programs whose Ergo legs (the
// three commands of taskGateExampleCommand) do not all pass, each with
// the first failure: they get no step of task gate and stay with the Go
// runner (scripts/examples) until their cause is fixed.
var taskGateExampleGoRun = map[string]string{
	"bookmarks":      "verify cases: FAIL list-file: stdout differs",
	"catalog":        "test: REFUSED ReceiptAllocations: defect: the evaluator does not support with context: a named context or a Context value at cmd/catalog/main.ergo:126:2; the nb2 runner also refused: nb2 interp: the runtime's ergo_std_allocs_per_run is not modelled",
	"cborpack":       "test: REFUSED EncodeReusesItsBuffer: defect: the evaluator does not support with context: a named context or a Context value at cbor/cbor.ergo:201:2; the nb2 runner also refused: nb2 interp: the runtime's ergo_std_allocs_per_run is not modelled",
	"cells":          "test: REFUSED law CounterAgrees: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"chat":           "test: REFUSED law ChatRoomActorConcurrentLinearizable: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: actor.start: a step that fails (its F) waits on AR-Nb",
	"counter-gui":    "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"cron":           "verify cases: FAIL badtable: stderr differs",
	"dash-gui":       "test: REFUSED law ViewAsksForFrames: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"deploys":        "test: REFUSED law CreateThenShow: skipped: calls effectful function createThenShowHolds at api/handle.ergo:61:1; the nb2 runner also refused: input: capability parameter",
	"draw-gui":       "test: REFUSED law ZoomButtonsCoverTheRange: defect: the evaluator has no native for extern ui.newArgs at group.ergo:99:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"editor-gui":     "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"events":         "verify cases: ergo build: native route refused: events/cmd/events.main: untyped: the checker left a node of kind 28 untyped [lane CHECKER]",
	"fetchpool":      "test: REFUSED law OpenWithRetryReturnsLastErrorUnderFaulty: skipped: calls effectful function openAndNumber at pool/pool.ergo:177:1; the nb2 runner also refused: capability: no function Number of Offline",
	"fieldnotes":     "verify cases: FAIL bad-note: stderr differs",
	"task-board":     "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"echo-chat":      "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"counter-list":   "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"runtime-faults": "test: REFUSED law CrashShowsTheCrashView: defect: the evaluator has no native for extern scope.InForce without its row type argument at crash.ergo:298:12; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"domain-search":  "test: REFUSED WireAgreesWithOrigin: skipped: the evaluator does not give task.Defect's Text for the defect: runtime error: attempt to call non-function value at task.ergo:104:27; the nb2 runner also refused: nb2 interp: step budget spent",
	"scoped-engine":  "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"canvas-scenes":  "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"signup-form":    "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"gallery":        "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"address-routes": "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"stopwatch":      "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"query-table":    "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"transfers":      "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"weather":        "test: REFUSED law BoundaryIsTheMatch: defect: the evaluator has no native for extern ui.newArgs at group.ergo:99:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"permit-wizard":  "test: REFUSED TourWorkIsBounded: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or block captures it, and nb2 copies a mut argument in and out (types.md, Function values 3)",
	"fluid-gallery":  "verify cases: ergo build: native route refused: fluidgallery/cmd/fluid-gallery.main: closure: f is passed mutably to the call whose literal or block captures it, and nb2 copies a mut argument in and out (types.md, Function values 3) [lane POLY]",
	"gent":           "test: REFUSED law ReplayIsTheRun: defect: the evaluator has no native for extern actor.recovering at actor.ergo:830:1; the nb2 runner also refused: untyped: the checker left a call untyped",
	"jobs":           "test: REFUSED law FailuresCoverContract: skipped: a generator is unavailable at api/failure.ergo:21:1; the nb2 runner also refused: fails: wired[BadBody | Conflict | NotFound] with no call that",
	"jsonparse":      "test: REFUSED SuiteVerdicts: skipped: strings.Builder.WriteQuoted: the evaluator holds Builder as a native handle and has no native for WriteQuoted at flat/print.ergo:46:4; the nb2 runner also refused: nb2 interp: step budget spent",
	"jsonv":          "test: REFUSED DepthIsLimited: incomplete: step budget exceeded at native.ergo:1252:9; the nb2 runner also refused: nb2 interp: step budget spent",
	"kmeans":         "verify cases: FAIL few: stderr differs",
	"kvstore":        "check: file/log.ergo:171:51: error S108: cannot index func() Calls__kv_Store needs gen.Draws",
	"lease-sync":     "test: REFUSED law replica.Authority.AheadIsRefused for Leases: the evaluator does not run it; the nb2 runner also refused: law: unsupported operation type argument",
	"logstat":        "verify cases: FAIL files: stdout differs; stderr differs; status differs: got 1, want 0",
	"lzpack":         "verify cases: FAIL corrupt: stderr differs",
	"mdhtml":         "verify cases: FAIL file: stdout differs; stderr differs; status differs: got 1, want 0",
	"pipeline":       "test: REFUSED SceneAgreesWithStoryMinIntSeed: defect: the evaluator has no native for extern testing.Op.Answer at pipeline/scene.ergo:579:2; the nb2 runner also refused: extern: actor.recovering waits on nb2's actor lowering (actor-rows.md AR-10c: recovering)",
	"regex":          "test: fatal error: stack overflow in the checker's obligationsUndrawnOf (regexengine/backtrack, regexengine/nfa)",
	"router":         "test: REFUSED law FifoCommit: defect: the evaluator has no native for extern actor.NewHost at actor.ergo:1278:1; the nb2 runner also refused: type: an extern go type (a host value)",
	"stars-gui":      "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"todo-gui":       "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: f is passed mutably to the call whose literal or blo",
	"toktree":        "verify cases: FAIL sample: stdout differs; stderr differs; status differs: got 1, want 0",
	"tomlparse":      "verify cases: FAIL check: stdout differs; stderr differs; status differs: got 1, want 0",
	"triage":         "verify cases: ergo build: native route refused: triage/cmd/triage.main: emit link: symbol: input 1: undefined symbol ergo_hash [lane E3]",
	"twig":           "verify cases: FAIL check: stderr differs",
	"work":           "verify cases: FAIL adopt: stdout differs; stderr differs; status differs: got 1, want 0",
	"tally-board":    "test: REFUSED law Explored: defect: the evaluator has no native for extern actor.start at actor.ergo:216:1; the nb2 runner also refused: closure: a function value whose function has a mut parameter ",
	"objstore":       "verify cases: ergo build: native route refused: objstore/cmd/objstore.main: tasks: a task failing with 3 types (the single-task runtime carries one) [lane CORE]",
	"qualify":        "test: REFUSED law InProcessQualifies: incomplete: step budget exceeded at native.ergo:203:4; the nb2 runner also refused: generic: type parameter N of N not inferred (no instance reco",
	"board":          "test: REFUSED law storeLifecycle.StoreIsClosedOnBothPaths for liveStoreLifecycle: the evaluator does not run it; the nb2 runner also refused: type: basic 0",
	"lookup":         "test: REFUSED law Resolver.Answered for hostsLawResolver: the evaluator does not run it; the nb2 runner also refused: its values have no generator: testing.VirtualClock has an une",
}

// taskGateExampleCommand is the command of program's step of task gate:
// bin/ergo-self checks and tests every package of the program and runs
// its binary against its recorded cases, in the program's folder.
func taskGateExampleCommand(program string) string {
	return "cd examples/" + program + " && ../../bin/ergo-self check ./... && ../../bin/ergo-self test ./... && ../../bin/ergo-self verify cases ./cmd/" + program + " --cases cases"
}

// TestTaskGateExamplesAreTheFastTier: the root ergo.work's task gate runs
// each program of scripts/examples/fast-tier.txt (the single list of the
// fast tier's programs) as one step of its own, gate-example-PROGRAM, with
// taskGateExampleCommand (a verdict key of its own), named by task gate-examples,
// which task gate runs; it holds no step for a program the list lacks,
// and a program of taskGateExampleGoRun has none. An Ergo test cannot do
// it: its proof key holds its package's files and what it reaches by
// declaration, so a read of ergo.work or fast-tier.txt is outside the key
// and an edit to either would replay a stale pass; go test keys a test on
// the files it opens.
func TestTaskGateExamplesAreTheFastTier(t *testing.T) {
	root := checkoutRoot(t)
	list, err := os.ReadFile(filepath.Join(root, "scripts", "examples", "fast-tier.txt"))
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile(filepath.Join(root, "ergo.work"))
	if err != nil {
		t.Fatal(err)
	}
	const prefix = "gate-example-"
	steps := map[string]string{}
	var named []string
	var gateAfter []string
	for _, line := range strings.Split(string(text), "\n") {
		words := taskWorkWords(line)
		switch {
		case len(words) == 5 && words[0] == "task" && strings.HasPrefix(words[1], prefix) && words[2] == "sh" && words[3] == "-c":
			steps[strings.TrimPrefix(words[1], prefix)] = words[4]
		case len(words) >= 2 && words[0] == "task" && strings.HasPrefix(words[1], prefix):
			t.Errorf("task %s is not one sh -c step", words[1])
		case len(words) == 3 && words[0] == "task" && words[1] == "gate-examples":
			named = append(named, words[2])
		case len(words) >= 3 && words[0] == "after" && words[1] == "gate-examples":
			named = append(named, words[2:]...)
		case len(words) >= 3 && words[0] == "after" && words[1] == "gate":
			gateAfter = append(gateAfter, words[2:]...)
		}
	}
	if !slices.Contains(gateAfter, "gate-examples") {
		t.Errorf("no after gate line names gate-examples")
	}
	listed := map[string]bool{}
	for _, line := range strings.Split(string(list), "\n") {
		program := strings.TrimSpace(line)
		if program == "" || strings.HasPrefix(program, "#") {
			continue
		}
		listed[program] = true
		if reason, goRun := taskGateExampleGoRun[program]; goRun {
			if _, ok := steps[program]; ok {
				t.Errorf("%s stays Go-run (%s) and has a step of task gate", program, reason)
			}
			continue
		}
		cmd, ok := steps[program]
		switch {
		case !ok:
			t.Errorf("fast-tier.txt lists %s; ergo.work has no step for it; declare:\ntask %s%s sh -c `%s`", program, prefix, program, taskGateExampleCommand(program))
		case cmd != taskGateExampleCommand(program):
			t.Errorf("%s%s runs %q, want %q", prefix, program, cmd, taskGateExampleCommand(program))
		}
		if ok && !slices.Contains(named, prefix+program) {
			t.Errorf("task gate-examples does not name %s%s", prefix, program)
		}
	}
	for program := range steps {
		if !listed[program] {
			t.Errorf("ergo.work has a step for %s, which fast-tier.txt does not list", program)
		}
	}
	for program := range taskGateExampleGoRun {
		if !listed[program] {
			t.Errorf("taskGateExampleGoRun names %s, which fast-tier.txt does not list", program)
		}
	}
}

// TestTaskGateCheckModulesHoldsTheKnownErrors: scripts/gate/check-modules.sh
// (task gate-check-modules) passes when each module's errors are the ones it
// names, and fails, naming the module, on an error it does not name (in a
// named folder or another one), on one more of a named error, on a named
// error that is gone, and on a check that ends with no answer. bin/ergo-self
// is a stub that prints the module's check.out and ends with its check.exit,
// so nothing is built. An Ergo test cannot do it: it would run a script its
// proof key does not hold, and an edit to the script would replay a stale
// pass; go test keys a test on the files it opens.
func TestTaskGateCheckModulesHoldsTheKnownErrors(t *testing.T) {
	script := filepath.Join(checkoutRoot(t), "scripts", "gate", "check-modules.sh")
	if _, err := os.ReadFile(script); err != nil {
		t.Fatal(err)
	}
	const (
		s108    = "serve/daemon_tree.ergo:41:2: error S108: held is dropped\n"
		l001    = "models/syncflow/syncflow.ergo:56:1: error L001 []: unused suppression\n"
		types1  = "orchestrate/types.ergo:255:1: error L001 []: unused suppression\n"
		types2  = "orchestrate/types.ergo:268:1: error L001 []: unused suppression\n"
		warning = "a.ergo:1:2: warning L180 [compact-catch] (p1.00): a catch\n  instead: one line\n"
		added   = "b.ergo:3:4: error S103: not exhaustive\n"
	)
	for _, c := range []struct {
		name, module, out, exit, want string
	}{
		{"the known errors", "", "", "", ""},
		{"a new error in a named folder", "atlas", s108 + added, "1", "modules/atlas/b.ergo:3:4: error S103"},
		{"a new error in another folder", "stm", added, "1", "modules/stm/b.ergo:3:4: error S103"},
		{"an unformatted file", "stm", "b.ergo:1:1: FMT: not formatted\n", "1", "modules/stm/b.ergo:1:1: FMT"},
		{"one more of a named error", "board", l001 + l001, "1", "modules/board/models/syncflow/syncflow.ergo:56:1: error L001"},
		{"a named error gone", "atlas", warning, "0", "modules/atlas: remove serve/daemon_tree.ergo S108 from gate-check-modules"},
		{"one of two named errors gone", "orchestrate", types1, "1", "modules/orchestrate: remove orchestrate/types.ergo L001 from gate-check-modules"},
		{"no answer", "stm", "killed\n", "137", "modules/stm: check ended with exit 137"},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(rel, text string, mode os.FileMode) {
				path := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(text), mode); err != nil {
					t.Fatal(err)
				}
			}
			module := func(name, out, exit string) {
				write("modules/"+name+"/ergo.mod", "module "+name+"\n", 0o644)
				write("modules/"+name+"/check.out", out, 0o644)
				write("modules/"+name+"/check.exit", exit, 0o644)
			}
			write("bin/ergo-self", "#!/bin/sh\ncat check.out\nexit \"$(cat check.exit)\"\n", 0o755)
			module("atlas", warning+s108, "1")
			module("board", l001, "1")
			module("orchestrate", types1+types2, "1")
			module("stm", warning, "0")
			if c.module != "" {
				module(c.module, c.out, c.exit)
			}
			cmd := exec.Command("sh", script)
			cmd.Dir = root
			out, err := cmd.CombinedOutput()
			if (err != nil) != (c.want != "") {
				t.Fatalf("check-modules.sh: %v, want a failure: %v\n%s", err, c.want != "", out)
			}
			if !strings.HasPrefix(string(out), c.want) {
				t.Errorf("check-modules.sh printed\n%s\nwant it to start with %q", out, c.want)
			}
		})
	}
}
