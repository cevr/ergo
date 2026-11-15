package lower

import (
	"strings"
	"testing"
)

// TestSplitStdNamesNoProgramFile: one program under two root file names
// lowers its std and shared packages to the same bytes, so Go's cache
// compiles them once for both (FT12). It kills the mutant
// ft12-split-header-names-program (the root's header, which names the
// program's first file, written into every package); no other test
// compares two programs' split packages.
func TestSplitStdNamesNoProgramFile(t *testing.T) {
	const text = `import strings
import slices

func main() needs Console {
	let xs = slices.Filter([]int{1, 2, 3, 4}, func(x int) bool { x % 2 == 0 })
	Console.Println(strings.ToUpper("n\(len(xs))"))
}
`
	lowerAs := func(file string) map[string]string {
		u := checkPackage(t, "main", []pkgSource{{"/split/" + file, text}}, pkgImporter{})
		files, rep, err := lowerSplit(u, false, programModule)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Std < 2 {
			t.Fatalf("%s: the program did not split into two std packages: %+v", file, rep)
		}
		out := map[string]string{}
		for _, f := range files {
			if f.Path != "main.go" && strings.HasSuffix(f.Path, ".go") {
				out[f.Path] = string(f.Data)
			}
		}
		return out
	}
	a, b := lowerAs("main.ergo"), lowerAs("other.ergo")
	if len(a) != len(b) {
		t.Fatalf("the two lowerings have %d and %d packages below the root", len(a), len(b))
	}
	for p, ga := range a {
		if gb := b[p]; ga != gb {
			t.Errorf("%s differs between main.ergo and other.ergo:\n%s\n----\n%s", p, ga, gb)
		}
	}
}
