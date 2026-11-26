package main

import (
	"strings"
	"testing"
)

func TestSyncFileStatements(t *testing.T) {
	src := `package p_test

const quxStmt = ` + "`Qux(xs []int) { len(xs) > 0 }`" + `

var stmts = map[string]string{
	"slices Foo": ` + "`Foo(xs []int) { len(xs) >= 0 }`" + `,
	"slices Bar": ` + "`Bar(xs []int) { xs.Len() >= 0 }`" + `,
	"slices Qux": quxStmt,
}

var laws = map[string]struct{ Statement string }{
	"slices Baz": {Statement: ` + "`Baz(x string) { len(x) == 0 }`" + `},
}
`
	want := map[string]string{
		"slices Foo": "Foo(xs []int) { xs.Len() >= 0 }",
		"slices Bar": "Bar(xs []int) {\txs.Len() >= 0 }",
		"slices Baz": "Baz(x string) { x.Len() == 0 }",
		"slices Qux": "Qux(xs []int) { xs.Len() > 0 }",
	}
	got, n, err := syncFileStatements("x_test.go", []byte(src), want)
	if err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("updated %d statements, want 3 (Bar matches under lawledger.Same)", n)
	}
	text := string(got)
	if !strings.Contains(text, "`Foo(xs []int) { xs.Len() >= 0 }`") {
		t.Errorf("Foo not updated:\n%s", text)
	}
	if !strings.Contains(text, "`Baz(x string) { x.Len() == 0 }`") {
		t.Errorf("Baz not updated:\n%s", text)
	}
	if !strings.Contains(text, "`Qux(xs []int) { xs.Len() > 0 }`") {
		t.Errorf("Qux const ident not updated:\n%s", text)
	}
	if !strings.Contains(text, "`Bar(xs []int) { xs.Len() >= 0 }`") {
		t.Errorf("Bar was modified despite lawledger.Same:\n%s", text)
	}
}
