package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"testing"
)

// TestShapeErasesLocalsAndLiterals: two tests that differ in their
// literals and local names are one shape; another callee, operator or
// field is another shape.
func TestShapeErasesLocalsAndLiterals(t *testing.T) {
	src := `package p
func TestA(t *testing.T) { x := f(1); if x+2 != s.x { t.Fatal("a") } }
func TestB(u *testing.T) { y := f(7); if y+9 != s.x { u.Fatal("b") } }
func TestCallee(t *testing.T) { x := g(1); if x+2 != s.x { t.Fatal("a") } }
func TestOp(t *testing.T) { x := f(1); if x-2 != s.x { t.Fatal("a") } }
func TestField(t *testing.T) { x := f(1); if x+2 != s.y { t.Fatal("a") } }
func TestFieldIsLocal(t *testing.T) { y := f(1); if y+2 != s.y { t.Fatal("a") } }
`
	f, err := parser.ParseFile(token.NewFileSet(), "p_test.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	shape := map[string]string{}
	for _, d := range f.Decls {
		fn := d.(*ast.FuncDecl)
		shape[fn.Name.Name] = shapeOf(fn)
	}
	if shape["TestA"] != shape["TestB"] {
		t.Errorf("TestA and TestB differ in literals and local names alone, yet their shapes differ")
	}
	for _, other := range []string{"TestCallee", "TestOp", "TestField", "TestFieldIsLocal"} {
		if shape[other] == shape["TestA"] {
			t.Errorf("%s has TestA's shape", other)
		}
	}
}
