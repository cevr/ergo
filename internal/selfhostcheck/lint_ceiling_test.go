package selfhostcheck

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// TestSelfHostedLintHoldsCeilings: the Ergo-written CLI's lint of the
// repository root counts each ceiling rule (a RULE.ratchet file at the root
// whose one line is "ceiling N") at or under N. Those rules
// (one-field-key, redundant-type-args, case-commas, compact-catch) exist
// only in compiler/lint; the Go-built CLI's lint (internal/stage0/lint, the
// frozen oracle) has none of them and reads no ratchet, so its green root
// lint says nothing of their sites. A rule's count is the CLI's line for
// it ("RULE: n sites under the ratchet", "RULE sites rose above ...: n >
// ceiling"), else its findings, one per line.
//
// It builds Go because the ceilings are held by the Ergo-written CLI's
// lint command (compiler/cmd/ergo, holdCeilings), which runs only as that
// CLI's process over the repository on disk; no in-process check runs it.
// ERGO_TEST_CLI and ERGO_TEST_SELF_CLI name prebuilt CLIs.
func TestSelfHostedLintHoldsCeilings(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	ceilings := rootCeilings(t)
	if len(ceilings) == 0 {
		t.Fatal("no RULE.ratchet with a ceiling at the repository root")
	}
	self := selfHostedCLI(t, ctx, ergoCLI(t, ctx))
	out := runAtRoot(t, ctx, self, "lint")
	for rule, ceiling := range ceilings {
		n, said := ceilingCount(out, rule)
		if n > ceiling {
			t.Errorf("%s: %d sites > ceiling %d (%s.ratchet): fix the new sites with the rule's fixer on the files that added them, never raise the ceiling", rule, n, ceiling, rule)
		}
		t.Logf("%s: %d sites, ceiling %d (from %s)", rule, n, ceiling, said)
	}
}

// rootCeilings are the ceilings of the RULE.ratchet files at the repository
// root whose one line is "ceiling N".
func rootCeilings(t *testing.T) map[string]int {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(repoRoot(), "*.ratchet"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rest, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "ceiling ")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(rest)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		out[strings.TrimSuffix(filepath.Base(f), ".ratchet")] = n
	}
	return out
}

// ceilingCount is rule's count in a lint run's output out, and which line
// gave it.
func ceilingCount(out, rule string) (int, string) {
	q := regexp.QuoteMeta(rule)
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile("(?m)^" + q + ": (\\d+) sites under the ratchet"),
		regexp.MustCompile("(?m)^ergo lint: " + q + " sites rose above [^\\n]*: (\\d+) > ceiling"),
	} {
		if m := re.FindStringSubmatch(out); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, "its ratchet line"
		}
	}
	return len(regexp.MustCompile("(?m)^\\S+:\\d+:\\d+: \\w+ L\\d+ \\["+q+"\\]").FindAllString(out, -1)), "its findings"
}

// runAtRoot runs prog with args at the repository root, in its own process
// group, under the memory limit of the self-hosted CLI's build; the test's
// deadline stops a hung run. A failing exit is no error here: the counts
// are the verdict.
func runAtRoot(t *testing.T, ctx context.Context, prog string, args ...string) string {
	t.Helper()
	limit, err := proclimit.Limit(os.Environ(), selfCLIBuildLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = repoRoot()
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := proclimit.Run(cmd, limit); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%s %v at the repository root: %v\n%.2000s", prog, args, err, out.String())
		}
	}
	return out.String()
}
