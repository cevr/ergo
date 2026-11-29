package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// nopathSeeds is TestNoPathIsTheWorkspace's number of seeds; ERGO_NOPATH_SEED=N
// replays one.
const nopathSeeds = 8

// TestNoPathIsTheWorkspace is WS-1's law (docs/specs/workspace.md, Discovery
// 1, 2 and 4). Over seeded trees (a single module at a version-control root,
// a monorepo with nested members, an ergo.work root, a module tree with no
// version control; the root marked by a .git folder or file, .jj or .hg),
// started in every folder of the tree:
//
//   - each of test, check, lint, fmt and fix with no PATH prints what it
//     prints with ROOT/..., ROOT being what a reference model of the root
//     rule (nopathRoot) names from that folder, and test, check, lint and
//     fmt print the verdicts of --fresh;
//   - test with no PATH runs exactly the packages of every member below
//     ROOT, nested members included (the model's import paths);
//   - build's plan with no PATH (buildPlan of the target the command line
//     defaults to) is its plan with ROOT/... and the model's main packages;
//   - at the root, the members tested in one run give each the lines it
//     gives tested alone (N members in one run == each alone);
//   - a member with a law no named context feeds reports it (S108) in the
//     default run of test and check, as the module judgment requires
//     (types.md, Laws), though no load of one package reports it.
//
// Mutants: nopath-default-folder, nopath-root-skips-work, nopath-root-vcs-
// needs-own-mod, nopath-root-mod-before-vcs, nopath-ws-root-no-nested,
// nopath-fmt-default-folder, nopath-fix-default-folder, nopath-build-
// refuses-pattern, nopath-build-every-package, test-cacheable-skips-
// module-judgment.
func TestNoPathIsTheWorkspace(t *testing.T) {
	seeds := []uint64{}
	for s := range uint64(nopathSeeds) {
		seeds = append(seeds, s)
	}
	if v := os.Getenv("ERGO_NOPATH_SEED"); v != "" {
		s, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seeds = []uint64{s}
	}
	for _, seed := range seeds {
		tree := genNopathTree(seed)
		dir := t.TempDir()
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			dir = real
		}
		writeFiles(t, dir, tree.files)
		fail := func(start, format string, args ...any) {
			t.Helper()
			var names []string
			for name := range tree.files {
				names = append(names, name)
			}
			sort.Strings(names)
			t.Fatalf("seed %d (%s), started in %q: %s\ntree: %v\nreplay: ERGO_NOPATH_SEED=%d go test -count=1 -run '^TestNoPathIsTheWorkspace$' ./cmd/ergo", seed, tree.kind, start, fmt.Sprintf(format, args...), names, seed)
		}
		for _, start := range tree.folders() {
			rootRel, ok := nopathRoot(tree.files, start)
			if !ok {
				fail(start, "the model names no root: the generator made a tree with none")
			}
			root := filepath.Join(dir, filepath.FromSlash(rootRel))
			pattern := filepath.Join(root, "...")
			t.Chdir(filepath.Join(dir, filepath.FromSlash(start)))
			for _, c := range []struct {
				name  string
				args  []string
				fresh bool
			}{
				{"test", nil, true},
				{"check", nil, true},
				{"lint", nil, true},
				{"fmt", []string{"--check"}, true},
				{"fix", []string{"--check", "--json"}, false},
			} {
				noPath := runNopath(t, append([]string{c.name}, c.args...))
				withRoot := runNopath(t, append(append([]string{c.name}, c.args...), pattern))
				if noPath != withRoot {
					fail(start, "ergo %s with no PATH and with %s differ:\nno PATH:\n%s\nROOT/...:\n%s", c.name, pattern, noPath, withRoot)
				}
				if c.fresh {
					fresh := runNopath(t, append(append([]string{c.name}, c.args...), "--fresh"))
					endFresh()
					if noPath != fresh {
						fail(start, "ergo %s and ergo %s --fresh differ:\ndefault:\n%s\n--fresh:\n%s", c.name, c.name, noPath, fresh)
					}
				}
				if c.name == "test" {
					if got, want := testedPackages(noPath), tree.packagesBelow(rootRel); !slices.Equal(got, want) {
						fail(start, "ergo test ran the packages %v, want every member's below %q: %v\n%s", got, rootRel, want, noPath)
					}
				}
				if (c.name == "test" || c.name == "check") && tree.unfedBelow(rootRel) && !strings.Contains(noPath, "S108") {
					fail(start, "ergo %s does not report the law no context feeds (S108):\n%s", c.name, noPath)
				}
			}
			opts, err := parseFileOptions("build", nil)
			if err != nil {
				fail(start, "ergo build with no PATH: %v", err)
			}
			got, err := buildPlan(opts.file)
			if err != nil {
				fail(start, "build plan of %s: %v", opts.file, err)
			}
			want, err := buildPlan(pattern)
			if err != nil {
				fail(start, "build plan of %s: %v", pattern, err)
			}
			var gotDirs, wantDirs, modelDirs []string
			for _, p := range got {
				gotDirs = append(gotDirs, p.Dir)
			}
			for _, p := range want {
				wantDirs = append(wantDirs, p.Dir)
			}
			for _, rel := range tree.mainsBelow(rootRel) {
				modelDirs = append(modelDirs, filepath.Join(dir, filepath.FromSlash(rel)))
			}
			slices.Sort(gotDirs)
			slices.Sort(wantDirs)
			if !slices.Equal(gotDirs, wantDirs) || !slices.Equal(gotDirs, modelDirs) {
				fail(start, "ergo build plans: no PATH %v, ROOT/... %v, model %v", gotDirs, wantDirs, modelDirs)
			}
			if start != rootRel {
				continue
			}
			// N members in one run == each alone. A member at the root
			// alone is the run itself, so the others are compared.
			var alone []string
			for _, m := range tree.membersBelow(rootRel) {
				if m != rootRel {
					alone = append(alone, packageBlocks(runNopath(t, []string{"test", filepath.Join(dir, filepath.FromSlash(m), "...")}))...)
				}
			}
			slices.Sort(alone)
			var one []string
			rootModule := tree.members[rootRel]
			for _, b := range packageBlocks(runNopath(t, []string{"test"})) {
				if rootModule == "" || !strings.HasPrefix(b, rootModule+"/") && !strings.HasPrefix(b, rootModule+":") {
					one = append(one, b)
				}
			}
			slices.Sort(one)
			if !slices.Equal(one, alone) {
				fail(start, "ergo test of every member in one run and of each alone differ:\none run:\n%s\nalone:\n%s", strings.Join(one, "\n"), strings.Join(alone, "\n"))
			}
		}
	}
}

// nopathMarked strips what differs between two runs of the same verdicts:
// a verdict's note on whether a proof answered it, and the summary lines
// that count them.
var nopathMarked = regexp.MustCompile(` \((evaluated|cached|proof [^)]*)\)`)

// runNopath runs the command line args in process and returns its exit
// status, stdout and stderr, less the lines that count proofs.
func runNopath(t *testing.T, args []string) string {
	t.Helper()
	capture := func() (*os.File, func() string) {
		f, err := os.CreateTemp(t.TempDir(), "out-")
		if err != nil {
			t.Fatal(err)
		}
		return f, func() string {
			if _, err := f.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			b, err := io.ReadAll(f)
			if err != nil {
				t.Fatal(err)
			}
			f.Close()
			return string(b)
		}
	}
	out, readOut := capture()
	errf, readErr := capture()
	savedOut, savedErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = out, errf
	err := command(args)
	os.Stdout, os.Stderr = savedOut, savedErr
	status := "exit 0"
	if err != nil {
		status = "exit " + strconv.Itoa(exitCodeOf(err)) + ": " + nopathMarked.ReplaceAllString(err.Error(), "")
	}
	var lines []string
	for i, text := range []string{readOut(), readErr()} {
		if i == 1 {
			lines = append(lines, nopathStderr)
		}
		for _, line := range strings.Split(text, "\n") {
			if line == "" || strings.HasPrefix(line, "ergo "+args[0]+": ") || strings.HasPrefix(line, "ergo: ") {
				continue
			}
			lines = append(lines, nopathMarked.ReplaceAllString(line, ""))
		}
	}
	return status + "\n" + strings.Join(lines, "\n")
}

// exitCodeOf is the exit status the command line gives err.
func exitCodeOf(err error) int {
	if e, ok := err.(exitStatusError); ok {
		return e.code
	}
	if _, ok := err.(usageError); ok {
		return 2
	}
	return 1
}

// testedPackages are the import paths of the "package P" lines of a test
// run, sorted.
func testedPackages(out string) []string {
	var got []string
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "package "); ok {
			got = append(got, p)
		}
	}
	slices.Sort(got)
	return got
}

// nopathStderr is the line runNopath puts between stdout and stderr.
const nopathStderr = "--- stderr"

// packageBlocks are a test run's stdout lines by package, each "P: LINE".
func packageBlocks(out string) []string {
	var blocks []string
	pkg := ""
	for _, line := range strings.Split(out, "\n")[1:] {
		if line == nopathStderr {
			break
		}
		if p, ok := strings.CutPrefix(line, "package "); ok {
			pkg = p
			continue
		}
		blocks = append(blocks, pkg+": "+line)
	}
	return blocks
}

// nopathTree is one generated tree: its files by slash path, and the
// model's facts about them.
type nopathTree struct {
	kind  string
	files map[string]string
	// members are the module folders, by slash path ("." the root), with
	// their module names; packages and mains are package folders.
	members  map[string]string
	packages []string
	mains    []string
	unfed    []string // members holding a law no context feeds
}

// genNopathTree draws a tree of one of four kinds, by seed modulo 4.
func genNopathTree(seed uint64) nopathTree {
	r := rand.New(rand.NewPCG(seed, 11))
	tr := nopathTree{files: map[string]string{}, members: map[string]string{}}
	marker := func(dir string) {
		switch r.IntN(4) {
		case 0:
			tr.files[path.Join(dir, ".git/HEAD")] = "ref: refs/heads/main\n"
		case 1:
			tr.files[path.Join(dir, ".git")] = "gitdir: /nonexistent/loop-probe-x\n"
		case 2:
			tr.files[path.Join(dir, ".jj/repo/store")] = "x\n"
		default:
			tr.files[path.Join(dir, ".hg/requires")] = "store\n"
		}
	}
	member := func(dir, module string) {
		tr.members[dir] = module
		tr.files[path.Join(dir, "ergo.mod")] = "module " + module + "\n"
	}
	pkg := func(dir string, k int) {
		want := k + 1
		if r.IntN(4) == 0 {
			want++ // a failing test
		}
		name := path.Base(dir)
		tr.files[path.Join(dir, name+".ergo")] = fmt.Sprintf("// F is n plus %d.\nfunc F(n int) int {\n\tn + %d\n}\n\ntest Fs {\n\tassert F(1) == %d\n}\n", k, k, want)
		tr.packages = append(tr.packages, dir)
	}
	main := func(dir string) {
		tr.files[path.Join(dir, "main.ergo")] = "func main() {}\n"
		tr.packages = append(tr.packages, dir)
		tr.mains = append(tr.mains, dir)
	}
	// The seeds 4 to 7 put a law no context feeds in the first member
	// extras draws for.
	unfed := seed%8 >= 4
	extras := func(m string) {
		if r.IntN(2) == 0 {
			main(path.Join(m, "cmd/tool"))
		}
		// A package that does not check refuses its module's shared load,
		// which judges the module (sketchfront.ErrNotShared): the seeds
		// with the unfed law draw none.
		if seed%8 < 4 && r.IntN(3) == 0 {
			tr.files[path.Join(m, "fx/fx.ergo")] = "type Bad {}\n\nfunc leaf() int fails Bad {\n\t1\n}\n\nfunc helper() int {\n\ttry leaf()\n}\n"
			tr.packages = append(tr.packages, path.Join(m, "fx"))
		}
		if unfed {
			unfed = false
			mod := tr.members[m]
			tr.files[path.Join(m, "dom/dom.ergo")] = "type Shape {\n\tArea() int,\n\tlaw Positive() { Area() > 0 },\n}\n\ntype Fn0 { F func(int) int } implements Shape\n\nfunc Area(s Fn0) int { s.F(1) }\n"
			tr.files[path.Join(m, "mem/mem.ergo")] = "import " + mod + "/dom\n\nfunc Size(s dom.Fn0) int { s.F(1) }\n"
			tr.packages = append(tr.packages, path.Join(m, "dom"), path.Join(m, "mem"))
			tr.unfed = append(tr.unfed, m)
		}
	}
	tr.files["docs/notes.txt"] = "notes\n"
	switch seed % 4 {
	case 0:
		tr.kind = "single module at a version-control root"
		marker(".")
		member(".", "r")
		pkg("a", 1)
		pkg("b/c", 2)
		extras(".")
	case 1:
		tr.kind = "monorepo with nested members"
		marker(".")
		member("m1", "m1")
		pkg("m1/a", 1)
		member("m1/inner", "inner")
		pkg("m1/inner/x", 2)
		member("m2", "m2")
		pkg("m2/y", 3)
		extras("m1")
		extras("m1/inner")
	case 2:
		tr.kind = "ergo.work root"
		tr.files["ergo.work"] = "version 2\n"
		if r.IntN(2) == 0 {
			marker(".")
		}
		member("m1", "m1")
		pkg("m1/a", 1)
		member("m2", "m2")
		marker("m2") // a nested repository: ergo.work still wins
		pkg("m2/b", 2)
		extras("m2")
	default:
		tr.kind = "no version control"
		member(".", "top")
		pkg("a", 1)
		member("sub", "sub")
		pkg("sub/b", 2)
		tr.files["sub/deep/notes.txt"] = "notes\n"
		extras("sub")
	}
	return tr
}

// folders are every folder of the tree but the hidden ones, root first.
func (tr nopathTree) folders() []string {
	seen := map[string]bool{".": true}
	out := []string{"."}
	for name := range tr.files {
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			if strings.Contains("/"+d, "/.") || seen[d] {
				continue
			}
			seen[d] = true
			out = append(out, d)
		}
	}
	sort.Strings(out[1:])
	return out
}

// nopathRoot is the model of the root rule from start: the nearest folder
// with an ergo.work, else the nearest version-control root with an
// ergo.mod at or below it, else the nearest folder with an ergo.mod.
func nopathRoot(files map[string]string, start string) (string, bool) {
	has := func(dir, name string) bool {
		p := path.Join(dir, name)
		for f := range files {
			if f == p || strings.HasPrefix(f, p+"/") {
				return true
			}
		}
		return false
	}
	modBelow := func(dir string) bool {
		for f := range files {
			if path.Base(f) == "ergo.mod" && (dir == "." || strings.HasPrefix(f, dir+"/")) {
				return true
			}
		}
		return false
	}
	var chain []string
	for d := start; ; d = path.Dir(d) {
		chain = append(chain, d)
		if d == "." {
			break
		}
	}
	for _, d := range chain {
		if has(d, "ergo.work") {
			return d, true
		}
	}
	for _, d := range chain {
		if (has(d, ".git") || has(d, ".jj") || has(d, ".hg")) && modBelow(d) {
			return d, true
		}
	}
	for _, d := range chain {
		if has(d, "ergo.mod") {
			return d, true
		}
	}
	return "", false
}

// below reports whether dir is root or under it.
func below(dir, root string) bool {
	return root == "." || dir == root || strings.HasPrefix(dir, root+"/")
}

// owner is the member that holds the package folder dir: the deepest
// member folder at or above it.
func (tr nopathTree) owner(dir string) string {
	best, depth := "", -2
	for m := range tr.members {
		d := strings.Count(m, "/")
		if m == "." {
			d = -1
		}
		if below(dir, m) && d > depth {
			best, depth = m, d
		}
	}
	return best
}

// packagesBelow are the import paths of the packages of every member
// below root, sorted.
func (tr nopathTree) packagesBelow(root string) []string {
	var out []string
	for _, p := range tr.packages {
		m := tr.owner(p)
		if !below(m, root) {
			continue
		}
		rel := strings.TrimPrefix(strings.TrimPrefix(p, m), "/")
		if m == "." {
			rel = p
		}
		out = append(out, path.Join(tr.members[m], rel))
	}
	slices.Sort(out)
	return out
}

// mainsBelow are the main package folders of every member below root.
func (tr nopathTree) mainsBelow(root string) []string {
	var out []string
	for _, p := range tr.mains {
		if below(tr.owner(p), root) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// membersBelow are the member folders below root.
func (tr nopathTree) membersBelow(root string) []string {
	var out []string
	for m := range tr.members {
		if below(m, root) {
			out = append(out, m)
		}
	}
	slices.Sort(out)
	return out
}

// unfedBelow reports whether a member below root holds the unfed law.
func (tr nopathTree) unfedBelow(root string) bool {
	for _, m := range tr.unfed {
		if below(m, root) {
			return true
		}
	}
	return false
}
