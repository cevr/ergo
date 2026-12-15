package check_test

import (
	"strings"
	"testing"
)

// cellPen is a sealed writer of the program: Pen provides the prelude's
// Writer, and its one provider pen is a cell.
const cellPen = `type Pen {
	..Writer,
	seal(),
}

type pen { n int } implements Pen

func Null(p mut pen) { p.n = p.n + 1 }
func Number(p mut pen, text string) { p.n = p.n + 1 }
func Bool(p mut pen, b bool) { p.n = p.n + 1 }
func Int(p mut pen, n int64) { p.n = p.n + 1 }
func Uint(p mut pen, n uint64) { p.n = p.n + 1 }
func Float(p mut pen, f float64) { p.n = p.n + 1 }
func String(p mut pen, s string) { p.n = p.n + 1 }
func StringBytes(p mut pen, b []byte) { p.n = p.n + 1 }
func BeginList(p mut pen, n int) { p.n = p.n + 1 }
func EndList(p mut pen) { p.n = p.n + 1 }
func BeginObject(p mut pen, n int) { p.n = p.n + 1 }
func Tag(p mut pen, name string) { p.n = p.n + 1 }
func Key(p mut pen, k string) { p.n = p.n + 1 }
func EndObject(p mut pen) { p.n = p.n + 1 }
func seal(p pen) {}

func NewPen() Pen { pen{n: 0} }

type Mark { V int }
`

// cellPartial is a sealed operation type of the program that is no Writer:
// PartialOp declares one Writer operation (Tag) and sealPart, and part is
// its one cell provider.
const cellPartial = `type PartialOp {
	mut Tag(name string),
	sealPart(),
}

type part { n int } implements PartialOp

func Tag(p mut part, name string) { p.n = p.n + 1 }
func sealPart(p part) {}
func NewPart() PartialOp { part{n: 0} }

type Mark { V int }
`

// TestWireWriteDiagnostics: the text and position of each refusal of a
// WireWrite (types.md, Codecs 10), and the form it admits. Rows:
// diagnostic text (mutants cx1c-foreign-write-admitted,
// cx1c-shape-unchecked, cx1c-provider-not-writer).
func TestWireWriteDiagnostics(t *testing.T) {
	for _, row := range []struct {
		name, decl, base string
		want             string // a part of the one diagnostic's message; "": none
	}{
		{name: "admitted", decl: "func WireWrite(m Mark, p mut pen) { p.n = p.n + m.V }\n"},
		{name: "another package's type", decl: "func WireWrite(n int, p mut pen) { p.n = p.n + n }\n", want: "WireWrite writes a type of its own package"},
		{name: "a result", decl: "func WireWrite(m Mark, p mut pen) int { m.V }\n", want: "WireWrite of Mark is no write of its own: it takes the value and the writer's provider"},
		{name: "a provider of no Writer", decl: "func WireWrite(m Mark, s mut src) { s.at = m.V }\n", want: "WireWrite of Mark is no write of its own: src is not the cell provider of a sealed operation type of package main that provides the prelude's Writer"},
		{name: "a provider of not all of Writer", base: cellPartial, decl: "func WireWrite(m Mark, p mut part) { p.n = p.n + m.V }\n", want: "part is not the cell provider of a sealed operation type of package main that provides the prelude's Writer"},
	} {
		t.Run(row.name, func(t *testing.T) {
			prefix := row.base
			if prefix == "" {
				prefix = cellPen + cellReader
			}
			src := prefix + row.decl
			ds := checkCellSrc(t, "main", src, nil)
			if row.want == "" {
				if len(ds) > 0 {
					t.Fatalf("want no diagnostic, got %v\n%s", ds, src)
				}
				return
			}
			line := 1 + strings.Count(src[:strings.Index(src, "func WireWrite")], "\n")
			if len(ds) != 1 || ds[0].Line != line || !strings.Contains(ds[0].Message, row.want) {
				t.Fatalf("want one diagnostic on line %d containing %q, got %v\n%s", line, row.want, ds, src)
			}
		})
	}
}
