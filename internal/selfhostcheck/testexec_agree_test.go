package selfhostcheck

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/internal/testwait"
)

// TestSelfHostedTestAgreesWithErgo is the verdict agreement of the
// self-hosted CLI's `ergo test` (compiler/cmd/ergo, compiler/testexec)
// with the Go-built bin/ergo, the reference model, over seeded generated
// packages: tests that pass, fail by an assert and fail by an escaped
// failure, laws that hold and that a drawn case refutes, run whole or
// selected by --run, --law and --skip-law (a name that matches and one that
// does not). Each side runs in a fresh copy of the package (bin/ergo
// writes ergo.cases after a refutation). Where the self-hosted runner
// answers, its stdout, its error line and its exit equal bin/ergo's, the
// evaluated mark aside (bin/ergo answers some of these with its compiled
// binary, the self-hosted runner from its evaluator: same verdict, same
// text); where it refuses (exit 2), bin/ergo answered from its compiled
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
	for _, seed := range seeds {
		src, args := genTestexecCase(seed)
		self := runTestexecCase(t, ctx, selfCLI, src, args)
		ref := runTestexecCase(t, ctx, goCLI, src, args)
		if why := testexecDisagreement(self, ref); why != "" {
			t.Errorf("seed %d: %s\nsource (p/p.ergo):\n%s\nargs: %v\n--- self-hosted (exit %d)\n%s--- stderr\n%s--- bin/ergo (exit %d)\n%s--- stderr\n%s\nreplay: ERGO_TESTEXEC_SEED=%d go test ./internal/selfhostcheck -run TestSelfHostedTestAgreesWithErgo",
				seed, why, src, args, self.exit, self.stdout, self.stderr, ref.exit, ref.stdout, ref.stderr, seed)
		}
	}
}

// selfCLIBuildLimit is the memory limit of the Go-built CLI's build of
// compiler/cmd/ergo: that build peaks at 2.36 GB (measured 2026-12-01,
// /usr/bin/time -f %M on "bin/ergo build -o X ./cmd/ergo" in compiler/),
// above proclimit.DefaultLimit, so it gets 4 GiB; the programs the tests
// then run keep the default.
const selfCLIBuildLimit uint64 = 4 << 30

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

// genTestexecCase is seed's package source and its `ergo test` arguments.
func genTestexecCase(seed uint64) (string, []string) {
	r := rand.New(rand.NewPCG(seed, 0x7e57e8ec))
	var b strings.Builder
	b.WriteString("type Boom { Code int, Why string }\n\nfunc boom(n int) int fails Boom {\n\tif n > 0 {\n\t\treturn Boom{Code: n, Why: \"too big\"}\n\t}\n\tn\n}\n\nfunc v() int {\n\t3\n}\n")
	var tests, laws []string
	for i := range 1 + r.IntN(4) {
		name := fmt.Sprintf("T%d", i)
		tests = append(tests, name)
		switch r.IntN(3) {
		case 0:
			fmt.Fprintf(&b, "\ntest %s {\n\tassert v() == 3\n}\n", name)
		case 1:
			fmt.Fprintf(&b, "\ntest %s {\n\tassert v() == %d\n}\n", name, 4+r.IntN(5))
		default:
			fmt.Fprintf(&b, "\ntest %s {\n\tlet x = try boom(%d)\n\tassert x == 0\n}\n", name, r.IntN(3))
		}
	}
	for i := range r.IntN(4) {
		name := fmt.Sprintf("L%d", i)
		laws = append(laws, name)
		switch r.IntN(4) {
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

// testexecDisagreement is why self and ref (bin/ergo) disagree, or "".
func testexecDisagreement(self, ref testexecRun) string {
	refErr := withoutNotes(ref.stderr)
	if self.exit == 2 && (strings.Contains(self.stderr, ": refused: ") || strings.Contains(self.stderr, "needs the compiled test runner")) {
		if evaluatedRun(ref.stdout) {
			return "the self-hosted runner refused a run bin/ergo answered from its evaluator"
		}
		refOut := strings.ReplaceAll(ref.stdout, evaluatedMark, "")
		for _, line := range strings.SplitAfter(strings.ReplaceAll(self.stdout, evaluatedMark, ""), "\n") {
			if line != "" && !strings.HasPrefix(line, "\t") && !strings.Contains(refOut, line) {
				return "a verdict the self-hosted runner decided before refusing differs from bin/ergo's: " + line
			}
		}
		return ""
	}
	if self.exit != ref.exit {
		return fmt.Sprintf("exit %d, bin/ergo exit %d", self.exit, ref.exit)
	}
	if strings.ReplaceAll(self.stdout, evaluatedMark, "") != strings.ReplaceAll(ref.stdout, evaluatedMark, "") {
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
