package lower

import (
	"bytes"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"

	"ergo.local/prototype/internal/proclimit"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/testwait"
)

// The test harness: check a source with the real checker, lower it, and
// build many lowered programs as packages of one Go module, so one go
// command compiles, vets and links them all.

// testSourcePath is the admitted path the tests' //line directives name.
const testSourcePath = "/ergo-test/main.ergo"

// lowered is one source's outcome.
type lowered struct {
	name     string
	src      string
	file     *syntax.File
	pkg      *check.Package
	diags    []check.Diagnostic
	files    []File
	refused  []Refusal
	err      error // a lowering error other than a refusal
	panicked any
	// extra are Go files the program's module holds beside it (a Go
	// package an import go reads), each path relative to the module root.
	extra []File
}

// lowerSource parses, checks and lowers src. Without entry, a program with
// no runnable main still lowers, with an empty Go main, so every
// declaration of a library-shaped fixture is lowered and compiled.
func lowerSource(name, src string, entry bool) *lowered {
	return lowerSourceWith(name, src, entry, nil)
}

// lowerSourceWith is lowerSource checked with imp, an importer that may
// give Go bindings of the module's own Go packages (check.GoImporter).
func lowerSourceWith(name, src string, entry bool, imp check.Importer) *lowered {
	out := &lowered{name: name, src: src}
	if entry {
		probeLog("lower", probeSum([]byte(src)))
	} else {
		probeLog("lower-lib", probeSum([]byte(src)))
	}
	file, err := syntax.Parse(src)
	if err != nil {
		out.err = err
		return out
	}
	out.file = file
	out.pkg, out.diags = check.Check("main", []*syntax.File{file}, imp)
	if len(out.diags) > 0 {
		return out
	}
	func() {
		defer func() { out.panicked = recover() }()
		u := Unit{Package: out.pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}}
		code, err := lowerPackage(u, !entry)
		var refused *Refused
		switch {
		case errors.As(err, &refused):
			out.refused = refused.Refusals
		case err != nil:
			out.err = err
		default:
			out.files = []File{{Path: "go.mod", Data: []byte(goMod)}, {Path: "main.go", Data: code}}
		}
	}()
	return out
}

// mainGo is the lowered main.go.
func (o *lowered) mainGo() string {
	for _, f := range o.files {
		if f.Path == "main.go" {
			return string(f.Data)
		}
	}
	return ""
}

// needsBuild marks a test that starts a go command or a built program: the
// fast tier (-short) skips it, and the full tier runs it (test-speed plan
// T3; docs/decisions.md, Q1 of 2026-11-08). Call it first in the test.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
}

// defaultLoweringOnly marks a test of the rewrite engine itself (its
// work, or the fast form it writes): a build with
// -X …/lower.rewriteLowering=reference turns the engine off, so the test
// has nothing to observe there and is skipped.
func defaultLoweringOnly(t testing.TB) {
	t.Helper()
	if rewriteLowering == "reference" {
		t.Skip("default lowering only: it observes the rewrite engine, which rewriteLowering=reference turns off")
	}
}

// fastTierGuard fails a test that reaches a helper that builds or runs Go
// under -short: such a test lacks needsBuild, and would build in the fast
// tier by accident. buildAll (with a link), runProgram and ergoCLI call it.
// typecheckGo is in process; its one go list -export per test process is
// not a build of a program.
func fastTierGuard(t testing.TB, what string) {
	t.Helper()
	if testing.Short() {
		t.Fatalf("%s under -short: call needsBuild(t) first in the test (the fast tier runs no Go program)", what)
	}
}

// buildAll writes each program as package p/NAME of one module, links them
// all into one dispatcher binary (buildDispatch; the reference path
// buildSeparate vets and links one binary each), and returns each
// program's executable. A program that does not compile fails the test
// with its Go diagnostics and its source. Without link, the question is only whether
// the Go type-checks: typecheckGo answers it in process, and
// TestCorpusCompilesWithGc keeps gc's answer in the full tier.
func buildAll(t *testing.T, programs []*lowered, link bool) map[string]string {
	t.Helper()
	if !link {
		typecheckGo(t, programs)
		return nil
	}
	fastTierGuard(t, "buildAll links Go programs")
	return linkPrograms(t, programs)
}

// linkPrograms is buildAll's link: the dispatcher, or the path the test
// variables select. The program tables (table_test.go) link through it too.
func linkPrograms(t testing.TB, programs []*lowered) map[string]string {
	t.Helper()
	if len(programs) == 0 {
		return nil
	}
	if err := unparsedGo(programs); err != nil {
		t.Error(err)
		return nil
	}
	switch {
	case separateBinaries:
		return buildSeparate(t, programs)
	case dispatchCheck != "":
		return buildTwins(t, programs)
	}
	return buildDispatch(t, programs)
}

// goModuleDir is a temporary module that holds the runtime and the given
// files, with the go command that builds in it.
type goModuleDir struct {
	t     testing.TB
	root  string
	byPkg map[string]*lowered
}

func newGoModuleDir(t testing.TB) *goModuleDir {
	t.Helper()
	m := &goModuleDir{t: t, root: t.TempDir(), byPkg: map[string]*lowered{}}
	m.write("go.mod", []byte(goMod))
	for _, f := range Runtime() {
		m.write(f.Path, f.Data)
	}
	return m
}

func (m *goModuleDir) write(rel string, data []byte) {
	m.t.Helper()
	p := filepath.Join(m.root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		m.t.Fatal(err)
	}
	if err := os.WriteFile(p, data, 0o644); err != nil {
		m.t.Fatal(err)
	}
}

// program writes p as package p/NAME with the Go source src.
func (m *goModuleDir) program(p *lowered, src string) {
	m.t.Helper()
	m.write("p/"+p.name+"/main.go", []byte(src))
	for _, f := range p.extra {
		m.write(f.Path, f.Data)
	}
	m.byPkg[p.name] = p
}

// goCommand runs go with args in the module. -trimpath (in args) keeps the
// module's temporary directory out of the compiled runtime packages, so
// each module reuses the build cache's runtime instead of compiling it
// again (gate-fast plan section 4). It builds Go because it is buildAll's
// one go command: a test that runs a program needs a real binary.
func (m *goModuleDir) goCommand(args ...string) (string, bool) {
	cmd := exec.Command("go", args...)
	cmd.Dir = m.root
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err == nil
}

// report fails the test with a go command's output, naming the programs it
// names and showing the first three's source and Go.
func (m *goModuleDir) report(what, output string) {
	m.t.Helper()
	pkgs := map[string]bool{}
	for _, x := range regexp.MustCompile(`(?m)^# ergo\.local/program/p/(\S+)`).FindAllStringSubmatch(output, -1) {
		pkgs[x[1]] = true
	}
	for _, x := range regexp.MustCompile(`(?m)p/([^/\s]+)/main\.go`).FindAllStringSubmatch(output, -1) {
		pkgs[x[1]] = true
	}
	var names []string
	for n := range pkgs {
		names = append(names, n)
	}
	sort.Strings(names)
	m.t.Errorf("go %s failed for %v:\n%s", what, names, firstLines(output, 60))
	for i, n := range names {
		if p := m.byPkg[n]; p != nil && i < 3 {
			m.t.Logf("source of %s:\n%s\nGo:\n%s", n, p.src, p.mainGo())
		}
	}
}

// vetArgs is go vet's command line for lowered programs: Ergo has no
// unreachable-code rule, so a checked program may keep statements after a
// total match whose every arm returns; the vet check "unreachable" reports
// that source, not the lowering (state.md follow-up).
var vetArgs = []string{"vet", "-trimpath", "-unreachable=false", "./p/..."}

// buildDispatch links programs into one dispatcher binary (dispatch_test.go)
// and returns, for each program, bin/NAME: a symbolic link that starts the
// dispatcher as that program. It does not vet: TestCorpusCompilesWithGc
// vets the corpus once.
func buildDispatch(t testing.TB, programs []*lowered) map[string]string {
	t.Helper()
	m := newGoModuleDir(t)
	names := make([]string, 0, len(programs))
	for _, p := range programs {
		src, err := asDispatchPackage(p.mainGo())
		if err != nil {
			t.Errorf("%s: the dispatcher cannot hold this program (a test harness defect): %v\nGo:\n%s", p.name, err, p.mainGo())
			return nil
		}
		m.program(p, src)
		names = append(names, p.name)
	}
	m.write("cmd/dispatch/main.go", []byte(dispatcherMain(names)))
	dispatcher := dispatchRoot(m.root)
	if coverGo != "" {
		if !coverDispatch(m, dispatcher) {
			return nil
		}
	} else if out, ok := m.goCommand("build", "-trimpath", "-o", dispatcher, "./cmd/dispatch"); !ok {
		m.report("build", out)
		return nil
	}
	bin := filepath.Join(m.root, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	exes := map[string]string{}
	for _, p := range programs {
		exe := filepath.Join(bin, p.name)
		symlinkProgram(t, dispatcher, exe)
		exes[p.name] = exe
		probeBuilt(exe, p.mainGo())
	}
	return exes
}

// buildSeparate is the reference path (ERGO_TEST_SEPARATE_BINARIES=1): go
// vet, then one binary per program.
func buildSeparate(t testing.TB, programs []*lowered) map[string]string {
	t.Helper()
	m := newGoModuleDir(t)
	for _, p := range programs {
		m.program(p, p.mainGo())
	}
	if out, ok := m.goCommand(vetArgs...); !ok {
		m.report("vet", out)
		return nil
	}
	bin := filepath.Join(m.root, "bin")
	if out, ok := m.goCommand("build", "-trimpath", "-o", bin+string(filepath.Separator), "./p/..."); !ok {
		m.report("build", out)
		return nil
	}
	exes := map[string]string{}
	for _, p := range programs {
		exe := filepath.Join(bin, p.name)
		if _, err := os.Stat(exe + ".exe"); err == nil {
			exe += ".exe"
		}
		exes[p.name] = exe
		probeBuilt(exe, p.mainGo())
	}
	return exes
}

// unparsedGo is the parse guard of buildAll (lower-gaps, batch 11): the
// first program whose main.go go/parser does not parse, named with its
// Ergo source and its Go, so an unparsable emit is a lowering failure of
// one named program, not a build error of the whole module.
func unparsedGo(programs []*lowered) error {
	for _, p := range programs {
		if _, err := parser.ParseFile(token.NewFileSet(), p.name+"/main.go", p.mainGo(), parser.SkipObjectResolution); err != nil {
			return fmt.Errorf("%s: the emitted Go does not parse (a compiler defect): %v\nsource:\n%s\nGo:\n%s", p.name, err, p.src, p.mainGo())
		}
	}
	return nil
}

// runExe runs a built program and returns its stdout, stderr and exit
// code.
func runExe(t *testing.T, exe string) (string, string, int) {
	t.Helper()
	probeRan(exe)
	cmd := exec.Command(exe)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := runProgram(t, cmd)
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), code
}

// runProgram runs a built program as cmd.Run does, under the test kit's
// memory limit (ERGO_PROGRAM_MEMORY, 2 GiB by default) and the highest
// oom_score_adj (internal/proclimit; docs/tooling.md, "Test memory"). A
// program the limit stopped fails the test with the program and the limit.
// Every helper that runs a built program goes through it.
func runProgram(t testing.TB, cmd *exec.Cmd) error {
	t.Helper()
	err := runBounded(t, cmd)
	var limited *proclimit.LimitError
	if errors.As(err, &limited) {
		t.Fatal(limited)
	}
	return err
}

// runBounded is runProgram that returns the *proclimit.LimitError of a
// program the limit stopped.
func runBounded(t testing.TB, cmd *exec.Cmd) error {
	t.Helper()
	fastTierGuard(t, "running the program "+cmd.Path)
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if dispatchCheck != "" {
		return runTwins(cmd, limit)
	}
	return runWatched(t, cmd, limit)
}

// runWatched is proclimit.Run with a watchdog at the test's deadline
// (testwait.End): a program still running then is killed with its process
// group, and the test fails naming it, before go test's -timeout stops the
// binary. A program that outlives the binary (a -timeout, a kill) ends by
// its parent-death signal on Linux (proclimit, dieWithStarter). Darwin has
// none (no prctl PR_SET_PDEATHSIG): there the watchdog ends a program that
// hangs while the binary lives, and one whose binary is killed outright
// runs on (a gap: the macOS check runs these tests on a dev machine, not
// the shared host).
func runWatched(t testing.TB, cmd *exec.Cmd, limit uint64) error {
	t.Helper()
	group := cmd.SysProcAttr == nil
	if group {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	}
	watch := proclimit.Watch(cmd)
	if err := proclimit.Start(cmd, limit); err != nil {
		return err
	}
	pid := cmd.Process.Pid
	var hung atomic.Bool
	stop := func() bool { return true }
	if d, ok := t.(testwait.T); ok {
		stop = testwait.AfterFunc(d, func() {
			hung.Store(true)
			if group {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			} else {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		})
	}
	err := cmd.Wait()
	stop()
	if hung.Load() {
		t.Errorf("program %s %q still ran at the test's deadline: killed it and its process group", cmd.Path, cmd.Args[1:])
	}
	return proclimit.Check(cmd.Path, limit, err, watch.Stderr())
}

func firstLines(s string, n int) string {
	lines := strings.SplitN(s, "\n", n+1)
	if len(lines) > n {
		lines = append(lines[:n], fmt.Sprintf("… (%d more bytes)", len(s)-len(strings.Join(lines[:n], "\n"))))
	}
	return strings.Join(lines, "\n")
}

// mustLower lowers a source that must lower, with its entry.
func mustLower(t *testing.T, name, src string) *lowered {
	t.Helper()
	o := lowerSource(name, src, true)
	switch {
	case o.err != nil:
		t.Fatalf("%s: %v\n%s", name, o.err, src)
	case len(o.diags) > 0:
		t.Fatalf("%s: checker diagnostics %v\n%s", name, o.diags, src)
	case o.panicked != nil:
		t.Fatalf("%s: lowering panicked: %v\n%s", name, o.panicked, src)
	case len(o.refused) > 0:
		t.Fatalf("%s: refused %+v\n%s", name, o.refused, src)
	}
	return o
}

// sameReport reports two programs' standard error as the same defect. On the
// targets in boundsValueMisreported, the bracketed value of a bounds panic is
// left out of the comparison. There Go (go1.27.4 and master) reports a wrong
// value when the value is a constant outside 0..31 and the length is in a
// register. cmd/compile's LoweredPanicBoundsCR moves the constant into a
// register but does not set xIsReg, so the runtime prints that register's
// number, [0] where amd64 prints [-3]: golang/go#83150
// (https://github.com/golang/go/issues/83150). One lowering folds
// the index into a constant and the other does not, so only that value
// differs, and with it the length clause: Go prints " with length N" (or
// capacity) after a nonnegative value only, so the misreported [0] has it
// and the true [-3] does not (verify r4 M2, darwin/arm64 seed 4). The
// panic's kind, its source line and the exit code still have to agree.
func sameReport(a, b string) bool { return sameReportOn(runtime.GOARCH, a, b) }

// sameReportOn is sameReport on the target arch.
func sameReportOn(arch, a, b string) bool {
	if !boundsValueMisreported[arch] {
		return a == b
	}
	return boundsValue.ReplaceAllString(a, "out of range [?]") == boundsValue.ReplaceAllString(b, "out of range [?]")
}

// boundsValueMisreported is the set of targets whose LoweredPanicBoundsCR
// omits xIsReg.
var boundsValueMisreported = map[string]bool{"arm64": true, "ppc64": true, "ppc64le": true, "riscv64": true, "s390x": true}

// boundsValue is the value part of a bounds panic's message: the bracketed
// value and the length or capacity clause Go adds after a nonnegative one
// ("index out of range [0] with length 8", "index out of range [-3]",
// "slice bounds out of range [:5] with capacity 3", "[2:1]").
var boundsValue = regexp.MustCompile(`out of range \[[^\]]*\]( with (length|capacity) \d+)?`)

// TestSameReportOnMisreportedBounds: the smallest repro of verify r4's M2,
// TestLoopIdiomsAgree seed 4 on darwin/arm64, whose two programs printed
// these lines for one defect. Mutant same-report-keeps-length (the length
// clause left in the comparison).
func TestSameReportOnMisreportedBounds(t *testing.T) {
	idioms := "panic: runtime error: index out of range [-3]\n\ngoroutine 1 [running]:\nmain.main()\n\t/ergo-test/main.ergo:138\n"
	reference := "panic: runtime error: index out of range [0] with length 8\n\ngoroutine 1 [running]:\nmain.main()\n\t/ergo-test/main.ergo:138\n"
	if !sameReportOn("arm64", idioms, reference) {
		t.Errorf("arm64: one bounds defect, reported with and without a length clause, is not the same report")
	}
	if sameReportOn("amd64", idioms, reference) {
		t.Errorf("amd64 reports the value right: the two reports differ there")
	}
	if sameReportOn("arm64", idioms, strings.Replace(reference, "main.ergo:138", "main.ergo:139", 1)) {
		t.Errorf("arm64: reports from two lines are the same report")
	}
}
