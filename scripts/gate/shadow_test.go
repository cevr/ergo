package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// shadowStream is a `go test -json` stream of the package m/p: each test
// runs one second and ends with its verdict.
func shadowStream(verdicts ...string) string {
	var b strings.Builder
	for i := 0; i+1 < len(verdicts); i += 2 {
		name, verdict := verdicts[i], verdicts[i+1]
		b.WriteString(`{"Time":"2026-11-20T00:00:00Z","Action":"run","Package":"m/p","Test":"` + name + "\"}\n")
		b.WriteString(`{"Time":"2026-11-20T00:00:01Z","Action":"` + verdict + `","Package":"m/p","Test":"` + name + "\"}\n")
	}
	return b.String()
}

// shadowRows reads the log at path.
func shadowRows(t *testing.T, path string) []shadowRow {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var rows []shadowRow
	s := bufio.NewScanner(f)
	for s.Scan() {
		var r shadowRow
		if err := json.Unmarshal(s.Bytes(), &r); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, r)
	}
	return rows
}

// TestShadowLogsTheSelection: a round gate's log holds its skipped test
// with no verdict and its selected test with the reason and the verdict;
// the selection it ran is the selector's, unchanged; a full gate's log
// holds the selector's pick against the base beside each verdict. Score
// and rank are null (no model). In process. Mutants
// (testdata/mutants.json): shadow-skipped-unlogged (a round gate's
// skipped test has no row), shadow-reason-lost (a selected test's row has
// no reason) and shadow-full-unjudged (a full gate's rows name no
// selector pick).
func TestShadowLogsTheSelection(t *testing.T) {
	dir := t.TempDir()
	p := testPackage{importPath: "m/p", dir: "p"}
	round := func(testPackage, []string, []string) selection {
		return selection{skip: []string{"TestB"}, note: "n", reasons: map[string]string{"TestA": "blocks 1"}}
	}
	log := &shadowLog{path: filepath.Join(dir, "round.jsonl"), run: "r1", tier: roundTier, head: "h", base: "b", choose: round, picks: map[string]shadowPick{},
		packages: func() map[string]testPackage { return map[string]testPackage{p.importPath: p} }}
	chosen := log.recording(round)(p, nil, []string{"TestA", "TestB"})
	if !slices.Equal(chosen.skip, []string{"TestB"}) || chosen.note != "n" {
		t.Errorf("the recorded selector changed the selection: %+v", chosen)
	}
	if err := log.observe(strings.NewReader(shadowStream("TestA", "fail"))); err != nil {
		t.Fatal(err)
	}
	rows := shadowRows(t, log.path)
	want := []string{"TestB false skipped: the change reaches no block it ran and no file it read ", "TestA true blocks 1 fail"}
	var got []string
	for _, r := range rows {
		got = append(got, strings.Join([]string{r.Test, map[bool]string{true: "true", false: "false"}[r.Selected], r.Reason, r.Verdict}, " "))
		if r.Score != nil || r.Rank != nil || r.Run != "r1" || r.Tier != roundTier || r.Head != "h" || r.Base != "b" || r.Package != "m/p" {
			t.Errorf("row %+v: want the run's fields and a null score and rank", r)
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("round rows:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	full := &shadowLog{path: filepath.Join(dir, "full.jsonl"), run: "r2", tier: fullTier, choose: func(testPackage, []string, []string) selection {
		return selection{all: "no segment"}
	}, picks: map[string]shadowPick{}, packages: func() map[string]testPackage { return map[string]testPackage{p.importPath: p} }}
	if err := full.observe(strings.NewReader(shadowStream("TestC", "pass"))); err != nil {
		t.Fatal(err)
	}
	if rows := shadowRows(t, full.path); len(rows) != 1 || !rows[0].Selected || rows[0].Reason != "no segment" || rows[0].Verdict != "pass" || rows[0].Seconds == nil || *rows[0].Seconds != 1 {
		t.Errorf("full rows %+v: want TestC selected for no segment, passed in 1 s", rows)
	}
}

// TestShadowReportRates: the selector miss rate counts the failing tests
// of full and merge runs that the selector left out, and no round run's;
// with no rank there is no model; with ranks, the model miss rate at k
// and the order gain. In process. Mutants (testdata/mutants.json):
// shadow-rate-counts-round (a round run's failure counts) and
// shadow-miss-counts-selected (a selected failure counts as a miss).
func TestShadowReportRates(t *testing.T) {
	path := filepath.Join(t.TempDir(), shadowFile)
	one, five, two := 1, 5.0, 2
	sec := 1.0
	rows := []shadowRow{
		{Run: "a", Tier: fullTier, Test: "TestA", Selected: true, Verdict: "fail", Seconds: &sec},
		{Run: "a", Tier: fullTier, Test: "TestB", Verdict: "fail", Seconds: &sec},
		{Run: "a", Tier: fullTier, Test: "TestC", Selected: true, Verdict: "pass", Seconds: &sec},
		{Run: "b", Tier: roundTier, Test: "TestD", Verdict: "fail", Seconds: &sec},
	}
	write := func(rows []shadowRow) {
		var b strings.Builder
		for _, r := range rows {
			line, _ := json.Marshal(r)
			b.Write(line)
			b.WriteByte('\n')
		}
		if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(rows)
	var out strings.Builder
	if err := writeShadowReport(path, 1, &out); err != nil {
		t.Fatal(err)
	}
	if want := "selector miss rate: 1/2 failing tests of 1 full or merge runs were not selected (bar: 0)\nmodel miss rate at k: no model (no row has a rank)\norder gain: no model\n"; out.String() != want {
		t.Errorf("report:\n%s\nwant\n%s", out.String(), want)
	}
	// A merge run the model ranked: X (rank 1) passes in 5 s, then Y (rank
	// 2) fails in 1 s. Cost order reaches Y in 1 s, the model's in 6 s.
	write(append(rows,
		shadowRow{Run: "c", Tier: mergeTierName, Test: "X", Selected: true, Verdict: "pass", Seconds: &five, Rank: &one},
		shadowRow{Run: "c", Tier: mergeTierName, Test: "Y", Selected: true, Verdict: "fail", Seconds: &sec, Rank: &two}))
	rates, err := readShadowRates(path, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := (shadowRates{FullRuns: 2, Failures: 3, Missed: 1, Scored: 1, OutsideK: 1, OrderGain: -5, RedRuns: 1}); rates != want {
		t.Errorf("rates %+v, want %+v", rates, want)
	}
}
