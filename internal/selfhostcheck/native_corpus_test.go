package selfhostcheck

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// nativeProgramMemory is the kernel memory bound of each program the
// agreement check runs.
const nativeProgramMemory uint64 = 1 << 30

// nativeEntry is one program of the agreement corpus, a line of its
// manifest.
type nativeEntry struct {
	Name, Kind, Seed, Result string
}

// nativeObs is one route's observable result of a program: a defect, a
// value (the int entry's value, or what the string entry wrote to stdout),
// or a failure of the route itself.
type nativeObs struct {
	Kind string // "defect", "value" or "error"
	Text string
}

// String is the observation as a message names it.
func (o nativeObs) String() string { return o.Kind + " " + strconv.Quote(o.Text) }

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// boundedRun runs prog under the kernel memory bound and returns its
// stdout, stderr and exit status (128 plus the signal for a signalled end).
func boundedRun(t *testing.T, ctx context.Context, prog string, args ...string) (string, string, int, error) {
	t.Helper()
	cmd := exec.CommandContext(ctx, prog, args...)
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.Dir = filepath.Dir(prog)
	cmd.Env = []string{"PATH=/usr/bin:/bin"}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	err := proclimit.Run(cmd, nativeProgramMemory)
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

// observeRun is a route's observation of one run. A func main's program
// ("main" result) is observed as its exit: the status and the first line
// of stderr, with its stdout for the kinds that print (extern, env, scope).
// Otherwise a defect is status 2 with a "panic: " report, observed by its
// first line.
func observeRun(e nativeEntry, stdout, stderr string, status int) (nativeObs, bool) {
	first, _, _ := strings.Cut(stderr, "\n")
	switch {
	case e.Result == "main" && stdout == "":
		return nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s", status, first)}, true
	case e.Result == "main" && (e.Kind == "extern" || e.Kind == "env" || e.Kind == "scope" || e.Kind == "share" || e.Kind == "tuple" || e.Kind == "bytes"):
		return nativeObs{Kind: "exit", Text: fmt.Sprintf("%d %s, stdout %q", status, first, stdout)}, true
	case e.Result != "main" && status == 2 && strings.HasPrefix(stderr, "panic: "):
		return nativeObs{Kind: "defect", Text: first}, true
	}
	return nativeObs{}, false
}

func goObserve(t *testing.T, ctx context.Context, bin string, e nativeEntry) nativeObs {
	t.Helper()
	stdout, stderr, status, err := boundedRun(t, ctx, bin, e.Name)
	switch {
	case err != nil:
		return nativeObs{Kind: "error", Text: err.Error()}
	}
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

