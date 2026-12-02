package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestLeanClosureIsAllowed is the lean command's guard: its build closure
// holds only the std packages and compiler "import go" sites lean.allow
// lists, and every line of lean.allow is still held (a cut edge leaves the
// list). It reads the repository's sources in process.
func TestLeanClosureIsAllowed(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Of(repo, "compiler/cmd/ergo-nb2")
	if err != nil {
		t.Fatal(err)
	}
	text, err := os.ReadFile("lean.allow")
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{}
	for _, line := range strings.Split(string(text), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			allowed[line] = true
		}
	}
	var held []string
	for _, p := range c.OfKind("std") {
		held = append(held, "std "+p)
	}
	for _, g := range c.GoImports("compiler") {
		held = append(held, "go "+g)
	}
	for _, h := range held {
		if !allowed[h] {
			p := h[strings.Index(h, " ")+1:]
			if i := strings.Index(p, "/"); strings.HasPrefix(h, "go ") && i >= 0 {
				p = p[:strings.LastIndex(p[:strings.Index(p, ":")], "/")]
			}
			chain := ""
			if pkg, ok := c.Pkg(p); ok {
				chain = strings.Join(pkg.Chain, " -> ")
			}
			t.Errorf("lean closure gained %q (%s): cut the edge, or list it in scripts/nb2closure/lean.allow", h, chain)
		}
	}
	for a := range allowed {
		if !slices.Contains(held, a) {
			t.Errorf("lean.allow lists %q, which the closure no longer holds: remove the line", a)
		}
	}
}

// TestLeanClosureTableIsFresh guards scripts/nb2closure/lean.funcs against
// drift: ergo-nb2 self reads this checked-in table for its build-closure
// headline so there is one source of truth for the lean build closure.
func TestLeanClosureTableIsFresh(t *testing.T) {
	repo, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Of(repo, "compiler/cmd/ergo-nb2")
	if err != nil {
		t.Fatal(err)
	}
	want := FuncsTable(c)
	got, err := os.ReadFile("lean.funcs")
	if err != nil {
		t.Fatalf("read lean.funcs: %v (run: go run ./scripts/nb2closure -write-lean)", err)
	}
	if string(got) != want {
		t.Fatalf("scripts/nb2closure/lean.funcs is stale (regenerate with: go run ./scripts/nb2closure -write-lean)")
	}
}
