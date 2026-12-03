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
// memory rows r12-iface-copy-per-importer and r12-loadall-pkg-copy and
// compiler/check/expr's r12-deps-copy-per-importer and
// r12-reachdeps-copy-per-importer: in the Go that compiler/cmd/exprdump
// lowers to, the functions that hand each importer its imports' interfaces
// (loadDeps, Deps, ifacesOf) copy no types.Iface, LoadAll copies no loaded
// expr.Pkg into Program.Loaded, and Pkg.WithDeps and Pkg.WithReachDeps
// copy neither the importer's Pkg nor a Dep it reads (checkdump -program
// reached its memory bound in ClonePkg under WithReachDeps).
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
		{"compiler_scheck_sload__loadDeps", "ergo__CloneIface("},
		{"compiler_scheck_sload__Deps", "ergo__CloneIface("},
		{"compiler_scheck_sload__ifacesOf", "ergo__CloneIface("},
		{"compiler_scheck_sload__LoadAll", "ergo__ClonePkg("},
		{"(k compiler_scheck_sexpr__Pkg) WithDeps", "ergo__ClonePkg("},
		{"(k compiler_scheck_sexpr__Pkg) WithDeps", "ergo__CloneDep("},
		{"(k compiler_scheck_sexpr__Pkg) WithReachDeps", "ergo__ClonePkg("},
		{"(k compiler_scheck_sexpr__Pkg) WithReachDeps", "ergo__CloneDep("},
	} {
		body := goFuncBody(string(src), c.fn)
		if body == "" {
			t.Errorf("no function %s in the lowered Go", c.fn)
			continue
		}
		if n := strings.Count(body, c.copy); n != 0 {
			t.Errorf("%s copies %d times (%s): each importer would hold its own copy", c.fn, n, strings.TrimSuffix(c.copy, "("))
		}
	}
}

// goFuncBody is the text of the top-level Go function name in src (a method
// as "(recv Type) Name"), from its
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
