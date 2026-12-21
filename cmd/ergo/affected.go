package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0/lawcache"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0front"
)

// Affected by default (AFFECTED-BY-DEFAULT; docs/testing.md, "What ergo
// test runs"). A plain `ergo test PATH` runs only the obligations, test
// blocks and law runs, that the change since their last proof can reach:
// each obligation whose proof key (stage0front.ProofKey over proofInput)
// holds a proof in the shared verdict store prints the proof's line,
// marked with the proof and its input digest, and does not run; the
// others run, by the check-time evaluator or the test binary, and each
// that passes is kept as a proof. A package whose every obligation is
// proved is neither built nor run. Each run says on stderr what it
// skipped and why each other obligation runs (--json: one JSON line of the
// plan on stdout). --fresh, the one flag, reads no store, runs everything
// and keeps the proofs.
//
// The reach of a proof (lower.ProofReach) is every declaration whose edit
// can change the verdict, in any package the module checks, and the
// surface (proofSurface) every other file the program reads: the module's
// own files and every file of a local package's folder that is not an
// .ergo source. The compiler, std and the toolchain are the store's and
// the key's (the store is per compiler identity). An obligation whose
// verdict reads what no key holds runs every time, with its reason: a test
// grant (TestAmbient, TestLoopback: a folder, the network), and every
// obligation of a package whose run prints lines no obligation names
// (stage0front.Analysis.ProofPlan).
//
// The flags that change a verdict are in the key (--seed, --states, the
// platform) or run without proofs (--law, --skip-law, --run, -k, --skip,
// --receipt, --explore, --schedule, --trace, --native, --count 1,
// --prune-cases, --locked, -work, --debug, std:PKG).

// errAffectedGone is the error of the old --affected [BASE]: what it
// selected is the default now.
var errAffectedGone = errors.New("--affected is gone: ergo test runs only what a change can reach by default, and --fresh runs everything")

// proofBypass reports why the run takes no proofs ("" when it does).
func proofBypass(opts fileOptions) string {
	switch {
	case opts.native:
		return "--native"
	case opts.uncached:
		return "--count 1"
	case opts.explore || opts.search.mode != "":
		return "--explore"
	case opts.trace:
		return "--trace"
	case opts.receipt != "":
		return "--receipt"
	case opts.law != "" || opts.skipLaw != "" || opts.run != "" || opts.filter != "" || opts.skip != "" || opts.selectNames != "":
		return "a selection"
	case opts.pruneCases:
		return "--prune-cases"
	case opts.work || opts.debug:
		return "-work or --debug"
	case opts.locked:
		return "--locked"
	case isStdTarget(opts.file):
		return "std:PKG"
	}
	return ""
}

// proofItem is one obligation of a package's plan: its input, and the
// proof that answers it or the reason it runs.
type proofItem struct {
	ob     stage0front.Obligation
	input  stage0front.ProofInput
	key    string
	proof  *stage0front.Proof
	reason string
}

// proofPlan is a package's obligations against the store.
type proofPlan struct {
	pkg   string
	items []proofItem
	// whole is why every obligation runs, "" when the plan splits.
	whole string
}

func (p proofPlan) runs() []proofItem {
	var out []proofItem
	for _, it := range p.items {
		if it.proof == nil {
			out = append(out, it)
		}
	}
	return out
}

// proofConfig are the parts of a verdict's input beyond its source: the
// flags that change it, the platform, the Go toolchain a test binary is
// linked by, and the environment a build or a run reads (lawcache.Environ,
// without what names only where a cache or a scratch folder is).
func proofConfig(opts fileOptions) []string {
	seed, states := cmpOr(opts.seed, "1"), cmpOr(opts.states, "default")
	parts := []string{"seed " + seed, "states " + states, "platform " + opts.platform.String(), "toolchain " + pinnedToolchain(opts.platform)}
	for _, kv := range lawcache.Environ(os.Environ(), stage0front.StageReportVariable) {
		name, _, _ := strings.Cut(kv, "=")
		switch name {
		case "GOMAXPROCS", "GOCACHE", "GOTMPDIR", "GOPATH", "GOMODCACHE", "GOFLAGS_CACHE", "ERGO_CACHE", "ERGO_GATE_CACHE":
			continue
		}
		parts = append(parts, kv)
	}
	return parts
}

func cmpOr(s, or string) string {
	if s == "" {
		return or
	}
	return s
}

// proofSurface is the digest of every file the program of l reads that is
// not a declaration a proof's reach holds: the module's own files (ergo.mod,
// go.mod, go.sum, the case corpus, expected-skips) and each
// file of a local package's folder that is not an .ergo source (a binding,
// an asset, a generated file of another language), by name and bytes.
// The law ledger is not in it: a passing run writes it from the sources,
// so it would change the key of the run that wrote it; what a verdict
// reads of it is a rewrite the ledger's own check proved, and the run
// that reads it as a gate (--locked) takes no proofs. Every default run
// still writes the ledger, so its own failure is a verdict each run gives.
func proofSurface(l loaded) string {
	h := sha256.New()
	add := func(name string) {
		data, err := os.ReadFile(name)
		if err != nil {
			fmt.Fprintf(h, "%s\x00absent\x00", name)
			return
		}
		fmt.Fprintf(h, "%s\x00%d:%s\x00", name, len(data), data)
	}
	dir := l.source.Admitted()
	if info, err := os.Stat(dir); err == nil && !info.IsDir() {
		dir = filepath.Dir(dir)
	}
	root, ok := moduleRoot(dir)
	if ok {
		for _, name := range []string{stage0front.ModFile, stage0front.GoModFile, stage0front.GoSumFile, stage0front.CorpusFile, expectedSkipsFile} {
			add(filepath.Join(root, name))
		}
	}
	rel := func(p string) string {
		if r, err := filepath.Rel(root, p); ok && err == nil {
			return filepath.ToSlash(r)
		}
		return p
	}
	var dirs []string
	for _, p := range l.analysis.Packages() {
		if p.Module == "" && p.Dir != "" {
			dirs = append(dirs, p.Dir)
		}
	}
	slices.Sort(dirs)
	for _, d := range slices.Compact(dirs) {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") || filepath.Ext(e.Name()) == ".ergo" {
				continue
			}
			fmt.Fprintf(h, "%s\x00", rel(filepath.Join(d, e.Name())))
			add(filepath.Join(d, e.Name()))
		}
	}
	return "s1:" + hex.EncodeToString(h.Sum(nil))
}

// planProofs is the plan of the checked package l: each obligation's key,
// and the proof the store holds of it or why it runs.
func planProofs(opts fileOptions, l loaded, store *lawcache.Store) proofPlan {
	pkg := l.analysis.Root().Path
	plan := proofPlan{pkg: pkg}
	obligations, why := l.analysis.ProofPlan(l.source.Admitted())
	if why != "" {
		plan.whole = why
		return plan
	}
	surface, config := proofSurface(l), proofConfig(opts)
	namer := declNamer{pkgPath: pkg, dirs: packageDirs(l)}
	namer.root, _ = moduleRoot(namer.dirs[pkg])
	for _, o := range obligations {
		in := stage0front.ProofInput{Kind: o.Kind, Unit: pkg + "\x00" + o.Label, Digest: o.Proof.Digest, Surface: surface, Config: config}
		it := proofItem{ob: o, input: in, key: stage0front.ProofKey(in)}
		switch {
		case o.Proof.Ambient != "":
			it.reason = "runs: it builds a context with the test runner's grant, " + o.Proof.Ambient + ", which no proof's input holds"
		default:
			if text, ok := store.Get(it.key); ok {
				p, err := stage0front.DecodeProof(text, in)
				if err == nil {
					it.proof = &p
					it.reason = "skipped: proof " + it.key[:12] + " at input " + short(in.Digest) + " " + short(surface)
					break
				}
				it.reason = "runs: its proof was dropped: " + err.Error()
				break
			}
			it.reason = "runs: " + missReason(store, in, o, namer)
		}
		plan.items = append(plan.items, it)
	}
	return plan
}

// missReason is why no proof holds in's key: what changed since the
// unit's last proof (stage0front.ProofIndex).
func missReason(store *lawcache.Store, in stage0front.ProofInput, o stage0front.Obligation, n declNamer) string {
	idx, ok := stage0front.ReadProofIndex(store, in.Kind, in.Unit)
	if !ok {
		return "no proof of it is kept"
	}
	if d, how := idx.Changed(o.Proof.Reach); how != "" {
		if how == "gone" {
			return "no longer reaches " + shortKey(d.Key, n.pkgPath)
		}
		return "reaches " + n.name(d) + ", " + how
	}
	switch {
	case idx.Digest != in.Digest:
		return "its providers, its instance or the Go code it calls changed"
	case idx.Surface != in.Surface:
		return "a file beside its declarations changed (a binding, an asset, ergo.mod, the law ledger or the case corpus)"
	}
	return "its flags, its toolchain or its environment changed"
}

func short(digest string) string {
	_, rest, ok := strings.Cut(digest, ":")
	if !ok {
		rest = digest
	}
	if len(rest) > 12 {
		rest = rest[:12]
	}
	return rest
}

// provedLine is the line of an obligation a proof answers: the proof's
// line with the proof and its input.
func provedLine(it proofItem) string {
	head, rest, _ := strings.Cut(it.proof.Line, "\n")
	line := head + " (proof " + it.key[:12] + " at " + short(it.input.Digest) + ")"
	if rest != "" {
		line += "\n" + rest
	}
	return line
}

// proofReport is the JSON of --list --json and --why --json: a package's
// obligations, each with its state, its key and its reason.
type proofReport struct {
	Package     string       `json:"package"`
	Whole       string       `json:"whole,omitempty"`
	Obligations []proofEntry `json:"obligations"`
}

type proofEntry struct {
	Label  string `json:"label"`
	State  string `json:"state"`
	Key    string `json:"key"`
	Digest string `json:"digest"`
	Reason string `json:"reason"`
}

func (p proofPlan) report() proofReport {
	r := proofReport{Package: p.pkg, Whole: p.whole, Obligations: []proofEntry{}}
	for _, it := range p.items {
		state := "run"
		if it.proof != nil {
			state = "proved"
		}
		r.Obligations = append(r.Obligations, proofEntry{Label: it.ob.Label, State: state, Key: it.key, Digest: it.input.Digest, Reason: it.reason})
	}
	return r
}

// provenTestRun is the default `ergo test` of the checked package l, and
// --fresh's, which reads no proof and runs everything: it prints the
// proved obligations' lines, runs the others through run (the package's
// runner, given opts with a selection and the writer its verdict lines go
// to), and keeps each that passed as a proof. It says on errW what it
// skipped and why each other obligation runs; with --json it prints that
// plan as one JSON line on outW instead. planned is false when the run
// takes no proofs (proofBypass) or the store is off: the caller runs the
// package as before.
func provenTestRun(opts fileOptions, l loaded, outW, errW io.Writer, run func(fileOptions, io.Writer) error, keep func([]byte)) (planned bool, err error) {
	if proofBypass(opts) != "" {
		return false, nil
	}
	store := lawStore()
	if store == nil {
		return false, nil
	}
	plan := planProofs(opts, l, store)
	if opts.fresh {
		for i := range plan.items {
			plan.items[i].proof, plan.items[i].reason = nil, "runs: --fresh"
		}
	}
	if opts.json {
		data, _ := json.Marshal(plan.report())
		fmt.Fprintf(outW, "%s\n", data)
	}
	if plan.whole != "" {
		if !opts.json {
			fmt.Fprintf(errW, "ergo test: %s: every obligation runs: %s\n", plan.pkg, plan.whole)
		}
		return false, nil
	}
	runs := plan.runs()
	stage.Add(stage.ObligationsAffected, int64(len(runs)))
	skipped := len(plan.items) - len(runs)
	if !opts.json {
		fmt.Fprintf(errW, "ergo test: %s: %d of %d obligations proved and skipped, %d run\n", plan.pkg, skipped, len(plan.items), len(runs))
		for _, it := range runs {
			fmt.Fprintf(errW, "ergo test: %s: %s: %s\n", plan.pkg, it.ob.Label, it.reason)
		}
	}
	var printed, out bytes.Buffer
	outW = io.MultiWriter(outW, &printed)
	for _, it := range plan.items {
		if it.proof != nil {
			fmt.Fprintln(outW, provedLine(it))
		}
	}
	tee := io.MultiWriter(outW, &out)
	switch {
	case len(runs) == 0:
		fmt.Fprintf(outW, "PASS (%d tests)\n", len(plan.items))
		err = writeLedgerIO(opts, l, outW, errW)
	case opts.fresh:
		err = run(opts, tee)
	default:
		err = partialTestRun(opts, l, runs, tee, errW, store, run)
	}
	if err == nil {
		passed := stage0front.PassedLines(out.String(), plan.items2obligations())
		for _, it := range runs {
			if line, ok := passed[it.ob.Line]; ok && it.ob.Proof.Ambient == "" {
				stage0front.KeepProof(store, it.input, it.ob, stage0front.Proof{Digest: it.input.Digest, Surface: it.input.Surface, Line: line})
			}
		}
		if keep != nil && !opts.fresh {
			// The whole answer is the warm answer of the package (a
			// --fresh run keeps its own, testRunIO).
			var result testResult
			result.stdout.Write(printed.Bytes())
			result.obligations = len(plan.items)
			keep(result.encode())
		}
	}
	return true, err
}

func (p proofPlan) items2obligations() []stage0front.Obligation {
	out := make([]stage0front.Obligation, len(p.items))
	for i, it := range p.items {
		out[i] = it.ob
	}
	return out
}

// partialTestRun runs the obligations runs of l and no other: on the
// evaluator when it decides each of them, else in the test binary with
// --select. A pass writes the law ledger, as a full run does.
func partialTestRun(opts fileOptions, l loaded, runs []proofItem, outW, errW io.Writer, store *lawcache.Store, run func(fileOptions, io.Writer) error) error {
	want := map[string]bool{}
	var natives []string
	for _, it := range runs {
		want[it.ob.Line] = true
		if !slices.Contains(natives, it.ob.Native) {
			natives = append(natives, it.ob.Native)
		}
	}
	root := l.analysis.Root()
	pkg := root.Package
	storedCases, err := loadStoredCasesForPkg(opts.file, root.Path, pkg)
	if err != nil {
		return err
	}
	seed, states := uint64(1), 0
	if opts.seed != "" {
		seed, _ = strconv.ParseUint(opts.seed, 10, 64)
	}
	if opts.states != "" {
		states, _ = strconv.Atoi(opts.states)
	}
	defer boundLaws(store)
	if answer, ok := l.analysis.EvaluateTestsSelected(seed, states, l.source.Admitted(), opts.file, store, pinnedToolchain(opts.platform), storedCases, func(name string) bool { return want[name] }); ok {
		if _, err := io.WriteString(outW, answer.Stdout); err != nil {
			return err
		}
		if len(answer.RefutedTapes) > 0 || len(answer.PassedStored) > 0 {
			ledgerWriteMu.Lock()
			_, _, rerr := updateCasesStore(opts.file, root.Path, pkg, answer.RefutedTapes, answer.PassedStored, false)
			ledgerWriteMu.Unlock()
			if rerr != nil {
				fmt.Fprintf(errW, "ergo.cases: %v\n", rerr)
			}
		}
		if answer.Exit != 0 {
			_, _ = io.WriteString(errW, answer.Stderr)
			return exitStatusError{code: answer.Exit, handled: true}
		}
		return writeLedgerIO(opts, l, outW, errW)
	}
	for _, n := range natives {
		if strings.Contains(n, ",") {
			// --select splits at commas: the whole package runs.
			return run(opts, outW)
		}
	}
	one := opts
	one.selectNames = strings.Join(natives, ",")
	if err := run(one, outW); err != nil {
		return err
	}
	return writeLedgerIO(opts, l, outW, errW)
}

// declNamer names reached declarations for an obligation of the package
// pkgPath: dirs are the folders of the packages its load read, by import
// path, and root the module root.
type declNamer struct {
	pkgPath, root string
	dirs          map[string]string
}

// packageDirs are the folders of the packages l read, by import path.
func packageDirs(l loaded) map[string]string {
	dirs := map[string]string{}
	for _, p := range l.analysis.Packages() {
		dirs[p.Path] = p.Dir
	}
	return dirs
}

// name is a reached declaration as a reason names it: `func tally
// (lib/tally.ergo:14)`, its file relative to the module root when it is
// below it; a std declaration has no place.
func (n declNamer) name(d lower.ReachedDecl) string {
	name := shortKey(d.Key, n.pkgPath)
	file, line := d.Position()
	if file == "" || d.Pkg == nil || n.dirs[d.Pkg.Path] == "" {
		return name
	}
	if !filepath.IsAbs(file) {
		file = filepath.Join(n.dirs[d.Pkg.Path], file)
	}
	if rel, err := filepath.Rel(n.root, file); n.root != "" && err == nil && !strings.HasPrefix(rel, "..") {
		file = rel
	}
	return fmt.Sprintf("%s (%s:%d)", name, filepath.ToSlash(file), line)
}

// shortKey is a reach key with the obligation's own package path cut,
// "func tally", and another package's cut to its last element, "func
// lib.tally".
func shortKey(key, pkgPath string) string {
	kind, name, ok := strings.Cut(key, " ")
	if !ok {
		return key
	}
	if own, ok := strings.CutPrefix(name, pkgPath+"."); ok {
		return kind + " " + own
	}
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	return kind + " " + name
}

// moduleRoot is the folder of the nearest ergo.mod at or above dir.
func moduleRoot(dir string) (string, bool) {
	for d := dir; ; d = filepath.Dir(d) {
		if info, err := os.Stat(filepath.Join(d, stage0front.ModFile)); err == nil && info.Mode().IsRegular() {
			return d, true
		}
		if filepath.Dir(d) == d {
			return "", false
		}
	}
}
