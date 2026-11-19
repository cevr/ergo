package check

import (
	"slices"
	"strings"

	"ergo.local/prototype/internal/sketch/syntax"
)

// Foreign facts of a Go binding (docs/spec/interop.md, Foreign facts;
// LAWFFI LF0). `ergo bind go` writes a derived fact as a fixed-form comment
// above the declaration, as it writes `// ergo:context`:
//
//	// ergo:reads a
//	extern go sort.SearchInts func SearchInts(a []int, x int) int
//
// names the binders the function only reads: Go's escape analysis at the
// toolchain the `// ergo:bind` line names says it neither writes through,
// keeps, returns a part of nor calls each of them. The checker reads the
// line into the function's facts; the lowering and `ergo inspect` read
// them back through GoFacts, so they read one decision.

// readsMarker starts a binding's `reads` line.
const readsMarker = "// ergo:reads "

// Fact levels (interop.md, Behavior contracts; LAWFFI r2 §1): a derived
// fact is checked (the pinned toolchain's analysis says it); a vouched fact
// is a reviewed row (internal/gofacts), which the checker reads as
// vouched and which acts on nothing; the lowering raises it to validated
// when the ledger holds a current line whose guard run passed
// (lower.factLevel), the only level of a vouched fact that changes code.
const (
	FactChecked   = "checked"
	FactVouched   = "vouched"
	FactValidated = "validated"
)

// ForeignFact is one fact on an operand of a Go function or method of
// import go.
type ForeignFact struct {
	Kind string // "reads"
	// Param is the operand's binder in the binding; Operand its index
	// among the call's operands, a method's receiver first.
	Param   string
	Operand int
	// Level is FactChecked or FactVouched; Source says who established
	// it ("go escape analysis"); Law is the id of the law that guards a
	// vouched fact, "" for a derived one.
	Level, Source, Law string
}

// readsLine records the binders a `// ergo:reads` line above fn names.
// A line that names no binder of fn is S108: the generated binding is
// wrong, and a fact on the wrong operand would skip the wrong copy.
func (h *hostPkg) readsLine(fn *Func, text string) {
	if head, reason, ok := strings.Cut(text, " (vouched: "); ok {
		// `// ergo:reads p (vouched: reason)`: one binder, vouched by the
		// reviewed table (LAWFFI LF2).
		reason, closed := strings.CutSuffix(reason, ")")
		name := strings.TrimSpace(head)
		switch {
		case !closed || reason == "" || strings.ContainsAny(name, " \t"):
			h.c.errorf(fn.Decl.Name, CodeType, "the vouched `// ergo:reads` line above %s is not `// ergo:reads <parameter> (vouched: <reason>)`", fn.Name)
		case operandIndex(fn, name) < 0:
			h.c.errorf(fn.Decl.Name, CodeType, "the `// ergo:reads` line above %s names %s, which is not one of its parameters", fn.Name, name)
		default:
			if h.vouched == nil {
				h.vouched = map[*Func][]vouch{}
			}
			h.vouched[fn] = append(h.vouched[fn], vouch{name, reason})
		}
		return
	}
	names := strings.Fields(text)
	if len(names) == 0 {
		h.c.errorf(fn.Decl.Name, CodeType, "the `// ergo:reads` line above %s names no parameter", fn.Name)
		return
	}
	for _, name := range names {
		if operandIndex(fn, name) < 0 {
			h.c.errorf(fn.Decl.Name, CodeType, "the `// ergo:reads` line above %s names %s, which is not one of its parameters", fn.Name, name)
			continue
		}
		if h.reads == nil {
			h.reads = map[*Func][]string{}
		}
		h.reads[fn] = append(h.reads[fn], name)
	}
}

// effectMarker starts a binding's memory-only line (np4f-plan GBX6):
// `// ergo:effect none (vouched: <reason>)` above a Go function or method
// that `ergo bind go` binds with no `needs go.Foreign`.
const effectMarker = "// ergo:effect "

// effectLine records the memory-only line above fn. The row acts only on
// its guard line current and validated (EffectActs); any other line, or a
// row that does not act, is S108, since the binding then charges nothing
// for Go that may read host state.
func (h *hostPkg) effectLine(fn *Func, text string) {
	if fn.Decl == nil || fn.Decl.Extern == nil {
		return
	}
	target := fn.Decl.Extern.Target.Value
	if !strings.HasPrefix(text, "none (vouched: ") || !strings.HasSuffix(text, ")") {
		h.c.errorf(fn.Decl.Name, CodeType, "the `// ergo:effect` line above %s is not `// ergo:effect none (vouched: <reason>)`", fn.Name)
		return
	}
	switch ok, refuted, why := EffectActs(target); {
	case refuted:
		h.c.errorf(fn.Decl.Name, CodeType, "%s is bound as memory-only, and its reviewed row does not hold: %s", target, why)
		return
	case !ok:
		h.c.errorf(fn.Decl.Name, CodeType, "%s is bound as memory-only without a reviewed row that acts (%s); regenerate its binding", target, why)
		return
	}
	if h.effect == nil {
		h.effect = map[*Func]bool{}
	}
	h.effect[fn] = true
}

// GoEffect reports a Go function or method of import go bound as
// memory-only (`// ergo:effect none`; GBX6): it charges no go.Foreign, and
// it is not pure, so its call is opaque in a footprint (pureGo).
func GoEffect(f *Func) bool {
	h := hostOf(f.Pkg)
	return h != nil && h.effect[f]
}

// totalMarker is a binding's total line (GO-NOPANIC): `// ergo:total`
// above a Go function or method that `ergo bind go` proved returns
// normally for every operand, raising no Go panic (gobind's total
// analysis, meet over every platform). It is derived, never vouched, and
// says nothing of effects, which the binding's row states.
const totalMarker = "// ergo:total"

// totalLine records the total line above fn; any text after the marker is
// S108, since only `ergo bind go` writes the line, and only bare.
func (h *hostPkg) totalLine(fn *Func, text string) {
	if text != totalMarker {
		h.c.errorf(fn.Decl.Name, CodeType, "the `// ergo:total` line above %s is not `// ergo:total`", fn.Name)
		return
	}
	if h.total == nil {
		h.total = map[*Func]bool{}
	}
	h.total[fn] = true
}

// GoTotal reports a Go function or method of import go whose binding
// says it raises no panic on any operand (`// ergo:total`).
func GoTotal(f *Func) bool {
	h := hostOf(f.Pkg)
	return h != nil && h.total[f]
}

// operandIndex is the index of the binder name among fn's operands (a
// method's receiver first), or -1.
func operandIndex(fn *Func, name string) int {
	i := 0
	var lists []*syntax.FieldList
	if fn.Decl.Recv != nil {
		lists = append(lists, fn.Decl.Recv)
	}
	if fn.Decl.Type != nil && fn.Decl.Type.Params != nil {
		lists = append(lists, fn.Decl.Type.Params)
	}
	for _, l := range lists {
		for _, field := range l.List {
			if len(field.Names) == 0 {
				i++
				continue
			}
			for _, id := range field.Names {
				if id.Name == name {
					return i
				}
				i++
			}
		}
	}
	return -1
}

// GoFacts is the foreign facts of a Go function or method of import go, in
// the order its binding writes them; none for any other function. A fact
// on an operand whose type is not a slice is no fact: only a slice operand
// has a copy a `reads` fact can skip (ResolveAll reports it, S108). It reads
// what the binding's load recorded and writes nothing, so the lowering's
// workers may call it at once.
func GoFacts(f *Func) []ForeignFact {
	h := hostOf(f.Pkg)
	if h == nil || len(h.reads[f])+len(h.vouched[f]) == 0 || f.Sig == nil {
		return nil
	}
	var out []ForeignFact
	for _, name := range h.reads[f] {
		i := operandIndex(f, name)
		if !h.sliceOperand(f, i) {
			continue
		}
		out = append(out, ForeignFact{Kind: "reads", Param: name, Operand: i, Level: FactChecked, Source: "go escape analysis"})
	}
	for _, v := range h.vouched[f] {
		i := operandIndex(f, v.param)
		if !h.sliceOperand(f, i) {
			continue
		}
		out = append(out, ForeignFact{Kind: "reads", Param: v.param, Operand: i, Level: FactVouched, Source: "vouched: " + v.reason, Law: "go " + strings.Trim(f.Decl.Extern.Target.Value, "\"") + " reads " + v.param})
	}
	return out
}

// vouch is a vouched `reads` line: the binder and the reviewer's reason.
type vouch struct{ param, reason string }

// misfitReads reports, on the declaration, each binder of f's reads line
// whose operand is not a slice (S108): the binding is not what ergo bind
// go writes.
func (h *hostPkg) misfitReads(f *Func) {
	names := slices.Clone(h.reads[f])
	for _, v := range h.vouched[f] {
		names = append(names, v.param)
	}
	for _, name := range names {
		if !h.sliceOperand(f, operandIndex(f, name)) {
			h.c.errorf(f.Decl.Name, CodeType, "the `// ergo:reads` line above %s names %s, which is not a slice", f.Name, name)
		}
	}
}

// sliceOperand reports f's operand i as a slice, or a type over one.
func (h *hostPkg) sliceOperand(f *Func, i int) bool {
	if f.Sig == nil || i < 0 {
		return false
	}
	var t Type
	switch {
	case f.Decl.Recv != nil && i == 0:
		// A value receiver of a binding type (`(x IntSlice)`); a pointer
		// receiver is no slice.
		id, ok := f.Decl.Recv.List[0].Type.(*syntax.Ident)
		if !ok {
			return false
		}
		tn, ok := h.c.pkg.Scope.names[id.Name].(*TypeName)
		if !ok {
			return false
		}
		t = tn.Type
	case f.Decl.Recv != nil:
		i--
		fallthrough
	default:
		if i >= len(f.Sig.Params) {
			return false
		}
		t = f.Sig.Params[i].Type
	}
	_, ok := under(t).(*Slice)
	return ok
}
