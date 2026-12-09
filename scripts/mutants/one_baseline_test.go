package main

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// oneBaseSource is the fixture's code: Value is what TestMarks's first
// subtest asserts (VALUE is its result on the unmutated tree), and no test
// reads Other.
const oneBaseSource = `package one

func Value() int { return VALUE }

func Other() int { return 3 }
`

// oneBaseTests is failFastTests's TestMarks, its marks named also by
// where they ran: "tree" on the schemata tree (its trace variable set),
// "cover" in the coverage pass, "plain" elsewhere.
const oneBaseTests = `package one

import (
	"os"
	"testing"
)

const marks = MARKS

func TestMarks(t *testing.T) {
	for _, name := range []string{"first", "second", "third"} {
		t.Run(name, func(t *testing.T) {
			who := os.Getenv("ERGO_MUTANT")
			if who == "" {
				who = "base"
			}
			where := "plain"
			switch {
			case os.Getenv("ERGO_MUTANT_TRACE") != "":
				where = "tree"
			case os.Getenv("GOCOVERDIR") != "":
				where = "cover"
			}
			f, err := os.CreateTemp(marks, who+"_"+name+"_"+where+"_*")
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			if name == "first" && Value() != 1 {
				t.Fatal("Value")
			}
		})
	}
}
`

// TestKillerBaselineRunsOnce: a killer's whole run with no mutant happens
// once per judging. A row the schemata tree kills takes its killer's
// baseline from the tree's run with no mutant enabled, which is journaled
// as the killer's time; the unmutated tree's baseline runs only for a row
// on the isolated path (one the tree does not hold, or does not kill), and
// a killer red with no mutant leaves its rows unjudged as on the isolated
// path. It counts work, the whole runs of TestMarks with no mutant outside
// the coverage pass, never time. It builds Go because the law is about the
// test binaries the runner runs. Mutants (testdata/mutants.json):
// one-baseline-unmutated-eager, one-baseline-tree-seconds-unjournaled,
// one-baseline-isolated-without-unmutated.
func TestKillerBaselineRunsOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	t.Setenv(redVariable, t.TempDir())
	for _, c := range []struct {
		name, row, from, to string
		value               int
		fold                bool
		status              string
		runs                int // whole runs with no mutant outside the coverage pass
	}{
		{"killed on the tree", "value-two", "return VALUE", "return 2", 1, true, Killed, 1},
		{"isolated only", "value-two", "return VALUE", "return 2", 1, false, Killed, 1},
		{"survivor confirmed isolated", "other-four", "return 3", "return 4", 1, true, Survived, 2},
		{"red killer, tree", "value-three", "return VALUE", "return 3", 2, true, Unjudged, 2},
		{"red killer, isolated", "value-three", "return VALUE", "return 3", 2, false, Unjudged, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, marks, journals := t.TempDir(), t.TempDir(), t.TempDir()
			from := strings.ReplaceAll(c.from, "VALUE", strconv.Itoa(c.value))
			rows, _ := json.Marshal(map[string]any{"about": "one baseline law", "mutants": []map[string]any{
				{"name": c.row, "file": "one/one.go", "from": from, "to": c.to, "killers": []string{"one:TestMarks"}},
			}})
			for name, text := range map[string]string{
				"go.mod":                    "module fake.test/m\n\ngo 1.27\n",
				"one/one.go":                strings.Replace(oneBaseSource, "VALUE", strconv.Itoa(c.value), 1),
				"one/one_test.go":           strings.Replace(oneBaseTests, "MARKS", strconv.Quote(marks), 1),
				"one/testdata/mutants.json": string(rows),
			} {
				writeFile(t, filepath.Join(root, name), text)
			}
			git(t, root, "init", "-q")
			git(t, root, "add", ".")
			git(t, root, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-qm", "fake")
			path := filepath.Join(root, "one/testdata/mutants.json")
			l, err := readLedger(root, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			// The journal as each verdict lands: the baselines the run
			// keeps for a resumed run.
			journaled := map[string]journalEntry{}
			var log strings.Builder
			cfg := Config{Root: root, Work: t.TempDir(), JournalDir: journals, Workers: 1, Tests: 1, Procs: 1, Schemata: c.fold, Log: &log,
				Progress: func([]Result) {
					files, _ := filepath.Glob(filepath.Join(journals, "*.jsonl"))
					for _, f := range files {
						data, _ := os.ReadFile(f)
						sc := bufio.NewScanner(strings.NewReader(string(data)))
						for sc.Scan() {
							var e journalEntry
							if json.Unmarshal(sc.Bytes(), &e) == nil && e.Baseline != nil {
								journaled[e.Baseline.ID] = e
							}
						}
					}
				}}
			addScope(&cfg, scopeOf(root, path))
			results, _, err := Run(context.Background(), cfg, []Job{{Path: path, Ledger: l}})
			if err != nil {
				t.Fatalf("run: %v\n%s", err, log.String())
			}
			if len(results) != 1 {
				t.Fatalf("%d results, want 1\n%s", len(results), log.String())
			}
			r := results[0]
			if r.Status != c.status {
				t.Fatalf("%s: %s by %q (%s), want %s\n%s", c.row, r.Status, r.Killer, r.Detail, c.status, log.String())
			}
			switch c.status {
			case Killed:
				if r.Killer != "one:TestMarks" {
					t.Errorf("%s: killed by %q, want one:TestMarks", c.row, r.Killer)
				}
			case Unjudged:
				if !strings.HasPrefix(r.Detail, "one:TestMarks") || !strings.HasSuffix(r.Detail, " fails on the unmutated tree") {
					t.Errorf("%s: detail %q, want one:TestMarks's red run on the unmutated tree", c.row, r.Detail)
				}
			}
			if b, ok := journaled["one:TestMarks"]; !ok || b.Baseline.Seconds <= 0 || b.Baseline.Failed != (c.status == Unjudged) {
				t.Errorf("the journal holds no baseline of one:TestMarks with its seconds (red: %v) when the verdict lands: %+v", c.status == Unjudged, b)
			}
			entries, err := os.ReadDir(marks)
			if err != nil {
				t.Fatal(err)
			}
			whole := map[string]int{}
			for _, e := range entries {
				parts := strings.SplitN(e.Name(), "_", 4)
				if parts[0] == "base" && parts[2] != "cover" {
					whole[parts[1]]++
				}
			}
			for _, sub := range []string{"first", "second", "third"} {
				if whole[sub] != c.runs {
					t.Errorf("TestMarks ran whole with no mutant %d times (subtest %s), want %d\n%s", whole[sub], sub, c.runs, log.String())
				}
			}
		})
	}
}
