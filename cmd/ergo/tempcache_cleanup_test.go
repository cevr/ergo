package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cevr/ergo/internal/toolchain"
)

// TestTempXDGCacheCleansReadOnlyIRCTree: a test that gives its CLI a
// private XDG_CACHE_HOME gets no shared IR compiler entry in it. An entry
// is read-only after its rename (internal/toolchain, SHARED-IRC), so a
// t.TempDir holding one cannot be removed and the subtest's TempDir
// cleanup fails, exactly as the full gate's cmd/ergo steps did on
// 2026-12-05. The shared root is the test process's own private cache
// (TestMain), so the entry goes there and the private cache comes out
// clean. It builds Go because the shared IR compiler root is a real CLI's
// write; no in-process check sees where it lands. Mutant it alone
// catches: cmd-tempcache-chmod-cleanup.
func TestTempXDGCacheCleansReadOnlyIRCTree(t *testing.T) {
	sharedRoot, err := toolchain.IRCRoot(os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	ok := t.Run("private XDG cache", func(t *testing.T) {
		binary := buildTestCLI(t)
		dir := physicalTempDir(t)
		xdg := testXDG(t, t.TempDir())
		smokeWrite(t, dir, "main.ergo", "func main() needs Console { Console.Println(\"private cache\") }\n")
		command := exec.Command(binary, "build", "main.ergo", "-o", "app")
		command.Dir = dir
		command.Env = append(os.Environ(), "XDG_CACHE_HOME="+xdg, "GOFLAGS=")
		if stdout, stderr, code := runSmokeCommand(t, command); code != 0 {
			t.Fatalf("ergo build: exit %d\n%s\n%s", code, stdout, stderr)
		}
		private := filepath.Join(xdg, "ergo", "irc")
		if _, err := os.Stat(private); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("the test's private XDG cache holds the shared IR compiler root %s: %v", private, err)
		}
		if _, err := os.Stat(filepath.Join(sharedRoot, "toolchain")); err != nil {
			t.Fatalf("the shared IR compiler root %s holds no entry after the build: %v", sharedRoot, err)
		}
	})
	if !ok {
		t.Fatal("a private XDG cache could not be cleaned: the shared IR compiler entry's read-only tree must stay out of t.TempDir")
	}
}
