package verifyrunner_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestTrimBoundsTheRunnersCaches runs "sh run.sh trim" against runner homes made in a temporary directory: every
// child of tmp/ goes and tmp/ stays (a read-only child too), the Go build cache is cleaned only over its cap, nothing
// goes while another runner holds the lock, and a home that is not an absolute path below / is refused. Mutants it
// alone kills (testdata/mutants.json): vr-trim-tmp-kept, vr-trim-readonly-kept, vr-trim-cap-ignored,
// vr-trim-lock-ignored, vr-trim-home-guard-dropped.
func TestTrimBoundsTheRunnersCaches(t *testing.T) {
	script, err := filepath.Abs("run.sh")
	if err != nil {
		t.Fatal(err)
	}
	// trim runs "sh run.sh trim" in dir with the runner's home and gocache cap as given.
	trim := func(t *testing.T, dir, home, capKB string) (string, error) {
		t.Helper()
		cmd := exec.Command("sh", script, "trim")
		cmd.Dir = dir
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(kv, "ERGO_VERIFY_") {
				cmd.Env = append(cmd.Env, kv)
			}
		}
		cmd.Env = append(cmd.Env, "ERGO_VERIFY_HOME="+home, "ERGO_VERIFY_GOCACHE_MAX_KB="+capKB)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	// home makes a runner home with a test's leftovers in tmp/ (one of them read-only) and a 64 KiB cache entry.
	home := func(t *testing.T, root string) string {
		t.Helper()
		v := filepath.Join(root, "verify")
		for _, f := range []string{"tmp/TestX123/001/f", "tmp/go-build9/b001/a.o", "tmp/ro/mod/f", "gocache/00/entry-d"} {
			p := filepath.Join(v, f)
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, make([]byte, 64<<10), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chmod(filepath.Join(v, "tmp/ro/mod"), 0o555); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(filepath.Join(v, "tmp/ro/mod"), 0o755) })
		return v
	}
	children := func(t *testing.T, dir string) []string {
		t.Helper()
		es, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("%s: %v", dir, err)
		}
		var names []string
		for _, e := range es {
			names = append(names, e.Name())
		}
		return names
	}
	cached := func(v string) bool {
		_, err := os.Stat(filepath.Join(v, "gocache/00/entry-d"))
		return err == nil
	}

	t.Run("tmp emptied, cache under its cap kept", func(t *testing.T) {
		root := t.TempDir()
		v := home(t, root)
		if out, err := trim(t, root, v, "1073741824"); err != nil {
			t.Fatalf("trim: %v\n%s", err, out)
		}
		if left := children(t, filepath.Join(v, "tmp")); len(left) != 0 {
			t.Errorf("tmp/ keeps %v after trim", left)
		}
		if !cached(v) {
			t.Error("a gocache under its cap lost its entry")
		}
	})
	t.Run("cache over its cap cleaned", func(t *testing.T) {
		root := t.TempDir()
		v := home(t, root)
		if out, err := trim(t, root, v, "1"); err != nil {
			t.Fatalf("trim: %v\n%s", err, out)
		}
		if cached(v) {
			t.Error("a gocache over its 1 KB cap kept its entry")
		}
	})
	t.Run("another runner holds the lock", func(t *testing.T) {
		root := t.TempDir()
		v := home(t, root)
		lock := filepath.Join(v, "runner.lock")
		if err := os.MkdirAll(lock, 0o755); err != nil {
			t.Fatal(err)
		}
		// The holder is this test's process: alive, and not the shell that trims.
		if err := os.WriteFile(filepath.Join(lock, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := trim(t, root, v, "1"); err != nil {
			t.Fatalf("trim: %v\n%s", err, out)
		}
		if left := children(t, filepath.Join(v, "tmp")); len(left) != 3 {
			t.Errorf("tmp/ keeps %v while another runner holds the lock, want its 3 children", left)
		}
		if !cached(v) {
			t.Error("the gocache was cleaned while another runner holds the lock")
		}
	})
	t.Run("relative home refused", func(t *testing.T) {
		root := t.TempDir()
		home(t, root)
		out, err := trim(t, root, "verify", "1")
		if err == nil {
			t.Errorf("trim with home %q exited 0:\n%s", "verify", out)
		}
		if left := children(t, filepath.Join(root, "verify/tmp")); len(left) != 3 {
			t.Errorf("a refused trim left tmp/ with %v, want its 3 children", left)
		}
		if !cached(filepath.Join(root, "verify")) {
			t.Error("a refused trim cleaned the gocache")
		}
	})
}
