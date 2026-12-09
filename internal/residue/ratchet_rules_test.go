package residue

import (
	"slices"
	"strings"
	"testing"
)

// TestNoNewBareNumberRatchetOrCountNamedTest tests the rule behind
// NoNewBareNumberRatchetOrCountNamedTest on planted ratchets and test names:
// legacy ceremony ratchets permit ceiling N, structural ratchets require sorted
// line-number-free site lines and refuse ceiling N, goshare.ratchet requires
// sorted class counts, and count-named test/law declarations are refused.
// Mutants: residue-new-bare-number-ratchet, residue-count-named-test-allowed.
func TestNoNewBareNumberRatchetOrCountNamedTest(t *testing.T) {
	// Legacy 4 ceremony ratchets permit ceiling N.
	for _, name := range []string{"one-field-key.ratchet", "case-commas.ratchet", "compact-catch.ratchet", "redundant-type-args.ratchet"} {
		if p := ratchetFileProblems(name, "ceiling 42\n"); len(p) != 0 {
			t.Errorf("%s: expected legacy ceremony ratchet to pass, got %v", name, p)
		}
	}

	// New or structural ratchets refuse ceiling N and bare numbers.
	for _, tc := range []struct {
		name string
		file string
		src  string
		want string
	}{
		{"new bare ceiling", "new-rule.ratchet", "ceiling 5\n", "bare-number ratchet"},
		{"structural ceiling", "concept-file-names.ratchet", "ceiling 4\n", "bare-number ratchet"},
		{"bare number", "orphan-package.ratchet", "3\n", "bare-number ratchet"},
		{"unsorted sites", "with-at-entry.ratchet", "site z/b.ergo:F\nsite a/a.ergo:G\n", "out of sorted order"},
		{"duplicate site", "with-at-entry.ratchet", "site a/a.ergo:G\nsite a/a.ergo:G\n", "out of sorted order or duplicated"},
		{"line number in site", "with-at-entry.ratchet", "site a/a.ergo:42\n", "line number"},
		{"goshare unsorted", "internal/stage0/stdlib/testdata/goshare.ratchet", "provider\t10\nhost\t20\n", "out of sorted order"},
		{"goshare bad format", "internal/stage0/stdlib/testdata/goshare.ratchet", "ceiling 10\n", "bare-number ratchet"},
	} {
		probs := ratchetFileProblems(tc.file, tc.src)
		if !slices.ContainsFunc(probs, func(s string) bool { return strings.Contains(s, tc.want) }) {
			t.Errorf("%s: got %v, want problem containing %q", tc.name, probs, tc.want)
		}
	}

	// Valid structural and goshare ratchets pass.
	if p := ratchetFileProblems("with-at-entry.ratchet", "site a/a.ergo:Run\nsite b/b.ergo:Serve\n"); len(p) != 0 {
		t.Errorf("valid sorted site ratchet refused: %v", p)
	}
	if p := ratchetFileProblems("orphan-package.ratchet", ""); len(p) != 0 {
		t.Errorf("valid empty structural ratchet refused: %v", p)
	}
	if p := ratchetFileProblems("internal/stage0/stdlib/testdata/goshare.ratchet", "computation\t46\nhost\t112\n"); len(p) != 0 {
		t.Errorf("valid goshare.ratchet refused: %v", p)
	}

	// Count-named tests and laws are refused; invariant-named tests pass.
	if p := countNamedTestProblems("compiler/lint/registry.ergo", "test RegistryHasAll72BuiltinsAnd7Presets { assert true }\n"); len(p) == 0 {
		t.Error("expected count-named ergo test to be refused")
	}
	if p := countNamedTestProblems("pkg/x.ergo", "law Holds10Cases(x int) { x == x }\n"); len(p) == 0 {
		t.Error("expected count-named ergo law to be refused")
	}
	if p := countNamedTestProblems("pkg/x_test.go", "package p\nimport \"testing\"\nfunc TestHas12Rules(t *testing.T) {}\n"); len(p) == 0 {
		t.Error("expected count-named Go test to be refused")
	}
	if p := countNamedTestProblems("compiler/lint/registry.ergo", "test RegistryBuiltinsAndPresetsAreConsistent { assert true }\n"); len(p) != 0 {
		t.Errorf("invariant-named ergo test refused: %v", p)
	}
	if p := countNamedTestProblems("compiler/format/rules.ergo", "test R15Laws { assert true }\n"); len(p) != 0 {
		t.Errorf("rule-numbered formatter test R15Laws refused: %v", p)
	}
	if p := countNamedTestProblems("pkg/x_test.go", "package p\nimport \"testing\"\nfunc TestUTF16AndBase64Agree(t *testing.T) {}\n"); len(p) != 0 {
		t.Errorf("width/encoding-named Go test refused: %v", p)
	}
	if p := countNamedTestProblems("cmd/ergo/format_process_test.go", "package main\nimport \"testing\"\nfunc TestFmtFormatsMoreThan100Files(t *testing.T) {}\n"); len(p) != 0 {
		t.Errorf("threshold-named Go test refused: %v", p)
	}
}
