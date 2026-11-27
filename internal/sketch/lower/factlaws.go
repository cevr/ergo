package lower

import (
	"fmt"
	"go/constant"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

func factAnchorNode(law *check.Law) syntax.Node {
	if law == nil {
		return nil
	}
	if law.FactPlan != nil {
		if law.FactPlan.Anchor != nil {
			return law.FactPlan.Anchor
		}
		if law.FactPlan.Fn != nil && law.FactPlan.Fn.Decl != nil {
			return law.FactPlan.Fn.Decl
		}
		if law.FactPlan.Record != nil && law.FactPlan.Record.Decl != nil {
			return law.FactPlan.Record.Decl
		}
	}
	return law.Decl
}

func factAnchorName(law *check.Law) syntax.Node {
	if law == nil {
		return nil
	}
	if law.Decl != nil {
		return law.Decl.Name
	}
	if law.FactPlan != nil {
		if law.FactPlan.Fn != nil && law.FactPlan.Fn.Decl != nil {
			return law.FactPlan.Fn.Decl.Name
		}
		if law.FactPlan.Record != nil && law.FactPlan.Record.Decl != nil {
			return law.FactPlan.Record.Decl.Name
		}
		return law.FactPlan.Anchor
	}
	return nil
}

func (l *lowerer) lawSiteNode(law *check.Law) syntax.Node {
	if law != nil && law.Decl != nil {
		return law.Decl
	}
	return factAnchorNode(law)
}

func (l *lowerer) factLawUsesBuilder(law *check.Law) bool {
	if law == nil || law.FactPlan == nil {
		return false
	}
	return law.FactPlan.Kind == check.FactLawRecord || len(law.FactPlan.ArgBuild) > 0
}

func (l *lowerer) factLawIsListedRecord(law *check.Law) bool {
	if law == nil || law.FactPlan == nil {
		return false
	}
	p := law.FactPlan
	return p.Kind == check.FactLawRecord &&
		len(p.ArgBuild) == 1 &&
		len(p.ArgBuild[0].Ctors) == 1 &&
		len(p.ArgBuild[0].Ctors[0].Sig.Params) == 0 &&
		len(p.Boundaries) == 0
}

func (l *lowerer) factLawGenTypes(law *check.Law, f func(check.Type)) {
	p := law.FactPlan
	if p == nil {
		return
	}
	built := map[int]bool{}
	for _, ab := range p.ArgBuild {
		built[ab.ParamIndex] = true
		for _, ct := range ab.Ctors {
			for _, cp := range ct.Sig.Params {
				f(cp.Type)
			}
		}
		for _, bd := range ab.Boundaries {
			for _, bp := range bd.Sig.Params {
				if !factMatchRecordNamed(bp.Type, ab.Record) {
					f(bp.Type)
				}
			}
		}
	}
	for i, v := range law.Params {
		if !built[i] {
			f(v.Type)
		}
	}
}

func (l *lowerer) factLawGenPackages(law *check.Law, add func(*check.Package)) {
	p := law.FactPlan
	if p == nil {
		return
	}
	addFn := func(fn *check.Func) {
		if fn != nil && fn.Pkg != nil {
			add(fn.Pkg)
		}
	}
	addFn(p.Fn)
	addFn(p.Spec.Fn)
	addFn(p.Spec.WhenFn)
	addFn(p.Where.Fn)
	for _, g := range p.Givens {
		addFn(g.Fn)
	}
	for _, ab := range p.ArgBuild {
		if ab.Record != nil && ab.Record.Pkg != nil {
			add(ab.Record.Pkg)
		}
		for _, ct := range ab.Ctors {
			addFn(ct)
		}
		for _, bd := range ab.Boundaries {
			addFn(bd)
		}
	}
}

func factMatchRecordNamed(t check.Type, tn *check.TypeName) bool {
	if ptr, ok := t.(*check.Pointer); ok {
		t = ptr.Elem
	}
	n, ok := t.(*check.Named)
	return ok && factNamedOrigin(n).Obj == tn
}

func factNamedOrigin(n *check.Named) *check.Named {
	if n.Orig != nil {
		return n.Orig
	}
	return n
}

func substFactLowerType(t check.Type, m map[*check.TypeParam]check.Type) check.Type {
	if t == nil || len(m) == 0 {
		return t
	}
	switch t := t.(type) {
	case *check.TypeParam:
		if sub, ok := m[t]; ok {
			return sub
		}
		return t
	case *check.Pointer:
		e := substFactLowerType(t.Elem, m)
		if e == t.Elem {
			return t
		}
		return &check.Pointer{Elem: e}
	case *check.Slice:
		e := substFactLowerType(t.Elem, m)
		if e == t.Elem {
			return t
		}
		return &check.Slice{Elem: e}
	case *check.Array:
		e := substFactLowerType(t.Elem, m)
		if e == t.Elem {
			return t
		}
		return &check.Array{Len: t.Len, Elem: e}
	case *check.Map:
		k := substFactLowerType(t.Key, m)
		e := substFactLowerType(t.Elem, m)
		if k == t.Key && e == t.Elem {
			return t
		}
		return &check.Map{Key: k, Elem: e}
	case *check.Tuple:
		ts := make([]check.Type, len(t.Types))
		changed := false
		for i, el := range t.Types {
			ts[i] = substFactLowerType(el, m)
			if ts[i] != el {
				changed = true
			}
		}
		if !changed {
			return t
		}
		return &check.Tuple{Types: ts}
	case *check.Named:
		if len(t.TArgs) == 0 {
			return t
		}
		args := make([]check.Type, len(t.TArgs))
		changed := false
		for i, a := range t.TArgs {
			args[i] = substFactLowerType(a, m)
			if args[i] != a {
				changed = true
			}
		}
		if !changed {
			return t
		}
		orig := t.Orig
		if orig == nil {
			orig = t
		}
		return &check.Named{Obj: t.Obj, Orig: orig, TArgs: args, TParams: t.TParams}
	}
	return t
}

func substFactLowerSig(sig *check.Signature, targs []check.Type) *check.Signature {
	if sig == nil || len(sig.TParams) == 0 || len(targs) != len(sig.TParams) {
		return sig
	}
	m := make(map[*check.TypeParam]check.Type, len(sig.TParams))
	for i, tp := range sig.TParams {
		m[tp] = targs[i]
	}
	out := *sig
	out.TParams = nil
	out.Params = make([]*check.Var, len(sig.Params))
	for i, p := range sig.Params {
		cp := *p
		cp.Type = substFactLowerType(p.Type, m)
		out.Params[i] = &cp
	}
	out.Results = make([]check.Type, len(sig.Results))
	for i, r := range sig.Results {
		out.Results[i] = substFactLowerType(r, m)
	}
	return &out
}

func (l *lowerer) emitFactCall(fc *funcCtx, fn *check.Func, targs []check.Type, argExprs []string, site syntax.Node) (valVar, errVar string, hasVal bool) {
	sig := substFactLowerSig(fn.Sig, targs)
	var inst *check.Instance
	if len(targs) > 0 {
		inst = &check.Instance{Func: fn, TypeArgs: targs}
	}
	fv := fc.funcValue(fn, sig, site, inst)
	call := fv + "(" + strings.Join(append([]string{fc.env}, argExprs...), ", ") + ")"
	err := fc.temp("err")
	if len(sig.Results) == 1 {
		res := fc.temp("res")
		fc.line(res + ", " + err + " := " + call)
		return res, err, true
	}
	fc.line("_, " + err + " := " + call)
	return "", err, false
}

func (l *lowerer) resolveFactFieldAccess(expr string, t check.Type, fields []string, site syntax.Node) (string, check.Type) {
	curE, curT := expr, t
	for _, fnm := range fields {
		if ptr, ok := curT.(*check.Pointer); ok {
			curT = ptr.Elem
		}
		n, ok := curT.(*check.Named)
		if !ok {
			return curE, curT
		}
		td := l.typeDecl(n.Obj, site)
		goField := td.fieldName[fnm]
		if goField == "" {
			goField = memberName(fnm)
		}
		curE = "(" + curE + ")." + goField
		if st, ok := n.Underlying().(*check.Struct); ok {
			for _, f := range st.Fields {
				if f.Name == fnm {
					curT = f.Type
					break
				}
			}
		}
	}
	return curE, curT
}

func (l *lowerer) factSpecArgExprs(
	fc *funcCtx,
	fs check.FactSpec,
	paramExprs []string,
	paramTypes []check.Type,
	itExpr string,
	itType check.Type,
	freeExprs map[string]string,
	freeTypes map[string]check.Type,
	wildExprs []string,
	wildTypes []check.Type,
	site syntax.Node,
) []string {
	sig := substFactLowerSig(fs.Fn.Sig, fs.TypeArgs)
	out := make([]string, len(fs.Args))
	wildIdx := 0
	for i, a := range fs.Args {
		var base string
		var baseT check.Type
		switch a.Kind {
		case check.FactArgIt:
			base, baseT = itExpr, itType
		case check.FactArgParam:
			if a.Param >= 0 && a.Param < len(paramExprs) {
				base, baseT = paramExprs[a.Param], paramTypes[a.Param]
			}
		case check.FactArgFree:
			base, baseT = freeExprs[a.Free], freeTypes[a.Free]
		case check.FactArgWild:
			if wildIdx < len(wildExprs) {
				base, baseT = wildExprs[wildIdx], wildTypes[wildIdx]
				wildIdx++
			}
		}
		selE, _ := l.resolveFactFieldAccess(base, baseT, a.Fields, site)
		wantPtr := false
		if i < len(sig.Params) {
			_, wantPtr = sig.Params[i].Type.(*check.Pointer)
		}
		if wantPtr {
			addr := fc.temp("addr")
			fc.line(addr + " := " + selE)
			out[i] = "&" + addr
		} else {
			out[i] = selE
		}
	}
	return out
}

func (l *lowerer) emitFactSpecCheck(
	fc *funcCtx,
	fs check.FactSpec,
	paramExprs []string,
	paramTypes []check.Type,
	itExpr string,
	itType check.Type,
	freeExprs map[string]string,
	freeTypes map[string]check.Type,
	wildExprs []string,
	wildTypes []check.Type,
	site syntax.Node,
) (resVar string, errVar string) {
	args := l.factSpecArgExprs(fc, fs, paramExprs, paramTypes, itExpr, itType, freeExprs, freeTypes, wildExprs, wildTypes, site)
	resVar, errVar, _ = l.emitFactCall(fc, fs.Fn, fs.TypeArgs, args, site)
	return resVar, errVar
}

func (l *lowerer) lowerFactWhenExpr(
	fc *funcCtx,
	x syntax.Expr,
	fnParams []*check.Var,
	paramExprs []string,
	paramTypes []check.Type,
	freeExprs map[string]string,
	freeTypes map[string]check.Type,
	site syntax.Node,
) string {
	expr, _ := l.lowerFactWhenVal(fc, x, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
	return expr
}

func (l *lowerer) lowerFactWhenVal(
	fc *funcCtx,
	x syntax.Expr,
	fnParams []*check.Var,
	paramExprs []string,
	paramTypes []check.Type,
	freeExprs map[string]string,
	freeTypes map[string]check.Type,
	site syntax.Node,
) (string, check.Type) {
	u := x
	for {
		if p, ok := u.(*syntax.ParenExpr); ok {
			u = p.X
			continue
		}
		break
	}
	switch e := u.(type) {
	case *syntax.BasicLit:
		switch e.Kind {
		case syntax.INT:
			if v, ok := constant.Int64Val(constant.MakeFromLiteral(e.Value, 0, 0)); ok {
				return strconv.FormatInt(v, 10), check.Typ[check.Int]
			}
			val, _ := strconv.ParseInt(strings.ReplaceAll(e.Value, "_", ""), 0, 64)
			return strconv.FormatInt(val, 10), check.Typ[check.Int]
		case syntax.STRING:
			return e.Value, check.Typ[check.String]
		}
	case *syntax.Ident:
		if e.Name == "true" || e.Name == "false" {
			return e.Name, check.Typ[check.Bool]
		}
		if fe, ok := freeExprs[e.Name]; ok {
			return fe, freeTypes[e.Name]
		}
		for i, pv := range fnParams {
			if pv != nil && pv.Name == e.Name && i < len(paramExprs) {
				return paramExprs[i], paramTypes[i]
			}
		}
	case *syntax.StarExpr:
		return l.lowerFactWhenVal(fc, e.X, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
	case *syntax.SelectorExpr:
		baseE, baseT := l.lowerFactWhenVal(fc, e.X, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
		return l.resolveFactFieldAccess(baseE, baseT, []string{e.Sel.Name}, site)
	case *syntax.CallExpr:
		if id, ok := e.Fun.(*syntax.Ident); ok && id.Name == "len" && len(e.Args) == 1 {
			ae, _ := l.lowerFactWhenVal(fc, e.Args[0], fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
			return "len(" + ae + ")", check.Typ[check.Int]
		}
	case *syntax.UnaryExpr:
		xe, xt := l.lowerFactWhenVal(fc, e.X, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
		switch e.Op {
		case syntax.NOT:
			return "(!(" + xe + "))", check.Typ[check.Bool]
		case syntax.SUB:
			return "(-(" + xe + "))", xt
		case syntax.ADD:
			return "(+(" + xe + "))", xt
		}
	case *syntax.BinaryExpr:
		le, lt := l.lowerFactWhenVal(fc, e.X, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
		re, _ := l.lowerFactWhenVal(fc, e.Y, fnParams, paramExprs, paramTypes, freeExprs, freeTypes, site)
		switch e.Op {
		case syntax.LAND:
			return "((" + le + ") && (" + re + "))", check.Typ[check.Bool]
		case syntax.LOR:
			return "((" + le + ") || (" + re + "))", check.Typ[check.Bool]
		case syntax.EQL:
			return "((" + le + ") == (" + re + "))", check.Typ[check.Bool]
		case syntax.NEQ:
			return "((" + le + ") != (" + re + "))", check.Typ[check.Bool]
		case syntax.LSS:
			return "((" + le + ") < (" + re + "))", check.Typ[check.Bool]
		case syntax.LEQ:
			return "((" + le + ") <= (" + re + "))", check.Typ[check.Bool]
		case syntax.GTR:
			return "((" + le + ") > (" + re + "))", check.Typ[check.Bool]
		case syntax.GEQ:
			return "((" + le + ") >= (" + re + "))", check.Typ[check.Bool]
		case syntax.ADD:
			return "((" + le + ") + (" + re + "))", lt
		case syntax.SUB:
			return "((" + le + ") - (" + re + "))", lt
		}
	}
	return "true", check.Typ[check.Bool]
}

func (l *lowerer) emitBuildRecordViaCtorsAndBounds(
	fc *funcCtx,
	ab check.FactLawRecordArg,
	rExpr string,
	checkAtEach bool,
	where *check.RecordWhereFact,
	site syntax.Node,
) (valVar, okVar, failRet string) {
	recType := (&typeCtx{l: l, site: site}).goType(ab.Record.Type)
	valVar = fc.temp("rec")
	okVar = fc.temp("built")
	fc.line("var " + valVar + " " + recType)
	fc.line(okVar + " := true")
	_ = failRet

	pickCtor := "0"
	if len(ab.Ctors) > 1 {
		pickCtor = rExpr + ".stream.Intn(" + strconv.Itoa(len(ab.Ctors)) + ")"
	}
	fc.line("switch " + pickCtor + " {")
	for ci, ctor := range ab.Ctors {
		fc.line("case " + strconv.Itoa(ci) + ":")
		fc.depth++
		var cargs []string
		for _, cp := range ctor.Sig.Params {
			argV := fc.temp("carg")
			fc.line(argV + " := " + l.genExpr(cp.Type, rExpr, strconv.Itoa(testDepth), fc.scope, site))
			cargs = append(cargs, argV)
		}
		cres, cerr, hasRes := l.emitFactCall(fc, ctor, nil, cargs, site)
		fc.line("if " + cerr + " != nil {")
		fc.line("\t" + okVar + " = false")
		fc.line("} else {")
		fc.depth++
		if hasRes {
			resT := ctor.Sig.Results[0]
			if isOptionType(resT) {
				optW := fc.temp("some")
				fc.line("if " + fc.optionSomeIf(resT, cres, optW, site) + " {")
				fc.line("\t" + valVar + " = " + optW + "." + memberName("Value"))
				fc.line("} else {")
				fc.line("\t" + okVar + " = false")
				fc.line("}")
			} else {
				fc.line(valVar + " = " + cres)
			}
		}
		fc.depth--
		fc.line("}")
		fc.depth--
	}
	fc.line("}")
	fc.line("if !" + okVar + " {")
	fc.line("\treturn true, nil")
	fc.line("}")

	emitWhereCheck := func(vExpr string) {
		if !checkAtEach || where == nil || where.Fn == nil {
			return
		}
		var warg string
		if where.ArgDeref {
			addr := fc.temp("waddr")
			fc.line(addr + " := " + vExpr)
			warg = "&" + addr
		} else {
			warg = vExpr
		}
		wres, werr, _ := l.emitFactCall(fc, where.Fn, where.TypeArgs, []string{warg}, site)
		fc.line("if " + werr + " != nil { return false, " + werr + " }")
		fc.line("if !" + wres + " { return false, nil }")
	}

	emitWhereCheck(valVar)

	if len(ab.Boundaries) > 0 {
		stepsVar := fc.temp("steps")
		fc.line(stepsVar + " := 0")
		fc.line("if " + rExpr + " != nil { " + stepsVar + " = " + rExpr + ".stream.Intn(" + strconv.Itoa(ab.StepCount+1) + ") }")
		si := fc.temp("step")
		fc.line("for " + si + " := 0; " + si + " < " + stepsVar + "; " + si + "++ {")
		fc.depth++
		l.emitBoundaryStep(fc, ab, rExpr, valVar, emitWhereCheck, site)
		fc.depth--
		fc.line("}")
	}
	return valVar, okVar, ""
}

func (l *lowerer) emitBoundaryStep(
	fc *funcCtx,
	ab check.FactLawRecordArg,
	rExpr, valVar string,
	checkWhere func(string),
	site syntax.Node,
) {
	pick := "0"
	if len(ab.Boundaries) > 1 {
		pick = rExpr + ".stream.Intn(" + strconv.Itoa(len(ab.Boundaries)) + ")"
	}
	fc.line("switch " + pick + " {")
	for bi, bd := range ab.Boundaries {
		fc.line("case " + strconv.Itoa(bi) + ":")
		fc.depth++
		var bargs []string
		recPtrVar := ""
		for _, bp := range bd.Sig.Params {
			if ptr, isPtr := bp.Type.(*check.Pointer); isPtr && factMatchRecordNamed(ptr.Elem, ab.Record) {
				pv := fc.temp("recPtr")
				fc.line(pv + " := " + valVar)
				recPtrVar = pv
				bargs = append(bargs, "&"+pv)
			} else if factMatchRecordNamed(bp.Type, ab.Record) {
				bargs = append(bargs, valVar)
			} else {
				argV := fc.temp("barg")
				fc.line(argV + " := " + l.genExpr(bp.Type, rExpr, strconv.Itoa(testDepth), fc.scope, site))
				bargs = append(bargs, argV)
			}
		}
		bres, berr, hasRes := l.emitFactCall(fc, bd, nil, bargs, site)
		if hasRes && (recPtrVar != "" || !factMatchRecordNamed(bd.Sig.Results[0], ab.Record)) {
			fc.line("_ = " + bres)
		}
		fc.line("if " + berr + " != nil {")
		if recPtrVar != "" {
			fc.depth++
			fc.line(valVar + " = " + recPtrVar)
			checkWhere(valVar)
			fc.depth--
		}
		fc.line("} else {")
		fc.depth++
		if recPtrVar != "" {
			fc.line(valVar + " = " + recPtrVar)
			checkWhere(valVar)
		} else if hasRes && factMatchRecordNamed(bd.Sig.Results[0], ab.Record) {
			fc.line(valVar + " = " + bres)
			checkWhere(valVar)
		}
		fc.depth--
		fc.line("}")
		fc.depth--
	}
	fc.line("}")
}

func (l *lowerer) factLawDecl(law *check.Law) {
	p := law.FactPlan
	if p == nil {
		return
	}
	site := l.lawSiteNode(law)
	l.tests.law = law
	defer func() { l.tests.law = nil }()
	anchorName := factAnchorName(law)
	defer l.leave(l.enter(anchorName, law.Pkg))
	sourced := l.isSourced(law.Pkg)
	if !sourced {
		l.info = law.Pkg.Info
	}
	l.bodies++
	scope := newNamer(l.names)
	fc := newFuncCtx(l, scope, sourced)
	fc.site = site
	fc.owner = "law " + l.lawTitle(law)
	fc.env = scope.alloc("env")
	name := l.lawFunc(law)
	fc.depth = 1

	usesBuilder := l.factLawUsesBuilder(law)
	var parts []string
	parts = append(parts, fc.env+" *"+l.env())
	rName := ""
	var goParams []string
	if usesBuilder {
		rName = scope.alloc("r")
		parts = append(parts, rName+" *"+l.helper("Rand"))
	} else {
		for _, v := range law.Params {
			vn := v.Name
			if vn == "_" || vn == "" {
				vn = "p"
			}
			pn := scope.alloc(vn)
			goParams = append(goParams, pn)
			parts = append(parts, pn+" "+fc.goType(v.Type))
		}
	}
	head := "func " + name + "(" + strings.Join(parts, ", ") + ") (bool, error)"

	if p.Kind == check.FactLawRecord {
		ab := p.ArgBuild[0]
		valVar, _, _ := l.emitBuildRecordViaCtorsAndBounds(fc, ab, rName, true, &p.Where, site)
		if len(ab.Boundaries) > 0 {
			checkFinal := func(vExpr string) {
				if p.Where.Fn == nil {
					return
				}
				var warg string
				if p.Where.ArgDeref {
					addr := fc.temp("waddr")
					fc.line(addr + " := " + vExpr)
					warg = "&" + addr
				} else {
					warg = vExpr
				}
				wres, werr, _ := l.emitFactCall(fc, p.Where.Fn, p.Where.TypeArgs, []string{warg}, site)
				fc.line("if " + werr + " != nil { return false, " + werr + " }")
				fc.line("if !" + wres + " { return false, nil }")
			}
			l.emitBoundaryStep(fc, ab, rName, valVar, checkFinal, site)
		}
		fc.line("return true, nil")
	} else {
		fn := p.Fn
		fnSig := substFactLowerSig(fn.Sig, p.TArgs)
		nParams := len(fnSig.Params)
		builtMap := map[int]check.FactLawRecordArg{}
		for _, ab := range p.ArgBuild {
			builtMap[ab.ParamIndex] = ab
		}
		paramExprs := make([]string, nParams)
		paramTypes := make([]check.Type, nParams)
		freeExprs := map[string]string{}
		freeTypes := map[string]check.Type{}
		var wildExprs []string
		var wildTypes []check.Type

		if usesBuilder {
			for i, lp := range law.Params {
				var vExpr string
				if ab, ok := builtMap[i]; ok {
					bv, _, _ := l.emitBuildRecordViaCtorsAndBounds(fc, ab, rName, false, nil, site)
					vExpr = bv
				} else {
					vExpr = fc.temp("arg")
					fc.line(vExpr + " := " + l.genExpr(lp.Type, rName, strconv.Itoa(testDepth), fc.scope, site))
				}
				if i < nParams {
					paramExprs[i] = vExpr
				} else {
					freeExprs[lp.Name] = vExpr
					freeTypes[lp.Name] = lp.Type
					if strings.HasPrefix(lp.Name, "w") {
						wildExprs = append(wildExprs, vExpr)
						wildTypes = append(wildTypes, lp.Type)
					}
				}
			}
		} else {
			for i := 0; i < len(law.Params); i++ {
				if i < nParams {
					paramExprs[i] = goParams[i]
				} else {
					lp := law.Params[i]
					freeExprs[lp.Name] = goParams[i]
					freeTypes[lp.Name] = lp.Type
				}
			}
			if p.Kind == check.FactLawKeeps {
				ftmap := make(map[*check.TypeParam]check.Type, len(p.Spec.Fn.Sig.TParams))
				for idx, tp := range p.Spec.Fn.Sig.TParams {
					if idx < len(p.Spec.TypeArgs) {
						ftmap[tp] = p.Spec.TypeArgs[idx]
					}
				}
				extraIdx := nParams
				seenFree := map[string]bool{}
				for idx, a := range p.Spec.Args {
					switch a.Kind {
					case check.FactArgFree:
						if !seenFree[a.Free] && extraIdx < len(goParams) {
							seenFree[a.Free] = true
							extraIdx++
						}
					case check.FactArgWild:
						if extraIdx < len(goParams) {
							wildExprs = append(wildExprs, goParams[extraIdx])
							wt := substFactLowerType(p.Spec.Fn.Sig.Params[idx].Type, ftmap)
							if ptr, isPtr := wt.(*check.Pointer); isPtr {
								wt = ptr.Elem
							}
							wildTypes = append(wildTypes, wt)
							extraIdx++
						}
					}
				}
			}
		}

		for i := 0; i < nParams; i++ {
			pt := fnSig.Params[i].Type
			if ptr, isPtr := pt.(*check.Pointer); isPtr {
				pt = ptr.Elem
			}
			paramTypes[i] = pt
		}

		// 1. Preconditions (`given`).
		for _, g := range p.Givens {
			gres, gerr := l.emitFactSpecCheck(fc, g, paramExprs, paramTypes, "", nil, freeExprs, freeTypes, wildExprs, wildTypes, site)
			fc.line("if " + gerr + " != nil { return false, " + gerr + " }")
			fc.line("if !" + gres + " { return true, nil }")
		}

		// Collect call arguments (passing `&local` for borrow parameters).
		fnCallArgs := make([]string, nParams)
		callParamLocals := make([]string, nParams)
		for i := 0; i < nParams; i++ {
			lv := fc.temp("p")
			fc.line(lv + " := " + paramExprs[i])
			callParamLocals[i] = lv
			if _, isPtr := fnSig.Params[i].Type.(*check.Pointer); isPtr {
				fnCallArgs[i] = "&" + lv
			} else {
				fnCallArgs[i] = lv
			}
		}

		if p.Kind == check.FactLawKeeps {
			if p.Spec.WhenFn != nil {
				wArgs := make([]string, len(p.Spec.WhenArgs))
				wsig := substFactLowerSig(p.Spec.WhenFn.Sig, p.Spec.WhenTArgs)
				for i, wa := range p.Spec.WhenArgs {
					var base string
					var baseT check.Type
					if wa.Kind == check.FactArgFree {
						base, baseT = freeExprs[wa.Free], freeTypes[wa.Free]
					} else if wa.Param >= 0 && wa.Param < nParams {
						base, baseT = paramExprs[wa.Param], paramTypes[wa.Param]
					}
					selE, _ := l.resolveFactFieldAccess(base, baseT, wa.Fields, site)
					if i < len(wsig.Params) {
						if _, wp := wsig.Params[i].Type.(*check.Pointer); wp {
							ad := fc.temp("wa")
							fc.line(ad + " := " + selE)
							selE = "&" + ad
						}
					}
					wArgs[i] = selE
				}
				wres, werr, _ := l.emitFactCall(fc, p.Spec.WhenFn, p.Spec.WhenTArgs, wArgs, site)
				fc.line("if " + werr + " != nil { return false, " + werr + " }")
				fc.line("if !" + wres + " { return true, nil }")
			} else if p.Spec.WhenExpr != nil {
				wCond := l.lowerFactWhenExpr(fc, p.Spec.WhenExpr, fnSig.Params, paramExprs, paramTypes, freeExprs, freeTypes, site)
				fc.line("if !(" + wCond + ") { return true, nil }")
			}

			preRes, preErr := l.emitFactSpecCheck(fc, p.Spec, paramExprs, paramTypes, "", nil, freeExprs, freeTypes, wildExprs, wildTypes, site)
			fc.line("if " + preErr + " != nil { return false, " + preErr + " }")
			fc.line("if !" + preRes + " { return true, nil }")

			fnRes, fnErr, hasFnRes := l.emitFactCall(fc, fn, p.TArgs, fnCallArgs, site)
			if hasFnRes {
				fc.line("_ = " + fnRes)
			}
			fc.line("_ = " + fnErr)

			postRes, postErr := l.emitFactSpecCheck(fc, p.Spec, callParamLocals, paramTypes, "", nil, freeExprs, freeTypes, wildExprs, wildTypes, site)
			fc.line("if " + postErr + " != nil { return false, " + postErr + " }")
			fc.line("return " + postRes + ", nil")
		} else {
			// FactLawGives
			fnRes, fnErr, hasRes := l.emitFactCall(fc, fn, p.TArgs, fnCallArgs, site)
			fc.line("if " + fnErr + " != nil { return true, nil }")
			var itExpr string
			var itType check.Type
			if hasRes {
				resT := fnSig.Results[0]
				if isOptionType(resT) {
					optW := fc.temp("some")
					itVar := fc.temp("it")
					someTyp, _ := optionVariants(resT, site)
					var payloadT check.Type
					if st, ok := someTyp.(*check.Named).Underlying().(*check.Struct); ok && len(st.Fields) > 0 {
						payloadT = st.Fields[0].Type
					}
					if payloadT != nil {
						fc.line("var " + itVar + " " + fc.goType(payloadT))
						fc.line("if " + fc.optionSomeIf(resT, fnRes, optW, site) + " {")
						fc.line("\t" + itVar + " = " + optW + "." + memberName("Value"))
						fc.line("} else {")
						fc.line("\treturn true, nil")
						fc.line("}")
						itExpr, itType = itVar, payloadT
					}
				} else {
					itExpr, itType = fnRes, resT
				}
			}
			gRes, gErr := l.emitFactSpecCheck(fc, p.Spec, callParamLocals, paramTypes, itExpr, itType, freeExprs, freeTypes, wildExprs, wildTypes, site)
			fc.line("if " + gErr + " != nil { return false, " + gErr + " }")
			fc.line("return " + gRes + ", nil")
		}
	}

	l.user.WriteString(head + " {\n")
	l.user.WriteString(fc.out.String())
	l.user.WriteString("}\n\n")
}

func (l *lowerer) factLawRuns(b *strings.Builder, law *check.Law, scope *namer, env, seed, failed string) bool {
	if !l.factLawUsesBuilder(law) {
		return false
	}
	fmtPkg, conv := l.helper("fmt"), l.helper("strconv")
	label := "law " + l.lawTitle(law)
	site := l.lawSiteNode(law)
	at := strconv.Quote(l.siteText(site))
	callee := l.lawFunc(law)

	b.WriteString("\tif !" + l.helper("CachedRun") + "(" + strconv.Quote(label) + ") {\n")
	l.skippable(b, func() {
		inner := newNamer(scope)
		e, held, err := inner.alloc("e"), inner.alloc("held"), inner.alloc("err")
		if l.factLawIsListedRecord(law) {
			ok := inner.alloc("ok")
			replay := l.replayLine(law, `""`)
			body := e + " := *" + env + "; " + held + ", " + err + " := " + callee + "(&" + e + ", nil); if " + err + " != nil { return " + err + " }; if !" + held + " { " + l.helper("Refuted") + "(" + at + ") }; return nil"
			b.WriteString("\t\t" + ok + " := " + l.helper("Case") + "(" + taskOf(env) + ", " + strconv.Quote(label) + ", " + at + ", func() error { " + body + " })\n")
			b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+label+" (proved: 1 case)") + ")\n")
			b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n\t\t\t" + replay + "\n\t\t}\n")
			b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(label) + ", nil, \"\")\n")
			return
		}
		r, ok, i, drawFn, extra := inner.alloc("r"), inner.alloc("ok"), inner.alloc("i"), inner.alloc("draw"), inner.alloc("extra")
		name := strconv.Quote(label) + ", " + at
		cases := testCases
		b.WriteString("\t\t" + r + " := " + l.helper("NewRand") + "(" + seed + ", " + strconv.Quote(label) + ")\n")
		b.WriteString("\t\t" + r + ".env = " + env + "\n")
		b.WriteString("\t\t" + i + " := 0\n")
		b.WriteString("\t\t" + drawFn + " := func() (func() string, func() error) {\n")
		shown := strconv.Quote("case ") + " + " + conv + ".Itoa(" + i + ") + " + strconv.Quote(" of "+strconv.Itoa(cases)+", seed ") + " + " + conv + ".FormatUint(" + seed + ", 10) + " + strconv.Quote(", size ") + " + " + conv + ".Itoa(" + i + " / 4)"
		body := e + " := *" + env + "; " + held + ", " + err + " := " + callee + "(&" + e + ", " + r + "); if " + err + " != nil { return " + err + " }; if !" + held + " { " + l.helper("Refuted") + "(" + at + ") }; return nil"
		b.WriteString("\t\t\treturn func() string { return " + shown + " }, func() error { " + body + " }\n\t\t}\n")
		b.WriteString("\t\t" + ok + ", " + extra + " := " + l.helper("ReplayStored") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\tif !" + l.helper("PruneTapes") + " {\n")
		b.WriteString("\t\t\tfor " + i + " = 1; " + ok + " && " + i + " <= " + strconv.Itoa(cases) + "; " + i + "++ {\n")
		b.WriteString("\t\t\t\t" + r + ".start(" + i + ")\n")
		b.WriteString("\t\t\t\t" + ok + " = " + l.helper("Prop") + "(" + taskOf(env) + ", " + name + ", " + r + ", " + drawFn + ")\n")
		b.WriteString("\t\t\t}\n\t\t}\n")
		okLine := strconv.Quote(fmt.Sprintf("ok %s (%d cases", label, cases)) + " + " + l.helper("ExtraNote") + "(" + extra + ") + \")\""
		b.WriteString("\t\tif " + ok + " {\n\t\t\t" + fmtPkg + ".Println(" + okLine + ")\n")
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
		b.WriteString("\t\t\t" + l.replayLine(law, strconv.Quote("--seed ")+" + "+conv+".FormatUint("+seed+", 10)") + "\n\t\t}\n")
		b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(label) + ", " + r + ", \"\")\n")
	})
	b.WriteString("\t}\n")
	return true
}
