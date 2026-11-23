package check

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/syntax"
)

// A Go function that takes a Go interface calls that interface's methods
// on the value its caller passes (interop.md, Purity and authority):
// io.Copy calls its writer's Write, gzip.NewReader keeps its reader and
// calls Read on every later read. A Go call of the pure or memory-only
// tier charges no row of its own, so it stays row-free only when each
// value it takes as a Go interface brings methods that have no row: a
// bytes.Reader, a strings.Builder, an Ergo value whose operations need
// nothing. A value whose methods do need a row (an os.File's, Ambient), or
// a value of a Go interface type (whose methods are any Go's, go.Foreign),
// makes the call reach what those methods reach, now or through what the
// call keeps, so the call charges go.Foreign, the row of Go that reaches
// past the reviewed tables (PURE-TIER-WIDEN).

// goIfaceArgs charges go.Foreign at the Go call x for each argument of
// args that sig takes as a Go interface and whose methods, on the
// argument's own type, are not all row-free.
func (c *checker) goIfaceArgs(x *syntax.CallExpr, sig *Signature, args []syntax.Expr) {
	for i, a := range args {
		pt := paramType(sig, i)
		if pt == nil || !isHostNamed(pt) {
			continue
		}
		it := asInterface(pt)
		if it == nil {
			continue
		}
		at := c.pkg.Info.Types[a]
		if at == nil || isInvalid(at) {
			continue
		}
		if why := c.ifaceMethodsRow(at, it); why != "" {
			c.chargeAs(a, goForeign(), fmt.Sprintf("this call, which passes %s as %s (%s),", at, pt, why))
			return
		}
	}
}

// ifaceMethodsRow is why the methods it selects on a value of type t are
// not all row-free, or "".
func (c *checker) ifaceMethodsRow(t Type, it *Interface) string {
	v := t
	if p, ok := v.(*Pointer); ok {
		v = p.Elem
	}
	if e := refElem(v); e != nil {
		v = e
	}
	for _, m := range it.Methods {
		got, _ := c.methodOf(v, m.Name)
		if got == nil {
			// Assignability reports the missing method.
			continue
		}
		if u := got.Uses.known(c.types); !u.Empty() {
			return fmt.Sprintf("whose %s requires %s", m.Name, rowText(u))
		}
	}
	return ""
}
