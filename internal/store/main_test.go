package store

import (
	"os"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

// runHelperRole is set on Linux (processes_linux_test.go): a binary
// started as a helper of TestEvictingProcessesLoseNoLiveEntry runs its
// role and exits before the tests run.
var runHelperRole = func() {}

// TestMain runs a helper role when the test binary was started as one, and
// otherwise the tests under observation, so the files and variables any
// process they start reads are inputs of Go's test cache.
func TestMain(m *testing.M) {
	runHelperRole()
	os.Exit(testinputs.Main(m))
}
