package eval_test

import (
	"bytes"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0/eval/casegen"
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
				stdout := strings.Join(lines, "\n") + "\n"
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
	stripped := strings.ReplaceAll(strings.ReplaceAll(out, " (evaluated)\n", "\n"), " (cached)\n", "\n")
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
