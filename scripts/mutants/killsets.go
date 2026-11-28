package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// The kill sets (-killsets): with schemata, a run with every named test of
// a ledger's folded rows run on each row whose site the test reaches, not
// only until the first kill, writes beside the ledger, for each test, the
// rows it killed and those it ran on and did not kill
// (testdata/killsets.json, derived). Two tests with the same non-empty
// set, or one whose set is a strict subset of another's, are duplicates
// by behaviour whatever their text (SIMPLIFY-SURVEY unit 8, tier c): the
// file lists both, for a lint to report.
//
// Only what the tree judged beyond doubt is in a set: a row the tree did
// not fold, a run that timed out or failed without reaching the row's
// site, and a row the isolated path killed though no run on the tree did,
// are listed as unjudged with the reason, and in no test's set.

// killSetsVersion names killsets.json's format.
const killSetsVersion = "killsets-v1"

// A test's outcome on one row of the tree.
const (
	killKilled = "killed"
	killPassed = "passed"
	killDoubt  = "doubt"
)

// killSets is what each test did on each row of one run.
type killSets struct {
	mu       sync.Mutex
	rows     map[string]map[string]string // row -> test -> outcome
	unjudged map[string]string            // row -> why
}

func (t *schemaTree) record(row string, outcomes map[string]string) {
	t.kills.mu.Lock()
	defer t.kills.mu.Unlock()
	if t.kills.rows == nil {
		t.kills.rows = map[string]map[string]string{}
	}
	t.kills.rows[row] = outcomes
}

func (t *schemaTree) unjudged(row, why string) {
	t.kills.mu.Lock()
	defer t.kills.mu.Unlock()
	if t.kills.unjudged == nil {
		t.kills.unjudged = map[string]string{}
	}
	t.kills.unjudged[row] = why
}

// KillSetFile is killsets.json.
type KillSetFile struct {
	About    string        `json:"about"`
	Version  string        `json:"version"`
	Tests    []TestKills   `json:"tests"`
	Unjudged []UnjudgedRow `json:"unjudged,omitempty"`
	// Same are the groups of tests with one non-empty kill set; Subsets
	// the tests whose non-empty set is a strict subset of another's.
	Same    [][]string   `json:"same,omitempty"`
	Subsets []KillSubset `json:"subsets,omitempty"`
}

// TestKills is one test's rows: those it killed and those it ran on and
// did not kill.
type TestKills struct {
	Test   string   `json:"test"`
	Killed []string `json:"killed"`
	Passed []string `json:"passed,omitempty"`
}

// UnjudgedRow is a row in no set, with why.
type UnjudgedRow struct {
	Name string `json:"name"`
	Why  string `json:"why"`
}

// KillSubset says the kill set of Test is a strict subset of Of's.
type KillSubset struct {
	Test string `json:"test"`
	Of   string `json:"of"`
}

// killSetsPath is the kill-set file beside the ledger at ledger.
func killSetsPath(ledger string) string {
	return filepath.Join(filepath.Dir(ledger), "killsets.json")
}

// writeKillSets writes each ledger's kill sets from the run's tree.
func (e *engine) writeKillSets(items []item, results []Result) error {
	t := e.schema
	if !e.cfg.KillSets || t == nil {
		return nil
	}
	byLedger := map[string][]int{}
	var ledgers []string
	for i, it := range items {
		if _, ok := byLedger[it.ledger]; !ok {
			ledgers = append(ledgers, it.ledger)
		}
		byLedger[it.ledger] = append(byLedger[it.ledger], i)
	}
	for _, ledger := range ledgers {
		f := killSetsOf(t, items, results, byLedger[ledger])
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(f); err != nil {
			return err
		}
		if err := os.WriteFile(killSetsPath(ledger), b.Bytes(), 0o644); err != nil {
			return err
		}
	}
	return nil
}

func killSetsOf(t *schemaTree, items []item, results []Result, at []int) KillSetFile {
	t.kills.mu.Lock()
	defer t.kills.mu.Unlock()
	f := KillSetFile{
		About:   "Derived by `go run ./scripts/mutants -killsets` (kill sets, SIMPLIFY-SURVEY unit 8 tier c): for each test, the rows of this ledger it killed on the schemata tree. Do not edit.",
		Version: killSetsVersion,
	}
	sets := map[string]*TestKills{}
	for _, i := range at {
		name := items[i].m.Name
		why, open := t.kills.unjudged[name]
		outcomes, judged := t.kills.rows[name]
		switch {
		case open:
		case !judged:
			why = orElse(t.isolated[name], "not judged on the schemata tree")
		case results[i].Status == Killed && !slices.Contains(mapValues(outcomes), killKilled):
			why = "the isolated run killed it and no run on the schemata tree did"
		case results[i].Status != Killed && slices.Contains(mapValues(outcomes), killKilled):
			why = "a run on the schemata tree killed it and the verdict is " + results[i].Status
		case slices.Contains(mapValues(outcomes), killDoubt):
			why = "a test's run on the schemata tree is in doubt (a timeout, or a failure that did not reach the site)"
		}
		if why != "" {
			f.Unjudged = append(f.Unjudged, UnjudgedRow{Name: name, Why: why})
			continue
		}
		for test, outcome := range outcomes {
			s := sets[test]
			if s == nil {
				s = &TestKills{Test: test, Killed: []string{}}
				sets[test] = s
			}
			if outcome == killKilled {
				s.Killed = append(s.Killed, name)
			} else {
				s.Passed = append(s.Passed, name)
			}
		}
	}
	for _, s := range sets {
		slices.Sort(s.Killed)
		slices.Sort(s.Passed)
		f.Tests = append(f.Tests, *s)
	}
	slices.SortFunc(f.Tests, func(a, b TestKills) int { return strings.Compare(a.Test, b.Test) })
	f.Same, f.Subsets = killFindings(f.Tests)
	return f
}

// killFindings are the groups of tests with the same non-empty kill set
// and the strict subsets among the non-empty sets.
func killFindings(tests []TestKills) ([][]string, []KillSubset) {
	groups := map[string][]string{}
	var keys []string
	for _, t := range tests {
		if len(t.Killed) == 0 {
			continue
		}
		k := strings.Join(t.Killed, "\x00")
		if _, ok := groups[k]; !ok {
			keys = append(keys, k)
		}
		groups[k] = append(groups[k], t.Test)
	}
	slices.Sort(keys)
	var same [][]string
	for _, k := range keys {
		if len(groups[k]) > 1 {
			same = append(same, groups[k])
		}
	}
	var subsets []KillSubset
	for _, a := range tests {
		for _, b := range tests {
			if len(a.Killed) > 0 && len(a.Killed) < len(b.Killed) && subsetOf(a.Killed, b.Killed) {
				subsets = append(subsets, KillSubset{Test: a.Test, Of: b.Test})
			}
		}
	}
	return same, subsets
}

func subsetOf(a, b []string) bool {
	for _, x := range a {
		if !slices.Contains(b, x) {
			return false
		}
	}
	return true
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
