package eval_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// seedPinsAndRows names the seed TestPinsAndRowsRunAsCases starts from.
const seedPinsAndRows = "ERGO_PINS_ROWS_SEED"

// lawClausesStore is an in-memory eval.Verdicts keyed as ergo test keys
// its store (stage0front targetKey): the run's label and its digest.
type lawClausesStore map[string]eval.Verdict

func (s lawClausesStore) key(law *check.Law, b []check.LawProvider) string {
	return law.Title(law.Pkg) + "\x00" + lower.RunTarget{Law: law, Binding: b}.Digest(law.Pkg)
}

func (s lawClausesStore) Cached(law *check.Law, b []check.LawProvider) (eval.Verdict, bool) {
	v, ok := s[s.key(law, b)]
	return v, ok
}

func (s lawClausesStore) Held(law *check.Law, b []check.LawProvider, v eval.Verdict) {
	s[s.key(law, b)] = v
}

// lawClausesRun checks src and runs its laws through store: each
// result's verdict line and whether it was answered from the store.
func lawClausesRun(src string, store lawClausesStore) ([]string, []bool, error) {
	file, err := syntax.Parse(src)
	if err != nil {
		return nil, nil, err
	}
	pkg, ds := check.Check("sample", []*syntax.File{file}, nil)
	if len(ds) > 0 {
		return nil, nil, fmt.Errorf("check: %v", ds)
	}
	b := eval.DefaultBudget()
	b.Seed = 7
	b.Verdicts = store
	rep, err := eval.Run(pkg, b)
	if err != nil {
		return nil, nil, err
	}
	var lines []string
	var cached []bool
	for _, r := range rep.Results {
		line, _ := eval.VerdictLine(r, "")
		lines = append(lines, line)
		cached = append(cached, r.Cached)
	}
	return lines, cached, nil
}

// lawClausesReplay is a law's replay line with no --seed.
var lawClausesReplay = regexp.MustCompile(`\n\treplay: ergo test \S* --law L$`)

var lawClausesOK = regexp.MustCompile(`^ok law L \(\d+ cases(, (\d+) pins?)?\)$`)

// lawClausesPinsText is ", k pins" as the line writes it.
func lawClausesPinsText(k int) string {
	switch k {
	case 0:
		return ""
	case 1:
		return ", 1 pin"
	}
	return fmt.Sprintf(", %d pins", k)
}

// TestPinsAndRowsRunAsCases is the seeded property of types.md, Laws 16
// and 17, on the Go route's evaluator, against a pure model of the line
// (compiler/eval's laws PinsRunFirst and OverRunsEveryRow are the same
// rules on the Ergo route). A drawn law over two ints or a small record
// with 0 to 5 drawn pins, one of them maybe false, and a body that maybe
// fails a drawn case: the first false pin is the verdict, "pin i of k" with
// its values and a replay without --seed, before any drawn case; with no
// false pin a failing drawn case is reported with the line "pin (…)," that
// keeps it, its values the case's; else "ok law L (N cases, k pins)". A
// drawn table of 1 to 40 rows with maybe one false row: every row runs in
// order, "row i of N of rows" names the first false one, else "ok law L
// (vectors: all N rows, SOURCE)". Each source runs twice through one
// store: unchanged, the second line is the first (a pinned law answered
// from the store keeps its pin count); with one row, or the let a pin
// names, edited to be false, the second run is that FAIL, never the
// stored verdict. A law with no pin, and a member law answered from the
// store, keep their lines.
// A Go test because the Go route's evaluator is the subject: no Ergo
// program can call it. Mutants it alone catches
// (testdata/mutants.json): eval-stage0-pins-not-run,
// eval-stage0-pins-after-the-drawn-cases, eval-stage0-over-draws,
// eval-stage0-over-stops-early, eval-stage0-row-not-named,
// eval-stage0-cached-pins-dropped, syntax-inspect-skips-the-clauses.
func TestPinsAndRowsRunAsCases(t *testing.T) {
	base := uint64(1)
	if v := os.Getenv(seedPinsAndRows); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("%s=%q: %v", seedPinsAndRows, v, err)
		}
		base = n
	}
	lawClausesMemberLine(t)
	for seed := base; seed < base+60; seed++ {
		r := rand.New(rand.NewPCG(seed, 0x9e37))
		var first, second string
		var check func(run int, lines []string, cached []bool) string
		if r.IntN(2) == 0 {
			first, second, check = lawClausesPinModel(r)
		} else {
			first, second, check = lawClausesOverModel(r)
		}
		store := lawClausesStore{}
		for run, src := range []string{first, first, second} {
			lines, cached, err := lawClausesRun(src, store)
			why := ""
			if err != nil {
				why = err.Error()
			} else {
				why = check(run, lines, cached)
			}
			if why != "" {
				t.Fatalf("seed %d, run %d: %s\n--- source\n%s--- lines\n%s\nreplay: %s=%d go test -count=1 -run '^TestPinsAndRowsRunAsCases$' ./internal/stage0/eval", seed, run+1, why, src, strings.Join(lines, "\n"), seedPinsAndRows, seed)
			}
		}
	}
}

// lawClausesPinModel is a drawn pinned law, its source after an edit of
// the let its first pin names, and the model of its runs' lines.
func lawClausesPinModel(r *rand.Rand) (string, string, func(int, []string, []bool) string) {
	record := r.IntN(2) == 0
	k := r.IntN(6)
	bad := -1
	if k > 0 && r.IntN(2) == 0 {
		bad = r.IntN(k)
	}
	drawnFails := r.IntN(3) == 0
	f1, f2 := 1000003+r.IntN(1000), 2000003+r.IntN(1000)
	// The law is false at (f1, f2), which no drawn case reaches, and, when
	// drawnFails, at every case whose a is past 2.
	var pins, shownPins []string
	pin := func(i int, a, b string, sa, sb string) {
		if record {
			pins = append(pins, "(Pt{X: "+a+", Y: "+b+"})")
			shownPins = append(shownPins, "p = Pt{X: "+sa+", Y: "+sb+"}")
		} else {
			pins = append(pins, "("+a+", "+b+")")
			shownPins = append(shownPins, "a = "+sa+", b = "+sb)
		}
	}
	for i := 0; i < k; i++ {
		switch {
		case i == 0:
			pin(i, "k0", strconv.Itoa(f2), "1", strconv.Itoa(f2))
		case i == bad:
			pin(i, strconv.Itoa(f1), strconv.Itoa(f2), strconv.Itoa(f1), strconv.Itoa(f2))
		default:
			pin(i, strconv.Itoa(-i), strconv.Itoa(i), strconv.Itoa(-i), strconv.Itoa(i))
		}
	}
	if bad == 0 {
		// The first pin names k0: its false form is the let's edit.
		bad = -1
	}
	cond := "!(a == F1 && b == F2)"
	if drawnFails {
		cond += " && a <= 2"
	}
	head := "type Pt { X int, Y int }\n\n"
	law := "law L(a int, b int) {\n\t" + cond + "\n}"
	if record {
		cond = strings.NewReplacer("a ==", "p.X ==", "b ==", "p.Y ==", "a <=", "p.X <=").Replace(cond)
		law = "law L(p Pt) {\n\t" + cond + "\n}"
	}
	law = strings.NewReplacer("F1", strconv.Itoa(f1), "F2", strconv.Itoa(f2)).Replace(law)
	clause := ""
	if k > 0 {
		clause = " pin {\n\t" + strings.Join(pins, ",\n\t") + ",\n}"
	}
	src := func(k0 int) string {
		return head + "let k0 = " + strconv.Itoa(k0) + "\n\n" + law + clause + "\n\nfunc use() int { k0 }\n"
	}
	first, second := src(1), src(1)
	if k > 0 {
		// Edit only the let the first pin names: the pin's text is as it
		// was, and the pin is now false.
		second = src(f1)
	}
	model := func(run int, lines []string, cached []bool) string {
		if len(lines) != 1 {
			return fmt.Sprintf("%d results, want 1", len(lines))
		}
		line := lines[0]
		firstBad := bad
		shown := shownPins
		if run == 2 && k > 0 {
			firstBad = 0
			shown = append([]string(nil), shownPins...)
			if record {
				shown[0] = fmt.Sprintf("p = Pt{X: %d, Y: %d}", f1, f2)
			} else {
				shown[0] = fmt.Sprintf("a = %d, b = %d", f1, f2)
			}
		}
		if firstBad >= 0 {
			want := fmt.Sprintf("FAIL law L (pin %d of %d: %s): ", firstBad+1, k, shown[firstBad])
			if !strings.HasPrefix(line, want) {
				return "want the line to begin " + want
			}
			if !lawClausesReplay.MatchString(line) || strings.Contains(line, "\tpin (") {
				return "a refuted pin replays with no seed and prints no pin line"
			}
			return ""
		}
		if drawnFails {
			m := regexp.MustCompile(`^FAIL law L \(case \d+ of \d+, seed 7, size \d+: (.*?)(; shrunk from[^)]*)?\): (?s:.*?)\n\tpin \(([^\n]*)\),\n\treplay: ergo test \S* --law L --seed 7$`).FindStringSubmatch(line)
			if m == nil {
				return "want a drawn case's FAIL, then its pin line, then its replay"
			}
			args := m[1]
			var vals []string
			for _, a := range strings.Split(args, ", ") {
				if i := strings.Index(a, " = "); i >= 0 {
					vals = append(vals, a[i+3:])
				} else {
					vals[len(vals)-1] += ", " + a
				}
			}
			if strings.Join(vals, ", ") != m[3] {
				return "the pin line's values are not the case's: " + m[3] + " vs " + args
			}
			return ""
		}
		m := lawClausesOK.FindStringSubmatch(line)
		if m == nil || !strings.HasSuffix(line, lawClausesPinsText(k)+")") {
			return "want ok law L (N cases" + lawClausesPinsText(k) + ")"
		}
		if run == 1 && !cached[0] {
			return "the unchanged law that held is not answered from the store"
		}
		return ""
	}
	return first, second, model
}

// lawClausesOverModel is a drawn over law of 1 to 40 rows, its source
// with one row edited to be false, and the model of its runs' lines.
func lawClausesOverModel(r *rand.Rand) (string, string, func(int, []string, []bool) string) {
	n := r.IntN(40) + 1
	bad := -1
	if r.IntN(2) == 0 {
		bad = r.IntN(n)
	}
	edit := r.IntN(n)
	row := func(i int, x int) string { return fmt.Sprintf("Pt{X: %d, Y: %d}", x, i) }
	src := func(badAt int, editAt int) string {
		var rows []string
		for i := 0; i < n; i++ {
			x := i + 1
			if i == badAt || i == editAt {
				x = -7
			}
			rows = append(rows, row(i, x))
		}
		return "type Pt { X int, Y int }\n\nlet rows = []Pt{\n\t" + strings.Join(rows, ",\n\t") + ",\n}\n\nlaw L(v Pt) over rows source \"RFC 9 §2\" {\n\tv.X > 0\n}\n"
	}
	first, second := src(bad, -1), src(bad, edit)
	model := func(run int, lines []string, _ []bool) string {
		if len(lines) != 1 {
			return fmt.Sprintf("%d results, want 1", len(lines))
		}
		firstBad := bad
		if run == 2 && (firstBad < 0 || edit < firstBad) {
			firstBad = edit
		}
		if firstBad < 0 {
			want := fmt.Sprintf("ok law L (vectors: all %d rows, RFC 9 §2)", n)
			if n == 1 {
				want = "ok law L (vectors: 1 row, RFC 9 §2)"
			}
			if lines[0] != want {
				return "want " + want
			}
			return ""
		}
		want := fmt.Sprintf("FAIL law L (row %d of %d of rows: v = %s): ", firstBad+1, n, row(firstBad, -7))
		if !strings.HasPrefix(lines[0], want) || !lawClausesReplay.MatchString(lines[0]) {
			return "want the line to begin " + want + " and replay with no seed"
		}
		return ""
	}
	return first, second, model
}

// lawClausesMemberLine: a member law (no pin: its pin is refused)
// answered from the store prints the line its run printed, with no pin
// count.
func lawClausesMemberLine(t *testing.T) {
	t.Helper()
	src := "type Counter {\n\tNext() int,\n\n\tlaw Same() { Next() == Next() },\n}\n\ntype Box { N int } implements Counter\n\nfunc Next(b Box) int { b.N + 1 }\n"
	store := lawClausesStore{}
	a, _, err := lawClausesRun(src, store)
	if err != nil {
		t.Fatal(err)
	}
	b, cached, err := lawClausesRun(src, store)
	if err != nil {
		t.Fatal(err)
	}
	if len(a) != 1 || len(b) != 1 || a[0] != b[0] || !cached[0] || strings.Contains(a[0], "pin") || !strings.HasPrefix(a[0], "ok ") {
		t.Fatalf("first %q, second %q (cached %v)", a, b, cached)
	}
}
