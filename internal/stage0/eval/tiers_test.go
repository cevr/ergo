package eval_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0/eval/casegen"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestTiersAgree is FT1's tier agreement (TESTSPEED plan §4.1): for each
// seed's programs (casegen's case plans, and assertGen's asserts, laws
// and tests of seeded bounds), every obligation the evaluator decides
// (eval.VerdictLine reports a line) has, in the native runner's output of
// `ergo test FILE --seed N`, exactly that line: the verdict, the case
// number, the shrunk and drawn arguments, the report after "): " and a
// law's replay line. When the evaluator decides the whole package
// (eval.Summary), its standard output is the native run's, byte for byte,
// with the same exit status and error line; a body defect fails only its
// own obligation, and the run goes on, on both tiers (GO-DEFECT-TIERS-JOIN),
// so the defect program's whole run is compared like every other. A defect
// report's site is the one field the two runs do not share: the evaluator
// names the faulting expression's column and the built binary names the
// line and writes 0 (a Go panic's stack keeps no column; sameBuiltRun and
// defectLineAgrees hold each side to its exact value). The seeds must
// reach a pass, a proved pass, a shrunk refutation, a refuted law and a
// shown comparison. A failing seed prints the source, both outputs and the
// replay command.
//
// One line differs, by name: under a refuted drawn case the evaluator, as
// the self-hosted route, prints the pin that keeps it, "pin (6)," (docs/spec/
// runtime.md, Verdicts), and the lowered Go runner does not yet (Left of
// ROUTES-CARRY-PIN-AND-OVER: its drawn runs and value printer are lower's
// lawcontexts.go and literal.go). withoutPaste drops that line from the
// evaluator's side only; the test fails when the lowered runner prints one,
// so the exclusion ends with the difference.
//
// It builds Go because the other tier is the built test binary: only its
// run prints the native line, and the evaluator may not import lower to
// write it. It is the full tier's (-short skips it); each test binary runs
// under proclimit's memory bound.
//
// Mutants only it kills (testdata/mutants.json): oracle-ft1-law-replay-
// seedless, oracle-ft1-message-site-unnamed, oracle-ft1-shown-operands-
// dropped, oracle-ft1-string-diff-dropped, oracle-ft1-summary-failed-
// uncounted.
func TestTiersAgree(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds the native test binaries")
	}
	first, last := uint64(1), uint64(3)
	if s := os.Getenv("ERGO_TIERS_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		first, last = n, n
	}
	ergo := buildErgo(t)
	reached := map[string]bool{}
	for seed := first; seed <= last; seed++ {
		for _, prog := range []struct{ name, src string }{
			{"cases", casegen.Generate(seed).Source},
			{"asserts", assertGen(seed)},
			{"holds", holdsGen(seed)},
			{"defect", holdsGen(seed) + "\ntest Boom(n int) {\n\tassert 10 / (n - n) == 0\n}\n\ntest After() {\n\tassert true\n}\n"},
			{"budget", budgetGen(seed)},
			{"harness", harnessGen(seed)},
		} {
			dir := filepath.Join(t.TempDir(), fmt.Sprintf("%s%d", prog.name, seed))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "main.ergo")
			if err := os.WriteFile(file, []byte(prog.src), 0o644); err != nil {
				t.Fatal(err)
			}
			f, err := syntax.Parse(prog.src)
			if err != nil {
				t.Fatalf("seed %d %s: %v\n%s", seed, prog.name, err, prog.src)
			}
			f.Name = "main.ergo" // as ergo test names the file it reads
			pkg, ds := check.Check("main", []*syntax.File{f}, nil)
			if len(ds) > 0 {
				t.Fatalf("seed %d %s: %v\n%s", seed, prog.name, ds, prog.src)
			}
			b := eval.DefaultBudget()
			b.Seed, b.Source = seed, file
			rep, err := eval.Run(pkg, b)
			if err != nil {
				t.Fatal(err)
			}
			native, nativeErr, nativeExit := runNativeTests(t, ergo, file, seed)
			if withoutPaste(native) != native {
				t.Fatalf("seed %d %s: the lowered tier now prints the paste line; delete this exclusion (withoutPaste)\n%s", seed, prog.name, native)
			}
			// Refuted drawn laws persist shrunk tapes into ergo.cases beside
			// main.ergo; remove it between runs in dir so the default tier and
			// the FT2 --native rerun compare against the same clean corpus
			// while keeping the lawcache verdict store populated.
			_ = os.Remove(filepath.Join(dir, "ergo.cases"))
			if runDefaultTests(t, ergo, file, seed, prog.src, native, nativeErr, nativeExit) {
				reached["evaluated"] = true
				if strings.Contains(native, "\nok law ") || strings.HasPrefix(native, "ok law ") {
					// Both tiers have now stored this package's law
					// verdicts; --native (the gate) must still run every
					// law, never print one from the store (FT2).
					_ = os.Remove(filepath.Join(dir, "ergo.cases"))
					again, _, _ := runErgoTest(t, ergo, file, seed, "--native", "--count", "1")
					if again != native {
						t.Fatalf("seed %d %s: a second ergo test --native read the verdict store\nfirst:\n%s\nsecond:\n%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, prog.name, native, again, seed)
					}
					reached["native rerun"] = true
				}
			}
			if lines, stderr, exit, ok := eval.Summary(rep.Results, file); ok {
				// The evaluator decides the package: the whole run is its.
				stdout := withoutPaste(strings.Join(lines, "\n") + "\n")
				if !sameBuiltRun(stdout, native) || exit != nativeExit || (stderr != "" && !strings.Contains("\n"+nativeErr, "\n"+stderr+"\n")) {
					t.Fatalf("seed %d %s: the evaluator's run is not the native runner's\nevaluator (exit %d, stderr %q):\n%s\nnative (exit %d, stderr %q):\n%s\n%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, prog.name, exit, stderr, stdout, nativeExit, nativeErr, native, prog.src, seed)
				}
				reached[fmt.Sprintf("summary exit %d", exit)] = true
			}
			for _, r := range rep.Results {
				line, ok := eval.VerdictLine(r, file)
				if !ok {
					continue
				}
				line = withoutPaste(line)
				if !nativeHas(native, line) && !(prog.name == "defect" && r.Name == "Boom" && defectLineAgrees(line, native, prog.src)) {
					t.Fatalf("seed %d %s: %s: the evaluator's line is not the native runner's\nevaluator: %s\nnative:\n%s\n%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, prog.name, r.Name, line, native, prog.src, seed)
				}
				switch {
				case r.Status == eval.Passed && r.Evidence == "proved":
					reached["proved"] = true
				case r.Status == eval.Passed:
					reached["passed"] = true
				case r.Drawn != nil:
					reached["shrunk"] = true
				}
				if r.Status == eval.Refuted && strings.HasPrefix(r.Name, "law ") {
					reached["law"] = true
				}
				if strings.Contains(r.Message, ": left ") {
					reached["shown"] = true
				}
				if prog.name == "harness" && r.Status == eval.Refuted {
					// The one printability rule (check.ShownCompare): a
					// comparison of the package's printable types shows its
					// operands, one of another package's type does not.
					shown := strings.Contains(r.Message, ": left ")
					if shown != !strings.HasPrefix(r.Name, "Hidden") {
						t.Fatalf("seed %d harness: %s shows its operands: %v\n%s\n%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, r.Name, shown, r.Message, prog.src, seed)
					}
					reached[fmt.Sprintf("harness shown %v", shown)] = true
				}
			}
			if prog.name == "harness" {
				replayHarness(t, ergo, seed, prog.src, native)
				reached["harness replay"] = true
			}
		}
	}
	if first == last {
		return
	}
	for _, k := range []string{"passed", "proved", "shrunk", "law", "shown", "summary exit 0", "summary exit 1", "evaluated", "native rerun", "harness shown true", "harness shown false", "harness replay"} {
		if !reached[k] {
			t.Fatalf("the seeds never reached a %s verdict (reached %v)", k, reached)
		}
	}
}

// withoutPaste is a run's output less each paste line: a tab, "pin (" to
// "),", at most one in the report of a refuted drawn case (a FAIL line that
// names its seed), after its message. Every other line stays.
func withoutPaste(out string) string {
	lines := strings.Split(out, "\n")
	kept := lines[:0]
	drawn := false
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "FAIL "):
			drawn = strings.Contains(line, ", seed ")
		case strings.HasPrefix(line, "ok ") || strings.HasPrefix(line, "skip "):
			drawn = false
		case drawn && strings.HasPrefix(line, "\tpin (") && strings.HasSuffix(line, "),"):
			drawn = false
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

// nativeHas reports whether the native output holds the verdict line
// whole: it starts a line, and what follows it starts the next verdict
// ("ok ", "FAIL ", "skip "), the summary ("PASS (") or ends the output, so a line that leaves out
// the native report's last lines (a diff, a replay) does not match.
func nativeHas(native, line string) bool {
	text := "\n" + native
	for from := 0; ; {
		i := strings.Index(text[from:], "\n"+line+"\n")
		if i < 0 {
			return false
		}
		rest := text[from+i+len(line)+2:]
		if rest == "" || strings.HasPrefix(rest, "ok ") || strings.HasPrefix(rest, "FAIL ") || strings.HasPrefix(rest, "skip ") || strings.HasPrefix(rest, "PASS (") {
			return true
		}
		from += i + 1
	}
}

// defectReport splits a defect report at its site: pre is every byte
// before the site ("FAIL Name (...): defect: <reason> at "), file is the
// file the site names, and ln and col its line and column. The report ends
// the line (a law's replay lines follow it). ok is false when line carries
// no defect report.
func defectReport(line string) (pre, file string, ln, col int, ok bool) {
	const marker = ": defect: "
	i := strings.Index(line, marker)
	if i < 0 {
		return "", "", 0, 0, false
	}
	rest := line[i+len(marker):]
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	j := strings.LastIndex(rest, " at ")
	if j < 0 {
		return "", "", 0, 0, false
	}
	pre = line[:i+len(marker)+j]
	site := rest[j+4:]
	k := strings.LastIndexByte(site, ':')
	if k < 0 {
		return "", "", 0, 0, false
	}
	col, err := strconv.Atoi(site[k+1:])
	if err != nil {
		return "", "", 0, 0, false
	}
	site = site[:k]
	k = strings.LastIndexByte(site, ':')
	if k < 0 {
		return "", "", 0, 0, false
	}
	ln, err = strconv.Atoi(site[k+1:])
	if err != nil {
		return "", "", 0, 0, false
	}
	return pre, site[:k], ln, col, true
}

// sameDefectReport is one defect report's agreement between the evaluator
// and the built binary: everything but the site's column equal, the
// evaluator naming the faulting expression's column (never 0), and the
// built binary naming the same file and line and writing column 0, since a
// Go panic's stack keeps the line and not the expression's column
// (runtime/v1/defect.go). A built binary that starts printing the column,
// or an evaluator that loses it, is a disagreement.
func sameDefectReport(evaluated, native string) bool {
	ep, ef, el, ec, eok := defectReport(evaluated)
	np, nf, nl, nc, nok := defectReport(native)
	return eok && nok && ep == np && ef == nf && el == nl && ec > 0 && nc == 0
}

// sameBuiltRun reports whether native is evaluated byte for byte, except
// that every defect report takes the one difference sameDefectReport
// holds: the built binary writes the site's column 0. A defect report the
// two runs write identically is a disagreement too, so a built binary that
// learns the column turns this red.
func sameBuiltRun(evaluated, native string) bool {
	el := strings.Split(evaluated, "\n")
	nl := strings.Split(native, "\n")
	if len(el) != len(nl) {
		return false
	}
	for i := range el {
		if el[i] == nl[i] {
			if _, _, _, _, ok := defectReport(el[i]); ok {
				return false
			}
			continue
		}
		if !sameDefectReport(el[i], nl[i]) {
			return false
		}
	}
	return true
}

// srcPosition is the 1-based line and column of the first occurrence of
// text in src.
func srcPosition(src, text string) (line, col int) {
	i := strings.Index(src, text)
	if i < 0 {
		return 0, 0
	}
	return 1 + strings.Count(src[:i], "\n"), i - strings.LastIndexByte(src[:i], '\n')
}

// defectLineAgrees holds the evaluator's defect line for the generated
// defect program (Boom's 10 / (n - n)) to the native run's: the evaluator
// names the faulting expression's source position, the line and column of
// "10 / (n - n)" in src, and the built binary names the same file, line
// and reason and writes column 0.
func defectLineAgrees(line, native, src string) bool {
	wantLine, wantCol := srcPosition(src, "10 / (n - n)")
	if wantCol == 0 {
		return false
	}
	ep, ef, el, ec, ok := defectReport(line)
	if !ok || el != wantLine || ec != wantCol {
		return false
	}
	for _, have := range strings.Split(native, "\n") {
		np, nf, nl, nc, ok := defectReport(have)
		if ok && np == ep && nf == ef && nl == el && nc == 0 {
			return true
		}
	}
	return false
}

// runNativeTests runs `ergo test --native file --seed seed` under the
// memory bound and returns its standard output, standard error and exit
// status.
func runNativeTests(t *testing.T, ergo, file string, seed uint64) (string, string, int) {
	return runErgoTest(t, ergo, file, seed, "--native")
}

// runDefaultTests is the CLI half of the agreement (TESTSPEED FT1, CS's
// side): `ergo test file --seed seed --fresh`, which the evaluator answers
// when it decides the whole package, prints what the native run (`--native`,
// given as native, nativeErr and nativeCode) prints, each verdict line
// ending " (evaluated)", and exits with its status; the native run prints
// no such line. --fresh is the byte-for-byte law's precondition: the proof
// plan otherwise answers the obligations an earlier program of this process
// proved (it prints their lines in source order and the evaluator counts
// only the rest), and it would never run the rest through the evaluator.
// It reports whether the evaluator answered.
//
// Mutants only it kills: ft-incomplete-reads-as-pass, ft-undecided-dropped,
// ft-seed-not-shared, ft-evidence-says-native (internal/stage0front) and
// ft1-native-flag-ignored (cmd/ergo).
func runDefaultTests(t *testing.T, ergo, file string, seed uint64, src, native, nativeErr string, nativeCode int) bool {
	t.Helper()
	out, errText, code := runErgoTest(t, ergo, file, seed, "--fresh")
	evaluated := strings.Contains(out, " (evaluated)\n")
	// The native run left its law verdicts in the store, so this run may
	// print one " (cached)" (lawcache).
	stripped := withoutPaste(strings.ReplaceAll(strings.ReplaceAll(out, " (evaluated)\n", "\n"), " (cached)\n", "\n"))
	if strings.Contains(native, " (evaluated)") || !sameBuiltRun(stripped, native) || code != nativeCode || errorLines(errText) != errorLines(nativeErr) {
		t.Fatalf("seed %d: ergo test and ergo test --native disagree (evaluated: %v)\nsource:\n%s\nergo test (exit %d):\n%s%s\nergo test --native (exit %d):\n%s%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, evaluated, src, code, out, errText, nativeCode, native, nativeErr, seed)
	}
	return evaluated
}

// errorLines are the "error: " lines of a run's standard error, the test
// binary's, without the CLI's notes (a toolchain build).
func errorLines(stderr string) string {
	var b strings.Builder
	for _, line := range strings.SplitAfter(stderr, "\n") {
		if strings.HasPrefix(line, "error: ") {
			b.WriteString(line)
		}
	}
	return b.String()
}

// budgetGen is a program whose one failing test the evaluator leaves
// incomplete (its loop outruns the default budget of steps) beside a test
// it decides: the native binary must answer the whole package, so the
// failure is reported, not dropped or read as a pass.
func budgetGen(seed uint64) string {
	return fmt.Sprintf(`func spin(k int) int {
	let mut n = 0
	for n < k {
		n = n + 1
	}
	n
}

test Quick() {
	assert spin(%d) == %d
}

test Spins() {
	assert spin(2000000) == 1
}
`, seed, seed)
}

// runErgoTest runs `ergo test file --seed seed` with extra flags under
// the memory bound and returns its standard output, standard error and
// exit status.
func runErgoTest(t *testing.T, ergo, file string, seed uint64, extra ...string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(ergo, append([]string{"test", file, "--seed", strconv.FormatUint(seed, 10)}, extra...)...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = filepath.Dir(file), &stdout, &stderr
	err := proclimit.Run(cmd, proclimit.DefaultLimit)
	var exit *exec.ExitError
	code := 0
	switch {
	case errors.As(err, &exit):
		code = exit.ExitCode()
	case err != nil:
		t.Fatalf("ergo test %s: %v\n%s", file, err, stderr.String())
	}
	return stdout.String(), stderr.String(), code
}

// harnessGen is a program of harnessed tests (std gen's Property): each
// draws, and all but Holds fail on a seeded bound. Show* compare values of
// types the runner prints (int, a defined int, a record of the package, a
// slice, a string of two lines); Hidden compares gen.Tape, a type of
// another package, whose operands no report shows.
func harnessGen(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x4a12))
	k, c, p, d, h := 1+r.IntN(150), 1+r.IntN(90), r.IntN(20), r.IntN(10), r.IntN(10)
	return fmt.Sprintf(`import gen

type Pair { A int, B bool }

type Celsius int

test ShowInt {
	let n = gen.IntIn(0, 200)
	assert n < %d
}

test ShowCelsius {
	let t = Celsius(gen.IntIn(0, 100))
	assert t < Celsius(%d)
}

test ShowPair {
	let n = gen.IntIn(0, 20)
	assert Pair{A: n, B: true} != Pair{A: %d, B: true}
}

test ShowList {
	let xs = gen.ListOf(0, 6, func() int needs gen.Draws { gen.IntIn(0, 9) })
	assert xs == []int{}
}

test ShowText {
	let n = gen.IntIn(0, 9)
	assert "line\n\(n)" != "line\n%d"
}

test Hidden {
	let n = gen.IntIn(0, 9)
	assert gen.Tape{Size: 0, Draws: []uint64{uint64(n)}} != gen.Tape{Size: 0, Draws: []uint64{uint64(%d)}}
}

test Holds {
	let n = gen.IntIn(0, 9)
	assert n >= 0
}
`, k, c, p, d, h)
}

// replayHarness runs, from another working directory, the replay command
// each refuted harnessed test's report ends with (gen.Property's last
// line): it is executable as printed, and reruns the same refutation, the
// FAIL line the native run printed for that test. Mutant only it kills:
// harness-replay-sourceless (check, testdata/mutants.json).
func replayHarness(t *testing.T, ergo string, seed uint64, src, native string) {
	t.Helper()
	fails := map[string]string{}
	var name string
	for _, line := range strings.Split(native, "\n") {
		if rest, ok := strings.CutPrefix(line, "FAIL "); ok && !strings.HasPrefix(rest, "(") {
			name, _, _ = strings.Cut(rest, ":")
			fails[name] = line
			continue
		}
		cmdline, ok := strings.CutPrefix(line, "\treplay: ergo test ")
		if !ok || fails[name] == "" {
			continue
		}
		args := append([]string{"test"}, strings.Fields(cmdline)...)
		var stdout, stderr bytes.Buffer
		cmd := exec.Command(ergo, args...)
		cmd.Dir, cmd.Stdout, cmd.Stderr = t.TempDir(), &stdout, &stderr
		if err := proclimit.Run(cmd, proclimit.DefaultLimit); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("ergo %s: %v", strings.Join(args, " "), err)
			}
		}
		// The replay runs the whole package, which the evaluator answers
		// when it decides it: its verdict carries the mark the native run
		// does not (GO-TESTEXEC-DEFECT-ISOLATE made a selection ask the
		// evaluator first), and the refutation is the same line.
		replayed := strings.ReplaceAll(stdout.String(), " (evaluated)", "")
		if !strings.Contains("\n"+replayed, "\n"+fails[name]+"\n") {
			t.Fatalf("seed %d harness: the replay of %s, run elsewhere, is not its refutation\nreplay: ergo %s\nwant: %s\ngot:\n%s%s\n%s\nreplay: ERGO_TIERS_SEED=%d go test -run '^TestTiersAgree$' ./internal/stage0/eval", seed, name, strings.Join(args, " "), fails[name], stdout.String(), stderr.String(), src, seed)
		}
		fails[name] = ""
	}
	for n, line := range fails {
		if line != "" && !strings.HasPrefix(n, "law ") && !strings.Contains(line, "(evaluated)") {
			t.Fatalf("seed %d harness: %s has no replay command\n%s", seed, n, native)
		}
	}
}

// holdsGen is a program whose tests and laws hold, with seeded bounds: an
// example, a property, a drawn law and a listed one.
func holdsGen(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x401d))
	k := 1 + r.IntN(1000)
	return fmt.Sprintf(`func clamp(n int) int {
	if n > %d {
		return %d
	}
	n
}

test Example() {
	assert clamp(%d) == %d
}

test Clamped(n int) {
	assert clamp(n) <= %d
}

law Idempotent(n int) {
	clamp(clamp(n)) == clamp(n)
}

law Either(a bool, b bool) {
	a || !a || b
}
`, k, k, k+1, k, k)
}

// assertGen is a program of asserts, tests and laws with seeded bounds: a
// shown comparison of ints, of strings over more than one line (a diff),
// of a record; an assert the report does not show; a test with no
// parameters; a refuted drawn law and a refuted listed one; and passes.
func assertGen(seed uint64) string {
	r := rand.New(rand.NewPCG(seed, 0x71e5))
	k, l, m := 1+r.IntN(500), 1+r.IntN(4), 2+r.IntN(6)
	return fmt.Sprintf(`type Pair { A int, B bool }

func twice(n int) int { n + n }

test Bound(n int) {
	assert twice(n) < %d
}

test Lines(s string) {
	assert s + "\nend" == "start\nend"
}

test Record(a int) {
	assert Pair{A: a, B: true} == Pair{A: 0, B: true}
}

test Plain(xs []int) {
	assert len(xs) < %d && true
}

test Fixed() {
	assert twice(%d) == %d
}

test Holds(n int8) {
	assert twice(int(n)) == int(n) * 2
}

law Small(n int) {
	n < %d
}

law Flags(a bool, b bool) {
	a || b
}

law Commutes(a int, b int) {
	a + b == b + a
}
`, 2*k, l, m, 2*m+1, k)
}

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
// eval-stage0-cached-pins-dropped, eval-stage0-provider-pasted,
// eval-stage0-built-provider-pasted, syntax-inspect-skips-the-clauses.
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
	lawClausesNoPaste(t)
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

// lawClausesNoPaste: a refuted drawn case prints no pin line when one of
// its values has no literal a pin can hold, here a capability's provider
// (runtime.md, Verdicts).
func lawClausesNoPaste(t *testing.T) {
	t.Helper()
	// With a constructor the provider is drawn through it; without one its
	// fields are drawn.
	for _, ctor := range []string{"func NewP(n int) P { P{N: n} }\n\n", ""} {
		src := "type Reader { Read() int }\n\ntype P { N int } implements Reader\n\n" + ctor + "func Read(p P) int { p.N }\n\nlaw L(r Reader, n int) {\n\tr.Read() != r.Read() && n == n\n}\n"
		lines, _, err := lawClausesRun(src, lawClausesStore{})
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		if len(lines) != 1 || !strings.HasPrefix(lines[0], "FAIL law L") || strings.Contains(lines[0], "\tpin (") {
			t.Fatalf("want one FAIL with no pin line, got %q\n%s", lines, src)
		}
	}
}
