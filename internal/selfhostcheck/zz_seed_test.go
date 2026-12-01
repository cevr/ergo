package selfhostcheck

import (
	"os"
	"strconv"
	"testing"
)

// TestZZBlockSeed prints blockProgram(ZZ_SEED).
func TestZZBlockSeed(t *testing.T) {
	n, _ := strconv.Atoi(os.Getenv("ZZ_SEED"))
	os.WriteFile(os.Getenv("ZZ_OUT"), []byte(blockProgram(uint32(n))), 0o644)
}
