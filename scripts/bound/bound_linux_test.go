//go:build linux

package bound_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// These are Go tests of a shell script: bound.sh is the one body that the
// Go tool scripts/mutants and the shell scripts run.sh and backlog.sh
// share, and an Ergo
// test cannot run a host shell script or open a cgroup.

func script(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs("bound.sh")
	if err != nil {
		t.Fatal(err)
	}
	return path
}

// fakeCgroup makes a cgroup tree in a temporary directory that bound.sh
// reads as the caller's (ERGO_BOUND_CGROUP_ROOT, ERGO_BOUND_PROC_CGROUP),
// with the given controllers.
func fakeCgroup(t *testing.T, controllers string) []string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "a")
	files := map[string]string{
		filepath.Join(dir, "cgroup.controllers"):     controllers + "\n",
		filepath.Join(dir, "cgroup.procs"):           "",
		filepath.Join(dir, "cgroup.subtree_control"): "",
		filepath.Join(root, "proc-cgroup"):           "0::/a\n",
	}
	for path, text := range files {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"ERGO_BOUND_CGROUP_ROOT=" + root, "ERGO_BOUND_PROC_CGROUP=" + filepath.Join(root, "proc-cgroup")}
}

// TestRouteFollowsWhatTheCallerReaches is the route law: the user manager's
// scope when its address is in the environment, else a child cgroup of a
// writable cgroup with the memory controller, else on darwin an unbounded
// run that says so, and on Linux a failure that runs nothing. The cgroup
// and the platform are stand-ins (ERGO_BOUND_*), so no cgroup is written.
// Mutants it alone kills (testdata/mutants.json):
// bound-route-ignores-user-manager, bound-linux-fallback-unbounded; with
// the cgroup test it kills bound-route-ignores-cgroup.
func TestRouteFollowsWhatTheCallerReaches(t *testing.T) {
	fake := t.TempDir()
	if err := os.WriteFile(filepath.Join(fake, "systemd-run"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := "PATH=" + fake + ":" + os.Getenv("PATH")
	for _, c := range []struct {
		name  string
		env   []string
		route string // "" = no route: route and run fail
	}{
		{"user manager", append([]string{path, "XDG_RUNTIME_DIR=/nonexistent/loop-probe-x"}, fakeCgroup(t, "cpu memory")...), "systemd"},
		{"own cgroup", append([]string{path}, fakeCgroup(t, "cpu memory")...), "cgroup"},
		{"darwin", append([]string{path, "ERGO_BOUND_OS=Darwin"}, fakeCgroup(t, "cpu")...), "unbounded"},
		{"linux without either", append([]string{path}, fakeCgroup(t, "cpu")...), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			route := exec.Command("sh", script(t), "route")
			route.Env = c.env
			out, err := route.Output()
			if got := strings.TrimSpace(string(out)); got != c.route || (err == nil) != (c.route != "") {
				t.Fatalf("route = %q (%v), want %q", got, err, c.route)
			}
			if c.route != "" && c.route != "unbounded" {
				return
			}
			marker := filepath.Join(t.TempDir(), "ran")
			run := exec.Command("sh", script(t), "run", "1M", "--", "sh", "-c", ": > \"$0\"", marker)
			run.Env = c.env
			msg, err := run.CombinedOutput()
			_, statErr := os.Stat(marker)
			if ran := statErr == nil; ran != (c.route == "unbounded") || (err == nil) != ran || !strings.Contains(string(msg), "bound.sh: ") {
				t.Fatalf("run on route %q: ran %v, err %v, output %q", c.route, ran, err, msg)
			}
		})
	}
}

// TestCgroupRouteBoundsTheCommandAndStopsIt runs a named command on the
// cgroup route in a real cgroup the test may write: a scope the user
// manager delegates (Delegate=yes) with the manager's address then removed,
// or, where the manager is out of reach (a gate step), the test's own. The
// command reads back its cgroup's memory.max and memory.swap.max and leaves
// a process behind that ignores SIGTERM; stop must kill it and remove the
// cgroup. A real cgroup v2 is the subject, so no stand-in serves.
// Mutants it alone kills (testdata/mutants.json):
// bound-cgroup-no-memory-max, bound-cgroup-swap-on, bound-cgroup-stop-no-kill.
func TestCgroupRouteBoundsTheCommandAndStopsIt(t *testing.T) {
	out := t.TempDir()
	// No braced dollar-name in driver: systemd-run expands one in its arguments.
	driver := `set -u
c=/sys/fs/cgroup$(sed -n 's/^0:://p' /proc/self/cgroup)
sh "$0" run -n ergo-bound-test 64M -- sh -c 'd=/sys/fs/cgroup$(sed -n "s/^0:://p" /proc/self/cgroup); cat "$d/memory.max" "$d/memory.swap.max" > "$0/caps"; (trap "" TERM; exec sleep 600) > /dev/null 2>&1 &' "$1" || exit 1
[ -d "$c/ergo-bound-test" ] || { echo "the named bound is gone before stop"; exit 1; }
sh "$0" stop ergo-bound-test
[ ! -d "$c/ergo-bound-test" ] || { echo "the named bound stays after stop"; exit 1; }
`
	argv := []string{"sh", "-c", driver, script(t), out}
	if os.Getenv("XDG_RUNTIME_DIR") != "" {
		if _, err := exec.LookPath("systemd-run"); err == nil {
			argv = append([]string{"systemd-run", "--user", "--scope", "-q", "-p", "Delegate=yes", "-p", "MemoryMax=512M", "-p", "MemorySwapMax=0", "--",
				"env", "-u", "XDG_RUNTIME_DIR", "-u", "DBUS_SESSION_BUS_ADDRESS"}, argv...)
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "XDG_RUNTIME_DIR=") || argv[0] == "systemd-run" {
			env = append(env, kv)
		}
	}
	cmd.Env = env
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %v\n%s", argv[:3], err, msg)
	}
	caps, err := os.ReadFile(filepath.Join(out, "caps"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Fields(string(caps)), []string{"67108864", "0"}; strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("memory.max, memory.swap.max of the command's cgroup = %v, want %v", got, want)
	}
}
