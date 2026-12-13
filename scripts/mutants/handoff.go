package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/cevr/ergo/internal/ergobuild"
	"github.com/cevr/ergo/scripts/mutants/anchor"
)

type nativeMutantVerdict struct {
	Name       string   `json:"name"`
	File       string   `json:"file"`
	Decl       string   `json:"decl,omitempty"`
	Status     string   `json:"status"`
	Killer     string   `json:"killer,omitempty"`
	Runner     string   `json:"runner,omitempty"`
	Cached     bool     `json:"cached,omitempty"`
	Detail     string   `json:"detail,omitempty"`
	ReachedBy  []string `json:"reachedBy,omitempty"`
	External   []string `json:"externalKillers,omitempty"`
	DurationMs int64    `json:"durationMs"`
	// KillerRuns counts the killer runs on the mutant that ended killed
	// or passed: a killed (not cached) or survived verdict with none
	// judged nothing.
	KillerRuns int `json:"killerRuns"`
}

type nativeMutantReport struct {
	Ledgers  []string              `json:"ledgers"`
	Killed   int                   `json:"killed"`
	Cached   int                   `json:"cached"`
	Survived int                   `json:"survived"`
	Invalid  int                   `json:"invalid"`
	Unjudged int                   `json:"unjudged"`
	Gap      int                   `json:"gap"`
	Skipped  int                   `json:"skipped"`
	Results  []nativeMutantVerdict `json:"results"`
}

// resolveErgoBinary is the ergo binary that judges the .ergo mutant rows:
// the -ergo flag's, else the checkout's cmd/ergo built into work, so the
// judge is the compiler of the tree it judges. A <root>/bin/ergo or an
// ergo on PATH is never taken: one built at an older commit runs no law
// the tree added and judged ATLAS-SERVE-CORE r8's law rows survived after
// 0 tests (MAIN-REDS-2). It is "" when disabled or when root has no
// cmd/ergo.
func resolveErgoBinary(ctx context.Context, root, work, flagPath string, disabled bool, log io.Writer) (string, error) {
	if disabled {
		return "", nil
	}
	if flagPath != "" {
		return filepath.Abs(flagPath)
	}
	if info, err := os.Stat(filepath.Join(root, "cmd", "ergo")); err != nil || !info.IsDir() {
		return "", nil
	}
	out, err := filepath.Abs(filepath.Join(work, "judge", "ergo"))
	if err != nil {
		return "", err
	}
	build := ergobuild.CommandContext(ctx, out, "./cmd/ergo")
	build.Dir = root
	var stderr bytes.Buffer
	build.Stderr = &stderr
	if err := build.Run(); err != nil {
		return "", fmt.Errorf("building the checkout's ergo to judge .ergo rows: %v\n%s", err, stderr.String())
	}
	if log != nil {
		fmt.Fprintf(log, "handoff: built the checkout's ergo for ergo test --mutants\n")
	}
	return out, nil
}

// partitionDelegatedJobs splits jobs into rows that ergo test --mutants can
// judge natively and rows that stay on scripts/mutants's Go worker path.
func partitionDelegatedJobs(root string, cfg Config, jobs []Job) (delegated, remaining []Job) {
	if cfg.All {
		return nil, jobs
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, jobs
	}
	for _, j := range jobs {
		var delMutants, remMutants []*Mutant
		for _, m := range j.Ledger.Mutants {
			if j.Select != nil && !j.Select.MatchString(m.Name) {
				continue
			}
			if canDelegateRow(absRoot, j, m) {
				delMutants = append(delMutants, m)
			} else {
				remMutants = append(remMutants, m)
			}
		}
		if len(delMutants) > 0 {
			delegated = append(delegated, Job{
				Path: j.Path,
				Ledger: &Ledger{
					About:   j.Ledger.About,
					Mutants: delMutants,
				},
			})
		}
		if len(remMutants) > 0 {
			remaining = append(remaining, Job{
				Path: j.Path,
				Ledger: &Ledger{
					About:    j.Ledger.About,
					Env:      j.Ledger.Env,
					Commands: j.Ledger.Commands,
					Mutants:  remMutants,
				},
				Select: j.Select,
			})
		}
	}
	return delegated, remaining
}

func canDelegateRow(absRoot string, j Job, m *Mutant) bool {
	if !strings.HasSuffix(m.File, ".ergo") {
		return false
	}
	// A row that hangs stays here: this runner's deadline kills it by
	// name (hangKill); ergo test --mutants calls a timeout unjudged.
	if m.Regenerate != nil || m.Hangs != "" || len(j.Ledger.Env) > 0 {
		return false
	}
	ids := killerIDs(m)
	if len(ids) == 0 {
		if m.Gap != "" {
			return false
		}
		ledgerDirRel := ""
		if absLedger, err := filepath.Abs(j.Path); err == nil {
			if rel, err := filepath.Rel(absRoot, filepath.Dir(filepath.Dir(absLedger))); err == nil && !strings.HasPrefix(rel, "..") {
				ledgerDirRel = filepath.ToSlash(rel)
			}
		}
		if ledgerDirRel != "" && goFiles(absRoot, ledgerDirRel, true) {
			return false
		}
		return ergoPackage(absRoot, filepath.ToSlash(filepath.Dir(m.File)))
	}
	for _, id := range ids {
		if !isNativeErgoKiller(absRoot, id) {
			return false
		}
	}
	return true
}

func isNativeErgoKiller(absRoot, id string) bool {
	suite, name := splitID(id)
	if suite == "" || name == "" || suite == commandSuite || suite == makeSuite {
		return false
	}
	if suite == "examples" {
		if mod, ok := strings.CutPrefix(name, "modules/"); ok {
			dir := filepath.Join(absRoot, "modules", filepath.FromSlash(mod))
			info, err := os.Stat(dir)
			return err == nil && info.IsDir()
		}
		casesDir := filepath.Join(absRoot, "examples", filepath.FromSlash(name), "cases")
		info, err := os.Stat(casesDir)
		return err == nil && info.IsDir()
	}
	if strings.Contains(suite, "[") {
		return false
	}
	return ergoPackage(absRoot, suite)
}

// delegatedChunkRows is how many rows of a ledger one ergo test
// --mutants call judges. One unbounded call for all rows of a ledger ran
// 74 minutes with no verdict on a loaded host (wf10-hel), so the rows are
// split; a call that hangs is stopped by the engine's hang guard
// (cfg.CoverDeadline, 1 h by default, runner.go), never by a fixed bound of
// its own, and its rows go to the Go judge.
const delegatedChunkRows = 8

// handoffGroup keys a delegated .ergo row by the package it mutates
// and the suites of its named killers, so one ergo test --mutants call
// judges rows that index the same packages, never a raw run of the
// ledger that spans many.
type handoffGroup struct {
	pkg     string // the mutated file's folder, root-relative
	killers string // the sorted killer suites, comma-joined
}

// handoffChunk is one ergo test --mutants call: its rows and the folder
// it targets.
type handoffChunk struct {
	target string
	rows   []*Mutant
}

// handoffChunks groups mutants by handoffGroup, in the order each group
// is first seen, and splits each group into chunks of at most size
// rows. A chunk whose every row names its killers targets the mutated
// package's folder, where ergo test --mutants finds the same ledger and
// indexes no other package of it; a chunk with a row only reach can
// judge, or whose package folder holds a ledger of its own between it
// and ledgerDir, targets ledgerDir.
func handoffChunks(absRoot, ledgerDir string, mutants []*Mutant, size int) []handoffChunk {
	if size < 1 {
		size = 1
	}
	var order []handoffGroup
	groups := map[handoffGroup][]*Mutant{}
	for _, m := range mutants {
		var suites []string
		for _, id := range killerIDs(m) {
			suite, _ := splitID(id)
			if !slices.Contains(suites, suite) {
				suites = append(suites, suite)
			}
		}
		slices.Sort(suites)
		g := handoffGroup{pkg: filepath.ToSlash(filepath.Dir(m.File)), killers: strings.Join(suites, ",")}
		if _, ok := groups[g]; !ok {
			order = append(order, g)
		}
		groups[g] = append(groups[g], m)
	}
	var out []handoffChunk
	for _, g := range order {
		named := true
		for _, m := range groups[g] {
			if len(killerIDs(m)) == 0 {
				named = false
				break
			}
		}
		target := ledgerDir
		if pkgDir := filepath.Join(absRoot, filepath.FromSlash(g.pkg)); named && sameLedgerFrom(pkgDir, ledgerDir) {
			target = pkgDir
		}
		for chunk := range slices.Chunk(groups[g], size) {
			out = append(out, handoffChunk{target: target, rows: chunk})
		}
	}
	return out
}

// sameLedgerFrom reports whether pkgDir lies in ledgerDir and no folder
// from pkgDir up to ledgerDir (ledgerDir excluded) holds a
// testdata/mutants.json, so ergo test --mutants pkgDir reads ledgerDir's
// ledger.
func sameLedgerFrom(pkgDir, ledgerDir string) bool {
	rel, err := filepath.Rel(ledgerDir, pkgDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	for d := pkgDir; d != ledgerDir; d = filepath.Dir(d) {
		if info, err := os.Stat(filepath.Join(d, "testdata", "mutants.json")); err == nil && info.Mode().IsRegular() {
			return false
		}
		if filepath.Dir(d) == d {
			return false
		}
	}
	return true
}

// runDelegatedErgoJobs is runDelegatedErgoChunks with the default chunk
// size and the engine's hang guard (cfg.CoverDeadline).
func runDelegatedErgoJobs(ctx context.Context, ergoBin, root string, fresh bool, jobs []Job, log io.Writer, deadline time.Duration) ([]Result, []Job, error) {
	return runDelegatedErgoChunks(ctx, ergoBin, root, fresh, jobs, log, delegatedChunkRows, deadline)
}

// runDelegatedErgoChunks judges the .ergo rows of jobs with ergo test
// --mutants, rows at a time, each call under the hang guard deadline. The
// rows a call does not judge (skipped, absent from its report, or the whole
// chunk when the guard stopped the call) come back as fallback jobs for the
// Go judge.
func runDelegatedErgoChunks(ctx context.Context, ergoBin, root string, fresh bool, jobs []Job, log io.Writer, rows int, deadline time.Duration) ([]Result, []Job, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, jobs, err
	}
	if rows < 1 {
		rows = 1
	}
	// The engine's own default, as newEngine takes it: a caller that names
	// no guard gets an hour, never an instant stop.
	if deadline <= 0 {
		deadline = time.Hour
	}
	var allResults []Result
	var fallback []Job

	for _, j := range jobs {
		if len(j.Ledger.Mutants) == 0 {
			continue
		}
		absLedger, err := filepath.Abs(j.Path)
		if err != nil {
			return nil, nil, err
		}
		ledgerDir := filepath.Dir(filepath.Dir(absLedger))
		var missing []*Mutant
		for _, hc := range handoffChunks(absRoot, ledgerDir, j.Ledger.Mutants, rows) {
			chunk := hc.rows
			byName := make(map[string]*Mutant, len(chunk))
			parts := make([]string, 0, len(chunk))
			for _, m := range chunk {
				byName[m.Name] = m
				parts = append(parts, regexp.QuoteMeta(m.Name))
			}
			pattern := "^(" + strings.Join(parts, "|") + ")$"
			args := []string{"test", "--mutants", "--json", "--run", pattern}
			if fresh {
				args = append(args, "--fresh")
			}
			args = append(args, hc.target)

			if log != nil {
				fmt.Fprintf(log, "handoff: delegating %d of %d .ergo row(s) of %s to %s test --mutants (hang guard %s)\n", len(chunk), len(j.Ledger.Mutants), j.Path, filepath.Base(ergoBin), deadline)
			}
			call := runDelegatedChunk(ctx, ergoBin, absRoot, args, log, deadline)
			if call.err != nil {
				return nil, nil, fmt.Errorf("delegated ergo test --mutants (%s): %v", j.Path, call.err)
			}
			if call.cut {
				if log != nil {
					fmt.Fprintf(log, "handoff: %d row(s) of %s hung past the hang guard %s; the Go judge takes them\n", len(chunk), j.Path, deadline)
				}
				missing = append(missing, chunk...)
				continue
			}

			var rep nativeMutantReport
			if decErr := json.Unmarshal(call.stdout, &rep); decErr != nil {
				return nil, nil, fmt.Errorf("delegated ergo test --mutants (%s): %v (err=%v, stderr=%s)", j.Path, decErr, call.runErr, strings.TrimSpace(call.stderr))
			}

			seen := map[string]bool{}
			for _, v := range rep.Results {
				m, ok := byName[v.Name]
				if !ok {
					continue
				}
				if v.Status == "skipped" {
					missing = append(missing, m)
					seen[v.Name] = true
					continue
				}
				r := convertNativeVerdict(absRoot, j.Path, m, v)
				allResults = append(allResults, r)
				seen[v.Name] = true
				if log != nil {
					fmt.Fprintf(log, "%s: %s %s %s (%.0f s, %d run, %d stopped, %d covering)\n",
						r.Name, r.Status, r.Killer, r.Reason, r.Seconds, len(r.Ran), len(r.Stopped), r.Covering)
				}
			}
			for _, m := range chunk {
				if !seen[m.Name] {
					missing = append(missing, m)
				}
			}
		}
		if len(missing) > 0 {
			fallback = append(fallback, Job{
				Path: j.Path,
				Ledger: &Ledger{
					About:   j.Ledger.About,
					Mutants: missing,
				},
			})
		}
	}
	return allResults, fallback, nil
}

// delegatedCall is what one ergo test --mutants call left: its standard
// output, the tail of its standard error, how it ended, and whether the
// deadline cut it (its output is then no report). err is set when the
// call could not start or the run was interrupted.
type delegatedCall struct {
	stdout []byte
	stderr string
	runErr error
	cut    bool
	err    error
}

// runDelegatedChunk runs ergoBin with args in dir as the leader of its own
// process group, its standard error copied to log as it comes. At the
// deadline, or when ctx ends, the group is stopped, and what the call left
// in groups of their own is reaped by its token (reap_linux.go).
func runDelegatedChunk(ctx context.Context, ergoBin, dir string, args []string, log io.Writer, deadline time.Duration) delegatedCall {
	var stdout bytes.Buffer
	errTail := &tail{}
	cmd := exec.Command(ergoBin, args...)
	cmd.Dir = dir
	token := strconv.FormatUint(execTokens.Add(1), 10)
	cmd.Env = append(os.Environ(), execTokenVariable+"="+token)
	cmd.Stdout = &stdout
	cmd.Stderr = errTail
	if log != nil {
		cmd.Stderr = io.MultiWriter(log, errTail)
	}
	// A process the call leaves behind may hold a pipe: Wait gives up on
	// it a second after the leader exits, and the group stop below ends it.
	cmd.WaitDelay = time.Second
	ownGroup(cmd)
	subreaper()
	unlock := starting()
	if err := cmd.Start(); err != nil {
		unlock()
		return delegatedCall{err: err}
	}
	track(cmd.Process.Pid)
	unlock()
	var mu sync.Mutex
	exited, cut := false, false
	stop := func(byDeadline bool) {
		mu.Lock()
		defer mu.Unlock()
		if !exited {
			cut = cut || byDeadline
			stopGroup(cmd.Process)
		}
	}
	timer := time.AfterFunc(deadline, func() { stop(true) })
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			stop(false)
		case <-done:
		}
	}()
	runErr := cmd.Wait()
	close(done)
	timer.Stop()
	mu.Lock()
	stopGroup(cmd.Process)
	exited = true
	mu.Unlock()
	untrack(cmd.Process.Pid)
	reapAfter(token)
	call := delegatedCall{stdout: stdout.Bytes(), stderr: errTail.String(), runErr: runErr, cut: cut}
	if ctx.Err() != nil && !cut {
		call.err = fmt.Errorf("interrupted: %v", ctx.Err())
	}
	return call
}

func convertNativeVerdict(absRoot, ledgerPath string, m *Mutant, v nativeMutantVerdict) Result {
	line, locateErr := locateMutantLine(absRoot, m)
	r := Result{
		Ledger:  ledgerPath,
		Name:    m.Name,
		Line:    line,
		Seconds: float64(v.DurationMs) / 1000.0,
		Detail:  v.Detail,
	}
	known := killerIDs(m)
	if (v.Status == "killed" && !v.Cached || v.Status == "survived" && (len(known) > 0 || len(v.ReachedBy) > 0)) && v.KillerRuns == 0 {
		// No killer ran on it: an ergo that counts no run (one built
		// before the count) or a verdict that rests on nothing (NB-6B-WASM
		// r6: law rows survived after 0 runs of their law).
		r.Status, r.Detail = Unjudged, "ergo test --mutants counted no killer run on it ("+v.Status+", killerRuns 0)"
		r.Ran = slices.Clone(v.ReachedBy)
		return r
	}
	switch v.Status {
	case "killed":
		killer := normalizeDelegatedKiller(v.Killer, known)
		r.Status = Killed
		r.Killer = killer
		r.Reason = "fail"
		r.Killers = []string{killer}
		r.Ran = []string{killer}
		r.Covering = max(1, len(known))
	case "survived", "gap":
		if len(v.ReachedBy) == 0 && len(known) == 0 {
			r.Status = Uncovered
		} else {
			r.Status = Survived
		}
		r.Ran = slices.Clone(v.ReachedBy)
		r.Covering = max(len(v.ReachedBy), len(known))
	case "invalid":
		if locateErr != nil {
			r.Status = Stale
		} else {
			r.Status = Invalid
		}
	case "unjudged":
		// Only a killer that timed out on the mutant is hung; one that
		// timed out on the unmutated tree is a red baseline (its detail
		// names it), which judges nothing.
		if strings.HasPrefix(v.Detail, "killer timed out") {
			r.Status = Hung
		} else {
			r.Status = Unjudged
		}
	default:
		r.Status = Unjudged
	}
	return r
}

func locateMutantLine(absRoot string, m *Mutant) (int, error) {
	data, err := os.ReadFile(filepath.Join(absRoot, filepath.FromSlash(m.File)))
	if err != nil {
		return 0, err
	}
	at, err := anchor.Locate(m.File, data, m.Decl, m.From)
	if err != nil {
		return 0, err
	}
	return bytes.Count(data[:at], []byte{'\n'}) + 1, nil
}

func normalizeDelegatedKiller(raw string, known []string) string {
	if slices.Contains(known, raw) {
		return raw
	}
	// Map `pkg:law Name for Impl` and `pkg:law Name under Ctx` back to canonical `pkg:law:Name`.
	suite, rest, ok := strings.Cut(raw, ":")
	if ok {
		if afterLaw, isLaw := strings.CutPrefix(rest, "law "); isLaw {
			lawName, _, _ := strings.Cut(afterLaw, " for ")
			lawName, _, _ = strings.Cut(lawName, " under ")
			cand := suite + ":law:" + strings.TrimSpace(lawName)
			if slices.Contains(known, cand) {
				return cand
			}
			for _, k := range known {
				ks, kn := splitID(k)
				if ks == suite {
					if kl, ok := strings.CutPrefix(kn, "law:"); ok && (kl == lawName || strings.HasSuffix(lawName, "."+kl) || strings.HasSuffix(kl, "."+lawName)) {
						return k
					}
				}
			}
			return cand
		}
	}
	return raw
}
