package lanework

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// TestMain runs the tests under observation, so the files and variables
// any process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

// TestSelfTests runs every self_test_*.sh script in this package directory
// under sh. Each script carries a shell self-test; together they replace
// the Go tests that ran this package's shell code. Mutants:
// lanework-trial-no-drivers, lanework-drivers-write-none,
// lanework-drivers-skip-work.
func TestSelfTests(t *testing.T) {
	scripts, err := filepath.Glob("self_test_*.sh")
	if err != nil {
		t.Fatal(err)
	}
	if len(scripts) == 0 {
		t.Fatal("no self_test_*.sh scripts")
	}
	for _, script := range scripts {
		t.Run(script, func(t *testing.T) {
			out, err := exec.Command("sh", script).CombinedOutput()
			if err != nil {
				t.Fatalf("%s: %v\n%s", script, err, out)
			}
		})
	}
}
