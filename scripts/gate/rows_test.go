package main

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"
)

// rowsSeedVariable replays one seed of TestChangedRowsAreTheEditedRows.
const rowsSeedVariable = "ERGO_GATE_ROWS_SEED"

// The round tier judges the ledger rows a change added or edited
// (changedRows): a seeded property against a model. Each seed writes two
// ledgers at the base, then edits them at random: a row's text changed, a
// row added, a row deleted, the rows reordered, the about text changed,
// the env changed, the file reindented, the ledger deleted or new. The
// model names the rows to judge: those added or edited, every row of a
// ledger whose env moved or that is new, none of a deleted ledger. A
// failing seed prints both ledgers' texts and the replay command.
//
// Mutants (testdata/mutants.json): rows-edit-ignored, rows-env-ignored,
// rows-reindent-judges, rows-any-json.
func TestChangedRowsAreTheEditedRows(t *testing.T) {
	seeds, first := 300, 0
	if s := os.Getenv(rowsSeedVariable); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil {
			t.Fatalf("%s=%q: %v", rowsSeedVariable, s, err)
		}
		first, seeds = n, 1
	}
	for seed := first; seed < first+seeds; seed++ {
		r := rand.New(rand.NewPCG(uint64(seed), 11))
		var changes []fileChange
		var wantLedgers, wantNames []string
		for _, dir := range []string{"a", "b"} {
			p := dir + "/testdata/" + ledgerFile
			old := newModelLedger(r, dir)
			now := old.clone()
			want := map[string]bool{}
			was, is := true, true
			for range 1 + r.IntN(4) {
				switch r.IntN(9) {
				case 0: // a row's text changes
					if len(now.Mutants) > 0 {
						k := r.IntN(len(now.Mutants))
						now.Mutants[k].To += "x"
						want[now.Mutants[k].Name] = true
					}
				case 1: // a row is added
					row := modelRow{Name: fmt.Sprintf("%s-new%d", dir, r.IntN(1000)), To: "t"}
					if !slices.ContainsFunc(now.Mutants, func(m modelRow) bool { return m.Name == row.Name }) {
						now.Mutants = append(now.Mutants, row)
						want[row.Name] = true
					}
				case 2: // a row is deleted
					if len(now.Mutants) > 0 {
						k := r.IntN(len(now.Mutants))
						delete(want, now.Mutants[k].Name)
						now.Mutants = slices.Delete(now.Mutants, k, k+1)
					}
				case 3:
					r.Shuffle(len(now.Mutants), func(i, j int) { now.Mutants[i], now.Mutants[j] = now.Mutants[j], now.Mutants[i] })
				case 4:
					now.About += " more"
				case 5:
					now.Env = append(slices.Clone(now.Env), fmt.Sprintf("V%d=1", r.IntN(9)))
				case 6:
					now.indent = !now.indent
				case 7:
					was = false // the ledger is new since the base
				case 8:
					is = false // the ledger is deleted
				}
			}
			if !is {
				want = map[string]bool{}
			} else if !was || !slices.Equal(old.Env, now.Env) {
				for _, m := range now.Mutants {
					want[m.Name] = true
				}
			}
			c := fileChange{Path: p, Old: old.text(), New: now.text(), Was: was, Is: is}
			if !is {
				c.New = nil
			}
			if !was {
				c.Old = nil
			}
			changes = append(changes, c)
			if len(want) > 0 {
				wantLedgers = append(wantLedgers, p)
			}
			for n := range want {
				wantNames = append(wantNames, n)
			}
		}
		// A file that is no ledger is never one.
		changes = append(changes, fileChange{Path: "a/testdata/notes.json", New: []byte(`{"mutants":[{"name":"z"}]}`), Is: true})
		slices.Sort(wantNames)
		ledgers, names := changedRows(changes)
		if !slices.Equal(ledgers, wantLedgers) || !slices.Equal(names, wantNames) {
			t.Errorf("seed %d (replay: %s=%d): changedRows = %v %v; model %v %v", seed, rowsSeedVariable, seed, ledgers, names, wantLedgers, wantNames)
			for _, c := range changes {
				t.Logf("%s (was %v, is %v)\nbase: %s\nnow:  %s", c.Path, c.Was, c.Is, c.Old, c.New)
			}
			return
		}
	}
}

type modelRow struct {
	Name string `json:"name"`
	To   string `json:"to"`
}

type modelLedger struct {
	About   string     `json:"about"`
	Env     []string   `json:"env,omitempty"`
	Mutants []modelRow `json:"mutants"`
	indent  bool
}

func newModelLedger(r *rand.Rand, dir string) modelLedger {
	l := modelLedger{About: "rows of " + dir, indent: r.IntN(2) == 0}
	if r.IntN(2) == 0 {
		l.Env = []string{"E=1"}
	}
	for i := range r.IntN(5) {
		l.Mutants = append(l.Mutants, modelRow{Name: fmt.Sprintf("%s-r%d", dir, i), To: strconv.Itoa(r.IntN(100))})
	}
	return l
}

func (l modelLedger) clone() modelLedger {
	l.Env, l.Mutants = slices.Clone(l.Env), slices.Clone(l.Mutants)
	return l
}

func (l modelLedger) text() []byte {
	if l.indent {
		b, _ := json.MarshalIndent(l, "", "  ")
		return b
	}
	b, _ := json.Marshal(l)
	return b
}
