package main

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/build"
	"github.com/cevr/ergo/internal/stage0front"
)

// oneModule is a generated program of packages (TEST-one): package pI
// imports some pJ, J < I, and holds a test of a value its imports feed, a
// law that holds, and sometimes a failing test, a refuted law or a defect.
type oneModule struct {
	root    string
	sources string // every file, for a failing seed's report
	pkgs    []string
	// reaches holds the branches the program takes (TestModuleTestMatchesEachPackage).
	reaches map[string]bool
}

// writeOneModule writes the program of seed under a new folder.
func writeOneModule(t *testing.T, seed uint64) oneModule {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, seed^0x7e57))
	m := oneModule{root: physicalTempDir(t), reaches: map[string]bool{}}
	smokeWrite(t, m.root, "ergo.mod", "module genmod\n")
	n := 2 + r.IntN(3)
	defect := -1
	if r.IntN(2) == 0 {
		defect = r.IntN(n)
	}
	// The defect's kind is drawn from its own stream, so the rest of a
	// seed's program does not move with it.
	scriptDefect := rand.New(rand.NewPCG(seed, 0x5c71)).IntN(2) == 0
	ownScript := false
	values := make([]int, n)
	imported, escapes, records := make([]bool, n), make([]bool, n), make([]bool, n)
	var all strings.Builder
	for i := range n {
		var b strings.Builder
		if i == defect && scriptDefect {
			b.WriteString("import testing\n")
		}
		var imports []int
		for j := range i {
			if r.IntN(2) == 0 {
				imports = append(imports, j)
				imported[j] = true
				fmt.Fprintf(&b, "import genmod/p%d\n", j)
			}
		}
		c := 1 + r.IntN(9)
		values[i] = c
		sum := fmt.Sprintf("F%d(0)", i)
		for _, j := range imports {
			values[i] += values[j]
			sum += fmt.Sprintf(" + p%d.G%d()", j, j)
		}
		fmt.Fprintf(&b, "\nfunc F%d(n int) int { n + %d }\n\nfunc G%d() int { %s }\n\n", i, c, i, sum)
		want := values[i]
		if r.IntN(4) == 0 {
			want++ // a failing test
			m.reaches["fail"] = true
		}
		fmt.Fprintf(&b, "test T%d { assert G%d() == %d }\n\nlaw Keeps%d(n int) { F%d(n) - n == %d }\n", i, i, want, i, i, c)
		if r.IntN(4) == 0 {
			fmt.Fprintf(&b, "\nlaw Even%d(n int) { n %% 2 == 0 }\n", i)
			m.reaches["refuted"] = true
		}
		// A typed failure that escapes a test names its type, and a failed
		// property case prints its record argument: what a package's name
		// could reach in its report.
		fmt.Fprintf(&b, "\ntype Bad%d {}\n\nfunc Fail%d() fails Bad%d { Bad%d }\n\ntype Pt%d { X int }\n", i, i, i, i, i)
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "\ntest E%d { try Fail%d() }\n", i, i)
			escapes[i] = true
		}
		if len(imports) > 0 && r.IntN(2) == 0 {
			fmt.Fprintf(&b, "\ntest X%d { try p%d.Fail%d() }\n", i, imports[0], imports[0])
			m.reaches["escaped import"] = true
		}
		if r.IntN(2) == 0 {
			fmt.Fprintf(&b, "\ntest Q%d(p Pt%d) { assert p.X < 3 }\n", i, i)
			records[i] = true
		}
		fmt.Fprintf(&b, "\ntype Photos%d {\n\tGet(k string) int,\n}\n", i)
		switch {
		case i == defect && scriptDefect:
			// A Script's no-answer defect prints the operation type's
			// qualified name: its own package's as the root's own run
			// names it, main, or an import's under that import's name.
			photos := fmt.Sprintf("Photos%d", i)
			if len(imports) > 0 {
				photos = fmt.Sprintf("p%d.Photos%d", imports[0], imports[0])
				m.reaches["script defect over an imported type"] = true
			} else {
				ownScript = true
			}
			fmt.Fprintf(&b, "\ntest D%d {\n\tlet s = testing.Script[%s]{}\n\tlet n = with context { %s: s } { %s.Get(\"a\") }\n\tassert n == 0\n}\n", i, photos, photos, photos)
			m.reaches["defect"] = true
		case i == defect:
			// A package-init defect: it stops this package's run before
			// any test, and so the module run (docs/decisions.md
			// 2026-12-06). A test's body defect would let the later
			// packages run.
			fmt.Fprintf(&b, "\nfunc at%d(xs []int, i int) int { xs[i] }\n\nlet bad%d = at%d([]int{}, 1)\n", i, i, i)
			m.reaches["defect"] = true
		}
		name := fmt.Sprintf("p%d/p.ergo", i)
		smokeWrite(t, m.root, name, b.String())
		fmt.Fprintf(&all, "// %s\n%s\n", name, b.String())
		m.pkgs = append(m.pkgs, fmt.Sprintf("p%d", i))
	}
	// The branches that matter most are in a package another package
	// imports: one load checks it once, for both roles.
	for i := range n {
		if imported[i] && escapes[i] {
			m.reaches["escape in an imported package"] = true
		}
		if imported[i] && records[i] {
			m.reaches["record in an imported package"] = true
		}
		if imported[i] && i == defect && ownScript {
			m.reaches["script defect in an imported package"] = true
		}
		if imported[i] && i == defect {
			m.reaches["defect in an imported package"] = true
		}
	}
	m.sources = all.String()
	return m
}

// TestModuleTestMatchesEachPackage is the TEST-one property: on generated
// programs of packages, `ergo test DIR/...`, which checks the module once
// and runs one test binary, prints for each package what `ergo test` of
// that package alone prints, writes the same receipt, and exits as the
// recursive command's rule reads the packages' own exits (a package-init
// defect stops the run; a test's or law's body defect lets it go on). The
// packages' own runs are the reference: each builds its own
// test binary. It builds Go because the claim is about the linked test
// binary's reports, receipts and exit status, which no in-process check
// produces. A failing seed prints the program and the replay command.
func TestModuleTestMatchesEachPackage(t *testing.T) {
	needsBuild(t)
	bin := buildTestCLI(t)
	reached := map[string]bool{}
	defer func() {
		// The seeds reach a failed test, a refuted law and a package-init
		// defect, which stops the run before later packages.
		for _, branch := range []string{"fail", "refuted", "defect", "escaped import", "escape in an imported package", "record in an imported package", "defect in an imported package", "script defect in an imported package", "script defect over an imported type"} {
			if !reached[branch] {
				t.Errorf("no seed reaches a %s; choose seeds that do", branch)
			}
		}
	}()
	for _, seed := range []uint64{3, 11, 42, 7, 23, 58} {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			m := writeOneModule(t, seed)
			for branch := range m.reaches {
				reached[branch] = true
			}
			xdg, tmp := filepath.Join(t.TempDir(), "xdg"), t.TempDir()
			fail := func(format string, args ...any) {
				t.Helper()
				t.Fatalf("seed %d: %s\n%sreplay: go test ./cmd/ergo -count=1 -run '^TestModuleTestMatchesEachPackage/%d$'", seed, fmt.Sprintf(format, args...), m.sources, seed)
			}
			packages, err := stage0front.DiscoverPackages(m.root)
			if err != nil {
				t.Fatal(err)
			}
			flags := []string{"--seed", fmt.Sprint(seed)}
			// The reference: each package alone, composed by the recursive
			// command's rule.
			var wantOut, wantErr strings.Builder
			wantCode := 0
			for _, pkg := range packages {
				receipt := filepath.Join(m.root, "want", filepath.FromSlash(pkg.Path)+".json")
				if err := os.MkdirAll(filepath.Dir(receipt), 0o755); err != nil {
					t.Fatal(err)
				}
				out, errText, code := testRunCLI(t, bin, m.root, xdg, tmp, append([]string{"test", pkg.Dir, "--receipt", receipt}, flags...)...)
				wantOut.WriteString("package " + pkg.Path + "\n" + out)
				wantErr.WriteString(withoutBuildNote(errText))
				if code > 1 {
					wantCode = code
					// A body defect reaches the run's summary and the
					// run goes on (docs/decisions.md 2026-12-06); a
					// package-init defect stops before it.
					if !reachedSummary([]byte(out)) {
						break
					}
					continue
				}
				wantCode = max(wantCode, code)
			}
			// Each run starts from the same clean module without any
			// ergo.cases file the reference loop recorded.
			if err := os.Remove(filepath.Join(m.root, "ergo.cases")); err != nil && !os.IsNotExist(err) {
				t.Fatal(err)
			}
			// The shared run links once (one go build, one shared test
			// module, no fallback). It links with go build (the reference
			// path), since a direct build (BUILD-direct) calls the go
			// command only to plan, and uses its own XDG cache so the
			// reference loop's stored binaries never bypass the shared link.
			gotXdg := filepath.Join(t.TempDir(), "got-xdg")
			report := filepath.Join(t.TempDir(), "stage.json")
			command := exec.Command(bin, append([]string{"test", "./...", "--receipt", filepath.Join(m.root, "got")}, flags...)...)
			command.Dir = m.root
			command.Env = append(os.Environ(), "XDG_CACHE_HOME="+gotXdg, "TMPDIR="+tmp, sharedIRC(t), build.GoBuildVariable+"=go", "ERGO_STAGE_REPORT="+report)
			stdout, stderr, code := runSmokeCommand(t, command)
			out, errText := string(stdout), withoutBuildNote(string(stderr))
			if out != wantOut.String() || code != wantCode {
				fail("ergo test ./...: exit %d, want %d\n--- stdout\n%s--- each package\n%s", code, wantCode, out, wantOut.String())
			}
			if withoutBuildNote(errText) != withoutBuildNote(wantErr.String()) {
				fail("ergo test ./...: stderr\n%s--- each package\n%s", errText, wantErr.String())
			}
			counts := readStageReport(t, report)
			if counts["modules_lowered"] != 1 || counts["shared_test_modules"] != 1 || counts["shared_fallbacks"] != 0 {
				fail("ergo test ./... stage report: modules_lowered=%d shared_test_modules=%d shared_fallbacks=%d, want 1, 1, 0",
					counts["modules_lowered"], counts["shared_test_modules"], counts["shared_fallbacks"])
			}
			for _, pkg := range packages {
				rel := filepath.FromSlash(pkg.Path) + ".json"
				want, wantRead := os.ReadFile(filepath.Join(m.root, "want", rel))
				got, gotRead := os.ReadFile(filepath.Join(m.root, "got", rel))
				if (wantRead == nil) != (gotRead == nil) || !bytes.Equal(got, want) {
					fail("receipt %s:\n%s\nwant\n%s", rel, got, want)
				}
			}
		})
	}
}

// TestModuleCheckMatchesEachPackage is the property of the shared check
// (TEST-one round 2): on the generated programs of packages, `ergo check
// DIR/...` loads the module once and prints, for each package, the
// envelope and evaluation that `ergo check` of that package alone prints,
// and exits as the recursive command's rule reads the packages' own exits.
// The packages' own checks are the reference. It runs in process: check
// builds no Go. A failing seed prints the program and the replay command.
func TestModuleCheckMatchesEachPackage(t *testing.T) {
	// Both runs evaluate every law: with the verdict store on, the shared
	// check would report as cached what each package's check stored.
	t.Setenv("ERGO_LAWCACHE", "off")
	reached := map[string]bool{}
	for _, seed := range []uint64{3, 11, 42, 7, 23, 58} {
		m := writeOneModule(t, seed)
		for branch := range m.reaches {
			reached[branch] = true
		}
		fail := func(format string, args ...any) {
			t.Helper()
			t.Fatalf("seed %d: %s\n%sreplay: go test ./cmd/ergo -count=1 -run '^TestModuleCheckMatchesEachPackage$'", seed, fmt.Sprintf(format, args...), m.sources)
		}
		packages, err := stage0front.DiscoverPackages(m.root)
		if err != nil {
			t.Fatal(err)
		}
		var want []byte
		wantCode := 0
		for _, pkg := range packages {
			out, code := checkInProcess(t, pkg.Dir)
			want = append(want, out...)
			if code > 1 {
				wantCode = code
				break
			}
			wantCode = max(wantCode, code)
		}
		before := stage0front.WorkDone()
		got, code := checkInProcess(t, filepath.Join(m.root, "..."))
		if loads := stage0front.WorkDone().Loads - before.Loads; loads != 1 {
			fail("ergo check ./... loaded the module %d times, want once", loads)
		}
		if !bytes.Equal(got, want) || code != wantCode {
			fail("ergo check ./...: exit %d, want %d\n--- stdout\n%s\n--- each package\n%s", code, wantCode, got, want)
		}
	}
	for _, branch := range []string{"escape in an imported package", "script defect in an imported package"} {
		if !reached[branch] {
			t.Errorf("no seed reaches a %s; choose seeds that do", branch)
		}
	}
}

// TestModuleTestWorksOnce is TEST-one's counted work guard: a shared run
// over K generated packages loads the module once, checks each package
// once (one check serves as its importers' import and as its own test
// build's root), and links once; each package's analysis reads
// the same texts as checking it alone (its revision). The link is the go
// command's, replaced by a process that builds nothing: the count is the
// claim, not the binary.
func TestModuleTestWorksOnce(t *testing.T) {
	for _, seed := range []uint64{5, 17} {
		m := writeOneModule(t, seed)
		packages, err := stage0front.DiscoverPackages(m.root)
		if err != nil {
			t.Fatal(err)
		}
		dirs := make([]string, len(packages))
		for i, p := range packages {
			dirs[i] = p.Dir
		}
		before := stage0front.WorkDone()
		platform, err := platformOf("", false, os.Getenv("GOOS"), os.Getenv("GOARCH"))
		if err != nil {
			t.Fatal(err)
		}
		analyses, err := stage0front.CheckPackages(dirs, platform)
		if err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, m.sources)
		}
		checked := stage0front.WorkDone()
		if loads, checks := checked.Loads-before.Loads, checked.Checks-before.Checks; loads != 1 || checks != int64(len(dirs)) {
			t.Fatalf("seed %d: %d loads and %d checks of %d packages; want 1 load and one check of each package\n%s", seed, loads, checks, len(dirs), m.sources)
		}
		for i, a := range analyses {
			alone, err := stage0front.CheckDir(dirs[i])
			if err != nil {
				t.Fatal(err)
			}
			if a.Text() != alone.Text() {
				t.Fatalf("seed %d: package %s reads other texts than its own check\n%s", seed, packages[i].Path, m.sources)
			}
		}
		linked := stage0front.WorkDone()
		if _, err := stage0front.BuildTests(analyses, stage0front.BuildRequest{
			Output:    filepath.Join(t.TempDir(), "module.test"),
			Cache:     build.Cache{Root: t.TempDir()},
			Toolchain: build.Toolchain{Go: "true"},
			Stderr:    &bytes.Buffer{},
		}); err != nil {
			t.Fatalf("seed %d: %v\n%s", seed, err, m.sources)
		}
		if links := stage0front.WorkDone().Links - linked.Links; links != 1 {
			t.Fatalf("seed %d: %d links of %d packages; want one", seed, links, len(dirs))
		}
	}
}
