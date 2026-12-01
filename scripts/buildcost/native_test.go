package main

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"testing"

	"github.com/cevr/ergo/internal/stage"
)

// nativeDraws is the number of stage reports TestNativeCellsConserve draws.
const nativeDraws = 2000

// drawRegions draws a regions file that tiles: 0 to 8 records of random
// cells, a quarter of their spans empty, starting after a random process
// start, and a tree total past the last record by a random exit; want is
// the reference model's cells (each cell the sum of its records' spans,
// the residual the rest of the total).
func drawRegions(r *rand.Rand) (regions stage.Regions, total []uint64, want map[string][]uint64) {
	events := []string{"instructions", "cache-misses"}[:1+r.IntN(2)]
	regions.Events = events
	want = map[string][]uint64{}
	for _, c := range cellOrder {
		want[c] = make([]uint64, len(events))
	}
	now := make([]uint64, len(events))
	for e := range now {
		now[e] = r.Uint64N(1 << 20)
	}
	start := slices.Clone(now)
	for i := range r.IntN(9) {
		rec := stage.Record{Seq: i, Cell: cellOrder[r.IntN(len(cellOrder))], Begin: slices.Clone(now)}
		for e := range now {
			if r.IntN(4) > 0 {
				span := 1 + r.Uint64N(1<<24)
				now[e] += span
				want[rec.Cell][e] += span
			}
		}
		rec.End = slices.Clone(now)
		regions.Records = append(regions.Records, rec)
	}
	regions.Start, regions.Final = start, slices.Clone(now)
	total = make([]uint64, len(events))
	for e := range total {
		total[e] = now[e] + r.Uint64N(1<<20)
		want["residual"][e] += total[e] - (now[e] - start[e])
	}
	return regions, total, want
}

// TestNativeCellsConserve is NB-B0's law: for seeded synthetic stage
// reports, the cells sum to the tree's total and equal the reference
// model, and a lost record (with its seq kept or renumbered), a duplicated
// one, or a lost last one is refused.
func TestNativeCellsConserve(t *testing.T) {
	seed := uint64(1)
	if s := os.Getenv("NATIVE_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("NATIVE_SEED=%q: %v", s, err)
		}
		seed = n
	}
	r := rand.New(rand.NewPCG(seed, 0x6e62))
	refused := map[string]int{}
	for i := range nativeDraws {
		regions, total, want := drawRegions(r)
		fail := func(what string, got stage.Regions) {
			data, _ := json.Marshal(got)
			t.Fatalf("seed %d, draw %d: %s\nregions %s\ntotal %v\nreplay: NATIVE_SEED=%d go test -count=1 -run '^TestNativeCellsConserve$' ./scripts/buildcost", seed, i, what, data, total, seed)
		}
		table, err := conserve(regions, total)
		if err != nil {
			fail("a tiling report is refused: "+err.Error(), regions)
		}
		for _, c := range cellOrder {
			if !slices.Equal(table.cells[c], want[c]) {
				fail("cell "+c+" differs from the reference model", regions)
			}
		}
		for k := range regions.Records {
			for _, m := range []struct {
				name   string
				mutate func(stage.Regions) (stage.Regions, bool)
			}{
				{"lost", func(g stage.Regions) (stage.Regions, bool) {
					spans := !slices.Equal(g.Records[k].Begin, g.Records[k].End)
					last := k == len(g.Records)-1
					g.Records = slices.Delete(slices.Clone(g.Records), k, k+1)
					return g, spans || !last // an empty last region lost leaves every seq in place
				}},
				{"lost and renumbered", func(g stage.Regions) (stage.Regions, bool) {
					spans := !slices.Equal(g.Records[k].Begin, g.Records[k].End)
					g.Records = slices.Delete(slices.Clone(g.Records), k, k+1)
					for j := range g.Records {
						g.Records[j].Seq = j
					}
					return g, spans // an empty region lost is no work lost
				}},
				{"duplicated", func(g stage.Regions) (stage.Regions, bool) {
					g.Records = slices.Insert(slices.Clone(g.Records), k, g.Records[k])
					return g, true
				}},
			} {
				mutated, counts := m.mutate(regions)
				if !counts {
					continue
				}
				if _, err := conserve(mutated, total); err == nil {
					fail("a record "+m.name+" (record "+strconv.Itoa(k)+") is not refused", mutated)
				}
				refused[m.name]++
			}
		}
	}
	for _, name := range []string{"lost", "lost and renumbered", "duplicated"} {
		if refused[name] == 0 {
			t.Errorf("seed %d: no draw refused a record %s; the draw misses the case", seed, name)
		}
	}
}
