package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

func gitCmd(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=reach-test", "GIT_AUTHOR_EMAIL=reach@test",
		"GIT_COMMITTER_NAME=reach-test", "GIT_COMMITTER_EMAIL=reach@test")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func newRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	gitCmd(t, dir, "init", "-q")
	gitCmd(t, dir, "config", "user.email", "reach@test")
	gitCmd(t, dir, "config", "user.name", "reach-test")
	return dir
}

func writeFile(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, dir, msg string) string {
	t.Helper()
	gitCmd(t, dir, "add", "-A")
	gitCmd(t, dir, "commit", "-q", "-m", msg)
	return gitCmd(t, dir, "rev-parse", "HEAD")
}

// copyTable puts the real guard table in the scratch checkout, so the
// default <root>/scripts/land/reach.tsv path is the one under test.
func copyTable(t *testing.T, dir string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "reach.tsv"))
	if err != nil {
		t.Fatalf("reading the checked table: %v", err)
	}
	writeFile(t, dir, "scripts/land/reach.tsv", string(data))
}

func reachOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(append([]string{"-root", dir}, args...), &out, &errb)
	if code != 0 {
		t.Fatalf("reach %s: exit %d\n%s", strings.Join(args, " "), code, errb.String())
	}
	return out.String()
}

// The scope every emitted line runs in, written out here so a change to
// reach's wrapper or its memory cap fails the assertions instead of following
// the code.
const (
	scope8  = "systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 "
	scope24 = "systemd-run --user --scope -q -p MemoryMax=24G -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 "
)

func lines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// TestReachTableAndImporterClosure covers the guard table and the Ergo
// importer closure: one changed file in compiler/nb2/emit reaches its guard,
// every package that imports it (directly or through another package), and
// the standard, module and test-runner guards of the table, each command
// once. A folder of fixtures is not a package and is never checked. Mutants:
// land-reach-drops-importers (touched packages only),
// land-reach-no-capture ({1} left in the module command),
// land-reach-guard-rows-ignored (no guard lines at all) and
// land-reach-checks-testdata (a fixture folder checked as a package).
func TestReachTableAndImporterClosure(t *testing.T) {
	dir := newRepo(t)
	copyTable(t, dir)
	writeFile(t, dir, "compiler/nb2/mir/mir.ergo", "func M() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/emit/emit.ergo", "import nb2/mir\n\nfunc Emit() int { 0 }\n")
	writeFile(t, dir, "compiler/reghome/reghome.ergo", "import nb2/emit\n\nfunc Home() int { 0 }\n")
	writeFile(t, dir, "compiler/consumer/consumer.ergo", "import reghome\n\nfunc Use() int { 0 }\n")
	writeFile(t, dir, "std/http/http.ergo", "import nb2/emit\n\nfunc Serve() int { 0 }\n")
	writeFile(t, dir, "modules/git/ergo.mod", "module github.com/cevr/ergo/modules/git\n")
	writeFile(t, dir, "modules/git/locks/locks.ergo", "import reghome\n\nfunc Lock() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/fromcheck/fromcheck.ergo", "func Fb() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/testdata/fixture.ergo", "func Broken( { 0 }\n")
	writeFile(t, dir, "scripts/land/testdata/mutants.json", "{}\n")
	writeFile(t, dir, "cmd/ergo/test.go", "package main\n")
	writeFile(t, dir, "docs/dry.md", "x\n")
	base := commit(t, dir, "base")

	// Two changed files in the emit package: one guard and one check.
	writeFile(t, dir, "compiler/nb2/emit/emit.ergo", "import nb2/mir\n\nfunc Emit() int { 1 }\n")
	writeFile(t, dir, "compiler/nb2/emit/emit2.ergo", "func Other() int { 2 }\n")
	writeFile(t, dir, "compiler/nb2/fromcheck/fromcheck.ergo", "func Fb() int { 1 }\n")
	writeFile(t, dir, "compiler/nb2/testdata/fixture.ergo", "func Broken( { 1 }\n")
	writeFile(t, dir, "std/http/http.ergo", "import nb2/emit\n\nfunc Serve() int { 1 }\n")
	writeFile(t, dir, "modules/git/locks/locks.ergo", "import reghome\n\nfunc Lock() int { 1 }\n")
	writeFile(t, dir, "scripts/land/testdata/mutants.json", "{\"x\":1}\n")
	writeFile(t, dir, "cmd/ergo/test.go", "package main\n\nfunc T() {}\n")
	head := commit(t, dir, "head")

	out := reachOutput(t, dir, "-diff", base+".."+head)
	got := lines(out)
	want := []string{
		scope8 + "bin/ergo test --run emitCopiesCount.EmitCopiesNoContext ./compiler/nb2/emit",
		scope24 + "go test -count=1 -timeout 1800s -run '^(TestNb2FbSharesItsPackage|TestNb2FbTransitiveCloneReach)$' ./internal/selfhostcheck",
		scope8 + "go test -count=1 -timeout 600s -run '^TestStdLawLedger$' ./internal/stage0/stdlib",
		scope8 + "go run ./scripts/examples -modules git",
		scope8 + "go run ./scripts/residue",
		scope8 + "go test -count=1 -timeout 600s -run '^TestTestCommand$' ./cmd/ergo",
	}
	index := map[string]int{}
	for i, line := range got {
		index[line] = i + 1
	}
	for _, w := range want {
		if index[w] == 0 {
			t.Errorf("missing check %q in:\n%s", w, out)
		}
	}
	if n := strings.Count(out, "emitCopiesCount.EmitCopiesNoContext"); n != 1 {
		t.Errorf("the emit guard is emitted %d times, want once:\n%s", n, out)
	}
	if n := strings.Count(out, "CI=1 bin/ergo check compiler/nb2/emit\n"); n != 1 {
		t.Errorf("compiler/nb2/emit is checked %d times, want once:\n%s", n, out)
	}
	for _, pkg := range []string{
		"compiler/nb2/emit", "compiler/reghome", "compiler/consumer",
		"std/http", "modules/git/locks", "compiler/nb2/fromcheck",
	} {
		if !strings.Contains(out, "CI=1 bin/ergo check "+pkg+"\n") {
			t.Errorf("missing check for the touched package or an importer %q:\n%s", pkg, out)
		}
	}
	if strings.Contains(out, "check compiler/nb2/mir") {
		t.Errorf("an unchanged, importing-only package is checked:\n%s", out)
	}
	if strings.Contains(out, "check compiler/nb2/testdata") {
		t.Errorf("a testdata folder of fixtures is checked as a package:\n%s", out)
	}
	if got[0] != want[0] {
		t.Errorf("the first line is %q, want the emit guard", got[0])
	}
}

// TestDeletedPackageKeepsImporters covers a trial diff that deletes a
// package: reach names no check for the deleted folder (or one a diff leaves
// without .ergo files), while the packages importing it at the trial are
// still checked, so the deletion is judged in its importers. The graph is
// read from the trial tree, not the hub's. Mutant:
// land-reach-deleted-package (a .ergo-named folder checked even when it is no
// longer a package).
func TestDeletedPackageKeepsImporters(t *testing.T) {
	dir := newRepo(t)
	copyTable(t, dir)
	writeFile(t, dir, "compiler/dead/dead.ergo", "func Dead() int { 0 }\n")
	writeFile(t, dir, "compiler/user/user.ergo", "import compiler/dead\n\nfunc Use() int { return Dead() }\n")
	writeFile(t, dir, "compiler/other/other.ergo", "func Other() int { 0 }\n")
	base := commit(t, dir, "base")

	// The head deletes the package but leaves the folder, without .ergo
	// files: it is no package and its importer must still be checked.
	gitCmd(t, dir, "rm", "-q", "compiler/dead/dead.ergo")
	writeFile(t, dir, "compiler/dead/README.md", "gone\n")
	head := commit(t, dir, "head")

	out := reachOutput(t, dir, "-diff", base+".."+head)
	if strings.Contains(out, "check compiler/dead") {
		t.Errorf("reach checks the deleted package:\n%s", out)
	}
	if !strings.Contains(out, "CI=1 bin/ergo check compiler/user\n") {
		t.Errorf("reach does not check the deleted package's importer:\n%s", out)
	}
	if strings.Contains(out, "check compiler/other") {
		t.Errorf("reach checks an untouched package:\n%s", out)
	}
}

// TestRecheckSkipsDisjointLanding covers -recheck: a landed diff disjoint
// from the head's read closure and guard rows is CLEAN; one that touches the
// head's package, an importer of it, or a guard row it reached emits only
// the intersection. Mutants: land-reach-recheck-always-clean (CLEAN on every
// landed diff) and land-reach-recheck-never-clean (no CLEAN at all).
func TestRecheckSkipsDisjointLanding(t *testing.T) {
	dir := newRepo(t)
	copyTable(t, dir)
	writeFile(t, dir, "compiler/syntax/s.ergo", "func S() int { 0 }\n")
	writeFile(t, dir, "compiler/check/c.ergo", "import syntax\n\nfunc C() int { 0 }\n")
	writeFile(t, dir, "compiler/other/o.ergo", "func O() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/emit/e.ergo", "func E() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/fromcheck/f.ergo", "func F() int { 0 }\n")
	base := commit(t, dir, "base")

	writeFile(t, dir, "compiler/syntax/s.ergo", "func S() int { 1 }\n")
	head := commit(t, dir, "head")

	// Each landed diff branches from base alone, so it is the only change in
	// base..landed.
	landed := func(msg, file, content string) string {
		t.Helper()
		gitCmd(t, dir, "checkout", "-q", "-B", "landed", base)
		writeFile(t, dir, file, content)
		return commit(t, dir, msg)
	}
	disjoint := landed("landed-disjoint", "compiler/other/o.ergo", "func O() int { 1 }\n")
	importer := landed("landed-importer", "compiler/check/c.ergo", "import syntax\n\nfunc C() int { 1 }\n")
	same := landed("landed-same", "compiler/syntax/s.ergo", "func S() int { 2 }\n")

	out := reachOutput(t, dir, "-recheck", "-head-diff", base+".."+head, "-landed-diff", base+".."+disjoint)
	if strings.TrimSpace(out) != "CLEAN" {
		t.Errorf("a disjoint landed diff is not CLEAN:\n%s", out)
	}

	out = reachOutput(t, dir, "-recheck", "-head-diff", base+".."+head, "-landed-diff", base+".."+importer)
	if strings.TrimSpace(out) == "CLEAN" {
		t.Errorf("a landed diff touching the head's importer is CLEAN")
	}
	if !strings.Contains(out, "CI=1 bin/ergo check compiler/check\n") {
		t.Errorf("the intersection does not check the importer compiler/check:\n%s", out)
	}
	if strings.Contains(out, "CI=1 bin/ergo check compiler/other\n") {
		t.Errorf("the intersection checks a package outside the head's closure:\n%s", out)
	}

	out = reachOutput(t, dir, "-recheck", "-head-diff", base+".."+head, "-landed-diff", base+".."+same)
	if !strings.Contains(out, "CI=1 bin/ergo check compiler/syntax\n") {
		t.Errorf("the intersection does not check the head's own package:\n%s", out)
	}

	// Guard rows: the emit guard is in the head's read set, fromcheck's is not.
	gitCmd(t, dir, "checkout", "-q", "-B", "emit-head", base)
	writeFile(t, dir, "compiler/nb2/emit/e.ergo", "func E() int { 1 }\n")
	emitHead := commit(t, dir, "emit-head")
	emitLanded := landed("emit-landed", "compiler/nb2/emit/e.ergo", "func E() int { 2 }\n")
	out = reachOutput(t, dir, "-recheck", "-head-diff", base+".."+emitHead, "-landed-diff", base+".."+emitLanded)
	if !strings.Contains(out, "emitCopiesCount.EmitCopiesNoContext") {
		t.Errorf("the landed diff reaches the emit guard but the intersection has no guard:\n%s", out)
	}
	otherGuard := landed("other-guard-landed", "compiler/nb2/fromcheck/f.ergo", "func F() int { 1 }\n")
	out = reachOutput(t, dir, "-recheck", "-head-diff", base+".."+emitHead, "-landed-diff", base+".."+otherGuard)
	if strings.TrimSpace(out) != "CLEAN" {
		t.Errorf("a landed diff on another guard row's package is not CLEAN:\n%s", out)
	}
}

// TestSequentialPrecheckAndTrialRef covers land.sh's precheck: two heads
// branched off different sides of a criss-cross that conflict pairwise merge
// cleanly in order on main, and --write-trial leaves refs/land/trial at the
// sequential trial. Mutants: land-seq-trial-merges-main (each head merged
// onto main alone, losing the head before it) and land-seq-trial-no-ref (the
// flag writes no ref).
func TestSequentialPrecheckAndTrialRef(t *testing.T) {
	hub := newRepo(t)
	writeFile(t, hub, "f", "0\n")
	writeFile(t, hub, "g", "0\n")
	writeFile(t, hub, "h", "0\n")
	c0 := commit(t, hub, "c0")
	gitCmd(t, hub, "branch", "side-a", c0)
	gitCmd(t, hub, "branch", "side-b", c0)

	gitCmd(t, hub, "checkout", "-q", "side-a")
	writeFile(t, hub, "f", "A\n")
	sideA := commit(t, hub, "A")
	gitCmd(t, hub, "checkout", "-q", "side-b")
	writeFile(t, hub, "f", "B\n")
	sideB := commit(t, hub, "B")

	// main is the criss-cross's resolved merge: both sides' files, f taken
	// from neither side alone.
	gitCmd(t, hub, "checkout", "-q", "-B", "main", sideA)
	mergeCmd := exec.Command("git", "--no-optional-locks", "-C", hub, "merge", "-q", "--no-ff", "-m", "M", sideB)
	mergeCmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=reach-test", "GIT_AUTHOR_EMAIL=reach@test",
		"GIT_COMMITTER_NAME=reach-test", "GIT_COMMITTER_EMAIL=reach@test")
	if err := mergeCmd.Run(); err == nil {
		t.Fatalf("the sides' merge did not conflict, so the criss-cross is not set up")
	}
	writeFile(t, hub, "f", "AB\n")
	gitCmd(t, hub, "add", "f")
	gitCmd(t, hub, "commit", "-q", "--no-edit")
	main := gitCmd(t, hub, "rev-parse", "HEAD")

	// Each head continues its own side without touching the criss-crossed
	// file: pairwise they conflict, sequentially onto main they do not.
	gitCmd(t, hub, "checkout", "-q", "-B", "ha", sideA)
	writeFile(t, hub, "g", "1\n")
	gitCmd(t, hub, "add", "g")
	gitCmd(t, hub, "commit", "-q", "-m", "HA")
	ha := gitCmd(t, hub, "rev-parse", "HEAD")
	gitCmd(t, hub, "checkout", "-q", "-B", "hb", sideB)
	writeFile(t, hub, "h", "1\n")
	gitCmd(t, hub, "add", "h")
	gitCmd(t, hub, "commit", "-q", "-m", "HB")
	hb := gitCmd(t, hub, "rev-parse", "HEAD")
	gitCmd(t, hub, "checkout", "-q", "main")

	land := filepath.Join("..", "land.sh")
	args := []string{land, "precheck", "--head", "ha=" + ha, "--head", "hb=" + hb}
	runPrecheck := func(extra ...string) (string, int) {
		t.Helper()
		cmd := exec.Command("sh", append(append([]string{}, args...), extra...)...)
		cmd.Env = append(os.Environ(),
			"LAND_HUB="+hub, "LAND_TOOLS=skip", "LAND_REACH=", "LAND_ORIGIN=origin",
			"REACH_ROOT=", "REACH_DIFF=", "REACH_TSV=", "REACH_ERGO=")
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		err := cmd.Run()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("precheck: %v\n%s", err, out.String())
		}
		return out.String(), code
	}

	out, code := runPrecheck()
	if code != 0 {
		t.Fatalf("the sequential pre-check held a head that merges cleanly in order (exit %d):\n%s", code, out)
	}
	for _, want := range []string{"OK ha " + ha, "OK hb " + hb} {
		if !strings.Contains(out, want) {
			t.Errorf("the pre-check does not say %q:\n%s", want, out)
		}
	}
	if err := exec.Command("git", "--no-optional-locks", "-C", hub, "rev-parse", "--verify", "--quiet", "refs/land/trial").Run(); err == nil {
		t.Errorf("precheck wrote refs/land/trial without --write-trial")
	}

	out, code = runPrecheck("--write-trial")
	if code != 0 {
		t.Fatalf("precheck --write-trial exited %d:\n%s", code, out)
	}
	trial := gitCmd(t, hub, "rev-parse", "refs/land/trial")
	if trial == main {
		t.Errorf("refs/land/trial is main %s, not the sequential trial", main)
	}
	if got := gitCmd(t, hub, "rev-parse", trial+"^2"); got != hb {
		t.Errorf("the trial's second parent is %s, want hb %s", got, hb)
	}
	for file, want := range map[string]string{"f": "AB", "g": "1", "h": "1"} {
		if got := gitCmd(t, hub, "show", trial+":"+file); got != want {
			t.Errorf("the trial tree's %s is %q, want %q", file, got, want)
		}
	}
}

// TestReachBatchesImportersAndScopesMemory covers a landing's two costs: the
// importer checks are one batched 'ergo check' per module root (not one cold
// compiler per folder), and every emitted line runs inside a systemd-run
// memory scope, 8G normally and 24G for the selfhostcheck line. Mutants:
// land-reach-unbatched-checks (one command per folder),
// land-reach-unscoped-lines (no scope at all),
// land-reach-flat-memory (the selfhostcheck line capped at 8G) and
// land-reach-double-scoped (a row that carries its own MemoryMax wrapped
// again).
func TestReachBatchesImportersAndScopesMemory(t *testing.T) {
	dir := newRepo(t)
	copyTable(t, dir)
	// A guard row that carries its own MemoryMax keeps it: it is emitted
	// verbatim, never wrapped in a second scope.
	ownScope := "systemd-run --user --scope -q -p MemoryMax=12G -- true"
	table, err := os.ReadFile(filepath.Join(dir, "scripts/land/reach.tsv"))
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, dir, "scripts/land/reach.tsv", string(table)+"compiler/nb2/fromcheck/**\t"+ownScope+"\n")
	writeFile(t, dir, "compiler/ergo.mod", "module compiler\n")
	writeFile(t, dir, "compiler/nb2/mir/mir.ergo", "func M() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/emit/emit.ergo", "import nb2/mir\n\nfunc Emit() int { 0 }\n")
	writeFile(t, dir, "compiler/reghome/reghome.ergo", "import nb2/emit\n\nfunc Home() int { 0 }\n")
	writeFile(t, dir, "compiler/consumer/consumer.ergo", "import reghome\n\nfunc Use() int { 0 }\n")
	writeFile(t, dir, "compiler/nb2/fromcheck/fromcheck.ergo", "func Fb() int { 0 }\n")
	writeFile(t, dir, "std/ergo.mod", "module github.com/cevr/ergo/std\n")
	writeFile(t, dir, "std/http/http.ergo", "import compiler/nb2/emit\n\nfunc Serve() int { 0 }\n")
	writeFile(t, dir, "modules/jsonschema/ergo.mod", "module github.com/cevr/ergo/modules/jsonschema\n")
	writeFile(t, dir, "modules/jsonschema/schema/schema.ergo", "import compiler/nb2/emit\n\nfunc Schema() int { 0 }\n")
	writeFile(t, dir, "examples/calc/ergo.mod", "module github.com/cevr/ergo/examples/calc\n")
	writeFile(t, dir, "examples/calc/main.ergo", "import compiler/nb2/emit\n\nfunc Main() int { 0 }\n")
	base := commit(t, dir, "base")

	writeFile(t, dir, "compiler/nb2/emit/emit.ergo", "import nb2/mir\n\nfunc Emit() int { 1 }\n")
	writeFile(t, dir, "compiler/nb2/fromcheck/fromcheck.ergo", "func Fb() int { 1 }\n")
	head := commit(t, dir, "head")

	out := reachOutput(t, dir, "-diff", base+".."+head)
	got := lines(out)
	verbatim := false
	for _, line := range got {
		if line == ownScope {
			verbatim = true
		}
		if strings.HasPrefix(line, scope8) || strings.HasPrefix(line, scope24) || line == ownScope {
			continue
		}
		t.Errorf("a reach line is not in a systemd-run memory scope: %q", line)
	}
	if !verbatim {
		t.Errorf("a guard row that names its own MemoryMax is not emitted verbatim: %q\n%s", ownScope, out)
	}
	for _, line := range got {
		if n := strings.Count(line, "MemoryMax="); n > 1 {
			t.Errorf("a line is wrapped in %d memory scopes, want one: %q", n, line)
		}
	}

	checks := 0
	for _, line := range got {
		if !strings.Contains(line, "bin/ergo check ") {
			continue
		}
		checks++
		if !strings.HasPrefix(line, scope8) {
			t.Errorf("a check line is not in the 8G scope: %q", line)
		}
	}
	if checks != 4 {
		t.Errorf("reach emits %d check commands, want one per affected module (4):\n%s", checks, out)
	}
	wantCompiler := scope8 + "env CI=1 bin/ergo check compiler/consumer compiler/nb2/emit compiler/nb2/fromcheck compiler/reghome"
	if !strings.Contains(out, wantCompiler+"\n") {
		t.Errorf("the compiler module's packages are not one batched check %q:\n%s", wantCompiler, out)
	}
	if strings.Contains(out, "check compiler/nb2/emit\n") {
		t.Errorf("an importer package is checked alone, not batched by module:\n%s", out)
	}
	for _, pkg := range []string{"std/http", "modules/jsonschema/schema", "examples/calc"} {
		if !strings.Contains(out, scope8+"env CI=1 bin/ergo check "+pkg+"\n") {
			t.Errorf("the importer %q is not checked:\n%s", pkg, out)
		}
	}

	if n := strings.Count(out, "MemoryMax=24G"); n != 1 {
		t.Errorf("%d lines are capped at 24G, want only the selfhostcheck line:\n%s", n, out)
	}
	if !strings.Contains(out, scope24+"go test -count=1 -timeout 1800s") ||
		!strings.Contains(out, "./internal/selfhostcheck\n") {
		t.Errorf("the selfhostcheck line is not in the 24G scope:\n%s", out)
	}
}

// TestReachBigCheckNoFixtureImporter covers the compiler check line of
// Landings 503 and 504: a touched package that many packages import, and
// fixture folders under testdata that import it too. The line names every
// real importer, no testdata folder (a fixture is no importer either), and
// with more than bigCheck packages it runs in the 24G scope: one check of the
// compiler's 123 packages peaked at 13.06 GB cold and 8G killed it. Mutants:
// land-reach-check-names-testdata (the closure follows a fixture importer)
// and land-reach-big-check-in-check-memory (the big line back under 8G).
func TestReachBigCheckNoFixtureImporter(t *testing.T) {
	dir := newRepo(t)
	writeFile(t, dir, "scripts/land/reach.tsv", "# no guard rows\n")
	writeFile(t, dir, "compiler/ergo.mod", "module compiler\n")
	writeFile(t, dir, "compiler/core/core.ergo", "func Core() int { 0 }\n")
	n := bigCheck + 1
	for i := 0; i < n; i++ {
		writeFile(t, dir, fmt.Sprintf("compiler/p%03d/p.ergo", i), "import core\n\nfunc P() int { 0 }\n")
	}
	writeFile(t, dir, "compiler/nb2/testdata/stdcorpus/a/a.ergo", "import core\n\nfunc Broken( { 0 }\n")
	writeFile(t, dir, "compiler/nb2/emit/testdata/e.ergo", "import core\n\nfunc Broken( { 0 }\n")
	base := commit(t, dir, "base")
	writeFile(t, dir, "compiler/core/core.ergo", "func Core() int { 1 }\n")
	head := commit(t, dir, "head")

	got := lines(reachOutput(t, dir, "-diff", base+".."+head))
	if len(got) != 1 {
		t.Fatalf("reach emits %d lines, want the one compiler check:\n%s", len(got), strings.Join(got, "\n"))
	}
	line := got[0]
	if strings.Contains(line, "testdata") {
		t.Errorf("the check line names a testdata folder: %q", line)
	}
	if c := strings.Count(line, " compiler/"); c != n+1 {
		t.Errorf("the check line names %d packages, want %d: %q", c, n+1, line)
	}
	if !strings.HasPrefix(line, scope24+"env CI=1 bin/ergo check ") {
		t.Errorf("a check of %d packages is not in the 24G scope: %q", n+1, line)
	}
}
