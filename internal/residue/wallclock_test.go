package residue

import (
	"testing"
)

// TestWallClockStaleRow: a row whose comparison is gone fails the guard.
func TestWallClockStaleRow(t *testing.T) {
	allow := map[string]string{"a_test.go\tTestA": "r", "b_test.go\tTestB": "r"}
	if got := staleRows(allow, map[string]bool{"a_test.go\tTestA": true}); len(got) != 1 || got[0] != "b_test.go\tTestB" {
		t.Errorf("stale rows %q, want the unused row of TestB", got)
	}
}

// TestWallClockRule pins the rule on fixed sources.
func TestWallClockRule(t *testing.T) {
	for _, c := range []struct {
		body string
		bad  int
		name string
	}{
		{`if time.Since(start) > 2*time.Second { t.Fatal() }`, 1, "a measured duration against 2 s"},
		{`elapsed := time.Since(start); if elapsed > 5*time.Second { t.Fatal() }`, 1, "a name assigned a measurement"},
		{`if took := time.Since(began); took > time.Minute { t.Fatal() }`, 0, "a bound of a minute"},
		{`if time.Since(start) > 10*time.Second { t.Fatal() }`, 0, "a bound at the floor"},
		{`if time.Since(start) >= 9*time.Second + 999*time.Millisecond { t.Fatal() }`, 1, "a sum under the floor"},
		{`const bound = 1500 * time.Millisecond; if time.Since(start) > bound { t.Fatal() }`, 1, "a constant of the function"},
		{`if time.Since(start) > top { t.Fatal() }`, 0, "a constant of the file at 20 s"},
		{`if time.Since(start) > low { t.Fatal() }`, 1, "a constant of the file at 3 s"},
		{`d := end.Sub(start); if d < 300*time.Millisecond { t.Fatal() }`, 1, "a one-argument Sub"},
		{`if time.Since(start).Round(time.Millisecond) > time.Second { t.Fatal() }`, 1, "a rounded measurement"},
		{`run := func() time.Duration { s := time.Now(); work(); return time.Since(s) }; a, b := run(), run(); if a > 4*b { t.Fatal() }`, 1, "a ratio of two measurements by a literal"},
		{`var best time.Duration; for range 3 { d := time.Since(s); if best == 0 || d < best { best = d } }; if best > limit { t.Fatal() }`, 1, "a measurement against a measurement (d < best)"},
		{`left := time.Until(end); if left < 0 { left = 0 }`, 0, "time.Until against zero"},
		{`if time.Since(start) > 0 { t.Fatal() }`, 0, "a sign test"},
		{`if time.Since(start) > limit { t.Fatal() }`, 0, "an unknown bound (a known gap)"},
		{`t.Logf("took %v", time.Since(start))`, 0, "a log"},
		{`if x.Sub(a, b) > 3 { t.Fatal() }`, 0, "a Sub with two arguments"},
		{`if n < 2*time.Second { t.Fatal() }`, 0, "no measurement"},
	} {
		src := "package p\n\nconst top = 20 * time.Second\nconst low = 3 * time.Second\n\nfunc TestX(t *testing.T) {\n\t" + c.body + "\n}\n"
		if got := wallClockComparisons(t, "p_test.go", []byte(src)); len(got) != c.bad {
			t.Errorf("%s: %s: %d comparisons flagged (%v), want %d", c.name, c.body, len(got), got, c.bad)
		}
	}
	// In internal/sketch every nonzero constant is refused, whatever the
	// operator and the size; zero and the opt-out of benchmarks stay.
	for _, c := range []struct {
		body string
		bad  int
		name string
	}{
		{`if time.Since(start) > 60*time.Second { t.Fatal() }`, 1, "a minute bound in a sketch test"},
		{`if elapsed := time.Since(start); elapsed >= time.Hour { t.Fatal() }`, 1, "a >= bound in a sketch test"},
		{`if 500*time.Millisecond < time.Since(start) { t.Fatal() }`, 1, "the constant on the left"},
		{`if time.Since(start) > top { t.Fatal() }`, 1, "a constant of the file at 20 s"},
		{`if time.Since(start) > 0 { t.Fatal() }`, 0, "a sign test in a sketch test"},
		{`if steps > 2*time.Second { t.Fatal() }`, 0, "no measurement in a sketch test"},
	} {
		src := "package p\n\nconst top = 20 * time.Second\n\nfunc TestX(t *testing.T) {\n\t" + c.body + "\n}\n"
		if got := wallClockComparisons(t, "internal/sketch/check/p_test.go", []byte(src)); len(got) != c.bad {
			t.Errorf("%s: %s: %d comparisons flagged (%v), want %d", c.name, c.body, len(got), got, c.bad)
		}
	}
	bench := "package p\n\nfunc BenchmarkX(b *testing.B) {\n\tif time.Since(start) > time.Second { b.Fatal() }\n}\n"
	if got := wallClockComparisons(t, "p_test.go", []byte(bench)); len(got) != 0 {
		t.Errorf("a benchmark: %d comparisons flagged, want 0", len(got))
	}
}
