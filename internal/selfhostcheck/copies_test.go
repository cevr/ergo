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
// compiler/check/expr's r12-deps-copy-per-importer,
// r12-reachdeps-copy-per-importer and r12-typeat-dep-copy: in the Go that
// compiler/cmd/exprdump and compiler/cmd/checkdump lower to, the functions
// that hand each importer its imports' interfaces (loadDeps, Deps,
// ifacesOf) copy no types.Iface, LoadAll copies no loaded expr.Pkg into
// Program.Loaded, TypeAt copies no loaded expr.Dep, and Pkg.WithDeps and
// Pkg.WithReachDeps copy neither the importer's Pkg nor a Dep it reads
// (checkdump -program reached its memory bound in ClonePkg and CloneDep
// under TypeAt and WithReachDeps).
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
	lowered := map[string]string{}
	for _, cmd := range []string{"exprdump", "checkdump"} {
		dir := filepath.Join(t.TempDir(), "go")
		bin := filepath.Join(t.TempDir(), cmd)
		if o, err := runCompilerUnder(t, ctx, 8<<30, ergoCLI(t, ctx), "build", "-go-text", dir, "-o", bin, "./cmd/"+cmd); err != nil {
			t.Fatalf("ergo build -go-text ./cmd/%s: %v\n%s", cmd, err, o)
		}
		src, err := os.ReadFile(filepath.Join(dir, "main.go"))
		if err != nil {
			t.Fatal(err)
		}
		lowered[cmd] = string(src)
	}
	for _, c := range []struct{ cmd, fn, copy string }{
		{"exprdump", "compiler_scheck_sload__loadDeps", "ergo__CloneIface("},
		{"exprdump", "compiler_scheck_sload__Deps", "ergo__CloneIface("},
		{"exprdump", "compiler_scheck_sload__ifacesOf", "ergo__CloneIface("},
		{"exprdump", "compiler_scheck_sload__LoadAll", "ergo__ClonePkg("},
		{"checkdump", "(p compiler_scheck_sload__Program) TypeAt", "ergo__CloneDep("},
		{"exprdump", "(k compiler_scheck_sexpr__Pkg) WithDeps", "ergo__ClonePkg("},
		{"exprdump", "(k compiler_scheck_sexpr__Pkg) WithDeps", "ergo__CloneDep("},
		{"exprdump", "(k compiler_scheck_sexpr__Pkg) WithReachDeps", "ergo__ClonePkg("},
		{"exprdump", "(k compiler_scheck_sexpr__Pkg) WithReachDeps", "ergo__CloneDep("},
	} {
		body := goFuncBody(lowered[c.cmd], c.fn)
		if body == "" {
			t.Errorf("no function %s in the Go of ./cmd/%s", c.fn, c.cmd)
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
