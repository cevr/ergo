package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cevr/ergo/internal/schemata"
	"github.com/cevr/ergo/scripts/mutants/anchor"
)

// Builds counts the suite builds of a run (the count guard of
// TestSchemataVerdictMatchesIsolated): Rows those of mutated copies, one
// per row and suite on the isolated path, and Tree those of the schemata
// tree, one per suite for every row it folds.
type Builds struct {
	Rows atomic.Int64
	Tree atomic.Int64
}

// schemaTree is the run's schemata tree (mutant schemata): one copy of
// the checkout holding every foldable Go row behind schemata's switch,
// its suites built once. A row it does not hold, or one it cannot judge
// beyond doubt, takes the isolated path (judgeNamed) with the reason.
type schemaTree struct {
	w        *worker
	ids      map[string]int
	isolated map[string]string
	base     map[string]*schemaBase
	traces   atomic.Int64
	// tests are the named tests of every folded row, each run on the
	// tree once with no mutant; kills is what each did on each row
	// (killsets.go).
	tests []string
	// spec is the spec of the .ergo rows the ergo builds of its runs fold
	// (schemata.SpecEnv), or "".
	spec  string
	kills killSets
}

// schemaBase is a named test's run on the schemata tree with no mutant
// enabled: whether it passed, and the sites it reached.
type schemaBase struct {
	ok     bool
	detail string
	hits   map[int]bool
}

// schemaEligible says why the row m cannot fold, or "": it edits a Go
// file that is no test or an .ergo file (which the ergo builds its tests
// run fold, schemata.SpecEnv), regenerates nothing, and every test it
// names is a known, green test of a Go suite.
func (e *engine) schemaEligible(m *Mutant) string {
	switch {
	case !strings.HasSuffix(m.File, ".go") && !strings.HasSuffix(m.File, ".ergo"):
		return "the edit is in " + filepath.Ext(m.File) + " source, which no fold switches"
	case strings.HasSuffix(m.File, "_test.go"):
		return "the edit is in a test file"
	case m.Regenerate != nil:
		return "the row regenerates files"
	}
	named := e.namedKnown(m)
	if len(named) == 0 {
		return "the row names no known test"
	}
	for _, id := range named {
		suite, _ := splitID(id)
		if s := e.suite(suite); s == nil || s.Package == "" {
			return "its test " + id + " is no Go test"
		}
	}
	if len(e.red(named)) > 0 {
		return "a test it names fails on the unmutated tree"
	}
	return ""
}

func (e *engine) namedKnown(m *Mutant) []string {
	var named []string
	for _, id := range killerIDs(m) {
		if suite, _ := splitID(id); e.info(id) != nil || e.suite(suite) != nil {
			named = append(named, id)
		}
	}
	return named
}

// prepareSchemata folds the pending rows that can fold into one tree,
// builds the suites they name there once and runs each named test on it
// with no mutant enabled, recording the sites the test reaches. Any
// failure leaves the rows to the isolated path, with the reason.
func (e *engine) prepareSchemata(ctx context.Context, items []item, pending []int, jr *journal) error {
	if !e.cfg.Schemata || e.cfg.All || e.compileOnly {
		return nil
	}
	tree := &schemaTree{ids: map[string]int{}, isolated: map[string]string{}, base: map[string]*schemaBase{}}
	e.schema = tree
	originals := map[string][]byte{}
	var variants []schemata.Variant
	var spec schemata.Spec
	names := map[int]string{}
	for _, i := range pending {
		m := items[i].m
		if why := e.schemaEligible(m); why != "" {
			tree.isolated[m.Name] = why
			continue
		}
		if _, ok := originals[m.File]; !ok {
			data, err := os.ReadFile(filepath.Join(e.cfg.Root, filepath.FromSlash(m.File)))
			if err != nil {
				tree.isolated[m.Name] = err.Error()
				continue
			}
			originals[m.File] = data
		}
		mutated, err := anchor.Apply(m.File, originals[m.File], m.Decl, m.From, m.To)
		if err != nil {
			tree.isolated[m.Name] = "the edit does not apply: " + err.Error()
			continue
		}
		id := len(variants) + len(spec.Variants) + 1
		names[id] = m.Name
		if strings.HasSuffix(m.File, ".ergo") {
			spec.Variants = append(spec.Variants, schemata.SpecVariant{ID: id, Name: m.Name, Source: string(mutated), File: m.File})
			continue
		}
		variants = append(variants, schemata.Variant{ID: id, Name: m.Name, Files: []schemata.File{{Path: m.File, Data: mutated}}})
	}
	if len(variants) == 0 && len(spec.Variants) == 0 {
		return nil
	}
	var base []schemata.File
	for p, data := range originals {
		if strings.HasSuffix(p, ".go") {
			base = append(base, schemata.File{Path: p, Data: data})
		}
	}
	dir := filepath.Join(e.cfg.Work, "schemata")
	w := &worker{e: e, root: filepath.Join(dir, "src"), bin: filepath.Join(dir, "bin"), touched: map[string]bool{}}
	if err := e.copyTree(w.root); err != nil {
		return err
	}
	if err := os.MkdirAll(w.bin, 0o755); err != nil {
		return err
	}
	tree.w = w
	held := map[int]bool{}
	if len(variants) > 0 {
		folded, err := e.foldCompiled(ctx, w, base, variants, names, tree)
		if err != nil {
			return err
		}
		for id := range folded.Folded {
			held[id] = true
		}
	}
	if len(spec.Variants) > 0 {
		if err := tree.writeSpec(dir, spec); err != nil {
			return err
		}
		for _, v := range spec.Variants {
			held[v.ID] = true
		}
	}
	if len(held) == 0 {
		return nil
	}
	var suites []string
	var tests []string
	for id := range held {
		for _, t := range e.namedKnown(items[e.itemOf(items, names[id])].m) {
			suite, _ := splitID(t)
			if !slices.Contains(suites, suite) {
				suites = append(suites, suite)
			}
			if !slices.Contains(tests, t) {
				tests = append(tests, t)
			}
		}
		tree.ids[names[id]] = id
	}
	slices.Sort(suites)
	slices.Sort(tests)
	tree.tests = tests
	e.logf("schemata: %d rows folded into one tree (%d isolated), %d suites to build once", len(held), len(tree.isolated), len(suites))
	built := map[string]bool{}
	for _, suite := range suites {
		if detail := w.buildWith(ctx, "schemata", e.suite(suite), built, e.cfg.CoverDeadline); detail != "" {
			for id := range held {
				tree.isolated[names[id]] = "the schemata tree does not build " + suite + ": " + firstCompileError(detail)
			}
			tree.ids = map[string]int{}
			e.logf("schemata: the tree does not build %s: every folded row takes the isolated path\n%s", suite, lastLines(detail, 12))
			return ctx.Err()
		}
		if e.cfg.Builds != nil {
			e.cfg.Builds.Tree.Add(1)
		}
	}
	for _, id := range tests {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		suite, name := splitID(id)
		s := e.suite(suite)
		// A test with no time yet (none journaled) runs under the coverage
		// deadline, as on the unmutated tree, and its time is its baseline.
		timed := e.info(id) != nil
		deadline := e.cfg.CoverDeadline
		if timed {
			deadline = e.schemaDeadline(id)
		}
		o, hits := tree.run(ctx, s, name, "", deadline)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		b := &schemaBase{ok: o.reason == "" && o.started, hits: hits}
		if !b.ok {
			b.detail = "fails on the schemata tree with no mutant enabled (" + orElse(o.reason, "not started") + ")"
		} else if !timed {
			t := &covTest{ID: id, Seconds: o.seconds}
			e.base[id] = t
			if err := jr.add(journalEntry{Baseline: t, Tree: true}); err != nil {
				return err
			}
		}
		tree.base[id] = b
		e.logf("schemata: baseline %s ok=%v, reaches %d sites, %.1f s", id, b.ok, len(hits), o.seconds)
	}
	tree.readNotes(spec, names)
	return nil
}

// writeSpec writes the spec of the .ergo rows, each at its file in the
// tree's copy, named by its digest so that no build replays another
// spec's answer, and makes every run of the tree name it.
func (t *schemaTree) writeSpec(dir string, spec schemata.Spec) error {
	for i := range spec.Variants {
		spec.Variants[i].File = filepath.Join(t.w.root, filepath.FromSlash(spec.Variants[i].File))
	}
	data, err := json.Marshal(spec)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	t.spec = filepath.Join(dir, "spec-"+hex.EncodeToString(sum[:8])+".json")
	return os.WriteFile(t.spec, data, 0o644)
}

// readNotes takes from the notes the tree's builds wrote the .ergo rows
// none of them folded, with why, onto the isolated path: no run of the
// tree reaches such a row's site.
func (t *schemaTree) readNotes(spec schemata.Spec, names map[int]string) {
	if t.spec == "" {
		return
	}
	folded := map[int]bool{}
	why := map[int]string{}
	entries, _ := os.ReadDir(schemata.NotesDir(t.spec))
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join(schemata.NotesDir(t.spec), entry.Name()))
		if err != nil {
			continue
		}
		var note schemata.Note
		if json.Unmarshal(data, &note) != nil {
			continue
		}
		for _, id := range note.Folded {
			folded[id] = true
		}
		for id, w := range note.Isolated {
			why[id] = note.Program + ": " + w
		}
	}
	for _, v := range spec.Variants {
		if folded[v.ID] {
			continue
		}
		t.isolated[names[v.ID]] = orElse(why[v.ID], "no ergo build its tests ran on the schemata tree reads its file")
		delete(t.ids, names[v.ID])
	}
}

func orElse(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (e *engine) itemOf(items []item, name string) int {
	for i, it := range items {
		if it.m.Name == name {
			return i
		}
	}
	return -1
}

func (e *engine) schemaDeadline(id string) time.Duration {
	return max(e.testFloor(), time.Duration(deadlineFactor*e.info(id).Seconds*float64(time.Second)))
}

// run runs one test of the tree with the mutant named enabled ("" none),
// and the sites the run reached by the trace.
func (t *schemaTree) run(ctx context.Context, s *Suite, test, mutant string, deadline time.Duration) (outcome, map[int]bool) {
	e := t.w.e
	trace := filepath.Join(t.w.bin, "trace-"+strconv.FormatInt(t.traces.Add(1), 10))
	argv, cwd, env := e.argv(s, t.w.root, t.w.bin, test, deadline)
	if mutant != "" {
		argv, cwd, env = e.rowArgv(s, t.w.root, t.w.bin, test, deadline)
	}
	env = append(env, schemata.TraceEnv+"="+trace)
	if t.spec != "" {
		env = append(env, schemata.SpecEnv+"="+t.spec)
	}
	if mutant != "" {
		env = append(env, MutantVariable+"="+mutant)
	}
	o := e.execStarted(ctx, cwd, argv, e.env(env...), deadline, startLine(s, test))
	hits := map[int]bool{}
	if data, err := os.ReadFile(trace); err == nil {
		for _, line := range strings.Fields(string(data)) {
			if n, err := strconv.Atoi(line); err == nil {
				hits[n] = true
			}
		}
	}
	_ = os.Remove(trace)
	return o, hits
}

// judgeSchemata is phase A for a row the tree holds: its source checks on
// the worker's copy, then its named tests that reach its site, on the
// tree, in order until the first kill. It reports a kill only of a test
// that failed and reached the mutant's site; ok is false (the row takes
// the isolated path) for every other end: no kill, a timeout, a test that
// did not start, a red test on the tree, or a row the tree does not hold.
func (e *engine) judgeSchemata(ctx context.Context, w *worker, m *Mutant) (r Result, ok bool) {
	t := e.schema
	if t == nil {
		return r, false
	}
	id, held := t.ids[m.Name]
	if !held {
		if why := t.isolated[m.Name]; why != "" {
			e.logf("%s: isolated: %s", m.Name, why)
		}
		return r, false
	}
	start := time.Now()
	r.Name = m.Name
	defer func() { r.Seconds += time.Since(start).Seconds() }()
	target, found := w.locate(m, &r)
	if !found {
		return r, false
	}
	named := e.namedKnown(m)
	r.Covering = len(named)
	restore, detail := w.applyChecked(ctx, m, target.path, target.original)
	if restore != nil {
		restore()
	}
	if detail != "" {
		e.logf("%s: isolated: the mutated file does not pass its checks", m.Name)
		return Result{}, false
	}
	r.checked = true
	order := slices.Clone(named)
	if e.cfg.KillSets {
		for _, tid := range t.tests {
			if !slices.Contains(order, tid) {
				order = append(order, tid)
			}
		}
	}
	outcomes := map[string]string{}
	for _, tid := range order {
		isNamed := slices.Contains(named, tid)
		b := t.base[tid]
		if b == nil || !b.ok {
			if isNamed && r.Killer == "" {
				e.logf("%s: isolated: %s %s", m.Name, tid, orElse(b.detailOf(), "has no run on the schemata tree"))
				t.unjudged(m.Name, tid+" "+orElse(b.detailOf(), "has no run on the schemata tree"))
				return Result{}, false
			}
			outcomes[tid] = killDoubt
			continue
		}
		if !b.hits[id] {
			continue
		}
		suite, name := splitID(tid)
		e.logf("%s: run %s on the schemata tree", m.Name, tid)
		o, hits := t.run(ctx, e.suite(suite), name, m.Name, e.schemaDeadline(tid))
		if ctx.Err() != nil {
			r.Status, r.Detail = "", "interrupted"
			return r, true
		}
		doubt := ""
		switch {
		case o.timeout || !o.started:
			doubt = tid + " did not end as a test on the schemata tree"
		case o.reason == "":
			outcomes[tid] = killPassed
			if isNamed && r.Killer == "" {
				r.Ran = append(r.Ran, tid)
			}
		case !hits[id]:
			doubt = tid + " failed on the schemata tree without reaching the site"
		default:
			outcomes[tid] = killKilled
			if isNamed && r.Killer == "" {
				r.Ran = append(r.Ran, tid)
				r.Status, r.Killer, r.Killers, r.Reason = Killed, tid, []string{tid}, o.reason
				r.Detail = lastLines(o.tail, 30)
				if !e.cfg.KillSets {
					return r, true
				}
			}
		}
		if doubt != "" {
			if isNamed && r.Killer == "" {
				e.logf("%s: isolated: %s", m.Name, doubt)
				t.unjudged(m.Name, doubt)
				return Result{}, false
			}
			outcomes[tid] = killDoubt
		}
	}
	t.record(m.Name, outcomes)
	if r.Killer != "" {
		return r, true
	}
	e.logf("%s: isolated: no test killed it on the schemata tree; the isolated path confirms the verdict", m.Name)
	return Result{}, false
}

func (b *schemaBase) detailOf() string {
	if b == nil {
		return ""
	}
	return b.detail
}
