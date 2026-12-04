package negcontrol

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestNonAtomicMoveBreaksConservationUnderExplore verifies the negative control
// for modules/stm: the same concurrent move over plain sync.Ref cells without
// Atomically violates conservation under bounded-preemption exploration.
func TestNonAtomicMoveBreaksConservationUnderExplore(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Clean(filepath.Join(wd, "..", "..", ".."))
	negDir := filepath.Join(repoRoot, "modules", "stm", "testdata", "negcontrol")
	ergoBin := filepath.Join(repoRoot, "bin", "ergo")

	var cmd *exec.Cmd
	if _, statErr := os.Stat(ergoBin); statErr == nil {
		cmd = exec.Command(ergoBin, "verify", "explore", "dfs", negDir, "--preempt", "2")
	} else {
		cmd = exec.Command("go", "run", "./cmd/ergo", "verify", "explore", "dfs", negDir, "--preempt", "2")
		cmd.Dir = repoRoot
	}
	cmd.Env = append(os.Environ(), "ERGO_CACHE="+t.TempDir())
	out, runErr := cmd.CombinedOutput()
	if runErr == nil {
		t.Fatalf("expected explore dfs on non-atomic sync.Ref move to fail conservation, but it passed:\n%s", out)
	}
	text := string(out)
	if !strings.Contains(text, "NonAtomicMoveBreaksConservation") || !strings.Contains(text, "FAIL explore dfs") {
		t.Fatalf("expected explore dfs conservation failure naming NonAtomicMoveBreaksConservation, got err=%v\n%s", runErr, text)
	}
}
