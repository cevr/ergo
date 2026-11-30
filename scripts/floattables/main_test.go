package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// TestPow10IsCurrent holds the checked-in pow10.ergo to Render, so a
// generator change and a table edited by hand are both caught. Mutant
// sft-pow10-lo-ones-complement (each low word off by one) gives other
// bytes; a seeded law reads few of the 696 powers, and a lo off by one
// changes a rounding only on rare inputs.
func TestPow10IsCurrent(t *testing.T) {
	have, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(out)))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(have, Render()) {
		t.Fatal("pow10.ergo is stale: run go run ./scripts/floattables")
	}
}
