package selfhostcheck

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// TestSelfHostedTestAgreesWithErgo is the verdict agreement of the
// self-hosted CLI's `ergo test` (compiler/cmd/ergo, compiler/testexec)
// with the Go-built bin/ergo, the reference model, over seeded generated
// packages: tests that pass, fail by an assert and fail by an escaped
// failure, a test or law whose body defects (an index out of range, a
// division by zero) among the passing and failing ones and with obligations
// before and after it, tests over the forms the evaluator compiles (unions
// matched by positional, keyed, as and alternative patterns, value matches,
// mut parameters, borrows of fields and elements, loops over ranges, slices
// and maps, closures, catch, tuples, slices, interpolation), each
// asserting what the generator computed or one off it, laws that hold and
// that a drawn case refutes, run whole or
// selected by --run, --law and --skip-law (a name that matches and one that
// does not), and, beside the seeds, the one fixed defect program (a body
// defect between passing tests, a failing test and laws), whose decided
// text a generator cannot pin. Each side runs in a fresh copy of the
// package (bin/ergo writes ergo.cases after a refutation). Where the
// self-hosted runner
// answers, its stdout, its error line and its exit equal bin/ergo's, the
// evaluated mark aside (bin/ergo answers some of these with its compiled
// binary, the self-hosted runner from its evaluator: same verdict, same
// text; a defect position whose compiled-tier column is 0 agrees with the
// evaluator's exact column on the same file and line unless bin/ergo decided
// the line by evaluation); where it refuses (exit 2), bin/ergo answered from its compiled
// binary too (no evaluated line), and each verdict it decided before
// refusing is one of bin/ergo's lines. A failing seed prints the package
// source, both outputs and the replay command.
//
// It builds Go because the property runs the two CLIs as their users do,
// as processes over packages on disk, and bin/ergo's compiled tier builds
// a test binary; no in-process check runs both. ERGO_TEST_CLI and
// ERGO_TEST_SELF_CLI name prebuilt CLIs; ERGO_TESTEXEC_SEED replays one
// seed.
func TestSelfHostedTestAgreesWithErgo(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	goCLI := ergoCLI(t, ctx)
	selfCLI := selfHostedCLI(t, ctx, goCLI)
	seeds := []uint64{}
	if s := os.Getenv("ERGO_TESTEXEC_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("ERGO_TESTEXEC_SEED: %v", err)
		}
		seeds = append(seeds, n)
	} else {
		for s := uint64(1); s <= 48; s++ {
			seeds = append(seeds, s)
		}
	}
	// The self-hosted CLI carries no standard library: it reads the
	// repository's (bin/ergo ignores ERGO_STD).
	std, err := filepath.Abs(filepath.Join("..", "..", "std"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ERGO_STD", std)
	compiled := map[string]int{}
	for _, seed := range seeds {
		src, args := genTestexecCase(seed)
		self := runTestexecCase(t, ctx, selfCLI, src, append(args, "--eval-kinds"))
		self.stderr = takeKinds(self.stderr, compiled)
		ref := runTestexecCase(t, ctx, goCLI, src, args)
		if why := testexecDisagreement(self, ref); why != "" {
			t.Errorf("seed %d: %s\nsource (p/p.ergo):\n%s\nargs: %v\n--- self-hosted (exit %d)\n%s--- stderr\n%s--- bin/ergo (exit %d)\n%s--- stderr\n%s\nreplay: ERGO_TESTEXEC_SEED=%d go test ./internal/selfhostcheck -run TestSelfHostedTestAgreesWithErgo",
				seed, why, src, args, self.exit, self.stdout, self.stderr, ref.exit, ref.stdout, ref.stderr, seed)
		}
	}
	// The coverage law: over the seeds, the evaluator compiled every kind
	// the generator makes at least once, by the evaluator's own counter
	// (--eval-kinds), so a kind cannot fall out of the generator unseen.
	if len(seeds) > 1 {
		for _, k := range testexecGenerated {
			if compiled[k] == 0 {
				t.Errorf("coverage: the evaluator compiled no %s over %d generated packages; compiled %v", k, len(seeds), compiled)
			}
		}
	}
	// The fixed defect program, beside the seeds: a body defect's decided
	// text (its reason, its site, the order of the obligations after it,
	// the exit) must not depend on what the generator draws today.
	args := []string{"test", "--fresh", "./p"}
	self := runTestexecCase(t, ctx, selfCLI, fixedDefectProgram, args)
	ref := runTestexecCase(t, ctx, goCLI, fixedDefectProgram, args)
	if why := testexecDisagreement(self, ref); why != "" {
		t.Errorf("defect: %s\nsource (p/p.ergo):\n%s\nargs: %v\n--- self-hosted (exit %d)\n%s--- stderr\n%s--- bin/ergo (exit %d)\n%s--- stderr\n%s\nreplay: go test ./internal/selfhostcheck -run TestSelfHostedTestAgreesWithErgo",
			why, fixedDefectProgram, args, self.exit, self.stdout, self.stderr, ref.exit, ref.stdout, ref.stderr)
	}
}

// testexecGenerated are the kinds of compiler/eval (eval.KindsCompiled's
// names) the generator makes; the kinds it compiles that are not here are
// the request's NOT COVERED list.
var testexecGenerated = []string{
	"KAssertStmt", "KExprStmt", "KDeclStmt", "KAssignStmt", "KReturnStmt", "KBlockStmt", "KIfStmt",
	"KSwitchStmt", "KTypeSwitchStmt", "KForStmt", "KRangeStmt", "KBranchStmt",
	"KIdent", "KBasicLit", "KBinaryExpr", "KUnaryExpr", "KStarExpr", "KParenExpr", "KCallExpr",
	"KSelectorExpr", "KIndexExpr", "KSliceExpr", "KTupleExpr", "KCompositeLit", "KKeyValueExpr",
	"KInterpolatedString", "KFuncLit", "KTryExpr", "KCatchExpr",
	"PatWild", "PatBind", "PatConst", "PatRecord", "PatAs", "PatOr", "PatTuple", "PatType",
}

const kindsNote = "ergo test: evaluator compiled "

// takeKinds is stderr without the --eval-kinds note, whose Name=count
// pairs it adds to into.
func takeKinds(stderr string, into map[string]int) string {
	var keep []string
	for _, line := range strings.SplitAfter(stderr, "\n") {
		if !strings.HasPrefix(line, kindsNote) {
			keep = append(keep, line)
			continue
		}
		_, pairs, _ := strings.Cut(strings.TrimSpace(strings.TrimPrefix(line, kindsNote)), ": ")
		for _, p := range strings.Fields(pairs) {
			name, n, _ := strings.Cut(p, "=")
			c, _ := strconv.Atoi(n)
			into[name] += c
		}
	}
	return strings.Join(keep, "")
}

// selfCLIBuildLimit is the memory limit of the Go-built CLI's build of
// compiler/cmd/ergo: that build peaks at 4,125,144 KiB (3.93 GiB) RSS
// (measured 2026-12-16, /usr/bin/time -v on "bin/ergo build -o X
// ./cmd/ergo" in compiler/ with ERGO_PROGRAM_MEMORY=0; main 552
// 9707feb8b3 peaked at 3,790,764 KiB), above proclimit.DefaultLimit, so it
// gets 5 GiB; the programs the tests then run keep the default.
const selfCLIBuildLimit uint64 = 5 << 30

// selfHostedCLI is ERGO_TEST_SELF_CLI, else the self-hosted CLI goCLI
// builds from compiler/cmd/ergo.
func selfHostedCLI(t *testing.T, ctx context.Context, goCLI string) string {
	t.Helper()
	if p := os.Getenv("ERGO_TEST_SELF_CLI"); p != "" {
		return p
	}
	bin := filepath.Join(t.TempDir(), "ergo-self")
	if out, err := runCompilerUnder(t, ctx, selfCLIBuildLimit, goCLI, "build", "-o", bin, "./cmd/ergo"); err != nil {
		t.Fatalf("build the self-hosted ergo: %v\n%s", err, out)
	}
	return bin
}

type testexecRun struct {
	stdout, stderr string
	exit           int
}

// testexecFeature is one family of generated test bodies: the
// declarations it needs (by name, written once per package) and a body
// whose asserts compare what the program computes with what the generator
// computed (off by one in a drawn share, so failing asserts' text is
// compared too).
type testexecFeature struct {
	decls []string
	body  func(r *rand.Rand, want func(int) int) string
}

// testexecDecls are the declarations the features share, by name.
var testexecDecls = map[string]string{
	"Shape":     "type Shape = Sq{Side int} | Rect{W int, H int} | Dot{}\n",
	"Two":       "type Two = A{N int} | B{N int}\n",
	"Acc":       "type Acc { n int, xs []int }\n",
	"Holder":    "type Holder { acc Acc, k int }\n",
	"area":      "func area(s Shape) int {\n\tmatch s {\n\tcase Sq{n}:\n\t\tn * n\n\tcase Rect{W: w, H: h}:\n\t\tw * h\n\tcase Dot:\n\t\t0\n\t}\n}\n",
	"width":     "func width(s Shape) int {\n\tmatch s {\n\tcase Rect as r:\n\t\tr.W\n\tcase _:\n\t\t-1\n\t}\n}\n",
	"two":       "func two(t Two) int {\n\tmatch t {\n\tcase A{N: n}, B{N: n}:\n\t\tn\n\t}\n}\n",
	"small":     "func small(n int) string {\n\tmatch n {\n\tcase 0:\n\t\t\"zero\"\n\tcase 1, 2:\n\t\t\"few\"\n\tcase _:\n\t\t\"many\"\n\t}\n}\n",
	"flag":      "func flag(b bool) int {\n\tmatch b {\n\tcase true:\n\t\t1\n\tcase false:\n\t\t0\n\t}\n}\n",
	"bump":      "func bump(a mut Acc, k int) {\n\ta.n = a.n + k\n\ta.xs = a.xs.Append(k)\n}\n",
	"readN":     "func readN(a mut Acc) int {\n\ta.n + a.xs.Len()\n}\n",
	"row":       "func row(a mut Acc, k int) int {\n\tbump(a, k)\n\ta.n\n}\n",
	"inc":       "func inc(n mut int) {\n\t*n = *n + 1\n}\n",
	"sumTo":     "func sumTo(n int, skip int) int {\n\tlet mut s = 0\n\tfor i in 0..n {\n\t\tif i == skip {\n\t\t\tcontinue\n\t\t}\n\t\ts += i\n\t}\n\ts\n}\n",
	"sumSlice":  "func sumSlice(xs []int) int {\n\tlet mut s = 0\n\tfor i, x in xs {\n\t\ts = s + x*(i+1)\n\t}\n\ts\n}\n",
	"sumMap":    "func sumMap(m Map[string, int]) int {\n\tlet mut s = 0\n\tfor _, v in m {\n\t\ts = s + v\n\t}\n\ts\n}\n",
	"firstOver": "func firstOver(xs []int, k int) int {\n\tlet mut i = 0\n\tfor {\n\t\tif i >= xs.Len() {\n\t\t\treturn -1\n\t\t}\n\t\tif xs[i] > k {\n\t\t\tbreak\n\t\t}\n\t\ti = i + 1\n\t}\n\txs[i]\n}\n",
	"caught":    "func caught(n int) int {\n\tlet v = boom(n) catch {\n\tcase Boom as b:\n\t\treturn b.Code * 10\n\t}\n\tv\n}\n",
	"eqRune":    "func eqRune(s string, i int) bool {\n\tlet c = if i < s.Len() { s[i] } else { byte(0) }\n\tc == '='\n}\n",
}

func ints(xs []int) string {
	var parts []string
	for _, x := range xs {
		parts = append(parts, fmt.Sprint(x))
	}
	return "[]int{" + strings.Join(parts, ", ") + "}"
}

// testexecFeatures are the generated bodies beyond the base three, one per
// kind the evaluator compiles (testexecCovered names which).
var testexecFeatures = []testexecFeature{
	{[]string{"Shape", "area"}, func(r *rand.Rand, want func(int) int) string {
		switch r.IntN(3) {
		case 0:
			s := r.IntN(9)
			return fmt.Sprintf("\tassert area(Sq{Side: %d}) == %d\n", s, want(s*s))
		case 1:
			w, h := r.IntN(9), r.IntN(9)
			return fmt.Sprintf("\tassert area(Rect{W: %d, H: %d}) == %d\n", w, h, want(w*h))
		}
		return fmt.Sprintf("\tassert area(Dot) == %d\n", want(0))
	}},
	{[]string{"Shape", "width"}, func(r *rand.Rand, want func(int) int) string {
		if r.IntN(2) == 0 {
			w := r.IntN(9)
			return fmt.Sprintf("\tassert width(Rect{W: %d, H: 1}) == %d\n", w, want(w))
		}
		return fmt.Sprintf("\tassert width(Sq{Side: 2}) == %d\n", want(-1))
	}},
	{[]string{"Two", "two"}, func(r *rand.Rand, want func(int) int) string {
		n := r.IntN(50)
		v := "A"
		if r.IntN(2) == 0 {
			v = "B"
		}
		return fmt.Sprintf("\tassert two(%s{N: %d}) == %d\n", v, n, want(n))
	}},
	{[]string{"small"}, func(r *rand.Rand, want func(int) int) string {
		n := r.IntN(5)
		s := "many"
		if n == 0 {
			s = "zero"
		} else if n <= 2 {
			s = "few"
		}
		if want(0) != 0 {
			s += "!"
		}
		return fmt.Sprintf("\tassert small(%d) == %q\n", n, s)
	}},
	{[]string{"flag"}, func(r *rand.Rand, want func(int) int) string {
		if r.IntN(2) == 0 {
			return fmt.Sprintf("\tassert flag(true) == %d\n", want(1))
		}
		return fmt.Sprintf("\tassert flag(false) == %d\n", want(0))
	}},
	{[]string{"Acc", "bump", "readN"}, func(r *rand.Rand, want func(int) int) string {
		k1, k2 := r.IntN(9), r.IntN(9)
		return fmt.Sprintf("\tlet mut a = Acc{n: 0, xs: []int{}}\n\tbump(&a, %d)\n\tbump(&a, %d)\n\tassert readN(&a) == %d\n", k1, k2, want(k1+k2+2))
	}},
	{[]string{"Acc", "Holder", "bump", "row"}, func(r *rand.Rand, want func(int) int) string {
		n0, k1, k2, k3 := r.IntN(9), r.IntN(9), r.IntN(9), r.IntN(9)
		n := n0 + k1 + k2
		n = 2 * (n + k3)
		return fmt.Sprintf("\tlet mut h = Holder{acc: Acc{n: %d, xs: []int{}}, k: 0}\n\tbump(&h.acc, %d)\n\tlet _ = row(&h.acc, %d)\n\tbump(&h.acc, row(&h.acc, %d))\n\tassert h.acc.n == %d && h.acc.xs.Len() == 4\n", n0, k1, k2, k3, want(n))
	}},
	{[]string{"inc"}, func(r *rand.Rand, want func(int) int) string {
		xs := []int{r.IntN(9), r.IntN(9), r.IntN(9)}
		i := r.IntN(3)
		return fmt.Sprintf("\tlet mut ys = %s\n\tinc(&ys[%d])\n\tassert ys[%d] == %d\n", ints(xs), i, i, want(xs[i]+1))
	}},
	{[]string{"sumTo"}, func(r *rand.Rand, want func(int) int) string {
		n, skip := r.IntN(12), r.IntN(12)
		s := 0
		for i := 0; i < n; i++ {
			if i != skip {
				s += i
			}
		}
		return fmt.Sprintf("\tassert sumTo(%d, %d) == %d\n", n, skip, want(s))
	}},
	{[]string{"sumSlice"}, func(r *rand.Rand, want func(int) int) string {
		xs := make([]int, r.IntN(5))
		s := 0
		for i := range xs {
			xs[i] = r.IntN(20)
			s += xs[i] * (i + 1)
		}
		return fmt.Sprintf("\tassert sumSlice(%s) == %d\n", ints(xs), want(s))
	}},
	{[]string{"sumMap"}, func(r *rand.Rand, want func(int) int) string {
		n := r.IntN(4)
		var parts []string
		s := 0
		for i := 0; i < n; i++ {
			v := r.IntN(30)
			s += v
			parts = append(parts, fmt.Sprintf("%q: %d", fmt.Sprintf("k%d", i), v))
		}
		return fmt.Sprintf("\tlet m = Map[string, int]{%s}\n\tassert sumMap(m) == %d\n", strings.Join(parts, ", "), want(s))
	}},
	{[]string{"firstOver"}, func(r *rand.Rand, want func(int) int) string {
		xs := make([]int, r.IntN(5))
		for i := range xs {
			xs[i] = r.IntN(10)
		}
		k := r.IntN(10)
		got := -1
		for _, x := range xs {
			if x > k {
				got = x
				break
			}
		}
		return fmt.Sprintf("\tassert firstOver(%s, %d) == %d\n", ints(xs), k, want(got))
	}},
	{nil, func(r *rand.Rand, want func(int) int) string {
		k, a, b := r.IntN(9), r.IntN(9), r.IntN(9)
		return fmt.Sprintf("\tlet k = %d\n\tlet add = func(x int) int { x + k }\n\tlet mut total = 0\n\tlet acc = func(x int) { total = total + x }\n\tacc(add(%d))\n\tacc(add(%d))\n\tassert total == %d\n", k, a, b, want(2*k+a+b))
	}},
	{[]string{"caught"}, func(r *rand.Rand, want func(int) int) string {
		n := r.IntN(4)
		return fmt.Sprintf("\tassert caught(%d) == %d\n", n, want(n*10))
	}},
	{[]string{"eqRune"}, func(r *rand.Rand, want func(int) int) string {
		src := []string{"a=b", "==", "x", "a>=b"}[r.IntN(4)]
		i := r.IntN(4)
		got := i < len(src) && src[i] == '='
		if want(0) != 0 {
			got = !got
		}
		neg := ""
		if !got {
			neg = "!"
		}
		return fmt.Sprintf("\tassert %seqRune(%q, %d)\n", neg, src, i)
	}},
	{nil, func(r *rand.Rand, want func(int) int) string {
		p := r.IntN(9)
		xs := []int{r.IntN(9), r.IntN(9), r.IntN(9), r.IntN(9)}
		lo := r.IntN(3)
		hi := lo + r.IntN(4-lo)
		sum := 0
		for _, x := range xs[lo:hi] {
			sum += x
		}
		return fmt.Sprintf("\tlet (p, q) = (%d, \"x\")\n\tlet xs = %s\n\tlet ys = xs[%d:%d]\n\tlet mut s = 0\n\tfor y in ys {\n\t\ts += y\n\t}\n\tassert \"\\(p)\\(q)\" == \"%dx\" && (p + 1) * 2 == %d && s == %d && -p == %d\n", p, ints(xs), lo, hi, p, (p+1)*2, sum, want(-p))
	}},
}

// genTestexecCase is seed's package source and its `ergo test` arguments.
func genTestexecCase(seed uint64) (string, []string) {
	r := rand.New(rand.NewPCG(seed, 0x7e57e8ec))
	var b strings.Builder
	b.WriteString("type Boom { Code int, Why string }\n\nfunc boom(n int) int fails Boom {\n\tif n > 0 {\n\t\treturn Boom{Code: n, Why: \"too big\"}\n\t}\n\tn\n}\n\nfunc v() int {\n\t3\n}\n")
	var tests, laws []string
	need := map[string]bool{}
	var bodies []string
	defected := false
	for i := range 1 + r.IntN(6) {
		name := fmt.Sprintf("T%d", i)
		tests = append(tests, name)
		var body string
		switch k := r.IntN(5 + len(testexecFeatures)); {
		case k == 0:
			body = "\tassert v() == 3\n"
		case k == 1:
			body = fmt.Sprintf("\tassert v() == %d\n", 4+r.IntN(5))
		case k == 2:
			body = fmt.Sprintf("\tlet x = try boom(%d)\n\tassert x == 0\n", r.IntN(3))
		case k == 3 || k == 4:
			// A body defect among the passing and failing tests: an index
			// out of range or a division by zero. It is never the first
			// test, so every defect drawn has an obligation before it, and
			// a passing test is appended after the tests when one was.
			if i == 0 {
				body = "\tassert v() == 3\n"
				break
			}
			defected = true
			if k == 3 {
				body = "\tlet xs = []int{}\n\tassert xs[1] == 0\n"
			} else {
				body = "\tassert 10 / (v() - 3) == 0\n"
			}
		default:
			f := testexecFeatures[k-5]
			for _, d := range f.decls {
				need[d] = true
			}
			off := r.IntN(4) == 0
			body = f.body(r, func(x int) int {
				if off {
					return x + 1
				}
				return x
			})
		}
		bodies = append(bodies, fmt.Sprintf("\ntest %s {\n%s}\n", name, body))
	}
	if defected {
		// Z sorts after the drawn names: the usage error's canonical name
		// list is the discovery order (tests sorted, then laws), and the Go
		// route's is source order, so an obligation appended after the drawn
		// ones must sort last too (a follow-up: the two list orders differ
		// for any program whose declarations are not).
		tests = append(tests, "ZAfterDefect")
		bodies = append(bodies, "\ntest ZAfterDefect {\n\tassert v() == 3\n}\n")
	}
	var names []string
	for d := range need {
		names = append(names, d)
	}
	sort.Strings(names)
	for _, d := range names {
		b.WriteString("\n" + testexecDecls[d])
	}
	for _, body := range bodies {
		b.WriteString(body)
	}
	lawDefected := false
	for i := range r.IntN(4) {
		name := fmt.Sprintf("L%d", i)
		laws = append(laws, name)
		switch k := r.IntN(6); k {
		case 4:
			// A law's body defects after the tests: the later laws run.
			lawDefected = true
			fmt.Fprintf(&b, "\nlaw %s(x uint8) {\n\tlet ys = []uint8{}\n\tys[1] == x\n}\n", name)
		case 5:
			lawDefected = true
			fmt.Fprintf(&b, "\nlaw %s(x int) {\n\tx / (x - x) == 0\n}\n", name)
		case 0:
			fmt.Fprintf(&b, "\nlaw %s(x uint8) {\n\tx == x\n}\n", name)
		case 1:
			fmt.Fprintf(&b, "\nlaw %s(x bool) {\n\tx || !x\n}\n", name)
		case 2:
			fmt.Fprintf(&b, "\nlaw %s(x uint8) {\n\tx < uint8(%d)\n}\n", name, 1+r.IntN(255))
		default:
			fmt.Fprintf(&b, "\nlaw %s(x int) {\n\tx < %d\n}\n", name, 1+r.IntN(5000))
		}
	}
	if lawDefected {
		laws = append(laws, "ZAfterDefectLaw")
		fmt.Fprintf(&b, "\nlaw ZAfterDefectLaw(x uint8) {\n\tx == x\n}\n")
	}
	args := []string{"test", "--fresh", "./p"}
	switch r.IntN(6) {
	case 1:
		args = append(args, "--run", tests[r.IntN(len(tests))])
	case 2:
		if len(laws) > 0 {
			args = append(args, "--law", laws[r.IntN(len(laws))])
		}
	case 3:
		if len(laws) > 0 {
			args = append(args, "--skip-law", laws[r.IntN(len(laws))])
		}
	case 4:
		args = append(args, "--run", "Missing")
	case 5:
		args = append(args, "--law", "Missing")
	}
	return b.String(), args
}

// fixedDefectProgram is STAGE0-EVAL-DEFECT-ISOLATE's defect.ergo, the fixed
// program of owner q17: a body defect (Divides divides by zero) between a
// passing test, a law, a failing test and a law after it. It is compared
// beside the seeds because a defect's decided text (its site, its reason,
// the order of the obligations after it, the exit) is not something a
// generator alone pins. The test is named Divides, not Boom, which
// genTestexecCase declares as its failure type.
const fixedDefectProgram = `func clamp(n int) int {
	if n > 294 {
		return 294
	}
	n
}

test Example() {
	assert clamp(295) == 294
}

law Idempotent(n int) {
	clamp(clamp(n)) == clamp(n)
}

test Divides(n int) {
	assert 10 / (n - n) == 0
}

test Wrong() {
	assert clamp(1) == 2
}

test After() {
	assert true
}

law Either(a bool, b bool) {
	a || !a || b
}
`

// runTestexecCase runs cli with args in a fresh module holding src as
// package p, in its own process group, under the kernel memory limit.
func runTestexecCase(t *testing.T, ctx context.Context, cli, src string, args []string) testexecRun {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ergo.mod"), []byte("module agree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p", "p.ergo"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, cli, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = dir
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	exit := 0
	if err := proclimit.Run(cmd, limit); err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("%s %v: %v\n%s%s", cli, args, err, out.String(), errOut.String())
		}
		exit = ee.ExitCode()
	}
	return testexecRun{stdout: out.String(), stderr: errOut.String(), exit: exit}
}

const evaluatedMark = " (evaluated)"

// testexecSite finds a defect position "at <file>:<line>:<col>" in a verdict
// line; a die payload or an assertion's reason may follow the position.
var testexecSite = regexp.MustCompile(` at ([^ \t\r\n:]+):([0-9]+):([0-9]+)`)

// testexecLineAgrees reports whether a self-hosted verdict line agrees with
// bin/ergo's reference line, the evaluated mark aside: the same line, or the
// same line where a defect position has reference column 0 on a line bin/ergo
// did not decide by evaluation (no "(evaluated)" mark), since its compiled
// test binary's Go stack names no column (runtime/v1/defect.go), and the
// self-hosted position names the same file and line. Every other difference
// (a self column 0 against an exact reference column, two different non-zero
// columns, a different line or file, a reference column 0 on an evaluated
// line, a different reason) disagrees.
func testexecLineAgrees(self, ref string) bool {
	refEvaluated := strings.HasSuffix(ref, evaluatedMark)
	self = strings.TrimSuffix(self, evaluatedMark)
	ref = strings.TrimSuffix(ref, evaluatedMark)
	if self == ref {
		return true
	}
	sm := testexecSite.FindAllStringSubmatchIndex(self, -1)
	rm := testexecSite.FindAllStringSubmatchIndex(ref, -1)
	if len(sm) == 0 || len(sm) != len(rm) {
		return false
	}
	lastS, lastR := 0, 0
	for i := range sm {
		s, r := sm[i], rm[i]
		if self[lastS:s[0]] != ref[lastR:r[0]] {
			return false
		}
		sf, sl, sc := self[s[2]:s[3]], self[s[4]:s[5]], self[s[6]:s[7]]
		rf, rl, rc := ref[r[2]:r[3]], ref[r[4]:r[5]], ref[r[6]:r[7]]
		if sf != rf || sl != rl {
			return false
		}
		if sc != rc {
			if rc != "0" || refEvaluated {
				return false
			}
		}
		lastS, lastR = s[1], r[1]
	}
	return self[lastS:] == ref[lastR:]
}

// TestTestexecPositionColumnZeroIsUnknown is the smallest repro of the
// column-zero disagreement of seeds 28 and 47 of
// TestSelfHostedTestAgreesWithErgo (2026-12-14): bin/ergo's compiled test
// binary prints a defect position whose column is 0 (a Go stack names no
// column), while the self-hosted evaluator prints the exact column. A
// reference column 0 agrees only on a line bin/ergo did not decide by
// evaluation; every other column, line, file or reason difference disagrees.
//
// It is Go because it tests the Go comparison helper itself; no Ergo test can
// call it.
//
// Mutants: selfhost-testexec-column-any-column-agrees,
// selfhost-testexec-column-zero-agrees-when-evaluated; the first lets any
// column agree, the second drops the evaluated mark.
func TestTestexecPositionColumnZeroIsUnknown(t *testing.T) {
	line := func(site string, evaluated bool) string {
		s := "FAIL law L1: defect: runtime error: index out of range [1] with length 0 at " + site
		if evaluated {
			s += evaluatedMark
		}
		return s
	}
	cases := []struct {
		name      string
		self, ref string
		agree     bool
	}{
		{"reference unknown column agrees with self exact column", line("p.ergo:46:2", true), line("p.ergo:46:0", false), true},
		{"equal columns agree", line("p.ergo:46:2", true), line("p.ergo:46:2", false), true},
		{"self column zero against reference exact column disagrees", line("p.ergo:46:0", true), line("p.ergo:46:2", false), false},
		{"two different non-zero columns disagree", line("p.ergo:46:2", true), line("p.ergo:46:3", false), false},
		{"a different line disagrees", line("p.ergo:46:2", true), line("p.ergo:47:0", false), false},
		{"a different file disagrees", line("p.ergo:46:2", true), line("q.ergo:46:0", false), false},
		{"reference column zero on an evaluated line disagrees", line("p.ergo:46:2", true), line("p.ergo:46:0", true), false},
		{"a different reason disagrees", line("p.ergo:46:2", true), strings.Replace(line("p.ergo:46:0", false), "index out of range", "integer divide by zero", 1), false},
	}
	for _, c := range cases {
		if got := testexecLineAgrees(c.self, c.ref); got != c.agree {
			t.Errorf("%s: testexecLineAgrees(%q, %q) = %v, want %v", c.name, c.self, c.ref, got, c.agree)
		}
	}
}

// testexecDisagreement is why self and ref (bin/ergo) disagree, or "".
func testexecDisagreement(self, ref testexecRun) string {
	refErr := withoutNotes(ref.stderr)
	if self.exit == 2 && (strings.Contains(self.stderr, ": refused: ") || strings.Contains(self.stderr, "needs the compiled test runner")) {
		if evaluatedRun(ref.stdout) {
			return "the self-hosted runner refused a run bin/ergo answered from its evaluator"
		}
		refLines := strings.Split(ref.stdout, "\n")
		for _, line := range strings.Split(self.stdout, "\n") {
			if line == "" || strings.HasPrefix(line, "\t") {
				continue
			}
			found := false
			for _, refLine := range refLines {
				if testexecLineAgrees(line, refLine) {
					found = true
					break
				}
			}
			if !found {
				return "a verdict the self-hosted runner decided before refusing differs from bin/ergo's: " + strings.ReplaceAll(line, evaluatedMark, "") + "\n"
			}
		}
		return ""
	}
	if self.exit != ref.exit {
		return fmt.Sprintf("exit %d, bin/ergo exit %d", self.exit, ref.exit)
	}
	selfLines, refLines := strings.Split(self.stdout, "\n"), strings.Split(ref.stdout, "\n")
	agrees := len(selfLines) == len(refLines)
	for i := 0; agrees && i < len(selfLines); i++ {
		agrees = testexecLineAgrees(selfLines[i], refLines[i])
	}
	if !agrees {
		return "stdout differs, the evaluated mark aside"
	}
	if self.stdout != "" && !strings.HasPrefix(self.stdout, "FAIL no ") && !evaluatedRun(self.stdout) {
		return "the self-hosted runner printed a verdict it did not evaluate"
	}
	if self.stderr != refErr {
		return "stderr differs"
	}
	return ""
}

// evaluatedRun reports whether every verdict line of stdout carries the
// evaluated mark: bin/ergo's compiled binary marks only the law verdicts it
// reuses from the evaluator, so a run with an unmarked verdict went to its
// compiled tier.
func evaluatedRun(stdout string) bool {
	verdicts := 0
	for _, line := range strings.Split(stdout, "\n") {
		if strings.HasPrefix(line, "ok ") || (strings.HasPrefix(line, "FAIL ") && !strings.HasPrefix(line, "FAIL (")) {
			verdicts++
			if !strings.HasSuffix(line, evaluatedMark) {
				return false
			}
		}
	}
	return verdicts > 0
}

// withoutNotes is bin/ergo's stderr without its "ergo test: …" notes of
// proved and skipped obligations, which the self-hosted runner does not
// keep.
func withoutNotes(stderr string) string {
	var keep []string
	for _, line := range strings.SplitAfter(stderr, "\n") {
		if line != "" && !strings.HasPrefix(line, "ergo test: ") {
			keep = append(keep, line)
		}
	}
	return strings.Join(keep, "")
}
