package main

import "testing"

// TestRetiredRenamesOnlyTheStdImport: retired renames a name that a
// declaration of the imported package retires (`// ergo:was Old`),
// reached under the import's own name or an alias, and leaves the same
// selector on another package and a second run alone. Mutants
// (testdata/mutants.json): retired-any-qualifier, retired-skips-alias.
func TestRetiredRenamesOnlyTheStdImport(t *testing.T) {
	pkgs := map[string]map[string]string{
		"actor": {"a.ergo": "// DynamicSupervisor supervises.\n// ergo:was ScopedSupervisor\ntype DynamicSupervisor[R] { f func() needs R }\n\n// ChildSpec is a child.\n// ergo:was ScopedChildSpec\ntype ChildSpec[R] { f func() needs R }\n\n// Children lists.\n// ergo:was ScopedChildren\nfunc Children[R](s DynamicSupervisor[R]) int { 0 }\n"},
		"other": {"o.ergo": "func ScopedChildren(x int) int { x }\n"},
	}
	load := func(path string) map[string]string { return pkgs[path] }
	const src = "import actor\nimport sup actor\nimport other\n\nfunc f(a actor.ScopedSupervisor[int], b sup.ScopedChildSpec[int]) {\n\tlet _ = actor.ScopedChildren(a)\n\tlet _ = other.ScopedChildren(a)\n}\n"
	const want = "import actor\nimport sup actor\nimport other\n\nfunc f(a actor.DynamicSupervisor[int], b sup.ChildSpec[int]) {\n\tlet _ = actor.Children(a)\n\tlet _ = other.ScopedChildren(a)\n}\n"
	got, n, err := retired(src, load)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || n != 3 {
		t.Fatalf("renamed %d:\n%s\nwant 3:\n%s", n, got, want)
	}
	again, n, err := retired(got, load)
	if err != nil || n != 0 || again != got {
		t.Fatalf("a second run renamed %d (%v):\n%s", n, err, again)
	}
}
