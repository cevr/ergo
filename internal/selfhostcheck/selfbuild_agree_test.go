package selfhostcheck

import (
	"bytes"
	"context"
	"errors"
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

// selfBuiltBuild holds the Ergo-written CLI's build and run to the native
// route (unit SELFHOST-BUILD-REAL): over the oracle's corpus, each program
// is written as a module and built by the self-built CLI. A program the
// source route builds (an executable in the corpus) builds, and the
// CLI's executable, and its run, give the corpus executable's stdout,
// stderr and exit status; a program the route refused (NAME.refused) is
// refused with that refusal's text, exit 1 and no output file. A program
// only the Go-written IR route built (headKinds: it imports std) builds
// and agrees with the corpus executable the same way, or is refused by
// name and writes no file: the self-built build never reports a program
// it did not build. A frontier kind (frontierKinds) is held the same way:
// the CLI checks it with the prelude, so it may meet another refusal than
// the corpus tool's. The count that builds and agrees is at least
// selfBuiltFloor, which only rises, so a program that built cannot fall
// back to a refusal unseen.
//
// Mutants: cmd-ergo-build-stub-banner, selfhost-test-runner-cmd-run-masks-child-exit, cmd-ergo-import-left-out.
func selfBuiltBuild(t *testing.T, ctx context.Context, cli, tmp, corpus string, entries []nativeEntry) {
	self := selfHostedCLI(t, ctx, cli)
	env := []string{"PATH=/usr/bin:/bin", "ERGO_CACHE=" + filepath.Join(tmp, "self-cache")}
	entryNeedsRefused(t, ctx, cli, self, tmp, env)
	built, refused, irOnly, irBuilt := 0, 0, 0, 0
	// The modules sit below a folder that holds the repository's std, so
	// the self-built CLI checks a std import as it does in the repository
	// and an IR-route-only program meets the route's own first refusal.
	if err := os.MkdirAll(filepath.Join(tmp, "self", "internal", "stage0"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repoRoot(), "std"), filepath.Join(tmp, "self", "std")); err != nil {
		t.Fatal(err)
	}
	irReasons := map[string][]string{}
	defer logReasons(t, irReasons)
	for _, e := range entries {
		mod := filepath.Join(tmp, "self", e.Name)
		writeSelfModule(t, mod, corpus, e)
		out := filepath.Join(mod, "out.bin")
		bout, berr, bst, err := selfRun(ctx, self, mod, env, "build", "-o", out, ".")
		if err != nil {
			t.Fatalf("%s: self-built build: %v", e.Name, err)
		}
		_, statErr := os.Stat(out)
		if slices.Contains(headKinds, e.Kind) || slices.Contains(frontierKinds, e.Kind) {
			if bst == 0 && statErr == nil {
				irBuilt++
				selfBuiltAgrees(t, ctx, self, mod, env, corpus, e, out)
				continue
			}
			irOnly++
			if bst != 1 || statErr == nil || berr == "" {
				t.Fatalf("%s (only the IR route built it): self-built build: status %d, stdout %q, stderr %q, output written %v; want a build or a refusal and no file", e.Name, bst, bout, berr, statErr == nil)
			}
			reason := strings.TrimSpace(strings.SplitN(berr, "\n", 2)[0])
			if irReasons[reason] == nil {
				irReasons[reason] = []string{}
			}
			irReasons[reason] = append(irReasons[reason], e.Name)
			continue
		}
		if why, err := os.ReadFile(filepath.Join(corpus, e.Name+".refused")); err == nil {
			refused++
			want := "ergo build: native route refused: " + string(why)
			if bst != 1 || statErr == nil || strings.TrimSpace(berr) != want {
				t.Fatalf("%s: self-built build: status %d, stderr %q, output written %v\nwant status 1, stderr %q, no file\nsource:\n%s", e.Name, bst, berr, statErr == nil, want, readText(t, filepath.Join(corpus, e.Name+".ergo")))
			}
			continue
		}
		built++
		if bst != 0 || statErr != nil {
			t.Fatalf("%s: self-built build: status %d, stdout %q, stderr %q; the native route builds it\nsource:\n%s", e.Name, bst, bout, berr, readText(t, filepath.Join(corpus, e.Name+".ergo")))
		}
		selfBuiltAgrees(t, ctx, self, mod, env, corpus, e, out)
	}
	if built == 0 || refused+irOnly == 0 {
		t.Fatalf("the corpus held %d built, %d refused and %d IR-route programs: the property saw no built or no refused program", built, refused, irOnly)
	}
	t.Logf("self-built build: %d built and agreeing (%d of them IR-route programs), %d refused as the source route refuses them, %d refused (IR route only)", built+irBuilt, irBuilt, refused, irOnly)
	if built+irBuilt < selfBuiltFloor {
		t.Fatalf("self-built build: %d programs built and agree, below the floor of %d: a program that built stopped building", built+irBuilt, selfBuiltFloor)
	}
	if built+irBuilt > selfBuiltFloor {
		t.Logf("self-built build: %d programs build, above the floor of %d: raise selfBuiltFloor", built+irBuilt, selfBuiltFloor)
	}
}

const selfBuiltFloor = 145

func selfBuiltAgrees(t *testing.T, ctx context.Context, self, mod string, env []string, corpus string, e nativeEntry, out string) {
	t.Helper()
	nout, nerr, nst, err := boundedRun(t, ctx, filepath.Join(corpus, e.Name))
	if err != nil {
		t.Fatal(err)
	}
	sout, serr, sst, err := boundedRun(t, ctx, out)
	if err != nil {
		t.Fatal(err)
	}
	if sout != nout || serr != nerr || sst != nst {
		t.Fatalf("%s: self-built: status %d stdout %q stderr %q\nnative route: status %d stdout %q stderr %q\nsource:\n%s", e.Name, sst, sout, serr, nst, nout, nerr, readText(t, filepath.Join(corpus, e.Name+".ergo")))
	}
	rout, rerr, rst, err := selfRun(ctx, self, mod, env, "run", ".")
	if err != nil {
		t.Fatalf("%s: self-built run: %v", e.Name, err)
	}
	if rout != nout || rerr != nerr || rst != runStatus(nst) {
		t.Fatalf("%s: self-built run: status %d stdout %q stderr %q\nnative route: status %d stdout %q stderr %q", e.Name, rst, rout, rerr, nst, nout, nerr)
	}
}

// logReasons logs the IR-route-only programs by the self-built build's
// first refusal line, most first, with one program of each.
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
		t.Logf("IR-route-only refused: %d (e.g. %s): %s", len(reasons[k]), reasons[k][0], k)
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
// paths the corpus names (NAME.pkgs), or its one file at the root.
func writeSelfModule(t *testing.T, mod, corpus string, e nativeEntry) {
	t.Helper()
	files := map[string]string{"prog.ergo": readText(t, filepath.Join(corpus, e.Name+".ergo"))}
	if listing, err := os.ReadFile(filepath.Join(corpus, e.Name+".pkgs")); err == nil {
		files = map[string]string{}
		for i, p := range strings.Fields(string(listing)) {
			rel := strings.TrimPrefix(strings.TrimPrefix(p, "prog"), "/")
			files[filepath.Join(rel, "prog.ergo")] = readText(t, filepath.Join(corpus, e.Name+".p"+strconv.Itoa(i)+".ergo"))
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
