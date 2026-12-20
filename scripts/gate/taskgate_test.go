package main

import (
	"fmt"
	"os"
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
