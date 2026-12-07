package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/cevr/ergo/internal/receipt"
	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/testplan"
	"github.com/cevr/ergo/internal/stage0front"
)

// stdTargetPrefix spells a std package as ergo test's target: `ergo test
// std:rand` builds std rand's own laws and tests, the package checked as
// std is (stage0front.CheckStd), into a test binary and runs it, as `ergo
// test DIR` runs a user package's (NATIVE-LAWS slice 2). A std folder does
// not check as a folder: its declarations need std's authority (S108).
const stdTargetPrefix = "std:"

// isStdTarget reports whether target spells a std package (stdTargetPrefix).
func isStdTarget(target string) bool { return strings.HasPrefix(target, stdTargetPrefix) }

// stdSkipsExit judges native std skips against the shipped list, not any
// expected-skips file from the checkout.
func stdSkipsExit(stdout []byte, root testplan.NativeRoot) error {
	listed, err := stdlib.TestReds()
	if err != nil {
		return err
	}
	unexpected := unlistedStdSkips(stdout, root, listed)
	if len(unexpected) == 0 {
		return nil
	}
	return exitStatusError{code: 1, message: fmt.Sprintf("FAIL: %d unexpected skips in std:%s; see %s\n    %s",
		len(unexpected), root.Path, stdlib.TestRedPath, strings.Join(unexpected, "\n    "))}
}

func unlistedStdSkips(stdout []byte, root testplan.NativeRoot, listed map[string]stdlib.TestRed) []string {
	passed := passedStdLaws(stdout)
	var unexpected []string
	for line := range strings.SplitSeq(string(stdout), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasSuffix(line, ": --skip-law") || isCoveredHostRowSkip(line, passed) {
			continue
		}
		name, missing := stdlib.NativeMissingLaw(line)
		if missing && (root.Required || strings.HasPrefix(line, "skip ")) {
			red := listed[root.Path+" "+name]
			if red.Class == stdlib.NativeSkipClass && red.Why == line {
				continue
			}
		} else if !strings.HasPrefix(line, "skip ") {
			continue
		}
		unexpected = append(unexpected, line)
	}
	return unexpected
}

func passedStdLaws(stdout []byte) map[string]bool {
	out := map[string]bool{}
	for line := range strings.SplitSeq(string(stdout), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "ok law ")
		if !ok {
			continue
		}
		law, _, _ := strings.Cut(rest, " ")
		if law != "" {
			out[law] = true
		}
	}
	return out
}

func isCoveredHostRowSkip(line string, passed map[string]bool) bool {
	rest, ok := strings.CutPrefix(line, "skip law ")
	if !ok {
		return false
	}
	subject, reason, ok := strings.Cut(rest, ": ")
	if !ok {
		return false
	}
	law, _, hasFor := strings.Cut(subject, " for ")
	if !hasFor || !passed[law] {
		return false
	}
	return strings.HasPrefix(reason, "building ") &&
		strings.HasSuffix(reason, " reads the host and requires Ambient, which a law case does not hold (HOST-ROW)")
}

// stdTestPackage is `ergo test std:PKG ...`: each std package in the order
// given. The run is always native and never cached: std's verdicts are the
// compiler's own, so no evaluated answer and no stored result stands in for
// a run. It writes no ledger: std's ledger is compiled in (stdlib.Ledger)
// and no folder holds one.
func stdTestPackage(opts fileOptions) error {
	if opts.explore || opts.search.mode != "" || opts.emitted || recursivePattern(opts.file) {
		return invalidInvocation(fmt.Errorf("ergo test %s: a std package takes no --explore, --emitted or pattern", opts.file))
	}
	return stdTestTargets(opts, stdTestOne)
}

// stdTestTargets runs run on each std target in the order given, and returns
// the first failure after every target has run, as manyTestCommand does for
// file and folder targets: one bad package does not hide the next one's
// verdict, and the invocation still exits non-zero.
func stdTestTargets(opts fileOptions, run func(fileOptions) error) error {
	var first error
	for _, target := range append([]string{opts.file}, opts.more...) {
		one := opts
		one.file, one.more = target, nil
		if err := run(one); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// stdTestOne runs `ergo test std:PKG` for the one std package opts names.
func stdTestOne(opts fileOptions) error {
	opts.native, opts.uncached = true, true
	l, err := loadStd(opts.file, opts.target)
	if err != nil {
		return err
	}
	if !l.result.Checked {
		return refuseUnchecked(l, opts)
	}
	return testLoadedPackage(opts, l, nil)
}

// severalTargetsOrStd is severalTargets for a command given more than one
// target, except that `ergo test std:a std:b` names several std packages:
// severalTargets' file and folder rule wants the .ergo extension a std
// target never carries. A std target mixes with no file, folder or pattern
// target, and an option that picks one law, test or receipt takes one
// target.
func severalTargetsOrStd(command string, opts fileOptions, targets []string) error {
	anyStd, allStd := false, true
	for _, t := range targets {
		if isStdTarget(t) {
			anyStd = true
		} else {
			allStd = false
		}
	}
	switch {
	case anyStd && !allStd:
		return fmt.Errorf("incorrect arguments for %s: a std:PKG target mixes with no file, folder or pattern target", command)
	case !allStd || command != "test":
		return severalTargets(command, opts, targets)
	case opts.law != "" || opts.skipLaw != "":
		return fmt.Errorf("incorrect arguments for test: --law and --skip-law take one target")
	case opts.run != "" && !opts.mutants:
		return fmt.Errorf("incorrect arguments for test: --run takes one target")
	case opts.receipt != "":
		return fmt.Errorf("incorrect arguments for test: --receipt takes one target")
	case opts.emitted:
		return fmt.Errorf("incorrect arguments for test: --emitted takes one target")
	case opts.explore || opts.search.mode != "":
		return fmt.Errorf("incorrect arguments for test: --explore takes one target")
	}
	seen := map[string]bool{}
	for _, t := range targets {
		if seen[t] {
			return fmt.Errorf("incorrect arguments for test: %s is named twice", t)
		}
		seen[t] = true
	}
	return nil
}

// loadStd is the loaded std package spelled std:PKG. Its source is named
// /std/PKG, which no file is: diagnostics and //line directives name the
// package's files under it.
func loadStd(spelled, target string) (loaded, error) {
	importPath := strings.TrimPrefix(spelled, stdTargetPrefix)
	analysis, plan, err := stage0front.CheckStd(importPath)
	if err != nil {
		return loaded{}, fmt.Errorf("%s: %w", spelled, err)
	}
	admitted := path.Join("/std", importPath)
	uri, err := report.FileURI(admitted)
	if err != nil {
		return loaded{}, err
	}
	return loaded{
		source:   receipt.Unfiled(spelled, admitted),
		name:     path.Base(importPath),
		snapshot: report.SourceSnapshot{URI: uri, Origin: "std", Files: analysis.Files()},
		analysis: analysis,
		result:   analysis.Result(analysis.Text(), target),
		stdTest:  plan,
	}, nil
}
