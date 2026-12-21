package build

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestGoBuildRefusesAnUnkeyedIR: go build's action (Toolchain.command)
// builds a module only when each package's IR file is named, by its
// digest, at the end of a Go file of its package (irKeys): keyed, its
// argv names the IR; with no line, or with another IR's digest, it is an
// internal compiler error. Without the guard an unkeyed package compiled
// from a stale cache entry: the test module's IR (MODULE-TEST-REDS) made
// ergo test ./... print ok for a false assert. Seeded IR files, with and
// without a head (which the digest leaves out); it checks in process.
//
// Mutants: irkeys-skipped (irKeys refuses nothing); irkeys-line-not-digest
// (irKeys accepts any key line, whatever digest it names).
func TestGoBuildRefusesAnUnkeyedIR(t *testing.T) {
	for seed := uint64(1); seed <= 4; seed++ {
		r := rand.New(rand.NewPCG(seed, seed^0x1e7))
		ir := fmt.Sprintf(`{"bodies":[{"name":"F","n":%d}]}`, r.IntN(1000))
		other := fmt.Sprintf(`{"bodies":[{"name":"F","n":%d}]}`, 1000+r.IntN(1000))
		headed := ir
		if r.IntN(2) == 0 {
			headed = strings.TrimSuffix(ir, "}") + fmt.Sprintf(`,"head":{"n":%d}}`, r.IntN(9))
		}
		code := "package sub\n\nfunc F() int { return 0 }\n"
		cases := []struct {
			name, goText string
			refused      bool
		}{
			{"keyed", code + IRKeyLine([]byte(ir)), false},
			{"unkeyed", code, true},
			{"another IR's digest", code + IRKeyLine([]byte(other)), true},
		}
		for _, c := range cases {
			dir := t.TempDir()
			write := func(rel, text string) {
				t.Helper()
				p := filepath.Join(dir, filepath.FromSlash(rel))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write("go.mod", "module ergo.local/program\n")
			write("main.go", "package main\n\nfunc main() {}\n")
			write("sub/a.go", c.goText)
			write("sub/a_test.go", "package sub\n"+IRKeyLine([]byte(headed)))
			write("sub/"+IRFile, headed)
			child, err := Toolchain{Go: "go"}.command(Module{Dir: dir}, filepath.Join(dir, "out"))
			switch {
			case c.refused && err == nil:
				t.Fatalf("seed %d %s: go build's action built a package whose Go files do not name its IR\nreplay: go test -run '^TestGoBuildRefusesAnUnkeyedIR$' ./internal/stage0/build", seed, c.name)
			case c.refused && !strings.Contains(err.Error(), "internal compiler error"):
				t.Fatalf("seed %d %s: refused as %q, want an internal compiler error", seed, c.name, err)
			case !c.refused && err != nil:
				t.Fatalf("seed %d %s: %v", seed, c.name, err)
			case !c.refused && !slices.Contains(child.Args, "-gcflags=./sub='-ergoir=./sub/"+IRFile+"'"):
				t.Fatalf("seed %d %s: argv %q names no IR flag of ./sub", seed, c.name, child.Args)
			}
		}
	}
}
