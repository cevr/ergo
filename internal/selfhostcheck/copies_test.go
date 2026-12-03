package selfhostcheck

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/testwait"
)

// TestCheckLoadSharesInterfaces is the counting guard of compiler/check/load's
// memory rows r12-iface-copy-per-importer and r12-loadall-pkg-copy: in the
// Go that compiler/cmd/exprdump lowers to, the functions that hand each
// importer its imports' interfaces (loadDeps, Deps, ifacesOf) copy no
// types.Iface, and LoadAll copies no loaded expr.Pkg into Program.Loaded.
// An element appended to a let mut is copied by the value rule (types.md,
// Bindings 2), so each importer held its own deep copy of every interface
// it imports (a whole load of the Expr corpus peaked at 2.27 GB, 0.86 GB
// shared). It counts the copy calls in each function's body; it never times.
//
// It builds Go because the copies are the lowering's (ergo build -go-text
// writes the Go it compiles); no in-process check of compiler/check/load
// shows them.
func TestCheckLoadSharesInterfaces(t *testing.T) {
	needsBuild(t)
	ctx, cancel := testwait.Context(t, context.Background())
	defer cancel()
	dir := filepath.Join(t.TempDir(), "go")
	bin := filepath.Join(t.TempDir(), "exprdump")
	if o, err := runCompilerUnder(t, ctx, 8<<30, ergoCLI(t, ctx), "build", "-go-text", dir, "-o", bin, "./cmd/exprdump"); err != nil {
		t.Fatalf("ergo build -go-text ./cmd/exprdump: %v\n%s", err, o)
	}
	src, err := os.ReadFile(filepath.Join(dir, "main.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ fn, copy string }{
		{"loadDeps", "ergo__CloneIface("},
		{"Deps", "ergo__CloneIface("},
		{"ifacesOf", "ergo__CloneIface("},
		{"LoadAll", "ergo__ClonePkg("},
	} {
		body := goFuncBody(string(src), "compiler_scheck_sload__"+c.fn)
		if body == "" {
			t.Errorf("load.%s: no function compiler_scheck_sload__%s in the lowered Go", c.fn, c.fn)
			continue
		}
		if n := strings.Count(body, c.copy); n != 0 {
			t.Errorf("load.%s copies %d times (%s): each importer would hold its own copy", c.fn, n, strings.TrimSuffix(c.copy, "("))
		}
	}
}

// goFuncBody is the text of the top-level Go function name in src, from its
// func line to its closing brace at the line start, or "".
func goFuncBody(src, name string) string {
	loc := regexp.MustCompile(`(?m)^func ` + regexp.QuoteMeta(name) + `\(`).FindStringIndex(src)
	if loc == nil {
		return ""
	}
	rest := src[loc[0]:]
	if end := strings.Index(rest, "\n}\n"); end >= 0 {
		return rest[:end]
	}
	return rest
}
