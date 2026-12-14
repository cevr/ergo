package kernelprobe_test

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
	"github.com/cevr/ergo/internal/testwait"
)

// TestAtlasHostsItsWorker runs two Luau cells through Atlas's own host:
// atlas kernel-cell starts the real worker (atlas-kernel) as its child,
// binds the hosted kernel port over the worker process, and runs the cells
// in one session, so the second reads the global the first set. It builds
// Go because the worker is a cgo Luau VM in another process and Atlas is a
// binary that starts it; no in-process check reaches that boundary (the
// host's laws run on the in-process link, kernel/host). Each program runs
// under the memory bound runBounded computes, and a watchdog at the test's
// deadline kills a hung atlas and names the hang.
func TestAtlasHostsItsWorker(t *testing.T) {
	needsBuild(t)
	out := runKernelCell(t, t.TempDir(), "x = 41", "return x + 1")
	if want := "cell c2: completed 42"; !strings.Contains(out+"\n", want+"\n") {
		t.Fatalf("atlas kernel-cell printed no line %q:\n%s", want, out)
	}
}

// TestAtlasCellCallsATool runs a Luau cell that calls Atlas's read tool
// through Atlas's own host: the real worker sends the call out of its
// process, the host asks the call host atlas kernel-cell binds (Atlas's
// tools, on the working directory), and the cell returns the tool's
// answer. It builds Go because the call crosses the worker's process
// boundary from a cgo Luau VM to a binary's tools; the host's laws
// (kernel/host) answer calls on the in-process link and a scripted call
// host, so no Ergo test reaches the Luau call surface or the binding. It
// catches a call host that passes the call's arguments as text, not JSON.
func TestAtlasCellCallsATool(t *testing.T) {
	needsBuild(t)
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "note.txt"), []byte("hello from atlas"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := runKernelCell(t, home, `return tools.read({path = "note.txt"})`)
	if want := `cell c1: completed "1: hello from atlas"`; !strings.Contains(out+"\n", want+"\n") {
		t.Fatalf("atlas kernel-cell printed no line %q:\n%s", want, out)
	}
}

// runKernelCell runs atlas kernel-cell over the built worker in home with
// codes as its cells, under the bound runBounded computes and a watchdog
// at the test's deadline, and gives what it printed; a run that fails or
// hangs fails the test with its output.
func runKernelCell(t *testing.T, home string, codes ...string) string {
	t.Helper()
	worker := builtWorker(t)
	atlas := builtAtlas(t)
	cmd := exec.Command(atlas, append([]string{"kernel-cell", "--worker", worker}, codes...)...)
	cmd.Dir = home
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_STATE_HOME=") || strings.HasPrefix(kv, "GOGC=") || strings.HasPrefix(kv, "GOMEMLIMIT=") {
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	cmd.Env = append(cmd.Env, "HOME="+home, "XDG_STATE_HOME="+filepath.Join(home, "state"))
	var out, errs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errs
	limit, err := boundOf(proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Start(cmd, limit); err != nil {
		t.Fatalf("atlas: %v", err)
	}
	var hung atomic.Bool
	stop := testwait.AfterFunc(t, func() {
		hung.Store(true)
		_ = cmd.Process.Kill()
	})
	err = cmd.Wait()
	stop()
	if hung.Load() {
		t.Fatalf("hung: atlas kernel-cell did not end by the test's deadline (killed); it printed:\n%s\nstderr:\n%s", out.String(), errs.String())
	}
	if err != nil {
		t.Fatalf("atlas kernel-cell: %v\nstdout:\n%s\nstderr:\n%s", err, out.String(), errs.String())
	}
	return out.String()
}

// builtAtlas is examples/atlas/cmd/atlas built by this checkout's ergo
// (bin/ergo, else built here) into the test's directory, under the bound of
// a build.
func builtAtlas(t *testing.T) string {
	t.Helper()
	bin, err := buildAtlas(t.TempDir())
	if err != nil {
		t.Fatalf("atlas does not build: %v", err)
	}
	return bin
}

// buildAtlas builds atlas (and ergo when bin/ergo is missing) into dir; it
// builds Go because the test runs atlas as the parent of a real worker
// process.
func buildAtlas(dir string) (string, error) {
	wd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	root := filepath.Join(wd, "..", "..", "..")
	ergo := filepath.Join(root, "bin", "ergo")
	if _, err := os.Stat(ergo); err != nil {
		ergo = filepath.Join(dir, "ergo")
		var log bytes.Buffer
		cmd := exec.Command("go", "build", "-trimpath", "-buildvcs=false", "-o", ergo, "./cmd/ergo")
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
		cmd.Stdout, cmd.Stderr = &log, &log
		if err := runBounded(cmd, buildLimit); err != nil {
			return "", fmt.Errorf("go build ./cmd/ergo: %v\n%s", err, tail(log.String()))
		}
	}
	bin := filepath.Join(dir, "atlas")
	var log bytes.Buffer
	cmd := exec.Command(ergo, "build", "./cmd/atlas", "-o", bin)
	cmd.Dir = filepath.Join(root, "examples", "atlas")
	cmd.Stdout, cmd.Stderr = &log, &log
	if err := runBounded(cmd, buildLimit); err != nil {
		return "", fmt.Errorf("ergo build ./cmd/atlas: %v\n%s", err, tail(log.String()))
	}
	return bin, nil
}
