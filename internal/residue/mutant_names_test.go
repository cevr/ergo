package residue

import (
	"slices"
	"testing"
)

// TestMutantNameRule pins the reading of a comment: a name on the line
// after the word, a list, a prefix, and prose that is no name. It catches
// mn-lines-unjoined and mn-prefix-unread (this package's ledger), which
// the checkout alone does not: no comment of the tree needs them today.
func TestMutantNameRule(t *testing.T) {
	src := "package p\n\n// TestA holds. Mutants it catches:\n// aa-one, bb-two* and\n// cc-three. Not a name: dd-four.\nfunc TestA(t *testing.T) {}\n\n// mutant ee-five;\n// ff-six is prose.\nfunc TestB() {}\n"
	var got []string
	for _, n := range commentMutantNames(src) {
		got = append(got, n.name)
	}
	if want := []string{"aa-one", "bb-two*", "cc-three", "ee-five"}; !slices.Equal(got, want) {
		t.Fatalf("names %v, want %v", got, want)
	}
	rows := map[string]bool{"bb-two-x": true}
	if !isLedgerRow("bb-two*", rows) || isLedgerRow("bb-three*", rows) || isLedgerRow("bb-two", rows) {
		t.Fatal("a trailing * names the rows with that prefix, and only it")
	}
}
