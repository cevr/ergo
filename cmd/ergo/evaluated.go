package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0front"
)

// evaluatedTestRun answers a package's `ergo test` from the check-time
// evaluator (tier 1, TESTSPEED FT1): no lowering, no Go build and no
// process. It prints what the native test binary would, each verdict line
// marked " (evaluated)", and returns the native runner's exit: 1 with its
// error line when an obligation failed. A passing run writes the law
// ledger as a passing native run does.
//
// A run that selects one law (--law) or one test or law (--run) goes
// through the same tiers as the whole run, so the replay line ergo check
// prints for an obligation it refuted runs the route that refuted it,
// under the same schedule (a case's schedule seed is the run's seed, the
// obligation's name and the case's number). A selected run writes no
// ledger and no stored case: it is a part of the package's run. Its pass is
// still its own request's warm answer, as a selected native pass is.
//
// answered is false, and nothing is printed, when tier 2 must answer: with
// --native, -work or --debug (which name or keep what a build writes),
// --receipt, --explore (a schedule search or replay included), --skip-law,
// --filter, --skip or a --select list, or when the evaluator does not decide
// every obligation the run selects (stage0front.EvaluateTests).
func evaluatedTestRun(opts fileOptions, l loaded, stdout, stderr io.Writer, keep func([]byte)) (answered bool, err error) {
	if opts.native || opts.work || opts.debug || opts.receipt != "" || opts.explore || opts.search.mode != "" ||
		opts.skipLaw != "" || opts.filter != "" || opts.skip != "" || opts.selectNames != "" {
		return false, nil
	}
	seed, states := uint64(1), 0
	if opts.seed != "" {
		seed, _ = strconv.ParseUint(opts.seed, 10, 64)
	}
	if opts.states != "" {
		states, _ = strconv.Atoi(opts.states)
	}
	store := lawStore()
	defer boundLaws(store)
	root := l.analysis.Root()
	storedCases, err := loadStoredCasesForPkg(opts.file, root.Path, root.Package)
	if err != nil {
		return true, err
	}
	selected := opts.law != "" || opts.run != ""
	var answer stage0front.TestAnswer
	var ok bool
	if !selected {
		answer, ok = l.analysis.EvaluateTestsWithCases(seed, states, l.source.Admitted(), opts.file, store, pinnedToolchain(opts.platform), storedCases, false)
	} else {
		answer, ok = l.analysis.EvaluateTestsSelected(seed, states, l.source.Admitted(), opts.file, store, pinnedToolchain(opts.platform), storedCases, func(name string) bool {
			return selectsLine(opts.law, opts.run, name)
		})
	}
	if !ok {
		return false, nil
	}
	if _, err := io.WriteString(stdout, answer.Stdout); err != nil {
		return true, err
	}
	if !selected && (len(answer.RefutedTapes) > 0 || len(answer.PassedStored) > 0) {
		ledgerWriteMu.Lock()
		_, _, rerr := updateCasesStore(opts.file, root.Path, root.Package, answer.RefutedTapes, answer.PassedStored, false)
		ledgerWriteMu.Unlock()
		if rerr != nil {
			fmt.Fprintf(stderr, "ergo.cases: %v\n", rerr)
		}
	}
	if answer.Exit != 0 {
		_, _ = io.WriteString(stderr, answer.Stderr)
		return true, exitStatusError{code: answer.Exit, handled: true}
	}
	if !selected {
		if err := writeLedgerIO(opts, l, stdout, stderr); err != nil {
			return true, err
		}
	}
	// A passing answer is kept as the warm answer, as a native pass is; a
	// selected run's under its own request's key, which names the selection.
	// Its replay counts the obligations it decided as stored, as a native
	// pass's does (FT0's counter).
	var result testResult
	result.stdout.WriteString(answer.Stdout)
	result.obligations = nativeObligations(l.analysis.Root().Package, opts)
	if keep != nil {
		keep(result.encode())
	}
	return true, nil
}

// tierDisagreement runs the selection the evaluator failed on the compiled
// route too, and says so on errW when that route passes it: the two tiers
// disagree, so one of them is wrong (an ergo defect), or the compiled run
// did not take the interleaving the evaluator's schedule took. A compiled
// run that fails, or cannot build, agrees or says nothing new.
func tierDisagreement(opts fileOptions, l loaded, errW io.Writer) {
	native := opts
	native.native = true
	if testRunIO(native, l, io.Discard, io.Discard, nil) != nil {
		return
	}
	what := "--law " + opts.law
	if opts.law == "" {
		what = "--run " + opts.run
	}
	fmt.Fprintf(errW, "ergo test: the tiers disagree on %s: the check-time evaluator fails it, the compiled test binary passes it; one of them is wrong (an ergo defect), or the compiled run did not take the evaluator's interleaving: search its schedules with ergo test %s %s --explore dfs\n", what, l.source.String(), what)
}

// selectsLine reports whether the verdict line name runs under --law law
// and --run run, as the test binary selects: --law runs every run of the
// law of that title and no test, --run the one test or law of that name
// (a law by its title).
func selectsLine(law, run, name string) bool {
	title, isLaw := strings.CutPrefix(name, "law ")
	if isLaw {
		title, _, _ = strings.Cut(title, " ")
	}
	if law != "" && (!isLaw || title != law) {
		return false
	}
	return run == "" || title == run
}
