package linked

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testinputs"
)

func TestMain(m *testing.M) { os.Exit(testinputs.Main(m)) }

// A stamp vouches for exactly the generation it records: Fresh is true for
// the files and inputs Stamp was given, and false once the inputs digest
// differs, any listed file's bytes differ, or a listed file is missing.
// Checked over seeded generations of 1 to 6 files. A false Fresh only
// costs TestLinkedGoIsFresh a regeneration; a wrong true would pass a
// stale file in the fast tier. Mutants it catches, which no other test
// does (TestLinkedGoIsFresh's repository is fresh, so it never sees a
// wrong true): Fresh not comparing the inputs digest
// (linked-fresh-inputs-ignored) or the files' hashes
// (linked-fresh-hash-ignored).
func TestStampVouchesOnlyForItsGeneration(t *testing.T) {
	r := rand.New(rand.NewPCG(20261119, 7))
	for seed := range 500 {
		files := map[string][]byte{}
		for i := range r.IntN(6) + 1 {
			data := make([]byte, r.IntN(64))
			for j := range data {
				data[j] = byte(r.UintN(256))
			}
			files[fmt.Sprintf("internal/linked/p%d/f%d.go", r.IntN(3), i)] = data
		}
		inputs := fmt.Sprintf("%016x", r.Uint64())
		stamp := Stamp(inputs, files)
		disk := map[string][]byte{}
		for k, v := range files {
			disk[k] = append([]byte(nil), v...)
		}
		read := func(rel string) ([]byte, error) {
			if d, ok := disk[rel]; ok {
				return d, nil
			}
			return nil, errors.New("missing")
		}
		if !Fresh(stamp, inputs, read) {
			t.Fatalf("seed %d: a stamp does not vouch for its own generation", seed)
		}
		if Fresh(stamp, inputs+"0", read) {
			t.Fatalf("seed %d: a stamp vouches for other inputs", seed)
		}
		rel := Sorted(files)[r.IntN(len(files))]
		saved := disk[rel]
		disk[rel] = append(append([]byte(nil), saved...), byte(r.UintN(256)))
		if Fresh(stamp, inputs, read) {
			t.Fatalf("seed %d: a stamp vouches for an edited %s", seed, rel)
		}
		delete(disk, rel)
		if Fresh(stamp, inputs, read) {
			t.Fatalf("seed %d: a stamp vouches for a missing %s", seed, rel)
		}
		disk[rel] = saved
	}
}

// The checked-in generation is the pinned stage0 (docs/specs/stage0-bump.md),
// on this repository's real generator inputs: a commit that edits only
// compiler/** or std/** Ergo (every such file at once, with the std
// snapshot its tools rewrite) leaves the generator digest, so generated.sum
// stays as it is and TestLinkedGoIsFresh green; a commit that edits one Go
// file of the generator's closure (each of std's, go.mod, a linked module
// kept in internal/linked, and seeded others) without regenerating changes
// it, so TestLinkedGoIsFresh fails. Mutants linked-compiler-not-pinned,
// linked-std-ergo-not-pinned, linked-snapshot-not-pinned (the first half),
// linked-std-go-pinned and linked-lags-everything (the second).
func TestErgoEditsKeepTheStage0Pin(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	files, err := generatorInputs(root)
	if err != nil {
		t.Fatal(err)
	}
	digest := func(edited func(rel string) bool) string {
		read := func(f string) ([]byte, error) {
			data, err := os.ReadFile(f)
			rel, _ := filepath.Rel(root, f)
			if err == nil && edited(filepath.ToSlash(rel)) {
				data = append(data, "\n// edited\n"...)
			}
			return data, err
		}
		d, err := digestOf(root, files, read)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	pinned := digest(func(string) bool { return false })
	ergoCommit := func(rel string) bool {
		switch rel {
		case "internal/stage0front/stdsnap/std.snap", "internal/stage0front/stdsnap_gen.go":
			return true
		}
		if !strings.HasPrefix(rel, "compiler/") && !strings.HasPrefix(rel, "std/") {
			return false
		}
		return slices.Contains([]string{".ergo", ".laws", ".cases", ".mod", ".gen"}, filepath.Ext(rel))
	}
	var compilerErgo, stdErgo int
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		switch rel = filepath.ToSlash(rel); {
		case strings.HasPrefix(rel, "compiler/") && strings.HasSuffix(rel, ".ergo"):
			compilerErgo++
		case strings.HasPrefix(rel, "std/") && strings.HasSuffix(rel, ".ergo"):
			stdErgo++
		}
	}
	if compilerErgo == 0 || stdErgo == 0 {
		t.Fatalf("the generator's inputs hold %d compiler and %d std Ergo files: the law tests nothing", compilerErgo, stdErgo)
	}
	if digest(ergoCommit) != pinned {
		t.Fatal("an edit of compiler/** and std/** Ergo alone changes the generator digest: generated.sum would change and TestLinkedGoIsFresh fail on every compiler commit")
	}
	var goFiles, picked []string
	module := false
	for _, f := range files {
		rel, _ := filepath.Rel(root, f)
		rel = filepath.ToSlash(rel)
		switch {
		case rel == "go.mod":
			picked = append(picked, rel)
		case strings.HasPrefix(rel, "internal/linked/code/ergo/") && !module:
			module = true
			picked = append(picked, rel)
		case strings.HasSuffix(rel, ".go") && strings.HasPrefix(rel, "std/"):
			picked = append(picked, rel)
		case strings.HasSuffix(rel, ".go") && !ergoCommit(rel):
			goFiles = append(goFiles, rel)
		}
	}
	r := rand.New(rand.NewPCG(20261201, 5))
	for range 6 {
		picked = append(picked, goFiles[r.IntN(len(goFiles))])
	}
	for _, rel := range picked {
		if digest(func(f string) bool { return f == rel }) == pinned {
			t.Errorf("an edit of %s, a generator input, leaves the generator digest: TestLinkedGoIsFresh would pass a stale generation", rel)
		}
	}
}

// The generator's inputs are the one target's closure (linux/amd64)
// whatever the host's platform, so the stamp written on linux vouches on a
// darwin host. Mutant linked-digest-host-platform.
func TestGeneratorInputsIgnoreTheHost(t *testing.T) {
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	linux, err := generatorInputs(root)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOOS", "darwin")
	t.Setenv("GOARCH", "arm64")
	t.Setenv("CGO_ENABLED", "0")
	mac, err := generatorInputs(root)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(linux, mac) {
		t.Errorf("a darwin/arm64 host lists other generator inputs than a linux one:\nonly on darwin: %v\nonly on linux: %v", minus(mac, linux), minus(linux, mac))
	}
}

func minus(a, b []string) []string {
	var out []string
	for _, f := range a {
		if !slices.Contains(b, f) {
			out = append(out, f)
		}
	}
	return out
}
