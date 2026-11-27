package sketchfront

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/build"
)

func TestFactLedgerAdmissionAndRefusal(t *testing.T) {
	dir := t.TempDir()
	ledger := filepath.Join(dir, "ergo.laws")
	srcPath := filepath.Join(dir, "main.ergo")

	goodSrc := `func Pos(n int) bool { n > 0 }
func IsTrue(b bool) bool { b }
func AlwaysTrue(b bool) bool gives IsTrue(it) { if b { true } else { true } }
func AlwaysPos(n int) int gives Pos(it) { if n > 0 { n } else { 1 } }
func main() {}
`
	if err := os.WriteFile(srcPath, []byte(goodSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	aGood := checked(t, goodSrc)

	// Missing ledger stays conservative (including under --locked until VF-2 consumes it).
	unitGood, err := analysisUnit(aGood, srcPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, locked := range []bool{false, true} {
		_, _, err := lowerWithLedger(aGood, unitGood, BuildRequest{
			Mode:   build.ModeBuild,
			Source: srcPath,
			Ledger: ledger,
			Locked: locked,
		}, false)
		if err != nil {
			t.Fatalf("missing ergo.laws locked=%v: unexpected error %v", locked, err)
		}
	}

	// UpdateLedger records proved (finite bool) and tested (drawn int).
	changed, err := UpdateLedger(aGood, BuildRequest{
		Mode:   build.ModeBuild,
		Source: srcPath,
		Ledger: ledger,
	})
	if err != nil {
		t.Fatalf("UpdateLedger good: %v", err)
	}
	if changed < 2 {
		t.Fatalf("expected >= 2 changed entries, got %d", changed)
	}
	data, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "AlwaysTrueGivesIsTrue proved by eval ") {
		t.Errorf("expected proved entry in ergo.laws:\n%s", text)
	}
	if !strings.Contains(text, "AlwaysPosGivesPos tested by eval ") {
		t.Errorf("expected tested entry in ergo.laws:\n%s", text)
	}

	// Current proved/tested ledger allows build cleanly.
	_, _, err = lowerWithLedger(aGood, unitGood, BuildRequest{
		Mode:   build.ModeBuild,
		Source: srcPath,
		Ledger: ledger,
		Locked: true,
	}, false)
	if err != nil {
		t.Fatalf("current good ledger locked build failed: %v", err)
	}

	// Stale ledger stays conservative until ergo test re-runs.
	editedSrc := `func Pos(n int) bool { n > 0 }
func IsTrue(b bool) bool { b }
func AlwaysTrue(b bool) bool gives IsTrue(it) { true }
func AlwaysPos(n int) int gives Pos(it) { if n >= 0 { n + 1 } else { 2 } }
func main() {}
`
	aStale := checked(t, editedSrc)
	unitStale, err := analysisUnit(aStale, srcPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = lowerWithLedger(aStale, unitStale, BuildRequest{
		Mode:   build.ModeBuild,
		Source: srcPath,
		Ledger: ledger,
		Locked: true,
	}, false)
	if err != nil {
		t.Fatalf("stale fact ledger should stay conservative: %v", err)
	}

	// Refuted derived fact law is recorded in ergo.laws and refuses builds.
	badSrc := `func Pos(n int) bool { n > 0 }
func BadPos(n int) int gives Pos(it) { n - 1 }
func main() {}
`
	if err := os.WriteFile(srcPath, []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	aBad := checked(t, badSrc)
	_, err = UpdateLedger(aBad, BuildRequest{
		Mode:   build.ModeBuild,
		Source: srcPath,
		Ledger: ledger,
	})
	if err != nil {
		t.Fatalf("UpdateLedger bad: %v", err)
	}
	badData, err := os.ReadFile(ledger)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(badData), "BadPosGivesPos refuted by eval ") {
		t.Fatalf("expected refuted entry in ergo.laws:\n%s", string(badData))
	}
	unitBad, err := analysisUnit(aBad, srcPath)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = lowerWithLedger(aBad, unitBad, BuildRequest{
		Mode:   build.ModeBuild,
		Source: srcPath,
		Ledger: ledger,
	}, false)
	var refusal *LedgerError
	if !errors.As(err, &refusal) || !refusal.Refuted {
		t.Fatalf("expected *LedgerError{Refuted: true} on refuted fact law, got %v", err)
	}
}
