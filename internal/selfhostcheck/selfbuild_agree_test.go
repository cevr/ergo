package selfhostcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// selfBuiltBuild holds the Ergo-written CLI's build and run to the Go
// route, with the direct backend as its only road (units
// SELFHOST-BUILD-REAL, SELFHOST-BUILD-ON-NB2): over the oracle's corpus,
// each program is written as a module and built by the self-built CLI.
// The lean nb2 command (compiler/cmd/ergo-nb2, the direct backend's own
// build) decides whether the program builds: one it refuses is refused by
// the CLI with that refusal's text, exit 1 and no output file; one it
// builds is built, and the CLI's executable gives the Go route's
// observation of the program (goObserve: an int entry's value, a string
// entry's stdout, a defect's first line, or a func main's exit and first
// line of stderr), and its "ergo run" gives that executable's stdout,
// stderr and status. Never the old road's binary: the Go route is the
// oracle. Each kind's outcome is route self's line in native_kinds.ratchet
// (a line only gets better), and selfLandingCheck holds the cutover to the
// old road's lines. The count that builds and agrees is at least
// selfBuiltFloor, which only rises, so a program that built cannot fall
// back to a refusal unseen. The programs the old road built (an
// executable in the corpus) and the direct backend refuses are logged by
// name: what a user of the self-built CLI lost when the old road went.
//
// Mutants: cmd-ergo-build-stub-banner, selfhost-test-runner-cmd-run-masks-child-exit, cmd-ergo-import-left-out.
func selfBuiltBuild(t *testing.T, ctx context.Context, cli, tmp, corpus, goBin string, entries []nativeEntry) {
	self := selfHostedCLI(t, ctx, cli)
	lean := filepath.Join(tmp, "ergo-nb2")
	if out, err := runCompiler(t, ctx, cli, "build", "-o", lean, "./cmd/ergo-nb2"); err != nil {
		t.Fatalf("ergo build ./cmd/ergo-nb2: %v\n%s", err, out)
	}
	env := []string{"PATH=/usr/bin:/bin", "ERGO_CACHE=" + filepath.Join(tmp, "self-cache")}
	entryNeedsRefused(t, ctx, cli, self, tmp, env)
	built, refused := 0, 0
	var lost []string
	// The modules sit below a folder that holds the repository's std, so
	// the self-built CLI and ergo-nb2 check a std import as they do in the
	// repository.
	if err := os.MkdirAll(filepath.Join(tmp, "self", "internal", "stage0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repoRoot(), "std"), filepath.Join(tmp, "self", "std")); err != nil {
		t.Fatal(err)
	}
	reasons := map[string][]string{}
	defer logReasons(t, reasons)
	ratchet := readNativeRatchet(t, entries, ratchetRoutes(t, "self"))
	// The landing check runs after the ratchet is judged (and, under
	// ERGO_WRITE_RATCHET, written), in both modes.
	defer selfLandingCheck(t, ratchet, entries)
	defer ratchet.judge(t)
	for _, e := range entries {
		mod := filepath.Join(tmp, "self", e.Name)
		writeSelfBuildModule(t, mod, corpus, e)
		leanOut := filepath.Join(mod, "lean.bin")
		_, lerr, lst, err := selfRun(ctx, lean, mod, env, "build", "-o", leanOut, ".")
		if err != nil {
			t.Fatalf("%s: ergo-nb2 build: %v", e.Name, err)
		}
		out := filepath.Join(mod, "out.bin")
		bout, berr, bst, err := selfRun(ctx, self, mod, env, "build", "-o", out, ".")
		if err != nil {
			t.Fatalf("%s: self-built build: %v", e.Name, err)
		}
		_, statErr := os.Stat(out)
		src := readText(t, filepath.Join(corpus, e.Name+".ergo"))
		key := "self " + e.Kind
		if lst != 0 {
			why, ok := strings.CutPrefix(strings.TrimSpace(lerr), "ergo-nb2 build: counted native: ")
			if lst != 1 || !ok {
				t.Fatalf("%s: ergo-nb2 build: status %d, stderr %q; want a build or the direct backend's refusal\nsource:\n%s", e.Name, lst, lerr, src)
			}
			refused++
			want := "ergo build: native route refused: " + why
			if bst != 1 || statErr == nil || strings.TrimSpace(berr) != want {
				t.Errorf("%s: self-built build: status %d, stderr %q, output written %v\nwant status 1, stderr %q, no file\nsource:\n%s", e.Name, bst, berr, statErr == nil, want, src)
				continue
			}
			first, _, _ := strings.Cut(why, "\n")
			t.Logf("row\t%s\t%s\trefused %s", e.Kind, e.Name, first)
			reasons[first] = append(reasons[first], e.Name)
			if _, err := os.Stat(filepath.Join(corpus, e.Name)); err == nil {
				lost = append(lost, e.Name)
			}
			ratchet.record(key, nativeRefused)
			if why := ratchet.allows(key, nativeRefused); why != "" {
				t.Errorf("%s: %s\nthe direct backend refused: %s", e.Name, why, first)
			}
			continue
		}
		if bst != 0 || statErr != nil {
			t.Errorf("%s: self-built build: status %d, stdout %q, stderr %q; the direct backend builds it\nsource:\n%s", e.Name, bst, bout, berr, src)
			continue
		}
		got, want := selfBuiltAgrees(t, ctx, self, mod, env, goBin, e, out, src)
		if got == want {
			built++
			t.Logf("row\t%s\t%s\tequal", e.Kind, e.Name)
			ratchet.record(key, nativeLowers)
			continue
		}
		t.Logf("row\t%s\t%s\tdisagrees: self %v, go route %v", e.Kind, e.Name, got, want)
		ratchet.record(key, nativeDisagrees)
		if why := ratchet.allows(key, nativeDisagrees); why != "" {
			t.Errorf("%s: %s\nself-built: %v\ngo route: %v\nsource:\n%s", e.Name, why, got, want, src)
		}
	}
	// The direct backend may build every program of the corpus; the
	// refusal is then held by entryNeedsRefused and the package's laws.
	if built == 0 {
		t.Fatalf("the corpus held no program the direct backend builds and agrees on (%d refused): the property saw nothing", refused)
	}
	t.Logf("self-built build: %d built and agreeing with the Go route, %d refused as the direct backend refuses them", built, refused)
	if len(lost) > 0 {
		t.Logf("built by the old road, refused by the direct backend: %d: %s", len(lost), strings.Join(lost, " "))
	}
	if built < selfBuiltFloor {
		t.Fatalf("self-built build: %d programs built and agree, below the floor of %d: a program that built stopped building", built, selfBuiltFloor)
	}
	if built > selfBuiltFloor {
		t.Logf("self-built build: %d programs build, above the floor of %d: raise selfBuiltFloor", built, selfBuiltFloor)
	}
}

// ratchetRoutes are the routes native_kinds.ratchet names, and extra: a
// ratchet judged over them keeps every other route's lines when it
// rewrites the file.
func ratchetRoutes(t *testing.T, extra string) []string {
	t.Helper()
	routes := []string{extra}
	b, err := os.ReadFile(nativeKindsPath)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if r, _, ok := strings.Cut(l, " "); ok && !strings.HasPrefix(l, "#") && !slices.Contains(routes, r) {
			routes = append(routes, r)
		}
	}
	return routes
}

// selfOracleOwed names each kind on which route self disagrees with the Go
// route because the Go route is wrong, by the unit that owes its fix. An
// entry holds only while the kind disagrees: one that agrees again is stale.
var selfOracleOwed = map[string]string{
	"float": "STAGE0-NEG-ZERO-FOLD",
}

// selfLandingCheck holds that route self never disagrees with the Go route
// on a kind the old road (route native) lowers and agrees on: the cutover
// to the direct backend never ships a wrong value the old road had right.
// A kind in selfOracleOwed is the exception while it disagrees. A kind
// self refuses where native lowers is allowed and logged: it is a program
// the self-built CLI no longer builds.
func selfLandingCheck(t *testing.T, r *nativeRatchet, entries []nativeEntry) {
	t.Helper()
	var kinds []string
	for _, e := range entries {
		if !slices.Contains(kinds, e.Kind) {
			kinds = append(kinds, e.Kind)
		}
	}
	for k, unit := range selfOracleOwed {
		if r.ran["self "+k] > 0 && r.seen["self "+k] != nativeDisagrees {
			t.Errorf("selfOracleOwed names kind %s (%s), and route self no longer disagrees on it: drop the entry", k, unit)
		}
	}
	for _, k := range kinds {
		native, ok := r.lines["native "+k]
		if !ok || native.state != nativeLowers || r.ran["self "+k] == 0 {
			continue
		}
		switch r.seen["self "+k] {
		case nativeDisagrees:
			if unit, owed := selfOracleOwed[k]; owed {
				t.Logf("self %s disagrees with the Go route, whose fault %s owes", k, unit)
				continue
			}
			t.Errorf("self %s disagrees with the Go route, and the old road (native %s) lowers and agrees: the cutover would ship a wrong value", k, k)
		case nativeRefused:
			t.Logf("self %s refuses some program, and the old road (native %s) lowers every one: a loss to the self-built CLI", k, k)
		}
	}
}

func dropStringEntryNewline(e nativeEntry, stdout string) string {
	if e.Result != "string" {
		return stdout
	}
	return strings.TrimSuffix(stdout, "\n")
}

const selfBuiltFloor = 466

// selfProgramMemory is the kernel memory bound (RLIMIT_DATA, proclimit)
// of each program the self-built CLI builds when this test runs it:
// proclimit's default, not the compliance check's 1 GiB, because a direct
// backend executable maps Main's 1 GiB stack (compiler/nativert
// ergo_stack.c, MAP_NORESERVE but writable, so RLIMIT_DATA counts it) and
// cannot start under a 1 GiB data bound; its size follows RLIMIT_AS only.
const selfProgramMemory = proclimit.DefaultLimit

// selfBuiltAgrees is the self-built executable out's observation of e and
// the Go route's, and holds the self-built "ergo run" of e's module to
// that executable's run.
func selfBuiltAgrees(t *testing.T, ctx context.Context, self, mod string, env []string, goBin string, e nativeEntry, out, src string) (got, want nativeObs) {
	t.Helper()
	want = goObserve(t, ctx, goBin, e)
	if want.Kind == "error" {
		t.Fatalf("%s: the Go route did not run the program: %v\nsource:\n%s", e.Name, want, src)
	}
	// The Go route's Main sees one argument (the program's name, which
	// os.Process.Args leaves out of its count), as an executable run
	// with none does.
	nout, nerr, nst, err := boundRun(ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	got = runObserve(e, dropStringEntryNewline(e, nout), nerr, nst)
	rout, rerr, rst, err := selfRun(ctx, self, mod, env, "run", ".")
	if err != nil {
		t.Fatalf("%s: self-built run: %v", e.Name, err)
	}
	if rout != nout || rerr != nerr || rst != runStatus(nst) {
		t.Errorf("%s: self-built run: status %d stdout %q stderr %q\nits build's executable: status %d stdout %q stderr %q", e.Name, rst, rout, rerr, nst, nout, nerr)
	}
	return got, want
}

// runObserve is the observation goObserve makes of a run that ended with
// stdout, stderr and status.
func runObserve(e nativeEntry, stdout, stderr string, status int) nativeObs {
	if o, ok := observeRun(e, stdout, stderr, status); ok {
		return o
	}
	switch {
	case status == 0 && e.Result == "string":
		return nativeObs{Kind: "value", Text: stdout}
	case status == 0 && strings.HasSuffix(stdout, "\n"):
		return nativeObs{Kind: "value", Text: strings.TrimSuffix(stdout, "\n")}
	}
	return nativeObs{Kind: "error", Text: fmt.Sprintf("status %d, stdout %q, stderr %q", status, stdout, stderr)}
}

// boundRun runs prog with args in its folder under selfProgramMemory: its
// stdout, stderr and status (128 plus the signal for a signal).
func boundRun(ctx context.Context, prog string, args ...string) (string, string, int, error) {
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = filepath.Dir(prog)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err := proclimit.Run(cmd, selfProgramMemory)
	status := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return stdout.String(), stderr.String(), -1, err
		}
		if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
			status = 128 + int(ws.Signal())
		} else {
			status = ee.ExitCode()
		}
	}
	return stdout.String(), stderr.String(), status, nil
}

// logReasons logs the refused programs by the direct backend's refusal,
// most first, with one program of each.
func logReasons(t *testing.T, reasons map[string][]string) {
	keys := make([]string, 0, len(reasons))
	for k := range reasons {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if d := len(reasons[b]) - len(reasons[a]); d != 0 {
			return d
		}
		return strings.Compare(a, b)
	})
	for _, k := range keys {
		t.Logf("refused: %d (e.g. %s): %s", len(reasons[k]), reasons[k][0], k)
	}
}

// runStatus is the status the self-built `ergo run` ends with when its
// program ends with status st: an Ergo program exits only with an os.Code
// (1..125 or 129..192) or 0, and the CLI's main ends with 1 for any other
// (cmd/ergo main.ergo, RunHost).
func runStatus(st int) int {
	if st == 0 || 1 <= st && st <= 125 || 129 <= st && st <= 192 {
		return st
	}
	return 1
}

// entryNeedsFixture is a func main that needs a capability the host does
// not provide (build-run-stub.md's S109 case): both checks admit it.
const entryNeedsFixture = "import io\n\nfunc main() needs io.Stdout {\n\tio.Stdout.Println(\"hello from ergo\")\n}\n"

// entryNeedsRefused holds that both routes refuse entryNeedsFixture and
// write no file: bin/ergo by the entry rule (S109, from the Go
// lowering), the self-built CLI by its first refusal. The texts are not
// compared until the checker carries the entry rule.
func entryNeedsRefused(t *testing.T, ctx context.Context, cli, self, tmp string, env []string) {
	t.Helper()
	mod := filepath.Join(tmp, "self", "entry-needs")
	if err := os.MkdirAll(mod, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"ergo.mod": "module prog\n", "prog.ergo": entryNeedsFixture} {
		if err := os.WriteFile(filepath.Join(mod, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []string{cli, self} {
		out := filepath.Join(mod, filepath.Base(c)+".bin")
		_, stderr, st, err := selfRun(ctx, c, mod, env, "build", "-o", out, ".")
		if err != nil {
			t.Fatalf("%s build: %v", c, err)
		}
		if _, statErr := os.Stat(out); st == 0 || statErr == nil || stderr == "" {
			t.Fatalf("%s build of a main that needs io.Stdout: status %d, stderr %q, output written %v; want a refusal and no file", c, st, stderr, statErr == nil)
		}
	}
}

// writeSelfModule writes e as the module prog in mod: its packages at the
// paths the corpus names (NAME.pkgs), or its one file at the root, each
// package's file named prog.ergo per native_routes.txt.
func writeSelfModule(t *testing.T, mod, corpus string, e nativeEntry) {
	t.Helper()
	writeProgModule(t, mod, corpus, e, false)
}

// writeSelfBuildModule writes e as the module prog in mod with each
// file named as writeGoRoutePackages names it (the root by the program,
// a package by its folder), so a defect's position reads the same on
// the self-built CLI and the Go route.
func writeSelfBuildModule(t *testing.T, mod, corpus string, e nativeEntry) {
	t.Helper()
	writeProgModule(t, mod, corpus, e, true)
}

func writeProgModule(t *testing.T, mod, corpus string, e nativeEntry, goNamed bool) {
	t.Helper()
	rootName := "prog.ergo"
	if goNamed {
		rootName = e.Name + ".ergo"
	}
	files := map[string]string{rootName: readText(t, filepath.Join(corpus, e.Name+".ergo"))}
	if listing, err := os.ReadFile(filepath.Join(corpus, e.Name+".pkgs")); err == nil {
		files = map[string]string{}
		for i, p := range strings.Fields(string(listing)) {
			rel := strings.TrimPrefix(strings.TrimPrefix(p, "prog"), "/")
			base := "prog"
			if goNamed {
				base = e.Name
				if rel != "" {
					base = filepath.Base(rel)
				}
			}
			files[filepath.Join(rel, base+".ergo")] = readText(t, filepath.Join(corpus, e.Name+".p"+strconv.Itoa(i)+".ergo"))
		}
	}
	files["ergo.mod"] = "module prog\n"
	for name, text := range files {
		path := filepath.Join(mod, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// selfRun runs the self-built CLI with args in dir under the kernel memory
// bound and returns its stdout, stderr and exit status.
func selfRun(ctx context.Context, self, dir string, env []string, args ...string) (string, string, int, error) {
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		return "", "", -1, err
	}
	cmd := exec.CommandContext(ctx, self, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = dir
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err = proclimit.Run(cmd, limit)
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return stdout.String(), stderr.String(), -1, err
		}
		return stdout.String(), stderr.String(), ee.ExitCode(), nil
	}
	return stdout.String(), stderr.String(), 0, nil
}
