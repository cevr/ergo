package selfhostcheck

import (
	"context"
	"encoding/json"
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

// programLintLimit is the bound of a lint run whose ceiling rules read the
// typed program. At the repository root such a run loads and types every
// package the run finds, all 240 of the root's Ergo modules, measured at
// 10.2 GiB peak RSS (10214480 KiB) and 1m56s; 12 GiB leaves room for the
// run's own growth. A run whose ceiling rules read no further than the
// workspace holds copies and keeps the 4 GiB self CLI build bound.
const programLintLimit uint64 = 12 << 30

// workspaceReach is the reach "ergo lint rules" names for a rule that
// reads the workspace's copies, not the typed program.
const workspaceReach = "workspace"

// TestSelfHostedLintHoldsCeilings: the Ergo-written CLI's lint of the
// repository root counts each ceiling rule (a RULE.ratchet file at the root
// whose one line is "ceiling N") at or under N. Those rules
// (one-field-key, redundant-type-args, case-commas, compact-catch and the
// layout rules concept-file-names, with-at-entry, foreign-outside-adapter,
// domain-imports-implementation) exist only in compiler/lint; the Go-built
// CLI's lint (internal/stage0/lint, the frozen oracle) has none of the
// latter, and reads no ratchet, so its green root lint says nothing of
// their sites. A rule's count is the CLI's line for it ("RULE: n sites
// under the ratchet", "RULE sites rose above ...: n > ceiling"), never its
// findings: a rule the run did not count states no count, and a run that
// did not exit states none either.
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
	limit := lintRunLimit(t, ctx, self, ceilings)
	out, code := runAtRoot(t, ctx, self, limit, "lint")
	for rule, ceiling := range ceilings {
		n, said, ok := ceilingCount(out, rule)
		if !ok {
			t.Fatalf("%s: the lint run (exit %d under %s) printed no count line, so it did not count the rule; a run that did not count is no ceiling at %d", rule, code, proclimit.Format(limit), ceiling)
		}
		if n > ceiling {
			t.Errorf("%s: %d sites > ceiling %d (%s.ratchet): fix the new sites with the rule's fixer on the files that added them, never raise the ceiling", rule, n, ceiling, rule)
		}
		t.Logf("%s: %d sites, ceiling %d (from %s)", rule, n, ceiling, said)
	}
}

// lintRunLimit is the memory the lint run gets: the 12 GiB bound when a
// ceiling rule reads the typed program (programLintLimit says why), else
// the 4 GiB the self CLI's build uses.
func lintRunLimit(t *testing.T, ctx context.Context, self string, ceilings map[string]int) uint64 {
	t.Helper()
	out, _ := runAtRoot(t, ctx, self, selfCLIBuildLimit, "lint", "rules")
	var rules []struct {
		Rule  string
		Reach string
	}
	if err := json.Unmarshal([]byte(out), &rules); err != nil {
		t.Fatalf("ergo lint rules: %v\n%.2000s", err, out)
	}
	for _, r := range rules {
		if _, held := ceilings[r.Rule]; held && r.Reach != workspaceReach {
			return programLintLimit
		}
	}
	return selfCLIBuildLimit
}

var structuralRatchetRules = map[string]bool{
	"concept-file-names":            true,
	"domain-imports-implementation": true,
	"foreign-outside-adapter":       true,
	"with-at-entry":                 true,
	"orphan-package":                true,
}

// rootCeilings are the ceilings of the RULE.ratchet files at the repository
// root: legacy ceremony ratchets whose one line is "ceiling N", and
// structural ratchets holding "site <key>" lines (or empty).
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
		rule := strings.TrimSuffix(filepath.Base(f), ".ratchet")
		trimmed := strings.TrimSpace(string(data))
		if rest, ok := strings.CutPrefix(trimmed, "ceiling "); ok {
			n, err := strconv.Atoi(rest)
			if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			out[rule] = n
			continue
		}
		sites := map[string]bool{}
		isSiteRatchet := structuralRatchetRules[rule]
		for _, raw := range strings.Split(string(data), "\n") {
			line := strings.TrimSpace(raw)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if key, ok := strings.CutPrefix(line, "site "); ok {
				isSiteRatchet = true
				sites[strings.TrimSpace(key)] = true
			} else {
				isSiteRatchet = false
				break
			}
		}
		if isSiteRatchet {
			out[rule] = len(sites)
		}
	}
	return out
}

// ceilingCount is rule's count in a lint run's output out, and which line
// gave it. A rule with a ratchet prints one count line, even at 0 sites; a
// missing line is no count, never 0.
func ceilingCount(out, rule string) (int, string, bool) {
	q := regexp.QuoteMeta(rule)
	for _, re := range []*regexp.Regexp{
		regexp.MustCompile("(?m)^" + q + ": (\\d+) sites under the ratchet"),
		regexp.MustCompile("(?m)^ergo lint: " + q + " sites rose above [^\\n]*: (\\d+) > ceiling"),
		regexp.MustCompile("(?m)^ergo lint: " + q + " has unratcheted sites outside [^\\n]* \\((\\d+) sites,"),
	} {
		if m := re.FindStringSubmatch(out); m != nil {
			n, _ := strconv.Atoi(m[1])
			return n, "its ratchet line", true
		}
	}
	return 0, "", false
}

// TestCeilingCountNeedsItsLine: only a rule's own count line states its
// sites, and 0 sites is said by that line; a run that printed none (a
// killed or out-of-memory run prints nothing) is no count. Reading the
// missing line as 0 would turn a dead run into a false green.
func TestCeilingCountNeedsItsLine(t *testing.T) {
	cases := []struct {
		name string
		rule string
		out  string
		want int
		ok   bool
	}{
		{"held", "concept-file-names", "concept-file-names: 4 sites under the ratchet (ceiling 4, /w/concept-file-names.ratchet); ergo fix converts them\n", 4, true},
		{"zero", "with-at-entry", "with-at-entry: 0 sites under the ratchet (ceiling 0, /w/with-at-entry.ratchet); ergo fix converts them\n", 0, true},
		{"rose", "concept-file-names", "ergo lint: concept-file-names sites rose above /w/concept-file-names.ratchet: 5 > ceiling 4; ergo fix converts them\n", 5, true},
		{"unratcheted", "concept-file-names", "ergo lint: concept-file-names has unratcheted sites outside /w/concept-file-names.ratchet (5 sites, ceiling 4): pkg/new_service.ergo\n", 5, true},
		{"no line", "concept-file-names", "ergo lint: duplicate-func: exact 1, similar 0\n", 0, false},
		{"empty", "concept-file-names", "", 0, false},
	}
	for _, c := range cases {
		n, _, ok := ceilingCount(c.out, c.rule)
		if ok != c.ok || n != c.want {
			t.Errorf("%s: ceilingCount = (%d, %v), want (%d, %v)", c.name, n, ok, c.want, c.ok)
		}
	}
}

// runAtRoot runs prog with args at the repository root, in its own process
// group, under limit, and returns its output and exit code. A child that
// does not exit (killed by a signal, the memory limit, or the test's
// deadline) fails the test with its exit: no count is read from a run that
// never printed one. A nonzero exit is normal: the counts are the verdict.
func runAtRoot(t *testing.T, ctx context.Context, prog string, limit uint64, args ...string) (string, int) {
	t.Helper()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = repoRoot()
	var out strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	code := 0
	if err := proclimit.Run(cmd, limit); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("%s %v at the repository root under %s: %v\n%.2000s", prog, args, proclimit.Format(limit), err, out.String())
		}
		if !exit.ProcessState.Exited() {
			t.Fatalf("%s %v at the repository root did not exit under %s (%v): a run that did not exit states no count\n%.2000s", prog, args, proclimit.Format(limit), exit, out.String())
		}
		code = exit.ExitCode()
	}
	return out.String(), code
}
