package lower

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"path"
	"testing"
)

// TestTestModuleGoNamesItsIR: in the test module (LowerIRTestModule),
// the Go file of each package ergotestK differs whenever its IR file
// differs. go build keys the compile of ergotestK on its Go files and the
// relative -ergoir flag, never on the IR file, so an edit of a body alone
// (the same Go signatures, another IR) reused the old compile and its old
// verdict: `ergo test ./...` printed ok for a false assert. On seeded
// modules of two to four packages, one version and another whose
// package's body alone changes; it checks in process.
//
// Mutant: testmodule-ir-unkeyed (lowerTestModule returns its files
// without irKeyed).
func TestTestModuleGoNamesItsIR(t *testing.T) {
	source := func(c, want int) string {
		return fmt.Sprintf("func F(n int) int { n + %d }\n\nfunc G() int { F(0) }\n\ntest T { assert G() == %d }\n", c, want)
	}
	lowerModule := func(t *testing.T, cs []int) map[string][]byte {
		t.Helper()
		var units []Unit
		for k, c := range cs {
			p := fmt.Sprintf("gen/p%d", k)
			units = append(units, checkPackage(t, p, []pkgSource{{"/mod/" + p + "/p.ergo", source(c, c)}}, pkgImporter{}))
		}
		files, err := LowerIRTestModule(units)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string][]byte{}
		for _, f := range files {
			out[f.Path] = f.Data
		}
		return out
	}
	for seed := uint64(1); seed <= 4; seed++ {
		r := rand.New(rand.NewPCG(seed, seed^0x1e57))
		cs := make([]int, 2+r.IntN(3))
		for k := range cs {
			cs[k] = 1 + r.IntN(9)
		}
		edited := r.IntN(len(cs))
		cs2 := append([]int(nil), cs...)
		cs2[edited] += 1 + r.IntN(9)
		v1, v2 := lowerModule(t, cs), lowerModule(t, cs2)
		irDiffers := 0
		for k := range cs {
			dir := testPackageDir(k)
			ir := path.Join(dir, IRFileName)
			if bytes.Equal(v1[ir], v2[ir]) {
				continue
			}
			irDiffers++
			if bytes.Equal(v1[path.Join(dir, "main.go")], v2[path.Join(dir, "main.go")]) {
				t.Fatalf("seed %d: %s differs between the two versions and %s/main.go does not: go build would reuse the old compile\nreplay: go test -run '^TestTestModuleGoNamesItsIR$' ./internal/stage0/lower", seed, ir, dir)
			}
		}
		if irDiffers == 0 {
			t.Fatalf("seed %d: editing package %d's body changed no IR file", seed, edited)
		}
	}
}
