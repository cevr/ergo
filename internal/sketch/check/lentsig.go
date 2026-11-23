package check

import (
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/syntax"
)

// The lend facts of a signature (types.md, Borrows 9; LENT-RESULT LR-01,
// LR-02): which parameters are lent, where a lent result comes from, and
// the end pair its scope runs. The checker records them and checks the
// hooks' shapes; it emits no runtime loan machinery. The loan rules
// (resources.md R27, R31) and the with that runs the pair (rows.md, With
// 6) are other units'.

// lendFacts reads ft's written modes into sig: each parameter written
// `lent T`, and a result written `lent T` or `lent(p) T` with its `ends`.
// An operation's bare lent names its receiver; any other signature names
// a parameter.
func (c *checker) lendFacts(ft *syntax.FuncType, sig *Signature, ctx *typeCtx) {
	if ft.Params != nil {
		i := 0
		for _, field := range ft.Params.List {
			n := max(1, len(field.Names))
			if field.LentOrigin != nil {
				c.errorf(field.LentOrigin, CodeOutside, "lent(%s) on a parameter names what may reach a mut destination, which LENT-RESULT-LOANS builds (LR-09a); a read parameter writes lent T (types.md, Borrows 9)", field.LentOrigin.Name)
			}
			if field.Lent > 0 {
				for k := range n {
					sig.Lent = append(sig.Lent, i+k)
				}
			}
			i += n
		}
	}
	if ft.Results == nil {
		return
	}
	for _, field := range ft.Results.List {
		if _, ok := field.Type.(*syntax.ErrorRow); ok {
			continue
		}
		if field.Lent <= 0 {
			if field.Ends != nil {
				c.errorf(field.Ends, CodeType, "ends names the end pair of a lent result: write lent before the result's type (types.md, Borrows 9)")
			}
			continue
		}
		l := &Lend{Origin: -1}
		switch {
		case field.LentOrigin != nil:
			l.Origin = slices.IndexFunc(sig.Params, func(p *Var) bool { return p.Name == field.LentOrigin.Name && p.Name != "_" })
			if l.Origin < 0 {
				c.errorf(field.LentOrigin, CodeUnknown, "lent(%s) names no parameter of this signature (types.md, Borrows 9)", field.LentOrigin.Name)
				continue
			}
		case !ctx.method:
			c.errorIn(field, field.Lent, field.Lent+4, CodeType, "a lent result of a function names its origin: write lent(p) T, p one of its parameters (types.md, Borrows 9)")
			continue
		}
		if e := field.Ends; e != nil {
			l.Finish, l.Abort = &Hook{Name: e.Finish.Name}, &Hook{Name: e.Abort.Name}
			if e.Finish.Name == e.Abort.Name {
				c.errorf(e, CodeType, "ends names %s twice: the finish and abort hooks are two operations (types.md, Borrows 9)", e.Finish.Name)
				l.Finish, l.Abort = nil, nil
			}
		}
		sig.Lend = l
	}
}

// hookShape is why sig is not the hook of the lent result view: (v lent
// view, done ScopeDone) for a finish, (v lent view, cause ScopeCause) and
// no failure for an abort, after the origin's parameter first when self
// is set; or "".
func (c *checker) hookShape(sig *Signature, view, self Type, finish bool) string {
	ps := sig.Params
	if self != nil {
		if len(ps) == 0 || !c.identical(stripPointer(ps[0].Type), stripPointer(self)) {
			return "its first parameter is not the origin's type " + c.localTypeText(self)
		}
		ps = ps[1:]
	}
	want, kind, wname := preludeType("ScopeDone"), "done", "ScopeDone"
	if !finish {
		want, kind, wname = preludeType("ScopeCause"), "cause", "ScopeCause"
	}
	base := len(sig.Params) - len(ps)
	switch {
	case len(ps) != 2 || len(sig.Results) != 0:
		return "it takes two parameters and returns nothing"
	case !slices.Contains(sig.Lent, base) || !c.identical(ps[0].Type, view):
		return "its first value parameter is not lent " + c.localTypeText(view)
	case want == nil || !c.identical(ps[1].Type, want):
		return "its " + kind + " parameter is not a " + wname
	case sig.Lend != nil:
		return "its result is lent"
	case !finish && sig.Fallible:
		return "it declares fails, and an abort reports no typed failure (resources R2)"
	}
	return ""
}

// hookWant is the declaration a hook of view should have, with the
// package's own types unqualified (localTypeText).
func (c *checker) hookWant(name string, view, self Type, finish bool) string {
	recv := ""
	if self != nil {
		recv = "p " + c.localTypeText(self) + ", "
	}
	if finish {
		return name + "(" + recv + "v lent " + c.localTypeText(view) + ", done ScopeDone) fails F needs R"
	}
	return name + "(" + recv + "v lent " + c.localTypeText(view) + ", cause ScopeCause) needs R"
}

func stripPointer(t Type) Type {
	if p, ok := t.(*Pointer); ok {
		return p.Elem
	}
	return t
}

// opHooks resolves the end pair of each lent operation of it to two
// operations of it and checks their shapes (types.md, Borrows 9). spec is
// its declaration, for the positions.
func (c *checker) opHooks(spec *syntax.InterfaceType, it *Interface) {
	for _, field := range spec.Methods {
		ft, ok := field.Type.(*syntax.FuncType)
		if !ok || len(field.Names) == 0 {
			continue
		}
		e := endsOf(ft)
		m := it.method(field.Names[0].Name)
		if e == nil || m == nil || m.Sig.Lend == nil || m.Sig.Lend.Finish == nil || len(m.Sig.Results) != 1 {
			continue
		}
		view := m.Sig.Results[0]
		for k, h := range []*Hook{m.Sig.Lend.Finish, m.Sig.Lend.Abort} {
			at := []*syntax.Ident{e.Finish, e.Abort}[k]
			hm := it.method(h.Name)
			switch {
			case hm == nil:
				c.errorf(at, CodeType, "ends names %s, which this operation type does not declare: declare %s (types.md, Borrows 9)", h.Name, c.hookWant(h.Name, view, nil, k == 0))
			case hm.EndOf != "" && hm.EndOf != m.Name:
				c.errorf(at, CodeType, "%s is the end hook of %s already: each lent operation names its own pair (types.md, Borrows 9)", h.Name, hm.EndOf)
			default:
				if why := c.hookShape(hm.Sig, view, nil, k == 0); why != "" {
					c.errorf(at, CodeType, "%s is the %s hook of %s, and %s: declare %s (types.md, Borrows 9)", h.Name, hookRole(k), m.Name, why, c.hookWant(h.Name, view, nil, k == 0))
					continue
				}
				h.Op = true
				hm.EndOf = m.Name
			}
		}
	}
}

func hookRole(k int) string {
	if k == 0 {
		return "finish"
	}
	return "abort"
}

// funcHooks resolves the end pair of f's lent result, `lent(p) T ends
// (Finish, Abort)`, to two functions on p's type with it as first
// parameter, as a dot call finds them (types.md, Methods 1; Borrows 9).
func (c *checker) funcHooks(f *Func) {
	sig := f.Sig
	if sig == nil || sig.Lend == nil || sig.Lend.Finish == nil || len(sig.Results) != 1 || f.Decl == nil || f.Decl.Type == nil {
		return
	}
	e := endsOf(f.Decl.Type)
	if e == nil {
		return
	}
	view := sig.Results[0]
	if sig.Lend.Origin < 0 || sig.Lend.Origin >= len(sig.Params) {
		return
	}
	self := sig.Params[sig.Lend.Origin].Type
	n, _ := stripPointer(self).(*Named)
	for k, h := range []*Hook{sig.Lend.Finish, sig.Lend.Abort} {
		at := []*syntax.Ident{e.Finish, e.Abort}[k]
		var hf *Func
		if n != nil {
			hf = n.method(h.Name)
		}
		if hf == nil {
			c.errorf(at, CodeType, "ends names %s, which is no function on %s: declare func %s (types.md, Borrows 9)", h.Name, c.localTypeText(self), c.hookWant(h.Name, view, self, k == 0))
			continue
		}
		hs := hf.Sig
		if hs == nil {
			hs = c.funcSig(hf)
		}
		if hf.EndOf != "" && hf.EndOf != f.Name {
			c.errorf(at, CodeType, "%s is the end hook of %s already: each lent function names its own pair (types.md, Borrows 9)", h.Name, hf.EndOf)
			continue
		}
		if why := c.hookShape(hs, view, self, k == 0); why != "" {
			c.errorf(at, CodeType, "%s is the %s hook of %s, and %s: declare func %s (types.md, Borrows 9)", h.Name, hookRole(k), f.Name, why, c.hookWant(h.Name, view, self, k == 0))
			continue
		}
		h.Func = hf
		hf.EndOf = f.Name
	}
}

// endsOf is the ends clause of ft's result, or nil.
func endsOf(ft *syntax.FuncType) *syntax.EndsClause {
	if ft == nil || ft.Results == nil {
		return nil
	}
	for _, field := range ft.Results.List {
		if field.Ends != nil {
			return field.Ends
		}
	}
	return nil
}

// endHookUse refuses a use of a hook as a callee or a value: a hook is an
// end entry, which only a with's end runs (types.md, Borrows 9).
func (c *checker) endHookUse(at syntax.Expr, name, of string) operand {
	c.errorf(at, CodeType, "%s is the end hook of %s: a with … as runs it when the scope ends, and no code calls it or takes its value (types.md, Borrows 9)", name, of)
	return bad(at)
}

// lendConforms is why got, an implementation's signature without its
// receiver, does not carry the lend facts of the operation want: the
// same lent parameters, the same origin and the same pair, by name, since
// an operation's hook is the function of that name the implementation
// provides (types.md, Interface assignability 1; Borrows 9); or "".
func lendConforms(got, want *Signature) string {
	if pairKey(got) == pairKey(want) {
		return ""
	}
	return "its lend facts " + lendText(got) + " are not the operation's " + lendText(want)
}

// pairKey is a signature's lend facts with each hook by name.
func pairKey(s *Signature) string {
	var b strings.Builder
	for _, i := range s.Lent {
		b.WriteString(strconv.Itoa(i) + ",")
	}
	if l := s.Lend; l != nil {
		b.WriteString(";" + strconv.Itoa(l.Origin))
		if l.Finish != nil {
			b.WriteString(":" + l.Finish.Name + ":" + l.Abort.Name)
		}
	}
	return b.String()
}

// lendText prints a signature's lend facts for a message.
func lendText(s *Signature) string {
	if len(s.Lent) == 0 && s.Lend == nil {
		return "(none)"
	}
	var parts []string
	for _, i := range s.Lent {
		parts = append(parts, "lent parameter "+strconv.Itoa(i+1))
	}
	if s.Lend != nil {
		parts = append(parts, "result "+resultLend(s.Lend))
	}
	return strings.Join(parts, ", ")
}

// resultLend prints a lent result's mode and pair as a type prints it:
// lent for the receiver, lent(#i) for the i-th parameter (1-based, since
// a function type prints no parameter names), then its ends.
func resultLend(l *Lend) string {
	s := "lent"
	if l.Origin >= 0 {
		s += "(#" + strconv.Itoa(l.Origin+1) + ")"
	}
	if l.Finish != nil {
		s += " … ends (" + l.Finish.Name + ", " + l.Abort.Name + ")"
	}
	return s
}
