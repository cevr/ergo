package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/cevr/ergo/internal/linked"
)

// unit is one element of a swarm unit file. The field names are the JSON
// keys the planners write. Class is set by loadUnit from either spelling:
// "class" in today's files, "cls" in the older ones.
type unit struct {
	ID            string   `json:"id"`
	Who           string   `json:"who"`
	Class         string   `json:"-"`
	Wave          int      `json:"wave"`
	DependsOn     []string `json:"depends_on"`
	Base          string   `json:"base"`
	Bump          bool     `json:"bump"`
	Ergo          bool     `json:"ergo"`
	Goal          string   `json:"goal"`
	Red           string   `json:"red"`
	DoneCmd       string   `json:"done_cmd"`
	DoneAtBase    string   `json:"done_at_base"`
	AcceptCmds    string   `json:"accept_cmds"`
	WritablePaths string   `json:"writable_paths"`
	Read          string   `json:"read"`
	Method        string   `json:"method"`
	Ask           string   `json:"ask"`
	Short         string   `json:"short"`
	Screen        string   `json:"screen"`
	Minutes       int      `json:"minutes"`
}

// requiredKeys are the 19 keys every unit file carries; the class key is
// the twentieth and optional, spelled "class" today and "cls" in the
// older files, never both.
var requiredKeys = []string{
	"id", "who", "wave", "depends_on", "base", "bump", "ergo", "goal",
	"red", "done_cmd", "done_at_base", "accept_cmds", "writable_paths",
	"read", "method", "ask", "short", "screen", "minutes",
}

var optionalKeys = []string{"cls", "class"}

func allowedKey(k string) bool {
	for _, want := range requiredKeys {
		if k == want {
			return true
		}
	}
	for _, want := range optionalKeys {
		if k == want {
			return true
		}
	}
	return false
}

// loadUnit reads the swarm file as an array of objects, finds id, and
// insists it is one of the 19/20-key units: a missing required key or an
// unknown key is an error, so a drifting spec fails here and not silently.
func loadUnit(file, id string) (unit, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return unit{}, err
	}
	var elems []json.RawMessage
	if err := json.Unmarshal(data, &elems); err != nil {
		return unit{}, fmt.Errorf("%s: not a swarm unit array: %v", file, err)
	}
	for _, raw := range elems {
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			return unit{}, fmt.Errorf("%s: unit element: %v", file, err)
		}
		var got string
		if v, ok := keys["id"]; ok {
			if err := json.Unmarshal(v, &got); err != nil {
				return unit{}, fmt.Errorf("%s: id: %v", file, err)
			}
		}
		if got != id {
			continue
		}
		for _, k := range requiredKeys {
			if _, ok := keys[k]; !ok {
				return unit{}, fmt.Errorf("%s: unit %s: missing key %q", file, id, k)
			}
		}
		for k := range keys {
			if !allowedKey(k) {
				return unit{}, fmt.Errorf("%s: unit %s: unknown key %q", file, id, k)
			}
		}
		_, hasClass := keys["class"]
		_, hasCls := keys["cls"]
		if hasClass && hasCls {
			return unit{}, fmt.Errorf("%s: unit %s: both \"class\" and \"cls\" keys are present; use only one", file, id)
		}
		var u unit
		if err := json.Unmarshal(raw, &u); err != nil {
			return unit{}, fmt.Errorf("%s: unit %s: %v", file, id, err)
		}
		var spellings struct {
			Class string `json:"class"`
			Cls   string `json:"cls"`
		}
		if err := json.Unmarshal(raw, &spellings); err != nil {
			return unit{}, fmt.Errorf("%s: unit %s: %v", file, id, err)
		}
		u.Class = spellings.Class
		if !hasClass {
			u.Class = spellings.Cls
		}
		if len(strings.TrimSpace(u.WritablePaths)) == 0 {
			return unit{}, fmt.Errorf("%s: unit %s: writable_paths is empty", file, id)
		}
		return u, nil
	}
	return unit{}, fmt.Errorf("%s: unit %q not found", file, id)
}

// writable is the unit's writable_paths as trimmed patterns.
func (u unit) writable() []string {
	var out []string
	for _, p := range strings.Split(u.WritablePaths, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// checker prints findings and counts the failures. The flag caches keep
// one help run or one source parse per tool for the length of a plan.
type checker struct {
	repo      string
	out       io.Writer
	fails     int
	flagSpecs map[string]map[string]bool
	ergoFlags map[string]map[string]bool
}

func (c *checker) fail(check, format string, a ...any) {
	c.fails++
	fmt.Fprintf(c.out, "FAIL %s: %s\n", check, fmt.Sprintf(format, a...))
}

func (c *checker) ok(check, format string, a ...any) {
	fmt.Fprintf(c.out, "OK %s: %s\n", check, fmt.Sprintf(format, a...))
}

func (c *checker) warn(check, format string, a ...any) {
	fmt.Fprintf(c.out, "WARN %s: %s\n", check, fmt.Sprintf(format, a...))
}

func runPlan(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	uf := addUnitFlags(fs)
	var timeout time.Duration
	var skipRun bool
	fs.DurationVar(&timeout, "timeout", defaultTimeout, "bound on one done_cmd or clause run")
	fs.BoolVar(&skipRun, "skip-run", false, "do not run done_cmd; only the static checks")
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
	c := &checker{repo: uf.repo, out: stdout}
	baseOK := c.checkBase(u.Base)
	c.checkSyntax(u)
	c.checkRefusals(u)
	c.checkBump(u)
	c.checkFlags(u)
	if !skipRun {
		c.checkTestFilters(u)
	}
	var red string
	if baseOK && !skipRun {
		red = c.checkDoneAtBase(u, timeout)
	}
	c.checkBlindSpot(u, red)
	if c.fails > 0 {
		fmt.Fprintf(stdout, "plan: BLOCKED %s (%d failed checks)\n", u.ID, c.fails)
		return 1
	}
	fmt.Fprintf(stdout, "plan: OK %s\n", u.ID)
	return 0
}

var commitRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (c *checker) checkBase(base string) bool {
	if !commitRE.MatchString(base) {
		c.fail("base-commit", "base %q is not a 40-hex commit", base)
		return false
	}
	if _, _, err := runGit(c.repo, "cat-file", "-e", base+"^{commit}"); err != nil {
		c.fail("base-commit", "base %s is not a commit in %s", base, c.repo)
		return false
	}
	c.ok("base-commit", "%s exists", base)
	return true
}

// checkSyntax runs sh -n on the done line and on each top-level ; segment
// of the accept commands.
func (c *checker) checkSyntax(u unit) {
	bad := 0
	segments := splitTop(u.AcceptCmds, ";")
	for _, cmd := range append([]string{u.DoneCmd}, segments...) {
		if cmd == "" {
			continue
		}
		if err := shellSyntax(cmd); err != nil {
			c.fail("syntax", "%v", err)
			bad++
		}
	}
	if bad == 0 {
		c.ok("syntax", "sh -n is clean on done_cmd and %d accept segments", len(segments))
	}
}

func shellSyntax(cmd string) error {
	f, err := os.CreateTemp("", "unitcheck-sh-*.sh")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(cmd); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	out, err := exec.Command(shellPath, "-n", f.Name()).CombinedOutput()
	if err != nil {
		return fmt.Errorf("sh -n of %q: %v: %s", oneLine(cmd, 80), err, strings.TrimSpace(string(out)))
	}
	return nil
}

var (
	grepQuietRE = regexp.MustCompile(`\bgrep\s+-[A-Za-z]*q[A-Za-z]*`)
	shTimeoutRE = regexp.MustCompile(`(?:^|[\s;&|(])timeout\s+([0-9]+)(ms|s|m|h)?\b`)
	goTimeoutRE = regexp.MustCompile(`-timeout[= ]([0-9]+)(ms|s|m|h)?\b`)
)

// checkRefusals holds the rules the planners keep re-learning: a quiet grep
// hides the red text, ERGO_RAISE_RATCHET moves a ratchet it must not, and a
// bound under 1800s cannot contain the unit's own run.
func (c *checker) checkRefusals(u unit) {
	bad := 0
	if grepQuietRE.MatchString(u.DoneCmd) && !strings.Contains(u.DoneCmd, "tee") {
		c.fail("quiet-grep", "done_cmd greps -q without tee: the red text is lost")
		bad++
	}
	if strings.Contains(u.DoneCmd, "ERGO_RAISE_RATCHET") || strings.Contains(u.AcceptCmds, "ERGO_RAISE_RATCHET") {
		c.fail("raise-ratchet", "ERGO_RAISE_RATCHET is refused: a unit may not raise its own ratchet")
		bad++
	}
	for _, m := range shTimeoutRE.FindAllStringSubmatch(u.DoneCmd, -1) {
		if secs := durationSeconds(m[1], m[2]); secs < 1800 {
			c.fail("short-timeout", "done_cmd bounds a run at %s%s (< 1800s): %s", m[1], m[2], m[0])
			bad++
		}
	}
	for _, m := range goTimeoutRE.FindAllStringSubmatch(u.DoneCmd, -1) {
		if secs := durationSeconds(m[1], m[2]); secs < 1800 {
			c.fail("short-timeout", "done_cmd's %s is under 30m", m[0])
			bad++
		}
	}
	for _, cmd := range []string{u.DoneCmd, u.AcceptCmds} {
		for _, line := range strings.Split(cmd, "\n") {
			if hashCommentTrap(line) {
				c.fail("hash-comment", "an unquoted '#' comments out the rest of its line, later clauses included: %s", oneLine(line, 100))
				bad++
			}
		}
	}
	if bad == 0 {
		c.ok("refusals", "no quiet grep, no ERGO_RAISE_RATCHET, no bound under 1800s, no '#' comment swallowing a clause")
	}
}

func durationSeconds(n, unit string) int {
	v, err := strconv.Atoi(n)
	if err != nil {
		return 0
	}
	switch unit {
	case "ms":
		return v / 1000
	case "m":
		return v * 60
	case "h":
		return v * 3600
	default: // bare N is seconds for timeout(1); go test spells its own unit
		return v
	}
}

// checkBump verifies bump==true exactly when a writable path can match a
// path whose change needs a stage0 bump: linked.Lags (compiler/**, std/**
// but its Go and assembly, the std snapshot), and the generator's own Go
// (internal/stage0/**, runtime/**), whose edit changes the generator digest.
func (c *checker) checkBump(u unit) {
	need := false
	var why []string
	for _, p := range u.writable() {
		if patternLags(p) {
			need = true
			why = append(why, p)
		}
	}
	if need != u.Bump {
		if u.Bump {
			c.fail("bump", "bump is true but no writable path lags the stage0 generation")
		} else {
			c.fail("bump", "bump is false but writable_paths lag the stage0 generation: %s", strings.Join(why, ", "))
		}
		return
	}
	if need {
		c.ok("bump", "true, as %s require", strings.Join(why, ", "))
	} else {
		c.ok("bump", "false: no writable path lags the generation")
	}
}

// patternLags says whether a writable pattern can match some path p with
// linked.Lags(p) true.
func patternLags(pattern string) bool {
	pattern = strings.TrimPrefix(strings.TrimSpace(pattern), "./")
	if pattern == "" {
		return false
	}
	for _, snap := range []string{"internal/stage0front/stdsnap/std.snap", "internal/stage0front/stdsnap_gen.go"} {
		if matchGlob(pattern, snap) {
			return true
		}
	}
	if !strings.ContainsAny(pattern, "*?[") {
		return linked.Lags(pattern) || generationGo(pattern)
	}
	prefix := pattern[:strings.IndexAny(pattern, "*?[")]
	switch {
	case strings.HasPrefix("compiler/", prefix), strings.HasPrefix(prefix, "compiler/"):
		return true
	case strings.HasPrefix("std/", prefix), strings.HasPrefix(prefix, "std/"):
		// std/** can match an .ergo; a pattern that forces .go or .s cannot.
		return !strings.HasSuffix(pattern, ".go") && !strings.HasSuffix(pattern, ".s")
	case strings.HasPrefix("internal/stage0/", prefix), strings.HasPrefix(prefix, "internal/stage0/"):
		// The stage0 checker and lowering are the generator's own Go: a
		// change to them changes its digest, so the generation needs a bump.
		return true
	case strings.HasPrefix("runtime/", prefix), strings.HasPrefix(prefix, "runtime/"):
		// runtime is in the generator's import closure, as stage0 is.
		return true
	case prefix == "":
		// A leading wildcard may reach compiler/, std/, stage0 or runtime.
		return true
	}
	return false
}

// generationGo says whether rel is one of the generator's own Go trees, whose
// edit changes the generator digest and needs a bump.
func generationGo(rel string) bool {
	return strings.HasPrefix(rel, "internal/stage0/") || strings.HasPrefix(rel, "runtime/")
}

// matchGlob matches a writable pattern (segments, * inside a segment, ** any
// number of segments) against a slash path.
func matchGlob(pattern, p string) bool {
	pat := strings.Split(pattern, "/")
	got := strings.Split(p, "/")
	var match func(i, j int) bool
	match = func(i, j int) bool {
		if i == len(pat) {
			return j == len(got)
		}
		if pat[i] == "**" {
			for k := j; k <= len(got); k++ {
				if match(i+1, k) {
					return true
				}
			}
			return false
		}
		if j == len(got) {
			return false
		}
		ok, err := filepath.Match(pat[i], got[j])
		if err != nil || !ok {
			return false
		}
		return match(i+1, j+1)
	}
	return match(0, 0)
}

// checkDoneAtBase runs the done line in the base checkout, requires the one
// red exit (1), and runs each top-level && clause on its own so a check
// masked by an earlier false guard is named.
func (c *checker) checkDoneAtBase(u unit, timeout time.Duration) string {
	var buf bytes.Buffer
	code, err := runShell(u.DoneCmd, c.repo, timeout, io.MultiWriter(c.out, &buf))
	red := buf.String()
	fmt.Fprintf(c.out, "\n--- done_cmd at base: exit %d\n", code)
	if err != nil {
		c.fail("done-at-base", "%v", err)
		return red
	}
	switch code {
	case 1:
		c.ok("done-at-base", "exit 1, a real red")
	case 0:
		if noTestsRan(red) {
			c.fail("done-at-base", "exit 0 at the base and no test or law ran: a green that proves nothing is not a red")
		} else {
			c.fail("done-at-base", "exit 0 at the base: the line is green, not red")
		}
		return red
	case 126, 127:
		c.fail("done-at-base", "exit %d: a command is not executable or not found", code)
		return red
	default:
		c.fail("done-at-base", "exit %d at the base: a red is exit 1, never %d", code, code)
		return red
	}
	c.checkMaskedClauses(u, timeout)
	return red
}

// checkMaskedClauses runs each top-level && clause with the setup clauses
// before it. A check that exits 0 only because an earlier clause failed
// short-circuited the line never ran at the base: it is a fake red. Each
// check clause is also read on its own, with only its positioning setup (its
// cd and NAME=value assignments), so a broken shape behind a red guard is
// named: exit 2, 126 or 127, or a syntax or usage error in its output is a
// check that can never pass, not a red.
func (c *checker) checkMaskedClauses(u unit, timeout time.Duration) {
	var setup []string
	masked, broken := 0, 0
	for _, clause := range splitTop(u.DoneCmd, "&&") {
		if clause == "" {
			continue
		}
		if isAssignment(clause) || !checkLike(clause) {
			setup = append(setup, clause)
			continue
		}
		cmd := clause
		if len(setup) > 0 {
			cmd = strings.Join(setup, " && ") + " && " + clause
		}
		var buf bytes.Buffer
		code, err := runShell(cmd, c.repo, timeout, &buf)
		if err != nil {
			continue
		}
		if why := brokenClause(code, buf.String()); why != "" {
			c.fail("broken-clause", "%q: %s", clause, why)
			broken++
		}
		if code == 0 && masked > 0 {
			c.fail("masked-guard", "%q exits 0 once the earlier guard passed; the red line never ran it", clause)
		}
		if code != 0 {
			masked++
		}
	}
	if masked == 0 && broken == 0 {
		c.ok("masked-guard", "no check clause is hidden behind a failing guard, and none is broken")
	}
}

// brokenOutputs are the messages a check that cannot run prints: a syntax
// error inside it, an undeclared flag, or a bad argument list.
var brokenOutputs = []string{
	"error S001:",
	"flag provided but not defined:",
	"unknown flag",
	"incorrect arguments for",
}

// brokenClause names why a check clause's own run is broken (it could never
// pass) or "" when it is a real red or a pass.
func brokenClause(code int, out string) string {
	switch code {
	case 2, 126, 127:
		return fmt.Sprintf("exit %d: the check cannot run (2 is usage or syntax, 126 and 127 a missing command)", code)
	}
	for _, s := range brokenOutputs {
		if strings.Contains(out, s) {
			return fmt.Sprintf("output holds %q: the check is broken, not red", s)
		}
	}
	return ""
}

// checkLike says whether a clause is a check (as opposed to setup).
func checkLike(clause string) bool {
	t := strings.TrimSpace(clause)
	if t == "" || isAssignment(t) {
		return false
	}
	for _, word := range []string{"go test", "go vet", "go run", "grep", "awk", "test ", "bin/ergo", "sh -c", "cmp ", "diff "} {
		if strings.Contains(t, word) {
			return true
		}
	}
	switch t {
	case "false", "true":
		return true
	}
	return false
}

// isAssignment says whether a clause is only NAME=value.
func isAssignment(clause string) bool {
	t := strings.TrimSpace(clause)
	i := strings.IndexByte(t, '=')
	if i <= 0 {
		return false
	}
	for _, r := range t[:i] {
		if !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

var (
	repoPathRE = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])((?:[A-Za-z0-9_.-]+/)+[A-Za-z0-9_.-]+\.(?:ergo|go|md|json|txt|snap|externs|laws|mod))(?::[0-9]+(?::[0-9]+)?)?`)
	dotDirRE   = regexp.MustCompile(`(?:^|\s)\./([A-Za-z0-9_.-]+(?:/[A-Za-z0-9_.-]+)*)`)
	stdPkgRE   = regexp.MustCompile(`\bstd:([a-z0-9_]+)`)
	testNameRE = regexp.MustCompile(`\b(Test[A-Z][A-Za-z0-9_]+)`)
)

// checkBlindSpot is Blind Spot 1: a red line or accept command whose failure
// lives in files no writable path reaches can never go green in the lane.
// References come from the red output and the accept targets, and only a
// target that exists in the checkout counts.
func (c *checker) checkBlindSpot(u unit, red string) {
	writable := u.writable()
	refs := c.extractRefs(red)
	refs = append(refs, c.extractAcceptTargets(u.AcceptCmds)...)
	refs = uniqueSorted(refs)
	if len(refs) == 0 {
		c.warn("blind-spot", "no repo path stands behind the red line or the accept targets; nothing to compare")
	} else {
		var outside []string
		for _, ref := range refs {
			if !targetInWritable(writable, ref) {
				outside = append(outside, ref)
			}
		}
		switch {
		case len(outside) == len(refs):
			c.fail("blocked-outside-paths", "BLOCKED-OUTSIDE-PATHS: the failure lives only in %s, none of it under writable_paths (%s)", strings.Join(outside, ", "), u.WritablePaths)
		case len(outside) > 0:
			c.warn("outside-paths", "some red/accept targets are outside writable_paths: %s", strings.Join(outside, ", "))
		default:
			c.ok("blind-spot", "every red/accept target is reachable from writable_paths")
		}
	}
	if nb2MissingCalls(writable) {
		c.warn("nb2-calls", "compiler/nb2/fromcheck types/externs/builtins is writable without calls.ergo: a new extern type may need the call lowering too")
	}
}

// nb2MissingCalls warns when one of the extern-type files is writable but
// calls.ergo is not.
func nb2MissingCalls(writable []string) bool {
	const calls = "compiler/nb2/fromcheck/calls.ergo"
	hasCalls, hasOther := false, false
	for _, p := range writable {
		switch p {
		case calls:
			hasCalls = true
		case "compiler/nb2/fromcheck/types.ergo", "compiler/nb2/fromcheck/externs.ergo", "compiler/nb2/fromcheck/builtins.ergo":
			hasOther = true
		}
	}
	return hasOther && !hasCalls
}

// extractRefs finds repo files named in text.
func (c *checker) extractRefs(text string) []string {
	var refs []string
	for _, m := range repoPathRE.FindAllStringSubmatch(text, -1) {
		if c.exists(m[1]) {
			refs = append(refs, m[1])
		}
	}
	return refs
}

// extractAcceptTargets finds what the accept commands run: ./pkg targets
// (resolved under a cd DIR), scripts/mutants package arguments, std:pkg
// targets, and test names (whose _test.go file owns them). The tool runners
// themselves (scripts/mutants, scripts/residue) are not targets: they are
// the framework a unit checks itself with, and no unit writes them.
func (c *checker) extractAcceptTargets(accept string) []string {
	var refs []string
	refs = append(refs, c.extractRefs(accept)...)
	for _, seg := range splitTop(accept, ";") {
		dir := ""
		for _, clause := range splitTop(seg, "&&") {
			if d := pureCD(clause); d != "" {
				dir = path.Join(dir, d)
				continue
			}
			for _, m := range dotDirRE.FindAllStringSubmatchIndex(clause, -1) {
				p := strings.TrimSuffix(clause[m[2]:m[3]], "/...")
				p = strings.TrimSuffix(p, ".")
				if p == "" || p == "." || strings.HasPrefix(p, "..") || isToolRunner(p) {
					continue
				}
				if d := cdTargetBefore(clause, m[0]); d != "" {
					p = path.Join(dir, d, p)
				} else if dir != "" {
					p = path.Join(dir, p)
				}
				p = path.Clean(p)
				if p == "." || strings.HasPrefix(p, "..") {
					continue
				}
				if c.isDir(p) {
					refs = append(refs, p)
				}
			}
			refs = append(refs, c.mutantsTargets(clause, dir)...)
		}
	}
	for _, m := range stdPkgRE.FindAllStringSubmatch(accept, -1) {
		if c.isDir("std/" + m[1]) {
			refs = append(refs, "std/"+m[1])
		}
	}
	owners := map[string]string{}
	for _, m := range testNameRE.FindAllStringSubmatch(accept, -1) {
		name := m[1]
		owner, ok := owners[name]
		if !ok {
			owner = c.ownerOfTest(name)
			owners[name] = owner
		}
		if owner != "" {
			refs = append(refs, owner)
		}
	}
	return refs
}

var (
	cdRE     = regexp.MustCompile(`(?:^|[\s(;])cd\s+([^\s;&|)]+)`)
	pureCDRE = regexp.MustCompile(`^\s*\(?\s*cd\s+([^\s;&|)]+)\s*\)?\s*$`)
)

// pureCD is the directory a clause that only changes directory enters, with
// its quotes removed; it is "" for a clause that runs anything.
func pureCD(clause string) string {
	m := pureCDRE.FindStringSubmatch(clause)
	if m == nil {
		return ""
	}
	return strings.Trim(m[1], "\"'")
}

// cdTargetBefore is the directory of the last cd before offset in the
// clause, or "": a ./target after (cd DIR && ...) is DIR/target.
func cdTargetBefore(clause string, offset int) string {
	dir := ""
	for _, m := range cdRE.FindAllStringSubmatchIndex(clause, -1) {
		if m[0] >= offset {
			break
		}
		dir = strings.Trim(clause[m[2]:m[3]], "\"'")
	}
	return dir
}

// isToolRunner says whether a ./target is one of the framework tools a unit
// checks itself with, never its subject.
func isToolRunner(p string) bool {
	p = strings.TrimPrefix(path.Clean(p), "./")
	return p == "scripts/mutants" || p == "scripts/residue"
}

// mutantsFlagValue names the scripts/mutants flags that take a value; the
// parse of its source is the authority, and this is the fallback when the
// checkout has no tool (a fixture repository).
var mutantsFlagValue = map[string]bool{
	"run": true, "work": true, "root": true, "ergo": true, "memory": true,
	"base": true, "o": true, "fail-logs": true, "check-touched": true, "workers": true,
}

// mutantsTargets reads the positional PACKAGE arguments of a
// go run .../scripts/mutants clause: check and lower name the stage0
// ledgers, a directory is its own package, a ledger file is itself. They are
// the code the mutants judge, so a unit whose writable paths reach them is
// not BLOCKED-OUTSIDE-PATHS.
func (c *checker) mutantsTargets(clause, dir string) []string {
	words := shellWords(clause)
	for i := 0; i+2 < len(words); i++ {
		if words[i] != "go" || words[i+1] != "run" || !strings.HasSuffix(words[i+2], "scripts/mutants") {
			continue
		}
		spec := c.scriptFlags("scripts/mutants")
		var refs []string
		for j := i + 3; j < len(words); j++ {
			w := words[j]
			if strings.HasPrefix(w, "-") {
				name := strings.TrimLeft(w, "-")
				if strings.Contains(name, "=") {
					continue
				}
				takes := mutantsFlagValue[name]
				if v, ok := spec[name]; ok {
					takes = v
				}
				if takes {
					j++
				}
				continue
			}
			switch w {
			case "check", "lower":
				refs = append(refs, "internal/stage0/"+w)
			default:
				p := strings.TrimPrefix(w, "./")
				if p == "" || p == "." || strings.HasPrefix(p, "..") {
					continue
				}
				if dir != "" {
					p = path.Join(dir, p)
				}
				p = path.Clean(p)
				if c.isDir(p) {
					refs = append(refs, p)
				} else if c.exists(p) {
					refs = append(refs, p)
				}
			}
		}
		return refs
	}
	return nil
}

func (c *checker) abs(rel string) string { return filepath.Join(c.repo, filepath.FromSlash(rel)) }

func (c *checker) exists(rel string) bool {
	fi, err := os.Stat(c.abs(rel))
	return err == nil && fi.Mode().IsRegular()
}

func (c *checker) isDir(rel string) bool {
	fi, err := os.Stat(c.abs(rel))
	return err == nil && fi.IsDir()
}

// ownerOfTest walks the checkout's _test.go files for func name(.
func (c *checker) ownerOfTest(name string) string {
	needle := "func " + name + "("
	var owner string
	_ = filepath.WalkDir(c.repo, func(p string, d fs.DirEntry, err error) error {
		if err != nil || owner != "" {
			return nil
		}
		if d.IsDir() && d.Name() == ".git" {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return nil
		}
		if bytes.Contains(data, []byte(needle)) {
			rel, err := filepath.Rel(c.repo, p)
			if err == nil {
				owner = filepath.ToSlash(rel)
			}
		}
		return nil
	})
	return owner
}

// targetInWritable says whether a red/accept target is reachable from the
// writable patterns: a file matches one, and a package directory is reached
// when a pattern names a file under it.
func targetInWritable(writable []string, ref string) bool {
	for _, p := range writable {
		if matchGlob(p, ref) {
			return true
		}
		if strings.HasPrefix(p, ref+"/") {
			return true
		}
	}
	return false
}

func uniqueSorted(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// splitTop splits on sep at the top level only: outside quotes, $(), and
// { }. The && of a 2>&1 redirect is not a split. An unquoted '#' comment is
// dropped to its end of line, as sh -c reads it, so the text it swallowed
// never looks like a clause of its own.
func splitTop(cmd, sep string) []string {
	var out []string
	var b strings.Builder
	depth := 0
	quote := byte(0)
	esc := false
	for i := 0; i < len(cmd); i++ {
		ch := cmd[i]
		if esc {
			b.WriteByte(ch)
			esc = false
			continue
		}
		if quote != 0 {
			b.WriteByte(ch)
			if ch == '\\' && quote == '"' {
				esc = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
			b.WriteByte(ch)
			continue
		case '\\':
			esc = true
			b.WriteByte(ch)
			continue
		case '(', '{':
			depth++
			b.WriteByte(ch)
			continue
		case ')', '}':
			if depth > 0 {
				depth--
			}
			b.WriteByte(ch)
			continue
		case '#':
			if hashStartsWord(cmd, i) {
				j := strings.IndexByte(cmd[i:], '\n')
				if j < 0 {
					i = len(cmd)
				} else {
					b.WriteByte('\n')
					i += j
				}
				continue
			}
		}
		if depth == 0 && strings.HasPrefix(cmd[i:], sep) {
			if sep == "&&" && i > 0 && cmd[i-1] == '>' {
				b.WriteByte(ch)
				continue
			}
			out = append(out, strings.TrimSpace(b.String()))
			b.Reset()
			i += len(sep) - 1
			continue
		}
		b.WriteByte(ch)
	}
	out = append(out, strings.TrimSpace(b.String()))
	return out
}

// hashStartsWord says whether the '#' at cmd[i] starts a shell comment: sh
// reads one at the start of a word only.
func hashStartsWord(cmd string, i int) bool {
	if i == 0 {
		return true
	}
	switch cmd[i-1] {
	case ' ', '\t', '\n', ';', '&', '|', '(', '{':
		return true
	}
	return false
}

// hashCommentTrap says whether one line's unquoted '#' comment swallows what
// reads as a later clause (a separator in the comment). sh -c drops that
// clause, so the line checks less than it says.
func hashCommentTrap(line string) bool {
	i := hashCommentStart(line)
	if i < 0 {
		return false
	}
	rest := line[i+1:]
	return strings.Contains(rest, "&&") || strings.Contains(rest, "||") || strings.ContainsRune(rest, ';')
}

// hashCommentStart is the offset of an unquoted '#' that starts a comment, or
// -1.
func hashCommentStart(line string) int {
	quote := byte(0)
	esc := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if esc {
			esc = false
			continue
		}
		if quote != 0 {
			if ch == '\\' && quote == '"' {
				esc = true
			} else if ch == quote {
				quote = 0
			}
			continue
		}
		switch ch {
		case '\'', '"', '`':
			quote = ch
		case '\\':
			esc = true
		case '#':
			if hashStartsWord(line, i) {
				return i
			}
		}
	}
	return -1
}

// runShell runs cmd under sh in dir with a context bound and copies all
// output to w. It returns the exit code (-1 on a timeout) and the timeout
// error alone.
func runShell(cmd, dir string, timeout time.Duration, w io.Writer) (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	sh := exec.CommandContext(ctx, shellPath, "-c", cmd)
	sh.Dir = dir
	sh.Stdout = w
	sh.Stderr = w
	err := sh.Run()
	if ctx.Err() != nil {
		return -1, fmt.Errorf("timed out after %s", timeout)
	}
	if err == nil {
		return 0, nil
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return ee.ExitCode(), nil
	}
	return -1, err
}

// runGit runs git in dir and returns stdout, stderr and the error.
func runGit(dir string, args ...string) (string, string, error) {
	cmd := exec.Command("git", append([]string{"--no-optional-locks"}, args...)...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}

func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
