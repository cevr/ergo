package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/gobind"
	"github.com/cevr/ergo/internal/receipt"
	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage"
	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0front"
)

func recursivePattern(path string) bool { return filepath.Base(filepath.Clean(path)) == "..." }

// moduleTestOptions belong to the whole selection, not to any child runner.
// A package gets a law only when its checked run list contains it, and a
// unique canonical receipt path under receiptDir, never the module's path.
type moduleTestOptions struct {
	law, receiptDir string
}

// moduleVerdict is the warm answer of `ergo test ./...` (compile-speed
// CS8): each selected package's import path and its stored passing
// result, in the order the run printed them; a nil result is a package
// with nothing to test.
type moduleVerdict struct {
	Path   string `json:"path"`
	Result []byte `json:"result,omitempty"`
}

// recursiveTestCommand tests every package below a folder. A request whose
// every package passed, with no --law or --receipt, is a warm answer: the
// next identical request whose inputs (every folder discovery listed and
// every file the packages' checks read) and the law ledger are unchanged
// replays each package's stored result, as a run in which every package
// replays its test result cache prints it, with no discovery, check,
// build or process.
func recursiveTestCommand(opts fileOptions) error {
	module := moduleTestOptions{law: opts.law, receiptDir: opts.receipt}
	opts.law, opts.receipt = "", ""
	var w *warm
	ledger := ledgerPath(opts.file)
	if testCacheable(opts) && module.law == "" && module.receiptDir == "" && opts.filter == "" && opts.skip == "" {
		w = startWarm(opts, warmToolchain(opts), ledgerPart(ledger))
	}
	if w != nil && w.hit {
		return replayModuleVerdict(opts, w.answer.Test)
	}
	// A request with no warm answer to keep (--uncached, --law, --receipt)
	// checks the module once and links one test binary (TEST-one). A
	// cacheable one tests each package through the warm recorder, so the
	// warm answer it keeps names every file the packages' checks read:
	// the shared load reads around it (CheckPackages takes no FS).
	if w == nil {
		if shared, err := sharedTestCommand(opts, module); shared {
			return err
		}
	}
	// Each package is loaded in its module's one load (loadSharedFS),
	// which also makes the module's judgment of its law bindings
	// (types.md, Laws: judged by ergo test DIR/... of the whole module);
	// a load of each package alone would decide nothing for them.
	packages, loads, shared := loadSharedFS(opts, opts.platform, w.fsys())
	if !shared {
		var err error
		packages, err = stage0front.DiscoverPackagesThrough(w.fsys(), filepath.Dir(filepath.Clean(opts.file)))
		if err != nil {
			return invalidInvocation(err)
		}
	}
	targets := make([]testTarget, len(packages))
	for i, pkg := range packages {
		targets[i] = testTarget{label: pkg.Path, dir: pkg.Dir, modRoot: pkg.Root, timingKey: pkg.Path}
	}
	kept := make([]moduleVerdict, len(packages))
	matchedPkg := make([]bool, len(packages))
	storedPkg := make([]bool, len(packages))
	runFlags := make([]bool, len(packages))

	jobs := effectiveJobs(opts.sharding)
	outcomes := runTargetsParallel(targets, jobs, TestTimings{}, func(i int, outW, errW io.Writer) error {
		one := opts
		one.file = packages[i].Dir
		var l loaded
		if shared {
			l = loads[i]
		} else {
			var lerr error
			if l, lerr = loadPackageThrough(w.fsys(), one.file, one.target); lerr != nil {
				return lerr
			}
		}
		if !l.result.Checked {
			runFlags[i] = true
			return refuseUncheckedIO(l, one, outW, errW)
		}
		run, serr := module.select_(&one, l)
		if serr != nil {
			runFlags[i] = true
			return serr
		}
		if !run {
			return errTargetFilteredOut
		}
		if one.filter != "" {
			selOpts, runPkg, matched, ferr := resolveTestSelection(one, l)
			if ferr != nil {
				runFlags[i] = true
				return invalidInvocation(ferr)
			}
			if !matched {
				return errTargetFilteredOut
			}
			if !runPkg {
				runFlags[i] = true
				return emptyTestRun(selOpts, l.result.Revision, outW, errW)
			}
			one = selOpts
		}
		runFlags[i] = true
		matchedPkg[i] = true
		kept[i] = moduleVerdict{Path: l.analysis.Root().Path}
		return testLoadedPackageIO(one, l, outW, errW, func(result []byte) {
			kept[i].Result, storedPkg[i] = result, true
		})
	})

	markBodyDefects(outcomes)
	if runErr := aggregateOutcomes(targets, outcomes, true, os.Stdout, os.Stderr); runErr != nil {
		return runErr
	}
	var finalKept []moduleVerdict
	complete := true
	anyMatched := module.law == "" && opts.filter == ""
	for i := range packages {
		if !runFlags[i] {
			continue
		}
		if matchedPkg[i] {
			anyMatched = true
			finalKept = append(finalKept, kept[i])
			if !storedPkg[i] {
				complete = false
			}
		}
	}
	if w != nil && complete {
		if data, err := json.Marshal(finalKept); err == nil {
			w.recordAs(stage0front.WarmAnswer{Test: data}, ledgerPart(ledger))
		}
	}
	if !anyMatched {
		if module.law != "" {
			return fmt.Errorf("no law %s in selected packages (--law)", module.law)
		}
		return fmt.Errorf("no test or law matches --filter %q in selected packages", opts.filter)
	}
	return nil
}

// select_ reports whether the checked package l runs under the module's
// options, and sets its law and receipt in one.
func (module moduleTestOptions) select_(one *fileOptions, l loaded) (bool, error) {
	checked := l.analysis.Root()
	pkg := checked.Package
	if module.law != "" {
		found := false
		for _, run := range pkg.LawRuns {
			if run.Law.Title(pkg) == module.law {
				found = true
				break
			}
		}
		if !found {
			return false, nil
		}
		one.law = module.law
	}
	if module.receiptDir != "" {
		one.receipt = filepath.Join(module.receiptDir, filepath.FromSlash(checked.Path)+".json")
		if err := os.MkdirAll(filepath.Dir(one.receipt), 0o755); err != nil {
			return false, err
		}
	}
	return true, nil
}

// loadShared loads the packages below opts.file with one load of each
// module (stage0front.CheckPackages; at a workspace root, one per member,
// in selection order): each package as loadFolder loads it alone, the
// same source, snapshot, analysis and result. ok is false when
// they cannot share a load or a package does not check; the caller then
// loads each package alone, which reports it as before.
func loadShared(opts fileOptions, platform gobind.Platform) ([]stage0front.PackageTarget, []loaded, bool) {
	return loadSharedFS(opts, platform, nil)
}

// loadSharedFS is loadShared reading discovery and the load through fsys
// (a warm request's Recorder); nil reads the host.
func loadSharedFS(opts fileOptions, platform gobind.Platform, fsys stage0front.FS) ([]stage0front.PackageTarget, []loaded, bool) {
	packages, err := stage0front.DiscoverPackagesThrough(fsys, filepath.Dir(filepath.Clean(opts.file)))
	if err != nil {
		return nil, nil, false
	}
	sources := make([]receipt.Location, len(packages))
	dirs := make([]string, len(packages))
	for i, pkg := range packages {
		if sources[i], err = receipt.LocateSource(pkg.Dir); err != nil {
			return nil, nil, false
		}
		dirs[i] = sources[i].Admitted()
	}
	var analyses []stage0front.Analysis
	for start := 0; start < len(dirs); {
		end := start + 1
		for end < len(dirs) && packages[end].Root == packages[start].Root {
			end++
		}
		var as []stage0front.Analysis
		var err error
		if fsys == nil {
			as, err = stage0front.CheckPackages(dirs[start:end], platform)
		} else {
			as, err = stage0front.CheckPackagesFS(fsys, dirs[start:end], platform)
		}
		if err != nil {
			return nil, nil, false
		}
		analyses = append(analyses, as...)
		start = end
	}
	loads := make([]loaded, len(analyses))
	for i, a := range analyses {
		uri, err := report.FileURI(dirs[i])
		if err != nil {
			return nil, nil, false
		}
		loads[i] = loaded{
			source:   sources[i],
			name:     filepath.Base(dirs[i]),
			snapshot: report.SourceSnapshot{URI: uri, Origin: "disk", Files: a.Files()},
			analysis: a,
			result:   a.Result(a.Text(), opts.target),
		}
		// A package of a shared load does not check only by its module's
		// judgment of its law bindings (stage0front.CheckPackages, a law
		// no package of the module feeds), which a load of it alone cannot
		// make: it is reported here, and the others still run.
		if !loads[i].result.Checked && len(a.Diagnostics) == 0 {
			return nil, nil, false
		}
	}
	return packages, loads, true
}

// sharedCheckCommand runs `ergo check DIR/...` with one load of the module
// (loadShared): each package's envelope and evaluation are what `ergo
// check` of that package alone prints, in the order and with the exit
// status rules of recursiveCommand. shared is false when the packages
// cannot share a load; then each package is checked alone.
func sharedCheckCommand(opts fileOptions) (shared bool, err error) {
	return sharedCheckCommandIO(opts, os.Stdout, os.Stderr)
}

func recursiveCheckCommandIO(opts fileOptions, outW, errW io.Writer) error {
	if shared, err := sharedCheckCommandIO(opts, outW, errW); shared {
		return err
	}
	packages, err := stage0front.DiscoverPackages(filepath.Dir(filepath.Clean(opts.file)))
	if err != nil {
		return invalidInvocation(err)
	}
	targets := make([]testTarget, len(packages))
	for i, pkg := range packages {
		targets[i] = testTarget{label: pkg.Path, dir: pkg.Dir, modRoot: pkg.Root, timingKey: pkg.Path}
	}
	outcomes := runTargetsParallel(targets, effectiveJobs(opts.sharding), TestTimings{}, func(i int, pOut, _ io.Writer) error {
		one := opts
		one.file = packages[i].Dir
		return checkPackageIO(one, pOut)
	})
	return aggregateOutcomes(targets, outcomes, false, outW, errW)
}

func sharedCheckCommandIO(opts fileOptions, outW, errW io.Writer) (shared bool, err error) {
	tree := startTree(opts)
	if outs, ok := tree.lookup(); ok {
		for _, out := range outs {
			if _, err := outW.Write(out); err != nil {
				return true, err
			}
		}
		fmt.Fprintf(errW, "ergo check: %d of %d packages proved and skipped, 0 checked (--fresh checks every one)\n", len(outs), len(outs))
		return true, nil
	}
	packages, loads, ok := loadSharedFS(opts, opts.platform, tree.fsys())
	if !ok {
		return false, nil
	}
	var sources map[string]bool
	if tree != nil {
		sources = loadSources(loads)
	}
	jobs := effectiveJobs(opts.sharding)
	if tree != nil || jobs <= 1 || len(loads) <= 1 {
		failed := false
		for i, l := range loads {
			if out, ok := tree.replay(l.analysis); ok {
				if _, err := outW.Write(out); err != nil {
					return true, err
				}
				tree.add(l.analysis, out, nil)
				continue
			}
			if treeRerun != nil {
				treeRerun(l.analysis.Root().Path)
			}
			puts := tree.storePuts()
			one := opts
			one.file = packages[i].Dir
			out, exit, err := checkEnvelope(one, l, tree.fsys())
			if err != nil {
				return true, err
			}
			if _, err := outW.Write(out); err != nil {
				return true, err
			}
			tree.add(l.analysis, out, exit)
			tree.keepCut(l.analysis, sources, out, exit, puts)
			stop, fail := packageOutcomeIO(packages[i].Path, exit, errW)
			if stop != nil {
				return true, stop
			}
			failed = failed || fail
		}
		tree.report(errW)
		if failed {
			return true, exitStatusError{code: 1, handled: true}
		}
		tree.record()
		return true, nil
	}
	type evalResult struct {
		out  []byte
		exit error
		err  error
	}
	evals := make([]evalResult, len(loads))
	tlist := make([]testTarget, len(loads))
	for i := range loads {
		tlist[i] = testTarget{label: packages[i].Path, dir: packages[i].Dir, timingKey: packages[i].Path}
	}
	_ = runTargetsParallel(tlist, jobs, TestTimings{}, func(i int, _, _ io.Writer) error {
		one := opts
		one.file = packages[i].Dir
		out, exit, eerr := checkEnvelope(one, loads[i], nil)
		evals[i] = evalResult{out: out, exit: exit, err: eerr}
		return nil
	})
	failed := false
	for i, l := range loads {
		if treeRerun != nil {
			treeRerun(l.analysis.Root().Path)
		}
		ev := evals[i]
		if ev.err != nil {
			return true, ev.err
		}
		if _, err := outW.Write(ev.out); err != nil {
			return true, err
		}
		stop, fail := packageOutcomeIO(packages[i].Path, ev.exit, errW)
		if stop != nil {
			return true, stop
		}
		failed = failed || fail
	}
	if failed {
		return true, exitStatusError{code: 1, handled: true}
	}
	return true, nil
}

// sharedTestCommand runs `ergo test DIR/...` with one load of the module
// and one test binary (TEST-one; stage0front.CheckPackages, BuildTests):
// the binary runs once per selected package, so each package prints what
// its own test binary prints, under the same package line, with the same
// exit status rules as recursiveCommand. It does not run (shared false)
// when the packages cannot share a load or a build, when a package does not
// check or a lowering refuses it, or for -work, --explore and a schedule
// search; then each package is tested alone, which reports it as before.
func sharedTestCommand(opts fileOptions, module moduleTestOptions) (shared bool, err error) {
	if opts.work || opts.explore || opts.search.mode != "" {
		return false, nil
	}
	platform, err := platformOf("", false, os.Getenv("GOOS"), os.Getenv("GOARCH"))
	if err != nil {
		return false, nil
	}
	packages, loads, ok := loadShared(opts, platform)
	if !ok {
		return false, nil
	}
	type selected struct {
		one   fileOptions
		l     loaded
		index int // in the test module; -1 when the package does not run
	}
	runs := make([]selected, len(packages))
	var built []stage0front.Analysis
	refused := false
	for i, l := range loads {
		a := l.analysis
		one := opts
		one.file = packages[i].Dir
		if !l.result.Checked {
			// Its module's judgment refused it (loadShared): it is
			// reported where it runs, and built into no binary.
			runs[i] = selected{one: one, l: l, index: -1}
			refused = true
			continue
		}
		run, err := module.select_(&one, l)
		if err != nil {
			return true, err
		}
		runs[i] = selected{one: one, l: l, index: -1}
		if run {
			runs[i].index = len(built)
			built = append(built, a)
		}
	}
	if len(built) == 0 && !refused {
		return true, fmt.Errorf("no law %s in selected packages (--law)", module.law)
	}
	dir, err := os.MkdirTemp("", "ergo-test-")
	if err != nil {
		return true, err
	}
	defer os.RemoveAll(dir)
	binary := filepath.Join(dir, "module.test")
	root, err := build.DefaultRoot()
	if err != nil {
		return true, err
	}
	tc, err := buildAction(opts)
	if err != nil {
		return true, err
	}
	// When the store holds every package's own test binary (an earlier
	// `ergo test ./...` linked them), each package runs its own and
	// nothing is built (TEQ); otherwise the module's one binary is built.
	own := make([]string, len(runs))
	stored := true
	for i, r := range runs {
		if stored && r.index >= 0 {
			own[i], stored = storedTestBinary(opts, r.l, filepath.Join(dir, strconv.Itoa(i)+".test"), root, tc)
		}
	}
	if !stored {
		// A failed build is reported by the packages' own builds, each
		// where it belongs, so its output is kept back but for one line
		// saying the packages are tested alone (sharedFallback).
		var held bytes.Buffer
		if _, err := stage0front.BuildTests(built, stage0front.BuildRequest{
			Output:     binary,
			Cache:      build.Cache{Root: root},
			Toolchain:  tc,
			IR:         irLowering(tc),
			NoFallback: fallbackOff(opts),
			Stderr:     &held,
		}); err != nil {
			return sharedFallback(os.Stderr, os.Getenv(SharedFallbackVariable) == "fail", err, held.String())
		}
	}
	stage.Add(stage.SharedTestModules, 1)
	targets := make([]testTarget, len(runs))
	for i, p := range packages {
		targets[i] = testTarget{label: p.Path, dir: p.Dir, modRoot: p.Root, timingKey: p.Path}
	}
	// The packages run at once, but each package alone stops the run at
	// the first defect, so a package's receipt appears only once every
	// package before it ended without one: a run writes it under a pending
	// name beside it, and publishReceipts renames them in order.
	finals := make([]string, len(runs))
	for i := range runs {
		if final := runs[i].one.receipt; final != "" {
			finals[i] = final
			runs[i].one.receipt = pendingReceipt(final)
		}
	}
	outcomes := runTargetsParallel(targets, effectiveJobs(opts.sharding), TestTimings{}, func(i int, outW, errW io.Writer) error {
		r := runs[i]
		if r.index < 0 && r.l.result.Checked {
			return nil
		}
		if !r.l.result.Checked {
			return refuseUncheckedIO(r.l, r.one, outW, errW)
		}
		one := r.one
		if one.filter != "" || one.skip != "" {
			selOpts, runPkg, matched, ferr := resolveTestSelection(one, r.l)
			if ferr != nil {
				return invalidInvocation(ferr)
			}
			if selOpts.filter != "" && !matched {
				return errTargetFilteredOut
			}
			if !runPkg {
				return emptyTestRun(selOpts, r.l.result.Revision, outW, errW)
			}
			one = selOpts
		}
		if !stored {
			return runTestBinaryIO(one, r.l, tc, binary, []string{lower.TestPackageFlag, strconv.Itoa(r.index)}, outW, errW, nil)
		}
		if own[i] == "" {
			err := emptyTestRun(one, r.l.result.Revision, outW, errW)
			if err == nil && one.law == "" && one.skipLaw == "" && one.run == "" && one.filter == "" && one.skip == "" && one.selectNames == "" && !one.explore {
				err = writeLedgerIO(one, r.l, outW, errW)
			}
			return err
		}
		return runTestBinaryIO(one, r.l, tc, own[i], nil, outW, errW, nil)
	})
	markBodyDefects(outcomes)
	if err := publishReceipts(finals, outcomes); err != nil {
		return true, err
	}
	if err := aggregateOutcomes(targets, outcomes, true, os.Stdout, os.Stderr); err != nil {
		return true, err
	}
	if opts.filter != "" && len(runs) > 0 {
		anyMatched := false
		for _, o := range outcomes {
			if !errors.Is(o.err, errTargetFilteredOut) {
				anyMatched = true
				break
			}
		}
		if !anyMatched {
			return true, fmt.Errorf("no test or law matches --filter %q in selected packages", opts.filter)
		}
	}
	return true, nil
}

// storedTestBinary places the package l's own test binary at output from
// the store, built as its `ergo test` builds it (testLoadedPackage: the
// same emissionRequest, so the same key) but with Toolchain.Stored: no
// lowering, compile, link or go command runs.
// It reports false when the store lacks any part; a package with nothing
// to test has no binary, and its path is "" (emptyTestRun runs it).
func storedTestBinary(opts fileOptions, l loaded, output, root string, tc build.Toolchain) (string, bool) {
	if nothingToTest(l.analysis.Root().Package) {
		return "", true
	}
	tc.Stored = true
	req := emissionRequest(opts, l, build.ModeTest)
	req.Output, req.Cache, req.Toolchain, req.Stderr = output, build.Cache{Root: root}, tc, io.Discard
	_, err := stage0front.Build(l.analysis, req)
	return output, err == nil
}

// SharedFallbackVariable, set to "fail", makes a fallback of `ergo test
// DIR/...` from its module test binary to each package alone an error. The
// tests (internal/testinputs) and the gate set it: there a fallback is a
// bug of the shared build, which per-package builds would hide.
const SharedFallbackVariable = "ERGO_SHARED_FALLBACK"

// sharedFallback reports that the module test binary did not build: once
// on stderr, with the go error's first line, and in the stage report
// (shared_fallbacks). Each package is then tested alone (shared false),
// unless strict (SharedFallbackVariable is "fail"): then the run fails.
func sharedFallback(stderr io.Writer, strict bool, err error, output string) (shared bool, _ error) {
	stage.Add(stage.SharedFallbacks, 1)
	first := err.Error()
	for line := range strings.Lines(output) {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			first = line
			break
		}
	}
	if strict {
		return true, fmt.Errorf("the module's test binary did not build (%s=fail): %s", SharedFallbackVariable, first)
	}
	fmt.Fprintf(stderr, "ergo test: the module's test binary did not build, so each package is tested alone: %s\n", first)
	return false, nil
}

// replayModuleVerdict prints a stored `ergo test ./...` verdict: each
// package's line and its replayed result.
func replayModuleVerdict(opts fileOptions, data []byte) error {
	var verdicts []moduleVerdict
	if err := json.Unmarshal(data, &verdicts); err != nil {
		return fmt.Errorf("test result cache: %w", err)
	}
	failed := false
	for _, v := range verdicts {
		fmt.Fprintf(os.Stdout, "package %s\n", v.Path)
		if v.Result == nil {
			if err := emptyTestRun(opts, "", os.Stdout, os.Stderr); err != nil {
				return err
			}
			continue
		}
		// An unexpected skip fails its package and the run, as a live
		// run's does (packageOutcome); the other packages still replay.
		stop, fail := packageOutcome(v.Path, replayTestResult(v.Result, opts.file, os.Stdout, os.Stderr))
		if stop != nil {
			return stop
		}
		failed = failed || fail
	}
	if failed {
		return exitStatusError{code: 1, handled: true}
	}
	return nil
}

// loadPackageThrough is load reading through fsys (a warm request's
// Recorder); nil reads the host.
func loadPackageThrough(fsys stage0front.FS, path, target string) (loaded, error) {
	platform, err := platformOf("", false, os.Getenv("GOOS"), os.Getenv("GOARCH"))
	if err != nil {
		return loaded{}, err
	}
	return loadThrough(fsys, path, target, platform)
}

// recursiveCommand retains each package command's flags and result. A normal
// test/check failure does not hide later packages. A defect or signal stops
// the run: the existing test command's stronger exit status is preserved.
// fsys, when not nil, is the file system discovery reads through (a warm
// request's Recorder).
func recursiveCommand(opts fileOptions, fsys stage0front.FS, run func(fileOptions) error) error {
	packages, err := stage0front.DiscoverPackagesThrough(fsys, filepath.Dir(filepath.Clean(opts.file)))
	if err != nil {
		return invalidInvocation(err)
	}
	failed := false
	for _, pkg := range packages {
		one := opts
		one.file = pkg.Dir
		if opts.command == "test" {
			fmt.Fprintf(os.Stdout, "package %s\n", pkg.Path)
		}
		stop, fail := packageOutcome(pkg.Path, run(one))
		if stop != nil {
			return stop
		}
		if fail {
			failed = true
		}
	}
	if failed {
		return exitStatusError{code: 1, handled: true}
	}
	return nil
}

// packageOutcome reads one package command's error: stop is the error that
// ends the whole run (a defect, a signal, a usage error), and failed a
// failure that the run reports at its end, printed here.
func packageOutcome(path string, err error) (stop error, failed bool) {
	return packageOutcomeIO(path, err, os.Stderr)
}

// stopsRun reports whether a package's error ends the whole run: a defect
// while the package initializes, a signal (an exit status other than 1 and
// a body defect's 2), or a usage error. A defect in a test's or law's body
// fails only that obligation, and the run goes on (docs/decisions.md
// 2026-12-06): its package's exit is a bodyDefectExit.
func stopsRun(err error) bool {
	switch e := err.(type) {
	case bodyDefectExit:
		return false
	case exitStatusError:
		return e.code != 1
	case usageError:
		return true
	}
	return false
}

// bodyDefectExit is a package whose run exited 2 after it printed its
// summary: a defect in a test's or law's body, which fails that obligation
// and lets the package's run finish. A defect while the package
// initializes exits before the summary, and that exit stops the module run.
type bodyDefectExit struct{ exitStatusError }

// markBodyDefects rewrites each outcome whose exit is 2 and whose output
// reached the run's summary as a bodyDefectExit, the one fact the test
// binary prints by construction when it finishes its list. The rest of the
// module run then goes on past it and still exits 2.
func markBodyDefects(outcomes []targetOutcome) {
	for i := range outcomes {
		e, ok := outcomes[i].err.(exitStatusError)
		if !ok || e.code != 2 || !reachedSummary(outcomes[i].stdout.Bytes()) {
			continue
		}
		outcomes[i].err = bodyDefectExit{e}
	}
}

// reachedSummary reports whether a test binary's output ends with the run
// summary ("PASS (" or "FAIL (") it writes after its last obligation.
func reachedSummary(out []byte) bool {
	last := bytes.TrimRight(out, "\n")
	if i := bytes.LastIndexByte(last, '\n'); i >= 0 {
		last = last[i+1:]
	}
	return bytes.HasPrefix(last, []byte("PASS (")) || bytes.HasPrefix(last, []byte("FAIL ("))
}

// failureCode is the exit status a failed package's error names, 1 when it
// names none: a body defect keeps its 2 while the run goes on.
func failureCode(err error) int {
	switch e := err.(type) {
	case bodyDefectExit:
		return e.code
	case exitStatusError:
		return e.code
	}
	return 1
}

// pendingReceipt is the name a shared run writes the receipt final under
// until publishReceipts places it.
func pendingReceipt(final string) string {
	return final + ".pending-" + strconv.Itoa(os.Getpid())
}

// publishReceipts renames each package's pending receipt to its final
// name in the run's order, up to the package that stops the run, and
// removes the pending receipts after it: what each package alone, in
// order, stopping at the first package-init defect, leaves. A package that
// wrote no receipt leaves its final name as it was.
func publishReceipts(finals []string, outcomes []targetOutcome) error {
	stopped := false
	var first error
	for i, final := range finals {
		if final != "" {
			pending := pendingReceipt(final)
			var err error
			if stopped {
				err = os.Remove(pending)
			} else {
				err = os.Rename(pending, final)
			}
			if err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
				first = err
			}
		}
		if !errors.Is(outcomes[i].err, errTargetFilteredOut) && stopsRun(outcomes[i].err) {
			stopped = true
		}
	}
	return first
}

func packageOutcomeIO(path string, err error, stderr io.Writer) (stop error, failed bool) {
	if err == nil {
		return nil, false
	}
	if stopsRun(err) {
		return err, false
	}
	switch e := err.(type) {
	case bodyDefectExit:
		// Its FAIL line and error line are already printed with the run.
	case exitStatusError:
		if !e.handled && e.message != "" {
			fmt.Fprintln(stderr, e.message)
		}
	default:
		fmt.Fprintf(stderr, "%s: %v\n", path, err)
	}
	return nil, true
}
