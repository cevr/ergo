package fix_test

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/fix"
)

// grantUses are declarations that name a moved grant through fstest, as
// files written before the grants moved to os spell them.
var grantUses = []string{
	"func folder() string needs fstest.TestAmbient { fstest.TestFolder() }",
	"func handle() fstest.TestDirectory needs fstest.TestAmbient { fstest.TestFolderHandle() }",
	"let onLoopback = context needs fstest.TestLoopback { }",
	"// fstest.TestAmbient is named in a comment too.\nfunc named() needs fstest.TestAmbient { }",
}

// grantsSource is a generated file: some grant uses (none when uses is
// empty), optionally a use of a provider fstest keeps, optionally an os
// import of its own, and other imports either side of os.
func grantsSource(rng *rand.Rand, uses bool) string {
	var imports, decls []string
	imports = append(imports, "import fstest")
	keep := rng.IntN(2) == 0
	if keep || !uses {
		decls = append(decls, "func memory() fstest.Memory { fstest.NewMemory() }")
	}
	if rng.IntN(2) == 0 {
		imports = append(imports, "import os")
		decls = append(decls, "func code() os.Code { 1 }")
	}
	if rng.IntN(2) == 0 {
		imports = append([]string{"import filepath"}, imports...)
		decls = append(decls, "func base() string { filepath.Base(\"a/b\") }")
	}
	if rng.IntN(2) == 0 {
		imports = append(imports, "import strings")
		decls = append(decls, "func upper() string { strings.ToUpper(\"a\") }")
	}
	if uses {
		first := rng.IntN(len(grantUses)) // one use at least
		for i, u := range grantUses {
			if i == first || rng.IntN(2) == 0 {
				decls = append(decls, u)
			}
		}
	}
	header := ""
	if rng.IntN(2) == 0 {
		header = "// A file with a doc comment above its imports.\n\n"
	}
	return header + strings.Join(imports, "\n") + "\n\n" + strings.Join(decls, "\n\n") + "\n\nfunc main() {}\n"
}

// TestGrantsFixChecks is the law of the grants pass (fix.Grants): a file
// that names a moved grant through fstest checks once fixed, a second fix
// changes nothing, and a file that names none is returned as it was.
// The seeded files vary the imports (os present or not, imports before and
// after os, fstest kept by another use or dropped) and the uses.
func TestGrantsFixChecks(t *testing.T) {
	for seed := uint64(0); seed < 40; seed++ {
		rng := rand.New(rand.NewPCG(seed, 2026))
		uses := seed%4 != 3
		src := grantsSource(rng, uses)
		fixed, n := fix.Grants(src)
		replay := fmt.Sprintf("seed %d (go test ./internal/sketch/fix -run TestGrantsFixChecks)\n%s", seed, src)
		if !uses {
			if n != 0 || fixed != src {
				t.Fatalf("a file without a grant use changed (%d rewrites):\n%s\n-> \n%s", n, replay, fixed)
			}
			continue
		}
		if n == 0 {
			t.Fatalf("no rewrite in a file with grant uses: %s", replay)
		}
		if _, diags := check.CheckSource(fixed); len(diags) > 0 {
			t.Fatalf("the fixed file does not check: %v\n%s\n-> \n%s", diags, replay, fixed)
		}
		if again, m := fix.Grants(fixed); m != 0 || again != fixed {
			t.Fatalf("a second fix changed the file (%d rewrites): %s\n-> \n%s", m, replay, again)
		}
	}
}
