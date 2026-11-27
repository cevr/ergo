package eval

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketch/testplan"
	"ergo.local/prototype/runtime/testgen"
)

func factLawAnchor(law *check.Law) (syntax.Decl, syntax.Pos) {
	p := law.FactPlan
	if p == nil {
		return nil, syntax.NoPos
	}
	var decl syntax.Decl
	if p.Fn != nil && p.Fn.Decl != nil {
		decl = p.Fn.Decl
	} else if p.Record != nil && p.Record.Decl != nil {
		decl = p.Record.Decl
	}
	pos := syntax.NoPos
	if p.Anchor != nil {
		pos = p.Anchor.Pos()
	} else if decl != nil {
		pos = decl.Pos()
	}
	return decl, pos
}

func (in *interp) runFactLaw(law *check.Law, res Result) (out Result) {
	out = res
	decl, pos := factLawAnchor(law)
	site := in.site(law.Pkg, decl, pos)
	out.Site = site
	p := law.FactPlan
	if law.Unrun != "" {
		out.Status, out.Reason = Skipped, law.Unrun
		return out
	}
	fr := in.newFrame(law.Pkg, decl)
	pre := preflight{in: in, seen: map[syntax.Node]bool{}}
	checkCallable := func(fn *check.Func) string {
		if fn == nil {
			return ""
		}
		return pre.function(fr, fn)
	}
	if p.Fn != nil {
		if why := checkCallable(p.Fn); why != "" {
			out.Status, out.Reason = Skipped, why
			return out
		}
	}
	if p.Spec.Fn != nil {
		if why := checkCallable(p.Spec.Fn); why != "" {
			out.Status, out.Reason = Skipped, why
			return out
		}
	}
	if p.Spec.WhenFn != nil {
		if why := checkCallable(p.Spec.WhenFn); why != "" {
			out.Status, out.Reason = Skipped, why
			return out
		}
	}
	if p.Where.Fn != nil {
		if why := checkCallable(p.Where.Fn); why != "" {
			out.Status, out.Reason = Skipped, why
			return out
		}
	}
	for _, g := range p.Givens {
		if why := checkCallable(g.Fn); why != "" {
			out.Status, out.Reason = Skipped, why
			return out
		}
	}
	for _, ab := range p.ArgBuild {
		for _, ct := range ab.Ctors {
			if why := checkCallable(ct); why != "" {
				out.Status, out.Reason = Skipped, why
				return out
			}
		}
		for _, bd := range ab.Boundaries {
			if why := checkCallable(bd); why != "" {
				out.Status, out.Reason = Skipped, why
				return out
			}
		}
	}

	builtMap := map[int]check.FactLawRecordArg{}
	for _, ab := range p.ArgBuild {
		builtMap[ab.ParamIndex] = ab
	}

	// Build testplan for non-built parameters when Kind != FactLawRecord.
	var plan testplan.Plan
	if p.Kind != check.FactLawRecord && len(p.ArgBuild) == 0 {
		plan = testplan.Law(law, nil)
		if plan.Reason != "" {
			out.Status, out.Reason = Skipped, plan.Reason
			return out
		}
		for _, input := range plan.Inputs {
			if why := pre.generator(fr, input.Type, nil, map[check.Type]bool{}); why != "" {
				out.Status, out.Reason = Skipped, why
				return out
			}
		}
	} else {
		plan = testplan.Plan{Count: testplan.Cases, Listed: false}
		if p.Kind == check.FactLawRecord && len(p.ArgBuild) == 1 && len(p.ArgBuild[0].Ctors) == 1 && len(p.ArgBuild[0].Ctors[0].Sig.Params) == 0 && len(p.Boundaries) == 0 {
			plan = testplan.Plan{Count: 1, Listed: true}
		}
		for i, v := range law.Params {
			if _, ok := builtMap[i]; ok {
				continue
			}
			if why := pre.generator(fr, v.Type, nil, map[check.Type]bool{}); why != "" {
				out.Status, out.Reason = Skipped, why
				return out
			}
		}
	}

	start := in.steps
	out.TotalCases = plan.Count
	defer func() {
		if r := recover(); r != nil {
			ab, ok := r.(*abrupt)
			if !ok {
				panic(r)
			}
			out.Status, out.Reason, out.Site = statusOf(ab), ab.msg, site
		}
		out.Steps = in.steps - start
		if out.Status != Passed {
			out.Evidence = ""
		}
	}()

	in.casesBudget(plan.Count)
	r := testgen.New(in.budget.Seed, res.Name)
	r.Charge = func(n int64) { mustCharge(in, fr, n) }

	if plan.Listed {
		out.Evidence, out.form = "proved", formListed
	} else {
		out.Evidence, out.Seed, out.form = "tested", in.budget.Seed, formDrawn
	}

	for k := 0; k < plan.Count; k++ {
		out.Case = k + 1
		out.Cases = k + 1
		mustCharge(in, fr, 1)
		if !plan.Listed {
			r.Start(k)
		}
		in.resetCaseEv()
		cf := in.newFrame(law.Pkg, decl)
		var listed []testplan.Value
		if plan.Listed && k < len(plan.Lists) {
			listed = plan.At(k)
		}

		var badReason string
		var failArgs []Argument
		var ab *abrupt
		if p.Kind == check.FactLawRecord {
			badReason, failArgs, ab = in.runRecordInvariantCase(cf, r, p)
		} else {
			badReason, failArgs, ab = in.runFnFactCase(cf, r, law, p, plan, builtMap, listed)
		}
		if ab != nil {
			out.Status, out.Reason, out.Site = statusOf(ab), ab.msg, site
			if ab.kind == ctlDefect {
				out.Status = Defect
				out.Message = defectMessage
				return out
			}
			return out
		}
		if badReason != "" {
			out.Status = Refuted
			out.Reason = badReason
			out.Arguments = failArgs
			out.Message = fmt.Sprintf("law refuted at %s:%d:%d: %s", site.File, site.Line, site.Column, badReason)
			return out
		}
	}
	out.Status = Passed
	return out
}

func (in *interp) evalFactCall(cf *frame, fn *check.Func, targs []check.Type, args []Value) (Value, *abrupt) {
	if fn.Decl != nil && fn.Decl.Extern != nil && fn.Decl.Body == nil {
		// Built-in or pure std extern handled via normal call path
		return in.call(cf, nil, fn, targs, args)
	}
	return in.call(cf, nil, fn, targs, args)
}

func (in *interp) runRecordInvariantCase(cf *frame, r *testgen.Stream, p *check.FactLawPlan) (string, []Argument, *abrupt) {
	abBuild := p.ArgBuild[0]
	val, builtOK, ctorFail, ab := in.buildRecordViaCtorsAndBounds(cf, r, abBuild, true, &p.Where)
	if ab != nil {
		return "", nil, ab
	}
	if ctorFail != "" {
		return ctorFail, nil, nil
	}
	if !builtOK {
		return "", nil, nil
	}
	// Extra boundary step check including failure exits
	if len(abBuild.Boundaries) > 0 {
		bd := abBuild.Boundaries[r.Intn(len(abBuild.Boundaries))]
		var args []Value
		var recSlot *slot
		for _, param := range bd.Sig.Params {
			if ptr, ok := param.Type.(*check.Pointer); ok && matchRecordNamed(ptr.Elem, p.Record) {
				recSlot = &slot{v: val}
				args = append(args, &ptrV{root: recSlot})
			} else if matchRecordNamed(param.Type, p.Record) {
				args = append(args, val)
			} else {
				args = append(args, in.generate(cf, r, param.Type, testplan.Depth, nil))
			}
		}
		ret, cab := in.call(cf, nil, bd, nil, args)
		if cab != nil {
			if cab.kind != ctlFail && cab.kind != ctlEscape {
				return "", nil, cab
			}
			// Typed failure exit: borrow writes persist, so Where MUST still hold!
			if recSlot != nil {
				ok, wab := in.checkRecordWhereVal(cf, p.Where, recSlot.v)
				if wab != nil {
					return "", nil, wab
				}
				if !ok {
					return fmt.Sprintf("boundary %s broke invariant %s on failure exit", bd.Name, p.Where.Fn.Name), nil, nil
				}
			}
			return "", nil, nil
		}
		if recSlot != nil {
			ok, wab := in.checkRecordWhereVal(cf, p.Where, recSlot.v)
			if wab != nil {
				return "", nil, wab
			}
			if !ok {
				return fmt.Sprintf("boundary %s broke invariant %s", bd.Name, p.Where.Fn.Name), nil, nil
			}
		}
		for _, rType := range bd.Sig.Results {
			if matchRecordNamed(rType, p.Record) {
				ok, wab := in.checkRecordWhereVal(cf, p.Where, ret)
				if wab != nil {
					return "", nil, wab
				}
				if !ok {
					return fmt.Sprintf("boundary %s returned a value breaking %s", bd.Name, p.Where.Fn.Name), nil, nil
				}
			}
		}
	}
	return "", nil, nil
}

func matchRecordNamed(t check.Type, tn *check.TypeName) bool {
	if ptr, ok := t.(*check.Pointer); ok {
		t = ptr.Elem
	}
	n, ok := t.(*check.Named)
	if !ok {
		return false
	}
	orig := n
	if orig.Orig != nil {
		orig = orig.Orig
	}
	return orig.Obj == tn
}

func (in *interp) buildRecordViaCtorsAndBounds(cf *frame, r *testgen.Stream, recArg check.FactLawRecordArg, checkAtEach bool, where *check.RecordWhereFact) (Value, bool, string, *abrupt) {
	if len(recArg.Ctors) == 0 {
		return nil, false, "", nil
	}
	ctor := recArg.Ctors[r.Intn(len(recArg.Ctors))]
	var cargs []Value
	for _, param := range ctor.Sig.Params {
		cargs = append(cargs, in.generate(cf, r, param.Type, testplan.Depth, nil))
	}
	val, ab := in.call(cf, nil, ctor, nil, cargs)
	if ab != nil {
		if ab.kind == ctlFail || ab.kind == ctlEscape {
			return nil, false, "", nil
		}
		return nil, false, "", ab
	}
	if len(ctor.Sig.Results) == 1 {
		if payload, some, isOpt := unwrapOptionValue(ctor.Sig.Results[0], val); isOpt {
			if !some {
				return nil, false, "", nil
			}
			val = payload
		}
	}
	if checkAtEach && where != nil && where.Fn != nil {
		ok, wab := in.checkRecordWhereVal(cf, *where, val)
		if wab != nil {
			return nil, false, "", wab
		}
		if !ok {
			return val, false, fmt.Sprintf("constructor %s broke invariant %s", ctor.Name, where.Fn.Name), nil
		}
	}
	steps := r.Intn(recArg.StepCount + 1)
	for s := 0; s < steps && len(recArg.Boundaries) > 0; s++ {
		bd := recArg.Boundaries[r.Intn(len(recArg.Boundaries))]
		var args []Value
		var recSlot *slot
		for _, param := range bd.Sig.Params {
			if ptr, ok := param.Type.(*check.Pointer); ok && matchRecordNamed(ptr.Elem, recArg.Record) {
				recSlot = &slot{v: val}
				args = append(args, &ptrV{root: recSlot})
			} else if matchRecordNamed(param.Type, recArg.Record) {
				args = append(args, val)
			} else {
				args = append(args, in.generate(cf, r, param.Type, testplan.Depth, nil))
			}
		}
		ret, bab := in.call(cf, nil, bd, nil, args)
		if bab != nil {
			if bab.kind == ctlFail || bab.kind == ctlEscape {
				if recSlot != nil {
					val = recSlot.v
					if checkAtEach && where != nil && where.Fn != nil {
						ok, wab := in.checkRecordWhereVal(cf, *where, val)
						if wab != nil {
							return nil, false, "", wab
						}
						if !ok {
							return val, false, fmt.Sprintf("boundary %s broke invariant %s on failure exit", bd.Name, where.Fn.Name), nil
						}
					}
				}
				continue
			}
			return nil, false, "", bab
		}
		if recSlot != nil {
			val = recSlot.v
		} else if len(bd.Sig.Results) == 1 && matchRecordNamed(bd.Sig.Results[0], recArg.Record) {
			val = ret
		}
		if checkAtEach && where != nil && where.Fn != nil {
			ok, wab := in.checkRecordWhereVal(cf, *where, val)
			if wab != nil {
				return nil, false, "", wab
			}
			if !ok {
				return val, false, fmt.Sprintf("boundary %s broke invariant %s", bd.Name, where.Fn.Name), nil
			}
		}
	}
	return val, true, "", nil
}

func (in *interp) checkRecordWhereVal(cf *frame, where check.RecordWhereFact, val Value) (bool, *abrupt) {
	arg := val
	if where.ArgDeref {
		arg = &ptrV{root: &slot{v: val}}
	}
	res, ab := in.call(cf, nil, where.Fn, where.TypeArgs, []Value{arg})
	if ab != nil {
		return false, ab
	}
	return truth(res), nil
}

func (in *interp) runFnFactCase(
	cf *frame,
	r *testgen.Stream,
	law *check.Law,
	p *check.FactLawPlan,
	plan testplan.Plan,
	builtMap map[int]check.FactLawRecordArg,
	listed []testplan.Value,
) (string, []Argument, *abrupt) {
	fn := p.Fn
	nParams := len(fn.Sig.Params)
	drawn := make([]Value, len(law.Params))
	slots := make([]*slot, nParams)
	callArgs := make([]Value, nParams)
	valArgs := make([]Value, nParams)

	listIdx := 0
	for i, lp := range law.Params {
		var v Value
		if ab, ok := builtMap[i]; ok {
			builtVal, okBuilt, _, cab := in.buildRecordViaCtorsAndBounds(cf, r, ab, false, nil)
			if cab != nil {
				return "", nil, cab
			}
			if !okBuilt {
				return "", nil, nil
			}
			v = builtVal
		} else if plan.Listed && listIdx < len(listed) {
			v = in.listValue(cf, listed[listIdx])
			listIdx++
		} else {
			v = testplan.Tie(plan, r, i, drawn, func() Value {
				return in.generate(cf, r, lp.Type, testplan.Depth, nil)
			})
		}
		drawn[i] = v
		if i < nParams {
			valArgs[i] = v
			if _, isPtr := fn.Sig.Params[i].Type.(*check.Pointer); isPtr {
				s := &slot{v: v}
				slots[i] = s
				callArgs[i] = &ptrV{root: s}
			} else {
				callArgs[i] = v
			}
		}
	}

	makeShows := func() []Argument {
		out := make([]Argument, len(law.Params))
		for i, lp := range law.Params {
			out[i] = Argument{Name: lp.Name, Value: in.argument(cf, lp.Type, drawn[i])}
		}
		return out
	}

	// Check preconditions (`given`)
	for _, g := range p.Givens {
		ok, ab := in.evalFactSpecVal(cf, g, valArgs, nil, nil, nil)
		if ab != nil {
			return "", nil, ab
		}
		if !ok {
			return "", nil, nil
		}
	}

	freeVals := map[string]Value{}
	var wildVals []Value
	if p.Kind == check.FactLawKeeps {
		extraVals := drawn[nParams:]
		extraIdx := 0
		seenFree := map[string]bool{}
		for _, a := range p.Spec.Args {
			if a.Kind == check.FactArgFree && !seenFree[a.Free] {
				seenFree[a.Free] = true
				if extraIdx < len(extraVals) {
					freeVals[a.Free] = extraVals[extraIdx]
					extraIdx++
				}
			} else if a.Kind == check.FactArgWild {
				if extraIdx < len(extraVals) {
					wildVals = append(wildVals, extraVals[extraIdx])
					extraIdx++
				}
			}
		}
		if p.Spec.WhenFn != nil || p.Spec.WhenExpr != nil {
			whenOK, ab := in.evalWhenCondition(cf, p.Spec, fn.Sig.Params, valArgs, freeVals)
			if ab != nil {
				return "", nil, ab
			}
			if !whenOK {
				return "", nil, nil
			}
		}
		preOK, ab := in.evalFactSpecVal(cf, p.Spec, valArgs, freeVals, wildVals, nil)
		if ab != nil {
			return "", nil, ab
		}
		if !preOK {
			return "", nil, nil
		}
		_, cab := in.call(cf, nil, fn, p.TArgs, callArgs)
		if cab != nil && cab.kind != ctlFail && cab.kind != ctlEscape {
			return "", nil, cab
		}
		postVals := make([]Value, nParams)
		for i := range postVals {
			if slots[i] != nil {
				postVals[i] = slots[i].v
			} else {
				postVals[i] = valArgs[i]
			}
		}
		postOK, pab := in.evalFactSpecVal(cf, p.Spec, postVals, freeVals, wildVals, nil)
		if pab != nil {
			return "", nil, pab
		}
		if !postOK {
			return fmt.Sprintf("%s did not preserve %s", fn.Name, p.Spec.Fn.Name), makeShows(), nil
		}
		return "", nil, nil
	}

	// FactLawGives: evaluate Fn, unwrap Option/Some, check Spec on success
	retVal, cab := in.call(cf, nil, fn, p.TArgs, callArgs)
	if cab != nil {
		if cab.kind == ctlFail || cab.kind == ctlEscape {
			return "", nil, nil
		}
		return "", nil, cab
	}
	var itVal Value = retVal
	if len(fn.Sig.Results) == 1 {
		if payload, some, isOpt := unwrapOptionValue(fn.Sig.Results[0], retVal); isOpt {
			if !some {
				return "", nil, nil
			}
			itVal = payload
		}
	}
	postVals := make([]Value, nParams)
	for i := range postVals {
		if slots[i] != nil {
			postVals[i] = slots[i].v
		} else {
			postVals[i] = valArgs[i]
		}
	}
	okGives, gab := in.evalFactSpecVal(cf, p.Spec, postVals, nil, nil, itVal)
	if gab != nil {
		return "", nil, gab
	}
	if !okGives {
		return fmt.Sprintf("%s failed postcondition %s", fn.Name, p.Spec.Fn.Name), makeShows(), nil
	}
	return "", nil, nil
}

func (in *interp) evalFactSpecVal(cf *frame, fs check.FactSpec, paramVals []Value, freeVals map[string]Value, wildVals []Value, itVal Value) (bool, *abrupt) {
	fargs := make([]Value, len(fs.Args))
	wildIdx := 0
	for i, a := range fs.Args {
		var base Value
		var wantPtr bool
		if i < len(fs.Fn.Sig.Params) {
			_, wantPtr = fs.Fn.Sig.Params[i].Type.(*check.Pointer)
		}
		switch a.Kind {
		case check.FactArgIt:
			base = itVal
		case check.FactArgParam:
			if a.Param >= 0 && a.Param < len(paramVals) {
				base = paramVals[a.Param]
			}
		case check.FactArgFree:
			base = freeVals[a.Free]
		case check.FactArgWild:
			if wildIdx < len(wildVals) {
				base = wildVals[wildIdx]
				wildIdx++
			}
		}
		val := selectRecordFields(base, a.Fields)
		if wantPtr {
			fargs[i] = &ptrV{root: &slot{v: val}}
		} else {
			fargs[i] = val
		}
	}
	res, ab := in.call(cf, nil, fs.Fn, fs.TypeArgs, fargs)
	if ab != nil {
		return false, ab
	}
	return truth(res), nil
}

func (in *interp) evalWhenCondition(cf *frame, fs check.FactSpec, params []*check.Var, paramVals []Value, freeVals map[string]Value) (bool, *abrupt) {
	if fs.WhenFn != nil {
		wargs := make([]Value, len(fs.WhenArgs))
		for i, wa := range fs.WhenArgs {
			var v Value
			switch wa.Kind {
			case check.FactArgFree:
				v = freeVals[wa.Free]
			case check.FactArgParam:
				if wa.Param >= 0 && wa.Param < len(paramVals) {
					v = selectRecordFields(paramVals[wa.Param], wa.Fields)
				}
			}
			if i < len(fs.WhenFn.Sig.Params) {
				if _, isPtr := fs.WhenFn.Sig.Params[i].Type.(*check.Pointer); isPtr {
					v = &ptrV{root: &slot{v: v}}
				}
			}
			wargs[i] = v
		}
		res, ab := in.call(cf, nil, fs.WhenFn, fs.WhenTArgs, wargs)
		if ab != nil {
			return false, ab
		}
		return truth(res), nil
	}
	val, ab := in.evalSimpleWhenExpr(fs.WhenExpr, params, paramVals, freeVals)
	if ab != nil {
		return false, ab
	}
	return truth(val), nil
}

func (in *interp) evalSimpleWhenExpr(x syntax.Expr, params []*check.Var, paramVals []Value, freeVals map[string]Value) (Value, *abrupt) {
	switch n := unparen(x).(type) {
	case *syntax.Ident:
		if n.Name == "true" {
			return true, nil
		}
		if n.Name == "false" {
			return false, nil
		}
		if fv, ok := freeVals[n.Name]; ok {
			return fv, nil
		}
		for i, pv := range params {
			if pv != nil && pv.Name == n.Name && i < len(paramVals) {
				return paramVals[i], nil
			}
		}
	case *syntax.BasicLit:
		if n.Kind == syntax.INT {
			v, _ := strconv.ParseInt(strings.ReplaceAll(n.Value, "_", ""), 0, 64)
			return v, nil
		}
		if n.Kind == syntax.STRING {
			u, _ := strconv.Unquote(n.Value)
			return u, nil
		}
	case *syntax.SelectorExpr:
		base, ab := in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
		if ab != nil {
			return nil, ab
		}
		return selectRecordFields(base, []string{n.Sel.Name}), nil
	case *syntax.StarExpr:
		return in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
	case *syntax.CallExpr:
		if id, ok := unparen(n.Fun).(*syntax.Ident); ok && id.Name == "len" && len(n.Args) == 1 {
			v, ab := in.evalSimpleWhenExpr(n.Args[0], params, paramVals, freeVals)
			if ab != nil {
				return nil, ab
			}
			switch sv := v.(type) {
			case string:
				return int64(len(sv)), nil
			case sliceV:
				return int64(sv.n), nil
			case *sliceV:
				return int64(sv.n), nil
			}
		}
	case *syntax.UnaryExpr:
		v, ab := in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
		if ab != nil {
			return nil, ab
		}
		switch n.Op {
		case syntax.NOT:
			return !truth(v), nil
		case syntax.SUB:
			if i, ok := asInt64Val(v); ok {
				return -i, nil
			}
		case syntax.ADD:
			return v, nil
		}
	case *syntax.BinaryExpr:
		switch n.Op {
		case syntax.LAND:
			lv, ab := in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
			if ab != nil || !truth(lv) {
				return false, ab
			}
			rv, ab := in.evalSimpleWhenExpr(n.Y, params, paramVals, freeVals)
			if ab != nil {
				return false, ab
			}
			return truth(rv), nil
		case syntax.LOR:
			lv, ab := in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
			if ab != nil {
				return false, ab
			}
			if truth(lv) {
				return true, nil
			}
			rv, ab := in.evalSimpleWhenExpr(n.Y, params, paramVals, freeVals)
			if ab != nil {
				return false, ab
			}
			return truth(rv), nil
		}
		lv, ab := in.evalSimpleWhenExpr(n.X, params, paramVals, freeVals)
		if ab != nil {
			return nil, ab
		}
		rv, ab := in.evalSimpleWhenExpr(n.Y, params, paramVals, freeVals)
		if ab != nil {
			return nil, ab
		}
		switch n.Op {
		case syntax.ADD:
			li, _ := asInt64Val(lv)
			ri, _ := asInt64Val(rv)
			return li + ri, nil
		case syntax.SUB:
			li, _ := asInt64Val(lv)
			ri, _ := asInt64Val(rv)
			return li - ri, nil
		case syntax.EQL:
			return factValEqual(lv, rv), nil
		case syntax.NEQ:
			return !factValEqual(lv, rv), nil
		case syntax.LSS, syntax.LEQ, syntax.GTR, syntax.GEQ:
			return factValCmp(n.Op, lv, rv), nil
		}
	}
	return false, nil
}

func factValEqual(a, b Value) bool {
	if ai, ok1 := asInt64Val(a); ok1 {
		if bi, ok2 := asInt64Val(b); ok2 {
			return ai == bi
		}
	}
	eq, _ := equal(a, b, func(int64) bool { return true })
	return eq
}

func factValCmp(op syntax.Token, a, b Value) bool {
	if ai, ok1 := asInt64Val(a); ok1 {
		if bi, ok2 := asInt64Val(b); ok2 {
			switch op {
			case syntax.LSS:
				return ai < bi
			case syntax.LEQ:
				return ai <= bi
			case syntax.GTR:
				return ai > bi
			case syntax.GEQ:
				return ai >= bi
			}
		}
	}
	if as, ok1 := a.(string); ok1 {
		if bs, ok2 := b.(string); ok2 {
			switch op {
			case syntax.LSS:
				return as < bs
			case syntax.LEQ:
				return as <= bs
			case syntax.GTR:
				return as > bs
			case syntax.GEQ:
				return as >= bs
			}
		}
	}
	return false
}

func asInt64Val(v Value) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int32:
		return int64(x), true
	case int16:
		return int64(x), true
	case int8:
		return int64(x), true
	case uint64:
		if x <= math.MaxInt64 {
			return int64(x), true
		}
	case uint32:
		return int64(x), true
	case uint16:
		return int64(x), true
	case uint8:
		return int64(x), true
	}
	return 0, false
}

func selectRecordFields(base Value, fields []string) Value {
	cur := base
	for _, fname := range fields {
		if pv, ok := cur.(*ptrV); ok && pv.root != nil {
			cur = pv.root.v
		}
		rec, ok := cur.(*record)
		if !ok || rec == nil || rec.t == nil {
			return cur
		}
		st, ok := rec.t.Underlying().(*check.Struct)
		if !ok {
			return cur
		}
		found := false
		for i, f := range st.Fields {
			if f.Name == fname && i < len(rec.fields) {
				cur = rec.fields[i]
				found = true
				break
			}
		}
		if !found {
			return cur
		}
	}
	return cur
}

func unwrapOptionValue(t check.Type, v Value) (Value, bool, bool) {
	n, ok := t.(*check.Named)
	if !ok {
		return nil, false, false
	}
	orig := n
	if orig.Orig != nil {
		orig = orig.Orig
	}
	obj := orig.Obj
	if obj == nil || obj.Pkg == nil || obj.Name != "Option" {
		return nil, false, false
	}
	if obj.Pkg.Path != "option" && obj.Pkg.Path != stdlib.PreludePath {
		return nil, false, false
	}
	rec, ok := v.(*record)
	if !ok || rec == nil || rec.t == nil || rec.t.Obj == nil {
		return nil, false, true
	}
	if rec.t.Obj.Name == "Some" && len(rec.fields) > 0 {
		return rec.fields[0], true, true
	}
	return nil, false, true
}
