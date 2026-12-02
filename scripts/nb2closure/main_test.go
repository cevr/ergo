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

// TestFuncsTableFixture checks the declaration-reach rule (exported/main
// seeds, unexported-type methods, test/law exclusion, test-only import
// exclusion) on a small synthetic fixture matching backend.BuildClosureOf.
func TestFuncsTableFixture(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, src string) {
		t.Helper()
		full := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("compiler/app/main.ergo", strings.Join([]string{
		"import compiler/used",
		"import compiler/testonly",
		"type box { n int }",
		"func val(b box) int { b.n }",
		"func helper() int { val(box{n: used.Pub()}) }",
		"func testHelper() int { testonly.Only() }",
		"func main() int { helper() }",
		"test T { assert testHelper() == 1 }",
		"law L(x int) { testHelper() == 1 }",
	}, "\n")+"\n")
	write("compiler/used/used.ergo", "func Pub() int { priv() }\nfunc priv() int { 1 }\nfunc dead() int { 2 }\n")
	write("compiler/testonly/testonly.ergo", "func Only() int { 1 }\n")

	c, err := Of(dir, "compiler/app")
	if err != nil {
		t.Fatal(err)
	}
	got := FuncsTable(c)
	want := strings.Join([]string{
		"# Build closure of compiler/app",
		"# Packages: 2, Functions: 5",
		"pkg\tcompiler/app\tcompiler\t3",
		"fn\tcompiler/app\tval",
		"fn\tcompiler/app\thelper",
		"fn\tcompiler/app\tmain",
		"pkg\tcompiler/used\tcompiler\t2",
		"fn\tcompiler/used\tPub",
		"fn\tcompiler/used\tpriv",
		"",
	}, "\n")
	if got != want {
		t.Fatalf("FuncsTable mismatch:\ngot:\n%s\nwant:\n%s", got, want)
	}
}
