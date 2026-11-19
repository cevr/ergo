package lower

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"strconv"
	"strings"
	"testing"
)

// TestIRSplitKeepsOwnPackages is the property that the IR path's split
// (LowerIRSplit, the default build's) gives each of a program's own Ergo
// packages its own Go package, in IR forms the decoder already reads
// (GP-SPLIT-OWN). It runs on genSplitProgram's programs, whose packages use
// one another's generic types (base.Box, base.Decision) and lets (base.N)
// from bodies the IR lowers. Before GP-SPLIT-OWN such a body made the
// whole program one Go package (calc: "an IR body uses the generic type
// Option of another package"; fk-domains: "... the variable Catalog ...").
//
// Every name an IR body spells resolves in its own Go package, the one
// scope the patched compile reads it in: a global is a var of the
// package, a called function a func of it, and a type's name is declared
// in it, is Go's, or is path.Name of a package it imports.
//
// Mutants: split-own-generic-refused and split-own-let-refused (the old
// refusals), split-own-let-not-called (a let read as a global of the body's
// package), split-own-generic-unqualified (a generic type spelled
// unqualified). It checks in process: the split's report and files.
func TestIRSplitKeepsOwnPackages(t *testing.T) {
	for seed := uint64(1); seed <= 6; seed++ {
		g := genSplitProgram(seed)
		u := g.check(t)
		for _, tests := range []bool{false, true} {
			files, _, rep, err := LowerIRSplit(u, tests)
			if err != nil {
				t.Fatal(err)
			}
			replay := "replay: go test -run TestIRSplitKeepsOwnPackages ./internal/sketch/lower"
			pkgs := map[string]*goScope{}
			var irs []File
			for _, f := range files {
				d := path.Dir(f.Path)
				switch {
				case path.Base(f.Path) == IRFileName:
					irs = append(irs, f)
				case strings.HasSuffix(f.Path, ".go") && f.Path != "go.mod":
					if pkgs[d] == nil {
						pkgs[d] = &goScope{decls: map[string]token.Token{}, imports: map[string]bool{}}
					}
					pkgs[d].read(t, f)
				}
			}
			own := 0
			for d := range pkgs {
				if strings.HasPrefix(d, splitDir+"/") {
					own++
				}
			}
			if rep.Reason != "" || own != len(g.libs) || rep.IRForeign == 0 {
				t.Fatalf("seed %d tests=%v: %d own Go packages for %d Ergo packages, report %+v (want no reason and IR bodies that use other packages' names)\n%s", seed, tests, own, len(g.libs), rep, replay)
			}
			for _, f := range irs {
				d := path.Dir(f.Path)
				if bad := pkgs[d].unresolved(t, f.Data, pkgs); bad != "" {
					t.Fatalf("seed %d tests=%v: %s: %s\n%s", seed, tests, f.Path, bad, replay)
				}
			}
		}
	}
}

// goScope is a Go package's top-level names, by kind, and import paths.
type goScope struct {
	decls   map[string]token.Token // token.VAR, token.FUNC, token.TYPE, token.CONST
	imports map[string]bool
}

func (s *goScope) read(t *testing.T, f File) {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), f.Path, f.Data, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s does not parse: %v", f.Path, err)
	}
	for _, im := range file.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		s.imports[p] = true
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				s.decls[d.Name.Name] = token.FUNC
			}
		case *ast.GenDecl:
			for _, sp := range d.Specs {
				switch sp := sp.(type) {
				case *ast.TypeSpec:
					s.decls[sp.Name.Name] = token.TYPE
				case *ast.ValueSpec:
					for _, n := range sp.Names {
						s.decls[n.Name] = d.Tok
					}
				}
			}
		}
	}
}

// unresolved is the first name of the IR file data that s cannot
// resolve, "" when every one resolves.
func (s *goScope) unresolved(t *testing.T, data []byte, all map[string]*goScope) string {
	t.Helper()
	var doc irFile
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	elsewhere := func(n string) bool {
		for _, o := range all {
			if o != s && o.decls[n] == token.TYPE {
				return true
			}
		}
		return false
	}
	bad := ""
	typ := func(spelling string) {
		for _, n := range strings.FieldsFunc(spelling, func(r rune) bool {
			return !(r == '_' || r == '.' || r == '/' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
		}) {
			if i := strings.LastIndex(n, "."); i > 0 {
				if q := n[:i]; strings.Contains(q, "/") && !s.imports[q] {
					bad = "the type " + spelling + " names " + q + ", which the package does not import"
				}
				continue
			}
			if s.decls[n] == 0 && elsewhere(n) {
				bad = "the type " + spelling + " names " + n + ", which only another package declares"
			}
		}
	}
	for i := range doc.Funcs {
		fn := &doc.Funcs[i]
		fn.eachExpr(func(x *irExpr) {
			switch {
			case x.K == "global" && s.decls[x.Name] != token.VAR:
				bad = "the global " + x.Name + " is no var of the package"
			case x.K == "call" && s.decls[x.Name] != token.FUNC:
				bad = "the call of " + x.Name + " is no func of the package"
			}
			typ(x.T)
		})
		for _, l := range fn.Locals {
			typ(l.Type)
		}
		if bad != "" {
			return fn.Name + ": " + bad
		}
	}
	return ""
}
