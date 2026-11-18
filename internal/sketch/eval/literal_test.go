package eval_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketch/sketchtest"
	"ergo.local/prototype/internal/sketchfront"
)

// TestLiteralRoundTrips is the text of a value, literal(v), against its
// laws (types.md, Text forms; DTF1), on seeded modules of two packages
// whose values reach every row of the text table (sketchtest
// GenerateLiteral):
//
//   - LiteralRoundTrips: the text, read back where its type is expected
//     (`let w T = <text>`), equals the value;
//   - LiteralIsCanonical: two values are equal exactly when their texts
//     are, a Map built in two orders included;
//   - a composite interpolates as its literal, a basic one as before;
//   - a type of another package is qualified, and the same value printed
//     by its own package is not;
//   - a value that is not data prints as its marker;
//   - through a type parameter under printable (DTF2), a generic function
//     of kinds, a chain of two, two type parameters and a generic record
//     print what literal(v) prints in app, which binds the parameter.
//
// The evaluator is the reference model: the IR lowering is checked
// against it (lower TestLiteralIRAgreesWithEval). ERGO_SEED=<n> replays
// one seed; a failure prints the module, the texts and the replay command.
func TestLiteralRoundTrips(t *testing.T) {
	seeds := []uint64{}
	if s := os.Getenv("ERGO_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = append(seeds, n)
	} else {
		for s := uint64(1); s <= 40; s++ {
			seeds = append(seeds, s)
		}
	}
	rows := map[string]bool{}
	for _, seed := range seeds {
		m := sketchtest.GenerateLiteral(seed, 8)
		for r := range m.Rows {
			rows[r] = true
		}
		literalSeed(t, m)
	}
	if len(seeds) > 1 {
		for _, r := range sketchtest.LiteralRows {
			if !rows[r] {
				t.Errorf("no seed reached the row %q", r)
			}
		}
	}
}

// literalSeed checks the laws on one module.
func literalSeed(t *testing.T, m *sketchtest.LiteralModule) {
	t.Helper()
	files := m.Files(m.PrintBody())
	fail := func(format string, args ...any) {
		t.Helper()
		t.Fatalf("seed %d (replay: ERGO_SEED=%d go test -run TestLiteralRoundTrips ./internal/sketch/eval): %s\n%s", m.Seed, m.Seed, fmt.Sprintf(format, args...), files["app/main.ergo"])
	}
	out, why := runLiteralModule(t, files)
	if why != "" {
		fail("%s", why)
	}
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	texts := make([]string, len(m.Values))
	at := 0
	for i, v := range m.Values {
		if at+v.PrintLines() > len(lines) {
			fail("%d lines printed, fewer than the values need:\n%s", len(lines), out)
		}
		text := lines[at]
		texts[i] = text
		next := at + 1
		if !v.Basic && lines[next] != text {
			fail("value %d (%s): \\(v) is %q, literal(v) %q", i, v.Type, lines[next], text)
		}
		next++
		if !v.Basic {
			// Segments, an int and the composite twice: one buffer on
			// the IR floor (DTF3).
			if want := fmt.Sprintf("<%s %d %s>", text, i, text); lines[next] != want {
				fail("value %d (%s): \"<\\(v) \\(%d) \\(v)>\" is %q, want %q", i, v.Type, i, lines[next], want)
			}
			next++
		}
		if v.Kinds != "" {
			own := lines[next]
			if !strings.Contains(text, "kinds.") || strings.ReplaceAll(text, "kinds.", "") != own {
				fail("value %d (%s): app prints %q, kinds prints %q: only app qualifies kinds' types", i, v.Type, text, own)
			}
			next++
		}
		if v.Const {
			// literal of the constant itself, which the IR folds (DTF3).
			if lines[next] != text {
				fail("value %d (%s): literal(%s) prints %q, literal(v) %q", i, v.Type, v.A, lines[next], text)
			}
			next++
		}
		if v.Generic {
			// Through a type parameter (DTF2): the text app, which binds
			// it, writes; Step is kinds' own, so it is unqualified.
			show, twice, pairs, steps := lines[next], lines[next+1], lines[next+2], lines[next+3]
			if show != text || twice != text || pairs != text+" -> 1" {
				fail("value %d (%s): through a type parameter %q, %q, %q; literal(v) %q", i, v.Type, show, twice, pairs, text)
			}
			if !strings.HasPrefix(steps, "[]Step[") || !strings.HasSuffix(steps, "]{From: "+text+", To: "+text+"}}") {
				fail("value %d (%s): ShowSteps prints %q for %q", i, v.Type, steps, text)
			}
			// Show([]T{v}) inside a generic function: the witness of an
			// open composite, built from T's (DTF2b).
			typ, _, _ := strings.Cut(strings.TrimPrefix(steps, "[]Step["), "]{Step[")
			list := "[]" + typ + "{" + text + "}"
			want := list + " []Step[[]" + typ + "]{Step[[]" + typ + "]{From: " + list + ", To: " + list + "}}"
			if all := lines[next+4]; all != want {
				fail("value %d (%s): ShowAll prints %q, want %q", i, v.Type, all, want)
			}
			next += 5
			if v.Basic {
				// Keyed(A, B): a Map keyed by a type parameter, its keys
				// in the order of the type it is bound to (DTF2b).
				keyed := lines[next]
				if !strings.HasPrefix(keyed, "Map["+typ+", int]{") || !strings.Contains(keyed, text+": ") {
					fail("value %d (%s): Keyed prints %q for %q", i, v.Type, keyed, text)
				}
				next++
			}
		}
		if v.Shows && !strings.Contains(text, "<func>") && !strings.Contains(text, "<Store>") || strings.Contains(text, "Mem") {
			fail("value %d (%s): %q prints no marker, or follows one", i, v.Type, text)
		}
		at = next
	}
	files = m.Files(m.LawBody(texts))
	out, why = runLiteralModule(t, files)
	if why != "" {
		fail("the laws' program: %s", why)
	}
	for i, l := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		if l != "true" && l != "" {
			fail("law line %d is %q; the texts:\n%s", i, l, strings.Join(texts, "\n"))
		}
	}
}

// runLiteralModule checks the module files and runs app's main: its
// stdout, or why it did not run.
func runLiteralModule(t *testing.T, files map[string]string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	a, err := sketchfront.CheckDir(filepath.Join(dir, "app"))
	if err != nil {
		return "", err.Error()
	}
	if len(a.Diagnostics) > 0 {
		var b strings.Builder
		for _, d := range a.Diagnostics {
			fmt.Fprintf(&b, "%s:%d:%d %s %s\n", d.File, d.Span.Line, d.Span.Column, d.Code, d.Message)
		}
		return "", "check:\n" + b.String()
	}
	pkgs := a.Checked()
	got, err := eval.RunMain(pkgs[len(pkgs)-1], eval.DefaultBudget(), eval.Process{})
	if err != nil {
		return "", err.Error()
	}
	if got.Skipped != "" || got.Incomplete != "" || got.Status != 0 {
		return "", fmt.Sprintf("skipped %q, incomplete %q, status %d, stderr %s", got.Skipped, got.Incomplete, got.Status, got.Stderr)
	}
	return got.Stdout, ""
}
