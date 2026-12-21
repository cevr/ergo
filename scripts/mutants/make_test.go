package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// makeRepoFiles is a checkout with C code and a Makefile: test fails when
// add is wrong, spin loops forever when it is, and test first fails
// unless it runs in a scope whose memory the kernel caps at the run's
// limit (on Linux, by either route of scripts/bound/bound.sh: a user-manager
// scope, or a child cgroup of the runner's own where no user manager is
// reachable, as in a gate step).
var makeRepoFiles = map[string]string{
	"go.mod":        "module make.test/repo\n\ngo 1.27\n",
	"rt/add.c":      "int add(int a, int b) {\n    return a + b;\n}\n",
	"rt/add_test.c": "int add(int a, int b);\n\nint main(int argc, char **argv) {\n    (void)argv;\n    if (argc > 1) {\n        while (add(2, 3) != 5) {\n        }\n        return 0;\n    }\n    return add(2, 3) == 5 ? 0 : 1;\n}\n",
	"rt/Makefile": `CC ?= cc
CFLAGS ?= -std=c11 -Wall -Wextra -Werror -O0

test: add.c add_test.c
	if [ "$$(uname -s)" = Linux ]; then test "$$(cat /sys/fs/cgroup$$(cut -d: -f3 /proc/self/cgroup)/memory.max)" = 536870912; fi
	$(CC) $(CFLAGS) add.c add_test.c -o add_test_bin
	./add_test_bin
	rm -f add_test_bin

spin: add.c add_test.c
	$(CC) $(CFLAGS) add.c add_test.c -o add_spin_bin
	./add_spin_bin spin
	rm -f add_spin_bin
`,
}

// TestMakeKillerJudgesCRows holds the make killer (make:DIR:TARGET) on C
// rows: a failing target kills; a mutated file that does not compile is
// invalid, never killed by the target's compile step; a row that says it
// hangs is killed by its named target's deadline, and one that does not
// say so is hung; a target that passes leaves the row survived. The make
// runs in a memory scope at the run's limit (the test target checks its
// cgroup's memory.max), since sanitizer builds cannot run under
// RLIMIT_DATA.
//
// Mutants it alone catches: make-suite-unscoped, make-c-compile-skipped,
// make-hang-not-a-kill (scripts/mutants' ledger).
func TestMakeKillerJudgesCRows(t *testing.T) {
	if _, err := exec.LookPath("make"); err != nil {
		t.Skip("no make")
	}
	if _, err := exec.LookPath("cc"); err != nil {
		t.Skip("no cc")
	}
	repo := t.TempDir()
	for name, text := range makeRepoFiles {
		path := filepath.Join(repo, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, repo, "init", "-q")
	git(t, repo, "add", ".")
	git(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-m", "fake")
	rows := []*Mutant{
		{Name: "c-killed", File: "rt/add.c", From: "a + b", To: "a - b", Killers: []string{"make:rt:test"}},
		{Name: "c-invalid", File: "rt/add.c", From: "a + b", To: "a + )", Killers: []string{"make:rt:test"}},
		{Name: "c-hangs", File: "rt/add.c", From: "a + b", To: "a * b", Killers: []string{"make:rt:spin"}, Hangs: "spin loops while add is wrong"},
		{Name: "c-hung", File: "rt/add.c", From: "a + b", To: "a * b + 0", Killers: []string{"make:rt:spin"}},
		{Name: "c-survived", File: "rt/add.c", From: "a + b", To: "b + a", Killers: []string{"make:rt:test"}},
	}
	ledger := filepath.Join(repo, "rt", "testdata", "mutants.json")
	_, _, suites, err := suitesFor(repo, []Job{{Path: ledger, Ledger: &Ledger{Mutants: rows}}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		Root:    repo,
		Work:    filepath.Join(t.TempDir(), "work"),
		Suites:  suites,
		Workers: 2,
		Procs:   1,
		Tests:   1,
		Memory:  512 << 20,
		// The floor stops spin's loop: the targets take a second or two,
		// so it never stops one that would end.
		TestFloor: 20 * time.Second,
		Log:       testLog{t},
	}
	results, _, err := Run(context.Background(), cfg, []Job{{Path: ledger, Ledger: &Ledger{Mutants: rows}}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ status, reason, detail string }{
		"c-killed":   {Killed, "fail", ""},
		"c-invalid":  {Invalid, "", "does not compile"},
		"c-hangs":    {Killed, "deadline", "the row hangs"},
		"c-hung":     {Hung, "", ""},
		"c-survived": {Survived, "", ""},
	}
	for _, r := range results {
		w := want[r.Name]
		if r.Status != w.status || r.Reason != w.reason || !strings.Contains(r.Detail, w.detail) {
			t.Errorf("%s: %s %s %q; want %s %s with %q", r.Name, r.Status, r.Reason, r.Detail, w.status, w.reason, w.detail)
		}
		if r.Status == Killed && !strings.HasPrefix(r.Killer, "make:rt:") {
			t.Errorf("%s: killer %q, want the make target it names", r.Name, r.Killer)
		}
	}
	if len(results) != len(rows) {
		t.Errorf("%d results for %d rows", len(results), len(rows))
	}
}

type testLog struct{ t *testing.T }

func (l testLog) Write(p []byte) (int, error) {
	l.t.Log(strings.TrimRight(string(p), "\n"))
	return len(p), nil
}
