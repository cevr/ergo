package verifyrunner_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// TestBacklogRunsTheItemAfterAScopeThatDidNotEnd runs three items of a runner home of its own, each
// in the runner's systemd scope under the scope name and memory bound the environment gives: one item
// leaves a process behind, one is killed for memory, one writes a marker. The marker says the third
// item ran: the scope the first item left active, and the scope the second left failed, did not
// refuse the fixed name to the item after them. Mutants it alone kills (testdata/mutants.json):
// vr-backlog-scope-not-stopped, vr-backlog-scope-not-collected, verify-runner-stopitem-no-sigkill.
func TestBacklogRunsTheItemAfterAScopeThatDidNotEnd(t *testing.T) {
	script, err := filepath.Abs("backlog.sh")
	if err != nil {
		t.Fatal(err)
	}
	// The home: backlog/src at a commit of its own (backlogRepo), which backlog.sh's checkout takes
	// as the built tree, so the test runs no clone and no Go build.
	v := filepath.Join(t.TempDir(), "verify")
	hash := backlogRepo(t, filepath.Join(v, "backlog", "src"))
	backlog := filepath.Join(v, "backlog")
	if err := os.MkdirAll(backlog, 0o755); err != nil {
		t.Fatal(err)
	}
	// The items: a process the scope stays active for after its command ends, a command the scope's
	// memory bound kills, and a marker. The middle one must fail, or the failed scope the last item
	// meets is never made.
	items := []string{
		`leave mkfifo "$OUT/ready"; (trap ': > "$OUT/got_term"; exit 0' TERM; sleep 600 & echo ok > "$OUT/ready"; wait $!) >/dev/null 2>&1 & echo $! > "$OUT/left.pid"; read -r _ < "$OUT/ready"`,
		"oom dd if=/dev/zero of=/dev/null bs=256M count=1",
		`marker echo ok > "$OUT/marker"`,
	}
	for name, text := range map[string]string{
		"hash":      hash + "\n",
		"items.txt": strings.Join(items, "\n") + "\n",
	} {
		if err := os.WriteFile(filepath.Join(backlog, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// The test's own scope name: two mutant workers run this test at once against two homes, and the
	// runner's fixed name (run.sh stops it by name) must stay free for the runner itself.
	unit := fmt.Sprintf("ergo-verify-backlog-test-%d", os.Getpid())
	t.Cleanup(func() {
		exec.Command("systemctl", "--user", "stop", unit+".scope").Run()
		exec.Command("systemctl", "--user", "reset-failed", unit+".scope").Run()
	})
	// next runs "sh backlog.sh next <hash>" once. The test's deadline stops a hung run and names it;
	// nothing else bounds the script, as nothing bounds a real item but its own timeout.
	next := func(t *testing.T) string {
		t.Helper()
		ctx := context.Background()
		if d, ok := t.Deadline(); ok {
			var cancel context.CancelFunc
			ctx, cancel = context.WithDeadline(ctx, d)
			defer cancel()
		}
		cmd := exec.CommandContext(ctx, "sh", script, "next", hash)
		cmd.Dir = filepath.Dir(script)
		cmd.Env = append(baseEnv(),
			"ERGO_VERIFY_HOME="+v,
			"ERGO_BACKLOG_UNIT="+unit,
			"ERGO_BACKLOG_MEMORY_MAX=16M")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("sh backlog.sh next %s: %v\n%s", hash, err, out)
		}
		return string(out)
	}
	for range items {
		next(t)
	}

	out := filepath.Join(v, "out", "backlog", hash)
	// The item folders are backlog.sh's own names for the items; the test finds them by their files.
	markers, err := filepath.Glob(filepath.Join(out, "scratch", "*", "marker"))
	if err != nil {
		t.Fatal(err)
	}
	if len(markers) != 1 {
		t.Fatalf("the item after the two that did not end did not write its marker: %v", markers)
	}
	data, err := os.ReadFile(filepath.Join(out, "results.txt"))
	if err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(rows) != len(items) {
		t.Fatalf("results.txt has %d rows, want %d:\n%s", len(rows), len(items), data)
	}
	for i, want := range []struct {
		item string
		zero bool
	}{{"leave", true}, {"oom", false}, {"marker", true}} {
		fields := strings.Fields(rows[i])
		var code int
		if len(fields) < 2 || !strings.HasSuffix(fields[1], "s") {
			t.Errorf("results.txt row %d is %q, want \"EXIT SECONDSs ITEM: RESULT\"", i+1, rows[i])
			continue
		}
		code, err = strconv.Atoi(fields[0])
		if err != nil {
			t.Errorf("results.txt row %d has exit %q: %v", i+1, fields[0], err)
			continue
		}
		if want.zero && code != 0 {
			t.Errorf("the %s item exited %d, want 0; row %q", want.item, code, rows[i])
		}
		if !want.zero && code == 0 {
			t.Errorf("the %s item exited 0: the 16M bound did not kill it, so no failed scope was made; row %q", want.item, rows[i])
		}
	}
	logs, err := filepath.Glob(filepath.Join(out, "logs", "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	if len(logs) != len(items) {
		t.Errorf("logs/ has %d logs, want %d", len(logs), len(items))
	}
	for _, log := range logs {
		text, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "already loaded") {
			t.Errorf("%s holds %q: an item's scope refused the name", log, "already loaded")
		}
	}
	// The scope the first item left active is stopped before "next" returns, so the process it left
	// is gone by now. A pidfd of it reads as ended at its exit; the wait's bound only stops a check
	// that would otherwise hang, and names it.
	pids, err := filepath.Glob(filepath.Join(out, "scratch", "*", "left.pid"))
	if err != nil {
		t.Fatal(err)
	}
	if len(pids) != 1 {
		t.Fatalf("the first item did not record the process it left: %v", pids)
	}
	pidText, err := os.ReadFile(pids[0])
	if err != nil {
		t.Fatalf("the first item did not record the process it left: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidText)))
	if err != nil {
		t.Fatalf("%s is %q: %v", pids[0], pidText, err)
	}
	gone, err := exitsWithin(pid, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !gone {
		t.Fatalf("the process the first item left (pid %d) is still running after backlog.sh next returned: the scope was not stopped", pid)
	}
	gotTerms, err := filepath.Glob(filepath.Join(out, "scratch", "*", "got_term"))
	if err != nil {
		t.Fatal(err)
	}
	if len(gotTerms) != 0 {
		t.Fatalf("stopitem sent SIGTERM before SIGKILL; lingering child wrote %v", gotTerms)
	}
}

// TestRunStepScopeDoesNotCollideOnLingeringChild runs two steps via run.sh where the first step
// spawns a background child that ignores SIGTERM and the second writes a marker file. The marker,
// clean step logs, and a pidfd wait on the child prove that step() gives each step a unique scope
// and SIGKILLs lingering processes on exit. Mutant it alone kills (testdata/mutants.json):
// verify-runner-step-no-cleanup.
func TestRunStepScopeDoesNotCollideOnLingeringChild(t *testing.T) {
	script, err := filepath.Abs("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	v := filepath.Join(t.TempDir(), "verify")
	repo := filepath.Join(t.TempDir(), "repo")
	hash := backlogRepo(t, repo)
	cloneCmd := exec.Command("git", "--no-optional-locks", "clone", "-q", "--mirror", repo, filepath.Join(v, "mirror.git"))
	if out, err := cloneCmd.CombinedOutput(); err != nil {
		t.Fatalf("git clone --mirror: %v\n%s", err, out)
	}
	stepsPath := filepath.Join(t.TempDir(), "steps.txt")
	steps := strings.Join([]string{
		`lingering 30 64M mkfifo "$SCRATCH/ready"; (trap '' TERM; sleep 600 & echo ok > "$SCRATCH/ready"; wait $!) >/dev/null 2>&1 & echo $! > "$SCRATCH/left.pid"; read -r _ < "$SCRATCH/ready"`,
		`marker 30 64M : > "$SCRATCH/marker"`,
	}, "\n") + "\n"
	if err := os.WriteFile(stepsPath, []byte(steps), 0o644); err != nil {
		t.Fatal(err)
	}
	prefix := fmt.Sprintf("vr-test-step-%d", os.Getpid())
	t.Cleanup(func() {
		listOut, _ := exec.Command("systemctl", "--user", "list-units", "--no-legend", "--plain", prefix+"-*.scope").Output()
		for _, line := range strings.Split(strings.TrimSpace(string(listOut)), "\n") {
			fields := strings.Fields(line)
			if len(fields) == 0 {
				continue
			}
			u := fields[0]
			exec.Command("systemctl", "--user", "kill", "-s", "KILL", u).Run()
			exec.Command("systemctl", "--user", "stop", u).Run()
			exec.Command("systemctl", "--user", "reset-failed", u).Run()
		}
	})
	ctx := context.Background()
	if d, ok := t.Deadline(); ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, d)
		defer cancel()
	}
	cmd := exec.CommandContext(ctx, "sh", script, "run", hash, stepsPath, "testrun")
	cmd.Dir = filepath.Dir(script)
	cmd.Env = append(baseEnv(),
		"ERGO_VERIFY_HOME="+v,
		"ERGO_VERIFY_STEP_PREFIX="+prefix)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("sh run.sh run %s: %v\n%s", hash, err, out)
	}
	summaryBytes, err := os.ReadFile(filepath.Join(v, "out", "testrun", "summary.txt"))
	if err != nil {
		t.Fatal(err)
	}
	// fetch, checkout, and the two steps in steps.txt.
	if got, want := strings.TrimSpace(string(summaryBytes)), "steps 4 green 4 red 0 void 0 skipped 0"; got != want {
		t.Fatalf("summary.txt = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(v, "scratch", "testrun", "marker")); err != nil {
		t.Fatalf("second step did not write marker: %v", err)
	}
	logs, err := filepath.Glob(filepath.Join(v, "out", "testrun", "logs", "*.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, log := range logs {
		text, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(text), "already loaded") {
			t.Errorf("%s holds %q: step scope collided", log, "already loaded")
		}
	}
	pidText, err := os.ReadFile(filepath.Join(v, "scratch", "testrun", "left.pid"))
	if err != nil {
		t.Fatalf("first step did not write left.pid: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidText)))
	if err != nil {
		t.Fatalf("left.pid is %q: %v", pidText, err)
	}
	gone, err := exitsWithin(pid, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !gone {
		t.Fatalf("lingering child (pid %d) is still running after run.sh returned", pid)
	}
}

// backlogRepo makes src a git repository with one commit: a tracked, executable bin/ergo, which
// backlog.sh's checkout takes as the item's build, so no clone or Go build runs in the test.
func backlogRepo(t *testing.T, src string) string {
	t.Helper()
	files := []struct {
		name string
		mode os.FileMode
		text string
	}{
		{"bin/ergo", 0o755, "#!/bin/sh\nexit 0\n"},
		{"README", 0o644, "backlog test\n"},
	}
	for _, f := range files {
		p := filepath.Join(src, f.name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(f.text), f.mode); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"--no-optional-locks", "-C", src}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("add", "bin/ergo", "README")
	git("-c", "user.name=verify-runner", "-c", "user.email=verify-runner@example.com",
		"-c", "commit.gpgsign=false", "commit", "-q", "--no-verify", "-m", "one")
	return git("rev-parse", "HEAD")
}

// baseEnv is this process's environment without the runner's own switches, which each test sets.
func baseEnv() []string {
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "ERGO_VERIFY_") || strings.HasPrefix(kv, "ERGO_BACKLOG_") {
			continue
		}
		env = append(env, kv)
	}
	return env
}

// exitsWithin reports whether pid exits within d. A pidfd of it becomes readable at its exit
// (a zombie included), and epoll waits for that; no fixed sleep. A pid no process holds has exited.
func exitsWithin(pid int, d time.Duration) (bool, error) {
	// pidfd_open is 434 in the table every architecture shares since Linux 5.1 (internal/proclimit
	// carries the MIPS offsets).
	fd, _, errno := syscall.Syscall(434, uintptr(pid), 0, 0)
	switch errno {
	case 0:
	case syscall.ESRCH, syscall.EINVAL:
		return true, nil
	default:
		return false, fmt.Errorf("pidfd_open %d: %w", pid, errno)
	}
	pidfd := int(fd)
	defer syscall.Close(pidfd)
	ep, err := syscall.EpollCreate1(syscall.EPOLL_CLOEXEC)
	if err != nil {
		return false, fmt.Errorf("epoll_create1: %w", err)
	}
	defer syscall.Close(ep)
	if err := syscall.EpollCtl(ep, syscall.EPOLL_CTL_ADD, pidfd, &syscall.EpollEvent{Events: syscall.EPOLLIN, Fd: int32(pidfd)}); err != nil {
		return false, fmt.Errorf("epoll_ctl for pid %d: %w", pid, err)
	}
	events := make([]syscall.EpollEvent, 1)
	end := time.Now().Add(d)
	for {
		ms := int(time.Until(end) / time.Millisecond)
		if ms < 0 {
			ms = 0
		}
		n, err := syscall.EpollWait(ep, events, ms)
		switch {
		case err == syscall.EINTR:
			continue
		case err != nil:
			return false, fmt.Errorf("epoll_wait for pid %d: %w", pid, err)
		case n > 0:
			return true, nil
		case time.Now().After(end):
			return false, nil
		}
	}
}
