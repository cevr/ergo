package selfhostcheck

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ergo.local/prototype/internal/experimental/irspike"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketchfront"
	"ergo.local/prototype/internal/testwait"
)

// TestIRS4R3Cutover kills lower-s4r3-* mutants: a library package is
// lowered with the program that reaches it (lower.PackageInProgram,
// irdump's programOf), as the Go builder lowers it. Its unions take the
// program's flat form (a match and an injection in the fixture's
// producer, a match in std's semver and decimal under std's own program)
// and its calls the program's rewrite scope (producer.Scale), where they
// stopped before at "unproved union layout" and "rewrite scope not known";
// and a 0..end range of int with a computed end takes Go's counted form,
// a Range temp and a count loop (PortS4r3Tri, PortS4r3Steps), where it
// stopped at "computed end takes counted form", as does a range whose
// start is not a constant zero (PortS4r3Span, PortS4r3FromOne), where it
// stopped at "nonzero start takes counted form"; and a non-method that
// fails with one declared record lowers as Go's flat worker and wrapper
// (PortS4r3Check, Pick, Scaled, Guard and their ...Flat workers), where it
// stopped at "non-flat method required"; and a direct call of a proved
// pure function may sit in a fallible frame (PortS4r3Doubled) and in or
// after a branch (PortS4r3Branchy), where it stopped at "fallible frame
// contains a call" and "direct call decision"; and a later pure call
// equal to a let's reads the let, as Go's merge pass writes it
// (PortS4r3Merged, PortS4r3Both; never through a let mut: PortS4r3Moving),
// where it stopped at "call twice of one callee (merge)"; and a
// loop-invariant pure call that is a let's or an assignment's whole value
// in a loop runs once, its value and flag declared before the loop, as Go's
// ir_memo.go writes it (PortS4r3Memo, PortS4r3MemoSet), where it stopped at
// "direct call decision"; and a generic function whose error-row parameter
// Go erases builds, its record parameter spelled with the type-kinded
// arguments only and the function a method where those match Go's
// (PortS4r3JobName, PortS4r3JobTries), where it stopped at "generic: row
// parameter"; and a closed call is folded at build time as Go's
// ir_constfold.go folds it, the table computed by compiler/fold (through
// compiler/cmd/folddump) and read by irdump's -folds: a basic value is its
// constant (PortS4r3FoldSum, PortS4r3FoldGreet), a refused fold a plain
// call (PortS4r3FoldKept), where it stopped at "call on constants (fold)";
// and a fallible function of no parameter splits as Go splits it
// (PortS4r3NoArgs, PortS4r3NoArgsUnit and their ...Flat workers), where it
// stopped at "flat: no parameters"; os.Exit as a failure member takes its runtime
// spelling, runtime/v1.Exit with a runtime/v1.Code field (PortS4r3Leave), where
// it stopped at "SHAPES: imported failure spelling", and a constant of a
// named scalar field takes the field's type (PortS4r3Mint, and Leave's
// Code: 4), where it stopped at "untyped field value"; and a loop in a fallible
// body is a statement whose returns are exits (PortS4r3Sum, PortS4r3Scan),
// where it stopped at "fallible body must have a value tail".
// foldSitesOnly checks the table's law over the whole manifest.
//
// It builds compiler/cmd/irdump and runs it because the Ergo side is a
// whole compiled program, as TestCompilerIRAgreesWithBuilder's is.
func TestIRS4R3Cutover(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	bin := filepath.Join(t.TempDir(), "irdump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", bin, "./cmd/irdump"); err != nil {
		t.Fatalf("ergo build ./cmd/irdump: %v\n%s", err, o)
	}
	foldBin := filepath.Join(t.TempDir(), "folddump")
	if o, err := runCompiler(t, ctx, ergoCLI(t, ctx), "build", "-o", foldBin, "./cmd/folddump"); err != nil {
		t.Fatalf("ergo build ./cmd/folddump: %v\n%s", err, o)
	}
	fixture := filepath.Join(repoRoot(), "internal", "selfhostcheck", "testdata", "bind", "port_s4r3")
	readerDir, producerDir := filepath.Join(fixture, "reader"), filepath.Join(fixture, "producer")
	u, err := irspike.Load(readerDir)
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	line := func(name, dir string, pkg *check.Package) string {
		_, ext := goKinds(pkg)
		_, foreign := goTypes(pkg)
		e, f := filepath.Join(tmp, name+"-ext"), filepath.Join(tmp, name+"-foreign")
		writeLines(t, e, ext)
		writeLines(t, f, foreign)
		return strings.Join(append([]string{importPath(dir, pkg), e, f}, ergoFiles(t, dir)...), " ")
	}
	var producerPkg *check.Package
	for _, imp := range u.Imports {
		if imp.Package != nil && len(imp.Sources) > 0 && filepath.Dir(imp.Sources[0].Path) == producerDir {
			producerPkg = imp.Package
		}
	}
	if producerPkg == nil {
		t.Fatal("reader's unit holds no producer")
	}
	bases := []string{stdDir()}
	for _, p := range []string{"option", "collections", "core", "bits", "strings", "utf8", "semver", "decimal", "filepath", "os"} {
		bases = append(bases, filepath.Join(stdDir(), p))
	}
	lines := make([]string, len(bases))
	eachGoPackage(bases, func(i int, pkg *check.Package) {
		lines[i] = line(fmt.Sprintf("base%d", i), bases[i], pkg)
	})
	for i, l := range lines {
		if l == "" {
			t.Fatalf("std %s did not check", bases[i])
		}
	}
	readerPath := importPath(readerDir, u.Package)
	manifest := filepath.Join(tmp, "manifest")
	writeLines(t, manifest, append(lines, line("producer", producerDir, producerPkg), line("reader", readerDir, u.Package)))
	roots, tests := filepath.Join(tmp, "roots"), filepath.Join(tmp, "tests")
	writeLines(t, roots, []string{readerPath})
	writeLines(t, tests, []string{readerPath})

	paths := irPathIDs{}
	goIdx := irGoIndex{}
	if err := indexGoIR(t, paths, goIdx, irGoProgram{u: u, tests: true, dir: readerDir, module: fixture, reach: ownFuncs(u, map[string]bool{})}); err != nil {
		t.Fatal(err)
	}
	var stdReach []*check.Func
	for _, spec := range []struct{ pkg, fn string }{
		{"semver", "isX"},
		{"semver", "num"},
		{"decimal", "bumps"},
	} {
		p, err := check.Std.Import(spec.pkg)
		if err != nil {
			t.Fatal(err)
		}
		var found *check.Func
		for _, fn := range p.Funcs {
			if fn.Name == spec.fn {
				found = fn
			}
		}
		if found == nil {
			t.Fatalf("std %s.%s not found", spec.pkg, spec.fn)
		}
		stdReach = append(stdReach, found)
	}
	const stdProgramDir = "/ergo-std-program"
	su, err := sketchfront.IRSpikeUnit(sketchfront.Check("func main() {}\n"), filepath.Join(stdProgramDir, "std.ergo"))
	if err != nil {
		t.Fatal(err)
	}
	su.Root = stdProgramDir
	if err := indexGoIR(t, paths, goIdx, irGoProgram{u: su, module: stdProgramDir, reach: stdReach}); err != nil {
		t.Fatal(err)
	}

	type emission struct {
		key  irKey
		path string
		data []byte
	}
	folds := filepath.Join(tmp, "folds")
	writeLines(t, folds, runDump(t, ctx, foldBin, "-std", stdDir(), "-corpus", manifest))
	withFolds := runDump(t, ctx, bin, "-std", stdDir(), "-roots", roots, "-tests", tests, "-folds", folds, "-corpus", manifest)
	foldSitesOnly(t, manifest, folds, runDump(t, ctx, bin, "-std", stdDir(), "-roots", roots, "-tests", tests, "-corpus", manifest), withFolds)
	emitted := map[string]emission{}
	var files, stops []string
	for _, l := range withFolds {
		kind, rest, _ := strings.Cut(l, " ")
		switch kind {
		case "@pkg":
			files = nil
		case "P":
			_, path, _ := strings.Cut(rest, " ")
			files = append(files, path)
		case "S":
			stops = append(stops, l)
		case "F":
			f := strings.SplitN(rest, " ", 3)
			var fn irFunc
			if err := json.Unmarshal([]byte(f[2]), &fn); err != nil {
				t.Fatalf("unmarshal IR: %v", err)
			}
			if err := irMapFiles(&fn, files, paths); err != nil {
				t.Fatal(err)
			}
			got, err := json.Marshal(&fn)
			if err != nil {
				t.Fatal(err)
			}
			emitted[fn.Name] = emission{irKey{fn.Pos[0], fn.Pos[1], fn.Pos[2]}, f[0], got}
		}
	}
	for _, want := range []string{
		"PortS4r3Area",
		"PortS4r3Tri",
		"PortS4r3Steps",
		"PortS4r3Span",
		"PortS4r3FromOne",
		"PortS4r3Check",
		"PortS4r3CheckFlat",
		"PortS4r3Pick",
		"PortS4r3PickFlat",
		"PortS4r3Guard",
		"PortS4r3Scaled",
		"PortS4r3ScaledFlat",
		"PortS4r3GuardFlat",
		"PortS4r3Branchy",
		"PortS4r3Merged",
		"PortS4r3Both",
		"PortS4r3Moving",
		"PortS4r3Job.PortS4r3JobName",
		"PortS4r3JobTries",
		"PortS4r3FoldSum",
		"PortS4r3FoldGreet",
		"PortS4r3FoldKept",
		"PortS4r3Memo",
		"PortS4r3MemoSet",
		"PortS4r3Doubled",
		"PortS4r3DoubledFlat",
		"PortS4r3NoArgs",
		"PortS4r3NoArgsFlat",
		"PortS4r3NoArgsUnit",
		"PortS4r3NoArgsUnitFlat",
		"PortS4r3Leave",
		"PortS4r3Mint",
		"PortS4r3Sum",
		"PortS4r3SumFlat",
		"PortS4r3Scan",
		"ports4r3demo_sproducer__Area",
		"ports4r3demo_sproducer__MakeSquare",
		"ports4r3demo_sproducer__Scale",
		"ports4r3demo_sproducer__Double",
		"semver__isX",
		"semver__num",
		"decimal__bumps",
	} {
		got, ok := emitted[want]
		if !ok {
			t.Fatalf("s4r3 build did not emit %s (stops: %v)", want, relevantStops(stops))
		}
		res := goIdx.compare(got.key, irWitnessSite{got.path, "0", want}, got.data, false, nil)
		if res.match < 0 {
			t.Fatalf("s4r3 %s differed from Go (%s)\nergo: %s\n  go: %v", want, res.cause, got.data, res.wants)
		}
	}
}

func relevantStops(stops []string) []string {
	var out []string
	for _, s := range stops {
		if strings.Contains(s, "port_s4r3") || strings.Contains(s, "/semver/") || strings.Contains(s, "/decimal/") {
			out = append(out, s)
		}
	}
	return out
}

// foldSitesOnly checks the fold table's law on the fixture's whole
// manifest: lowering with no table is lowering with an empty one, and a
// table entry changes only the function that holds its site. So every
// function line (F or S, by declaration) of the run with the table equals
// the run without it, except a function whose text, from its declaration
// to the next function's, holds a site of the table; and some function
// changes.
func foldSitesOnly(t *testing.T, manifest, folds string, without, with []string) {
	t.Helper()
	files := map[string][]string{}
	for _, l := range readLines(t, manifest) {
		if g := strings.Fields(l); len(g) > 3 {
			files[g[0]] = g[3:]
		}
	}
	sites := map[string][]int{}
	for _, l := range readLines(t, folds) {
		key, _, _ := strings.Cut(l, "\t")
		k := strings.Split(key, "|")
		if len(k) != 3 {
			t.Fatalf("fold table key %q", key)
		}
		fi, _ := strconv.Atoi(k[1])
		off, _ := strconv.Atoi(k[2])
		if fs := files[k[0]]; fi < len(fs) {
			sites[fs[fi]] = append(sites[fs[fi]], off)
		} else {
			t.Fatalf("fold table key %q names no manifest file", key)
		}
	}
	decl := func(ls []string) map[string]string {
		m := map[string]string{}
		for _, l := range ls {
			kind, rest, _ := strings.Cut(l, " ")
			if kind != "F" && kind != "S" {
				continue
			}
			f := strings.SplitN(rest, " ", 3)
			if len(f) == 3 {
				m[f[0]+" "+f[1]] = l
			}
		}
		return m
	}
	a, b := decl(without), decl(with)
	if len(a) != len(b) {
		t.Fatalf("fold table changed the functions lowered: %d without, %d with", len(a), len(b))
	}
	starts := map[string][]int{}
	for k := range a {
		path, off, _ := strings.Cut(k, " ")
		n, _ := strconv.Atoi(off)
		starts[path] = append(starts[path], n)
	}
	changed := 0
	for k, l := range a {
		if b[k] == l {
			continue
		}
		path, off, _ := strings.Cut(k, " ")
		lo, _ := strconv.Atoi(off)
		hi := int(^uint(0) >> 1)
		for _, n := range starts[path] {
			if n > lo && n < hi {
				hi = n
			}
		}
		held := false
		for _, at := range sites[path] {
			held = held || at >= lo && at < hi
		}
		if !held {
			t.Fatalf("fold table changed %s, which holds no fold site:\nwithout: %.300s\n   with: %.300s", k, l, b[k])
		}
		changed++
	}
	if changed == 0 {
		t.Fatal("fold table changed no function")
	}
}

func readLines(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return lines(string(b))
}
