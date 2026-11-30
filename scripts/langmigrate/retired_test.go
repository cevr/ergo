package main

import "testing"

// TestRetiredRenamesOnlyTheStdImport: retired renames a retired name
// reached through the std package's import, under its own name or an
// alias, and leaves the same selector on another package and a second
// run alone. Mutants (testdata/mutants.json): retired-any-qualifier,
// retired-skips-alias.
func TestRetiredRenamesOnlyTheStdImport(t *testing.T) {
	const src = "import actor\nimport sup actor\nimport other\n\nfunc f(a actor.ScopedSupervisor[int], b sup.ScopedChildSpec[int]) {\n\tlet _ = actor.ScopedChildren(a)\n\tlet _ = other.ScopedChildren(a)\n}\n"
	const want = "import actor\nimport sup actor\nimport other\n\nfunc f(a actor.DynamicSupervisor[int], b sup.ChildSpec[int]) {\n\tlet _ = actor.Children(a)\n\tlet _ = other.ScopedChildren(a)\n}\n"
	got, n, err := retired(src)
	if err != nil {
		t.Fatal(err)
	}
	if got != want || n != 3 {
		t.Fatalf("renamed %d:\n%s\nwant 3:\n%s", n, got, want)
	}
	again, n, err := retired(got)
	if err != nil || n != 0 || again != got {
		t.Fatalf("a second run renamed %d (%v):\n%s", n, err, again)
	}
}
