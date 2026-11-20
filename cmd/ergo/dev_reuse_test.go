package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketchfront"
)

// reuseProgram is a module of four packages, a, c, b (imports a) and the
// root cmd/app (imports b and c, and a when mainA), written from a set of
// edit flags: a body edit, a signature edit (a new export), an added file,
// a type error, an import change and a body edit of another package.
type reuseProgram struct {
	plus, triple, extra, broken, mainA, cc bool
}

var reuseFlagNames = []string{"body of a.Double", "export a.Triple", "file a/extra.ergo", "a type error in a", "main imports a", "body of c.Name"}

func (p *reuseProgram) flip(i int) {
	f := []*bool{&p.plus, &p.triple, &p.extra, &p.broken, &p.mainA, &p.cc}
	*f[i] = !*f[i]
}

// files is the program's files by module-relative path; "" is a file the
// program does not have.
func (p reuseProgram) files() map[string]string {
	a := "func Double(n int) int {\n\tn * 2\n}\n"
	if p.plus {
		a = "func Double(n int) int {\n\tn + n\n}\n"
	}
	if p.triple {
		a += "\nfunc Triple(n int) int {\n\tn * 3\n}\n"
	}
	if p.broken {
		a += "\nfunc bad() int {\n\t\"x\"\n}\n"
	}
	c := "func Name() string {\n\t\"c\"\n}\n"
	if p.cc {
		c = "func Name() string {\n\t\"c\" + \"c\"\n}\n"
	}
	m := "import reuse/b\nimport reuse/c\n"
	use := "b.Quad(2)"
	if p.mainA {
		m += "import reuse/a\n"
		use = "a.Double(b.Quad(2))"
	}
	m += "\nfunc main() needs Console {\n\tConsole.Println(\"\\(" + use + ") \\(c.Name())\")\n}\n"
	extra := ""
	if p.extra {
		extra = "func Extra() int {\n\t1\n}\n"
	}
	return map[string]string{
		"ergo.mod":          "module reuse\n",
		"a/a.ergo":          a,
		"a/extra.ergo":      extra,
		"b/b.ergo":          "import reuse/a\n\nfunc Quad(n int) int {\n\ta.Double(a.Double(n))\n}\n\ntest QuadIsEight {\n\tassert Quad(2) == 8\n}\n",
		"c/c.ergo":          c,
		"cmd/app/main.ergo": m,
	}
}

// write makes dir hold exactly p's files.
func (p reuseProgram) write(t *testing.T, dir string) {
	t.Helper()
	for rel, text := range p.files() {
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if text == "" {
			if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			continue
		}
		smokeWrite(t, dir, rel, text)
	}
}

// inProcess is `ergo check ARGS` in this process with no daemon and no
// held checks: what it prints on stdout, its exit status and its stderr
// line, the answer a daemon's must equal.
func inProcess(t *testing.T, args ...string) devAnswer {
	t.Helper()
	opts, err := parseFileOptions("check", args)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err = checkPackageTo(&out, opts, nil)
	return devAnswer{Served: true, Stdout: out.Bytes(), Exit: exitCode(err), Stderr: stderrLine(err)}
}

// heldDaemon is an ergo dev daemon of this process, answered in process
// (daemon.answer) with no socket, in the working directory root.
func heldDaemon(t *testing.T, root string) (*daemon, devRequest) {
	t.Chdir(root)
	d := &daemon{release: "test", env: devEnvironment(os.Environ()), checks: sketchfront.NewCheckCache()}
	return d, devRequest{Release: "test", Dir: root, Env: os.Environ()}
}

// TestDevAnswersAsTheCheckInProcess (GRAPH-PERF GP-DEV-REUSE): over seeded
// edit sequences of reuseProgram, the daemon's answer to a check with no
// warm answer, through the checks it holds, equals the check from scratch
// in process: the same stdout, exit status and stderr line, for a program
// that checks and one that does not. Each clean check checks or reuses
// every package, and after a body edit of a alone it checks a only. An edit
// of std is another binary, so another release, which the daemon does not
// serve (TestDevAnswersAWarmCheck). ERGO_SEED=<n> replays one seed.
//
// Mutants (cmd/ergo ledger): the daemon checks with no held checks
// (dev-checks-fresh); the answer keeps the exit but drops the stderr line
// (dev-answer-drops-stderr).
func TestDevAnswersAsTheCheckInProcess(t *testing.T) {
	// No warm answer: every request is checked.
	t.Setenv(sketchfront.WarmVariable, "full")
	seeds := []uint64{1, 2, 3, 4, 5, 6}
	if testing.Short() {
		seeds = seeds[:2]
	}
	if s := os.Getenv("ERGO_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = []uint64{n}
	}
	reusedTotal := int64(0)
	for _, seed := range seeds {
		r := rand.New(rand.NewPCG(seed, 0x9de7))
		root := physicalTempDir(t)
		var p reuseProgram
		p.write(t, root)
		d, req := heldDaemon(t, root)
		req.Args = []string{"check", "./cmd/app"}
		var edits []string
		lastClean := false
		for step := range 7 {
			bodyOnly := false
			if step > 0 {
				e := r.IntN(len(reuseFlagNames))
				p.flip(e)
				p.write(t, root)
				edits = append(edits, reuseFlagNames[e])
				bodyOnly = e == 0
			}
			fail := func(format string, args ...any) {
				t.Helper()
				t.Fatalf("seed %d after %v: %s\nReplay: ERGO_SEED=%d go test -run '^TestDevAnswersAsTheCheckInProcess$' ./cmd/ergo", seed, edits, fmt.Sprintf(format, args...), seed)
			}
			got := d.answer(req)
			want := inProcess(t, "./cmd/app")
			if !got.Served || string(got.Stdout) != string(want.Stdout) || got.Exit != want.Exit || got.Stderr != want.Stderr {
				fail("the daemon answered served %v exit %d stderr %q\n%s\nthe check in process exit %d stderr %q\n%s", got.Served, got.Exit, got.Stderr, got.Stdout, want.Exit, want.Stderr, want.Stdout)
			}
			clean := !p.broken
			if clean != (want.Exit == 0) {
				fail("exit %d with the type error %v", want.Exit, p.broken)
			}
			checked, reused := got.Work["packages_checked"], got.Work["packages_reused"]
			if clean && checked+reused != 4 {
				fail("checked %d and reused %d of 4 packages", checked, reused)
			}
			if clean && lastClean && bodyOnly && (checked != 1 || reused != 3) {
				fail("a body edit of a checked %d packages and reused %d; want 1 and 3", checked, reused)
			}
			reusedTotal += reused
			lastClean = clean
		}
	}
	if reusedTotal == 0 {
		t.Error("no answer took a package from the held checks")
	}
}

// TestDevBodyEditChecksOnePackageOfPipeline (GRAPH-PERF §4.4, GP-DEV-REUSE's
// acceptance): after a body edit in run, the lowest package of
// examples/pipeline, the daemon's check of cmd/pipeline-server checks run
// alone and takes the other packages from its held checks, and prints what
// the check from scratch prints. Mutant: the held checks are left out
// (dev-checks-fresh), so the check is all ten packages again.
func TestDevBodyEditChecksOnePackageOfPipeline(t *testing.T) {
	t.Setenv(sketchfront.WarmVariable, "full")
	workspace := smokeWorkspace(t, "examples/pipeline", "modules/domain", "modules/infra", "modules/infra-local", "modules/mcp")
	root := filepath.Join(workspace, "examples", "pipeline")
	d, req := heldDaemon(t, root)
	req.Args = []string{"check", "./cmd/pipeline-server"}
	first := d.answer(req)
	if !first.Served || first.Exit != 0 || first.Work["packages_checked"] < 2 {
		t.Fatalf("the first check: served %v exit %d stderr %q, work %v", first.Served, first.Exit, first.Stderr, first.Work)
	}
	path := filepath.Join(root, "run", "run.ergo")
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	edited := strings.Replace(string(text), "\t\t\"submit\"\n", "\t\t\"sub\" + \"mit\"\n", 1)
	if edited == string(text) {
		t.Fatal("run.ergo no longer has the body this test edits")
	}
	if err := os.WriteFile(path, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	got := d.answer(req)
	want := inProcess(t, "./cmd/pipeline-server")
	if got.Exit != 0 || string(got.Stdout) != string(want.Stdout) || got.Stderr != want.Stderr {
		t.Fatalf("after the edit the daemon answered exit %d stderr %q\n%s\nthe check in process exit %d\n%s", got.Exit, got.Stderr, got.Stdout, want.Exit, want.Stdout)
	}
	if checked, reused := got.Work["packages_checked"], got.Work["packages_reused"]; checked != 1 || reused != first.Work["packages_checked"]-1 {
		t.Fatalf("a body edit of run checked %d packages and reused %d; want 1 and %d", checked, reused, first.Work["packages_checked"]-1)
	}
}
