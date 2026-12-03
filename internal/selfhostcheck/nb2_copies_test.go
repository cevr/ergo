package selfhostcheck

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestNb2FbSharesItsPackage is the counting guard of nb2 fromcheck's Fb
// (wf10 NB2-FRONT-CORE r6, the CloneFb cost): in the Go that
// compiler/nb2/cmd/nb2 lowers to, a copy of an Fb (newFb's result bound
// to a let mut, a closure's Fb{..*fb}) copies none of its package's
// typing, and no lowering function copies the package's store to read
// it. An Fb held its package's load.Typed, AST and sides by value, so the
// value rule deep-copied them at every function, global and closure, and
// at each "let s = fb.d.S" (28% of nb2 laws ./compiler/syntax:
// 778.1G to 558.4G instructions:u, the output byte-identical). The typing
// now sits in a Map entry, which a copy shares (types.md, Bindings 2, the
// entry rule). Only the functions that intern types in the package's
// store copy it, once per write. It counts the copy calls in each
// function's body; it never times.
//
// It builds Go because the copies are the lowering's (ergo build -go-text
// writes the Go it compiles); no in-process check of compiler/nb2/fromcheck
// shows them.
func TestNb2FbSharesItsPackage(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "go")
	bin := filepath.Join(t.TempDir(), "nb2")
	if o, err := runCompilerUnder(t, ctx, 8<<30, ergoCLI(t, ctx), "build", "-go-text", dir, "-o", bin, "./nb2/cmd/nb2"); err != nil {
		t.Fatalf("ergo build -go-text ./nb2/cmd/nb2: %v\n%s", err, o)
	}
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	heavy := regexp.MustCompile(`ergo__Clone(Typed|Pkg|Store|Parsed|Parents|Uses|Tree)\(`)
	clone := goFuncBody(string(src), "ergo__CloneFb")
	if clone == "" {
		t.Fatal("no function ergo__CloneFb in the lowered Go")
	}
	if m := heavy.FindAllString(clone, -1); len(m) != 0 {
		t.Errorf("a copy of an Fb copies its package's typing: %v", m)
	}
	// The functions whose Ergo body writes the package's store (interning
	// a type) copy it there; typedAt keeps the package's typing once.
	writes := map[string]bool{"typedAt": true, "variantsIn": true, "newtypeIn": true, "ownVariants": true, "declaredUnder": true, "optionOfElem": true, "inferInst": true, "parseCall": true}
	var bad []string
	for name, body := range fromcheckFuncs(string(src)) {
		if writes[name] {
			continue
		}
		if m := heavy.FindAllString(body, -1); len(m) != 0 {
			bad = append(bad, name+" "+strings.Join(m, " "))
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		t.Errorf("fromcheck.%s: copies its package's typing to read it", b)
	}
}

// fromcheckFuncs is each top-level function or method of the lowered Go
// that holds a line of compiler/nb2/fromcheck, by its Go name.
func fromcheckFuncs(src string) map[string]string {
	re := regexp.MustCompile(`(?m)^func (?:\([^)]*\) )?([A-Za-z0-9_]+)\(`)
	locs := re.FindAllStringSubmatchIndex(src, -1)
	out := map[string]string{}
	for i, l := range locs {
		end := len(src)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		body := src[l[0]:end]
		name := src[l[2]:l[3]]
		if strings.HasPrefix(name, "ergo__Clone") || !strings.Contains(body, "/*line nb2/fromcheck/") {
			continue
		}
		out[name] += body
	}
	return out
}
