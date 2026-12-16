package lower

import (
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Expressions. expr writes the statements an expression needs and returns
// its Go value. Evaluation order (spec D4): operands are evaluated once,
// left to right; when a later operand needs statements of its own (a call,
// try, catch, with), every earlier operand that is not a constant is bound
// to a temporary first, so Go's unspecified order between a variable read
// and a call never decides a result. && and || evaluate their right operand
// only when needed.

// operand is a lowered expression: its Go value ("" when it has none) and,
// for an untried fallible expression, the name of its error variable.
type operand struct {
	val, err string
	// fail is the label the failing returns of an inlined call jump to,
	// when the site asked for it (failJump), and failOut and failAt where
	// the call's code ended; the site places the label (placeFail).
	fail    string
	failOut *strings.Builder
	failAt  int
	// failOnly is set when every path of the call jumps to fail: the site
	// writes no jump around its handler, which would be unreachable.
	failOnly bool
}

func unparen(x syntax.Expr) syntax.Expr {
	for {
		p, ok := x.(*syntax.ParenExpr)
		if !ok {
			return x
		}
		x = p.X
	}
}

// tried is the operand of the try that starts x (through parentheses),
// or x itself when no try starts it. A lowering that looks for a shape
// that cannot fail itself (an assert's comparison, a matched Get) looks
// through the try, so that try a.b(c) == d and (try a).b(c) == d lower
// alike (q105: parentheses carry no meaning), and lowers the shape's
// operands under fc.tries, as fc.try would. A try on a catch (fc.try's
// partial catch) has no such shape.
func tried(x syntax.Expr) syntax.Expr {
	if t, ok := unparen(x).(*syntax.TryExpr); ok {
		return unparen(t.X)
	}
	return x
}

// typeOf is x's checked type.
func (fc *funcCtx) typeOf(x syntax.Expr) check.Type {
	t, ok := fc.typed(x)
	if !ok {
		ice(x, "an expression with no Types entry")
	}
	return t
}

// typed is x's checked type, and whether x has one: a package name or a
// type has none.
func (fc *funcCtx) typed(x syntax.Expr) (check.Type, bool) {
	if t, ok := fc.l.info.Types[x]; ok {
		return t, true
	}
	if p, isParen := x.(*syntax.ParenExpr); isParen {
		return fc.typed(p.X)
	}
	return nil, false
}

// noValue reports an expression with no value.
func (fc *funcCtx) noValue(x syntax.Expr) bool {
	return fc.typeOf(x).String() == "no value"
}

// fallibleExpr reports an expression that can fail and is not tried: a call
// whose error row at the site is not empty, or a with whose block ends in
// one (rows.md, Error rows 2).
func (fc *funcCtx) fallibleExpr(x syntax.Expr) bool {
	x = unparen(x)
	switch s := x.(type) {
	case *syntax.IfStmt, *syntax.SwitchStmt, *syntax.TypeSwitchStmt:
		// An if or match in value position passes a fallible branch
		// tail's failure on, as a with block does (review O2).
		return fc.tailFallible(s.(syntax.Stmt))
	}
	call, ok := x.(*syntax.CallExpr)
	if !ok {
		return false
	}
	c := fc.l.info.Calls[call]
	if c == nil {
		return false
	}
	// A with's Fails is the row its block's tails pass through.
	return failsHere(c)
}

// emits reports whether lowering x writes statements: whether x holds a
// call, try, catch, with, if, match or method value (which binds its
// receiver, methodValue) outside a function literal. A constant never does.
func (fc *funcCtx) emits(x syntax.Expr) bool {
	if _, ok := fc.l.info.Values[x]; ok {
		return false
	}
	found := false
	syntax.Inspect(x, func(n syntax.Node) bool {
		if found {
			return false
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			return false
		case *syntax.TryExpr, *syntax.CatchExpr, *syntax.IfStmt, *syntax.SwitchStmt, *syntax.TypeSwitchStmt:
			found = true
		case *syntax.CompositeLit:
			found = n.Base != nil // a record update writes its copy and stores (update)
		case *syntax.CallExpr:
			if c := fc.l.info.Calls[n]; c == nil || (c.Kind != check.CallConversion && c.Kind != check.CallLen) {
				found = true
			}
		case *syntax.Ident:
			// A scalar local's read writes its gather (scalar.go).
			found = fc.scalarIdent(n) != nil
		case *syntax.SelectorExpr:
			if _, ok := fc.l.info.Values[n]; ok {
				return false
			}
			if fc.methodOf(n) != nil || fc.l.info.MethodValues[n] != nil {
				found = true
			}
		case syntax.Expr:
			if _, ok := fc.l.info.Values[n]; ok {
				return false
			}
		}
		return true
	})
	return found
}

// handsOff reports whether x moves an owned local outside a function
// literal: its Go text is then a hand-off call (Info.Handoffs), and Go
// runs the calls of an expression before its other operations, so an
// earlier operand that may panic (a division) must be spilled first, or
// the local is no one's when that operand's defect leaves (OWGEN round 3,
// seed 1450).
func (fc *funcCtx) handsOff(x syntax.Expr) bool {
	found := false
	syntax.Inspect(x, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncLit:
			return false
		case *syntax.Ident:
			found = found || fc.l.info.Handoffs[n] != nil
		}
		return !found
	})
	return found
}

// spill binds a value to a temporary, unless it is a constant.
func (fc *funcCtx) spill(val string) string {
	if val == "" || isLiteralText(val) {
		return val
	}
	t := fc.temp("t")
	fc.line(t + " := " + val)
	return t
}

// isLiteralText reports a constant's Go text, which a spill need not bind.
func isLiteralText(s string) bool {
	return strings.HasPrefix(s, `"`) || s == "true" || s == "false"
}

// operands lowers a list left to right, spilling an operand when a later
// one writes statements.
func (fc *funcCtx) operands(list []syntax.Expr, convert bool) []string {
	later := make([]bool, len(list)+1)
	for i := len(list) - 1; i >= 0; i-- {
		later[i] = later[i+1] || fc.emits(list[i]) || fc.handsOff(list[i])
	}
	parts := fc.partsFrom(list)
	out := make([]string, len(list))
	for i, x := range list {
		if convert {
			out[i] = fc.assigned(x)
		} else {
			out[i] = fc.value(x)
		}
		if (later[i+1] || i >= parts) && !fc.isConst(x) {
			out[i] = fc.spill(out[i])
		}
	}
	fc.handParts(list)
	return out
}

func (fc *funcCtx) isConst(x syntax.Expr) bool {
	_, ok := fc.l.info.Values[x]
	return ok
}

// value lowers x, which cannot fail, to its Go value.
func (fc *funcCtx) value(x syntax.Expr) string {
	o := fc.expr(x)
	if o.err != "" {
		if fc.tries == 0 {
			ice(x, "an untried fallible expression in a value position")
		}
		// The first call under a try asked for its failures
		// its label is placed here, as try places it (triedCall).
		fc.propagateFailed(o)
	}
	return o.val
}

// assigned lowers x at an assignment site: its value with the implicit
// conversion Info records there (Info.Implicit).
func (fc *funcCtx) assigned(x syntax.Expr) string {
	return fc.convertAt(x, fc.value(x))
}

// convertAt applies the implicit conversion at x to its lowered value. A
// variant needs none: Go assigns a struct to the sealed interface its marker
// method satisfies. An operation table becomes the provider value itself
// when its functions are the type's Go methods, else an adapter.
func (fc *funcCtx) convertAt(x syntax.Expr, val string) string {
	conv, ok := fc.l.info.Implicit[x]
	if !ok {
		return fc.rowWrite(x, val) // rowgap.go
	}
	return fc.rowWrite(x, fc.convert(conv, val, x)) // rowgap.go
}

// elemAt applies the implicit conversion of element i of x, a value that a
// multi-name let takes apart, to that element's lowered value
// (Info.ImplicitElems).
func (fc *funcCtx) elemAt(x syntax.Expr, i int, val string) string {
	convs, ok := fc.l.info.ImplicitElems[x]
	if !ok {
		return val
	}
	if i >= len(convs) {
		ice(x, "element %d of a value with %d element conversions", i, len(convs))
	}
	return fc.convert(convs[i], val, x)
}

func (fc *funcCtx) convert(conv check.Conversion, val string, site syntax.Node) string {
	switch conv.Kind {
	case 0:
		return val
	case check.ConvVariant:
		// A flat union's variant goes in through its of method
		// (flatunion.go).
		v, _ := fc.flatVariantValue(conv.From, conv.To, val, site)
		return v
	case check.ConvOperations:
		if n, ok := conv.To.(*check.Named); ok && n.Obj.Pkg.Host() {
			if !goAdapterConv(conv) {
				// A Go value to a Go interface: Go's own implicit conversion.
				return val
			}
			// A value of the program to a Go interface: an adapter (IG11).
			return fc.goInterface(conv, n, val, site)
		}
		return fc.operations(conv, val, site)
	case check.ConvRow:
		// The row value holds one of the union's error variants, which
		// implement its sealed interface (D-C3).
		if fu := fc.l.flatUnionOf(conv.To); fu != nil {
			// A flat union with some error variants (MSB3): a type switch
			// on the Go error builds the variant it holds.
			self := fc.goType(conv.To)
			e, v := fc.scope.alloc("e"), fc.scope.alloc("v")
			var b strings.Builder
			b.WriteString("func(" + e + " error) " + self + " {\nswitch " + v + " := " + e + ".(type) {\n")
			for k, vt := range fu.variants {
				if fc.l.errorType(vt) {
					b.WriteString("case " + fc.goType(vt) + ":\nreturn " + fu.flatValue(&fc.typeCtx, self, k, v) + "\n")
				}
			}
			b.WriteString("}\npanic(" + e + ")\n}(" + val + ")")
			return b.String()
		}
		return val + ".(" + fc.goType(conv.To) + ")"
	case check.ConvWiden:
		return fc.widen(conv, val, site)
	case check.ConvMachine:
		// A machine's value is a Machine of its plan's initial value and
		// its step function (README Gap 46; machine.go). The plan value has
		// zero size, so evaluating it for Initial costs nothing.
		if n, ok := conv.From.(*check.Named); ok && genericMachine(n) {
			// A generic machine's conversion function (machineentry.go).
			td := fc.l.typeDecl(n.Obj, site)
			return fc.l.pkgName(machineOfKey(td.tn), "ergoMachineOf"+td.tn.Name) + "(" + fc.envExpr(site) + ", " + val + ")"
		}
		step := fc.entryOf(conv, "Step", site)
		if step == nil {
			ice(site, "a machine conversion with no step")
		}
		first := "Initial: " + val + ".Initial()"
		if start := fc.entryOf(conv, "Start", site); start != nil {
			// A machine with an input (V4): its start entry's value. The
			// plan value is not read; it has zero size and no effect.
			first = "Start: " + fc.machineStart(start, site)
		}
		return fc.goType(conv.To) + "{" + first + ", Step: " + step.g + ", After: " + fc.machineAfter(conv, site) + ", Work: " + fc.machineWork(conv, site) + ", Exit: " + fc.machineExit(conv, site) + "}"
	}
	ice(site, "an unknown implicit conversion")
	return ""
}

// widen is val, a value of the declared union conv.From, as one of
// conv.To, which holds each of its variants (ConvWiden; types.md,
// Assignability 4; subunion.go).
func (fc *funcCtx) widen(conv check.Conversion, val string, site syntax.Node) string {
	return fc.unionInto(conv.From, conv.To, val, site)
}

// expr lowers x; in a statement header, a composite literal value is
// parenthesized (header.go). A declaration's place that x reads is read as
// x's type holds it (rowRead, rowgap.go).
func (fc *funcCtx) expr(x syntax.Expr) operand {
	if v, ok := fc.preset[x]; ok {
		return operand{val: v} // evaluated once already (uigroup.go)
	}
	var o operand
	if fc.l.info.TryCovers[x] != nil {
		o = fc.covered(x)
	} else {
		o = fc.expr1(x)
	}
	if o.val != "" {
		o.val = fc.rowRead(x, o.val)
	}
	return o
}

// covered lowers x, the right operand that a try in operand position on
// its left covers (check.Info.TryCovers, q105): as under the try, every
// failure evaluated in it leaves the frame, after the left operand.
func (fc *funcCtx) covered(x syntax.Expr) operand {
	fc.tries++
	o := fc.expr1(x)
	fc.tries--
	if o.err != "" {
		fc.propagateFailed(o)
		o.err, o.fail = "", ""
	}
	return o
}

func (fc *funcCtx) expr1(x syntax.Expr) operand {
	if fc.l.vals != nil {
		if site, ok := fc.l.vals.view[x]; ok {
			return operand{val: fc.viewOperand(x, site)}
		}
	}
	o := fc.exprOf(x)
	if fc.l.vals != nil && fc.l.vals.clone[x] {
		// The value rule's copy (values.go), deep for Go (V8); the test
		// build's copy of a reads operand, compared with the value after
		// the Go call (gofacts.go).
		if g, ok := fc.l.vals.reads[x]; ok {
			o.val = fc.readsCopy(x, o.val, g)
		} else if fc.l.vals.deep[x] {
			o.val = fc.reportCopy(x, fc.cloneDeep(fc.typeOf(x), o.val, x), fc.valueWhy(x))
		} else {
			o.val = fc.reportCopy(x, fc.cloneValue(fc.typeOf(x), o.val, x), fc.valueWhy(x))
		}
	}
	o.val = fc.guardHeader(o.val)
	return fc.ownTemp(x, o) // a temporary its statement owns (R43)
}

func (fc *funcCtx) exprOf(x syntax.Expr) operand {
	if v, ok := fc.l.info.Values[x]; ok {
		return operand{val: fc.constant(fc.typeOf(x), v, x)}
	}
	if val, ok := fc.bareRecord(x); ok {
		return operand{val: val}
	}
	if w := fc.l.info.ContextValues[x]; w != nil {
		return operand{val: fc.contextValue(x, w)}
	}
	switch x := x.(type) {
	case *syntax.ParenExpr:
		return fc.expr(x.X)
	case *syntax.Ident:
		return operand{val: fc.handoff(x, fc.ident(x), x == fc.returned)}
	case *syntax.BasicLit:
		ice(x, "a literal with no Values entry")
	case *syntax.SelectorExpr:
		fc.takeField(x)
		return operand{val: fc.selector(x)}
	case *syntax.BinaryExpr:
		switch x.Op {
		case syntax.QUO, syntax.REM, syntax.SHL, syntax.SHR:
			return operand{val: fc.atSite(x, x.OpPos, fc.binary(x))}
		}
		return operand{val: fc.binary(x)}
	case *syntax.UnaryExpr:
		return operand{val: fc.unary(x)}
	case *syntax.StarExpr:
		return operand{val: fc.atSite(x, x.Pos(), "(*"+fc.value(x.X)+")")}
	case *syntax.CompositeLit:
		return operand{val: fc.composite(x, fc.typeOf(x))}
	case *syntax.IndexExpr:
		return operand{val: fc.atSite(x, x.Pos(), fc.index(x))}
	case *syntax.SliceExpr:
		return operand{val: fc.atSite(x, x.Pos(), fc.sliceExpr(x))}
	case *syntax.CallExpr:
		return fc.call(x)
	case *syntax.TryExpr:
		return fc.try(x)
	case *syntax.CatchExpr:
		return fc.catch(x, false)
	case *syntax.FuncLit:
		if fc.plainLits[x] {
			return operand{val: fc.plainLit(x)} // known.go
		}
		return operand{val: fc.funcLit(x.Type, x.Body.List, x)}
	case *syntax.IfStmt, *syntax.SwitchStmt, *syntax.TypeSwitchStmt:
		return fc.branchExpr(x)
	case *syntax.InterpolatedString:
		return operand{val: fc.interpolated(x)}
	case *syntax.ContextLit:
		// A context literal stands only as a with operand (calls.go, with)
		// or as a local context's let (body.go, let), and neither is a value;
		// the checker refuses every other place (S108).
		ice(x, "a context literal as a value; the checker refuses one (S108)")
	case *syntax.TupleExpr:
		vals := fc.operands(x.Elts, true)
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = tupleField(i) + ": " + v
		}
		return operand{val: fc.goType(fc.typeOf(x)) + "{" + strings.Join(parts, ", ") + "}"}
	case *syntax.MachineType:
		ice(x, "a machine type in an expression; the checker refuses one (S108, unexpected type form in an expression)")
	}
	unreachable(x, ruleAccepted, "an expression of the kind %T", x)
	return operand{}
}

// aliased is the TypeName that package pkg's exported type name stands
// for: an alias of a named type (`type BoardRequest =
// pipelineapi.BoardRequest`) stands for the aliased type's own; any other
// type name for itself. nil when pkg exports no type of that name.
func aliased(pkg *check.Package, name string) *check.TypeName {
	for _, o := range pkg.Exported() {
		tn, ok := o.(*check.TypeName)
		if !ok || tn.Name != name {
			continue
		}
		return unalias(tn)
	}
	return nil
}

// unalias is the TypeName tn stands for: the aliased type's own through
// each alias of a named type, else tn.
func unalias(tn *check.TypeName) *check.TypeName {
	for {
		n, ok := tn.Type.(*check.Named)
		if !ok {
			return tn
		}
		a, ok := n.Alias().(*check.Named)
		if !ok || a.Obj == nil || a.Obj == tn {
			return tn
		}
		tn = a.Obj
	}
}

// bareRecord reads the TypeName use of a bare record value. Its checked
// type holds any type arguments; those arguments are never value indices.
func (fc *funcCtx) bareRecord(x syntax.Expr) (string, bool) {
	head := x
	if ix, ok := head.(*syntax.IndexExpr); ok {
		head = unparen(ix.X)
	}
	var tn *check.TypeName
	switch head := head.(type) {
	case *syntax.Ident:
		tn, _ = fc.l.info.Uses[head].(*check.TypeName)
	case *syntax.SelectorExpr:
		id, ok := unparen(head.X).(*syntax.Ident)
		if !ok {
			return "", false
		}
		pn, ok := fc.l.info.Uses[id].(*check.PkgName)
		named, isNamed := fc.typeOf(x).(*check.Named)
		if !ok || !isNamed || aliased(pn.Pkg, head.Sel.Name) != named.Obj {
			return "", false
		}
		// A qualified expression records its package use and final type;
		// the Named's object is the selected TypeName, or the one an alias
		// of that name stands for (S109-ALIAS).
		tn = named.Obj
	default:
		return "", false
	}
	if tn == nil {
		return "", false
	}
	if n, ok := fc.typeOf(x).(*check.Named); ok && n.Obj != tn {
		// An alias (type BoardRequest = api.BoardRequest) names the
		// record its type is: read that record's declaration (I22).
		tn = n.Obj
	}
	td := fc.l.typeDecl(tn, x)
	if td.kind != kindMachine && (td.kind != kindRecord || len(td.fields) != 0) {
		ice(x, "a bare value of %s is not a record with no fields or a machine", tn.Name)
	}
	return fc.goType(fc.typeOf(x)) + "{}", true
}

// ident lowers a name: a local, a package let or a function value.
func (fc *funcCtx) ident(id *syntax.Ident) string {
	switch o := fc.l.info.Uses[id].(type) {
	case *check.Var:
		if sl := fc.scalars[o]; sl != nil {
			return fc.gather(sl) // scalar.go
		}
		if name, ok := fc.locals[o]; ok {
			return name
		}
		if name, ok := fc.l.vars[o]; ok {
			fc.l.reachStdLet(o)
			return fc.l.letRead(o, name)
		}
		ice(id, "the variable %s has no Go name", id.Name)
	case *check.Func:
		return fc.funcValue(o, fc.typeOf(id), id, nil)
	case *check.Const:
		if o.Val {
			return "true"
		}
		return "false"
	case nil:
		ice(id, "the identifier %s has no Uses entry", id.Name)
	}
	unreachable(id, ruleAccepted, "the name %s in a value position is not a variable, a function, a constant or a bare record", id.Name)
	return ""
}

// selector lowers x.f: a record's field, or a package's declaration.
func (fc *funcCtx) selector(x *syntax.SelectorExpr) string {
	if id, ok := x.X.(*syntax.Ident); ok {
		if pn, isPkg := fc.l.info.Uses[id].(*check.PkgName); isPkg {
			// The checker records no Use of the selected name: the
			// package's exported object of that name is the one.
			for _, o := range pn.Pkg.Exported() {
				switch o := o.(type) {
				case *check.Func:
					if o.Name == x.Sel.Name {
						return fc.funcValue(o, fc.typeOf(x), x, nil)
					}
				case *check.Var:
					if o.Name == x.Sel.Name && pn.Pkg.Host() {
						// A Go constant or error variable of import go
						// is Go's own; an error is the go.Error that keeps
						// it (IG5), a target of go.Is.
						goName := fc.l.hostPkg(pn.Pkg.Path, x) + "." + o.Name
						if n, ok := o.Type.(*check.Named); ok && check.IsGoError(n) {
							return fc.l.goErrorFrom() + "(" + goName + ")"
						}
						if isOptionType(o.Type) {
							// A borrowed pointer variable may be nil. Snapshot
							// it once and use the ordinary Go boundary mapping.
							r := fc.temp("borrowed")
							fc.line(r + " := " + goName)
							return fc.goResult(x, o.Type, r, "", pn.Pkg.Path+"."+o.Name)
						}
						// Typed as the binding says: Go's untyped constant
						// would take its default type (math.MaxInt64 as int).
						return "(" + fc.goType(o.Type) + ")(" + goName + ")"
					}
					if o.Name == x.Sel.Name {
						// An imported package's let, lowered with the
						// program (sources.go).
						if name, ok := fc.l.vars[o]; ok {
							fc.l.reachStdLet(o)
							return fc.l.letRead(o, name)
						}
						ice(x, "the let %s.%s has no Go name", id.Name, x.Sel.Name)
					}
				}
			}
			unreachable(x, ruleAccepted, "the selector %s.%s is no function or let of the imported package", id.Name, x.Sel.Name)
		}
	}
	if op := fc.methodOf(x); op != nil {
		return fc.methodValue(x, op)
	}
	if f := fc.l.info.MethodValues[x]; f != nil {
		return fc.methodValue196(x, f)
	}
	recv := fc.value(x.X)
	if hostRecv(fc.typeOf(x.X)) {
		// A field of a Go struct is Go's field, read as a result is
		// (gocall.go): a nil pointer is None, a Map or slice is copied.
		return fc.goResult(x, fc.typeOf(x), fc.spill(recv+"."+x.Sel.Name), "", "")
	}
	return recv + "." + fc.fieldName(x)
}

// methodOf is the operation x takes as a value (a method value, lowered by
// methodValue), or nil: a field, or a package's declaration. selector and
// emits share it, so the operand order sees every method value.
func (fc *funcCtx) methodOf(x *syntax.SelectorExpr) *check.Method {
	t, ok := fc.typed(x.X)
	if !ok {
		return nil
	}
	return operation(t, x.Sel.Name)
}

// operation is the operation name of the operation type t, or of the
// method-set constraint of the type parameter t or *t, or nil when t has no
// operation of that name (a field).
func operation(t check.Type, name string) *check.Method {
	if p, ok := t.(*check.Pointer); ok {
		if _, isParam := p.Elem.(*check.TypeParam); isParam {
			t = p.Elem
		}
	}
	var it *check.Interface
	switch t := t.(type) {
	case *check.Named:
		it, _ = t.Underlying().(*check.Interface)
	case *check.TypeParam:
		it = constraintOf(t)
	}
	if it == nil {
		return nil
	}
	for _, m := range it.Methods {
		if m.Name == name {
			return m
		}
	}
	return nil
}

// fieldName is the Go name of the field x selects.
func (fc *funcCtx) fieldName(x *syntax.SelectorExpr) string {
	t := fc.typeOf(x.X)
	if p, ok := t.(*check.Pointer); ok {
		t = p.Elem
	}
	n, ok := t.(*check.Named)
	if !ok {
		ice(x, "a field selection on %s", t)
	}
	if check.ScriptOf(n) != nil {
		return memberName(x.Sel.Name) // a Script's field is its operation's (script.go)
	}
	td := fc.l.typeDecl(n.Obj, x)
	name, ok := td.fieldName[x.Sel.Name]
	if !ok {
		ice(x.Sel, "%s has no field %s", n, x.Sel.Name)
	}
	return name
}

// binary lowers a binary operator; && and || evaluate their right operand
// only when the left one does not decide.
func (fc *funcCtx) binary(x *syntax.BinaryExpr) string {
	op := x.Op.String()
	if (op == "&&" || op == "||") && fc.emits(x.Y) {
		result := fc.temp("b")
		fc.line(result + " := " + fc.value(x.X))
		if op == "&&" {
			fc.line("if " + result + " {")
		} else {
			fc.line("if !" + result + " {")
		}
		fc.depth++
		fc.line(result + " = " + fc.value(x.Y))
		fc.depth--
		fc.line("}")
		return result
	}
	if op == ".." {
		return fc.rangeValue(x)
	}
	return fc.binaryOf(x, fc.operands([]syntax.Expr{x.X, x.Y}, false))
}

// binaryOf is the Go expression of the binary operator of x applied to the
// lowered operands parts, x.X's and x.Y's: the one spelling of an operator
// that binary and a failed assert's report (assertCompare) share. == and !=
// of an equatable but not comparable type lower to structural equality
// (equal.go).
func (fc *funcCtx) binaryOf(x *syntax.BinaryExpr, parts []string) string {
	if x.Op == syntax.EQL || x.Op == syntax.NEQ {
		// A variant compared with a flat union goes into it first
		// (flatunion.go), as Go converts it to an interface.
		lt, rt := fc.typeOf(x.X), fc.typeOf(x.Y)
		if v, ok := fc.flatVariantValue(rt, lt, parts[1], x); ok {
			parts = []string{parts[0], v}
		} else if v, ok := fc.flatVariantValue(lt, rt, parts[0], x); ok {
			parts = []string{v, parts[1]}
		}
		if needsEqual(fc.equalType(x)) {
			return fc.equalOp(x, parts) // structural equality (equal.go)
		}
	}
	if x.Op == syntax.MUL && fc.roundsProduct(x) {
		return fc.goType(fc.typeOf(x)) + "(" + parts[0] + " * " + parts[1] + ")"
	}
	return "(" + parts[0] + " " + x.Op.String() + " " + parts[1] + ")"
}

// floatLowering selects how a float product lowers. "" (the default) puts
// every product of floats that is not a constant under an explicit
// conversion to its type, T(a * b): Go may fuse a product and a sum into
// one fused multiply-add, rounding once (arm64, ppc64, s390x, riscv64;
// across statements too), and an explicit conversion rounds to the type's
// precision and stops that (the Go spec, Arithmetic operators: "An
// explicit floating-point type conversion rounds to the precision of the
// target type, preventing fusion"). So a program's float results are the
// same on every host (types.md, Numeric types; corpus-wave Q5). "fuse" is
// the reference, Go's own form, which a host may fuse: set it with
// -ldflags=-X=github.com/cevr/ergo/internal/stage0/lower.floatLowering=fuse
// to count what the rounding costs.
var floatLowering string

// roundsProduct reports a product x of floats that floatLowering puts
// under a conversion: it is not a constant (Go folds a constant exactly).
func (fc *funcCtx) roundsProduct(x syntax.Expr) bool {
	return floatLowering != "fuse" && !fc.isConst(x) && isFloatType(fc.typeOf(x))
}

// isFloatType reports float32, float64 or a type defined over one.
func isFloatType(t check.Type) bool {
	b, ok := underOf(t).(*check.Basic)
	return ok && (b.Kind == check.Float32 || b.Kind == check.Float64)
}

// rangeValue lowers a..b, which the checker types as the prelude's
// Range[T]: a literal of its lowered record, Start then End.
func (fc *funcCtx) rangeValue(x *syntax.BinaryExpr) string {
	t := fc.typeOf(x)
	n, ok := t.(*check.Named)
	if !ok || !isPreludeType(t, "Range") {
		ice(x, "a range typed %s, not the prelude's Range", t)
	}
	td := fc.l.typeDecl(n.Obj, x)
	parts := fc.operands([]syntax.Expr{x.X, x.Y}, true)
	return fc.goType(t) + "{" + td.fieldName["Start"] + ": " + parts[0] + ", " + td.fieldName["End"] + ": " + parts[1] + "}"
}

// unary lowers -x, +x, !x, ^x and &x.
func (fc *funcCtx) unary(x *syntax.UnaryExpr) string {
	op := x.Op.String()
	if fc.l.info.Relends[x] {
		// &x of a mut parameter passes its pointer on (Info.Relends).
		return fc.value(x.X)
	}
	if id, ok := unparen(x.X).(*syntax.Ident); ok && op == "&" && fc.l.info.Handoffs[id] != nil {
		// A Close through the address of an owned local takes it: its
		// entry ends here, as at a by-address receiver (place).
		fc.line("_ = " + fc.handoff(id, fc.ident(id), false))
		return "(&" + fc.ident(id) + ")"
	}
	switch op {
	case "-", "+", "!", "^", "&":
		return "(" + op + fc.value(x.X) + ")"
	}
	unreachable(x, ruleParser, "the unary operator %s", op)
	return ""
}

// composite lowers a record, slice or Map literal of type t. A record's
// fields are always keyed, in source order. A literal of a defined type
// over a slice or Map type (`Ints{1, 2}`) is that slice or Map literal
// written with the defined type's Go name, as Go writes it.
func (fc *funcCtx) composite(x *syntax.CompositeLit, t check.Type) string {
	goType := fc.goType(t)
	shape := t
	if n, ok := t.(*check.Named); ok {
		switch u := n.Underlying().(type) {
		case *check.Slice, *check.Array, *check.Map:
			shape = u
		}
	}
	switch u := shape.(type) {
	case *check.Named:
		if check.ScriptOf(u) != nil {
			return fc.scriptLit(u, x) // a Script sets no field (script.go)
		}
		td := fc.l.typeDecl(u.Obj, x)
		if td.kind != kindRecord && (td.kind != kindDefined || td.fieldName == nil) {
			unreachable(x, ruleAccepted, "a record-shaped literal of %s, which is not a record", t)
		}
		if x.Base != nil {
			return fc.update(x, t, td)
		}
		var keys, fields []string
		var values []syntax.Expr
		set := map[string]bool{}
		for i, e := range x.Elts {
			if kv, ok := e.(*syntax.KeyValueExpr); ok {
				id, ok := kv.Key.(*syntax.Ident)
				if !ok {
					ice(kv.Key, "a record literal key that is not a field name")
				}
				name, ok := td.fieldName[id.Name]
				if !ok {
					ice(id, "%s has no field %s", t, id.Name)
				}
				keys = append(keys, name)
				fields = append(fields, id.Name)
				values = append(values, kv.Value)
				set[id.Name] = true
				continue
			}
			if i >= len(td.fields) {
				ice(e, "a positional record literal with more values than fields")
			}
			keys = append(keys, td.fieldName[td.fields[i].Name])
			fields = append(fields, td.fields[i].Name)
			values = append(values, e)
			set[td.fields[i].Name] = true
		}
		vals := fc.operands(values, true)
		for i := range vals {
			vals[i] = fc.intoSlot(td, t, fields[i], vals[i])
		}
		if td.goError {
			// go.Error{Text: s}: a native error of its own (IG5).
			if len(vals) == 0 {
				return goType + "{}"
			}
			return fc.l.rt() + ".GoErrorText(" + vals[0] + ")"
		}
		parts := make([]string, len(keys))
		for i := range keys {
			parts[i] = keys[i] + ": " + vals[i]
		}
		// An omitted field takes its default: a Map field is an empty Map.
		if s, ok := u.Underlying().(*check.Struct); ok {
			parts = append(parts, fc.fieldDefaults(td, s, set)...)
		}
		return goType + "{" + strings.Join(parts, ", ") + "}"
	case *check.Slice:
		var values []syntax.Expr
		for _, e := range x.Elts {
			if _, ok := e.(*syntax.KeyValueExpr); ok {
				// The checker admits an index key of any int expression;
				// Go takes only distinct constant keys, and no Ergo rule
				// says what a computed, negative or repeated key does.
				refuse(e, "an indexed slice literal waits for the slice-key rule (Go takes only distinct constant keys); write the elements in order")
			}
			values = append(values, e)
		}
		vals := fc.elements(values, u.Elem)
		return goType + "{" + strings.Join(vals, ", ") + "}"
	case *check.Array:
		// The checker took every element in order, or none for the
		// default (types.md, Arrays 2).
		if len(x.Elts) == 0 {
			if d := fc.defaultValue(u); d != "" {
				return goType + "(" + d + ")"
			}
			return goType + "{}"
		}
		vals := fc.elements(x.Elts, u.Elem)
		return goType + "{" + strings.Join(vals, ", ") + "}"
	case *check.Map:
		fc.l.intMapConflict(u) // intmap.go: Go's map literal
		var list []syntax.Expr
		for _, e := range x.Elts {
			kv, ok := e.(*syntax.KeyValueExpr)
			if !ok {
				ice(e, "a Map literal element without a key")
			}
			list = append(list, kv.Key, kv.Value)
		}
		vals := fc.elements(list, nil)
		parts := make([]string, 0, len(vals)/2)
		for i := 0; i+1 < len(vals); i += 2 {
			parts = append(parts, vals[i]+": "+vals[i+1])
		}
		return goType + "{" + strings.Join(parts, ", ") + "}"
	}
	unreachable(x, ruleAccepted, "a composite literal of %s", t)
	return ""
}

// update lowers a record update `T{..base, F: v}` of type t (grammar.md,
// Expressions 11) to a copy of the base and one store per named field, in
// source order:
//
//	u := base
//	u.F = v
//
// The base is evaluated once, before the field values; the result is the
// copy u, and the base is unchanged. The copy is a Go value of the record
// type, so the update allocates nothing (TestRecordUpdateAllocs). Go has
// no update expression; Borgo lowers Rust's `..rest` to a called function
// literal that evaluates the field values first.
func (fc *funcCtx) update(x *syntax.CompositeLit, t check.Type, td *typeDecl) string {
	if copies, ok := fc.l.info.Spreads[x]; ok {
		return fc.spread(x, t, td, copies)
	}
	u := fc.temp("u")
	fc.line(u + " := " + fc.value(x.Base))
	var keys, fields []string
	var values []syntax.Expr
	for _, e := range x.Elts {
		kv, ok := e.(*syntax.KeyValueExpr)
		if !ok {
			ice(e, "a record update element that is not keyed")
		}
		id, ok := kv.Key.(*syntax.Ident)
		if !ok {
			ice(kv.Key, "a record update key that is not a field name")
		}
		name, ok := td.fieldName[id.Name]
		if !ok {
			ice(id, "%s has no field %s", t, id.Name)
		}
		keys = append(keys, name)
		fields = append(fields, id.Name)
		values = append(values, kv.Value)
	}
	vals := fc.operands(values, true)
	for i := range vals {
		vals[i] = fc.intoSlot(td, t, fields[i], vals[i])
	}
	vals = fc.handBase(x.Base, vals)
	fc.ownReplaced(x, u, td)
	if td.goError && len(vals) == 1 {
		// go.Error has one field: the update is a new go.Error (IG5).
		fc.line(u + " = " + fc.l.rt() + ".GoErrorText(" + vals[0] + ")")
		return u
	}
	for i := range keys {
		fc.line(u + "." + keys[i] + " = " + vals[i])
	}
	return u
}

// updateSelf is own-update-self's admission (LWR-SPREAD-SELF): it lowers
// `r = T{..r, F: v, G: w}`, an update of a let mut r stored back into r,
// to the field values, evaluated in source order, then one store per
// named field:
//
//	v1 := v
//	v2 := w
//	r.F = v1
//	r.G = v2
//
// with no copy of r into a temporary and none back. A Go record is a
// value, so storing into r's fields writes nothing another binding holds,
// and every value is evaluated before the first store, so a value that
// reads a named field (`r = T{..r, n: r.n + 1, xs: r.xs.Append(r.n)}`)
// reads the old one, as the update does. It reports false, writing
// nothing, for an update that owns or hands over resources (R43), copies
// its base or result (the value rule), spreads another type or converts.
func (fc *funcCtx) updateSelf(s *syntax.AssignStmt, target string) bool {
	lit, ok := unparen(s.Rhs[0]).(*syntax.CompositeLit)
	if !ok || lit.Base == nil {
		return false
	}
	lhs, ok := unparen(s.Lhs[0]).(*syntax.Ident)
	base, ok2 := unparen(lit.Base).(*syntax.Ident)
	if !ok || !ok2 {
		return false
	}
	v, ok := fc.l.info.Uses[lhs].(*check.Var)
	if !ok || !v.Mut() || fc.l.info.Uses[base] != check.Object(v) || !isGoPath(target) {
		return false
	}
	n, ok := v.Type.(*check.Named)
	if !ok || fc.typeOf(lit) != v.Type {
		return false
	}
	td := fc.l.typeDecl(n.Obj, lit)
	if td.kind != kindRecord || td.goError {
		return false
	}
	info := fc.l.info
	if _, ok := info.Spreads[lit]; ok {
		return false
	}
	if _, ok := info.Implicit[lit]; ok {
		return false
	}
	if len(info.Replaced[lit]) > 0 || info.PartHands[lit.Base] || info.PartHands[base] || info.OwnedVars[v] != nil || info.OwnedTemps[lit] != nil || info.OwnedTemps[base] != nil || info.Handoffs[base] != nil {
		return false
	}
	if fc.l.vals != nil && (fc.l.vals.clone[lit] || fc.l.vals.clone[lit.Base] || fc.l.vals.clone[base]) {
		return false
	}
	var keys []string
	var values []syntax.Expr
	for _, e := range lit.Elts {
		kv, ok := e.(*syntax.KeyValueExpr)
		if !ok {
			return false
		}
		id, ok := kv.Key.(*syntax.Ident)
		if !ok {
			return false
		}
		name, ok := td.fieldName[id.Name]
		if !ok {
			return false
		}
		keys = append(keys, name)
		values = append(values, kv.Value)
	}
	if !fc.l.takes("own-update-self") {
		return false
	}
	fc.l.took("own-update-self")
	vals := fc.operands(values, true)
	if len(vals) > 1 {
		// Every value before the first store: a later value may read a
		// field an earlier store names.
		for i := range vals {
			if !isGoPath(vals[i]) || strings.Contains(vals[i], ".") || vals[i] == target {
				vals[i] = fc.spill(vals[i])
			}
		}
	}
	for i := range keys {
		fc.line(target + "." + keys[i] + " = " + vals[i])
	}
	return true
}

// spread lowers a spread `T{..s, F: v}` whose base s has another record
// type (types.md, Structs 3) to its desugaring: the base bound once,
// first, then one literal of T with the named values, in source order, and
// a read of the base for each field the checker recorded as copied
// (Info.Spreads):
//
//	b := s
//	T{F: v, G: b.G}
//
// These are field moves, as hand Go writes them; nothing is allocated. A
// base that lowers to a Go variable or field path is read in place when no
// named value writes statements (so none can run before the reads): the
// literal is then T{F: v, G: s.G}, with no copy of the base.
func (fc *funcCtx) spread(x *syntax.CompositeLit, t check.Type, td *typeDecl, copies []check.Spread) string {
	base := fc.value(x.Base)
	b := base
	inPlace := isGoPath(base)
	for _, e := range x.Elts {
		inPlace = inPlace && !fc.emits(e.(*syntax.KeyValueExpr).Value)
	}
	replaced := len(fc.l.info.Replaced[x]) > 0
	switch {
	case len(copies) == 0 && !replaced:
		fc.line("_ = " + base)
	case !inPlace:
		b = fc.temp("b")
		fc.line(b + " := " + base)
	}
	var parts, fields []string
	var values []syntax.Expr
	for _, e := range x.Elts {
		kv := e.(*syntax.KeyValueExpr)
		name, ok := td.fieldName[kv.Key.(*syntax.Ident).Name]
		if !ok {
			ice(kv.Key, "%s has no field %s", t, kv.Key)
		}
		parts = append(parts, name)
		fields = append(fields, kv.Key.(*syntax.Ident).Name)
		values = append(values, kv.Value)
	}
	vals := fc.operands(values, true)
	for i := range vals {
		vals[i] = fc.intoSlot(td, t, fields[i], vals[i])
	}
	vals = fc.handBase(x.Base, vals)
	for i := range parts {
		parts[i] += ": " + vals[i]
	}
	if len(copies) > 0 || replaced {
		sn, ok := fc.typeOf(x.Base).(*check.Named)
		if !ok {
			ice(x.Base, "a spread base of type %s", fc.typeOf(x.Base))
		}
		std := fc.l.typeDecl(sn.Obj, x.Base)
		fc.ownReplaced(x, b, std)
		for _, c := range copies {
			parts = append(parts, td.fieldName[c.Field.Name]+": "+b+"."+std.fieldName[c.From.Name])
		}
	}
	return fc.goType(t) + "{" + strings.Join(parts, ", ") + "}"
}

// isGoPath reports whether s is a Go variable or a field path of one,
// `a` or `a.b.c`: reading it has no effect and no cost.
func isGoPath(s string) bool {
	for _, part := range strings.Split(s, ".") {
		if part == "" || part[0] >= '0' && part[0] <= '9' {
			return false
		}
		for _, r := range part {
			if r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
				return false
			}
		}
	}
	return true
}

// elements lowers composite elements left to right; an elided-type element
// {…} takes its checked type.
func (fc *funcCtx) elements(list []syntax.Expr, _ check.Type) []string {
	later := make([]bool, len(list)+1)
	for i := len(list) - 1; i >= 0; i-- {
		later[i] = later[i+1] || fc.emits(list[i]) || fc.handsOff(list[i])
	}
	parts := fc.partsFrom(list)
	out := make([]string, len(list))
	for i, e := range list {
		if lit, ok := e.(*syntax.CompositeLit); ok && lit.Type == nil {
			// An elided literal is still a value its statement may own.
			out[i] = fc.ownTemp(lit, operand{val: fc.composite(lit, fc.typeOf(lit))}).val
		} else {
			out[i] = fc.assigned(e)
		}
		if (later[i+1] || i >= parts) && !fc.isConst(e) {
			out[i] = fc.spill(out[i])
		}
	}
	fc.handParts(list)
	return out
}

// index lowers xs[i], and Fn[int], an explicit instance of a generic
// function used as a value (Info.Instances, D-E1). A Map read never
// reaches it: the checker refuses it (D-D4, write m.Get(k)), and a Map
// write is an assignment target.
func (fc *funcCtx) index(x *syntax.IndexExpr) string {
	if sig, ok := fc.typeOf(x.X).(*check.Signature); ok && len(sig.TParams) > 0 {
		inst := fc.l.info.Instances[x]
		if inst == nil {
			ice(x, "the instance %s has no Instances entry", fc.typeOf(x.X))
		}
		return fc.funcValue(inst.Func, fc.typeOf(x), x, inst)
	}
	if _, isMap := fc.typeOf(x.X).(*check.Map); isMap {
		ice(x, "a Map read reached lowering; the checker refuses it (D-D4)")
	}
	if len(x.Indices) != 1 {
		ice(x, "an index with %d indices", len(x.Indices))
	}
	unchecked := fc.provedIndex(x) // bounds.go
	if unchecked {
		fc.indexFact(x) // facts.go
		unchecked = fc.uncheckedOK()
	}
	var parts []string
	if fc.arrayReadInPlace(x) {
		// The index writes no storage, so the array is read where it is,
		// after the index's statements: no copy of the whole array.
		parts = []string{fc.value(x.X), fc.value(x.Indices[0])}
	} else {
		parts = fc.operands([]syntax.Expr{x.X, x.Indices[0]}, false)
	}
	if unchecked {
		fc.l.took("bounds-unchecked")
		if _, isSlice := fc.typeOf(x.X).(*check.Slice); isSlice {
			return "(*" + fc.l.rt() + ".AddrAt(" + parts[0] + ", " + parts[1] + "))"
		}
		return fc.l.rt() + ".ByteAt(" + parts[0] + ", " + parts[1] + ")"
	}
	return parts[0] + "[" + parts[1] + "]"
}

// arrayLowering "spill" selects the reference lowering of an array index
// whose index writes statements: the array is bound to a temporary first,
// a copy of all its elements (the test hook of arrayReadInPlace).
var arrayLowering string

// arrayReadInPlace reports an index a[i] of an array whose index i can
// write no array: Ergo reads a before i, and when i calls a function,
// operands binds a's value to a temporary first, a copy of the whole array
// per read (the HP lane's hash table: 128 KB a probe). When nothing in i
// can write a, a read after i's statements reads the same value, so a is
// read where it is. A hand-off or a part hand-over in either operand keeps
// operands' order for its frame rule.
func (fc *funcCtx) arrayReadInPlace(x *syntax.IndexExpr) bool {
	if arrayLowering == "spill" {
		return false
	}
	if _, ok := fc.typeOf(x.X).(*check.Array); !ok {
		return false
	}
	list := []syntax.Expr{x.X, x.Indices[0]}
	if fc.partsFrom(list) != len(list) || fc.handsOff(x.X) || fc.handsOff(x.Indices[0]) {
		return false
	}
	return fc.writesNothing(x.Indices[0])
}

// writesNothing reports that x can write no array another operand reads
// (arrayReadInPlace). Only a call writes, and a call of a named function
// writes another frame's array only through a pointer it is passed (a
// named function captures nothing; an escaping literal cannot capture a
// let mut that is written after, types.md Bindings): so x writes nothing
// when each call in it is a conversion, len, or a call of a named function
// with no pointer parameter, its receiver included, and x holds no function
// literal, which may write a let mut it captures. A call of a function
// value, an operation or a builtin that writes is refused.
func (fc *funcCtx) writesNothing(x syntax.Expr) bool {
	ok := true
	syntax.Inspect(x, func(n syntax.Node) bool {
		if !ok {
			return false
		}
		switch n := n.(type) {
		case *syntax.FuncLit:
			ok = false
		case *syntax.CallExpr:
			c := fc.l.info.Calls[n]
			switch {
			case c != nil && (c.Kind == check.CallConversion || c.Kind == check.CallLen):
			case c == nil || c.Kind != check.CallFunc || c.Func == nil || c.Func.Sig == nil:
				ok = false
			default:
				for _, p := range c.Func.Sig.Params {
					if _, ptr := p.Type.(*check.Pointer); ptr {
						ok = false
					}
				}
			}
		}
		return ok
	})
	return ok
}

// sliceCutLen reports whether x, a two-index cut s[lo:hi] of a slice,
// checks its high bound against len(s), never against Go's spare capacity
// (docs/spec/types.md, Bindings: Slice bounds). An array cut already has
// cap == len; a string cut has no spare capacity; a three-index cut keeps
// Go's rule; and a missing high bound (s[lo:]) is len(s) already.
func (fc *funcCtx) sliceCutLen(x *syntax.SliceExpr) bool {
	_, slice := underEqual(fc.typeOf(x.X)).(*check.Slice)
	return slice && !x.Slice3 && x.High != nil
}

// sliceExpr lowers xs[a:b] and xs[a:b:c].
func (fc *funcCtx) sliceExpr(x *syntax.SliceExpr) string {
	proved := fc.provedSlice(x) // bounds.go
	if proved {
		fc.cutFact(x) // facts.go
	}
	if proved && fc.uncheckedOK() {
		fc.l.took("bounds-unchecked")
		// The subject is a local (bounds.go, subject), so its Go text is a
		// name, read again for a missing high bound. A cut of a constant
		// length, s[a:a+n], passes n itself, so gc knows the result's
		// length; the high bound is a sum of locals, with no effect to keep.
		if n := fc.sliceLen(x); n > 0 {
			parts := fc.operands([]syntax.Expr{x.X, x.Low}, false)
			return fc.l.rt() + ".StringN(" + parts[0] + ", " + parts[1] + ", " + strconv.FormatInt(n, 10) + ")"
		}
		list := []syntax.Expr{x.X}
		for _, e := range []syntax.Expr{x.Low, x.High} {
			if e != nil {
				list = append(list, e)
			}
		}
		parts := fc.operands(list, false)
		low, high, i := "0", "len("+parts[0]+")", 1
		if x.Low != nil {
			low, i = parts[i], i+1
		}
		if x.High != nil {
			high = parts[i]
		}
		return fc.l.rt() + ".StringAt(" + parts[0] + ", " + low + ", " + high + ")"
	}
	list := []syntax.Expr{x.X}
	for _, e := range []syntax.Expr{x.Low, x.High, x.Max} {
		if e != nil {
			list = append(list, e)
		}
	}
	parts := fc.operands(list, false)
	i := 1
	part := func(e syntax.Expr) string {
		if e == nil {
			return ""
		}
		s := parts[i]
		i++
		return s
	}
	low, high := part(x.Low), part(x.High)
	switch underEqual(fc.typeOf(x.X)).(type) {
	case *check.Array:
		if !fc.isPlace(x.X) {
			// Go slices only an addressable array (types.md, Arrays 4). The
			// value rule copies the slice where a write could be seen through
			// another binding, as it copies a slice of a slice.
			parts[0] = fc.spill(parts[0])
		}
	case *check.Slice:
		if fc.sliceCutLen(x) {
			// Go's cut checks hi against cap, but Ergo's against len
			// (types.md, Bindings: Slice bounds): the runtime helper makes
			// a valid cut keep Go's capacity (reslices still append in
			// place) and a cut into spare capacity a Go bounds defect.
			if low == "" {
				low = "0"
			} else if !isInt(fc.typeOf(x.Low)) {
				low = "int(" + low + ")" // SliceCut takes int bounds
			}
			if !isInt(fc.typeOf(x.High)) {
				high = "int(" + high + ")"
			}
			return fc.l.taskPkg() + ".SliceCut(" + parts[0] + ", " + low + ", " + high + ")"
		}
	}
	if x.Slice3 {
		return parts[0] + "[" + low + ":" + high + ":" + part(x.Max) + "]"
	}
	return parts[0] + "[" + low + ":" + high + "]"
}

// try lowers try e: e's value, or a failure of the current frame (rows.md,
// Error rows 7). try on a catch makes the catch partial: the failures no arm
// handles escape.
func (fc *funcCtx) try(x *syntax.TryExpr) operand {
	// try covers the whole expression: a failure inside the caught
	// expression of a partial catch propagates too (D-C3).
	fc.tries++
	if c, ok := unparen(x.X).(*syntax.CatchExpr); ok {
		o := fc.catch(c, true)
		fc.tries--
		return o
	}
	o := fc.askedFor(x.X, triedCall(x.X))
	fc.tries--
	if o.err != "" {
		fc.propagateFailed(o)
	}
	return operand{val: o.val}
}

// asked lowers x as the operand of a catch or a try that places its
// inlined failing returns (failJump, inline.go).
func (fc *funcCtx) asked(x syntax.Expr) operand { return fc.askedFor(x, unparen(x)) }

// askedFor lowers x, asking for the failures of call (failJump).
func (fc *funcCtx) askedFor(x syntax.Expr, call syntax.Expr) operand {
	saved := fc.failJump
	fc.failJump = call
	defer func() { fc.failJump = saved }()
	return fc.expr(x)
}

// underTry lowers, until the returned func runs, under the try that
// starts a shape looked through (tried): it covers the shape's x, and asks
// for the failures of the call x evaluates first, as fc.try asks.
func (fc *funcCtx) underTry(x syntax.Expr) func() {
	fc.tries++
	saved := fc.failJump
	fc.failJump = triedCall(x)
	return func() {
		fc.failJump = saved
		fc.tries--
	}
}

// underTriedAssert is f, under the try that starts the assert's condition
// x when one does (underTry).
func (fc *funcCtx) underTriedAssert(x syntax.Expr, f func() (string, string)) (string, string) {
	if t := tried(x); t != x {
		defer fc.underTry(t)()
	}
	return f()
}

// triedCall is the expression whose failures a try over x asks for: the call
// x evaluates first, through the left operand of a binary expression, a
// selector, an index and a method call's receiver, past parentheses; or
// x itself when that is no call. A try never groups (grammar.md,
// Expressions 1), so try r(4).N * 2 is a try over the product, and its
// first call is r(4), whose failures (try r(4)).N * 2 asks for too: the
// two lower to one Go text, as parentheses round a try carry no meaning
// (q105; batch-19 B7h). value places the label of the first call where
// its value is read.
func triedCall(x syntax.Expr) syntax.Expr {
	x = unparen(x)
	if c := firstCall(x); c != nil {
		return c
	}
	return x
}

// firstCall is the call x evaluates first along its leftmost operands, or
// nil.
func firstCall(x syntax.Expr) *syntax.CallExpr {
	switch y := unparen(x).(type) {
	case *syntax.BinaryExpr:
		return firstCall(y.X)
	case *syntax.SelectorExpr:
		return firstCall(y.X)
	case *syntax.IndexExpr:
		return firstCall(y.X)
	case *syntax.CallExpr:
		if sel, ok := unparen(y.Fun).(*syntax.SelectorExpr); ok {
			if c := firstCall(sel.X); c != nil {
				return c
			}
		}
		return y
	}
	return nil
}

// placeFail places the label of o's inlined failing returns (failJump),
// and reports whether the site writes its handler under it, past a jump
// around it (failAround): only when direct (the site declares nothing
// before its handler). Otherwise the label goes where the call's code
// ended, the join of the reference. Every writer between the call and its
// site places the label first (ownTemp, covered), so nothing was written
// since the call.
func (fc *funcCtx) placeFail(o operand, direct bool) bool {
	if o.fail == "" {
		return false
	}
	if o.failOut != fc.out || fc.out.Len() != o.failAt {
		ice(nil, "code written between an inlined call and the site that places its failure label %s", o.fail)
	}
	if direct {
		fc.l.stats.FailsAround++
		return true
	}
	fc.l.stats.FailsJoined++
	fc.line(o.fail + ":")
	return false
}

// joinFail places o's failure label at the join, before a writer that
// stands between the call and its site writes, and returns o without it.
func (fc *funcCtx) joinFail(o operand) operand {
	fc.placeFail(o, false)
	o.fail = ""
	return o
}

// propagateFailed leaves the frame with o's error when it failed, the
// success path jumping around the test when o's failures jump to their
// own label (failJump).
func (fc *funcCtx) propagateFailed(o operand) {
	past := fc.failAround(o, true)
	if past != "" {
		fc.l.stats.TriesAround++
	}
	fc.propagate(o.err)
	fc.failPast(past)
}

// failAround writes, when placeFail let the site do so, the jump that
// takes the success path around the handler and the label of the
// handler, and returns the label after the handler, which failPast
// writes ("" when the failures meet the success path at the join).
func (fc *funcCtx) failAround(o operand, direct bool) string {
	if !fc.placeFail(o, direct) {
		return ""
	}
	if o.failOnly {
		// No success path reaches here: the handler follows the call's
		// block, with nothing to jump around (go vet: unreachable code).
		fc.line(o.fail + ":")
		return ""
	}
	past := fc.temp("past")
	fc.line("goto " + past)
	fc.line(o.fail + ":")
	return past
}

// failPast writes the label after a handler (failAround), on an empty
// statement: the handler may end a switch case, where the next token is
// a case, and Go labels only a statement.
func (fc *funcCtx) failPast(past string) {
	if past != "" {
		fc.line(past + ": ;")
	}
}

// propagate leaves the frame with err when it is not nil (rows.md, Error
// rows 7).
func (fc *funcCtx) propagate(err string) {
	fc.line("if " + err + " != nil {")
	fc.depth++
	fc.fail(err)
	fc.depth--
	fc.line("}")
}

// catch lowers e catch { arms } to a type switch on e's error (rows.md,
// Catch). An arm handles exactly its types. What no arm names is, under try,
// the rest of the row, which leaves the frame; in a total catch it is a
// defect, re-panicked, never a typed failure (Catch 6).
func (fc *funcCtx) catch(x *syntax.CatchExpr, partial bool) operand {
	m := fc.l.info.Matches[x]
	if m == nil {
		ice(x, "a catch with no Matches entry")
	}
	if m.Partial != partial {
		ice(x, "a catch whose Partial fact disagrees with its try")
	}
	if fc.readCopy != nil {
		if call, ok := unparen(x.X).(*syntax.CallExpr); ok {
			if c := fc.l.info.Calls[call]; c != nil && !failsHere(c) {
				return fc.expr(x.X)
			}
		}
	}
	plain := fc.plainCatch(x, m)
	if plain && catchBinding(fc.l.info, x) == nil {
		fc.rawErr = x.X
	}
	var o operand
	if plain {
		o = fc.expr(x.X)
	} else {
		o = fc.asked(x.X)
	}
	fc.rawErr = nil
	if o.err == "" {
		ice(x.X, "catch on an expression that cannot fail")
	}
	if plain {
		return fc.plainCatchBody(x, m, o)
	}
	result := ""
	alias := fc.simpleCatch(x) && fc.catchAlias(x, m, o)
	// With no value to declare, the handler is jumped around (failJump).
	past := fc.failAround(o, alias || m.Result == nil)
	defer fc.failPast(past)
	if past != "" && alias {
		fc.l.stats.AliasesAround++
	}
	if alias {
		// The catch's value is its operand's (forms.go): no arm yields.
	} else if m.Result != nil {
		result = fc.temp("v")
		fc.line("var " + result + " " + fc.goType(m.Result))
		fc.armHeldVar(x, result)
		fc.armValueVar(x, result)
	} else if o.val != "" {
		// The catch's value is discarded (D-C1), so the caught value is
		// too; its failure is not (stage C round 3 review M1).
		fc.line("_ = " + o.val)
	}
	if !fc.simpleCatch(x) {
		fc.trackResultSite(x, result)
		fc.patternCatch(x, m, o, result, partial)
		fc.armValueEnd(x, result)
		return operand{val: result}
	}
	fc.trackResultSite(x, result)
	type arm struct {
		types []string
		as    *check.Var
		body  []syntax.Stmt
	}
	var arms []arm
	bind := false
	seen := map[string]bool{}
	// A named row's arm lists its variants (namedrow.go).
	caseTypes := func(t check.Type, item syntax.Node) []string {
		gs := fc.l.caseGoTypes(t, fc.goType)
		for _, goType := range gs {
			if seen[goType] {
				unreachable(item, ruleCaughtTwice, "a catch arm of the Go type %s, which an earlier arm takes", goType)
			}
			seen[goType] = true
		}
		return gs
	}
	for _, a := range x.Arms {
		ar := arm{body: a.Body}
		for _, te := range a.Types {
			p := fc.l.info.Patterns[te]
			if p == nil {
				ice(te, "a catch arm with no Patterns entry")
			}
			switch p.Kind {
			case check.PatTypeTest:
				ar.types = append(ar.types, caseTypes(p.Type, te)...)
			case check.PatAs:
				if len(a.Types) != 1 || len(p.Elems) != 1 || p.Elems[0].Kind != check.PatTypeTest || p.Var == nil {
					unreachable(te, ruleSimpleCatch, "an as pattern that is not one type test in an arm of its own")
				}
				ar.types = append(ar.types, caseTypes(p.Elems[0].Type, te)...)
				ar.as, bind = p.Var, true
			default:
				unreachable(te, ruleSimpleCatch, "a catch pattern that is not a type test")
			}
		}
		arms = append(arms, ar)
	}
	if !bind && len(arms) == 1 && len(arms[0].types) == 1 && fc.soleFailure(x) {
		// The row is the arm's one variant (forms.go): a non-nil error is
		// it, so the arm runs with no type switch and no defect arm.
		fc.line("if " + o.err + " != nil {")
		fc.depth++
		fc.arm(x.Arms[0], result, m.Result)
		fc.depth--
		if result != "" && o.val != "" {
			fc.line("} else {")
			fc.line("\t" + result + " = " + fc.caughtValue(x, m, o.val))
		}
		fc.line("}")
		if alias {
			return operand{val: o.val}
		}
		fc.markFresh(result)
		return operand{val: result}
	}
	fc.line("if " + o.err + " != nil {")
	fc.depth++
	narrowed := ""
	if bind {
		narrowed = fc.temp("caught")
		fc.line("switch " + narrowed + " := " + o.err + ".(type) {")
	} else {
		fc.line("switch " + o.err + ".(type) {")
	}
	fc.enterSwitch()
	for i, a := range arms {
		fc.line("case " + strings.Join(a.types, ", ") + ":")
		fc.depth++
		if a.as != nil {
			name := fc.declare(a.as)
			fc.line(name + " := " + narrowed)
			if !fc.l.reads[a.as] {
				fc.line("_ = " + name)
			}
		} else if bind {
			fc.line("_ = " + narrowed)
		}
		fc.arm(x.Arms[i], result, m.Result)
		fc.depth--
	}
	fc.line("default:")
	fc.depth++
	if bind {
		fc.line("_ = " + narrowed)
	}
	if partial {
		fc.fail(o.err)
	} else {
		fc.line("panic(" + o.err + ")")
	}
	fc.depth--
	fc.leaveSwitch()
	fc.line("}")
	fc.depth--
	if result != "" && o.val != "" {
		fc.line("} else {")
		fc.line("\t" + result + " = " + fc.returnedTemp(check.ReturnedKey(x.X), fc.caughtValue(x, m, o.val)))
		if site := fc.resultNames[result]; site != "" {
			fc.line("\t" + site + " = " + fc.resultSite(x.X))
		}
	}
	fc.line("}")
	if alias {
		return operand{val: o.val}
	}
	fc.armValueEnd(x, result)
	fc.markFresh(result)
	return operand{val: result}
}

// caughtValue is val, the value of the catch x's operand when it does not
// fail, as the catch's value: a variant goes into the flat union its arms'
// types join to (flatunion.go).
func (fc *funcCtx) caughtValue(x *syntax.CatchExpr, m *check.Match, val string) string {
	v, _ := fc.flatVariantValue(fc.typeOf(x.X), m.Result, val, x)
	return v
}

// arm writes a catch arm's statements; its last expression is the catch's
// value, of the type rt, when the catch has one. It reports whether the
// arm's Go form terminates (the match tree, M1b, reads it).
func (fc *funcCtx) arm(a *syntax.CatchArm, result string, rt check.Type) bool {
	return fc.scoped(a, func() bool { return fc.armBody(a, result, rt) })
}

// armBody writes a catch arm's statements; arm ends its scope.
func (fc *funcCtx) armBody(a *syntax.CatchArm, result string, rt check.Type) bool {
	list := a.Body
	if len(list) == 0 {
		return false
	}
	if result != "" {
		return fc.yieldList(list, dest{kind: destAssign, name: result, site: fc.resultNames[result], typ: rt})
	}
	last, isExpr := list[len(list)-1].(*syntax.ExprStmt)
	if !isExpr {
		return fc.stmts(list)
	}
	fc.stmts(list[:len(list)-1])
	fc.at(last)
	if result == "" {
		fc.discard(last.X)
		return false
	}
	fc.line(result + " = " + fc.assigned(last.X))
	return false
}

// funcLit lowers a function literal or a trailing block to a Go closure of
// the uniform function shape (typeCtx.funcType): it takes the caller's
// environment and returns its value, or struct{}{} when it has none (a unit
// frame, errReturn), and an error. Its rows are its Info.Literals
// signature; its body is its own frame.
func (fc *funcCtx) funcLit(ft *syntax.FuncType, list []syntax.Stmt, n syntax.Node) string {
	sig := fc.l.info.Literals[n]
	if sig == nil {
		ice(n, "a function literal with no Literals entry")
	}
	if len(sig.Results) > 1 {
		unreachable(n, ruleOneResult, "a function literal with %d results", len(sig.Results))
	}
	// An escaping literal takes its copies of captured values first
	// (values.go, snapshot).
	return fc.snapshot(n, func() string {
		return fc.taskSnapshot(n, func() string { return fc.funcLitClosure(ft, list, n, sig) })
	})
}

// funcLitClosure is funcLit's Go function literal.
func (fc *funcCtx) funcLitClosure(ft *syntax.FuncType, list []syntax.Stmt, n syntax.Node, sig *check.Signature) string {
	inner := fc.innerFuncCtx()
	return fc.envClosure(callerEnv, "env", n, func(env string) (parts []string, results, body string) {
		inner.env = env
		inner.frame = newFrame(nil, true, framePolls(fc.l.info, n))
		var params []*check.Var
		if ft != nil && ft.Params != nil {
			for _, field := range ft.Params.List {
				for _, id := range field.Names {
					v, _ := fc.l.info.Defs[id].(*check.Var)
					params = append(params, v)
				}
			}
		}
		if len(params) != len(sig.Params) {
			ice(n, "a literal declares %d parameters and its signature has %d", len(params), len(sig.Params))
		}
		ip := fc.l.inPlace[n]
		for i, p := range sig.Params {
			if ip != nil {
				// The held value's address: s is (*p), and the let that
				// binds it is not written (refown.go, inPlaceLit).
				name := fc.scope.alloc("p")
				inner.locals[ip.held] = "(*" + name + ")"
				parts = append(parts, name+" *"+fc.goType(p.Type))
				continue
			}
			name := fc.scope.alloc("_p")
			if params[i] != nil {
				name = inner.declare(params[i])
			}
			parts = append(parts, name+" "+fc.goType(p.Type))
		}
		var result check.Type
		if len(sig.Results) == 1 {
			result = sig.Results[0]
		}
		if ip != nil {
			result, list = ip.result, list[1:]
			inner.inPlaceTail = ip.tail
		}
		inner.frame.result = result
		inner.frame.unit = result == nil
		inner.depth = fc.depth + 1
		results = fc.valueResults(result)
		capture := fc.l.info.TaskCaptures[n]
		ownsCaptures := capture != nil && !capture.Repeated
		if fc.l.bodyNeedsFrame(list) || fc.l.ownsParams(params) || ownsCaptures {
			// The literal is a frame of its own (stage D3b, Rule 2).
			errName := fc.scope.alloc("err")
			named := result
			if named == nil {
				named = check.NoValue // the unit shape's blank struct{}
			}
			results = fc.namedResults(named, errName)
			inner.site = n
			inner.frame.plain = !fc.l.bodyNeedsScope(list)
			inner.openFrame(errName)
			for _, v := range params {
				inner.ownVar(v, n) // a taken parameter, before the entry poll (R8)
			}
			if ownsCaptures {
				for _, v := range capture.Vars {
					inner.ownVar(v, n)
				}
			}
		}
		inner.entryPoll(fc.l.info, n)
		// A trailing block yields its last statement (Info.Tails); a function
		// literal's body is a function body.
		if ft == nil {
			inner.blockBody(list)
		} else {
			inner.body(list)
		}
		return parts, results, inner.out.String()
	})
}

// retTail returns a block's tail value from a literal's frame.
func (fc *funcCtx) retTail(x syntax.Expr) {
	f := fc.frame
	if fc.fallibleExpr(x) {
		o := fc.expr(x)
		if f.result != nil {
			fc.returnFallible(x, o)
		} else {
			fc.line(fc.errReturn(o.err))
		}
		return
	}
	if f.result == nil {
		fc.discard(x)
		fc.line(fc.errReturn("nil"))
		return
	}
	if id, ok := unparen(x).(*syntax.Ident); ok {
		fc.returned = id // a returned local is kept until the exit (R10)
	}
	val := fc.assigned(x)
	fc.returned = nil
	fc.line("return " + fc.returnedTemp(check.ReturnedKey(x), val) + ", nil")
}

// simpleCatch reports a catch a Go type switch on the error lowers: arms of
// type tests and a single `T as e`.
func (fc *funcCtx) simpleCatch(x *syntax.CatchExpr) bool {
	for _, a := range x.Arms {
		for _, te := range a.Types {
			p := fc.l.info.Patterns[te]
			if p == nil {
				return false
			}
			switch p.Kind {
			case check.PatTypeTest:
			case check.PatAs:
				if len(a.Types) != 1 || len(p.Elems) != 1 || p.Elems[0].Kind != check.PatTypeTest || p.Var == nil {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// patternCatch lowers a catch with record patterns, `case err:` or `case _`
// (D-C3) as patternMatch lowers a match: the subject is the row value of the
// caught row, a Go error, and the arms are its rows. A decision tree
// (matchtree.go, M1b) tests the error's type once, with a type switch, and
// then its fields; past the tree's bound it is one expressionless Go switch
// (flatPatternCatch). A `case err:` arm binds that error (its row value);
// what no arm handles leaves the frame under try, and is a re-panicked
// defect otherwise (rows.md, Catch 6): the same error value either way.
func (fc *funcCtx) patternCatch(x *syntax.CatchExpr, m *check.Match, o operand, result string, partial bool) {
	row := &check.Union{Variants: m.Subjects}
	fc.line("if " + o.err + " != nil {")
	fc.depth++
	rest := func() {
		if partial {
			fc.fail(o.err)
		} else {
			fc.line("panic(" + o.err + ")")
		}
	}
	arms := make([]treeArm, len(x.Arms))
	for k, a := range x.Arms {
		for _, te := range a.Types {
			p := fc.l.info.Patterns[te]
			if p == nil {
				ice(te, "a catch arm with no Patterns entry")
			}
			arms[k].alts = append(arms[k].alts, p)
		}
		arms[k].body = func() bool { return fc.arm(a, result, m.Result) }
	}
	if tree := fc.matchTree(x, []string{o.err}, []check.Type{row}, arms); tree != nil {
		exit := treeExit{
			needed: func(bool) bool { return true },
			write: func() {
				fc.depth++
				rest()
				fc.depth--
			},
		}
		fc.emitMatchTree(x, tree, arms, exit)
	} else {
		fc.flatPatternCatch(x, o.err, row, result, m.Result, rest)
	}
	fc.depth--
	if result != "" && o.val != "" {
		fc.line("} else {")
		fc.line("\t" + result + " = " + fc.returnedTemp(check.ReturnedKey(x.X), fc.caughtValue(x, m, o.val)))
		if site := fc.resultNames[result]; site != "" {
			fc.line("\t" + site + " = " + fc.resultSite(x.X))
		}
	}
	fc.line("}")
}

// flatPatternCatch lowers a catch's arms to one expressionless Go switch
// over the error err of the row type row, each arm's condition its
// patterns' tests; rest writes what no arm handles. It is the reference of
// the catch's tree (M1b).
func (fc *funcCtx) flatPatternCatch(x *syntax.CatchExpr, err string, row check.Type, result string, rt check.Type, rest func()) {
	fc.line("switch {")
	fc.enterSwitch()
	hasDefault := false
	for _, a := range x.Arms {
		var conds []string
		var binds [][]patBind
		always := false
		for _, te := range a.Types {
			p := fc.l.info.Patterns[te]
			if p == nil {
				ice(te, "a catch arm with no Patterns entry")
			}
			var tests []string
			var b []patBind
			fc.pattern(p, err, row, te, &tests, &b)
			cond := strings.Join(tests, " && ")
			if cond == "" {
				always, cond = true, "true"
			}
			conds = append(conds, cond)
			binds = append(binds, b)
		}
		if always {
			hasDefault = true
			fc.line("default:")
		} else {
			parts := make([]string, len(conds))
			for i, c := range conds {
				parts[i] = c
				if len(conds) > 1 {
					parts[i] = "(" + c + ")"
				}
			}
			fc.line("case " + strings.Join(parts, " || ") + ":")
		}
		fc.depth++
		fc.bindArm(conds, binds)
		fc.arm(a, result, rt)
		fc.depth--
	}
	if !hasDefault {
		fc.line("default:")
		fc.depth++
		rest()
		fc.depth--
	}
	fc.leaveSwitch()
	fc.line("}")
}
