package main

// Law receipts and cross-target comparison (spike #125 prototype).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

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

// writeLawReceipts writes a run's receipt. A run on one target goes through
// the refutation ledger: its own refutations are added, and every standing
// refutation for the same inputs is applied to the receipt, so the receipt
// never reads `tested` for a law the ledger refutes. It returns the laws the
// ledger kept refuted although this run passed them. A run that is half of
// `--target both` (comparing) writes its fresh result; the comparison
// updates the ledger once both halves are in.
func writeLawReceipts(source receipt.Location, r *compiler.Result, raw any, comparing bool) ([]string, error) {
	laws, err := compiler.DecodeLawReceipts(raw)
	if err != nil {
		return nil, fmt.Errorf("law report: %w", err)
	}
	seed, err := lawRootSeed()
	if err != nil {
		return nil, err
	}
	fresh := &compiler.LawReceipts{SchemaVersion: 2, Revision: r.Revision, Source: r.UserSourceDigest(), Target: r.Target, RootSeed: seed, Laws: laws}
	if comparing {
		return nil, saveLawReceipts(source, fresh)
	}
	return recordSingleTarget(source, fresh)
}

// recordSingleTarget adds a single-target result to the ledger and writes
// the receipt with the ledger applied.
func recordSingleTarget(source receipt.Location, fresh *compiler.LawReceipts) ([]string, error) {
	ledger := readLawRefutations(source, fresh.RootSeed).ForInputs(fresh.Source, fresh.RootSeed)
	ledger.RecordRun(*fresh)
	if err := saveLawRefutations(source, ledger); err != nil {
		return nil, err
	}
	kept := ledger.Apply(fresh)
	return kept, saveLawReceipts(source, fresh)
}

func saveLawReceipts(source receipt.Location, receipts *compiler.LawReceipts) error {
	return saveLawJSON(lawReceiptPath(source, receipts.Target, receipts.RootSeed), receipts)
}

func saveLawJSON(path string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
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

// lawRefutationsPath is the ledger beside the receipts of one root seed.
// It is shared by both targets: a cross-target refutation holds on both.
func lawRefutationsPath(source receipt.Location, seed string) string {
	name := sourceBase(source.String()) + ".laws.refutations"
	if seed != compiler.CanonicalLawSeed {
		name += ".seed-" + seed
	}
	return filepath.Join(filepath.Dir(source.Path()), "dist", name+".json")
}

// readLawRefutations reads the ledger, or nil. A ledger that cannot be read
// as one is nil, and ForInputs starts a new one; the receipts it refuted
// were written refuted, so a build still reads them so.
func readLawRefutations(source receipt.Location, seed string) *compiler.LawRefutations {
	data, err := os.ReadFile(lawRefutationsPath(source, seed))
	if err != nil {
		return nil
	}
	var out compiler.LawRefutations
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return &out
}

func saveLawRefutations(source receipt.Location, ledger *compiler.LawRefutations) error {
	return saveLawJSON(lawRefutationsPath(source, ledger.RootSeed), ledger)
}

// standingRefutationError is the exit of a single-target run whose result
// the ledger overrides: the run passed laws that a refutation for the same
// inputs still refutes.
func standingRefutationError(target string, kept []string) error {
	return fmt.Errorf("EF172 a refutation recorded for these inputs stands on %s: %s; a single-target run never clears it, only an agreeing ef test --target both on the same inputs or a new revision does", target, strings.Join(kept, ", "))
}

// runTestsBothTargets runs the suite on Go and on JavaScript and compares
// the law receipts. A disagreement is a refutation (EF172): it is added to
// the refutation ledger as holding on both targets and applied to both
// receipts, so a later build on either target refuses, and a later
// single-target run cannot clear it. Only a complete comparison that agrees
// replaces the ledger.
func runTestsBothTargets(source receipt.Location, opts options) error {
	seed, err := lawRootSeed()
	if err != nil {
		return err
	}
	var failed error
	for _, target := range []string{"go", "js"} {
		// A stale receipt from an earlier run must never stand in for this
		// run's result in the comparison. Standing refutations live in the
		// ledger, which this removal does not touch.
		_ = os.Remove(lawReceiptPath(source, target, seed))
		r, _, err := loadSource(source, target)
		if err != nil {
			return err
		}
		if err := r.TestMode(opts.live); err != nil {
			return err
		}
		if err := runTests(r, source, opts.timeoutMillis, true); err != nil {
			failed = err
		}
	}
	left, right := readLawReceiptsAt(source, "go", seed), readLawReceiptsAt(source, "js", seed)
	if left == nil || right == nil {
		// An incomplete comparison clears nothing: each half that ran is
		// recorded as a single-target run.
		for _, half := range []*compiler.LawReceipts{left, right} {
			if half != nil {
				if _, err := recordSingleTarget(source, half); err != nil {
					return err
				}
			}
		}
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
	var ledger *compiler.LawRefutations
	if len(disagreements) == 0 {
		// A complete, agreeing comparison on the same inputs is the one
		// event that replaces the ledger: with the refutations both targets
		// agree on, and nothing else.
		ledger = (*compiler.LawRefutations)(nil).ForInputs(left.Source, seed)
	} else {
		ledger = readLawRefutations(source, seed).ForInputs(left.Source, seed)
		ledger.RecordDisagreements(disagreements)
	}
	ledger.RecordRun(*left)
	ledger.RecordRun(*right)
	if err := saveLawRefutations(source, ledger); err != nil {
		return err
	}
	for _, half := range []*compiler.LawReceipts{left, right} {
		ledger.Apply(half)
		if err := saveLawReceipts(source, half); err != nil {
			return err
		}
	}
	if err := printJSON(map[string]any{"schemaVersion": 2, "lawComparison": map[string]any{"source": left.Source, "rootSeed": left.RootSeed, "gating": left.RootSeed == compiler.CanonicalLawSeed, "laws": len(left.Laws), "agree": len(disagreements) == 0, "disagreements": texts, "providers": compiler.ProviderComparison(*left, *right)}}); err != nil {
		return err
	}
	if len(disagreements) > 0 {
		return fmt.Errorf("EF172 Go and JavaScript disagree on %d law observations; a cross-target disagreement refutes the suite, and it stands on both targets until an agreeing run on the same inputs or a new revision", len(disagreements))
	}
	return failed
}
