package lintpack

import (
	"os"
	"path/filepath"
	"testing"

	"effra.local/prototype/internal/testinputs"
)

// TestMain declares what the package's subprocesses read to Go's test cache.
func TestMain(m *testing.M) { os.Exit(testinputs.Run(m, filepath.Join("..", ".."))) }
