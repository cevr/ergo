package main

// Law receipts and cross-target comparison (spike #125 prototype).

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"effra.local/prototype/internal/compiler"
	"effra.local/prototype/internal/receipt"
)

func lawReceiptPath(source receipt.Location, target string) string {
	return filepath.Join("dist", sourceBase(source.String())+".laws."+target+".json")
}

func lawRootSeed() string {
	if seed := os.Getenv("EFFRA_LAW_SEED"); seed != "" {
		return seed
	}
	return "0"
}

func writeLawReceipts(source receipt.Location, r *compiler.Result, raw any) error {
	laws, err := compiler.DecodeLawReceipts(raw)
	if err != nil {
		return fmt.Errorf("law report: %w", err)
	}
	data, err := json.MarshalIndent(compiler.LawReceipts{SchemaVersion: 1, Revision: r.Revision, Source: r.UserSourceDigest(), Target: r.Target, RootSeed: lawRootSeed(), Laws: laws}, "", "  ")
	if err != nil {
		return err
	}
	path := lawReceiptPath(source, r.Target)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return writeChanged(path, append(data, '\n'))
}

func readLawReceipts(source receipt.Location, target string) *compiler.LawReceipts {
	data, err := os.ReadFile(lawReceiptPath(source, target))
	if err != nil {
		return nil
	}
	var out compiler.LawReceipts
	if json.Unmarshal(data, &out) != nil {
		return nil
	}
	return &out
}

// runTestsBothTargets runs the suite on Go and on JavaScript and compares
// the law receipts. A disagreement is a refutation (EF172).
func runTestsBothTargets(source receipt.Location, opts options) error {
	var failed error
	for _, target := range []string{"go", "js"} {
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
	left, right := readLawReceipts(source, "go"), readLawReceipts(source, "js")
	if left == nil || right == nil {
		return fmt.Errorf("law receipts missing for a target")
	}
	disagreements := compiler.CompareLawReceipts(*left, *right)
	if disagreements == nil {
		disagreements = []string{}
	}
	if err := printJSON(map[string]any{"schemaVersion": 1, "lawComparison": map[string]any{"source": left.Source, "rootSeed": left.RootSeed, "laws": len(left.Laws), "agree": len(disagreements) == 0, "disagreements": disagreements}}); err != nil {
		return err
	}
	if len(disagreements) > 0 {
		return fmt.Errorf("EF172 Go and JavaScript disagree on %d law observations; a cross-target disagreement refutes the suite", len(disagreements))
	}
	return failed
}
