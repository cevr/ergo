package lower

// IR builder: literal(v) and the interpolation of a composite value
// (types.md, Text forms; DTF1). The text of a value is its Ergo literal,
// derived from its type; the evaluator's literal (eval/arguments.go) is
// the reference model.
//
// The lowering adds, per printed type and asking package, one IR function
// with no source declaration (as the machine value functions,
// ir_machine.go), which appends the text of a value to a buffer:
//
//	func ergoLiteralT(b []byte, v T) []byte
//
// Its constant segments are constants; a basic leaf is strconv's Append
// function (a float's ".0" rule and a duration's unit are IR); a record
// appends field by field, a slice or an array by a loop, a union through
// the IR match form (so a flat union and a sealed interface both work, and
// the form is erased as any match is), a Map by collecting its keys and
// sorting them (by value for a basic key, else by their text). A part that
// is not data is its marker, a constant. literal(v) is
// string(f(buf[:0], v)), buf a local array. Nothing here is Go text but the
// functions' headers; nothing calls the test harness's helpers, which the
// run build has not.
//
// A body that calls literal, or interpolates a composite, and keeps its
// source body (the IR builder gave it up) is refused (literalFallback):
// the text emitter has no literal (IR-ONLY).
//
// Prior art: Rust's #[derive(Debug)] and OCaml's ppx_deriving show write a
// function per type at build; Haskell's derived showsPrec appends to an
// accumulator (ShowS), as these functions append to b. Go's %#v and
// Gleam's string.inspect walk the value by reflection instead.

import (
	"math"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/std"
	"ergo.local/prototype/internal/sketch/syntax"
)

// literalKey is the package-scope key of the text function of t that the
// package ask's bodies call; runner selects the runner's text (DTF4).
func (l *lowerer) literalKey(t check.Type, ask *check.Package, runner bool) pkgKey {
	k := l.typeKey(t) + " @" + ask.Path
	if runner {
		k += " runner"
	}
	return pkgKey{"ir literal", k}
}

// literalBase is the preferred Go name of t's text function: ergoLiteralT,
// or ergoTextT for the runner's text.
func literalBase(t check.Type, runner bool) string {
	prefix := "ergoLiteral"
	if runner {
		prefix = "ergoText"
	}
	switch u := t.(type) {
	case *check.Named:
		return prefix + u.Obj.Name
	case *check.Basic:
		return prefix + "Basic"
	case *check.Slice:
		return prefix + "Slice"
	case *check.Array:
		return prefix + "Array"
	case *check.Map:
		return prefix + "Map"
	case *check.Tuple:
		return prefix + "Tuple"
	}
	return prefix + "Row"
}

// runnerConst reports a type whose runner text is a constant, not its
// value's literal (lower/literal.go litFunc, the reference): an operation
// type's value is the call of its builder, and a value built by its
// generator's constructor is that call (litByConstructor).
func (l *lowerer) runnerConst(t check.Type) bool {
	n, ok := t.(*check.Named)
	return ok && (isOps(n) || litByConstructor(n))
}

// runnerConstText is the constant text of runnerConst's t.
func (l *lowerer) runnerConstText(t check.Type, site syntax.Node) string {
	n := t.(*check.Named)
	if isOps(n) {
		return l.builtText(n, l.opBuilder(n, site)) // builders.go
	}
	text := l.ergoType(t)
	if i := strings.LastIndex(text, "."); i >= 0 {
		text = text[:i+1]
	} else {
		text = ""
	}
	args := "()"
	if len(genConstructor(n).Sig.Params) > 0 {
		args = "(…)"
	}
	return text + genConstructor(n).Name + args
}

// literalMarker is the text of a value of t that is not data, a constant:
// `<func>` for a function, `<T>` for an operation-type value, a go.Ref, a
// borrow or a machine. ok is false for data. eval's literalMarker is its
// reference.
func literalMarker(t check.Type, ask *check.Package) (string, bool) {
	switch u := t.(type) {
	case *check.Signature:
		return "<func>", true
	case *check.Pointer, *check.MachineType:
		return "<" + literalTypeText(t, ask) + ">", true
	case *check.Named:
		switch u.Underlying().(type) {
		case *check.Signature:
			return "<func>", true
		case *check.Interface, *check.Pointer, *check.MachineType:
			return "<" + literalTypeText(t, ask) + ">", true
		}
	}
	return "", false
}

// literalTypeText is t as the package ask writes it (eval's typeText): a
// type of ask or of the prelude by its name, any other as pkg.Name, the
// declaring package's name; a trailing empty row argument is left out.
func literalTypeText(t check.Type, ask *check.Package) string {
	return writeTypeText(t, ask, nil)
}

// literalTypePieces is t's text split at each type parameter it names, in
// order: len(segs) == len(params)+1. A type parameter's text is its
// witness's Name, as the package that bound it writes it (DTF2).
func literalTypePieces(t check.Type, ask *check.Package) (segs []string, params []*check.TypeParam) {
	s := writeTypeText(t, ask, &params)
	return strings.Split(s, "\x00"), params
}

// writeTypeText is literalTypeText; with ps set, a type parameter is
// written as a NUL byte and appended to *ps.
func writeTypeText(t check.Type, ask *check.Package, ps *[]*check.TypeParam) string {
	join := func(ts []check.Type, sep string) string {
		parts := make([]string, len(ts))
		for i, e := range ts {
			parts[i] = writeTypeText(e, ask, ps)
		}
		return strings.Join(parts, sep)
	}
	switch u := t.(type) {
	case *check.TypeParam:
		if ps != nil {
			*ps = append(*ps, u)
			return "\x00"
		}
	case *check.Named:
		n := u.Obj.Name
		if p := u.Obj.Pkg; p != nil && p != ask && p.Path != std.PreludePath {
			n = p.Name + "." + n
		}
		args := u.TArgs
		for len(args) > 0 {
			ra, ok := args[len(args)-1].(*check.RowArg)
			if !ok || len(ra.Row.Elems()) > 0 {
				break
			}
			args = args[:len(args)-1]
		}
		if len(args) > 0 {
			n += "[" + join(args, ", ") + "]"
		}
		return n
	case *check.RowArg:
		return join(u.Row.Elems(), " | ")
	case *check.Slice:
		return "[]" + writeTypeText(u.Elem, ask, ps)
	case *check.Array:
		return "[" + strconv.FormatInt(u.Len, 10) + "]" + writeTypeText(u.Elem, ask, ps)
	case *check.Map:
		return "Map[" + writeTypeText(u.Key, ask, ps) + ", " + writeTypeText(u.Elem, ask, ps) + "]"
	case *check.Tuple:
		return "(" + join(u.Types, ", ") + ")"
	case *check.Pointer:
		return "*" + writeTypeText(u.Elem, ask, ps)
	case *check.Union:
		return join(u.Variants, " | ")
	}
	return t.String()
}

// literalOwn reports a type whose text is a function of its own (data
// that is not a basic type), in the runner's text when runner is set.
func (l *lowerer) literalOwn(t check.Type, runner bool) bool {
	if runner && l.runnerConst(t) {
		return false
	}
	if _, marker := literalMarker(t, nil); marker {
		return false
	}
	switch t.(type) {
	case *check.Basic, *check.TypeParam:
		// A leaf, or the witness's Text (DTF2).
		return false
	}
	return true
}

// literalParts calls visit on each type t's text reaches directly.
func (l *lowerer) literalParts(t check.Type, runner bool, visit func(check.Type)) {
	if runner && l.runnerConst(t) {
		return
	}
	if _, marker := literalMarker(t, nil); marker {
		return
	}
	switch u := t.(type) {
	case *check.Slice:
		visit(u.Elem)
	case *check.Array:
		visit(u.Elem)
	case *check.Map:
		visit(u.Key)
		visit(u.Elem)
	case *check.Tuple:
		for _, e := range u.Types {
			visit(e)
		}
	case *check.Union:
		for _, v := range u.Variants {
			visit(v)
		}
	case *check.Named:
		switch under := u.Underlying().(type) {
		case *check.Struct:
			for _, f := range under.Fields {
				visit(f.Type)
			}
		case *check.Union:
			for _, v := range under.Variants {
				visit(v)
			}
		default:
			visit(under)
		}
	}
}

// literalTypes calls visit on t and each type its text reaches that has a
// function of its own, each once (by key).
func (l *lowerer) literalTypes(t check.Type, runner bool, seen map[string]bool, visit func(check.Type)) {
	if !l.literalOwn(t, runner) {
		l.literalParts(t, runner, func(e check.Type) { l.literalTypes(e, runner, seen, visit) })
		return
	}
	k := l.typeKey(t)
	if seen[k] {
		return
	}
	seen[k] = true
	visit(t)
	l.literalParts(t, runner, func(e check.Type) { l.literalTypes(e, runner, seen, visit) })
}

// literalRoots calls visit on the type of each value a declaration of p
// prints as a literal: literal's argument, an interpolated composite.
func literalRoots(info *check.Info, d syntax.Node, visit func(syntax.Node, check.Type)) {
	syntax.Inspect(d, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.CallExpr:
			if c := info.Calls[n]; c != nil && c.Kind == check.CallLiteral && c.Type != nil {
				visit(n, c.Type)
			}
		case *syntax.InterpolatedString:
			for _, e := range n.Exprs {
				if t := info.Types[e]; t != nil && literalInterpolated(t) {
					visit(e, t)
				}
			}
		}
		return true
	})
}

// literalInterpolated reports an interpolated value of type t whose text
// is its literal: any type not defined over a basic type (check textForm).
func literalInterpolated(t check.Type) bool {
	_, basic := underlying(t).(*check.Basic)
	return !basic
}

// reserveLiterals names, in the naming pass, the text function of each
// type a sourced package's bodies print, and each type that text reaches.
// Reserving one the lowering does not emit only renames a local.
func (l *lowerer) reserveLiterals(add func(key pkgKey, base, sort string)) {
	for _, p := range l.sourcedPkgs() {
		seen := map[string]bool{}
		l.eachDecl(p, func(d syntax.Decl) {
			literalRoots(p.Info, d, func(_ syntax.Node, t check.Type) {
				l.literalTypes(t, false, seen, func(t check.Type) {
					key := l.literalKey(t, p, false)
					add(key, literalBase(t, false), "literal "+key.obj.(string))
				})
			})
		})
		// Each printable witness a call of p passes: its argument's own
		// function, a leaf's and a marker's too (printableWitness), and
		// the generic function of a composite that names the caller's
		// type parameters (openPrintableWitness, DTF2b). A type parameter
		// passes the caller's witness.
		for _, inst := range p.Info.Instances {
			if inst == nil || inst.Func == nil {
				continue
			}
			for i, tp := range inst.Func.Sig.TParams {
				if !isPrintableParam(tp) || i >= len(inst.TypeArgs) {
					continue
				}
				if _, own := inst.TypeArgs[i].(*check.TypeParam); own {
					continue
				}
				arg := inst.TypeArgs[i]
				key := l.literalKey(arg, p, false)
				add(key, literalBase(arg, false), "literal "+key.obj.(string))
				l.literalTypes(arg, false, seen, func(t check.Type) {
					key := l.literalKey(t, p, false)
					add(key, literalBase(t, false), "literal "+key.obj.(string))
				})
			}
		}
	}
}

// printableWitnessType is the Go type of a printable witness for the Go
// type self: its text function, and its type as the binding package
// writes it, which a composite that holds it prints (Step[Meter]).
func printableWitnessType(self string) string {
	return "struct{ Text func([]byte, " + self + ") []byte; Name string; Less func(" + self + ", " + self + ") bool }"
}

// sortsByValue reports a Map key type whose keys sort by value, with <:
// a basic type other than bool and complex (eval's order); any other key
// sorts by its text.
func sortsByValue(t check.Type) bool {
	bt, ok := t.(*check.Basic)
	return ok && bt.Kind != check.Bool && bt.Kind != check.Complex64 && bt.Kind != check.Complex128
}

// printableWitness is the witness a call passes for tp, a parameter under
// printable, bound to arg (DTF2): the caller's own when arg is its type
// parameter, else arg's text function asked by the calling package, and
// arg's name as that package writes it. Only the IR builds the function.
func (fc *funcCtx) printableWitness(tp *check.TypeParam, arg check.Type, site syntax.Node) (out string) {
	l := fc.l
	if own, ok := arg.(*check.TypeParam); ok {
		if w, has := fc.witness[own]; has && isPrintableParam(own) {
			return w
		}
		ice(site, "the type parameter %s passes a printable witness it has none of", own.Name)
	}
	if len(freeTypeParams(arg)) > 0 {
		refuse(site, "the text of %s, built from a type parameter, is not passed as a printable witness yet (#49)", l.ergoType(arg))
	}
	if l.ir == nil {
		refuse(site, "printable lowers on the IR path only; this build has no IR path (FLIP, #49)")
	}
	var ask *check.Package
	for _, p := range l.sourcedPkgs() {
		if p.Info == l.info {
			ask = p
		}
	}
	if ask == nil {
		refuse(site, "a printable witness in a package with no source (#49)")
	}
	defer func() {
		if r := recover(); r != nil {
			no, ok := r.(irUnsupported)
			if !ok {
				panic(r)
			}
			refuse(site, "the text of %s does not lower on the IR path: %s (#49)", l.ergoType(arg), no.reason)
		}
	}()
	b := &irBuilder{fc: newFuncCtx(l, newNamer(l.names), false), l: l, st: l.ir, locals: map[*check.Var]int{}, env: -1}
	name := b.literalFunc(arg, ask, false, site)
	less := ""
	if sortsByValue(arg) {
		// A Map keyed by tp sorts its keys by value (mapText, DTF2b).
		g := fc.goType(arg)
		less = ", Less: func(a, b " + g + ") bool { return a < b }"
	}
	return fc.witnessType(tp, arg) + "{Text: " + name + ", Name: " + strconv.Quote(literalTypeText(arg, ask)) + less + "}"
}

// literalFallback refuses f, whose body keeps its source body, when the
// body prints a value as a literal: literal lowers on the IR path only.
// The refusal names the reason the IR builder (st) gave up, or that the
// lowering has no IR path (st nil).
func (l *lowerer) literalFallback(info *check.Info, body syntax.Node, name string, st *irState) {
	why := ""
	if st != nil {
		if st.census != nil {
			return // a census builds nothing
		}
		why = st.lastFallback
	}
	var at syntax.Node
	literalRoots(info, body, func(n syntax.Node, _ check.Type) {
		if at == nil {
			at = n
		}
	})
	if at == nil {
		return
	}
	if why == "" {
		why = "this build has no IR path"
	}
	refuse(at, "literal lowers on the IR path only; %s keeps its source body because %s (FLIP, #49)", name, why)
}

// The runner's text (DTF4). A failed assert's operands, a refuted
// property's arguments and a law's counterexample print each value as the
// Ergo literal a reader pastes to replay the case (lower/literal.go, the
// text emitter's own, is the reference). On the IR path they call the text
// functions above in the runner's mode, which differs from literal(v) in
// two ways only: a value built by its generator's constructor, and an
// operation value, print as the call that builds them (the replay text),
// and type names are the lowered package's (ergoType). An array prints, as
// literal's does (types.md, Arrays 7).

// reserveRunnerText names, in the naming pass of a test build on the IR
// path, the runner text functions of t and of each type its text reaches.
func (l *lowerer) reserveRunnerText(t check.Type) {
	if l.ir == nil || l.runnerConst(t) || len(freeTypeParams(t)) > 0 {
		return
	}
	if _, basic := t.(*check.Basic); basic {
		l.pkgName(l.literalKey(t, l.pkg, true), literalBase(t, true))
		return
	}
	l.literalTypes(t, true, map[string]bool{}, func(t check.Type) {
		l.pkgName(l.literalKey(t, l.pkg, true), literalBase(t, true))
	})
}

// holdsComplex reports a complex value in t's text, which the IR text
// functions do not print (Ergo has no complex literal).
func (l *lowerer) holdsComplex(t check.Type, seen map[string]bool) bool {
	if b, ok := t.(*check.Basic); ok {
		return b.Kind == check.Complex64 || b.Kind == check.Complex128
	}
	k := l.typeKey(t)
	if seen[k] {
		return false
	}
	seen[k] = true
	found := false
	l.literalParts(t, true, func(e check.Type) { found = found || l.holdsComplex(e, seen) })
	return found
}

// runnerText is the Go expression of the runner's text of val, of type t.
// On the IR path it is the call of t's runner text function,
// string(ergoTextT(nil, val)); a type that function cannot print (a
// complex value, which has no IR leaf; a type parameter) and a build with
// no IR path keep the text emitter's literal (litExpr).
func (l *lowerer) runnerText(t check.Type, val string, site syntax.Node) (out string) {
	if l.ir == nil || len(freeTypeParams(t)) > 0 || l.holdsComplex(t, map[string]bool{}) {
		return l.litExpr(t, val, site)
	}
	if l.runnerConst(t) {
		return strconv.Quote(l.runnerConstText(t, site))
	}
	if _, named := l.pkgNames[l.literalKey(t, l.pkg, true)]; !named && l.prenamed {
		// The naming pass reached no text function for t (a site
		// reserveRunnerText does not walk, as a law of another package's
		// assert): the emitter's literal, which the same pass named.
		return l.litExpr(t, val, site)
	}
	defer func() {
		if r := recover(); r != nil {
			if _, no := r.(irUnsupported); !no {
				panic(r)
			}
			out = l.litExpr(t, val, site)
		}
	}()
	b := &irBuilder{fc: newFuncCtx(l, newNamer(l.names), false), l: l, st: l.ir, locals: map[*check.Var]int{}, env: -1}
	name := b.literalFunc(t, l.pkg, true, site)
	return "string(" + name + "(nil, " + val + "))"
}

// literalAsk is the package whose body is being built: the asking
// package of the text it prints.
func (b *irBuilder) literalAsk() *check.Package {
	for _, p := range b.l.sourcedPkgs() {
		if p.Info == b.l.info {
			return p
		}
	}
	irNo("literal in a package with no source")
	return nil
}

// literalCall is literal(v): string(f(buf[:0], v)), buf a local array.
func (b *irBuilder) literalCall(x *syntax.CallExpr, c *check.Call, p irPos) ([]*irStmt, *irExpr) {
	if len(x.Args) != 1 || c.Type == nil {
		irNo("literal form")
	}
	pre, args := b.operands(x.Args) // ir_fail.go
	return pre, b.literalOf(c.Type, args[0], x, p)
}

// literalOf is the text of v, a value of type t, as a string. On the floor
// (literalFloor, DTF3) a constant's text is folded at build (foldLiteral),
// a union whose variants have no fields is a constant per variant
// (literalTable), and the buffer is a stack array as long as the type's
// text can be (literalBuffer), so a bounded text never grows.
func (b *irBuilder) literalOf(t check.Type, v *irExpr, site syntax.Node, p irPos) *irExpr {
	ask := b.literalAsk()
	if m, ok := literalMarker(t, ask); ok {
		return &irExpr{K: "const", Pos: p, T: "string", V: irString(m)}
	}
	if literalFloor() {
		if s, ok := foldLiteral(t, v); ok {
			return &irExpr{K: "const", Pos: p, T: "string", V: irString(s)}
		}
		if e := b.literalTable(t, v, ask, site, p); e != nil {
			return e
		}
	}
	h := &literalBody{b: b, ask: ask, site: site, p: p}
	if _, isParam := t.(*check.TypeParam); !isParam && !b.l.literalOwn(t, false) {
		// A basic value: its leaf, into a buffer of its own.
		var buf int
		if literalFloor() {
			buf = b.literalBuffer(t, ask, p)
		} else {
			buf = b.temp("lb", "[]byte", p)
			b.runFirst([]*irStmt{{K: "var", Pos: p, Local: buf}})
		}
		b.runFirst(h.leaf(t, v, buf))
		return &irExpr{K: "conv", Pos: p, T: "string", X: &irExpr{K: "local", Pos: p, I: buf}}
	}
	if literalFloor() {
		buf := b.literalBuffer(t, ask, p)
		return &irExpr{K: "conv", Pos: p, T: "string", X: h.textCall(h.local(buf), t, v)}
	}
	arr := b.temp("lbuf", "[64]byte", p)
	b.runFirst([]*irStmt{{K: "var", Pos: p, Local: arr}})
	zero := &irExpr{K: "const", Pos: p, T: "int", V: "0"}
	buf := &irExpr{K: "slice", Pos: p, X: &irExpr{K: "local", Pos: p, I: arr}, Args: []*irExpr{nil, zero}}
	return &irExpr{K: "conv", Pos: p, T: "string", X: h.textCall(buf, t, v)}
}

// arrayLit is the array literal x, of type t: the IR has no array "lit"
// (the decoder's lit takes a record, a slice and a Map), so it is a zero
// local whose elements are stored in order, which Go's [N]T{a, b} is (an
// element not given stays zero). A literal's text writes one (DTF1).
func (b *irBuilder) arrayLit(x *syntax.CompositeLit, t *check.Array, p irPos) *irExpr {
	for _, e := range x.Elts {
		if _, kv := e.(*syntax.KeyValueExpr); kv {
			irNo("keyed array literal")
		}
	}
	if int64(len(x.Elts)) > t.Len {
		irNo("array literal longer than its type")
	}
	elems := b.inOrder(x.Elts) // ir_order.go
	a := b.temp("arr", b.goType(t, x), p)
	pre := []*irStmt{{K: "var", Pos: p, Local: a}}
	for i, e := range elems {
		at := &irExpr{K: "index", Pos: p, X: &irExpr{K: "local", Pos: p, I: a}, Y: &irExpr{K: "const", Pos: p, T: "int", V: strconv.Itoa(i)}}
		pre = append(pre, &irStmt{K: "store", Pos: p, X: at, Y: e})
	}
	b.runFirst(pre)
	return &irExpr{K: "local", Pos: p, I: a}
}

// literalPending are the text functions one literalFunc call builds: they
// are written together once the outermost succeeds, so a function that a
// failed build began is never called.
type literalPending struct {
	keys    []pkgKey
	funcs   []irFunc
	headers []string
}

// literalFunc is the name of t's text function asked by ask, built once
// with the functions its text reaches; runner selects the runner's text.
func (b *irBuilder) literalFunc(t check.Type, ask *check.Package, runner bool, site syntax.Node) string {
	st, l := b.st, b.l
	key := l.literalKey(t, ask, runner)
	name := l.pkgName(key, literalBase(t, runner))
	if st.literals == nil {
		st.literals = map[pkgKey]bool{}
	}
	if st.literals[key] {
		return name
	}
	outer := st.literalPending == nil
	if outer {
		st.literalPending = &literalPending{}
		defer func() {
			pend := st.literalPending
			st.literalPending = nil
			if r := recover(); r != nil {
				for _, k := range pend.keys {
					delete(st.literals, k)
				}
				panic(r)
			}
			if st.census != nil {
				return
			}
			for i, f := range pend.funcs {
				l.gen.WriteString(pend.headers[i])
				st.out.Funcs = append(st.out.Funcs, f)
				st.report.IR = append(st.report.IR, f.Name)
			}
		}()
	}
	st.literals[key] = true
	ok := false
	defer func() {
		if !ok {
			delete(st.literals, key)
		}
	}()
	scope := newNamer(l.names)
	fc := newFuncCtx(l, scope, false)
	fc.site = site
	// A type that names type parameters (DTF2) has a generic function, a
	// Go type parameter and a printable witness for each.
	ps := freeTypeParams(t)
	var tparams []string
	for _, tp := range ps {
		n := scope.alloc(tp.Name)
		fc.params[tp] = n
		// A comparable parameter may key a Map (DTF2b): Go's map type
		// needs it; the text needs no other operation.
		cons := " any"
		if it := constraintOf(tp); it != nil && it.Set >= check.SetComparable {
			cons = " comparable"
		}
		tparams = append(tparams, n+cons)
	}
	bn, vn := scope.alloc("b"), scope.alloc("v")
	h := &irBuilder{fc: fc, l: l, st: st, locals: map[*check.Var]int{}, env: -1}
	h.names = newNamer(scope)
	h.next = 2 // b, v
	var wparams []string
	for _, tp := range ps {
		if h.wits == nil {
			h.wits = map[*check.TypeParam]int{}
		}
		h.wits[tp] = h.next
		h.next++
		wparams = append(wparams, ", "+scope.alloc("w")+" "+printableWitnessType(fc.goType(tp)))
	}
	p := b.pos(site, site.Pos())
	h.at = &p
	h.fn = &irFunc{Name: name, Pos: p, End: p}
	lb := &literalBody{b: h, ask: ask, runner: runner, site: site, p: p}
	body := lb.value(t, &irExpr{K: "local", Pos: p, I: 1}, 0)
	body = append(body, &irStmt{K: "ret", Pos: p, X: &irExpr{K: "local", Pos: p, I: 0}})
	h.fn.Body = irScopesIncrease(irUseLocals(body)) // ir_end.go
	generic := ""
	if len(tparams) > 0 {
		generic = "[" + strings.Join(tparams, ", ") + "]"
	}
	// A generic one takes the placeholder body types2 needs
	// (ir_placeholder.go).
	header := "func " + name + generic + "(" + bn + " []byte, " + vn + " " + fc.goType(t) + strings.Join(wparams, "") + ") []byte" + irHeadEnd(len(tparams) > 0) + "\n\n"
	st.literalPending.keys = append(st.literalPending.keys, key)
	st.literalPending.funcs = append(st.literalPending.funcs, *h.fn)
	st.literalPending.headers = append(st.literalPending.headers, header)
	ok = true
	return name
}

// literalBody builds the statements of a text function, which append to
// the local buf.
type literalBody struct {
	b   *irBuilder
	ask *check.Package
	// runner writes the runner's text (DTF4): an operation value and a
	// value its constructor builds are the calls that build them, and
	// types are written as the lowered package writes them (ergoType).
	runner bool
	site   syntax.Node
	p      irPos
}

// constText is the constant text of a value of t, if it has one: the
// runner's constant (runnerConst), else a marker.
func (h *literalBody) constText(t check.Type) (string, bool) {
	if h.runner && h.b.l.runnerConst(t) {
		return h.b.l.runnerConstText(t, h.site), true
	}
	return literalMarker(t, h.ask)
}

// typeText is t as the text writes it, when it names no type parameter.
func (h *literalBody) typeText(t check.Type) string {
	if h.runner {
		return h.b.l.ergoType(t) // literal.go
	}
	return literalTypeText(t, h.ask)
}

// typeTextIn appends before, t's text and after to buf: a type parameter's
// part is its witness's Name (DTF2), or in a monomorphic copy the name
// of the type it is bound to, as its binding package writes it (DTF2b).
func (h *literalBody) typeTextIn(buf int, before string, t check.Type, after string) []*irStmt {
	if h.runner {
		return []*irStmt{h.text(buf, before+h.typeText(t)+after)}
	}
	segs, ps := literalTypePieces(t, h.ask)
	segs[0] = before + segs[0]
	segs[len(segs)-1] += after
	var out []*irStmt
	for i, s := range segs {
		if i > 0 {
			if known, ask, ok := h.known(ps[i-1]); ok {
				s = literalTypeText(known, ask) + s
			} else {
				out = append(out, h.appendStr(buf, &irExpr{K: "field", Pos: h.p, Name: "Name", X: h.wit(ps[i-1])}))
			}
		}
		if s != "" {
			out = append(out, h.text(buf, s))
		}
	}
	return out
}

// wit is the printable witness of tp in the function being built.
func (h *literalBody) wit(tp *check.TypeParam) *irExpr {
	i, ok := h.b.wits[tp]
	if !ok || !isPrintableParam(tp) {
		irNo("literal of the type parameter %s with no printable witness here", tp.Name)
	}
	return h.local(i)
}

// textCall is the call that appends the text of v, of type t, to buf and
// returns it: t's own function, with a Go type argument and the printable
// witness of each type parameter t names (DTF2), or for a type parameter
// its witness's Text.
func (h *literalBody) textCall(buf *irExpr, t check.Type, v *irExpr) *irExpr {
	p := h.p
	if tp, ok := t.(*check.TypeParam); ok {
		if known, ask, ok := h.known(tp); ok {
			// A monomorphic copy: the concrete function, called directly.
			direct := *h
			direct.ask, direct.runner = ask, false
			return direct.textCall(buf, known, v)
		}
		fn := &irExpr{K: "field", Pos: p, Name: "Text", X: h.wit(tp)}
		return &irExpr{K: "vcall", Pos: p, X: fn, Args: []*irExpr{buf, v}}
	}
	name := h.b.literalFunc(t, h.ask, h.runner, h.site)
	call := &irExpr{K: "call", Pos: p, Name: name, Args: []*irExpr{buf, v}}
	if ps := freeTypeParams(t); len(ps) > 0 {
		targs := make([]string, len(ps))
		for i, tp := range ps {
			targs[i] = h.b.goType(tp, h.site)
			call.Args = append(call.Args, h.wit(tp))
		}
		call.T = strings.Join(targs, ", ")
	}
	return call
}

// known is the type and binding package of the printable parameter tp in
// a monomorphic copy (mono.go): its value prints by that type's text
// function, called directly, and its name is a constant (DTF2b). ok is
// false outside a copy, or when tp is bound to a type that names a type
// parameter.
func (h *literalBody) known(tp *check.TypeParam) (check.Type, *check.Package, bool) {
	ask := h.b.fc.asks[tp]
	t := h.b.fc.boundType(tp)
	if ask == nil || t == check.Type(tp) || len(freeTypeParams(t)) > 0 {
		return nil, nil, false
	}
	return t, ask, true
}

func (h *literalBody) local(i int) *irExpr { return &irExpr{K: "local", Pos: h.p, I: i} }

func (h *literalBody) num(n int, t string) *irExpr {
	return &irExpr{K: "const", Pos: h.p, T: t, V: strconv.Itoa(n)}
}

// text appends the constant s to buf.
func (h *literalBody) text(buf int, s string) *irStmt {
	p := h.p
	return &irStmt{K: "set", Pos: p, Local: buf, X: &irExpr{K: "builtin", Pos: p, Name: "append", Args: []*irExpr{h.local(buf), {K: "const", Pos: p, T: "string", V: irString(s)}}}}
}

// appendStr appends the string value s to buf.
func (h *literalBody) appendStr(buf int, s *irExpr) *irStmt {
	p := h.p
	return &irStmt{K: "set", Pos: p, Local: buf, X: &irExpr{K: "builtin", Pos: p, Name: "append", Args: []*irExpr{h.local(buf), s}}}
}

// strconv appends with strconv's Append function name.
func (h *literalBody) strconv(buf int, name string, args ...*irExpr) *irStmt {
	p := h.p
	sc := h.b.l.strconvPkg()
	h.b.keepImport("var _ = " + sc + ".Itoa")
	return &irStmt{K: "set", Pos: p, Local: buf, X: &irExpr{K: "pcall", Pos: p, T: "strconv", Name: name, Args: append([]*irExpr{h.local(buf)}, args...)}}
}

func (h *literalBody) bin(op string, x, y *irExpr) *irExpr {
	return &irExpr{K: "bin", Pos: h.p, Op: op, X: x, Y: y}
}

// spill binds e to a new local of Go type typ: its statements and the
// local's expression.
func (h *literalBody) spill(name, typ string, e *irExpr) ([]*irStmt, *irExpr) {
	i := h.b.temp(name, typ, h.p)
	return []*irStmt{{K: "def", Pos: h.p, Local: i, X: e}}, h.local(i)
}

// part appends the text of v, of type t, to the buffer local 0 of a text
// function: a call of t's own function, or a leaf or a marker inline.
func (h *literalBody) part(t check.Type, v *irExpr) []*irStmt {
	if m, ok := h.constText(t); ok {
		return []*irStmt{h.text(0, m)}
	}
	if _, isParam := t.(*check.TypeParam); !isParam && !h.b.l.literalOwn(t, h.runner) {
		return h.leaf(t, v, 0)
	}
	return []*irStmt{{K: "set", Pos: h.p, Local: 0, X: h.textCall(h.local(0), t, v)}}
}

// leaf appends the text of v, of the basic type t, to buf.
func (h *literalBody) leaf(t check.Type, v *irExpr, buf int) []*irStmt {
	bt, ok := t.(*check.Basic)
	if !ok {
		irNo("literal leaf of type %s", t)
	}
	p := h.p
	conv := func(goType string) *irExpr { return &irExpr{K: "conv", Pos: p, T: goType, X: v} }
	switch {
	case bt.Kind == check.Bool:
		return []*irStmt{h.strconv(buf, "AppendBool", conv("bool"))}
	case bt.Kind == check.String:
		return []*irStmt{h.strconv(buf, "AppendQuote", conv("string"))}
	case bt.Kind == check.Duration:
		return h.duration(buf, conv("int64"))
	case bt.Kind >= check.Int && bt.Kind <= check.Int64:
		return []*irStmt{h.strconv(buf, "AppendInt", conv("int64"), h.num(10, "int"))}
	case bt.Kind >= check.Uint && bt.Kind <= check.Uintptr:
		return []*irStmt{h.strconv(buf, "AppendUint", conv("uint64"), h.num(10, "int"))}
	case bt.Kind == check.Float32, bt.Kind == check.Float64:
		bits := 64
		if bt.Kind == check.Float32 {
			bits = 32
		}
		return h.float(buf, conv("float64"), bits)
	}
	irNo("literal of a %s", t) // complex: Ergo has no literal for it
	return nil
}

// float appends f's shortest text at bits, with ".0" when it holds none
// of ".eEnN" (eval's floatText).
func (h *literalBody) float(buf int, f *irExpr, bits int) []*irStmt {
	p := h.p
	out, n0 := h.spill("n0", "int", &irExpr{K: "len", Pos: p, X: h.local(buf)})
	out = append(out, h.strconv(buf, "AppendFloat", f, h.num('g', "uint8"), h.num(-1, "int"), h.num(bits, "int")))
	point := h.b.temp("point", "bool", p)
	k := h.b.temp("k", "int", p)
	out = append(out,
		&irStmt{K: "def", Pos: p, Local: point, X: &irExpr{K: "const", Pos: p, T: "bool", V: "false"}},
		&irStmt{K: "def", Pos: p, Local: k, X: n0})
	c := &irExpr{K: "index", Pos: p, X: h.local(buf), Y: h.local(k)}
	var is *irExpr
	for _, ch := range ".eEnN" {
		eq := h.bin("==", c, h.num(int(ch), "uint8"))
		if is == nil {
			is = eq
		} else {
			is = h.bin("||", is, eq)
		}
	}
	out = append(out, &irStmt{K: "while", Pos: p, End: p, X: h.bin("<", h.local(k), &irExpr{K: "len", Pos: p, X: h.local(buf)}), Body: []*irStmt{
		{K: "if", Pos: p, End: p, X: is, Then: []*irStmt{{K: "set", Pos: p, Local: point, X: &irExpr{K: "const", Pos: p, T: "bool", V: "true"}}}},
		{K: "set", Pos: p, Local: k, Op: "+", X: h.num(1, "int")},
	}})
	out = append(out, &irStmt{K: "if", Pos: p, End: p, X: &irExpr{K: "un", Pos: p, Op: "!", X: h.local(point)}, Then: []*irStmt{h.text(buf, ".0")}})
	return out
}

// duration appends d, a duration's int64, in its largest exact unit of h
// m s ms us ns; zero is 0ns, the least value its difference form (eval's
// argument).
func (h *literalBody) duration(buf int, d *irExpr) []*irStmt {
	p := h.p
	out, dv := h.spill("d", "int64", d)
	i64 := func(n int64) *irExpr { return &irExpr{K: "const", Pos: p, T: "int64", V: strconv.FormatInt(n, 10)} }
	ns := []*irStmt{h.strconv(buf, "AppendInt", dv, h.num(10, "int")), h.text(buf, "ns")}
	chain := ns
	for i := len(literalDurationUnits) - 1; i >= 0; i-- {
		u := literalDurationUnits[i]
		cond := h.bin("&&", h.bin("!=", dv, i64(0)), h.bin("==", h.bin("%", dv, i64(u.n)), i64(0)))
		chain = []*irStmt{{K: "if", Pos: p, End: p, ElsePos: p, ElseEnd: p, X: cond,
			Then: []*irStmt{h.strconv(buf, "AppendInt", h.bin("/", dv, i64(u.n)), h.num(10, "int")), h.text(buf, u.s)},
			Else: chain}}
	}
	least := &irStmt{K: "if", Pos: p, End: p, ElsePos: p, ElseEnd: p, X: h.bin("==", dv, &irExpr{K: "const", Pos: p, T: "int64", V: "-9223372036854775808"}),
		Then: []*irStmt{h.text(buf, "-9223372036854775807ns - 1ns")}, Else: chain}
	return append(out, least)
}

// value is the body of t's text function: the text of v, the parameter,
// appended to b, local 0.
func (h *literalBody) value(t check.Type, v *irExpr, depth int) []*irStmt {
	b, p := h.b, h.p
	if m, ok := h.constText(t); ok {
		// A marker's own function: a printable witness's (DTF2).
		return []*irStmt{h.text(0, m)}
	}
	switch u := t.(type) {
	case *check.Basic:
		// A basic type's own function: the runner's text of a basic
		// operand (runnerText), or a printable witness's (DTF2).
		return h.leaf(t, v, 0)
	case *check.Slice:
		return h.list(t, u.Elem, v)
	case *check.Array:
		return h.list(t, u.Elem, v)
	case *check.Tuple:
		out := []*irStmt{h.text(0, "(")}
		for i, e := range u.Types {
			if i > 0 {
				out = append(out, h.text(0, ", "))
			}
			out = append(out, h.part(e, &irExpr{K: "field", Pos: p, Name: tupleField(i), X: v})...)
		}
		return append(out, h.text(0, ")"))
	case *check.Map:
		return h.mapText(t, u, v)
	case *check.Union:
		return h.union(t, u.Variants, v)
	case *check.Named:
		switch under := u.Underlying().(type) {
		case *check.Struct:
			if len(under.Fields) == 0 {
				return h.typeTextIn(0, "", t, "")
			}
			td := b.l.typeDecl(u.Obj, h.site)
			out := []*irStmt{}
			for i, f := range under.Fields {
				field, ok := td.fieldName[f.Name]
				if !ok {
					irNo("literal of a record field with no Go name")
				}
				if i == 0 {
					out = append(out, h.typeTextIn(0, "", t, "{"+f.Name+": ")...)
				} else {
					out = append(out, h.text(0, ", "+f.Name+": "))
				}
				out = append(out, h.part(f.Type, &irExpr{K: "field", Pos: p, Name: field, X: v})...)
			}
			return append(out, h.text(0, "}"))
		case *check.Union:
			return h.union(t, under.Variants, v)
		default:
			// A defined type: a conversion of its value.
			out := h.typeTextIn(0, "", t, "(")
			gt := b.goType(under, h.site)
			out = append(out, h.part(under, &irExpr{K: "conv", Pos: p, T: gt, X: v})...)
			return append(out, h.text(0, ")"))
		}
	}
	irNo("literal of a %s", t)
	return nil
}

// list appends `T{a, b}`, the elements of the slice or array v of type t.
func (h *literalBody) list(t check.Type, elem check.Type, v *irExpr) []*irStmt {
	b, p := h.b, h.p
	i := b.temp("i", "int", p)
	e := b.temp("e", b.goType(elem, h.site), p)
	ki, ve := i, e
	body := []*irStmt{{K: "if", Pos: p, End: p, X: h.bin(">", h.local(i), h.num(0, "int")), Then: []*irStmt{h.text(0, ", ")}}}
	body = append(body, h.part(elem, h.local(e))...)
	return append(h.typeTextIn(0, "", t, "{"),
		&irStmt{K: "range", Pos: p, End: p, X: v, Key: &ki, Val: &ve, Body: body},
		h.text(0, "}"))
}

// union appends the text of v's variant: a match on v, a flat union's
// tag or a sealed interface's type, each case the variant's text.
func (h *literalBody) union(t check.Type, variants []check.Type, v *irExpr) []*irStmt {
	return h.unionArms(t, variants, v, true, func(vt check.Type, x *irExpr) []*irStmt { return h.part(vt, x) })
}

// unionArms is the match on v, of the union type t, whose case for each
// variant runs arm on the variant's value; with bind false the arms read
// no value, and arm gets nil.
func (h *literalBody) unionArms(t check.Type, variants []check.Type, v *irExpr, bind bool, arm func(vt check.Type, x *irExpr) []*irStmt) []*irStmt {
	b, p := h.b, h.p
	if v.K != "local" {
		irNo("literal of a union that is not a local")
	}
	subj := v.I
	fu := b.flatOf(t)
	sw := &irStmt{K: "tswitch", Pos: p, End: p}
	layout := layoutIface
	switch {
	case fu != nil:
		sw.K, sw.X, layout = "switch", b.flatTag(fu, subj, p, h.site), layoutFlat
	case b.fc.isInterface(t):
		sw.X = v
	default:
		irNo("literal of a union in a runtime layout")
	}
	var arms []irArm
	for _, vt := range variants {
		c := &irCase{Pos: p}
		var tags irArm
		var val *irExpr
		if fu != nil {
			k := fu.tagOf(vt)
			if k < 0 {
				irNo("literal of a variant the flat union has no tag for")
			}
			tags.Tags = []int{k}
			c.Vals = []*irExpr{{K: "const", Pos: p, T: "uint8", V: strconv.Itoa(k)}}
			val = b.narrow(fu, subj, k, p, h.site)
		} else {
			tags.Tags = []int{unionTag(t, vt)}
			c.Types = []string{b.goType(vt, h.site)}
			val = &irExpr{K: "assert", Pos: p, T: b.goType(vt, h.site), X: v}
		}
		if bind {
			x := b.temp("x", b.goType(vt, h.site), p)
			tags.Bind = &irStmt{K: "def", Pos: p, Local: x, X: val}
			c.Body = append([]*irStmt{tags.Bind}, arm(vt, h.local(x))...)
		} else {
			_ = val // the arm reads no value (literalTable)
			c.Body = arm(vt, nil)
		}
		sw.Cases = append(sw.Cases, c)
		arms = append(arms, tags)
	}
	return []*irStmt{b.matchForm(sw, layout, subj, arms)} // ir_forms.go
}

// mapText appends `Map[K, V]{k: v, …}`, its keys sorted: by value for a
// basic key other than bool and complex, else by their text, bytewise. A
// key of a type parameter sorts by its argument's rule: by the witness's
// Less when it has one, else by the text (DTF2b).
func (h *literalBody) mapText(t check.Type, u *check.Map, v *irExpr) []*irStmt {
	b, p := h.b, h.p
	kt := b.goType(u.Key, h.site)
	keys := b.temp("keys", "[]"+kt, p)
	k := b.temp("k", kt, p)
	kk := k
	out := append(h.typeTextIn(0, "", t, "{"), []*irStmt{
		{K: "var", Pos: p, Local: keys},
		{K: "range", Pos: p, End: p, X: v, Key: &kk, Body: []*irStmt{
			{K: "set", Pos: p, Local: keys, X: &irExpr{K: "append", Pos: p, Args: []*irExpr{h.local(keys), h.local(k)}}},
		}},
	}...)
	byValue := sortsByValue(u.Key)
	texts := -1
	if !byValue {
		// Each key's text, once, sorted with its key. On the floor
		// (DTF3) every key's text is written into one buffer, emptied
		// per key, so a key costs its string only.
		texts = b.temp("texts", "[]string", p)
		j := b.temp("j", "int", p)
		kv := b.temp("kv", kt, p)
		jj, kvv := j, kv
		kb := b.temp("kb", "[]byte", p)
		keyText := []*irStmt{{K: "var", Pos: p, Local: kb}}
		if literalFloor() {
			out = append(out, keyText...)
			keyText = []*irStmt{{K: "set", Pos: p, Local: kb, X: &irExpr{K: "slice", Pos: p, X: h.local(kb), Args: []*irExpr{nil, h.num(0, "int")}}}}
		}
		lk := &literalBody{b: b, ask: h.ask, runner: h.runner, site: h.site, p: p}
		keyText = append(keyText, lk.into(kb, u.Key, h.local(kv))...)
		keyText = append(keyText, &irStmt{K: "set", Pos: p, Local: texts, X: &irExpr{K: "append", Pos: p, Args: []*irExpr{h.local(texts), {K: "conv", Pos: p, T: "string", X: h.local(kb)}}}})
		out = append(out, &irStmt{K: "var", Pos: p, Local: texts},
			&irStmt{K: "range", Pos: p, End: p, X: h.local(keys), Key: &jj, Val: &kvv, Body: keyText})
	}
	var wit *irExpr
	if tp, ok := u.Key.(*check.TypeParam); ok {
		wit = h.wit(tp)
	}
	out = append(out, h.sort(keys, texts, kt, wit)...)
	i := b.temp("i", "int", p)
	key := b.temp("key", kt, p)
	ii, kyy := i, key
	body := []*irStmt{{K: "if", Pos: p, End: p, X: h.bin(">", h.local(i), h.num(0, "int")), Then: []*irStmt{h.text(0, ", ")}}}
	if texts >= 0 {
		body = append(body, h.appendStr(0, &irExpr{K: "index", Pos: p, X: h.local(texts), Y: h.local(i)}))
	} else {
		body = append(body, h.part(u.Key, h.local(key))...)
	}
	body = append(body, h.text(0, ": "))
	val := b.temp("val", b.goType(u.Elem, h.site), p)
	body = append(body, &irStmt{K: "def", Pos: p, Local: val, X: &irExpr{K: "index", Pos: p, X: v, Y: h.local(key)}})
	body = append(body, h.part(u.Elem, h.local(val))...)
	out = append(out, &irStmt{K: "range", Pos: p, End: p, X: h.local(keys), Key: &ii, Val: &kyy, Body: body})
	return append(out, h.text(0, "}"))
}

// into appends the text of v, of type t, to the buffer local buf.
func (h *literalBody) into(buf int, t check.Type, v *irExpr) []*irStmt {
	if m, ok := h.constText(t); ok {
		return []*irStmt{h.text(buf, m)}
	}
	if _, isParam := t.(*check.TypeParam); !isParam && !h.b.l.literalOwn(t, h.runner) {
		return h.leaf(t, v, buf)
	}
	return []*irStmt{{K: "set", Pos: h.p, Local: buf, X: h.textCall(h.local(buf), t, v)}}
}

// sort sorts keys by insertion: by value, or with texts >= 0 by the texts
// beside them, swapped together. With wit, the printable witness of the
// keys' type parameter, its Less decides when it has one (DTF2b).
func (h *literalBody) sort(keys, texts int, kt string, wit *irExpr) []*irStmt {
	b, p := h.b, h.p
	i := b.temp("si", "int", p)
	j := b.temp("sj", "int", p)
	at := func(s, k int) *irExpr { return &irExpr{K: "index", Pos: p, X: h.local(s), Y: h.local(k)} }
	prev := func(s int) *irExpr {
		return &irExpr{K: "index", Pos: p, X: h.local(s), Y: h.bin("-", h.local(j), h.num(1, "int"))}
	}
	less := h.bin("<", at(keys, j), prev(keys))
	if texts >= 0 {
		less = h.bin("<", at(texts, j), prev(texts))
	}
	if wit != nil {
		fn := &irExpr{K: "field", Pos: p, Name: "Less", X: wit}
		none := &irExpr{K: "nil", Pos: p, T: "func(" + kt + ", " + kt + ") bool"}
		byLess := h.bin("&&", h.bin("!=", fn, none), &irExpr{K: "vcall", Pos: p, X: fn, Args: []*irExpr{at(keys, j), prev(keys)}})
		less = h.bin("||", byLess, h.bin("&&", h.bin("==", fn, none), less))
	}
	swap := func(s int, typ string) []*irStmt {
		tmp := b.temp("t", typ, p)
		return []*irStmt{
			{K: "def", Pos: p, Local: tmp, X: at(s, j)},
			{K: "store", Pos: p, X: at(s, j), Y: prev(s)},
			{K: "store", Pos: p, X: prev(s), Y: h.local(tmp)},
		}
	}
	inner := swap(keys, kt)
	if texts >= 0 {
		inner = append(inner, swap(texts, "string")...)
	}
	inner = append(inner, &irStmt{K: "set", Pos: p, Local: j, Op: "-", X: h.num(1, "int")})
	return []*irStmt{
		{K: "def", Pos: p, Local: i, X: h.num(1, "int")},
		{K: "while", Pos: p, End: p, X: h.bin("<", h.local(i), &irExpr{K: "len", Pos: p, X: h.local(keys)}), Body: []*irStmt{
			{K: "def", Pos: p, Local: j, X: h.local(i)},
			{K: "while", Pos: p, End: p, X: h.bin("&&", h.bin(">", h.local(j), h.num(0, "int")), less), Body: inner},
			{K: "set", Pos: p, Local: i, Op: "+", X: h.num(1, "int")},
		}},
	}
}

// literalLowering selects the lowering of the text functions' callers:
// "" is DTF3's floor, "simple" DTF1's lowering, kept as the reference
// (owner, 2026-11-08: the old lowering stays selectable; a seeded property
// proves the texts equal). Tests set it at link time (-ldflags -X), as
// unionLowering is.
var literalLowering string

// literalFloor reports DTF3's floor.
func literalFloor() bool { return literalLowering != "simple" }

// foldLiteral is the text of literal(v), v a constant of the unnamed basic
// type t, at build (DTF3): the leaf's text, which leaf writes at run time.
// ok is false for a value whose constant text it does not read.
func foldLiteral(t check.Type, v *irExpr) (string, bool) {
	bt, ok := t.(*check.Basic)
	if !ok || v == nil || v.K != "const" {
		return "", false
	}
	switch {
	case bt.Kind == check.Bool:
		return v.V, v.V == "true" || v.V == "false"
	case bt.Kind == check.String:
		return strconv.Quote(v.V), true
	case bt.Kind == check.Duration:
		n, err := strconv.ParseInt(v.V, 10, 64)
		return durationText(n), err == nil
	case bt.Kind >= check.Int && bt.Kind <= check.Int64:
		n, err := strconv.ParseInt(v.V, 10, 64)
		return strconv.FormatInt(n, 10), err == nil
	case bt.Kind >= check.Uint && bt.Kind <= check.Uintptr:
		n, err := strconv.ParseUint(v.V, 10, 64)
		return strconv.FormatUint(n, 10), err == nil
	case bt.Kind == check.Float32, bt.Kind == check.Float64:
		f, err := strconv.ParseFloat(v.V, 64)
		if err != nil {
			return "", false
		}
		bits := 64
		if bt.Kind == check.Float32 {
			bits = 32
			f = float64(float32(f))
		}
		s := strconv.FormatFloat(f, 'g', -1, bits)
		if !strings.ContainsAny(s, ".eEnN") {
			s += ".0"
		}
		return s, true
	}
	return "", false
}

// durationText is d's text as duration writes it at run time: its largest
// exact unit of h m s ms us, else ns.
func durationText(d int64) string {
	if d == math.MinInt64 {
		return "-9223372036854775807ns - 1ns"
	}
	for _, u := range literalDurationUnits {
		if d != 0 && d%u.n == 0 {
			return strconv.FormatInt(d/u.n, 10) + u.s
		}
	}
	return strconv.FormatInt(d, 10) + "ns"
}

// literalDurationUnits are a duration's units, largest first, but ns, in
// nanoseconds: duration writes them at run time, durationText at build.
var literalDurationUnits = []struct {
	s string
	n int64
}{{"h", 3600e9}, {"m", 60e9}, {"s", 1e9}, {"ms", 1e6}, {"us", 1e3}}

// unionVariants are the variants of a union type t, or nil.
func unionVariants(t check.Type) []check.Type {
	switch u := t.(type) {
	case *check.Union:
		return u.Variants
	case *check.Named:
		if un, ok := u.Underlying().(*check.Union); ok {
			return un.Variants
		}
	}
	return nil
}

// variantConst is the text of a variant with no fields, a constant; ok is
// false for a variant with fields or one that names a type parameter.
func (h *literalBody) variantConst(vt check.Type) (string, bool) {
	n, ok := vt.(*check.Named)
	if !ok || len(freeTypeParams(vt)) > 0 {
		return "", false
	}
	s, ok := n.Underlying().(*check.Struct)
	if !ok || len(s.Fields) > 0 {
		return "", false
	}
	return h.typeText(vt), true
}

// literalTable is literal(v) of a union whose variants have no fields
// (DTF3): a match that picks the variant's text, a constant, so nothing is
// written or allocated. Nil for any other type.
func (b *irBuilder) literalTable(t check.Type, v *irExpr, ask *check.Package, site syntax.Node, p irPos) *irExpr {
	variants := unionVariants(t)
	if len(variants) == 0 {
		return nil
	}
	h := &literalBody{b: b, ask: ask, site: site, p: p}
	for _, vt := range variants {
		if _, ok := h.variantConst(vt); !ok {
			return nil
		}
	}
	subj := v
	if v.K != "local" {
		i := b.temp("lu", b.goType(t, site), p)
		b.runFirst([]*irStmt{{K: "def", Pos: p, Local: i, X: v}})
		subj = h.local(i)
	}
	s := b.temp("lt", "string", p)
	pre := []*irStmt{{K: "var", Pos: p, Local: s}}
	pre = append(pre, h.unionArms(t, variants, subj, false, func(vt check.Type, _ *irExpr) []*irStmt {
		text, _ := h.variantConst(vt)
		return []*irStmt{{K: "set", Pos: p, Local: s, X: &irExpr{K: "const", Pos: p, T: "string", V: irString(text)}}}
	})...)
	b.runFirst(pre)
	return h.local(s)
}

// literalBuffer is a new []byte local over a stack array as long as the
// text of t can be (literalBound), or of 64 bytes when it has no bound or
// a long one: a bounded text never grows to the heap (DTF3).
func (b *irBuilder) literalBuffer(t check.Type, ask *check.Package, p irPos) int {
	size := 64
	if n := b.l.literalBound(t, ask, map[string]bool{}); n > 0 && n <= literalStackMax {
		size = n
	}
	arr := b.temp("lbuf", "["+strconv.Itoa(size)+"]byte", p)
	buf := b.temp("lb", "[]byte", p)
	zero := &irExpr{K: "const", Pos: p, T: "int", V: "0"}
	b.runFirst([]*irStmt{
		{K: "var", Pos: p, Local: arr},
		{K: "def", Pos: p, Local: buf, X: &irExpr{K: "slice", Pos: p, X: &irExpr{K: "local", Pos: p, I: arr}, Args: []*irExpr{nil, zero}}},
	})
	return buf
}

// literalStackMax is the longest stack buffer a bounded text takes.
const literalStackMax = 1024

// literalBound is the most bytes the literal of a value of t, asked by
// ask, can take, or 0 when it has no bound: a string, a slice or a Map, a
// type parameter, a recursive type. A basic leaf's bound is its longest
// text (a float's with ".0").
func (l *lowerer) literalBound(t check.Type, ask *check.Package, seen map[string]bool) int {
	if m, ok := literalMarker(t, ask); ok {
		return len(m)
	}
	if len(freeTypeParams(t)) > 0 {
		return 0
	}
	sum := func(parts ...int) int {
		n := 0
		for _, p := range parts {
			if p <= 0 {
				return 0
			}
			n += p
		}
		return n
	}
	switch u := t.(type) {
	case *check.Basic:
		switch u.Kind {
		case check.Bool:
			return 5
		case check.Int8:
			return 4
		case check.Int16, check.Uint16:
			return 6
		case check.Int32:
			return 11
		case check.Uint8:
			return 3
		case check.Uint32:
			return 10
		case check.Int, check.Int64, check.Uint, check.Uint64, check.Uintptr:
			return 20
		case check.Float32, check.Float64:
			return 26 // -1.7976931348623157e+308, or a short form and ".0"
		case check.Duration:
			return len("-9223372036854775807ns - 1ns")
		}
		return 0
	case *check.Array:
		e := l.literalBound(u.Elem, ask, seen)
		if e <= 0 || u.Len > literalStackMax {
			return 0
		}
		return sum(len(literalTypeText(t, ask))+2, int(u.Len)*(e+2))
	case *check.Tuple:
		n := 2
		for _, e := range u.Types {
			n = sum(n, l.literalBound(e, ask, seen), 2)
		}
		return n
	case *check.Union:
		return l.boundOfVariants(u.Variants, ask, seen)
	case *check.Named:
		key := l.typeKey(t)
		if seen[key] {
			return 0 // a recursive type
		}
		seen[key] = true
		defer delete(seen, key)
		name := len(literalTypeText(t, ask))
		switch under := u.Underlying().(type) {
		case *check.Struct:
			n := name + 2
			for _, f := range under.Fields {
				n = sum(n, len(f.Name)+4, l.literalBound(f.Type, ask, seen))
			}
			return n
		case *check.Union:
			return l.boundOfVariants(under.Variants, ask, seen)
		default:
			return sum(name+2, l.literalBound(under, ask, seen))
		}
	}
	return 0
}

// boundOfVariants is the longest bound of a union's variants, or 0.
func (l *lowerer) boundOfVariants(variants []check.Type, ask *check.Package, seen map[string]bool) int {
	n := 0
	for _, v := range variants {
		b := l.literalBound(v, ask, seen)
		if b <= 0 {
			return 0
		}
		n = max(n, b)
	}
	return n
}

// openPrintableWitness is the printable witness the call site passes for
// tp bound to arg, a type that names the calling function's type
// parameters, such as []T (DTF2b): its Text calls arg's generic text
// function with the caller's witnesses, and its Name joins arg's text
// with theirs. A type argument that names no type parameter passes its
// package variable (witnessArgs); this one is built at the call.
func (b *irBuilder) openPrintableWitness(tp *check.TypeParam, arg check.Type, site syntax.Node, p irPos) *irExpr {
	ask := b.literalAsk()
	h := &literalBody{b: b, ask: ask, site: site, p: p}
	gt := b.goType(arg, site)
	buf := b.temp("wb", "[]byte", p)
	val := b.temp("wv", gt, p)
	fn := &irExpr{K: "func", Pos: p, T: "func([]byte, " + gt + ") []byte", Params: []int{buf, val}, End: &p,
		Body: []*irStmt{{K: "ret", Pos: p, X: h.textCall(h.local(buf), arg, h.local(val))}}}
	segs, params := literalTypePieces(arg, ask)
	name := &irExpr{K: "const", Pos: p, T: "string", V: irString(segs[0])}
	for i, q := range params {
		name = h.bin("+", name, &irExpr{K: "field", Pos: p, Name: "Name", X: h.wit(q)})
		if segs[i+1] != "" {
			name = h.bin("+", name, &irExpr{K: "const", Pos: p, T: "string", V: irString(segs[i+1])})
		}
	}
	return &irExpr{K: "lit", Pos: p, T: b.fc.witnessType(tp, arg), Keys: []string{"Text", "Name"}, Elems: []*irExpr{fn, name}}
}

// printableMono is the monomorphic copy (mono.go) the call x of f goes to
// when f takes a printable witness and the call's type arguments are
// known: in the copy a value of the parameter prints by its type's text
// function, called directly (textCall, known), as literal of that type
// does (DTF2b). The witness is still passed. Nil for any other call,
// which takes the generic function.
func (b *irBuilder) printableMono(x *syntax.CallExpr, c *check.Call, f *check.Func) *specCopy {
	printable := false
	for _, tp := range witnessParams(f.Sig) {
		printable = printable || isPrintableParam(tp)
	}
	if !printable || b.fc.knownSite(x, c) {
		return nil
	}
	return b.fc.monoAt(x, c, f, c.TypeArgs)
}

// printableCopy reports a monomorphic copy of a function with a printable
// parameter: the IR builds its body, under the copy's name (monoName),
// since the emitter has no literal (IR-ONLY; DTF2b). A parameter bound
// to an open composite of the caller's (Show([]T{v}) in a copy of All)
// has no asking package (specCopy.asks), so the copy prints it through
// the witness it is still passed. Other instance copies keep their
// emitter body (LY-FIX).
func printableCopy(sp *specCopy) bool {
	if sp == nil {
		return false
	}
	for _, tp := range sp.f.Sig.TParams {
		if isPrintableParam(tp) {
			return true
		}
	}
	return false
}
