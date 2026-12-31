package exec

import (
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/cevr/ergo/runtime/rt"

	v1 "github.com/cevr/ergo/runtime/v1"
)

// TestExecInWritesOnlyTheFolder: a command of the test's folder, run by
// ExecRunIn and started by ExecStartIn or ExecStartInteractiveIn, can write in the folder but not at
// a path it computes for itself outside it (the folder's parent, which the
// test itself can write), and on Linux holds no capability (TH1b; rows.md, Test's
// ambient 5). The path check cannot see that path: it is the program's
// own. Linux and darwin: elsewhere the path check is all that holds. Mutants
// th1b-run-unsandboxed, th1b-start-unsandboxed, th1b-writable,
// th1b-caps-kept (runtime/v1 ledger).
func TestExecInWritesOnlyTheFolder(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("the folder's sandbox is Linux's and darwin's; elsewhere only the path check holds")
	}
	script := `out="$(dirname "$PWD")/escape-$1"
echo x > "$out" 2>/dev/null && echo escaped
echo y > kept-$1 || echo refused-inside`
	if runtime.GOOS == "linux" {
		script += "\ngrep -q '^CapEff:[[:space:]]*0*$' /proc/self/status || echo capable"
	}
	root := v1.TestFolderOpen()
	defer v1.TestFolderRemove(root)
	task := rt.Root("exec sandbox test")
	check := func(how, out string) {
		t.Helper()
		escape := filepath.Join(filepath.Dir(root), "escape-"+how)
		if _, err := os.Stat(escape); err == nil {
			_ = os.Remove(escape)
			t.Errorf("%s: the program wrote %s, outside the folder", how, escape)
		}
		if out != "" {
			t.Errorf("%s: the program printed %q", how, out)
		}
		if _, err := os.Stat(filepath.Join(root, "kept-"+how)); err != nil {
			t.Errorf("%s: the program could not write in the folder: %v", how, err)
		}
	}
	res, err := ExecRunIn(task, root, "/bin/sh", []string{"-c", script, "sh", "run"}, nil, root, "", 0)
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	check("run", res.Stdout)
	running, err := ExecStartIn(task, root, "/bin/sh", []string{"-c", script, "sh", "start"}, nil, root, "", 0, execDiscard, "", false, execDiscard, "", false)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	defer running.Close(task)
	if status := running.Wait(task); status != 0 {
		t.Errorf("start: status %d", status)
	}
	check("start", "")
	inter, err := ExecStartInteractiveIn(task, root, "/bin/sh", []string{"-c", script, "sh", "interactive"}, nil, root, "", 0, execDiscard, "", false, execDiscard, "", false)
	if err != nil {
		t.Fatalf("start interactive: %v", err)
	}
	defer inter.Close(task)
	if status := inter.Wait(task); status != 0 {
		t.Errorf("start interactive: status %d", status)
	}
	check("interactive", "")
}

// TestExecInRunsNothingInsideASeatbelt: macOS applies no seatbelt inside
// another, so in a process that stands in one (this test again) a command
// of the test's folder fails by the sandbox's name and nothing runs.
func TestExecInRunsNothingInsideASeatbelt(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("a seatbelt is darwin's")
	}
	const key = "ERGO_EXEC_TEST_IN_A_SEATBELT"
	if os.Getenv(key) == "" {
		self, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/usr/bin/sandbox-exec", "-p", "(version 1)(allow default)", self, "-test.run=^"+t.Name()+"$", "-test.v")
		cmd.Env = append(os.Environ(), key+"=1")
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "--- PASS: "+t.Name()) {
			t.Fatalf("inside a seatbelt: %v\n%s", err, out)
		}
		return
	}
	root := v1.TestFolderOpen()
	defer v1.TestFolderRemove(root)
	_, err := ExecRunIn(rt.Root("exec nested seatbelt test"), root, "/bin/sh", []string{"-c", "echo x > ran"}, nil, root, "", 0)
	want := ExecFailed{Name: "/bin/sh", Reason: "the test's folder sandbox: a seatbelt cannot be applied inside another"}
	if err != want {
		t.Errorf("got %v, want %v", err, want)
	}
	if _, err := os.Stat(filepath.Join(root, "ran")); err == nil {
		t.Error("the program ran")
	}
}

// TestExecInRefusesWhatExecRefuses: a program that cannot be started fails
// a command of the test's folder as it fails the host's, and a script that
// can be started runs. On darwin the program is started by sandbox-exec,
// whose own exit status must never stand for the program's.
func TestExecInRefusesWhatExecRefuses(t *testing.T) {
	root := v1.TestFolderOpen()
	defer v1.TestFolderRemove(root)
	for name, text := range map[string]string{
		"plain": "echo ran\n", "empty": "", "closed": "#!/bin/sh\n", "bare": "#!\n",
		"lost": "#!/nonexistent/loop-probe-x\n", "script": "#! /bin/sh -e\nexit 4\n",
	} {
		mode := os.FileMode(0o700)
		if name == "closed" {
			mode = 0o600
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	task := rt.Root("exec refusal test")
	for _, name := range []string{"plain", "empty", "closed", "bare", "lost", "script", "none", "plain/x", "."} {
		path := "./" + name
		host, hostErr := ExecRun(task, path, nil, nil, root, "", 0)
		in, inErr := ExecRunIn(task, root, path, nil, nil, root, "", 0)
		if host.Status != in.Status || !reflect.DeepEqual(hostErr, inErr) {
			t.Errorf("%s: status %d, %v; in the folder's sandbox %d, %v", path, host.Status, hostErr, in.Status, inErr)
		}
	}
}

// TestExecConfineAgreesWithConfine: exec.NewTestHost's check refuses a
// command exactly when its directory, or one of its arguments read
// against that directory, leads out of the folder by Confine, the one
// rule of fs.NewTestHost's paths too, and names the first that does; a
// file sink is refused exactly when Confine refuses it from the folder.
// Seeded: the paths are drawn from words, "..", ".", "/", the folder
// itself and a link inside it that points out. A failing seed prints the
// command. Mutants th1-exec-args and th1-exec-sink (runtime/v1 ledger).
func TestExecConfineAgreesWithConfine(t *testing.T) {
	root := v1.TestFolderOpen()
	defer v1.TestFolderRemove(root)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "out")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(root, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	parts := []string{"a", "sub", "..", ".", "out", "-rf", "--", root, "/", "x y"}
	r := rand.New(rand.NewPCG(3, 9))
	path := func() string {
		n := r.IntN(4)
		p := ""
		for i := range n {
			if i > 0 {
				p += "/"
			}
			p += parts[r.IntN(len(parts))]
		}
		return p
	}
	for i := range 2000 {
		dir := ""
		if r.IntN(3) == 0 {
			dir = path()
		}
		args := make([]string, r.IntN(4))
		for k := range args {
			args[k] = path()
		}
		want := ""
		base, ok := v1.Confine(root, "", dir)
		if !ok {
			want = dir
		} else {
			for _, a := range args {
				if _, in := v1.Confine(root, base, a); !in {
					want = a
					break
				}
			}
		}
		got, err := ExecConfine(root, dir, args)
		d, denied := err.(ExecDenied)
		switch {
		case want == "" && (err != nil || got != base):
			t.Fatalf("case %d: dir %q args %q: %q, %v; want %q allowed", i, dir, args, got, err, base)
		case want != "" && (!denied || d.Name != want):
			t.Fatalf("case %d: dir %q args %q: %q, %v; want Denied of %q", i, dir, args, got, err, want)
		}
		sink := path()
		p, in := v1.Confine(root, "", sink)
		gotSink, err := ExecConfineSink(root, sink)
		switch {
		case sink == "" && (gotSink != "" || err != nil):
			t.Fatalf("case %d: the empty sink: %q, %v", i, gotSink, err)
		case sink != "" && in && (gotSink != p || err != nil):
			t.Fatalf("case %d: sink %q: %q, %v; want %q", i, sink, gotSink, err, p)
		case sink != "" && !in && err == nil:
			t.Fatalf("case %d: sink %q leads out and is allowed as %q", i, sink, gotSink)
		}
	}
}
