package compiler

import (
	"os"
	"path/filepath"
	"testing"

	"effra.local/prototype/internal/testinputs"
)

func TestMain(m *testing.M) {
	// Emission tests run Node, Bun and tsc over the installed JavaScript
	// packages, and compiling a source with `import go` runs go list over the
	// host packages under examples; Go's test cache sees neither read.
	os.Exit(testinputs.Run(m, filepath.Join("..", ".."), "./examples/..."))
}
