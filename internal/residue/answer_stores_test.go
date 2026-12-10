package residue

import "testing"

// TestAnswerStoreRows pins the answer store table's rows on fixed text, so
// a copy of the checkout with the row check removed is judged without the
// repository's own table.
//
// Mutant (testdata/mutants.json): residue-answer-stores-row-not-required.
func TestAnswerStoreRows(t *testing.T) {
	table := "law verdicts\t`cmd/ergo/test.go`\tthe run's label\tnone\n" +
		"warm answers\t`cmd/ergo/warm.go`\tthe warm key\tno lookup\n"
	for _, c := range []struct {
		stores   []string
		problems int
		name     string
	}{
		{[]string{"cmd/ergo/test.go", "cmd/ergo/warm.go"}, 0, "every store named"},
		{[]string{"cmd/ergo/test.go"}, 0, "one store's row read"},
		{[]string{"cmd/ergo/test.go", "cmd/ergo/new.go"}, 1, "a store with no row"},
		{[]string{"cmd/ergo/warm.go", "internal/store/store.go"}, 1, "a store named by no row"},
		{[]string{"cmd/ergo/test"}, 1, "a name the row only prefixes"},
	} {
		if got := answerStoreRowsProblems(table, c.stores); len(got) != c.problems {
			t.Errorf("%s: %v, want %d problems", c.name, got, c.problems)
		}
	}
}
