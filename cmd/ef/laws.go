package main

// Law receipts and cross-target comparison (spike #125 prototype).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"effra.local/prototype/internal/compiler"
	"effra.local/prototype/internal/receipt"
)

// lawReceiptPath is keyed by the source's resolved location, never by the
// working directory: `ef build /abs/x.ef` from any directory reads the
// receipt `ef test /abs/x.ef` wrote. The gating receipt is the canonical
// root seed's; an exploration seed writes its own path, which never gates.
func lawReceiptPath(source receipt.Location, target, seed string) string {
	name := sourceBase(source.String()) + ".laws." + target
	if seed != compiler.CanonicalLawSeed {
		name += ".seed-" + seed
	}
	return filepath.Join(filepath.Dir(source.Path()), "dist", name+".json")
}

var canonicalSeed = regexp.MustCompile(`^(0|[1-9][0-9]{0,9})$`)

// lawRootSeed parses EFFRA_LAW_SEED once: a canonical decimal uint32, or the
// canonical seed when unset. Anything else is refused before any harness
// runs, so the two targets and the receipt can never read it differently.
func lawRootSeed() (string, error) {
	text, set := os.LookupEnv("EFFRA_LAW_SEED")
	if !set || text == "" {
		return compiler.CanonicalLawSeed, nil
	}
	if !canonicalSeed.MatchString(text) {
		return "", fmt.Errorf("EF176 EFFRA_LAW_SEED must be a decimal uint32 with no sign and no leading zero, got %q", text)
	}
	if v, err := strconv.ParseUint(text, 10, 32); err != nil || strconv.FormatUint(v, 10) != text {
		return "", fmt.Errorf("EF176 EFFRA_LAW_SEED must be a decimal uint32 from 0 to 4294967295, got %q", text)
	}
	return text, nil
}

func writeLawReceipts(source receipt.Location, r *compiler.Result, raw any) error {
	laws, err := compiler.DecodeLawReceipts(raw)
	if err != nil {
		return fmt.Errorf("law report: %w", err)
	}
	seed, err := lawRootSeed()
	if err != nil {
		return err
	}
	return saveLawReceipts(source, &compiler.LawReceipts{SchemaVersion: 2, Revision: r.Revision, Source: r.UserSourceDigest(), Target: r.Target, RootSeed: seed, Laws: laws})
}

func saveLawReceipts(source receipt.Location, receipts *compiler.LawReceipts) error {
	data, err := json.MarshalIndent(receipts, "", "  ")
	if err != nil {
		return err
	}
	path := lawReceiptPath(source, receipts.Target, receipts.RootSeed)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return writeChanged(path, append(data, '\n'))
}

func readLawReceiptsAt(source receipt.Location, target, seed string) *compiler.LawReceipts {
	data, err := os.ReadFile(lawReceiptPath(source, target, seed))
	if err != nil {
		return nil
	}
	var out compiler.LawReceipts
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return &out
}

// readLawReceipts reads the gating receipt: the canonical seed's.
func readLawReceipts(source receipt.Location, target string) *compiler.LawReceipts {
	return readLawReceiptsAt(source, target, compiler.CanonicalLawSeed)
}

// runTestsBothTargets runs the suite on Go and on JavaScript and compares
// the law receipts. A disagreement is a refutation (EF172): it is recorded
// as refuted in both receipts, so a later build on either target refuses.
func runTestsBothTargets(source receipt.Location, opts options) error {
	seed, err := lawRootSeed()
	if err != nil {
		return err
	}
	var failed error
	for _, target := range []string{"go", "js"} {
		// A stale receipt from an earlier run must never stand in for this
		// run's result in the comparison.
		_ = os.Remove(lawReceiptPath(source, target, seed))
		r, _, err := loadSource(source, target)
		if err != nil {
			return err
		}
		if err := r.TestMode(opts.live); err != nil {
			return err
		}
		if err := runTests(r, source, opts.timeoutMillis); err != nil {
			failed = err
		}
	}
	left, right := readLawReceiptsAt(source, "go", seed), readLawReceiptsAt(source, "js", seed)
	if left == nil || right == nil {
		if failed != nil {
			return failed
		}
		return fmt.Errorf("law receipts missing for a target")
	}
	disagreements := compiler.CompareLawReceipts(*left, *right)
	texts := []string{}
	for _, d := range disagreements {
		texts = append(texts, d.String())
	}
	if len(disagreements) > 0 {
		compiler.RecordDisagreements(left, disagreements)
		compiler.RecordDisagreements(right, disagreements)
		if err := saveLawReceipts(source, left); err != nil {
			return err
		}
		if err := saveLawReceipts(source, right); err != nil {
			return err
		}
	}
	if err := printJSON(map[string]any{"schemaVersion": 2, "lawComparison": map[string]any{"source": left.Source, "rootSeed": left.RootSeed, "gating": left.RootSeed == compiler.CanonicalLawSeed, "laws": len(left.Laws), "agree": len(disagreements) == 0, "disagreements": texts, "providers": compiler.ProviderComparison(*left, *right)}}); err != nil {
		return err
	}
	if len(disagreements) > 0 {
		return fmt.Errorf("EF172 Go and JavaScript disagree on %d law observations; a cross-target disagreement refutes the suite, and both receipts now record the laws as refuted", len(disagreements))
	}
	return failed
}
