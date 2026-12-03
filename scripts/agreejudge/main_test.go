package main

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var seedFlag = flag.Int64("seed", -1, "replay one seed of TestJudgeExcusesOnlyWhatARowNames")

// The rule, as the owner states it: a failure counts unless a row names its
// program, tier, kind and a text its detail holds; a row is stale on each
// tier it names that does not fail.
func model(got map[string]map[string]outcome, names []string, rows []row) (fails, wrong, found, stale int) {
	for _, n := range names {
		w, f := false, false
		for _, t := range tiers {
			o, ex := got[n][t], false
			for _, r := range rows {
				if r.name == n && has(r.tiers, t) && r.kind == o.kind && strings.Contains(o.detail, r.text) {
					ex, w, f = true, w || r.list == "oracle-wrong.txt", f || r.list == "known-found.txt"
				}
			}
			if failing(o.kind) && !ex {
				fails++
			}
		}
		wrong, found = wrong+btoi(w), found+btoi(f)
	}
	for _, r := range rows {
		for _, t := range r.tiers {
			stale += btoi(!failing(got[r.name][t].kind))
		}
	}
	return
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

var countLine = regexp.MustCompile(`(?m)^agree \d+ refused \d+ disagree (\d+) of \d+ \(o\)\nnative agree \d+ refused \d+ disagree (\d+) of \d+ \(o\)\nrc native agree \d+ leak (\d+) crash (\d+)(?: disagree (\d+))? refused \d+ of \d+ \(o\)\noracle wrong (\d+) known found (\d+) stale rows (\d+)\n\z`)

type verdict struct {
	code                       int
	fails, wrong, found, stale int
	out                        string
}

func judgeFiles(t *testing.T, outcomes, wrong, found string) verdict {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"outcomes.txt": outcomes, "oracle-wrong.txt": wrong, "known-found.txt": found} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	var out, errs bytes.Buffer
	code := run([]string{"-outcomes", filepath.Join(dir, "outcomes.txt"), "-lists", dir, "-oracle", "o"}, &out, &errs)
	v := verdict{code: code, out: out.String()}
	if code == 2 {
		t.Fatalf("agreejudge refused its input: %s", errs.String())
	}
	m := countLine.FindStringSubmatch(v.out)
	if m == nil {
		t.Fatalf("no count lines in:\n%s", v.out)
	}
	n := func(i int) int { k, _ := strconv.Atoi(m[i]); return k }
	v.fails = n(1) + n(2) + n(3) + n(4) + n(5)
	v.wrong, v.found, v.stale = n(6), n(7), n(8)
	return v
}

// TestTaskheapCrashIsNotHiddenByAnInterpRow is the taskheap bug of
// 2026-12-03: its known-found row named a counted-interpreter cause on the
// interp tier, and the counted-native crash (exit 139) counted as "crash 0".
func TestTaskheapCrashIsNotHiddenByAnInterpRow(t *testing.T) {
	v := judgeFiles(t,
		"taskheap go oracle value p4\ntaskheap interp disagree overwrite live local\ntaskheap native agree \ntaskheap rcnative crash exit 139\n",
		"",
		"taskheap interp disagree overwrite live local -- found-task-rc-interp.md\n")
	if v.code != 1 || v.fails != 1 || v.found != 1 || !strings.Contains(v.out, "RC NATIVE CRASH taskheap: exit 139\n  row known-found.txt excuses only interp disagree") {
		t.Fatalf("the crash on a tier the row does not name was hidden (exit %d):\n%s", v.code, v.out)
	}
}

// TestARowOnAnAgreeingTierIsStaleWhileAnotherFails is taskheap's second
// half (2026-12-03): the row's tier agreed again, and the row survived on
// the crash of another tier.
func TestARowOnAnAgreeingTierIsStaleWhileAnotherFails(t *testing.T) {
	v := judgeFiles(t,
		"taskheap go oracle value p4\ntaskheap interp agree \ntaskheap native agree \ntaskheap rcnative crash exit 139\n",
		"",
		"taskheap interp disagree overwrite live local -- found-task-rc-interp.md\ntaskheap rcnative crash exit 139 -- found-taskheap-rc-native-crash.md\n")
	if v.code != 1 || v.stale != 1 || v.fails != 0 || !strings.Contains(v.out, "STALE ROW taskheap interp:") {
		t.Fatalf("a row on an agreeing tier survived on another tier's failure (exit %d):\n%s", v.code, v.out)
	}
}

// TestJudgeExcusesOnlyWhatARowNames runs random outcomes per tier against
// random rows of both lists and holds the judge's exit status and counts
// to model.
func TestJudgeExcusesOnlyWhatARowNames(t *testing.T) {
	seeds := []int64{}
	if *seedFlag >= 0 {
		seeds = append(seeds, *seedFlag)
	} else {
		for s := int64(0); s < 3000; s++ {
			seeds = append(seeds, s)
		}
	}
	details := []string{"exit 139", "value a", "value b\\nexit 2 x|y"}
	texts := []string{"139", "a", "b", "value"}
	for _, seed := range seeds {
		rnd := rand.New(rand.NewSource(seed))
		var lists [2]strings.Builder
		var outs strings.Builder
		names := []string{}
		k := 1 + rnd.Intn(4)
		for i := 0; i < k; i++ {
			name := fmt.Sprintf("p%d", i)
			names = append(names, name)
			fmt.Fprintf(&outs, "%s go oracle value g\n", name)
			for _, tier := range tiers {
				ks := append([]string{"agree", "refused"}, kinds[tier]...)
				kind := ks[rnd.Intn(len(ks))]
				fmt.Fprintf(&outs, "%s %s %s %s\n", name, tier, kind, details[rnd.Intn(len(details))])
			}
		}
		for i := 0; i <= k; i++ {
			name := fmt.Sprintf("p%d", i)
			if rnd.Intn(3) == 0 {
				continue
			}
			free := rnd.Perm(3)
			for l := 0; l < 2 && len(free) > 0; l++ {
				m := 1 + rnd.Intn(len(free))
				var ts []string
				rc := true
				for _, j := range free[:m] {
					ts = append(ts, tiers[j])
					rc = rc && tiers[j] == "rcnative"
				}
				free = free[m:]
				kind := "disagree"
				list := rnd.Intn(2)
				if rc && list == 1 {
					kind = kinds["rcnative"][rnd.Intn(3)]
				}
				fmt.Fprintf(&lists[list], "%s %s %s %s -- r\n", name, strings.Join(ts, ","), kind, texts[rnd.Intn(len(texts))])
			}
		}
		names2, got, err := parseOutcomes(outs.String())
		if err != nil {
			t.Fatal(err)
		}
		seen := map[string]bool{}
		rw, err := parseRows("oracle-wrong.txt", lists[0].String(), seen)
		if err != nil {
			t.Fatal(err)
		}
		rk, err := parseRows("known-found.txt", lists[1].String(), seen)
		if err != nil {
			t.Fatal(err)
		}
		fails, wrong, found, stale := model(got, names2, append(rw, rk...))
		v := judgeFiles(t, outs.String(), lists[0].String(), lists[1].String())
		want := verdict{code: btoi(fails+stale > 0), fails: fails, wrong: wrong, found: found, stale: stale, out: v.out}
		if v != want {
			t.Fatalf("seed %d: judge %+v, model %+v\noutcomes:\n%s\noracle-wrong.txt:\n%s\nknown-found.txt:\n%s\nreplay: go test ./scripts/agreejudge -run TestJudgeExcusesOnlyWhatARowNames -args -seed %d",
				seed, v, want, outs.String(), lists[0].String(), lists[1].String(), seed)
		}
	}
}
