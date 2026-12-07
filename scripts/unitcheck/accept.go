package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cevr/ergo/internal/linked"
)

var mutantsReceiptRE = regexp.MustCompile(`(?m)^mutants: ([0-9]+) judged: ([0-9]+) killed$`)
var caseWildcardRE = regexp.MustCompile(`^\+\s*case\s+_(?::|\s*->|\s*=>|\s*\{|$)`)

func runAccept(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("accept", flag.ContinueOnError)
	fs.SetOutput(stderr)
	uf := addUnitFlags(fs)
	var head, mergeRef string
	var timeout time.Duration
	fs.StringVar(&head, "head", "", "unit commit to accept")
	fs.StringVar(&mergeRef, "merge", "", "ref to merge after the diff checks (e.g. main)")
	fs.DurationVar(&timeout, "timeout", defaultTimeout, "bound on one command")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if head == "" {
		fmt.Fprintln(stderr, "unitcheck: accept: -head is required")
		return 2
	}
	u, ok := uf.load(stderr)
	if !ok {
		return 2
	}
	c := &checker{repo: uf.repo, out: stdout}
	if c.checkHead(head, u.Base) {
		c.checkDiff(u, head)
	}
	if c.fails > 0 {
		fmt.Fprintf(stdout, "accept: BLOCKED %s before the merge\n", u.ID)
		return 1
	}
	restore, err := detachedMerge(c.repo, head, mergeRef)
	if err != nil {
		c.fail("merge", "%v", err)
		fmt.Fprintf(stdout, "accept: BLOCKED %s before the merge\n", u.ID)
		return 1
	}
	defer restore()
	var buf bytes.Buffer
	code, err := runShell(u.DoneCmd, c.repo, timeout, io.MultiWriter(stdout, &buf))
	fmt.Fprintf(stdout, "\n--- done_cmd at the accepted head: exit %d\n", code)
	switch {
	case err != nil:
		c.fail("done-at-head", "%v", err)
	case code != 0:
		c.fail("done-at-head", "exit %d; the accepted head must be green", code)
	case noTestsRan(buf.String()):
		c.fail("done-at-head", "exit 0 but no test or law ran: the green proves nothing")
	default:
		c.ok("done-at-head", "exit 0")
	}
	for i, seg := range splitTop(u.AcceptCmds, ";") {
		if seg = strings.TrimSpace(seg); seg == "" {
			continue
		}
		c.checkAcceptSegment(i+1, seg, timeout)
	}
	if c.fails > 0 {
		fmt.Fprintf(stdout, "accept: BLOCKED %s (%d failed checks)\n", u.ID, c.fails)
		return 1
	}
	fmt.Fprintf(stdout, "accept: OK %s\n", u.ID)
	return 0
}

func (c *checker) checkHead(head, base string) bool {
	if !commitRE.MatchString(head) {
		c.fail("head-commit", "head %q is not a 40-hex commit", head)
		return false
	}
	if _, _, err := runGit(c.repo, "cat-file", "-e", head+"^{commit}"); err != nil {
		c.fail("head-commit", "%s is not a commit in %s", head, c.repo)
		return false
	}
	if _, _, err := runGit(c.repo, "cat-file", "-e", base+"^{commit}"); err != nil {
		c.fail("base-commit", "%s is not a commit in %s", base, c.repo)
		return false
	}
	c.ok("head-commit", "%s over base %s", head, base)
	return true
}

// checkDiff is the pre-merge check: every changed path must match a
// writable pattern, the bump flag must match the diff, and an added
// 'case _' must be excused.
func (c *checker) checkDiff(u unit, head string) {
	out, serr, err := runGit(c.repo, "diff", "--name-only", "--no-renames", u.Base+".."+head)
	if err != nil {
		c.fail("diff", "git diff %s..%s: %v: %s", u.Base, head, err, strings.TrimSpace(serr))
		return
	}
	var changed []string
	for _, p := range strings.Split(out, "\n") {
		if p = strings.TrimSpace(p); p != "" {
			changed = append(changed, p)
		}
	}
	if len(changed) == 0 {
		c.fail("diff", "no files changed between %s and %s", u.Base, head)
		return
	}
	writable := u.writable()
	var outside []string
	for _, p := range changed {
		if !matchesAny(writable, p) {
			outside = append(outside, p)
		}
	}
	if len(outside) > 0 {
		c.fail("diff-outside-paths", "%d changed path(s) outside writable_paths: %s", len(outside), strings.Join(outside, ", "))
	} else {
		c.ok("diff-outside-paths", "%d changed path(s), all writable", len(changed))
	}
	need := false
	var lagging []string
	for _, p := range changed {
		if linkedLags(p) {
			need = true
			lagging = append(lagging, p)
		}
	}
	if need != u.Bump {
		if u.Bump {
			c.fail("bump", "bump is true but the diff changes no lagging path")
		} else {
			c.fail("bump", "bump is false but the diff lags the generation: %s", strings.Join(lagging, ", "))
		}
	} else {
		c.ok("bump", "matches the diff")
	}
	c.checkCaseWildcard(u, head)
}

func (c *checker) checkCaseWildcard(u unit, head string) {
	out, serr, err := runGit(c.repo, "diff", "-U0", u.Base+".."+head)
	if err != nil {
		c.fail("case-wildcard", "git diff: %v: %s", err, strings.TrimSpace(serr))
		return
	}
	excused := strings.Contains(u.Method, "case _") || strings.Contains(u.Ask, "case _") || strings.Contains(u.Red, "case _")
	var added []string
	for _, line := range strings.Split(out, "\n") {
		if !strings.HasPrefix(line, "+") || strings.HasPrefix(line, "+++") {
			continue
		}
		if caseWildcardRE.MatchString(line) && !strings.Contains(line, "excused:") && !excused {
			added = append(added, strings.TrimSpace(strings.TrimPrefix(line, "+")))
		}
	}
	if len(added) > 0 {
		c.fail("case-wildcard", "an added case _ needs an excuse (method/ask/red names case _): %s", strings.Join(added, "; "))
	} else {
		c.ok("case-wildcard", "no unexcused case _ added")
	}
}

// matchesAny says whether a concrete changed path matches a writable
// pattern.
func matchesAny(writable []string, p string) bool {
	for _, pattern := range writable {
		if matchGlob(pattern, p) {
			return true
		}
	}
	return false
}

// linkedLags is the generation's lag rule for a concrete changed path.
func linkedLags(p string) bool { return linked.Lags(p) }

// detachedMerge detaches at head and merges mergeRef, returning a restore
// that puts the checkout back on its branch (or its commit). A dirty tree
// is refused so nothing of the user's is touched.
func detachedMerge(repo, head, mergeRef string) (func(), error) {
	status, _, err := runGit(repo, "status", "--porcelain")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(status) != "" {
		return nil, fmt.Errorf("working tree is not clean: %s", oneLine(status, 200))
	}
	origOut, _, err := runGit(repo, "rev-parse", "HEAD")
	if err != nil {
		return nil, err
	}
	orig := strings.TrimSpace(origOut)
	refOut, _, _ := runGit(repo, "symbolic-ref", "--short", "-q", "HEAD")
	ref := strings.TrimSpace(refOut)
	if _, serr, err := runGit(repo, "checkout", "-q", "--detach", head); err != nil {
		return nil, fmt.Errorf("checkout --detach %s: %v: %s", head, err, strings.TrimSpace(serr))
	}
	restore := func() {
		_, _, _ = runGit(repo, "merge", "--abort")
		if ref != "" {
			if _, _, err := runGit(repo, "checkout", "-q", ref); err == nil {
				return
			}
		}
		_, _, _ = runGit(repo, "checkout", "-q", "--detach", orig)
	}
	if mergeRef != "" {
		if _, serr, err := runGit(repo, "merge", "--no-edit", "--no-ff", mergeRef); err != nil {
			restore()
			return nil, fmt.Errorf("detached merge of %s: %v: %s", mergeRef, err, strings.TrimSpace(serr))
		}
	}
	return restore, nil
}

// checkAcceptSegment runs one top-level accept command, requiring exit 0
// and, on a scripts/mutants segment, a receipt with at least one judged and
// killed mutant.
func (c *checker) checkAcceptSegment(n int, seg string, timeout time.Duration) {
	name := fmt.Sprintf("accept-%d", n)
	var buf bytes.Buffer
	code, err := runShell(seg, c.repo, timeout, io.MultiWriter(c.out, &buf))
	if err != nil {
		c.fail(name, "%v", err)
		return
	}
	if strings.Contains(seg, "scripts/mutants") {
		m := mutantsReceiptRE.FindStringSubmatch(buf.String())
		if m == nil {
			c.fail(name, "no 'mutants: K judged: K killed' receipt in a scripts/mutants segment: %s", oneLine(seg, 100))
			return
		}
		judged, _ := strconv.Atoi(m[1])
		killed, _ := strconv.Atoi(m[2])
		if judged < 1 || killed != judged {
			c.fail(name, "mutants receipt must judge and kill at least one: %s", m[0])
			return
		}
	}
	if code != 0 {
		c.fail(name, "exit %d: %s", code, oneLine(seg, 100))
		return
	}
	if noTestsRan(buf.String()) {
		c.fail(name, "exit 0 but no test or law ran: the green proves nothing: %s", oneLine(seg, 100))
		return
	}
	c.ok(name, "exit 0")
}

// noTestsRan says whether an output carries the marker a test runner prints
// when its filter matched nothing: go test's "[no tests to run]" and ergo
// test's "no test or law matches".
func noTestsRan(out string) bool {
	return strings.Contains(out, "[no tests to run]") || strings.Contains(out, "no test or law matches")
}

func runDone(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("done", flag.ContinueOnError)
	fs.SetOutput(stderr)
	uf := addUnitFlags(fs)
	var outPath string
	var timeout time.Duration
	fs.StringVar(&outPath, "out", "", "tee file (default: a private temp file)")
	fs.DurationVar(&timeout, "timeout", defaultTimeout, "bound on the run")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	u, ok := uf.load(stderr)
	if !ok {
		return 2
	}
	var f *os.File
	var err error
	if outPath == "" {
		f, err = os.CreateTemp("", "unitcheck-done-*.log")
		if err == nil {
			fmt.Fprintf(stdout, "done: log %s\n", f.Name())
		}
	} else {
		f, err = os.Create(outPath)
	}
	if err != nil {
		fmt.Fprintf(stderr, "unitcheck: done: %v\n", err)
		return 2
	}
	defer f.Close()
	code, err := runShell(u.DoneCmd, uf.repo, timeout, io.MultiWriter(stdout, f))
	if err != nil {
		fmt.Fprintf(stderr, "unitcheck: done: %v\n", err)
		return 2
	}
	fmt.Fprintf(f, "\ndone: exit %d\n", code)
	if code < 0 {
		return 2
	}
	return code
}
