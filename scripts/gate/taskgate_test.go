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
	"adventure":       "test: FAIL law BarredIsTheKey (case 6 of 100, seed 1, size 1: codes = []int{-84573799366023061}, way = 32767): defec",
	"bookmarks":       "test: FAIL bookmarks/disk (exit 2)",
	"catalog":         "test: FAIL law catalog.Feed.ReadsBack for Feed (c=Catalog{Shop: \"\", Products: [Product{Sku: Attribute{Value: \"",
	"cborpack":        "test: FAIL cborpack/cmd/cborpack (exit 2)",
	"cells":           "test: FAIL github.com/cevr/ergo/examples/cells/scenes (exit 2)",
	"chat":            "test: FAIL chat/memory (exit 2)",
	"counter-gui":     "test: FAIL github.com/cevr/ergo/examples/countergui/counter (exit 2)",
	"cron":            "test: ERROR (1 of 2 packages failed, 0 of 0 tests)",
	"dash-gui":        "test: FAIL law RingKeepsLastN (case 1 of 100, seed 1, size 0: cap = 0, xs = []int{}; shrunk from: cap = 8, xs = []in",
	"deploys":         "test: FAIL TheLifecycleTable: defect: match failed: no matching case at machines.ergo:245:2 (evaluated)",
	"download":        "test: FAIL download/domain (exit 2)",
	"draw-gui":        "test: FAIL law MoveThenMoveBackRestores (case 27 of 100, seed 1, size 6: shapes = []Shape{Stroke{Points: []Point{}},",
	"editor-gui":      "test: FAIL github.com/cevr/ergo/examples/editorgui/files (exit 2)",
	"events":          "test: FAIL law ParseModesAndStreamingTalliesAgree (case 1 of 100, seed 1, size 0: count = 27, bad = \"\"): defect: uns",
	"fetchpool":       "test: FAIL fetchpool/memory (exit 2)",
	"fieldnotes":      "test: FAIL fieldnotes/cmd/fieldnotes (exit 2)",
	"task-board":      "test: FAIL law ACutFileIsNamed (case 1 of 100, seed 1, size 0: n = 9, cut = -1088613060111352482): defect: runtime e",
	"echo-chat":       "test: FAIL law SendOnlyWhenOnline (case 1 of 100, seed 1, size 0: k = -132393, i = -3699288877967788611, g = -369928",
	"counter-list":    "test: FAIL counterlist/counter (exit 2)",
	"runtime-faults":  "test: FAIL runtimefaults/crash (exit 2)",
	"domain-search":   "test: FAIL law PendingNeverEvicted (case 1 of 100, seed 1, size 0: others = 7517847070308985228, cap = -2): defect: ",
	"scoped-engine":   "test: FAIL scopedengine/script (exit 2)",
	"canvas-scenes":   "test: FAIL canvasscenes/flow (exit 2)",
	"signup-form":     "test: FAIL law SubmitOnlyWhenAllValid (case 1 of 100, seed 1, size 0: n = 2147483647, name = \"A",
	"gallery":         "test: FAIL law LogKeepsTheLastTwenty (case 1 of 100, seed 1, size 0: n = -841935): law refuted at site.ergo:139:2: t",
	"address-routes":  "test: FAIL addressroutes/script (exit 2)",
	"stopwatch":       "test: FAIL law FormatReadsBack (case 3 of 100, seed 1, size 0: ms = 9223372036860; shrunk from: ms = -63094155226631",
	"query-table":     "test: FAIL law ActiveStaysInTheList (case 37 of 100, seed 1, size 9: size = -2, ops = []int{-590640, 2147483647, -36",
	"transfers":       "test: FAIL law CancelledNeverBecomesDone (case 1 of 100, seed 1, size 0: mb = 5, s = Arrived): defect: match failed:",
	"weather":         "test: FAIL law ReadyShowsLatestAsk (case 6 of 100, seed 1, size 1: moves = []int{-561001}, words = []int{}): defect:",
	"permit-wizard":   "test: FAIL law CodesIgnoreCaseAndSpace (case 2 of 100, seed 1, size 0: a = Winter, pad = -1, lower = true): defect: ",
	"fluid-gallery":   "test: FAIL fluidgallery/gallery (exit 2)",
	"gent":            "test: FAIL law JournalIgnoresElapsedTime (case 1 of 100, seed 1, size 0: ms = 8721439468271510822): defect: runtime ",
	"jobq":            "test: FAIL (1 of 4 tests)",
	"jobs":            "test: ERROR (1 of 5 packages failed, 0 of 10 tests)",
	"jsonparse":       "test: FAIL jsonparse/app (exit 2)",
	"jsonv":           "test: FAIL law CompactRoundTrips (case 10 of 100, seed 1, size 2: t = TreeNull): defect: match failed: no matching c",
	"kmeans":          "test: FAIL UpdateRoundsHalfUp: assert failed at assign.ergo:78:2: next[0][0] == 1: left 0, right 1 (evaluated)",
	"kvstore":         "test: FAIL law ACopySharesTheEntries (case 1 of 100, seed 1, size 0: key = \" a\\U000842dd\", value = \"a\"): defect: run",
	"lease-sync":      "test: FAIL law WindowIsTheListsWindow (case 1 of 100, seed 1, size 0: ops = []int{}): law refuted at window.ergo:89:",
	"logstat":         "test: FAIL law FormatParses (case 1 of 100, seed 1, size 0: r = Request{Addr: \"b\", At: time.Time, Method: \" zZ",
	"lookup":          "test: FAIL law AddressMapsResolvedNotFoundAndExpiredOnVirtualClock (hostPick=0, slow=true, hit=false): the law is fa",
	"lru":             "test: FAIL EvictsInRecencyOrder: assert failed at tests.ergo:23:2: c.Get(\"a\") == option.Some{1}: left option.None, r",
	"lzpack":          "test: FAIL lzpack/mapped (exit 2)",
	"mdhtml":          "test: FAIL mdhtml/markdown (exit 2)",
	"metrics":         "test: FAIL law BreachesAreAccounted (case 1 of 100, seed 1, size 0: seed = -8, l = -8, w = 0): defect: match failed:",
	"pipeline":        "test: FAIL pipeline/deploy (exit 2)",
	"raytrace":        "test: FAIL law TreeHitEqualsBruteForce (case 56 of 100, seed 1, size 14: xs = []int{0, 0, 0, 0, 0, 0, 0, 0, 0, 0}, y",
	"regex":           "test: fatal error: stack overflow",
	"respd":           "test: FAIL respd/memory (exit 2)",
	"routecli":        "test: FAIL law ParseAndDescribePreserveOptionalAndRepeatedFlags (case 1 of 100, seed 1, size 0: rawName = \"\", rawNot",
	"router":          "test: FAIL router/memory (exit 2)",
	"stars-gui":       "test: FAIL github.com/cevr/ergo/examples/starsgui/files (exit 2)",
	"sudoku":          "test: FAIL sudoku/naive (exit 2)",
	"tidewalk-replay": "test: FAIL GreedyDrowns: defect: match failed: no matching case at machines.ergo:245:2 (evaluated)",
	"timetable":       "test: FAIL law NeverGoesBack (case 15 of 100, seed 1, size 3: s = 5596477409098890375, legs = []int64{6, -251795, -4",
	"todo-gui":        "test: FAIL github.com/cevr/ergo/examples/todogui/view (exit 2)",
	"toktree":         "verify cases: FAIL sample: stdout differs; stderr differs; status differs: got 1, want 0",
	"tomlparse":       "test: FAIL tomlparse/app (exit 2)",
	"triage":          "test: ERROR (1 of 2 packages failed, 0 of 0 tests)",
	"tui":             "test: FAIL tui/cmd/tui (exit 2)",
	"twig":            "test: FAIL twig/script (exit 2)",
	"vt":              "test: FAIL vt/width (exit 2)",
	"work":            "verify cases: ergo build: native route refused: work/cmd/work.main: fails: wired[GcFailed] with no call that recorded its ro",
	"stackvm":         "test: FAIL TrapsAreTyped: assert failed at tests.ergo:16:2: whyOf([]Instr{Add}) == option.Some[Cause]{Underflow}: le",
	"tally-board":     "test: FAIL law AddItemCapsAtMaxItemsAndAllocatesUniqueIDs (case 1 of 100, seed 1, size 0: extra = 210): defect: matc",
	"objstore":        "verify cases: ergo build: native route refused: objstore/cmd/objstore.main: tasks: a task failing with 3 types (the single-t",
	"qualify":         "test: FAIL qualify/providers (exit 2)",
	"board":           "test: ergo test: board/cmd/board: refused: law storeLifecycle.StoreIsClosedOnBothPaths for liveStoreLifecycle: the e",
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
