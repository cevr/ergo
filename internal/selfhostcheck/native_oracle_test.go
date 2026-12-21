package selfhostcheck

import (
	"os"
	"strings"
	"testing"
)

// TestNativeRatchetNamesItsOracle holds the ratchet to the Go it was
// written on: the committed file names this run's Go, and a file naming
// another Go, or none, fails with a plain message.
func TestNativeRatchetNamesItsOracle(t *testing.T) {
	oracle := goOracle(t)
	b, err := os.ReadFile(nativeKindsPath)
	if err != nil {
		t.Fatal(err)
	}
	if why := nativeOracleMismatch(string(b), oracle); why != "" {
		t.Fatal(why)
	}
	other := "# head\n" + nativeOraclePrefix + "go1.0 GOEXPERIMENT=\nnative arith lowers\n"
	if why := nativeOracleMismatch(other, oracle); !strings.Contains(why, "go1.0 GOEXPERIMENT=") || !strings.Contains(why, oracle) {
		t.Errorf("a ratchet written on go1.0: got %q, want both Go versions named", why)
	}
	if why := nativeOracleMismatch("native arith lowers\n", oracle); why == "" {
		t.Error("a ratchet naming no Go passes")
	}
}
