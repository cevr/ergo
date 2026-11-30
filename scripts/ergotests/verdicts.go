package main

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/eval"
)

// licenceResults runs the licence run of each rewrite law pkg declares or
// claims (check.Package.FunctionRewrites): the property run leaves a claim
// equation and a law with type parameters of its own to it (runtime.md,
// Laws 9), so without it such a law has no verdict. validated is passed,
// refuted refuted, tested (it did not reach every class) incomplete and
// skipped skipped.
func licenceResults(pkg *check.Package) ([]eval.Result, error) {
	var out []eval.Result
	for _, law := range pkg.FunctionRewrites() {
		l, err := eval.LicenceRun(pkg, law, eval.LicenceBudget(), nil, nil)
		if err != nil {
			return nil, err
		}
		status := map[string]eval.Status{"validated": eval.Passed, "refuted": eval.Refuted, "tested": eval.Incomplete, "skipped": eval.Skipped}[l.Verdict]
		if status == "" {
			return nil, fmt.Errorf("licence run of %s: verdict %q", l.Name, l.Verdict)
		}
		out = append(out, eval.Result{Name: l.Name, Status: status, Reason: l.Reason})
	}
	return out, nil
}

// withLicences is results with lic added, less the property run's skip of
// each law a licence run judged: that skip only says the licence run
// decides it (check.Law.Unrun), so it is no verdict of its own.
func withLicences(results, lic []eval.Result) []eval.Result {
	judged := map[string]bool{}
	for _, r := range lic {
		judged[r.Name] = true
		if law, ok := lawOf(r.Name); ok {
			judged["law "+law] = true
		}
	}
	var out []eval.Result
	for _, r := range results {
		if r.Status == eval.Skipped && judged[r.Name] {
			continue
		}
		out = append(out, r)
	}
	return append(out, lic...)
}

// lawTitle is a law's name as a result names it in its own package: T.L
// for a member law of T (an operation type or a machine), else L.
func lawTitle(l *check.Law) string {
	switch {
	case l.Owner != nil:
		return l.Owner.Name + "." + l.Name
	case l.Machine != nil:
		return l.Machine.Name + "." + l.Name
	}
	return l.Name
}

// verdicts holds, over a run of several packages, each declared law and
// the statuses its results gave it, so that a law no run judged is named,
// never passed by silence.
type verdicts struct {
	declared map[string]string // "path L" -> the package's name
	got      map[string][]eval.Status
}

func newVerdicts() *verdicts {
	return &verdicts{declared: map[string]string{}, got: map[string][]eval.Status{}}
}

// add records pkg's laws and the results of its run. A result named
// "law q.T.L" ran a member law another package q declares, in a provider
// package; it counts for every declared q's T.L.
func (v *verdicts) add(pkg *check.Package, results []eval.Result) {
	for _, l := range pkg.Laws {
		if l.Pkg == pkg {
			v.declared[pkg.Path+" "+lawTitle(l)] = pkg.Name
		}
	}
	for _, r := range results {
		law, ok := lawOf(r.Name)
		if !ok {
			continue
		}
		if q, member, ok := strings.Cut(law, "."); ok && strings.Contains(member, ".") {
			v.credit(q, member, r.Status)
			continue
		}
		v.got[pkg.Path+" "+law] = append(v.got[pkg.Path+" "+law], r.Status)
	}
}

func (v *verdicts) credit(q, law string, s eval.Status) {
	for key, name := range v.declared {
		if name == q && strings.HasSuffix(key, " "+law) {
			v.got[key] = append(v.got[key], s)
		}
	}
}

// report names each declared law with no verdict at all, which fails the
// run, and each the evaluated tier only skipped or cut short (no verdict
// from the evaluated tier: the compiled tier, ergo test, decides it),
// which it lists. It returns whether every law has a verdict.
func (v *verdicts) report(w io.Writer) bool {
	keys := make([]string, 0, len(v.declared))
	for k := range v.declared {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	none, open := 0, 0
	for _, k := range keys {
		st := v.got[k]
		switch {
		case len(st) == 0:
			none++
			fmt.Fprintf(w, "FAIL %s has no verdict: no run ran it or refuted it\n", k)
		case !slices.ContainsFunc(st, func(s eval.Status) bool { return s == eval.Passed || s == eval.Refuted || s == eval.Defect }):
			open++
			fmt.Fprintf(w, "no verdict from the evaluated tier: %s (%s)\n", k, st[0])
		}
	}
	fmt.Fprintf(w, "laws: %d; with no verdict: %d; with no verdict from the evaluated tier: %d\n", len(keys), none, open)
	return none == 0
}
