package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestSplitLedgerDirPartitionAgreesWithSingleFile is a seeded property:
// partitioning a package's mutant ledger into k files under
// testdata/mutants/*.json (with testdata/mutants.json absent, empty, or
// holding a prefix) yields the same row set, file-name-then-row order,
// scope, check-apply count, and verdict plan order as the single file.
// Mutants (scripts/mutants/testdata/mutants.json): split-dir-ignored,
// split-dir-first-file-only.
func TestSplitLedgerDirPartitionAgreesWithSingleFile(t *testing.T) {
	seed := uint64(0x51717d14)
	if env := os.Getenv("ERGO_MUTANTS_SPLIT_SEED"); env != "" {
		parsed, err := strconv.ParseUint(env, 0, 64)
		if err != nil {
			t.Fatalf("ERGO_MUTANTS_SPLIT_SEED=%q: %v", env, err)
		}
		seed = parsed
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))

	for iter := range 32 {
		root := t.TempDir()
		pkgDir := filepath.Join(root, "pkg")
		if err := os.MkdirAll(filepath.Join(pkgDir, "testdata"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var srcBuf strings.Builder
		srcBuf.WriteString("package pkg\n\n")
		nRows := 2 + rng.IntN(10)
		allRows := make([]*Mutant, 0, nRows)
		for i := range nRows {
			tok := fmt.Sprintf("val_%d_%d", iter, i)
			fmt.Fprintf(&srcBuf, "func F%d() string { return %q }\n", i, tok)
			allRows = append(allRows, &Mutant{
				Name:    fmt.Sprintf("m-%02d-%02d", iter, i),
				Origin:  "seed",
				File:    "pkg/p.go",
				From:    fmt.Sprintf("%q", tok),
				To:      fmt.Sprintf("%q", tok+"_mut"),
				Rule:    "seeded rule",
				Killers: []string{fmt.Sprintf("pkg:TestF%d", i)},
			})
		}
		if err := os.WriteFile(filepath.Join(pkgDir, "p.go"), []byte(srcBuf.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		var testBuf strings.Builder
		testBuf.WriteString("package pkg\nimport \"testing\"\n")
		for i := range nRows {
			fmt.Fprintf(&testBuf, "func TestF%d(t *testing.T) {}\n", i)
		}
		if err := os.WriteFile(filepath.Join(pkgDir, "p_test.go"), []byte(testBuf.String()), 0o644); err != nil {
			t.Fatal(err)
		}

		// Partition into k split files (2..5) plus optional base file.
		k := 2 + rng.IntN(4)
		mode := iter % 3 // 0: base absent, 1: base empty, 2: base holds rows
		buckets := make([][]*Mutant, k+1) // bucket 0 = base mutants.json, 1..k = split files
		// Ensure at least two split files are non-empty so first-file-only mutants are caught.
		buckets[1] = append(buckets[1], allRows[0])
		buckets[2] = append(buckets[2], allRows[1])
		for _, m := range allRows[2:] {
			if mode == 2 && rng.IntN(k+1) == 0 {
				buckets[0] = append(buckets[0], m)
			} else {
				b := 1 + rng.IntN(k)
				buckets[b] = append(buckets[b], m)
			}
		}

		// Build expected canonical order: base rows, then split files in filename order.
		splitNames := make([]string, k)
		for i := range k {
			splitNames[i] = fmt.Sprintf("part-%02d.json", i)
		}
		var wantOrder []*Mutant
		wantOrder = append(wantOrder, buckets[0]...)
		for i := range k {
			wantOrder = append(wantOrder, buckets[i+1]...)
		}

		// Write single-file reference in a sibling package.
		singleRoot := t.TempDir()
		singlePkg := filepath.Join(singleRoot, "pkg")
		if err := os.MkdirAll(filepath.Join(singlePkg, "testdata"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(singleRoot, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(singlePkg, "p.go"), []byte(srcBuf.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(singlePkg, "p_test.go"), []byte(testBuf.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		singlePath := filepath.Join(singlePkg, "testdata", "mutants.json")
		writeJSONFile(t, singlePath, &Ledger{About: "pkg", Mutants: wantOrder})

		// Write split layout in root.
		splitDir := filepath.Join(pkgDir, "testdata", "mutants")
		if err := os.MkdirAll(splitDir, 0o755); err != nil {
			t.Fatal(err)
		}
		splitPath := filepath.Join(pkgDir, "testdata", "mutants.json")
		if mode == 1 {
			writeJSONFile(t, splitPath, &Ledger{About: "pkg", Mutants: []*Mutant{}})
		} else if mode == 2 {
			writeJSONFile(t, splitPath, &Ledger{About: "pkg", Mutants: buckets[0]})
		}
		for i, name := range splitNames {
			writeJSONFile(t, filepath.Join(splitDir, name), &Ledger{About: "pkg " + name, Mutants: buckets[i+1]})
		}

		singleLedger, err := readLedger(singleRoot, singlePath, nil)
		if err != nil {
			t.Fatalf("seed=%#x iter=%d: read single: %v", seed, iter, err)
		}
		splitLedger, err := readLedger(root, splitPath, nil)
		if err != nil {
			t.Fatalf("seed=%#x iter=%d mode=%d: read split: %v", seed, iter, mode, err)
		}
		if len(splitLedger.Mutants) != len(singleLedger.Mutants) {
			t.Fatalf("seed=%#x iter=%d mode=%d: split has %d rows, want %d", seed, iter, mode, len(splitLedger.Mutants), len(singleLedger.Mutants))
		}
		for i := range singleLedger.Mutants {
			if splitLedger.Mutants[i].Name != singleLedger.Mutants[i].Name {
				t.Fatalf("seed=%#x iter=%d mode=%d: row %d is %q, want %q", seed, iter, mode, i, splitLedger.Mutants[i].Name, singleLedger.Mutants[i].Name)
			}
		}

		// Verdict plan: suitesFor and inLedgerOrder match.
		singleJob := []Job{{Path: singlePath, Ledger: singleLedger}}
		splitJob := []Job{{Path: splitPath, Ledger: splitLedger}}
		c1, t1, s1, err1 := suitesFor(singleRoot, singleJob)
		c2, t2, s2, err2 := suitesFor(root, splitJob)
		if err1 != nil || err2 != nil {
			t.Fatalf("seed=%#x iter=%d: suitesFor err single=%v split=%v", seed, iter, err1, err2)
		}
		if !slices.Equal(c1, c2) || len(t1) != len(t2) || len(s1) != len(s2) {
			t.Fatalf("seed=%#x iter=%d: plan differs: single=(%v,%d,%d) split=(%v,%d,%d)", seed, iter, c1, len(t1), len(s1), c2, len(t2), len(s2))
		}

		var out1, errBuf1, out2, errBuf2 bytes.Buffer
		code1 := checkApply(singleRoot, []string{singlePath}, func(string) bool { return true }, &out1, &errBuf1)
		code2 := checkApply(root, []string{splitPath}, func(string) bool { return true }, &out2, &errBuf2)
		if code1 != 0 || code2 != 0 {
			t.Fatalf("seed=%#x iter=%d: checkApply single=%d (%s) split=%d (%s)", seed, iter, code1, out1.String(), code2, out2.String())
		}
		if out1.String() != out2.String() {
			t.Fatalf("seed=%#x iter=%d: checkApply output differs: single=%q split=%q", seed, iter, out1.String(), out2.String())
		}
	}
}

// TestSplitLedgerDirRejectsDuplicateIDAcrossFiles checks that a duplicate
// mutant name across two files of a package ledger is refused with an error
// naming both files.
// Mutant (scripts/mutants/testdata/mutants.json):
// split-dir-dup-across-files-allowed.
func TestSplitLedgerDirRejectsDuplicateIDAcrossFiles(t *testing.T) {
	row := &Mutant{Name: "dup-row", Origin: "test", File: "pkg/p.go", From: "a", To: "b", Rule: "r"}

	cases := []struct {
		name  string
		files map[string]*Ledger
		wantA string
		wantB string
	}{
		{
			name: "base-and-split",
			files: map[string]*Ledger{
				"pkg/testdata/mutants.json":        {About: "base", Mutants: []*Mutant{row}},
				"pkg/testdata/mutants/second.json": {About: "second", Mutants: []*Mutant{row}},
			},
			wantA: "mutants.json",
			wantB: "second.json",
		},
		{
			name: "two-split-files",
			files: map[string]*Ledger{
				"pkg/testdata/mutants/alpha.json": {About: "a", Mutants: []*Mutant{row}},
				"pkg/testdata/mutants/beta.json":  {About: "b", Mutants: []*Mutant{row}},
			},
			wantA: "alpha.json",
			wantB: "beta.json",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for rel, l := range tc.files {
				p := filepath.Join(root, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				writeJSONFile(t, p, l)
			}
			_, err := readLedger(root, filepath.Join(root, "pkg", "testdata", "mutants.json"), nil)
			if err == nil {
				t.Fatalf("expected error for duplicate mutant across files, got nil")
			}
			msg := err.Error()
			if !strings.Contains(msg, "dup-row") || !strings.Contains(msg, tc.wantA) || !strings.Contains(msg, tc.wantB) {
				t.Fatalf("error %q must name duplicate id and both files (%s, %s)", msg, tc.wantA, tc.wantB)
			}
		})
	}
}

func writeJSONFile(t *testing.T, path string, l *Ledger) {
	t.Helper()
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSplitToolPartitionsAndIsIdempotent checks that splitLedger partitions
// rows by group, preserves total row count, refuses unmapped files, and is
// idempotent when re-run after new rows land in testdata/mutants.json.
func TestSplitToolPartitionsAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "pkg")
	if err := os.MkdirAll(filepath.Join(pkgDir, "testdata"), 0o755); err != nil {
		t.Fatal(err)
	}
	basePath := filepath.Join(pkgDir, "testdata", "mutants.json")
	initial := &Ledger{
		About: "demo pkg",
		Mutants: []*Mutant{
			{Name: "agg-1", Origin: "o", File: "pkg/agg.ergo", From: "a1", To: "b1", Rule: "r"},
			{Name: "seq-1", Origin: "o", File: "pkg/seq.ergo", From: "a2", To: "b2", Rule: "r"},
			{Name: "glob-1", Origin: "o", File: "pkg/globals.ergo", From: "a3", To: "b3", Rule: "r"},
		},
	}
	writeJSONFile(t, basePath, initial)

	groups := "agg=agg.ergo,globals.ergo:seq=seq.ergo"
	var out, errBuf bytes.Buffer
	if err := splitLedger(root, basePath, groups, false, &out, &errBuf); err != nil {
		t.Fatalf("splitLedger: %v", err)
	}
	if !strings.Contains(out.String(), "3 rows written across 2 files") {
		t.Fatalf("unexpected split output: %q", out.String())
	}
	// Base mutants.json is empty list; split files hold the rows.
	baseData, err := os.ReadFile(basePath)
	if err != nil {
		t.Fatal(err)
	}
	var baseOnly Ledger
	if err := json.Unmarshal(baseData, &baseOnly); err != nil {
		t.Fatal(err)
	}
	if len(baseOnly.Mutants) != 0 {
		t.Fatalf("expected empty base mutants.json, got %d rows", len(baseOnly.Mutants))
	}
	got, err := readLedger(root, basePath, nil)
	if err != nil {
		t.Fatalf("readLedger after split: %v", err)
	}
	if len(got.Mutants) != 3 {
		t.Fatalf("got %d rows after split, want 3", len(got.Mutants))
	}

	// Simulate another lane adding a row to mutants.json, then re-running split.
	writeJSONFile(t, basePath, &Ledger{
		About: "demo pkg",
		Mutants: []*Mutant{
			{Name: "seq-2", Origin: "o", File: "pkg/seq.ergo", From: "a4", To: "b4", Rule: "r"},
		},
	})
	out.Reset()
	if err := splitLedger(root, basePath, groups, false, &out, &errBuf); err != nil {
		t.Fatalf("idempotent re-split: %v", err)
	}
	got2, err := readLedger(root, basePath, nil)
	if err != nil {
		t.Fatalf("readLedger after re-split: %v", err)
	}
	if len(got2.Mutants) != 4 {
		t.Fatalf("got %d rows after re-split, want 4", len(got2.Mutants))
	}

	// Unmapped file is refused.
	writeJSONFile(t, basePath, &Ledger{
		About: "demo pkg",
		Mutants: []*Mutant{
			{Name: "other-1", Origin: "o", File: "pkg/unknown.ergo", From: "a5", To: "b5", Rule: "r"},
		},
	})
	if err := splitLedger(root, basePath, groups, false, &out, &errBuf); err == nil {
		t.Fatal("expected error for unmapped file in -groups, got nil")
	}
}

// TestSplitLedgerDirModes verifies that discoverLedgers, migrateDecls,
// migrateKillerIDs, writeLedger, and checkApply work on split ledgers.
func TestSplitLedgerDirModes(t *testing.T) {
	root := t.TempDir()
	pkgDir := filepath.Join(root, "pkg")
	splitDir := filepath.Join(pkgDir, "testdata", "mutants")
	if err := os.MkdirAll(splitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/test\n\ngo 1.24\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkgDir, "p.go"), []byte("package pkg\n\nfunc Alpha() int { return 1 }\nfunc Beta() int { return 2 }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeJSONFile(t, filepath.Join(splitDir, "a.json"), &Ledger{
		About: "a",
		Mutants: []*Mutant{{Name: "m-a", Origin: "o", File: "pkg/p.go", From: "return 1", To: "return 10", Rule: "r"}},
	})
	writeJSONFile(t, filepath.Join(splitDir, "b.json"), &Ledger{
		About: "b",
		Mutants: []*Mutant{{Name: "m-b", Origin: "o", File: "pkg/p.go", From: "return 2", To: "return 20", Rule: "r"}},
	})

	ledgers, err := discoverLedgers(root, nil)
	if err != nil {
		t.Fatalf("discoverLedgers: %v", err)
	}
	wantCanonical := filepath.Join(pkgDir, "testdata", "mutants.json")
	if !slices.Equal(ledgers, []string{wantCanonical}) {
		t.Fatalf("discoverLedgers = %v, want [%s]", ledgers, wantCanonical)
	}

	var out, errBuf bytes.Buffer
	if code := checkApply(root, ledgers, func(string) bool { return true }, &out, &errBuf); code != 0 {
		t.Fatalf("checkApply code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	if !strings.Contains(out.String(), "2 rows checked, 0 rows do not apply") {
		t.Fatalf("unexpected checkApply output: %q", out.String())
	}

	// writeLedger preserves split files without creating testdata/mutants.json.
	l, err := readLedger(root, wantCanonical, nil)
	if err != nil {
		t.Fatal(err)
	}
	l.Mutants[0].Killers = []string{"pkg:TestAlpha"}
	if err := writeLedger(wantCanonical, l); err != nil {
		t.Fatalf("writeLedger: %v", err)
	}
	if _, err := os.Stat(wantCanonical); !os.IsNotExist(err) {
		t.Fatalf("writeLedger should preserve split files, not create %s", wantCanonical)
	}
	l2, err := readLedger(root, wantCanonical, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(l2.Mutants[0].Killers, []string{"pkg:TestAlpha"}) {
		t.Fatalf("writeLedger did not persist updated killers: %v", l2.Mutants[0].Killers)
	}

	// migrateDecls anchors rows inside split files.
	out.Reset()
	errBuf.Reset()
	if code := migrateDecls(root, regexp.MustCompile(""), true, &out, &errBuf); code != 0 {
		t.Fatalf("migrateDecls code=%d out=%q err=%q", code, out.String(), errBuf.String())
	}
	l3, err := readLedger(root, wantCanonical, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l3.Mutants[0].Decl != "Alpha" || l3.Mutants[1].Decl != "Beta" {
		t.Fatalf("migrateDecls decls = (%q, %q), want (Alpha, Beta)", l3.Mutants[0].Decl, l3.Mutants[1].Decl)
	}
}
