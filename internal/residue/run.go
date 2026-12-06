package residue

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cevr/ergo/internal/residue/source"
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
// files a ledger's rows name), as paths from the root; NamedReads is the
// globs of the files Named reads to choose them. Named runs on every run
// that lists the tree, so those files are not the key, but the work kept
// on them is the rule's (the law allows it).
type Rule struct {
	Name       string
	Check      func(TB)
	Inputs     []string
	Named      func(root string) []string
	NamedReads []string
}

// Dir is this package's folder in the repository: the rules read their
// lists (testdata/…) relative to it, and the repository at "../..".
const Dir = "internal/residue"

// StoreDir is the folder of Ergo's one store that keeps the runs' answers,
// one file per repository (internal/store's kind "residue answers").
const StoreDir = "residue"

// Options are a Run's: Store is the file that keeps its answers ("" keeps
// none); Fix lets the rules rewrite what a tool can fix; Law reports
// each read of a file its rule's inputs do not name.
type Options struct {
	Store string
	Fix   bool
	Law   bool
}

// Result is a Run's: the rules that found something, the bytes the store
// grew by, and under Options.Law the reads no input names.
type Result struct {
	Failed   int
	Wrote    int64
	Faults   []string
	Ran      []string // the rules that ran, not answered from the store, with their time
	Findings []Finding
}

// Finding is one line a rule reported.
type Finding struct{ Rule, Text string }

// Run runs every rule over the repository at root and writes each finding
// to w as "RULE: text", in rule order. A rule fixes in place what a tool
// can fix (a stale allow row, a missing list row, a derived list) when
// opt.Fix, and reports only what a person must decide.
//
// A rule is answered from the store while its code (codekey.go) and the bytes of
// every file its inputs name are those of its kept answer; a rule over
// every Go file keeps its work per file too, so an edit reruns the rules
// whose inputs it touches and reads only the files it changed. A run that
// fixed a file keeps no rule's answer, since the tree it read is gone.
func Run(root string, w io.Writer, opt Options) (Result, error) {
	if err := os.Chdir(filepath.Join(root, Dir)); err != nil {
		return Result{}, err
	}
	// A run makes much short-lived garbage: collect less often.
	defer debug.SetGCPercent(debug.SetGCPercent(400))
	runAnswers.Clear()
	if err := memoStart(root, opt.Store); err != nil {
		return Result{}, err
	}
	defer func() { memoState.on = false }()
	fixing = opt.Fix
	fixed.Store(0)
	recording.on, recording.faults, recording.frames = opt.Law, nil, map[uint64]*recordFrame{}
	defer func() { recording.on = false }()
	results := make([]*T, len(Rules))
	kept := make([]string, len(Rules))
	roots := make([][]string, len(Rules))
	ran, took := make([]bool, len(Rules)), make([]time.Duration, len(Rules))
	var wg sync.WaitGroup
	// A tree the last whole run saw answers each rule by its kept key.
	unchanged := memoUnchanged()
	listed := false
	list := func() error {
		if listed {
			return nil
		}
		listed = true
		// The watch first: a path made while git lists changes it after.
		watch, err := treeWatch(root)
		if err != nil {
			return err
		}
		listing, err := treeListing(root)
		if err != nil {
			return err
		}
		memoState.listing, memoState.fresh = dropGone(root, listing)
		memoState.watch = watch
		return nil
	}
	if !unchanged {
		if err := list(); err != nil {
			return Result{}, err
		}
	}
	ruleKeys := map[string]string{}
	for i, r := range Rules {
		t := &T{name: r.Name}
		results[i] = t
		var inputs []string
		roots[i] = []string{checkRoot(r.Check)}
		if key := memoState.kept.RuleKeys[r.Name]; unchanged && key != "" {
			if answered(opt, key, t) {
				ruleKeys[r.Name] = key
				continue
			}
		}
		if r.Inputs != nil {
			if err := list(); err != nil {
				return Result{}, err
			}
			inputs = inputsOf(r.Inputs)
			if r.Named != nil {
				inputs = sortedCopy(append(slices.Clone(inputs), r.Named(root)...))
			}
			key := memoKey("rule\x00"+r.Name, roots[i], inputs)
			ruleKeys[r.Name] = key
			if answered(opt, key, t) {
				continue
			}
			kept[i] = key
		}
		ran[i] = true
		run := func() {
			defer wg.Done()
			if opt.Law {
				// The record knows a rule's reads by its thread (reader).
				runtime.LockOSThread()
				defer runtime.UnlockOSThread()
			}
			start := time.Now()
			defer func() { took[i] = time.Since(start) }()
			if r.Inputs == nil {
				r.Check(t)
				return
			}
			recordWork(r.Name, inputs, append(slices.Clone(r.Inputs), r.NamedReads...), func() { r.Check(t) })
		}
		wg.Add(1)
		go run()
	}
	wg.Wait()
	res := Result{Faults: recording.faults}
	for i, r := range Rules {
		if ran[i] {
			res.Ran = append(res.Ran, fmt.Sprintf("%s %.2fs", r.Name, took[i].Seconds()))
		}
	}
	for i, t := range results {
		for _, line := range t.Lines {
			fmt.Fprintf(w, "%s: %s\n", t.name, line)
			res.Findings = append(res.Findings, Finding{Rule: t.name, Text: line})
		}
		if t.Failed {
			res.Failed++
		}
		if kept[i] != "" && fixed.Load() == 0 {
			if data, err := json.Marshal(t); err == nil {
				memoPut(-1, kept[i], "rule\x00"+Rules[i].Name, data)
			}
		}
	}
	if fixed.Load() > 0 {
		ruleKeys = nil
	} else if listed {
		memoState.dirty = true // the kept keys are of another tree
	}
	res.Wrote = memoFinish(ruleKeys)
	return res, nil
}

// answered reports whether the kept answer of key answers this run: it
// unmarshals into t and, when the answer stands, leaves t holding it. A
// kept GREEN answer always stands (a rule that found nothing has nothing
// to fix). Under -fix a kept FAILURE does not: a fixing run reaches the
// rule and makes the fix the check could not, instead of replaying the
// failure and calling its fix a person's (owner q393). t is reset before
// the rule runs so the kept lines are not printed a second time.
func answered(opt Options, key string, t *T) bool {
	data, ok := memoGet(-1, key)
	if !ok || json.Unmarshal(data, t) != nil {
		return false
	}
	if !(opt.Fix && t.Failed) {
		return true
	}
	*t = T{name: t.name}
	return false
}

// treeListing is every path git lists under root, tracked (but deleted in
// the working tree) or untracked and not ignored, sorted.
func treeListing(root string) ([]string, error) {
	// One git run, tracked and untracked; a tracked path deleted in the
	// working tree is still listed: listed drops it.
	ls := exec.Command("git", "--no-optional-locks", "ls-files", "-z", "-c", "-o", "--exclude-standard")
	ls.Dir = root
	out, err := ls.Output()
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %v", err)
	}
	var names []string
	for name := range strings.SplitSeq(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if name != "" {
			names = append(names, name)
		}
	}
	return sortedCopy(names), nil
}

// dropGone takes out of the listing each path with no file (a tracked
// file deleted in the working tree), and answers each one's stat.
func dropGone(root string, listing []string) ([]string, map[string]statKey) {
	gone := make([]bool, len(listing))
	keys := make([]statKey, len(listing))
	source.StatAll(root, listing, func(i int, st statKey, err error) {
		keys[i] = st
		if err != nil {
			if _, lerr := os.Lstat(filepath.Join(root, listing[i])); lerr != nil {
				gone[i] = true
			}
		}
	})
	out := listing[:0:0]
	stats := make(map[string]statKey, len(listing))
	for i, p := range listing {
		if !gone[i] {
			out = append(out, p)
			if keys[i] != (statKey{}) {
				stats[p] = keys[i]
			}
		}
	}
	return out, stats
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
