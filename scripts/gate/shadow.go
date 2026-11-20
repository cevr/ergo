package main

import (
	"bufio"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// Shadow mode (CI-SELECT CS-SHADOW, spec §5.2). At each round, full and
// merge gate, the gate writes one line per test into shadowFile in the
// gate cache: the run, head and base, the package and test, whether the
// round tier's selector selects it and why, the model's score and rank,
// and the verdict and seconds the run saw. The run itself is not changed:
// a round gate logs the selection it ran (the skipped tests too, with no
// verdict), and a full or merge gate, which runs every test, logs the
// selection the round tier would have made against the same base beside
// each verdict, so a full run measures the selector for free. There is no
// model yet (the tn1 scorer is its own unit, spec §5.3): score and rank
// are null, and selection never reads them. `-shadow-report` prints the
// three rates from the file. Reverse by deleting this file's callers: no
// selection reads the log.

// shadowFile is the shadow log's name in the gate cache.
const shadowFile = "shadow.jsonl"

// shadowRow is one line of the shadow log.
type shadowRow struct {
	// Run names one gate run: its start, RFC 3339 with nanoseconds.
	Run      string `json:"run"`
	Tier     string `json:"tier"`
	Head     string `json:"head"`
	Base     string `json:"base"`
	Package  string `json:"package"`
	Test     string `json:"test"`
	Selected bool   `json:"selected"`
	Reason   string `json:"reason"`
	// Score and Rank are the model's; null until a scorer exists.
	Score *int `json:"score"`
	Rank  *int `json:"rank"`
	// Verdict is "pass", "fail" or "skip", or empty for a test the run did
	// not run (a round gate's skipped test).
	Verdict string `json:"verdict"`
	// Seconds is the test's wall time in the run (testWallSeconds), null
	// when it did not run. A test shares its process with its package's
	// other tests, so its own CPU time is not observable here.
	Seconds *float64 `json:"seconds"`
}

// shadowLog writes a run's rows. choose is the round tier's selector
// against base; picks keeps the selection a round gate ran, by package
// import path, and a full or merge gate asks choose when a package's
// verdicts arrive (packages names the module's test packages).
type shadowLog struct {
	path       string
	run, tier  string
	head, base string
	choose     selector
	packages   func() map[string]testPackage
	mu         sync.Mutex
	picks      map[string]shadowPick
	writeErr   error
}

// shadowPick is a package's selection as the log reads it: every test
// (all, the reason), else the selected tests with their reasons.
type shadowPick struct {
	all      string
	selected map[string]string
}

// newShadowLog is the shadow log of a gate run of tier in cacheDir, or
// nil when there is no cache.
func newShadowLog(cacheDir, root, tier, base string, started time.Time, choose selector) *shadowLog {
	if cacheDir == "" || choose == nil {
		return nil
	}
	head, _ := gitText(root, "rev-parse", "HEAD")
	var once sync.Once
	var byPath map[string]testPackage
	return &shadowLog{
		path: filepath.Join(cacheDir, shadowFile), run: started.UTC().Format(time.RFC3339Nano), tier: tier,
		head: head, base: base, choose: choose, picks: map[string]shadowPick{},
		packages: func() map[string]testPackage {
			once.Do(func() {
				byPath = map[string]testPackage{}
				packages, _, err := testPackages(root)
				if err != nil {
					return
				}
				for _, p := range packages {
					byPath[p.importPath] = p
				}
			})
			return byPath
		},
	}
}

// recording wraps a round gate's selector: each package's selection is
// kept for its verdicts, and its skipped tests are logged now, since they
// never run.
func (s *shadowLog) recording(choose selector) selector {
	return func(p testPackage, env, names []string) selection {
		chosen := choose(p, env, names)
		pick := shadowPick{all: chosen.all, selected: chosen.reasons}
		s.mu.Lock()
		s.picks[p.importPath] = pick
		s.mu.Unlock()
		var rows []shadowRow
		for _, name := range chosen.skip {
			rows = append(rows, s.row(p.importPath, name, pick))
		}
		s.write(rows)
		return chosen
	}
}

// row is the row of a test of the package at importPath under pick, with
// no verdict.
func (s *shadowLog) row(importPath, test string, pick shadowPick) shadowRow {
	r := shadowRow{Run: s.run, Tier: s.tier, Head: s.head, Base: s.base, Package: importPath, Test: test}
	switch {
	case pick.all != "":
		r.Selected, r.Reason = true, pick.all
	default:
		r.Reason, r.Selected = pick.selected[test]
		if !r.Selected {
			r.Reason = "skipped: the change reaches no block it ran and no file it read"
		}
	}
	return r
}

// observe logs the verdicts of a `go test -json` stream: each top-level
// test, with its package's selection (the one the round gate ran, else
// the selector's against the base).
func (s *shadowLog) observe(stream io.Reader) error {
	verdicts, err := testVerdicts(stream)
	if err != nil {
		return err
	}
	var rows []shadowRow
	for _, importPath := range sortedKeys(verdicts) {
		tests := verdicts[importPath]
		pick := s.pickFor(importPath, sortedKeys(tests))
		for _, name := range sortedKeys(tests) {
			v := tests[name]
			r := s.row(importPath, name, pick)
			r.Verdict, r.Seconds = v.verdict, &v.seconds
			rows = append(rows, r)
		}
	}
	s.write(rows)
	return nil
}

// pickFor is the package's selection: the round gate's, else choose's on
// names, the tests that ran.
func (s *shadowLog) pickFor(importPath string, names []string) shadowPick {
	s.mu.Lock()
	pick, ok := s.picks[importPath]
	s.mu.Unlock()
	if ok {
		return pick
	}
	p, ok := s.packages()[importPath]
	if !ok {
		return shadowPick{all: "the gate does not know the package (go list)"}
	}
	chosen := s.choose(p, stepEnvironment(), names)
	return shadowPick{all: chosen.all, selected: chosen.reasons}
}

// write appends rows to the log; the first error is kept and the log
// stops (the run is never changed by it).
func (s *shadowLog) write(rows []shadowRow) {
	if len(rows) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.writeErr != nil {
		return
	}
	var b strings.Builder
	for _, r := range rows {
		line, err := json.Marshal(r)
		if err != nil {
			s.writeErr = err
			return
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err == nil {
		_, err = f.WriteString(b.String())
		err = errors.Join(err, f.Close())
	}
	s.writeErr = err
}

// testVerdict is a top-level test's verdict and wall seconds.
type testVerdict struct {
	verdict string
	seconds float64
}

// testVerdicts are the top-level tests' verdicts of a `go test -json`
// stream, by package, with their wall seconds as testWallSeconds measures
// them.
func testVerdicts(stream io.Reader) (map[string]map[string]testVerdict, error) {
	out := map[string]map[string]testVerdict{}
	started := map[[2]string]time.Time{}
	err := eachTestEvent(stream, func(event testEvent) {
		if event.Test == "" || strings.Contains(event.Test, "/") {
			return
		}
		key := [2]string{event.Package, event.Test}
		switch event.Action {
		case "run", "cont":
			started[key] = event.Time
		case "pass", "fail", "skip":
			v := testVerdict{verdict: event.Action}
			if at, ok := started[key]; ok {
				v.seconds = math.Round(event.Time.Sub(at).Seconds()*100) / 100
			}
			if out[event.Package] == nil {
				out[event.Package] = map[string]testVerdict{}
			}
			out[event.Package][event.Test] = v
		}
	}, nil)
	return out, err
}

// sortedKeys are m's keys in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// shadowRates are the shadow log's three numbers (spec §5.2).
type shadowRates struct {
	// FullRuns and Failures count the full and merge runs and their
	// failing tests; Missed are those failures the selector did not
	// select. The selector miss rate is Missed/Failures; its bar is 0.
	FullRuns, Failures, Missed int
	// Scored counts the failing tests of any run that carry a rank; with
	// none there is no model, and the other two numbers are not given.
	Scored int
	// OutsideK are the scored failures ranked past k: the model miss rate
	// at k is OutsideK/Scored.
	OutsideK int
	// OrderGain is the CPU-seconds to the first failure under
	// cost-ascending order less under the model's order, summed over the
	// red runs whose every row is ranked.
	OrderGain float64
	RedRuns   int
}

// readShadowRates reads the log at path and counts its rates, with k for
// the model miss rate.
func readShadowRates(path string, k int) (shadowRates, error) {
	var rates shadowRates
	f, err := os.Open(path)
	if err != nil {
		return rates, err
	}
	defer f.Close()
	runs := map[string][]shadowRow{}
	var order []string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		var r shadowRow
		if err := json.Unmarshal(scanner.Bytes(), &r); err != nil {
			return rates, fmt.Errorf("%s: %w", path, err)
		}
		if _, ok := runs[r.Run]; !ok {
			order = append(order, r.Run)
		}
		runs[r.Run] = append(runs[r.Run], r)
	}
	if err := scanner.Err(); err != nil {
		return rates, err
	}
	for _, run := range order {
		rows := runs[run]
		full := rows[0].Tier == fullTier || rows[0].Tier == mergeTierName
		if full {
			rates.FullRuns++
		}
		red, ranked := false, true
		for _, r := range rows {
			if r.Rank == nil {
				ranked = false
			}
			if r.Verdict != "fail" {
				continue
			}
			red = true
			if full {
				rates.Failures++
				if !r.Selected {
					rates.Missed++
				}
			}
			if r.Rank != nil {
				rates.Scored++
				if *r.Rank > k {
					rates.OutsideK++
				}
			}
		}
		if red && ranked {
			rates.RedRuns++
			rates.OrderGain += secondsToFirstFailure(rows, func(a, b shadowRow) int { return cmp.Compare(seconds(a), seconds(b)) }) -
				secondsToFirstFailure(rows, func(a, b shadowRow) int { return cmp.Compare(*a.Rank, *b.Rank) })
		}
	}
	return rates, nil
}

// seconds is a row's seconds, 0 when it did not run.
func seconds(r shadowRow) float64 {
	if r.Seconds == nil {
		return 0
	}
	return *r.Seconds
}

// secondsToFirstFailure is the seconds of the rows that ran, in order by
// less, up to and with the first failing one.
func secondsToFirstFailure(rows []shadowRow, less func(a, b shadowRow) int) float64 {
	ordered := slices.Clone(rows)
	slices.SortStableFunc(ordered, less)
	total := 0.0
	for _, r := range ordered {
		total += seconds(r)
		if r.Verdict == "fail" {
			break
		}
	}
	return total
}

// writeShadowReport prints the rates of the log at path.
func writeShadowReport(path string, k int, out io.Writer) error {
	rates, err := readShadowRates(path, k)
	if err != nil {
		return err
	}
	if rates.Failures == 0 {
		fmt.Fprintf(out, "selector miss rate: no failing test in %d full or merge runs\n", rates.FullRuns)
	} else {
		fmt.Fprintf(out, "selector miss rate: %d/%d failing tests of %d full or merge runs were not selected (bar: 0)\n", rates.Missed, rates.Failures, rates.FullRuns)
	}
	if rates.Scored == 0 {
		fmt.Fprintln(out, "model miss rate at k: no model (no row has a rank)")
		fmt.Fprintln(out, "order gain: no model")
		return nil
	}
	fmt.Fprintf(out, "model miss rate at %d: %d/%d scored failing tests ranked past %d\n", k, rates.OutsideK, rates.Scored, k)
	fmt.Fprintf(out, "order gain: %.2f s to the first failure over %d red runs (cost-ascending order less the model's)\n", rates.OrderGain, rates.RedRuns)
	return nil
}
