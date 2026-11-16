package lower

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"testing"
)

// pureModel is one program and the model's verdict: the functions it
// emits with no environment, those that keep one, and its stdout.
type pureModel struct {
	name, src, stdout string
	pure, impure      []string // "f" for a function, "T.f" for a Go method on T
}

// envParams lists each function and Go method of the emitted file with
// whether its first parameter is the environment (*Env): "f" for a
// function, "T.f" for a method on T.
func envParams(t *testing.T, code string) map[string]bool {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", code, 0)
	if err != nil {
		t.Fatalf("parse the emitted Go: %v", err)
	}
	out := map[string]bool{}
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		key := fn.Name.Name
		if fn.Recv != nil && len(fn.Recv.List) == 1 {
			rt := fn.Recv.List[0].Type
			if s, ok := rt.(*ast.StarExpr); ok {
				rt = s.X
			}
			if id, ok := rt.(*ast.Ident); ok {
				key = id.Name + "." + key
			}
		}
		env := false
		if ps := fn.Type.Params.List; len(ps) > 0 {
			if s, ok := ps[0].Type.(*ast.StarExpr); ok {
				if id, ok := s.X.(*ast.Ident); ok && id.Name == "Env" {
					env = true
				}
			}
		}
		out[key] = env
	}
	return out
}

// checkEnvParams compares the emitted functions' environment parameters
// with the model.
func checkEnvParams(t *testing.T, m pureModel, code string) {
	t.Helper()
	got := envParams(t, code)
	check := func(names []string, want bool) {
		for _, n := range names {
			env, ok := got[n]
			if n == "main" {
				// The Ergo main is the Go function the generated Go main runs.
				env, ok = got["main_1"]
				if !ok {
					env, ok = got["ergoMain"]
				}
				if !ok {
					continue
				}
			}
			switch {
			case !ok:
				var have []string
				for k := range got {
					have = append(have, k)
				}
				sort.Strings(have)
				t.Errorf("%s: no Go function %s (have %v)", m.name, n, have)
			case env != want:
				t.Errorf("%s: %s takes the environment %v, want %v", m.name, n, env, want)
			}
		}
	}
	check(m.pure, false)
	check(m.impure, true)
}

// TestFailingPureBodyTakesNoEnv (ENV-PURE; np4f-plan item 6): a failing
// body whose footprint is empty, such as an Atoi written in Ergo, is Go's
// func(s string) (int, error), with no environment parameter, and so are
// a body that passes its failure on with try and one that catches it. The
// environment parameter is the promised form, so the test reads it from
// the emitted Go in process. Mutant env-pure-error-row-impure (an error
// row makes a body impure again) fails it.
func TestFailingPureBodyTakesNoEnv(t *testing.T) {
	const src = `type Bad { Text string }

func digit(s string, i int) int fails Bad {
	let d = int(s[i]) - 48
	if d < 0 || d > 9 {
		return Bad{Text: s}
	}
	d
}

func atoi(s string) int fails Bad {
	let mut n = 0
	for i in 0..len(s) {
		let d = try digit(s, i)
		n = n * 10 + d
	}
	n
}

func orZero(s string) int {
	atoi(s) catch {
	case Bad:
		0
	}
}

func main() needs Console {
	Console.Println("\(orZero("12")) \(orZero("x"))")
}
`
	o := lowerSource("envpure", src, false)
	if len(o.diags) != 0 || o.err != nil || o.panicked != nil {
		t.Fatalf("lower: %v %v %v", o.diags, o.err, o.panicked)
	}
	checkEnvParams(t, pureModel{
		name:   "envpure",
		pure:   []string{"digit", "atoi", "orZero"},
		impure: []string{"main"},
	}, o.mainGo())
}
