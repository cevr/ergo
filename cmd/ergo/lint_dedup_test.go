package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// deepFixture is package c's source: Deep's many branches pass the strict
// preset's complexity caps (21), so linting c reports them.
func deepFixture() string {
	var b strings.Builder
	b.WriteString("// ergo-lint-disable-next-line cognitive-complexity -- Deep branches on purpose\nfunc Deep(n int) int {\n\tlet mut s = n\n")
	for i := 0; i < 25; i++ {
		fmt.Fprintf(&b, "\tif n > %d {\n\t\ts = s + 1\n\t}\n", i)
	}
	b.WriteString("\ts\n}\n")
	return b.String()
}

// writeLintChain writes the module app: a imports b, b imports c, and c
// holds Deep. Broken c instead names nothing at all.
func writeLintChain(t *testing.T, broken bool) string {
	t.Helper()
	dir := physicalTempDir(t)
	smokeWrite(t, dir, "ergo.mod", "module app\n")
	c := deepFixture()
	if broken {
		c = "func Deep(n int) int { n + nope }\n"
	}
	smokeWrite(t, dir, "c/c.ergo", c)
	smokeWrite(t, dir, "b/b.ergo", "import app/c\n\nfunc Via() int { c.Deep(1) }\n")
	smokeWrite(t, dir, "a/a.ergo", "import app/b\n\nfunc Top() int { b.Via() }\n")
	return dir
}

// distinctLines reports whether every non-empty line is unique.
func distinctLines(out string) bool {
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if seen[line] {
			return false
		}
		seen[line] = true
	}
	return true
}

// TestLintRecursivePrintsEachFindingOnce is LINT-PRINTS-A-FINDING-ONCE's
// command acceptance: ergo lint --preset strict ./... over a -> b -> c
// linted c's finding three times (a's and b's runs re-lint their whole
// same-module closure). It now prints once, in text and in JSON, and no
// line repeats; a compiler diagnostic of the imported package is likewise
// printed once across the walk, and c's suppression directive reports
// once (its file is linted by c's run alone). Kills lint-recursive-closure-reprinted
// (non-root units stay linted, so c's per-package finding reprints per
// importer) and lint-walk-finding-reprinted (the walk stops dropping
// findings it already printed).
func TestLintRecursivePrintsEachFindingOnce(t *testing.T) {
	dir := writeLintChain(t, false)
	t.Chdir(dir)

	out, code := commandInProcess(t, "lint", "--preset", "strict", "./...")
	if code == 2 {
		t.Fatalf("ergo lint ./...: exit 2, stdout:\n%s", out)
	}
	text := string(out)
	if n := strings.Count(text, "cyclomatic complexity of Deep"); n != 1 {
		t.Errorf("c's complexity finding printed %d times, want 1:\n%s", n, text)
	}
	if !distinctLines(text) {
		t.Errorf("ergo lint ./... repeats a line:\n%s", text)
	}

	out, code = commandInProcess(t, "lint", "--preset", "strict", "--json", "./...")
	if code == 2 {
		t.Fatalf("ergo lint --json ./...: exit 2, stdout:\n%s", out)
	}
	type diag struct {
		Code, File, Rule, Message string
		Span                      struct{ Line, Column int }
	}
	dec := json.NewDecoder(strings.NewReader(string(out)))
	deep, total, supps, distinct := 0, 0, 0, map[string]bool{}
	for dec.More() {
		var rep struct {
			Diagnostics  []diag
			Suppressions []diag
		}
		if err := dec.Decode(&rep); err != nil {
			t.Fatalf("lint --json ./...: %v, stdout:\n%s", err, out)
		}
		supps += len(rep.Suppressions)
		for _, d := range rep.Diagnostics {
			total++
			key := fmt.Sprintf("%s|%d|%d|%s|%s", d.File, d.Span.Line, d.Span.Column, d.Code, d.Message)
			distinct[key] = true
			if d.Rule == "cyclomatic-complexity" && strings.Contains(d.Message, "Deep") {
				deep++
			}
		}
	}
	if deep != 1 {
		t.Errorf("JSON: c's complexity finding printed %d times, want 1:\n%s", deep, out)
	}
	// c's suppression directive is processed by c's own run alone: with
	// the closure re-linted per importer it would report three times.
	if supps != 1 {
		t.Errorf("JSON: %d suppression statuses across ./..., want 1:\n%s", supps, out)
	}
	if total != len(distinct) {
		t.Errorf("JSON: %d diagnostics, %d distinct:\n%s", total, len(distinct), out)
	}

	// The same walk over a broken c: its compiler diagnostic is in every
	// package's loaded program, and prints once.
	dir = writeLintChain(t, true)
	t.Chdir(dir)
	out, code = commandInProcess(t, "lint", "--preset", "strict", "./...")
	text = string(out)
	if n := strings.Count(text, "c/c.ergo"); n != 1 {
		t.Errorf("the broken package's diagnostic printed %d times, want 1 (exit %d):\n%s", n, code, text)
	}
	if !distinctLines(text) {
		t.Errorf("ergo lint ./... over a broken package repeats a line:\n%s", text)
	}
}
