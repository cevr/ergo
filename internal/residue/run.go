package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// TB is what a rule reports through: a pin's *testing.T, or the T of one
// rule in a Run.
type TB interface {
	Helper()
	Error(args ...any)
	Errorf(format string, args ...any)
	Fatal(args ...any)
	Fatalf(format string, args ...any)
	Log(args ...any)
	Logf(format string, args ...any)
}

// Rule is one rule of the tree: its name, as a report and a docs citation
// name it, its check, and its inputs: globs over the tree's paths (cache.go,
// globMatch) that name every file it reads. A rule whose inputs are nil
// reads nothing a glob can name (git's own state) and runs every time.
// Named, when set, adds the files the inputs name inside them (the
// files a ledger's rows name), as paths from the root.
type Rule struct {
	Name   string
	Check  func(TB)
	Inputs []string
	Named  func(root string) []string
}

// Dir is this package's folder in the repository: the rules read their
// lists (testdata/…) relative to it, and the repository at "../..".
const Dir = "internal/residue"

// StoreDir is the folder of Ergo's one store that keeps the runs' answers,
// one file per repository (internal/store's kind "residue answers").
const StoreDir = "residue"

// Options are a Run's: Store is the file that keeps its answers ("" keeps
// none); Fix lets the rules rewrite what a tool can fix; Law runs the
// rules one at a time and reports each read of a file its rule's inputs do
// not name.
type Options struct {
	Store string
	Fix   bool
	Law   bool
}

// Result is a Run's: the rules that found something, the bytes the store
// grew by, and under Options.Law the reads no input names.
type Result struct {
	Failed int
	Wrote  int64
	Faults []string
}

// Run runs every rule over the repository at root and writes each finding
// to w as "RULE: text", in rule order. A rule fixes in place what a tool
// can fix (a stale allow row, a missing list row, a derived list) when
// opt.Fix, and reports only what a person must decide.
//
// A rule is answered from the store while the executable and the bytes of
// every file its inputs name are those of its kept answer; a rule over
// every Go file keeps its work per file too, so an edit reruns the rules
// whose inputs it touches and reads only the files it changed. A run that
// fixed a file keeps no rule's answer, since the tree it read is gone.
func Run(root string, w io.Writer, opt Options) (Result, error) {
	if err := os.Chdir(filepath.Join(root, Dir)); err != nil {
		return Result{}, err
	}
	listing, err := treeListing(root)
	if err != nil {
		return Result{}, err
	}
	tool := ""
	if exe, err := os.Executable(); err == nil {
		if image, err := os.ReadFile(exe); err == nil {
			sum := sha256.Sum256(image)
			tool = hex.EncodeToString(sum[:])
		}
	}
	memoStart(root, opt.Store, tool, listing)
	defer func() { memoState.on = false }()
	fixing = opt.Fix
	fixed.Store(0)
	recording.on, recording.faults, recording.frame = opt.Law, nil, nil
	defer func() { recording.on = false }()
	results := make([]*T, len(Rules))
	kept := make([]string, len(Rules))
	keptInputs := make([][]string, len(Rules))
	var wg sync.WaitGroup
	for i, r := range Rules {
		t := &T{name: r.Name}
		results[i] = t
		var inputs []string
		if r.Inputs != nil {
			inputs = inputsOf(r.Inputs)
			if r.Named != nil {
				inputs = sortedCopy(append(slices.Clone(inputs), r.Named(root)...))
			}
			key := memoKey("rule\x00"+r.Name, inputs)
			if data, ok := memoGet(key); ok && json.Unmarshal(data, t) == nil {
				continue
			}
			kept[i], keptInputs[i] = key, inputs
		}
		run := func() {
			defer wg.Done()
			if r.Inputs == nil {
				r.Check(t)
				return
			}
			recordWork(r.Name, inputs, r.Inputs, func() { r.Check(t) })
		}
		wg.Add(1)
		if opt.Law {
			run() // one rule at a time: the record has one reader
			continue
		}
		go run()
	}
	wg.Wait()
	res := Result{Faults: recording.faults}
	for i, t := range results {
		for _, line := range t.Lines {
			fmt.Fprintf(w, "%s: %s\n", t.name, line)
		}
		if t.Failed {
			res.Failed++
		}
		if kept[i] != "" && fixed.Load() == 0 {
			if data, err := json.Marshal(t); err == nil {
				memoPut(kept[i], "rule\x00"+Rules[i].Name, keptInputs[i], data)
			}
		}
	}
	res.Wrote = memoFinish()
	return res, nil
}

// treeListing is every path git lists under root, tracked (but deleted in
// the working tree) or untracked and not ignored, sorted.
func treeListing(root string) ([]string, error) {
	var names []string
	gone := map[string]bool{}
	for _, args := range [][]string{{"ls-files", "-z", "-d"}, {"ls-files", "-z"}, {"ls-files", "-z", "-o", "--exclude-standard"}} {
		ls := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
		ls.Dir = root
		out, err := ls.Output()
		if err != nil {
			return nil, fmt.Errorf("git %s: %v", strings.Join(args, " "), err)
		}
		for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
			switch {
			case name == "":
			case args[len(args)-1] == "-d":
				gone[name] = true
			case !gone[name]:
				names = append(names, name)
			}
		}
	}
	return sortedCopy(names), nil
}

// fixing is set by Run's Options.Fix: a rule then rewrites what it can fix
// instead of reporting it. A pin runs the rules' functions with it unset.
var fixing bool

// fixed counts the files a run rewrote.
var fixed atomic.Int64

// writeChanged writes text to path unless the file holds it already, so a
// run that fixes nothing changes no file. Only a run that fixes writes: in
// a check it is an error, so a check never changes the tree.
func writeChanged(path, text string) error {
	if old, err := os.ReadFile(path); err == nil && string(old) == text {
		return nil
	}
	if !fixing {
		return fmt.Errorf("%s: a check writes no file; run go run ./scripts/residue -fix", path)
	}
	fixed.Add(1)
	forget(path)
	return os.WriteFile(path, []byte(text), 0o644)
}

// dropRows removes each of rows, a whole line of the list file (relative
// to this package), when the run fixes; otherwise it reports each by
// why. A stale row is a tool's fix, not a person's decision (owner q393).
func dropRows(t TB, file string, rows []string, why func(row string) string) {
	t.Helper()
	if len(rows) == 0 {
		return
	}
	if !fixing {
		for _, row := range rows {
			t.Error(why(row))
		}
		return
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	drop := map[string]bool{}
	for _, row := range rows {
		drop[row] = true
	}
	var kept []string
	for _, line := range strings.SplitAfter(string(data), "\n") {
		if !drop[strings.TrimSuffix(line, "\n")] {
			kept = append(kept, line)
		}
	}
	if err := writeChanged(file, strings.Join(kept, "")); err != nil {
		t.Fatal(err)
	}
}

// T is one rule's report in a Run.
type T struct {
	name   string
	mu     sync.Mutex
	Lines  []string
	Failed bool
}

func (t *T) Helper() {}

func (t *T) add(fail bool, s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Lines = append(t.Lines, strings.TrimSuffix(s, "\n"))
	t.Failed = t.Failed || fail
}

func (t *T) Error(args ...any)                 { t.add(true, fmt.Sprintln(args...)) }
func (t *T) Errorf(format string, args ...any) { t.add(true, fmt.Sprintf(format, args...)) }
func (t *T) Fatal(args ...any)                 { t.add(true, fmt.Sprintln(args...)); runtime.Goexit() }
func (t *T) Fatalf(format string, args ...any) {
	t.add(true, fmt.Sprintf(format, args...))
	runtime.Goexit()
}

// Log and Logf keep a rule's notes out of the report: a run prints only
// findings.
func (t *T) Log(args ...any)                 {}
func (t *T) Logf(format string, args ...any) {}
