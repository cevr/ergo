package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/stage0/lint"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0front"
	"github.com/cevr/ergo/internal/testwait"
)

// wildcardRatchetPath is the wildcard-catch ratchet: per tree, the
// findings of the self-hosted lint rule wildcard-catch (L173). A count may
// only fall; it is generated (wildcardRatchetCommand writes it).
var wildcardRatchetPath = filepath.Join("testdata", "wildcard_catch.count")

const wildcardRatchetCommand = "ERGO_WRITE_RATCHET=1 go test -count=1 -run '^TestWildcardCatchRatchet$' ./internal/selfhostcheck"

// wildcardTrees is each tree the ratchet counts: every module under
// examples/ and modules/, and std.
func wildcardTrees(t *testing.T) []string {
	t.Helper()
	var trees []string
	for _, parent := range []string{"examples", "modules"} {
		entries, err := os.ReadDir(filepath.Join(repoRoot(), parent))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			rel := parent + "/" + e.Name()
			if _, err := os.Stat(filepath.Join(repoRoot(), rel, "ergo.mod")); err == nil {
				trees = append(trees, rel)
			}
		}
	}
	return append(trees, "std")
}

// wildcardTally is one tree's measure: its wildcard-catch findings, and
// its own files' rest arms by syntax, catch and match apart.
type wildcardTally struct {
	findings   int
	catchRest  int
	matchUnder int
}

// restArms counts the catch arms that take the rest (case _ or a lone
// lower-case name) and the match cases written case _, in the tree's own
// packages, each once, checked or not.
func restArms(as []stage0front.Analysis) (catchRest, matchUnder int) {
	seen := map[string]bool{}
	for _, a := range as {
		for _, u := range lint.InputOf(a).Units {
			key := u.Module + "\x00" + u.Path
			if u.Dependency || seen[key] {
				continue
			}
			seen[key] = true
			c, m := unitRestArms(u)
			catchRest += c
			matchUnder += m
		}
	}
	return catchRest, matchUnder
}

func unitRestArms(u lint.Unit) (catchRest, matchUnder int) {
	for _, f := range u.Files {
		if f.Syntax == nil {
			continue
		}
		syntax.Inspect(f.Syntax, func(n syntax.Node) bool {
			switch x := n.(type) {
			case *syntax.CatchExpr:
				for _, arm := range x.Arms {
					if len(arm.Types) != 1 {
						continue
					}
					if id, ok := arm.Types[0].(*syntax.Ident); ok && (id.Name == "_" || strings.ToLower(id.Name[:1]) == id.Name[:1]) {
						catchRest++
					}
				}
			case *syntax.CaseClause:
				if len(x.List) == 0 {
					matchUnder++
				} else if id, ok := x.List[0].(*syntax.Ident); ok && len(x.List) == 1 && id.Name == "_" {
					matchUnder++
				}
			}
			return true
		})
	}
	return catchRest, matchUnder
}

// runWildcardLint runs lintdump with wildcard-catch on over the tree's
// analyses, under the kernel memory limit, and counts its findings.
func runWildcardLint(t *testing.T, ctx context.Context, bin, dir string) wildcardTally {
	t.Helper()
	all, left, _, err := stage0front.CheckTree(dir)
	if err != nil {
		t.Fatalf("CheckTree(%s): %v", dir, err)
	}
	for _, n := range left {
		t.Log(n.Line())
	}
	var as []stage0front.Analysis
	var unchecked []string
	for _, a := range all {
		if lint.InputOf(a).Checked {
			as = append(as, a)
		} else {
			unchecked = append(unchecked, a.Root().Path)
		}
	}
	if len(unchecked) > 0 {
		t.Logf("%s: %d roots do not check and are not counted: %v", dir, len(unchecked), unchecked)
	}
	catchRest, matchUnder := restArms(all)
	if len(as) == 0 {
		return wildcardTally{catchRest: catchRest, matchUnder: matchUnder}
	}
	diskRoots := map[string]string{}
	for _, a := range as {
		for _, p := range a.Packages() {
			if p.Module == "" {
				diskRoots[a.ModuleOf(p)] = dir
			}
		}
	}
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "ergo.lint.json")
	writeLines(t, cfgPath, []string{`{"version":1,"rules":{"wildcard-catch":"warning"}}`})
	manifestPath, _ := lintDumpManifest(t, tmp, as, diskRoots)
	args := []string{"-std", stdDir(), "-config", cfgPath, "-corpus", manifestPath}
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var out, errOut strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := proclimit.Run(cmd, limit)
	var res ergoLintResult
	if err := json.Unmarshal([]byte(out.String()), &res); err != nil {
		t.Fatalf("lintdump over %s: %v (%v)\n%s", dir, err, runErr, errOut.String())
	}
	n := 0
	for _, f := range res.Findings {
		if f.Rule == "wildcard-catch" {
			n++
			t.Logf("%s:%d:%d: %s", f.File, f.Line, f.Column, f.Message)
		}
	}
	return wildcardTally{findings: n, catchRest: catchRest, matchUnder: matchUnder}
}

func readWildcardRatchet(t *testing.T) map[string]int {
	t.Helper()
	data, err := os.ReadFile(wildcardRatchetPath)
	if err != nil {
		t.Fatalf("%v: write it with %s", err, wildcardRatchetCommand)
	}
	out := map[string]int{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 || strings.HasPrefix(line, "#") {
			continue
		}
		n, err := strconv.Atoi(fields[1])
		if err != nil {
			t.Fatalf("%s: %q: %v", wildcardRatchetPath, line, err)
		}
		out[fields[0]] = n
	}
	return out
}

// TestWildcardCatchRatchet holds the repository's wildcard-catch findings
// to the ratchet: a tree whose count rises fails; one that falls fails
// until the ratchet is regenerated, so the fall is kept.
//
// It builds Go because the self-hosted linter runs as the built lintdump
// over the trees' checked packages, as TestCompilerLintAgrees does.
func TestWildcardCatchRatchet(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	bin := lintDumpBin(t, ctx)
	head := map[string]int{}
	var table []string
	for _, tree := range wildcardTrees(t) {
		t.Run(tree, func(t *testing.T) {
			tally := runWildcardLint(t, ctx, bin, filepath.Join(repoRoot(), tree))
			head[tree] = tally.findings
			table = append(table, fmt.Sprintf("%s\t%d\t%d\t%d", tree, tally.matchUnder, tally.catchRest, tally.findings))
		})
	}
	t.Logf("tree\tmatch case _\tcatch rest arms\twildcard-catch\n%s", strings.Join(table, "\n"))
	names := make([]string, 0, len(head))
	for tree := range head {
		names = append(names, tree)
	}
	sort.Strings(names)
	if os.Getenv("ERGO_WRITE_RATCHET") == "1" {
		lines := []string{"# generated by " + wildcardRatchetCommand + "; do not edit"}
		for _, tree := range names {
			lines = append(lines, fmt.Sprintf("%s %d", tree, head[tree]))
		}
		writeLines(t, wildcardRatchetPath, lines)
		return
	}
	base := readWildcardRatchet(t)
	for _, tree := range names {
		if head[tree] > base[tree] {
			t.Errorf("%s: wildcard-catch rose from %d to %d: name the failures the new arms handle", tree, base[tree], head[tree])
		} else if head[tree] < base[tree] {
			t.Errorf("%s: wildcard-catch fell from %d to %d: keep the fall with %s", tree, base[tree], head[tree], wildcardRatchetCommand)
		}
	}
	trees := map[string]bool{}
	for _, tree := range wildcardTrees(t) {
		trees[tree] = true
	}
	for tree, n := range base {
		if !trees[tree] && n > 0 {
			t.Errorf("%s: gone from the trees: keep the fall with %s", tree, wildcardRatchetCommand)
		}
	}
}
