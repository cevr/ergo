package main

// Law receipts and cross-target comparison (spike #125 prototype).

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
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
// A run under `ef test --live` records Live in its receipt, because live
// capabilities make its verdict depend on the host as well as the source; a
// build never reads a live receipt as current (LawBuildVerdict).
func writeLawReceipts(source receipt.Location, r *compiler.Result, raw any, live, comparing bool) ([]string, error) {
	laws, err := compiler.DecodeLawReceipts(raw)
	if err != nil {
		return nil, fmt.Errorf("law report: %w", err)
	}
	seed, err := lawRootSeed()
	if err != nil {
		return nil, err
	}
	fresh := &compiler.LawReceipts{SchemaVersion: 2, Revision: r.Revision, Source: r.UserSourceDigest(), Target: r.Target, RootSeed: seed, Live: live, Laws: laws}
	if comparing {
		return nil, saveLawReceipts(source, fresh)
	}
	return recordSingleTarget(source, fresh)
}

// recordSingleTarget adds a single-target result to the ledger and writes
// the receipt with the ledger applied. An unreadable ledger refuses the run
// before anything is written, so neither the ledger nor the receipt can lose
// a refutation it may hold.
func recordSingleTarget(source receipt.Location, fresh *compiler.LawReceipts) ([]string, error) {
	existing, err := readLawRefutations(source, fresh.RootSeed)
	if err != nil {
		return nil, err
	}
	ledger := existing.ForInputs(fresh.Source, fresh.RootSeed)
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

// readLawReceiptsAt reads a receipt. An absent receipt is nil with no error;
// one that exists but cannot be read or decoded is refused (EF191), never
// read as absent, because a refuted receipt read as absent would let a build
// that gates no evidence through with only the EF173 note.
func readLawReceiptsAt(source receipt.Location, target, seed string) (*compiler.LawReceipts, error) {
	path := lawReceiptPath(source, target, seed)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, unreadableLawFile("law receipt", path, err)
	}
	out, err := compiler.DecodeLawReceiptFile(data)
	if err != nil {
		return nil, unreadableLawFile("law receipt", path, err)
	}
	return out, nil
}

// readLawReceipts reads the gating receipt: the canonical seed's.
func readLawReceipts(source receipt.Location, target string) (*compiler.LawReceipts, error) {
	return readLawReceiptsAt(source, target, compiler.CanonicalLawSeed)
}

// unreadableLawFile is the refusal of a receipt or ledger that exists but
// cannot be read as one. The file is local verdict history: deleting it, or
// the whole dist/ directory, discards that history deliberately, and the
// gate's ef test --target both from a clean tree re-derives every
// deterministic refutation.
func unreadableLawFile(kind, path string, cause error) error {
	return fmt.Errorf("EF191 the %s dist/%s is unreadable (%v): it is refused, never read as absent, because it may hold a refutation that stands; run ef test --target both, which replaces it when Go and JavaScript agree, or delete it to discard its local history deliberately", kind, filepath.Base(path), cause)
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

// readLawRefutations reads the ledger. An absent ledger is nil with no
// error: there is no local history. A ledger that exists but cannot be read,
// decoded or validated is refused (EF191), never read as empty (review 3,
// p1): an empty ledger would let a single-target run or a build discard the
// refutations it may hold.
func readLawRefutations(source receipt.Location, seed string) (*compiler.LawRefutations, error) {
	path := lawRefutationsPath(source, seed)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, unreadableLawFile("refutation ledger", path, err)
	}
	ledger, err := compiler.DecodeLawRefutations(data)
	if err != nil {
		return nil, unreadableLawFile("refutation ledger", path, err)
	}
	return ledger, nil
}

func saveLawRefutations(source receipt.Location, ledger *compiler.LawRefutations) error {
	return saveLawJSON(lawRefutationsPath(source, ledger.RootSeed), ledger)
}

// standingRefutationError is the exit of a single-target run whose result
// the ledger overrides: the run passed laws that a refutation for the same
// inputs still refutes.
func standingRefutationError(target string, kept []string) error {
	return fmt.Errorf("EF172 a refutation recorded for these inputs stands on %s: %s; a single-target run never clears it, only an agreeing ef test --target both on the same inputs or a changed source digest does", target, strings.Join(kept, ", "))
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
		if err := runTests(r, source, opts.timeoutMillis, opts.live, true); err != nil {
			failed = err
		}
	}
	left, err := readLawReceiptsAt(source, "go", seed)
	if err != nil {
		return err
	}
	right, err := readLawReceiptsAt(source, "js", seed)
	if err != nil {
		return err
	}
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
	if len(disagreements) == 0 && !left.Live && !right.Live {
		// A complete, agreeing comparison on the same inputs is the one
		// event that replaces the ledger: with the refutations both targets
		// agree on, and nothing else.
		ledger = (*compiler.LawRefutations)(nil).ForInputs(left.Source, seed)
	} else {
		// A disagreeing run, or a live one (review 4, o1), adds to the
		// ledger and never replaces it. A live run admits live capabilities,
		// so its agreement depends on the host, just as its receipt never
		// gates a build: it may record refutations, but it clears none.
		existing, err := readLawRefutations(source, seed)
		if err != nil {
			// The run's refutations still apply to both receipts, but an
			// unreadable ledger is never overwritten as if it were empty:
			// it is left as it is, and the run is refused.
			disagreed := (*compiler.LawRefutations)(nil).ForInputs(left.Source, seed)
			disagreed.RecordDisagreements(disagreements)
			for _, half := range []*compiler.LawReceipts{left, right} {
				disagreed.RecordRun(*half)
			}
			for _, half := range []*compiler.LawReceipts{left, right} {
				disagreed.Apply(half)
				if err := saveLawReceipts(source, half); err != nil {
					return err
				}
			}
			return err
		}
		ledger = existing.ForInputs(left.Source, seed)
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
		return fmt.Errorf("EF172 Go and JavaScript disagree on %d law observations; a cross-target disagreement refutes the suite, and it stands on both targets until an agreeing run on the same inputs or a changed source digest", len(disagreements))
	}
	return failed
}
