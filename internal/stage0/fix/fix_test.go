package fix_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	format "github.com/cevr/ergo/internal/hostsyntax"
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/fix"
	"github.com/cevr/ergo/internal/stage0front"
)

// TestFixMigratesModel (EXC1 Property 2; audit CSX §4.10) is a seeded
// property of ergo fix. Each seed writes a module of two packages that the
// old method-set rule accepts: ops declares one to three operation types,
// each with one operation, some including an earlier one and some with a
// member law; impl declares types whose functions fit some of them, or
// match only an operation's name (another result type), converts some of
// them to an operation type they fit, and declares its own operation type
// that a conversion uses as one of ops'. No type writes a clause. Then:
// the module checks clean under the old rule; ergo fix writes it; the
// result checks clean under the declared relation, with the same law runs
// (a pair that only a law run used is written too); a second fix writes
// nothing; and format leaves every fixed file as the fix wrote it.
// ERGO_SEED=<n> replays one seed; a failure prints the module.
//
// Mutants it kills that no other test does (ledger: internal/stage0/fix):
// fix writes a clause where only the names match; fix drops a pair that
// only a law run used; fix is not idempotent on an include.
func TestFixMigratesModel(t *testing.T) {
	var seeds []uint64
	if s := os.Getenv("ERGO_SEED"); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("ERGO_SEED: %v", err)
		}
		seeds = []uint64{n}
	} else {
		for i := range uint64(40) {
			seeds = append(seeds, i+1)
		}
	}
	for _, seed := range seeds {
		dir := t.TempDir()
		files := fixModule(seed)
		for name, text := range files {
			if !strings.HasSuffix(name, ".ergo") {
				writeFile(t, filepath.Join(dir, name), text)
				continue
			}
			canon, err := format.Source(text)
			if err != nil {
				t.Fatalf("seed %d: %s does not format: %v\n%s", seed, name, err, text)
			}
			writeFile(t, filepath.Join(dir, name), canon)
		}
		module := func() string {
			var b strings.Builder
			for _, name := range []string{"ops/ops.ergo", "impl/impl.ergo"} {
				src, _ := os.ReadFile(filepath.Join(dir, name))
				fmt.Fprintf(&b, "--- %s\n%s", name, src)
			}
			return b.String()
		}
		fail := func(format string, args ...any) {
			t.Fatalf("seed %d (replay: ERGO_SEED=%d go test -run TestFixMigratesModel ./internal/stage0/fix): %s\n%s", seed, seed, fmt.Sprintf(format, args...), module())
		}

		restore := check.RecordLegacy(func(check.LegacyPair) {})
		before, diags := lawRuns(dir)
		restore()
		if len(diags) > 0 {
			fail("the old rule refuses the module: %v", diags)
		}
		rep, err := fix.Run(fix.Options{Paths: []string{dir}, Write: true})
		if err != nil {
			fail("fix: %v", err)
		}
		if len(rep.Unwritten) > 0 {
			fail("fix left pairs unwritten: %v", rep.Unwritten)
		}
		after, diags := lawRuns(dir)
		if len(diags) > 0 {
			fail("the declared relation refuses the fixed module: %v", diags)
		}
		if !slices.Equal(before, after) {
			fail("law runs before %v, after %v", before, after)
		}
		again, err := fix.Run(fix.Options{Paths: []string{dir}})
		if err != nil || len(again.Written) > 0 || len(again.Unwritten) > 0 {
			fail("a second fix is not empty: %v %v %v", err, again.Written, again.Unwritten)
		}
		for _, name := range []string{"ops/ops.ergo", "impl/impl.ergo"} {
			src, _ := os.ReadFile(filepath.Join(dir, name))
			if canon, err := format.Source(string(src)); err != nil || canon != string(src) {
				fail("format changes the fixed %s (%v):\n%s", name, err, canon)
			}
		}
	}
}

// TestFixIncludeTakesTheModeWord is the smallest repro of the I22 finding
// at RESPELL-SYNTAX's merged head: `ergo fix` over
// internal/stage0/syntax/testdata/edge/modes.ergo wrote `..Closer` for the
// operation `own Close()` and deleted the operation from its name on,
// leaving `own` alone, so the fixed text did not parse. The fixed file
// parses and keeps no mode word without its operation. Mutant (fix
// ledger): fix-include-leaves-mode.
func TestFixIncludeTakesTheModeWord(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module m\n")
	const src = "type Counter {\n\tmut Bump() int,\n\tPeek() int,\n\town Close(),\n}\n\nfunc keep[T own Counter](x own T) T { x }\n"
	file := filepath.Join(dir, "modes.ergo")
	writeFile(t, file, src)
	if _, err := fix.Run(fix.Options{Paths: []string{dir}, Write: true}); err != nil {
		t.Fatalf("fix: %v", err)
	}
	got, _ := os.ReadFile(file)
	if !strings.Contains(string(got), "..Closer") {
		t.Fatalf("no include written (the repro no longer reaches include):\n%s", got)
	}
	if _, err := format.Source(string(got)); err != nil {
		t.Fatalf("the fixed text does not parse: %v\n%s", err, got)
	}
	if strings.Contains(string(got), "own\n") || strings.Contains(string(got), "own \n") {
		t.Errorf("a mode word is left without its operation:\n%s", got)
	}
}

// TestFixCheckSaysWouldWrite (the report's defect: a check run said it
// wrote) runs the implements pass twice over one module: the reporting run
// writes nothing and says what it would write; the writing run says it
// wrote.
//
// Mutant it alone kills (ledger: internal/stage0/fix):
// fix-check-says-wrote.
func TestFixCheckSaysWouldWrite(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "x.ergo")
	src := "type Op { A() int }\ntype T { n int, s string }\nfunc A(t T) int { t.n }\nfunc to() Op { T{n: 1, s: \"\"} }\nfunc main() {}\n"
	writeFile(t, file, src)
	dry, err := fix.Run(fix.Options{Paths: []string{root}})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	if len(dry.Written) == 0 {
		t.Fatalf("the reporting run names no pair to write:\n%s", dry.Text(false))
	}
	if got := readFile(t, file); got != src {
		t.Fatalf("the reporting run wrote the file:\n%s", got)
	}
	text := dry.Text(false)
	if !strings.Contains(text, "would write "+file+":") {
		t.Errorf("the reporting run does not say what it would write:\n%s", text)
	}
	if strings.Contains(text, "wrote ") || strings.Contains(text, "written in ") {
		t.Errorf("the reporting run says it wrote:\n%s", text)
	}
	wet, err := fix.Run(fix.Options{Paths: []string{root}, Write: true})
	if err != nil {
		t.Fatalf("fix: %v", err)
	}
	text = wet.Text(true)
	if !strings.Contains(text, "wrote "+file+":") || strings.Contains(text, "would write ") {
		t.Errorf("the writing run does not say it wrote:\n%s", text)
	}
}

// TestFixWalksSkipTestdata (the report's defect 2) is one tree per pass that
// walks a path for its rewrites: a folder a and its a/testdata hold the same
// source, the pass rewrites a and leaves a/testdata as written. The folder
// the user names is still read when it is a testdata folder itself.
//
// Mutant it alone kills (ledger: internal/stage0/fix): fix-walk-enters-testdata.
func TestFixWalksSkipTestdata(t *testing.T) {
	passes := []struct {
		name string
		src  string
		run  func(root string) error
	}{
		{"lets", "func main() {\n\tvar x = 1\n\tx\n}\n", func(root string) error {
			_, err := fix.RunLets(fix.Options{Paths: []string{root}, Write: true})
			return err
		}},
		{"unions", "type Asking { Question int }\ntype Showing { Answers []int }\ntype Settled = Asking | Showing\ntype Quiz = Calculating{Next int} | Asking | Showing\n\nfunc main() {}\n", func(root string) error {
			_, err := fix.RunUnionFlat(fix.Options{Paths: []string{root}, Write: true})
			return err
		}},
		{"implements", "type Op { A() int }\ntype T { n int }\nfunc A(t T) int { t.n }\nfunc to() Op { T{n: 1} }\nfunc main() {}\n", func(root string) error {
			_, err := fix.Run(fix.Options{Paths: []string{root}, Write: true})
			return err
		}},
	}
	for _, p := range passes {
		t.Run(p.name, func(t *testing.T) {
			root := t.TempDir()
			kept := filepath.Join(root, "a", "x.ergo")
			skipped := filepath.Join(root, "a", "testdata", "y.ergo")
			writeFile(t, kept, p.src)
			writeFile(t, skipped, p.src)
			if err := p.run(root); err != nil {
				t.Fatalf("%s: %v", p.name, err)
			}
			if got := readFile(t, kept); got == p.src {
				t.Fatalf("%s rewrites nothing in %s:\n%s", p.name, kept, got)
			}
			if got := readFile(t, skipped); got != p.src {
				t.Errorf("%s rewrote %s, below the root:\n%s", p.name, skipped, got)
			}
			// The folder the user names is read, even when it is testdata.
			writeFile(t, skipped, p.src)
			if err := p.run(filepath.Dir(skipped)); err != nil {
				t.Fatalf("%s over the testdata folder: %v", p.name, err)
			}
			if got := readFile(t, skipped); got == p.src {
				t.Errorf("%s writes nothing when the testdata folder is the root", p.name)
			}
		})
	}
}

// TestFixOutsideTypeReportsOwner checks that a conversion under the fixed
// paths of a type declared outside them (std, or another package outside the
// fixed paths) is reported as unwritten with a reason naming its owner rather
// than "not found under the fixed paths" or silently skipped.
//
// Mutant it alone kills (ledger: internal/stage0/fix):
// fix-outside-owner-reason.
func TestFixOutsideTypeReportsOwner(t *testing.T) {
	t.Run("std", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "ergo.mod"), "module app\n")
		writeFile(t, filepath.Join(root, "use", "use.ergo"), `import rand

func AsRandom(m mut rand.SplitMix64) Random { m }
`)
		rep, err := fix.Run(fix.Options{Paths: []string{root}})
		if err != nil {
			t.Fatalf("fix: %v", err)
		}
		if len(rep.Written) != 0 {
			t.Fatalf("expected no written pairs, got %+v", rep.Written)
		}
		var got *fix.Unwritten
		for i := range rep.Unwritten {
			if strings.Contains(rep.Unwritten[i].Pair, "rand.SplitMix64 implements Random") {
				got = &rep.Unwritten[i]
				break
			}
		}
		if got == nil {
			t.Fatalf("expected unwritten entry for rand.SplitMix64 implements Random, got %+v", rep.Unwritten)
		}
		wantWhy := "rand.SplitMix64 is declared in std, which fix does not edit: wrap it in a record that implements the operation type"
		if got.Why != wantWhy {
			t.Fatalf("unwritten why = %q, want %q", got.Why, wantWhy)
		}
	})

	t.Run("other-module", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "other", "ergo.mod"), "module other\n")
		writeFile(t, filepath.Join(root, "other", "go.mod"), "module other\n\ngo 1.27\n")
		writeFile(t, filepath.Join(root, "other", "ext", "ext.ergo"), `type Val { n int }

func Get(v Val) int { v.n }
`)
		appDir := filepath.Join(root, "app")
		writeFile(t, filepath.Join(appDir, "ergo.mod"), "module app\n")
		writeFile(t, filepath.Join(appDir, "go.mod"), "module app\n\ngo 1.27\n\nrequire other v0.0.0\n\nreplace other => ../other\n")
		writeFile(t, filepath.Join(appDir, "use", "app.ergo"), `import other/ext

type HasGet { Get() int }

func AsOp(v ext.Val) HasGet { v }
`)
		rep, err := fix.Run(fix.Options{Paths: []string{appDir}})
		if err != nil {
			t.Fatalf("fix: %v", err)
		}
		if len(rep.Written) != 0 {
			t.Fatalf("expected no written pairs, got %+v", rep.Written)
		}
		var got *fix.Unwritten
		for i := range rep.Unwritten {
			if strings.Contains(rep.Unwritten[i].Pair, "other/ext.Val implements") {
				got = &rep.Unwritten[i]
				break
			}
		}
		if got == nil {
			t.Fatalf("expected unwritten entry for other/ext.Val, got %+v", rep.Unwritten)
		}
		wantWhy := "other/ext.Val is declared in module other@v0.0.0, which fix does not edit: wrap it in a record that implements the operation type"
		if got.Why != wantWhy {
			t.Fatalf("unwritten why = %q, want %q", got.Why, wantWhy)
		}
	})
}

// TestFixOutsideSiteDropped checks that fix.Run drops legacy records whose
// site package lies outside the fixed paths (while std loads, or in an imported
// external module), so a clean program using rand.Seeded(1) reports neither
// written nor unwritten entries.
//
// Mutant it alone kills (ledger: internal/stage0/fix):
// fix-outside-site-collected.
func TestFixOutsideSiteDropped(t *testing.T) {
	t.Run("fixture-dice-roll", func(t *testing.T) {
		check.ResetStdForTest()
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "ergo.mod"), "module dice\n")
		writeFile(t, filepath.Join(root, "roll", "roll.ergo"), `import rand

// Roll is a die's face, from 1 to 6.
func Roll() int needs Random { 1 + Random.IntN(6) }

// FirstRoll is the first roll of the stream seed 1 starts.
func FirstRoll() int {
	with context { Random: rand.Seeded(1) } { Roll() }
}
`)
		rep, err := fix.Run(fix.Options{Paths: []string{root}})
		if err != nil {
			t.Fatalf("fix: %v", err)
		}
		if len(rep.Written) != 0 || len(rep.Unwritten) != 0 {
			t.Fatalf("expected empty report, got written=%+v unwritten=%+v", rep.Written, rep.Unwritten)
		}
	})

	t.Run("imported-module-site", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, "other", "ergo.mod"), "module other\n")
		writeFile(t, filepath.Join(root, "other", "go.mod"), "module other\n\ngo 1.27\n")
		writeFile(t, filepath.Join(root, "other", "ext", "ext.ergo"), `type Op { Get() int }
type Val { n int }
func Get(v Val) int { v.n }
func AsOp(v Val) Op { v }
`)
		appDir := filepath.Join(root, "app")
		writeFile(t, filepath.Join(appDir, "ergo.mod"), "module app\n")
		writeFile(t, filepath.Join(appDir, "go.mod"), "module app\n\ngo 1.27\n\nrequire other v0.0.0\n\nreplace other => ../other\n")
		writeFile(t, filepath.Join(appDir, "use", "app.ergo"), `import other/ext

func ok() int { 1 }
`)
		rep, err := fix.Run(fix.Options{Paths: []string{appDir}})
		if err != nil {
			t.Fatalf("fix: %v", err)
		}
		if len(rep.Written) != 0 || len(rep.Unwritten) != 0 {
			t.Fatalf("expected empty report for app, got written=%+v unwritten=%+v", rep.Written, rep.Unwritten)
		}
	})
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// lawRuns checks each package of the module in dir and returns its law
// runs, "pkg type law", sorted, with every diagnostic.
func lawRuns(dir string) ([]string, []string) {
	var runs, diags []string
	targets, err := stage0front.DiscoverPackages(dir)
	if err != nil {
		return nil, []string{err.Error()}
	}
	seen := map[string]bool{}
	for _, tgt := range targets {
		a, err := stage0front.CheckDir(tgt.Dir)
		if err != nil {
			diags = append(diags, err.Error())
			continue
		}
		for _, d := range a.Diagnostics {
			diags = append(diags, fmt.Sprintf("%s %s %s", d.File, d.Code, d.Message))
		}
		for _, p := range a.Checked() {
			if seen[p.Path] {
				continue
			}
			seen[p.Path] = true
			for _, r := range p.LawRuns {
				for _, b := range r.Bindings {
					for _, prov := range b {
						runs = append(runs, p.Path+" "+prov.Type.Obj.Name+" "+r.Law.Name)
					}
				}
			}
		}
	}
	slices.Sort(runs)
	slices.Sort(diags)
	return slices.Compact(runs), slices.Compact(diags)
}

// fixModule writes the module of one seed: ergo.mod, ops and impl.
func fixModule(seed uint64) map[string]string {
	r := rand.New(rand.NewPCG(seed, 0xf1c5))
	n := 1 + r.IntN(3)
	inc := make([]int, n)
	var ops strings.Builder
	for k := range n {
		inc[k] = -1
		include := ""
		if k > 0 && r.IntN(2) == 0 {
			inc[k] = r.IntN(k)
			include = fmt.Sprintf("..Op%d, ", inc[k])
		}
		law := ""
		if r.IntN(2) == 0 {
			law = fmt.Sprintf(", law L%d(v int) { v == v }", k)
		}
		fmt.Fprintf(&ops, "type Op%d { %sA%d() int%s }\n", k, include, k, law)
	}
	// names[k] are the operations Opk asks for.
	names := make([][]int, n)
	for k := range n {
		for j := k; j >= 0; j = inc[j] {
			names[k] = append(names[k], j)
		}
	}
	var impl strings.Builder
	impl.WriteString("import m/ops\nfunc keep(o ops.Op0) {}\n")
	for i := range 1 + r.IntN(3) {
		name := fmt.Sprintf("T%d", i)
		if r.IntN(2) == 0 {
			fmt.Fprintf(&impl, "type %s { v int }\n", name)
		} else {
			fmt.Fprintf(&impl, "type %s int\n", name)
		}
		has := map[int]bool{}
		for j := range n {
			switch r.IntN(3) {
			case 0: // fits
				has[j] = true
				fmt.Fprintf(&impl, "func A%d(x %s) int { 0 }\n", j, name)
			case 1: // the name only: another result type
				fmt.Fprintf(&impl, "func A%d(x %s) string { \"\" }\n", j, name)
			}
		}
		val := name + "{v: 1}"
		if !strings.Contains(impl.String(), "type "+name+" {") {
			val = name + "(1)"
		}
		for k := range n {
			fits := true
			for _, j := range names[k] {
				fits = fits && has[j]
			}
			if fits && r.IntN(2) == 0 {
				fmt.Fprintf(&impl, "func to%s%d() ops.Op%d { %s }\n", name, k, k, val)
			}
		}
	}
	// An operation type of impl with the operations of one of ops', used
	// as it: the fix writes an include.
	if k := r.IntN(n + 1); k < n {
		var members []string
		for _, j := range names[k] {
			members = append(members, fmt.Sprintf("A%d() int", j))
		}
		fmt.Fprintf(&impl, "type Local { %s }\n", strings.Join(members, ", "))
		fmt.Fprintf(&impl, "func asOps(l Local) ops.Op%d { l }\n", k)
	}
	return map[string]string{
		"ergo.mod":       "module m\n",
		"ops/ops.ergo":   ops.String(),
		"impl/impl.ergo": impl.String(),
	}
}
