package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/report"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0/lower"
	"github.com/cevr/ergo/internal/stage0front"
)

// proofFixture is the small module the default run's law edits: lib,
// which app imports, and other, which nothing imports until an edit does.
var proofFixture = map[string]string{
	"ergo.mod":         "module m\n",
	"lib/lib.ergo":     "// Package lib counts.\n\n// Double is n twice.\nfunc Double(n int) int {\n\tn + n\n}\n\n// Inc is n plus one.\nfunc Inc(n int) int {\n\tn + 1\n}\n\nlaw DoubleIsSum(n int) {\n\tDouble(n) == n + n\n}\n",
	"lib/tests.ergo":   "test Doubles {\n\tassert Double(2) == 4\n}\n\ntest Incs {\n\tassert Inc(2) == 3\n}\n",
	"lib/data.txt":     "generated 1\n",
	"app/app.ergo":     "import m/lib\n\nfunc quad(n int) int {\n\tlib.Double(lib.Double(n))\n}\n\nfunc one() int {\n\t1\n}\n",
	"app/tests.ergo":   "test Quads {\n\tassert quad(1) == 4\n}\n\ntest One {\n\tassert one() == 1\n}\n",
	"other/other.ergo": "// Package other is a base.\n\n// Base is zero.\nfunc Base() int {\n\t0\n}\n",
	"other/tests.ergo": "test Solo {\n\tassert Base() == 0\n}\n",
}

var proofPackages = []string{"lib", "app", "other"}

// proofEdit is one change of the corpus: it rewrites the tree's files.
// surface marks a change of a file beside the declarations, which runs
// every obligation of the package pkg.
type proofEdit struct {
	name    string
	surface string
	apply   func(f map[string]string)
}

func replaceIn(f map[string]string, name, old, new string) {
	f[name] = strings.Replace(f[name], old, new, 1)
}

var proofEdits = []proofEdit{
	{name: "body", apply: func(f map[string]string) { replaceIn(f, "lib/lib.ergo", "\tn + n\n", "\tn + n + 1\n") }},
	{name: "body back", apply: func(f map[string]string) { replaceIn(f, "lib/lib.ergo", "\tn + n + 1\n", "\t2 * n\n") }},
	{name: "signature", apply: func(f map[string]string) {
		replaceIn(f, "lib/lib.ergo", "func Inc(n int) int {\n\tn + 1\n}", "func Inc(m int) int {\n\tm + 1\n}")
	}},
	{name: "law", apply: func(f map[string]string) {
		replaceIn(f, "lib/lib.ergo", "Double(n) == n + n\n", "Double(n) == 2 * n\n")
	}},
	{name: "literal", apply: func(f map[string]string) { replaceIn(f, "app/app.ergo", "\t1\n}", "\t2\n}") }},
	{name: "import", apply: func(f map[string]string) {
		replaceIn(f, "app/app.ergo", "import m/lib\n", "import m/lib\nimport m/other\n")
		replaceIn(f, "app/app.ergo", "func one() int {\n\t", "func one() int {\n\tother.Base() + ")
	}},
	{name: "generated file", surface: "lib", apply: func(f map[string]string) { f["lib/data.txt"] += "generated 2\n" }},
	{name: "added declaration", apply: func(f map[string]string) {
		f["lib/lib.ergo"] += "\n// Triple is n thrice.\nfunc Triple(n int) int {\n\tn * 3\n}\n"
		f["lib/tests.ergo"] += "\ntest Triples {\n\tassert Triple(1) == 3\n}\n"
	}},
	{name: "deleted declaration", apply: func(f map[string]string) {
		s := strings.Index(f["lib/lib.ergo"], "// Inc is")
		e := s + strings.Index(f["lib/lib.ergo"][s:], "\n}\n") + 3
		f["lib/lib.ergo"] = f["lib/lib.ergo"][:s] + f["lib/lib.ergo"][e:]
		replaceIn(f, "lib/tests.ergo", "\ntest Incs {\n\tassert Inc(2) == 3\n}\n", "")
	}},
}

// proofRun is one `ergo test` of a package in process: each obligation's
// verdict ("ok", "FAIL") and the ones it ran (no proof answered them).
func proofRun(t *testing.T, dir string, fresh bool) (verdicts map[string]string, ran []string) {
	t.Helper()
	platform, err := platformOf("", false, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	opts := fileOptions{command: "test", target: report.Target, file: dir, platform: platform}
	opts.fresh = fresh
	puts := 0
	if fresh {
		useFresh(opts)
		defer endFresh()
		puts = lawStore().Puts()
	}
	l, err := loadThrough(nil, dir, opts.target, opts.platform)
	if err != nil || !l.result.Checked {
		t.Fatalf("%s does not check: %v", dir, err)
	}
	obligations, why := l.analysis.ProofPlan(l.source.Admitted())
	if why != "" {
		t.Fatalf("%s: the fixture's package is not split by proofs: %s", dir, why)
	}
	var out, errb bytes.Buffer
	_ = testLoadedPackageIO(opts, l, &out, &errb, nil)
	if fresh {
		laws := 0
		for _, o := range obligations {
			if o.Kind == "law" {
				laws++
			}
		}
		// --fresh computes every law run: each is a run of this request
		// (a Put), and none prints a verdict another run kept.
		if ran := lawStore().Puts() - puts; ran < laws || strings.Contains(out.String(), stage0front.StoredMark) {
			t.Fatalf("%s: --fresh ran %d of %d law runs and printed:\n%s", dir, ran, laws, out.String())
		}
	}
	verdicts = map[string]string{}
	for _, line := range strings.Split(out.String(), "\n") {
		name := stage0front.LineName(line, obligations)
		if name == "" {
			continue
		}
		verdict, _, _ := strings.Cut(line, " ")
		verdicts[name] = verdict
		if !strings.Contains(line, " (proof ") {
			ran = append(ran, name)
		}
	}
	if len(verdicts) != len(obligations) {
		t.Fatalf("%s printed %d verdicts of %d obligations:\n%s%s", dir, len(verdicts), len(obligations), out.String(), errb.String())
	}
	return verdicts, ran
}

// endFresh ends an in-process --fresh request: the stores it made read
// nothing kept read them again, as the next process would.
func endFresh() {
	freshRun = false
	freshStoresMu.Lock()
	defer freshStoresMu.Unlock()
	for _, s := range freshStores {
		s.Unfresh()
	}
	freshStores = nil
}

// freshVerdicts are each obligation's verdict by the evaluator with no
// store: the truth a fresh full run gives.
func freshVerdicts(t *testing.T, dir string) map[string]string {
	t.Helper()
	platform, err := platformOf("", false, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	a, err := stage0front.CheckDirForPlatform(dir, platform)
	if err != nil || len(a.Diagnostics) > 0 {
		t.Fatalf("%s does not check: %v %v", dir, err, a.Diagnostics)
	}
	rep, err := a.Evaluate(eval.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, r := range rep.Results {
		out[r.Name] = map[bool]string{true: "ok", false: "FAIL"}[r.Status == eval.Passed]
	}
	return out
}

// proofSeeds is TestDefaultRunIsFreshRun's number of seeds; ERGO_PROOF_SEED=N
// replays one.
const proofSeeds = 2

// TestDefaultRunIsFreshRun is the law of the default run (AFFECTED-BY-DEFAULT
// item 4): over a seeded order of the change corpus, each change applied
// on the last, (a) the verdict of each obligation in the default run equals
// its verdict in --fresh and in a fresh evaluation of the same tree, (b) each
// obligation whose verdict differs from the tree before (or that is new)
// ran, and (c) a change of a file beside the declarations runs every
// obligation of its package. Mutants proof-key-drops-digest,
// proof-surface-unread.
func TestDefaultRunIsFreshRun(t *testing.T) {
	seeds := []uint64{}
	for s := range uint64(proofSeeds) {
		seeds = append(seeds, s+1)
	}
	if v := os.Getenv("ERGO_PROOF_SEED"); v != "" {
		s, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = []uint64{s}
	}
	for _, seed := range seeds {
		dir := t.TempDir()
		files := map[string]string{}
		for name, src := range proofFixture {
			files[name] = src
		}
		writeFiles(t, dir, files)
		before := map[string]map[string]string{}
		for _, p := range proofPackages {
			proofRun(t, filepath.Join(dir, p), true)
			before[p] = freshVerdicts(t, filepath.Join(dir, p))
		}
		order := rand.New(rand.NewPCG(seed, 0)).Perm(len(proofEdits))
		var applied []string
		for _, i := range order {
			edit := proofEdits[i]
			edit.apply(files)
			applied = append(applied, edit.name)
			writeFiles(t, dir, files)
			for _, p := range proofPackages {
				pdir := filepath.Join(dir, p)
				got, ran := proofRun(t, pdir, false)
				full, _ := proofRun(t, pdir, true)
				fresh := freshVerdicts(t, pdir)
				fail := func(format string, args ...any) {
					t.Helper()
					t.Fatalf("seed %d, changes %q, package %s: %s\ndefault %v\n--fresh %v\nfresh   %v\nbefore  %v\nreplay: ERGO_PROOF_SEED=%d go test -count=1 -run '^TestDefaultRunIsFreshRun$' ./cmd/ergo", seed, applied, p, fmt.Sprintf(format, args...), got, full, fresh, before[p], seed)
				}
				for name, v := range fresh {
					if got[name] != v || full[name] != v {
						fail("%s: default %q, --fresh %q, fresh %q", name, got[name], full[name], v)
					}
					if then, had := before[p][name]; (!had || then != v) && !slices.Contains(ran, name) {
						fail("%s changed (%q to %q) and did not run", name, before[p][name], v)
					}
				}
				if edit.surface == p && len(ran) != len(fresh) {
					fail("a file beside its declarations changed, and only %q ran", ran)
				}
				before[p] = fresh
			}
		}
	}
}

// TestOneBodyEditRunsItsReach is the counted guard of the default run
// (AFFECTED-BY-DEFAULT item 6): after a default run proved every obligation, a
// one-body edit runs no more obligations than those whose reach holds the
// edited declaration, and runs nothing in a package that cannot reach it.
// Mutant proof-runs-proved.
func TestOneBodyEditRunsItsReach(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{}
	for name, src := range proofFixture {
		files[name] = src
	}
	writeFiles(t, dir, files)
	for _, p := range proofPackages {
		proofRun(t, filepath.Join(dir, p), false)
	}
	replaceIn(files, "lib/lib.ergo", "\tn + 1\n", "\t1 + n\n")
	writeFiles(t, dir, files)
	platform, err := platformOf("", false, runtime.GOOS, runtime.GOARCH)
	if err != nil {
		t.Fatal(err)
	}
	ran, reach := 0, 0
	var names []string
	for _, p := range proofPackages {
		pdir := filepath.Join(dir, p)
		_, r := proofRun(t, pdir, false)
		ran += len(r)
		names = append(names, r...)
		l, err := loadThrough(nil, pdir, report.Target, platform)
		if err != nil {
			t.Fatal(err)
		}
		obligations, _ := l.analysis.ProofPlan(l.source.Admitted())
		for _, o := range obligations {
			if slices.ContainsFunc(o.Proof.Reach, func(d lower.ReachedDecl) bool { return strings.HasSuffix(d.Key, ".Inc") }) {
				reach++
			}
		}
	}
	sort.Strings(names)
	if ran > reach || ran == 0 {
		t.Fatalf("a one-body edit of Inc ran %d obligations %q; %d reach it", ran, names, reach)
	}
}

// TestObligationsPairWithLinesByName: app binds the member law of std's
// bench.Meter and that of its module's zz.Sizer. The checker lists the law
// runs by package path (bench, then m/zz); the runner prints a law of the
// program's sources before one of std (m/zz, then bench). Every obligation
// runs and prints its line, so the run is split by proofs (the bug:
// compiler/nb2/laws ran whole under "its obligations are not its run's
// lines" for bench.Meter's run and backend.TestRunner's). Mutant
// proof-plan-pairs-by-position.
func TestObligationsPairWithLinesByName(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"ergo.mod":   "module m\n",
		"zz/zz.ergo": "type Sizer {\n\tSize() int,\n\tlaw Natural() { Size() >= 0 },\n}\n",
		"app/a.ergo": "import bench\nimport m/zz\n\ntype box {} implements zz.Sizer\n\nfunc Size(b box) int { 1 }\n\ntype meter {} implements bench.Meter\n\nfunc Measure(m meter, b bench.Block, series []bench.Series) []bench.Sample {\n\tlet mut out = []bench.Sample{}\n\tfor _ in series {\n\t\tout = out.Append(bench.Lost{bench.NoMetric})\n\t}\n\tout\n}\n",
	})
	verdicts, _ := proofRun(t, filepath.Join(dir, "app"), false)
	if len(verdicts) != 2 {
		t.Fatalf("app ran %d law runs, want bench.Meter's and zz.Sizer's: %v", len(verdicts), verdicts)
	}
}
