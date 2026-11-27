package check

import (
	"fmt"
	"go/constant"
	"strings"

	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
)

type pendingFactSig struct {
	ft      *syntax.FuncType
	sig     *Signature
	file    *fileInfo
	fnScope *Scope
	tparams map[string]*TypeParam
}

func (c *checker) queueOrResolveFacts(ft *syntax.FuncType, sig *Signature, ctx *typeCtx) {
	if ft == nil || len(ft.Facts) == 0 {
		return
	}
	var fnScope *Scope
	if c.fn != nil {
		fnScope = c.fn.scope
	}
	var tparams map[string]*TypeParam
	if ctx != nil && len(ctx.params) > 0 {
		tparams = make(map[string]*TypeParam, len(ctx.params))
		for k, v := range ctx.params {
			tparams[k] = v
		}
	}
	entry := pendingFactSig{
		ft:      ft,
		sig:     sig,
		file:    c.cur,
		fnScope: fnScope,
		tparams: tparams,
	}
	if !c.sigFactsReady {
		c.pendingFactSigs = append(c.pendingFactSigs, entry)
		return
	}
	c.resolveSigFacts(entry)
}

func (c *checker) resolveFactDecls() {
	c.sigFactsReady = true
	saved := c.cur
	for _, p := range c.pendingFactSigs {
		c.cur = p.file
		c.resolveSigFacts(p)
	}
	c.pendingFactSigs = nil
	for _, tn := range c.pkg.Types {
		if tn.Decl == nil || tn.Decl.Where == nil {
			continue
		}
		if _, isStruct := tn.Decl.Spec.(*syntax.StructType); !isStruct {
			continue
		}
		c.cur = tn.file
		c.resolveRecordWhere(tn)
	}
	c.cur = saved
}

func (c *checker) resolveSigFacts(p pendingFactSig) {
	if p.ft == nil || p.sig == nil {
		return
	}
	paramsByName := map[string]int{}
	for i, v := range p.sig.Params {
		if v != nil && v.Name != "" && v.Name != "_" {
			if _, dup := paramsByName[v.Name]; !dup {
				paramsByName[v.Name] = i
			}
		}
	}
	itType, hasIt := resultSubjectType(p.sig)
	for _, fc := range p.ft.Facts {
		if fc == nil {
			continue
		}
		spec, ok := c.resolveFactClause(fc, p.sig, paramsByName, itType, hasIt, p.fnScope, p.tparams)
		if !ok {
			c.markFactBad(fc)
			continue
		}
		p.sig.Facts = append(p.sig.Facts, spec)
	}
}

func (c *checker) markFactBad(fc *syntax.FactClause) {
	if c.factBad == nil {
		c.factBad = map[*syntax.FactClause]bool{}
	}
	c.factBad[fc] = true
}

func (c *checker) isFactBad(fc *syntax.FactClause) bool {
	return c.factBad != nil && c.factBad[fc]
}

// resultSubjectType returns the subject type `it` refers to in `gives`: for
// prelude `Option[T]`, `it` is `T` (the `Some` payload); for a single result
// `R`, `it` is `R`; for multiple results, a tuple; and false for void.
func resultSubjectType(sig *Signature) (Type, bool) {
	if sig == nil || len(sig.Results) == 0 {
		return nil, false
	}
	if len(sig.Results) == 1 {
		if elem, ok := optionPayloadType(sig.Results[0]); ok {
			return elem, true
		}
		return sig.Results[0], true
	}
	return &Tuple{Types: sig.Results}, true
}

func optionPayloadType(t Type) (Type, bool) {
	n, ok := t.(*Named)
	if !ok {
		return nil, false
	}
	obj := n.origin().Obj
	if obj == nil || obj.Pkg == nil || obj.Name != "Option" {
		return nil, false
	}
	if obj.Pkg.Path != "option" && obj.Pkg.Path != stdlib.PreludePath {
		return nil, false
	}
	if len(n.TArgs) == 1 {
		return n.TArgs[0], true
	}
	return nil, false
}

func (c *checker) factLookup(name string, fnScope *Scope, params map[string]*TypeParam) Object {
	if params != nil {
		if tp, ok := params[name]; ok {
			return tp
		}
	}
	sc := c.pkg.Scope
	if fnScope != nil {
		sc = fnScope
	}
	if o, at := sc.lookup(name); o != nil {
		if imp := c.shadowImport(name, at, c.cur); imp != nil {
			return imp
		}
		return o
	}
	if c.cur != nil {
		if o, ok := c.cur.scope.names[name]; ok {
			return o
		}
	}
	return nil
}

func (c *checker) resolveFactFunc(fun syntax.Expr, fnScope *Scope, params map[string]*TypeParam) (fn *Func, explicitTArgs []Type, dotRecv syntax.Expr, ok bool) {
	base := unparen(fun)
	var explicitExprs []syntax.Expr
	if ix, isIdx := base.(*syntax.IndexExpr); isIdx {
		explicitExprs = ix.Indices
		base = unparen(ix.X)
	}
	if sel, isSel := base.(*syntax.SelectorExpr); isSel {
		if id, isPkgID := unparen(sel.X).(*syntax.Ident); isPkgID {
			if pn, isPkg := c.factLookup(id.Name, fnScope, params).(*PkgName); isPkg {
				c.recordUse(id, pn)
				if pn.broken || pn.Pkg == nil {
					return nil, nil, nil, false
				}
				o := pn.Pkg.Scope.names[sel.Sel.Name]
				if o == nil || !isExported(sel.Sel.Name) {
					c.errorf(sel.Sel, CodeUnknown, "unknown exported function %s.%s", id.Name, sel.Sel.Name)
					return nil, nil, nil, false
				}
				c.recordUse(sel.Sel, o)
				f, isFn := o.(*Func)
				if !isFn {
					c.errorf(sel.Sel, CodeType, "%s.%s is not a fact function", id.Name, sel.Sel.Name)
					return nil, nil, nil, false
				}
				return c.finishFactCallee(f, explicitExprs, nil, sel.Sel, fnScope, params)
			}
		}
		// Dot call: recv.F(args...)
		if o, isFn := c.pkg.Scope.names[sel.Sel.Name].(*Func); isFn {
			c.recordUse(sel.Sel, o)
			return c.finishFactCallee(o, explicitExprs, sel.X, sel.Sel, fnScope, params)
		}
		c.errorf(sel.Sel, CodeType, "a fact clause must call a fact function returning bool, not selector .%s", sel.Sel.Name)
		return nil, nil, nil, false
	}
	id, isID := base.(*syntax.Ident)
	if !isID {
		c.errorf(fun, CodeType, "a fact clause must call a fact function F(...)")
		return nil, nil, nil, false
	}
	o := c.factLookup(id.Name, fnScope, params)
	if o == nil {
		if c.pkg.Contexts[id.Name] != nil {
			c.errorf(id, CodeType, "a fact clause must call a fact function returning bool, not context %s", id.Name)
			return nil, nil, nil, false
		}
		c.errorf(id, CodeUnknown, "unknown fact function %s", id.Name)
		return nil, nil, nil, false
	}
	c.recordUse(id, o)
	f, isFn := o.(*Func)
	if !isFn {
		c.errorf(id, CodeType, "%s is not a fact function", id.Name)
		return nil, nil, nil, false
	}
	return c.finishFactCallee(f, explicitExprs, nil, id, fnScope, params)
}

func (c *checker) finishFactCallee(f *Func, explicitExprs []syntax.Expr, dotRecv syntax.Expr, at syntax.Node, fnScope *Scope, params map[string]*TypeParam) (*Func, []Type, syntax.Expr, bool) {
	if f.overloaded {
		c.errorf(at, CodeType, "%s", overloadedText(f.Name))
		return nil, nil, nil, false
	}
	sig := c.funcSig(f)
	if !c.validateFactFuncSig(f, sig, at) {
		return nil, nil, nil, false
	}
	var targs []Type
	if len(explicitExprs) > 0 {
		if len(explicitExprs) != len(sig.TParams) {
			c.errorf(at, CodeType, "%s expects %d type arguments, got %d", f.Name, len(sig.TParams), len(explicitExprs))
			return nil, nil, nil, false
		}
		tctx := &typeCtx{params: params}
		targs = make([]Type, len(explicitExprs))
		for i, te := range explicitExprs {
			targs[i] = c.typExpr(te, tctx)
			if isInvalid(targs[i]) {
				return nil, nil, nil, false
			}
		}
	}
	return f, targs, dotRecv, true
}

func (c *checker) validateFactFuncSig(f *Func, sig *Signature, at syntax.Node) bool {
	if sig == nil {
		return false
	}
	if len(sig.Results) != 1 || !isBoolean(sig.Results[0]) {
		c.errorf(at, CodeType, "fact function %s must return bool (facts.md, Facts 1)", f.Name)
		return false
	}
	if sig.Fallible || rowHolds(sig.Errors) {
		c.errorf(at, CodeType, "fact function %s cannot have a fails row (facts.md, Facts 1)", f.Name)
		return false
	}
	if rowHolds(sig.Uses) {
		c.errorf(at, CodeType, "fact function %s cannot have a needs row (facts.md, Facts 1)", f.Name)
		return false
	}
	if sig.Defects {
		c.errorf(at, CodeType, "fact function %s must be total and cannot declare defects (facts.md, Facts 1)", f.Name)
		return false
	}
	return true
}

func (c *checker) diagnoseBadFactExpr(x syntax.Expr, fnScope *Scope, params map[string]*TypeParam, kindLabel string) {
	var reported bool
	syntax.Inspect(x, func(n syntax.Node) bool {
		if reported {
			return false
		}
		switch node := n.(type) {
		case *syntax.Ident:
			if o := c.factLookup(node.Name, fnScope, params); o != nil {
				c.recordUse(node, o)
				if f, ok := o.(*Func); ok && isExtern(f) {
					c.errorf(node, CodeType, "%s must call a pure total bool fact function, not extern %s", kindLabel, node.Name)
					reported = true
					return false
				}
				if _, ok := o.(*Context); ok {
					c.errorf(node, CodeType, "%s must call a pure total bool fact function, not context %s", kindLabel, node.Name)
					reported = true
					return false
				}
			} else if c.pkg.Contexts[node.Name] != nil {
				c.errorf(node, CodeType, "%s must call a pure total bool fact function, not context %s", kindLabel, node.Name)
				reported = true
				return false
			}
		}
		return true
	})
	if !reported {
		c.errorf(x, CodeType, "%s must be a call to a fact function F(...)", kindLabel)
	}
}

func (c *checker) resolveFactClause(
	fc *syntax.FactClause,
	sig *Signature,
	paramsByName map[string]int,
	itType Type,
	hasIt bool,
	fnScope *Scope,
	tparams map[string]*TypeParam,
) (FactSpec, bool) {
	cal, ok := unparen(fc.Cond).(*syntax.CallExpr)
	if !ok {
		c.diagnoseBadFactExpr(fc.Cond, fnScope, tparams, "a fact clause")
		return FactSpec{}, false
	}
	fn, targs, dotRecv, ok := c.resolveFactFunc(cal.Fun, fnScope, tparams)
	if !ok {
		return FactSpec{}, false
	}
	rawArgs := cal.Args
	if dotRecv != nil {
		rawArgs = append([]syntax.Expr{dotRecv}, cal.Args...)
	}
	if len(rawArgs) != len(fn.Sig.Params) {
		c.errorf(cal, CodeType, "fact %s expects %d arguments, got %d", fn.Name, len(fn.Sig.Params), len(rawArgs))
		return FactSpec{}, false
	}
	freeTypes := map[string]Type{}
	freeNodes := map[string]*syntax.Ident{}
	args := make([]FactArg, len(rawArgs))
	argTypes := make([]Type, len(rawArgs))
	for i, argExpr := range rawArgs {
		fa, at, freeID, ok := c.resolveFactPlaceArg(argExpr, fc.Kind, fc.When != nil, sig, paramsByName, itType, hasIt)
		if !ok {
			return FactSpec{}, false
		}
		args[i] = fa
		argTypes[i] = at
		if freeID != nil {
			freeNodes[freeID.Name] = freeID
		}
	}
	if len(targs) == 0 && len(fn.Sig.TParams) > 0 {
		var errMsg string
		targs, errMsg = c.inferFactTypeArgs(fn, argTypes, fn.Sig.Params)
		if errMsg != "" {
			c.errorf(cal, CodeType, "%s", errMsg)
			return FactSpec{}, false
		}
	}
	tmap := paramMap(fn.Sig.TParams, targs)
	for i, fa := range args {
		wantType := c.subst(fn.Sig.Params[i].Type, tmap)
		if fa.Kind == FactArgWild {
			continue
		}
		if fa.Kind == FactArgFree {
			if prev, exists := freeTypes[fa.Free]; exists {
				if !c.identical(prev, wantType) {
					c.errorf(rawArgs[i], CodeType, "free variable %s has conflicting types %s and %s in %s", fa.Free, prev, wantType, fn.Name)
					return FactSpec{}, false
				}
			} else {
				freeTypes[fa.Free] = wantType
			}
			continue
		}
		if !c.identical(argTypes[i], wantType) {
			c.errorf(rawArgs[i], CodeType, "cannot use argument of type %s as %s in fact %s", argTypes[i], wantType, fn.Name)
			return FactSpec{}, false
		}
	}
	spec := FactSpec{
		Kind:     fc.Kind,
		Clause:   fc,
		Fn:       fn,
		TypeArgs: targs,
		Args:     args,
	}
	if fc.When != nil {
		if fc.Kind != syntax.FactKeeps {
			c.errorf(fc.When, CodeType, "when belongs only on a keeps clause")
			return FactSpec{}, false
		}
		wfn, wtargs, wargs, ok := c.resolveFactWhen(fc.When, sig, paramsByName, freeTypes, fnScope, tparams)
		if !ok {
			return FactSpec{}, false
		}
		spec.WhenExpr = fc.When
		spec.WhenFn = wfn
		spec.WhenTArgs = wtargs
		spec.WhenArgs = wargs
	}
	return spec, true
}

func (c *checker) resolveFactPlaceArg(
	x syntax.Expr,
	kind syntax.FactKind,
	hasWhen bool,
	sig *Signature,
	paramsByName map[string]int,
	itType Type,
	hasIt bool,
) (FactArg, Type, *syntax.Ident, bool) {
	u := unparen(x)
	// Handle &p when p is a place
	if unary, ok := u.(*syntax.UnaryExpr); ok {
		if unary.Op == syntax.AND {
			inner, innerT, _, ok := c.resolveFactPlaceArg(unary.X, kind, false, sig, paramsByName, itType, hasIt)
			if !ok || inner.Kind == FactArgWild || inner.Kind == FactArgFree {
				return FactArg{}, nil, nil, false
			}
			if inner.Deref {
				inner.Deref = false
			}
			return inner, &Pointer{Elem: innerT}, nil, true
		}
		if unary.Op == syntax.MUL {
			// Wait: parser represents `*a` as StarExpr; handle both just in case.
		}
	}
	if star, ok := u.(*syntax.StarExpr); ok {
		inner, innerT, _, ok := c.resolveFactPlaceArg(star.X, kind, false, sig, paramsByName, itType, hasIt)
		if !ok || inner.Kind != FactArgParam && inner.Kind != FactArgIt {
			return FactArg{}, nil, nil, false
		}
		pt, isPtr := under(innerT).(*Pointer)
		if !isPtr {
			c.errorf(x, CodeType, "cannot dereference non-borrow %s in fact argument", innerT)
			return FactArg{}, nil, nil, false
		}
		if len(inner.Fields) == 0 {
			inner.Deref = true
		}
		return inner, pt.Elem, nil, true
	}
	// Walk field path
	var fields []string
	cur := u
	for {
		sel, ok := cur.(*syntax.SelectorExpr)
		if !ok {
			break
		}
		fields = append(fields, sel.Sel.Name)
		cur = unparen(sel.X)
	}
	for i, j := 0, len(fields)-1; i < j; i, j = i+1, j-1 {
		fields[i], fields[j] = fields[j], fields[i]
	}
	deref := false
	if star, ok := cur.(*syntax.StarExpr); ok && len(fields) > 0 {
		deref = true
		cur = unparen(star.X)
	}
	id, ok := cur.(*syntax.Ident)
	if !ok {
		c.errorf(x, CodeType, "fact argument must be a place (a parameter or field path of one)")
		return FactArg{}, nil, nil, false
	}
	if len(fields) == 0 && id.Name == "_" {
		if kind != syntax.FactKeeps {
			c.errorf(id, CodeType, "_ is allowed only in a keeps clause")
			return FactArg{}, nil, nil, false
		}
		return FactArg{Kind: FactArgWild}, nil, nil, true
	}
	if id.Name == "it" {
		if kind != syntax.FactGives {
			c.errorf(id, CodeType, "it is allowed only in a gives clause or a record where")
			return FactArg{}, nil, nil, false
		}
		if !hasIt {
			c.errorf(id, CodeType, "gives uses it, so the function must return a result")
			return FactArg{}, nil, nil, false
		}
		typ := itType
		if deref {
			pt, isPtr := under(typ).(*Pointer)
			if !isPtr {
				c.errorf(x, CodeType, "cannot dereference non-borrow %s", typ)
				return FactArg{}, nil, nil, false
			}
			typ = pt.Elem
		}
		ftyp, ok := c.resolvePlaceFields(typ, fields, x)
		if !ok {
			return FactArg{}, nil, nil, false
		}
		return FactArg{Kind: FactArgIt, Deref: deref, Fields: fields}, ftyp, nil, true
	}
	if pi, exists := paramsByName[id.Name]; exists {
		c.recordUse(id, sig.Params[pi])
		typ := sig.Params[pi].Type
		if deref {
			pt, isPtr := under(typ).(*Pointer)
			if !isPtr {
				c.errorf(x, CodeType, "cannot dereference non-borrow %s", typ)
				return FactArg{}, nil, nil, false
			}
			typ = pt.Elem
		}
		ftyp, ok := c.resolvePlaceFields(typ, fields, x)
		if !ok {
			return FactArg{}, nil, nil, false
		}
		return FactArg{Kind: FactArgParam, Param: pi, Deref: deref, Fields: fields}, ftyp, nil, true
	}
	if len(fields) == 0 && kind == syntax.FactKeeps && hasWhen {
		return FactArg{Kind: FactArgFree, Free: id.Name}, nil, id, true
	}
	c.errorf(id, CodeUnknown, "unknown place %s in fact clause", id.Name)
	return FactArg{}, nil, nil, false
}

func (c *checker) resolvePlaceFields(t Type, fields []string, at syntax.Node) (Type, bool) {
	cur := t
	for _, name := range fields {
		base := cur
		if pt, isPtr := under(base).(*Pointer); isPtr {
			base = pt.Elem
		}
		st, ok := under(base).(*Struct)
		if !ok {
			c.errorf(at, CodeType, "%s has no fields (%s)", cur, name)
			return nil, false
		}
		var found *Field
		for _, f := range st.Fields {
			if f.Name == name {
				found = f
				break
			}
		}
		if found == nil {
			c.errorf(at, CodeUnknown, "type %s has no field %s", cur, name)
			return nil, false
		}
		cur = found.Type
	}
	return cur, true
}

func (c *checker) inferFactTypeArgs(fn *Func, argTypes []Type, params []*Var) ([]Type, string) {
	bound := map[*TypeParam]Type{}
	var matchType func(pat, val Type)
	matchType = func(pat, val Type) {
		if val == nil || pat == nil {
			return
		}
		switch p := pat.(type) {
		case *TypeParam:
			if _, ok := bound[p]; !ok {
				bound[p] = val
			}
		case *Pointer:
			if vp, ok := val.(*Pointer); ok {
				matchType(p.Elem, vp.Elem)
			}
		case *Slice:
			if vs, ok := under(val).(*Slice); ok {
				matchType(p.Elem, vs.Elem)
			}
		case *Array:
			if va, ok := under(val).(*Array); ok {
				matchType(p.Elem, va.Elem)
			}
		case *Map:
			if vm, ok := under(val).(*Map); ok {
				matchType(p.Key, vm.Key)
				matchType(p.Elem, vm.Elem)
			}
		case *Tuple:
			if vt, ok := under(val).(*Tuple); ok && len(p.Types) == len(vt.Types) {
				for i := range p.Types {
					matchType(p.Types[i], vt.Types[i])
				}
			}
		case *Named:
			if vn, ok := val.(*Named); ok && p.origin() == vn.origin() && len(p.TArgs) == len(vn.TArgs) {
				for i := range p.TArgs {
					matchType(p.TArgs[i], vn.TArgs[i])
				}
			}
		}
	}
	for i, argT := range argTypes {
		if i < len(params) {
			matchType(params[i].Type, argT)
		}
	}
	out := make([]Type, len(fn.Sig.TParams))
	for i, tp := range fn.Sig.TParams {
		b := bound[tp]
		if b == nil {
			return nil, fmt.Sprintf("cannot infer type argument %s for fact %s; write %s[…]", tp.Name, fn.Name, fn.Name)
		}
		if tp.Constraint != nil {
			if why := c.satisfies(b, tp.Constraint); why != "" {
				return nil, why
			}
		}
		out[i] = b
	}
	return out, ""
}

func (c *checker) resolveFactWhen(
	when syntax.Expr,
	sig *Signature,
	paramsByName map[string]int,
	freeTypes map[string]Type,
	fnScope *Scope,
	tparams map[string]*TypeParam,
) (whenFn *Func, whenTArgs []Type, whenArgs []FactArg, ok bool) {
	u := unparen(when)
	if cal, isCall := u.(*syntax.CallExpr); isCall && !isLenCallExpr(cal) {
		fn, targs, dotRecv, ok := c.resolveFactFunc(cal.Fun, fnScope, tparams)
		if !ok {
			return nil, nil, nil, false
		}
		rawArgs := cal.Args
		if dotRecv != nil {
			rawArgs = append([]syntax.Expr{dotRecv}, cal.Args...)
		}
		if len(rawArgs) != len(fn.Sig.Params) {
			c.errorf(cal, CodeType, "when fact %s expects %d arguments, got %d", fn.Name, len(fn.Sig.Params), len(rawArgs))
			return nil, nil, nil, false
		}
		args := make([]FactArg, len(rawArgs))
		argTypes := make([]Type, len(rawArgs))
		for i, ae := range rawArgs {
			fa, at, ok := c.resolveWhenArg(ae, sig, paramsByName, freeTypes)
			if !ok {
				return nil, nil, nil, false
			}
			args[i] = fa
			argTypes[i] = at
		}
		if len(targs) == 0 && len(fn.Sig.TParams) > 0 {
			var errMsg string
			targs, errMsg = c.inferFactTypeArgs(fn, argTypes, fn.Sig.Params)
			if errMsg != "" {
				c.errorf(cal, CodeType, "%s", errMsg)
				return nil, nil, nil, false
			}
		}
		tmap := paramMap(fn.Sig.TParams, targs)
		for i := range args {
			want := c.subst(fn.Sig.Params[i].Type, tmap)
			if !c.identical(argTypes[i], want) {
				c.errorf(rawArgs[i], CodeType, "cannot use argument of type %s as %s in when %s", argTypes[i], want, fn.Name)
				return nil, nil, nil, false
			}
		}
		return fn, targs, args, true
	}
	if !c.checkWhenBoolExpr(u, sig, paramsByName, freeTypes, fnScope, tparams) {
		return nil, nil, nil, false
	}
	return nil, nil, nil, true
}

func (c *checker) resolveWhenArg(x syntax.Expr, sig *Signature, paramsByName map[string]int, freeTypes map[string]Type) (FactArg, Type, bool) {
	u := unparen(x)
	var fields []string
	cur := u
	for {
		sel, ok := cur.(*syntax.SelectorExpr)
		if !ok {
			break
		}
		fields = append(fields, sel.Sel.Name)
		cur = unparen(sel.X)
	}
	for i, j := 0, len(fields)-1; i < j; i, j = i+1, j-1 {
		fields[i], fields[j] = fields[j], fields[i]
	}
	deref := false
	if star, ok := cur.(*syntax.StarExpr); ok {
		deref = true
		cur = unparen(star.X)
	}
	id, ok := cur.(*syntax.Ident)
	if !ok {
		c.errorf(x, CodeType, "when fact argument must be a parameter or quantified variable")
		return FactArg{}, nil, false
	}
	if ft, exists := freeTypes[id.Name]; exists && len(fields) == 0 && !deref {
		return FactArg{Kind: FactArgFree, Free: id.Name}, ft, true
	}
	if pi, exists := paramsByName[id.Name]; exists {
		c.recordUse(id, sig.Params[pi])
		typ := sig.Params[pi].Type
		if deref {
			pt, isPtr := under(typ).(*Pointer)
			if !isPtr {
				c.errorf(x, CodeType, "cannot dereference non-borrow %s", typ)
				return FactArg{}, nil, false
			}
			typ = pt.Elem
		}
		ftyp, ok := c.resolvePlaceFields(typ, fields, x)
		if !ok {
			return FactArg{}, nil, false
		}
		return FactArg{Kind: FactArgParam, Param: pi, Deref: deref, Fields: fields}, ftyp, true
	}
	c.errorf(id, CodeUnknown, "unknown name %s in keeps when", id.Name)
	return FactArg{}, nil, false
}

func (c *checker) checkWhenBoolExpr(x syntax.Expr, sig *Signature, paramsByName map[string]int, freeTypes map[string]Type, fnScope *Scope, tparams map[string]*TypeParam) bool {
	if x == nil {
		return false
	}
	switch e := unparen(x).(type) {
	case *syntax.Ident:
		if e.Name == "true" || e.Name == "false" {
			return true
		}
		c.diagnoseBadFactExpr(e, fnScope, tparams, "keeps when condition")
		return false
	case *syntax.UnaryExpr:
		if e.Op == syntax.NOT {
			return c.checkWhenBoolExpr(e.X, sig, paramsByName, freeTypes, fnScope, tparams)
		}
		c.errorf(e, CodeType, "keeps when condition must be a fact or comparison")
		return false
	case *syntax.BinaryExpr:
		switch e.Op {
		case syntax.LAND, syntax.LOR:
			return c.checkWhenBoolExpr(e.X, sig, paramsByName, freeTypes, fnScope, tparams) &&
				c.checkWhenBoolExpr(e.Y, sig, paramsByName, freeTypes, fnScope, tparams)
		case syntax.EQL, syntax.NEQ, syntax.LSS, syntax.LEQ, syntax.GTR, syntax.GEQ:
			lt, lok, ok1 := c.checkWhenValExpr(e.X, sig, paramsByName, freeTypes, fnScope, tparams)
			rt, rok, ok2 := c.checkWhenValExpr(e.Y, sig, paramsByName, freeTypes, fnScope, tparams)
			if !ok1 || !ok2 {
				return false
			}
			cmpT := lt
			if lok && !rok && isInteger(rt) {
				cmpT = rt
			} else if rok && !lok && isInteger(lt) {
				cmpT = lt
			} else if !c.identical(lt, rt) {
				c.errorf(e, CodeType, "cannot compare %s and %s in keeps when", lt, rt)
				return false
			}
			if e.Op != syntax.EQL && e.Op != syntax.NEQ && !c.isOrdered(cmpT) {
				c.errorf(e, CodeType, "type %s is not ordered in keeps when", cmpT)
				return false
			}
			return true
		}
	}
	c.diagnoseBadFactExpr(x, fnScope, tparams, "keeps when condition")
	return false
}

func (c *checker) isOrdered(t Type) bool {
	return isInteger(t) || isFloat(t) || isString(t)
}

func (c *checker) checkWhenValExpr(x syntax.Expr, sig *Signature, paramsByName map[string]int, freeTypes map[string]Type, fnScope *Scope, tparams map[string]*TypeParam) (Type, bool, bool) {
	u := unparen(x)
	switch e := u.(type) {
	case *syntax.BasicLit:
		switch e.Kind {
		case syntax.INT:
			return Typ[Int], true, true
		case syntax.STRING:
			return Typ[String], false, true
		}
		c.errorf(e, CodeType, "unsupported literal in keeps when")
		return nil, false, false
	case *syntax.Ident:
		if e.Name == "true" || e.Name == "false" {
			return Typ[Bool], false, true
		}
	case *syntax.UnaryExpr:
		if e.Op == syntax.SUB || e.Op == syntax.ADD {
			t, lit, ok := c.checkWhenValExpr(e.X, sig, paramsByName, freeTypes, fnScope, tparams)
			if ok && !isInteger(t) {
				c.errorf(e, CodeType, "unary %s requires integer in keeps when", e.Op)
				return nil, false, false
			}
			return t, lit, ok
		}
	case *syntax.BinaryExpr:
		if e.Op == syntax.ADD || e.Op == syntax.SUB {
			lt, lok, ok1 := c.checkWhenValExpr(e.X, sig, paramsByName, freeTypes, fnScope, tparams)
			rt, rok, ok2 := c.checkWhenValExpr(e.Y, sig, paramsByName, freeTypes, fnScope, tparams)
			if !ok1 || !ok2 {
				return nil, false, false
			}
			outT := lt
			if lok && !rok {
				outT = rt
			}
			if !isInteger(outT) || (!lok && !rok && !c.identical(lt, rt)) {
				c.errorf(e, CodeType, "arithmetic in keeps when requires matching integer types")
				return nil, false, false
			}
			return outT, lok && rok, true
		}
	case *syntax.CallExpr:
		if isLenCallExpr(e) && len(e.Args) == 1 {
			_, _, _, ok := c.resolveFactPlaceArg(e.Args[0], syntax.FactGiven, false, sig, paramsByName, nil, false)
			if !ok {
				if fa, _, ok := c.resolveWhenArg(e.Args[0], sig, paramsByName, freeTypes); ok && fa.Kind != FactArgFree {
					return Typ[Int], false, true
				}
				return nil, false, false
			}
			return Typ[Int], false, true
		}
	}
	if _, _, ok := c.resolveWhenArg(u, sig, paramsByName, freeTypes); ok {
		_, ft, ok2 := c.resolveWhenArgType(u, sig, paramsByName, freeTypes, fnScope, tparams)
		return ft, false, ok2
	}
	return nil, false, false
}

func (c *checker) resolveWhenArgType(u syntax.Expr, sig *Signature, paramsByName map[string]int, freeTypes map[string]Type, fnScope *Scope, tparams map[string]*TypeParam) (FactArg, Type, bool) {
	var fields []string
	cur := u
	for {
		sel, ok := cur.(*syntax.SelectorExpr)
		if !ok {
			break
		}
		fields = append(fields, sel.Sel.Name)
		cur = unparen(sel.X)
	}
	for i, j := 0, len(fields)-1; i < j; i, j = i+1, j-1 {
		fields[i], fields[j] = fields[j], fields[i]
	}
	deref := false
	if star, ok := cur.(*syntax.StarExpr); ok {
		deref = true
		cur = unparen(star.X)
	}
	id, ok := cur.(*syntax.Ident)
	if !ok {
		c.diagnoseBadFactExpr(u, fnScope, tparams, "keeps when operand")
		return FactArg{}, nil, false
	}
	if ft, exists := freeTypes[id.Name]; exists && len(fields) == 0 && !deref {
		return FactArg{Kind: FactArgFree, Free: id.Name}, ft, true
	}
	if pi, exists := paramsByName[id.Name]; exists {
		c.recordUse(id, sig.Params[pi])
		typ := sig.Params[pi].Type
		if deref {
			pt, isPtr := under(typ).(*Pointer)
			if !isPtr {
				return FactArg{}, nil, false
			}
			typ = pt.Elem
		}
		ftyp, ok := c.resolvePlaceFields(typ, fields, u)
		return FactArg{Kind: FactArgParam, Param: pi, Deref: deref, Fields: fields}, ftyp, ok
	}
	c.diagnoseBadFactExpr(u, fnScope, tparams, "keeps when operand")
	return FactArg{}, nil, false
}

func (c *checker) resolveRecordWhere(tn *TypeName) {
	d := tn.Decl
	if d == nil || d.Where == nil {
		return
	}
	n, _ := tn.Type.(*Named)
	if n == nil || containsInvalid(n) {
		return
	}
	st, ok := n.Underlying().(*Struct)
	if !ok {
		return
	}
	tparams := map[string]*TypeParam{}
	for _, tp := range n.TParams {
		tparams[tp.Name] = tp
	}
	cal, ok := unparen(d.Where).(*syntax.CallExpr)
	if !ok {
		c.diagnoseBadFactExpr(d.Where, nil, tparams, "a record where")
		return
	}
	fn, targs, dotRecv, ok := c.resolveFactFunc(cal.Fun, nil, tparams)
	if !ok {
		return
	}
	if fn.Pkg != tn.Pkg {
		c.errorf(cal.Fun, CodeType, "record invariant %s must be a fact function declared in package %s (facts.md, Record invariants 1)", fn.Name, tn.Pkg.Name)
		return
	}
	rawArgs := cal.Args
	if dotRecv != nil {
		rawArgs = append([]syntax.Expr{dotRecv}, cal.Args...)
	}
	if len(rawArgs) != 1 || len(fn.Sig.Params) != 1 {
		c.errorf(cal, CodeType, "record invariant %s must take one parameter it of type %s", fn.Name, tn.Name)
		return
	}
	arg := unparen(rawArgs[0])
	argDeref := false
	argAddr := false
	if u, isU := arg.(*syntax.UnaryExpr); isU && u.Op == syntax.AND {
		argAddr = true
		arg = unparen(u.X)
	} else if s, isS := arg.(*syntax.StarExpr); isS {
		argDeref = true
		arg = unparen(s.X)
	}
	id, isID := arg.(*syntax.Ident)
	if !isID || id.Name != "it" || argDeref {
		c.errorf(rawArgs[0], CodeType, "record invariant %s argument must be it (facts.md, Record invariants 1)", fn.Name)
		return
	}
	var argType Type = n
	if argAddr {
		argType = &Pointer{Elem: n}
	}
	if len(targs) == 0 && len(fn.Sig.TParams) > 0 {
		var errMsg string
		targs, errMsg = c.inferFactTypeArgs(fn, []Type{argType}, fn.Sig.Params)
		if errMsg != "" {
			c.errorf(cal, CodeType, "%s", errMsg)
			return
		}
	}
	tmap := paramMap(fn.Sig.TParams, targs)
	want := c.subst(fn.Sig.Params[0].Type, tmap)
	acceptsPtr := false
	if ptr, isPtr := want.(*Pointer); isPtr && c.identical(ptr.Elem, n) {
		acceptsPtr = true
	} else if !c.identical(want, argType) {
		c.errorf(rawArgs[0], CodeType, "record invariant %s parameter has type %s, want %s", fn.Name, want, argType)
		return
	}
	// Record invariants 2: requires construction authority (at least one unexported field).
	hasUnexported := false
	for _, f := range st.Fields {
		if !isExported(f.Name) {
			hasUnexported = true
			break
		}
	}
	if !hasUnexported {
		c.errorf(d.Where, CodeType, "type %s has no unexported field, so code outside its package can build a %s that breaks %s; add an unexported field or drop the where", tn.Name, tn.Name, fn.Name)
		return
	}
	tn.WhereFact = &RecordWhereFact{
		Decl:     d,
		Type:     tn,
		Fn:       fn,
		TypeArgs: targs,
		ArgDeref: acceptsPtr && !argAddr,
	}
}

func (c *checker) factsAssignable(vs, ts *Signature) string {
	for _, vf := range vs.Facts {
		if vf.Kind != syntax.FactGiven {
			continue
		}
		if !hasMatchingFactSpec(ts.Facts, vf) {
			return fmt.Sprintf("it requires fact %s, which %s does not promise", factSpecString(vs, vf), ts)
		}
	}
	for _, tf := range ts.Facts {
		if tf.Kind == syntax.FactGiven {
			continue
		}
		if !hasMatchingFactSpec(vs.Facts, tf) {
			return fmt.Sprintf("%s promises %s, which the value does not", ts, factSpecString(ts, tf))
		}
	}
	return ""
}

func hasMatchingFactSpec(list []FactSpec, want FactSpec) bool {
	for _, f := range list {
		if f.Kind == want.Kind && f.Fn == want.Fn && len(f.Args) == len(want.Args) && factArgsSliceEqual(f.Args, want.Args) && f.WhenFn == want.WhenFn {
			return true
		}
	}
	return false
}

func factArgsSliceEqual(a, b []FactArg) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Kind != b[i].Kind || a[i].Param != b[i].Param || a[i].Deref != b[i].Deref || a[i].Free != b[i].Free || len(a[i].Fields) != len(b[i].Fields) {
			return false
		}
		for j := range a[i].Fields {
			if a[i].Fields[j] != b[i].Fields[j] {
				return false
			}
		}
	}
	return true
}

func substFactSpecs(in []FactSpec, read func(Type) Type) ([]FactSpec, bool) {
	if len(in) == 0 {
		return in, false
	}
	out := make([]FactSpec, len(in))
	changed := false
	for i, fs := range in {
		out[i] = fs
		if len(fs.TypeArgs) > 0 {
			na := mapTypes(fs.TypeArgs, read)
			for j := range na {
				if na[j] != fs.TypeArgs[j] {
					changed = true
				}
			}
			out[i].TypeArgs = na
		}
		if len(fs.WhenTArgs) > 0 {
			wa := mapTypes(fs.WhenTArgs, read)
			for j := range wa {
				if wa[j] != fs.WhenTArgs[j] {
					changed = true
				}
			}
			out[i].WhenTArgs = wa
		}
	}
	return out, changed
}

func factsKeyAndKids(s *Signature) (string, []Type) {
	var b strings.Builder
	var kids []Type
	for _, f := range s.Facts {
		b.WriteString("|f:")
		b.WriteString(fmt.Sprintf("%d:%p(", f.Kind, f.Fn))
		for i, a := range f.Args {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(fmt.Sprintf("%d:%d:%t:%s", a.Kind, a.Param, a.Deref, strings.Join(a.Fields, ".")))
			if a.Kind == FactArgFree {
				b.WriteString(":" + a.Free)
			}
		}
		b.WriteByte(')')
		kids = append(kids, f.TypeArgs...)
		if f.WhenExpr != nil {
			b.WriteString("when")
		}
	}
	return b.String(), kids
}

func factSpecString(sig *Signature, fs FactSpec) string {
	var kw string
	switch fs.Kind {
	case syntax.FactGiven:
		kw = "given"
	case syntax.FactGives:
		kw = "gives"
	case syntax.FactKeeps:
		kw = "keeps"
	}
	name := ""
	if fs.Fn != nil {
		name = fs.Fn.Name
	}
	args := make([]string, len(fs.Args))
	for i, a := range fs.Args {
		args[i] = factArgString(sig, a)
	}
	return fmt.Sprintf("%s %s(%s)", kw, name, strings.Join(args, ", "))
}

func factArgString(sig *Signature, a FactArg) string {
	switch a.Kind {
	case FactArgWild:
		return "_"
	case FactArgFree:
		return a.Free
	case FactArgIt:
		base := "it"
		if a.Deref {
			base = "*it"
		}
		if len(a.Fields) > 0 {
			return base + "." + strings.Join(a.Fields, ".")
		}
		return base
	default:
		base := fmt.Sprintf("arg%d", a.Param)
		if sig != nil && a.Param >= 0 && a.Param < len(sig.Params) && sig.Params[a.Param].Name != "" {
			base = sig.Params[a.Param].Name
		}
		if a.Deref {
			base = "*" + base
		}
		if len(a.Fields) > 0 {
			return base + "." + strings.Join(a.Fields, ".")
		}
		return base
	}
}

func isLenCallExpr(call *syntax.CallExpr) bool {
	if call == nil {
		return false
	}
	id, ok := unparen(call.Fun).(*syntax.Ident)
	return ok && id.Name == "len"
}

func (c *checker) validateFactPurity() {
	checkFn := func(fn *Func) bool {
		return fn != nil && c.isValidPureTotalFact(fn)
	}
	// Check fact functions referenced on package Func signatures & FuncLit signatures.
	checkSig := func(sig *Signature) {
		if sig == nil {
			return
		}
		for _, f := range sig.Facts {
			if f.Fn == nil || c.isFactBad(f.Clause) {
				continue
			}
			if !checkFn(f.Fn) {
				c.markFactBad(f.Clause)
				c.errorf(f.Clause, CodeType, "fact function %s must be total, pure, and read-only (facts.md, Facts 1)", f.Fn.Name)
				continue
			}
			if f.WhenFn != nil && !checkFn(f.WhenFn) {
				c.markFactBad(f.Clause)
				c.errorf(f.Clause, CodeType, "when fact function %s must be total, pure, and read-only (facts.md, Facts 1)", f.WhenFn.Name)
			}
		}
	}
	for _, fn := range c.funcs {
		c.cur = fn.file
		checkSig(fn.Sig)
	}
	for _, tn := range c.pkg.Types {
		if tn.WhereFact == nil {
			continue
		}
		c.cur = tn.file
		wf := tn.WhereFact
		if !c.isValidPureTotalFact(wf.Fn) {
			if c.recordWhereBad == nil {
				c.recordWhereBad = map[*TypeName]bool{}
			}
			c.recordWhereBad[tn] = true
			c.errorf(wf.Decl.Where, CodeType, "record invariant %s must be total, pure, and read-only (facts.md, Record invariants 1)", wf.Fn.Name)
			tn.WhereFact = nil
		}
	}
	if c.pkg.Info != nil {
		for _, litSig := range c.pkg.Info.Literals {
			checkSig(litSig)
		}
	}
}

func (c *checker) isValidPureTotalFact(fn *Func) bool {
	if fn == nil || fn.Sig == nil {
		return false
	}
	if len(fn.Sig.Results) != 1 || !isBoolean(fn.Sig.Results[0]) {
		return false
	}
	if fn.Sig.Fallible || rowHolds(fn.Sig.Errors) || rowHolds(fn.Sig.Uses) || fn.Sig.Defects {
		return false
	}
	if c.raisesByName(fn) {
		return false
	}
	if !c.pureCallee(fn) {
		return false
	}
	if c.factWritesBorrowParam(fn) {
		return false
	}
	return true
}

func (c *checker) factWritesBorrowParam(fn *Func) bool {
	if fn == nil || fn.Decl == nil || fn.Decl.Body == nil || fn.Pkg == nil || fn.Pkg.Info == nil {
		return false
	}
	borrows := map[*Var]bool{}
	for _, p := range declParams(fn.Pkg.Info, fn.Decl) {
		if p != nil && isPointer(p.Type) {
			borrows[p] = true
		}
	}
	if len(borrows) == 0 {
		return false
	}
	writes := false
	syntax.Inspect(fn.Decl.Body, func(n syntax.Node) bool {
		if writes {
			return false
		}
		switch s := n.(type) {
		case *syntax.AssignStmt:
			for _, lhs := range s.Lhs {
				if v := rootIdentVar(fn.Pkg.Info, lhs); v != nil && borrows[v] {
					writes = true
					return false
				}
			}
		case *syntax.CallExpr:
			ci := fn.Pkg.Info.Calls[s]
			if ci == nil {
				return true
			}
			// Calling a non-fact function with a *T borrow may write it.
			var calleeSig *Signature
			if ci.Func != nil {
				if isFactFunctionSig(ci.Func) && !c.factWritesBorrowParamShallow(ci.Func) {
					return true
				}
				calleeSig = ci.Func.Sig
			} else if ci.Op != nil {
				calleeSig = ci.Op.Sig
			}
			if calleeSig == nil {
				return true
			}
			if ci.Recv != nil && ci.RecvIsParam() {
				if v := rootIdentVar(fn.Pkg.Info, ci.Recv); v != nil && borrows[v] {
					writes = true
					return false
				}
			}
			for i, a := range s.Args {
				pi := i
				if ci.Kind == CallFunc {
					pi = argParam(ci, i)
				}
				if pi >= 0 && pi < len(calleeSig.Params) && isPointer(calleeSig.Params[pi].Type) {
					inner := unparen(a)
					if u, ok := inner.(*syntax.UnaryExpr); ok && u.Op == syntax.AND {
						inner = u.X
					}
					if v := rootIdentVar(fn.Pkg.Info, inner); v != nil && borrows[v] {
						writes = true
						return false
					}
				}
			}
		}
		return true
	})
	return writes
}

func (c *checker) factWritesBorrowParamShallow(fn *Func) bool {
	if fn == nil || fn.Decl == nil || fn.Decl.Body == nil || fn.Pkg == nil || fn.Pkg.Info == nil {
		return false
	}
	borrows := map[*Var]bool{}
	for _, p := range declParams(fn.Pkg.Info, fn.Decl) {
		if p != nil && isPointer(p.Type) {
			borrows[p] = true
		}
	}
	if len(borrows) == 0 {
		return false
	}
	writes := false
	syntax.Inspect(fn.Decl.Body, func(n syntax.Node) bool {
		if writes {
			return false
		}
		if s, ok := n.(*syntax.AssignStmt); ok {
			for _, lhs := range s.Lhs {
				if v := rootIdentVar(fn.Pkg.Info, lhs); v != nil && borrows[v] {
					writes = true
					return false
				}
			}
		}
		return true
	})
	return writes
}

func isFactFunctionSig(fn *Func) bool {
	return fn != nil && fn.Sig != nil && len(fn.Sig.Results) == 1 && isBoolean(fn.Sig.Results[0]) && !fn.Sig.Fallible && !rowHolds(fn.Sig.Errors) && !rowHolds(fn.Sig.Uses) && !fn.Sig.Defects
}

func rootIdentVar(info *Info, x syntax.Expr) *Var {
	for x != nil {
		switch e := unparen(x).(type) {
		case *syntax.Ident:
			v, _ := info.Uses[e].(*Var)
			return v
		case *syntax.SelectorExpr:
			x = e.X
		case *syntax.IndexExpr:
			x = e.X
		case *syntax.StarExpr:
			x = e.X
		default:
			return nil
		}
	}
	return nil
}

func hasNonEmptyConstant(info *Info, x syntax.Expr) (int64, bool) {
	if info == nil || x == nil {
		return 0, false
	}
	v, ok := info.Values[unparen(x)]
	if !ok || v == nil || v.Kind() != constant.Int {
		return 0, false
	}
	n, exact := constant.Int64Val(v)
	return n, exact
}
