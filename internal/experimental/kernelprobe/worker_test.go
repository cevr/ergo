package kernelprobe_test

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// TestWorkerHoldsOneLiveVM runs the kernel worker (atlas-kernel, built by
// native/build_worker.sh into KERNELPROBE_LIB_DIR) on one session. It builds
// and runs a binary because its question is the real Luau VM behind the
// static C++ link: that a cell waiting on a host call reads the globals as
// they are when it resumes, not as they were when it loaded (the VM resolves
// a global at load time unless the session's environment is marked unsafe),
// and that a printed table carries a session-counted id, never an address.
// The worker's decisions are the laws of modules/atlas/kernel/worker; no
// in-process check reaches the VM's import resolution or its tostring.
func TestWorkerHoldsOneLiveVM(t *testing.T) {
	needsBuild(t)
	bin := filepath.Join(os.Getenv("KERNELPROBE_LIB_DIR"), "atlas-kernel")
	if _, err := os.Stat(bin); err != nil {
		t.Skipf("no worker at %s (%v); build it with native/build_worker.sh", bin, err)
	}
	in := strings.Join([]string{
		`{"t":"open","session":"s","clock":0,"seed":1}`,
		`{"t":"eval","cell":"a","code":"y = 1","tools":[]}`,
		`{"t":"eval","cell":"b","code":"local v = tools.echo({}) return y + v","tools":["echo"]}`,
		`{"t":"eval","cell":"c","code":"y = 10 print({}) return y","tools":[]}`,
		`{"t":"result","call":"k1","ok":true,"value":5}`,
		`{"t":"close"}`,
	}, "\n") + "\n"
	cmd := exec.Command(bin)
	cmd.Stdin = strings.NewReader(in)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	limit, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	if err := proclimit.Run(cmd, limit); err != nil {
		t.Fatalf("worker: %v\n%s", err, out.String())
	}
	text := out.String()
	for _, want := range []string{
		`{"seq":6,"cell":"c","kind":"output","text":"table: #1\n"}`,
		`{"seq":8,"cell":"b","kind":"ended","status":"ok","value":15}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the worker's frames lack %s:\n%s", want, text)
		}
	}
}

// needsBuild marks a test that runs a built program: the fast tier
// (-short) skips it, and the full tier runs it.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: runs a built program")
	}
}
