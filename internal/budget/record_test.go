package budget

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"testing"
)

// The recorded decisions (WORK-RUN-DECIDE): seeded scripts of joins and
// removes, played through this package's decision, with each step's takes
// and the head's Why, and the queue at the end. modules/work/run replays
// them through its Ergo decision (decide_test.ergo) and must give the same
// answers: this file is the Go reference's record, and it outlives the Go
// code (ERGO-BUDGET-REMOVE deletes decide.go and this test, and keeps the
// file).

type recEntry struct {
	ID     string `json:"id"`
	Pid    int    `json:"pid"`
	Width  int    `json:"width"`
	Memory int64  `json:"memory"`
	Crit   bool   `json:"crit"`
	Ticket int64  `json:"ticket"`
	Lane   string `json:"lane"`
	Key    string `json:"key"`
	Asked  int64  `json:"asked"`
	Cap    int64  `json:"cap"`
	Passed int    `json:"passed"`
}

type recPeak struct {
	Key  string `json:"key"`
	Peak int64  `json:"peak"`
}

type recStep struct {
	Join   bool     `json:"join"`
	Entry  recEntry `json:"entry"`
	Remove string   `json:"remove"`
	Took   []string `json:"took"`
	Why    string   `json:"why"`
}

type recState struct {
	Holders    []recEntry `json:"holders"`
	Waiters    []recEntry `json:"waiters"`
	NextTicket int64      `json:"nextTicket"`
}

type recCase struct {
	Cores    int       `json:"cores"`
	Memory   int64     `json:"memory"`
	Share    int       `json:"share"`
	Backfill int       `json:"backfill"`
	Measured bool      `json:"measured"`
	Peaks    []recPeak `json:"peaks"`
	Default  int64     `json:"default"`
	Steps    []recStep `json:"steps"`
	Final    recState  `json:"final"`
}

func toRec(e Entry) recEntry {
	return recEntry{e.ID, e.Pid, e.Width, e.Memory, e.Crit, e.Ticket, e.Lane, e.Key, e.Asked, e.Cap, e.Passed}
}

func recAll(es []Entry) []recEntry {
	out := make([]recEntry, 0, len(es))
	for _, e := range es {
		out = append(out, toRec(e))
	}
	return out
}

// recordedCases plays n seeded scripts through the decision.
func recordedCases(seed uint64, n int) []recCase {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	var cases []recCase
	for c := 0; c < n; c++ {
		rc := recCase{
			Cores:    1 + rng.IntN(8),
			Memory:   int64(rng.IntN(4)) << 30,
			Backfill: rng.IntN(4),
			Measured: rng.IntN(2) == 1,
			Default:  int64(1+rng.IntN(3)) * (256 << 20),
			Peaks:    []recPeak{},
			Steps:    []recStep{},
		}
		rc.Share = rng.IntN(rc.Cores + 1)
		peaks := map[string]int64{}
		for _, k := range []string{"k0", "k1", "k2"} {
			if rng.IntN(2) == 1 {
				p := int64(1+rng.IntN(8)) * (128 << 20)
				peaks[k] = p
				rc.Peaks = append(rc.Peaks, recPeak{k, p})
			}
		}
		r := Rules{Cores: rc.Cores, Memory: rc.Memory, Share: rc.Share, Backfill: rc.Backfill, Default: rc.Default}
		if rc.Measured {
			r.Peak = func(key string) int64 { return peaks[key] }
		}
		var s State
		var ids []string
		steps := 1 + rng.IntN(24)
		for i := 0; i < steps; i++ {
			var st recStep
			var took []string
			if len(ids) > 0 && rng.IntN(3) == 0 {
				id := ids[rng.IntN(len(ids))]
				st.Remove = id
				took = s.Remove(r, id)
			} else {
				e := Entry{
					ID:     fmt.Sprintf("r%d", i),
					Pid:    100 + i,
					Width:  1 + rng.IntN(4),
					Memory: int64(rng.IntN(5)) * (256 << 20),
					Crit:   rng.IntN(3) == 0,
					Lane:   fmt.Sprintf("lane%d", rng.IntN(3)),
					Key:    fmt.Sprintf("k%d", rng.IntN(4)),
					Asked:  int64(rng.IntN(3)) * (384 << 20),
				}
				if rng.IntN(2) == 0 {
					e.Asked = 0
				}
				ids = append(ids, e.ID)
				st.Join, st.Entry = true, toRec(e)
				took = s.Join(r, e)
			}
			if took == nil {
				took = []string{}
			}
			st.Took, st.Why = took, s.Why(r)
			rc.Steps = append(rc.Steps, st)
		}
		rc.Final = recState{recAll(s.Holders), recAll(s.Waiters), s.NextTicket}
		cases = append(cases, rc)
	}
	return cases
}

// TestDecisionsAreRecorded: modules/work/run/testdata/decisions/cases.json
// is this decision's record of 200 seeded scripts (seed 1); with
// ERGO_RECORD_DECISIONS=1 it is written again. The Ergo decision replays it
// (modules/work/run, test DecisionsAreTheRecorded). Mutant: any change to
// decide.go's answers makes the record stale here.
func TestDecisionsAreRecorded(t *testing.T) {
	// One case a line, so a diff of the record names the cases it changed.
	var got []byte
	for i, c := range recordedCases(1, 200) {
		line, err := json.Marshal(c)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			got = append(got, '[')
		} else {
			got = append(got, ",\n"...)
		}
		got = append(got, line...)
	}
	got = append(got, "]\n"...)
	path := filepath.Join("..", "..", "modules", "work", "run", "testdata", "decisions", "cases.json")
	if os.Getenv("ERGO_RECORD_DECISIONS") == "1" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (write it with ERGO_RECORD_DECISIONS=1)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s is not decide.go's record: write it again with ERGO_RECORD_DECISIONS=1 and replay it in modules/work/run", path)
	}
}
