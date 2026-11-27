package check

import (
	"fmt"

	"ergo.local/prototype/internal/sketch/syntax"
)

func (c *checker) deriveFactLaws() {
	usedNames := map[string]bool{}
	for _, l := range c.pkg.Laws {
		usedNames[l.Name] = true
	}
	for _, t := range c.tests.all {
		usedNames[t.Name] = true
	}
	uniqueName := func(base string) string {
		if !usedNames[base] {
			usedNames[base] = true
			return base
		}
		for i := 2; ; i++ {
			cand := fmt.Sprintf("%s%d", base, i)
			if !usedNames[cand] {
				usedNames[cand] = true
				return cand
			}
		}
	}

	// 1. Derived laws from `gives` and `keeps` on package functions.
	for _, fn := range c.funcs {
		if fn.Pkg != c.pkg || fn.Sig == nil || fn.Name == "main" {
			continue
		}
		var facts []FactSpec
		for _, fs := range fn.Sig.Facts {
			if (fs.Kind == syntax.FactGives || fs.Kind == syntax.FactKeeps) && !c.isFactBad(fs.Clause) && fs.Fn != nil {
				facts = append(facts, fs)
			}
		}
		if len(facts) == 0 {
			continue
		}
		targs, tmap, instReason := c.defaultTypeArgsForFunc(fn)
		var givens []FactSpec
		for _, fs := range fn.Sig.Facts {
			if fs.Kind == syntax.FactGiven && !c.isFactBad(fs.Clause) && fs.Fn != nil {
				subFs, _ := substFactSpecs([]FactSpec{fs}, func(t Type) Type { return c.subst(t, tmap) })
				givens = append(givens, subFs[0])
			}
		}

		for _, fs := range facts {
			subFsList, _ := substFactSpecs([]FactSpec{fs}, func(t Type) Type { return c.subst(t, tmap) })
			subFs := subFsList[0]

			kind := FactLawGives
			suffix := "Gives"
			if subFs.Kind == syntax.FactKeeps {
				kind = FactLawKeeps
				suffix = "Keeps"
			}
			lawName := uniqueName(fn.Name + suffix + subFs.Fn.Name)

			var lawParams []*Var
			var argBuild []FactLawRecordArg
			for i, p := range fn.Sig.Params {
				pt := c.subst(p.Type, tmap)
				if ptr, ok := pt.(*Pointer); ok {
					pt = ptr.Elem
				}
				pname := p.Name
				if pname == "" || pname == "_" {
					pname = fmt.Sprintf("arg%d", i)
				}
				lawParams = append(lawParams, &Var{Name: pname, Type: pt, Pos: p.Pos, param: true})
				if tn, ok := c.recordNeedsBuilder(pt); ok {
					ctors, bounds := c.recordConstructorsAndBoundaries(tn)
					argBuild = append(argBuild, FactLawRecordArg{
						ParamIndex: i,
						Record:     tn,
						Ctors:      ctors,
						Boundaries: bounds,
						StepCount:  2,
					})
				}
			}

			extraFree := 0
			if kind == FactLawKeeps {
				ftmap := paramMap(subFs.Fn.Sig.TParams, subFs.TypeArgs)
				seenFree := map[string]bool{}
				for idx, a := range subFs.Args {
					switch a.Kind {
					case FactArgFree:
						if seenFree[a.Free] {
							continue
						}
						seenFree[a.Free] = true
						ft := c.subst(subFs.Fn.Sig.Params[idx].Type, ftmap)
						if ptr, ok := ft.(*Pointer); ok {
							ft = ptr.Elem
						}
						lawParams = append(lawParams, &Var{Name: a.Free, Type: ft, param: true})
						extraFree++
					case FactArgWild:
						ft := c.subst(subFs.Fn.Sig.Params[idx].Type, ftmap)
						if ptr, ok := ft.(*Pointer); ok {
							ft = ptr.Elem
						}
						lawParams = append(lawParams, &Var{Name: fmt.Sprintf("w%d", extraFree), Type: ft, param: true})
						extraFree++
					}
				}
			}

			unrun := instReason
			if unrun == "" {
				if rowHolds(fn.Sig.Uses) || fn.Sig.Defects {
					unrun = fmt.Sprintf("derived law cannot call %s (%s)", fn.Name, "effectful or defects")
				}
			}
			var anchor syntax.Node
			if subFs.Clause != nil {
				anchor = subFs.Clause
			} else if fn.Decl != nil {
				anchor = fn.Decl.Name
			}
			law := &Law{
				Name:   lawName,
				Pkg:    c.pkg,
				Params: lawParams,
				Fails:  newRow(),
				Unrun:  unrun,
				file:   fn.file,
				FactPlan: &FactLawPlan{
					Kind:      kind,
					Anchor:    anchor,
					Fn:        fn,
					TArgs:     targs,
					Spec:      subFs,
					Givens:    givens,
					ArgBuild:  argBuild,
					ExtraFree: extraFree,
				},
			}
			c.pkg.Laws = append(c.pkg.Laws, law)
		}
	}

	// 2. Derived invariant laws from `type T { ... } where P(it)` (Record invariants 5-6).
	for _, tn := range c.pkg.Types {
		if tn.WhereFact == nil || tn.WhereFact.Fn == nil {
			continue
		}
		if n, ok := tn.Type.(*Named); ok && len(n.TParams) > 0 {
			continue
		}
		ctors, bounds := c.recordConstructorsAndBoundaries(tn)
		if len(ctors) == 0 && len(bounds) == 0 {
			continue
		}
		lawName := uniqueName(tn.Name + "Invariant")
		var anchor syntax.Node
		if tn.Decl != nil {
			anchor = tn.Decl.Where
		}
		law := &Law{
			Name:  lawName,
			Pkg:   c.pkg,
			Fails: newRow(),
			file:  tn.file,
			FactPlan: &FactLawPlan{
				Kind:       FactLawRecord,
				Anchor:     anchor,
				Record:     tn,
				Where:      *tn.WhereFact,
				Boundaries: bounds,
				ArgBuild: []FactLawRecordArg{{
					ParamIndex: 0,
					Record:     tn,
					Ctors:      ctors,
					Boundaries: bounds,
					StepCount:  2,
				}},
			},
		}
		c.pkg.Laws = append(c.pkg.Laws, law)
	}
}

func (c *checker) defaultTypeArgsForFunc(fn *Func) ([]Type, map[*TypeParam]Type, string) {
	if fn.Sig == nil || len(fn.Sig.TParams) == 0 {
		return nil, nil, ""
	}
	targs := make([]Type, len(fn.Sig.TParams))
	tmap := make(map[*TypeParam]Type, len(fn.Sig.TParams))
	for i, tp := range fn.Sig.TParams {
		if tp.Kind != KindType {
			return nil, nil, fmt.Sprintf("derived law cannot instantiate row parameter %s", tp.Name)
		}
		cand := Type(Typ[Int])
		if tp.Constraint != nil {
			if c.satisfies(cand, tp.Constraint) != "" {
				cand = Typ[String]
				if c.satisfies(cand, tp.Constraint) != "" {
					return nil, nil, fmt.Sprintf("derived law has no concrete type for constraint %s", tp.Constraint)
				}
			}
		}
		targs[i] = cand
		tmap[tp] = cand
	}
	return targs, tmap, ""
}

func (c *checker) recordNeedsBuilder(t Type) (*TypeName, bool) {
	n, ok := t.(*Named)
	if !ok {
		return nil, false
	}
	tn := n.origin().Obj
	if tn == nil || tn.Pkg != c.pkg {
		return nil, false
	}
	if tn.WhereFact != nil {
		return tn, true
	}
	return nil, false
}

func (c *checker) recordConstructorsAndBoundaries(tn *TypeName) (ctors []*Func, bounds []*Func) {
	for _, fn := range c.funcs {
		if fn.Pkg != c.pkg || fn.Sig == nil || len(fn.Sig.TParams) > 0 || fn.Name == "main" {
			continue
		}
		if tn.WhereFact != nil && fn == tn.WhereFact.Fn {
			continue
		}
		if rowHolds(fn.Sig.Uses) || fn.Sig.Defects {
			continue
		}
		takesT := false
		for _, p := range fn.Sig.Params {
			pt := p.Type
			if ptr, ok := pt.(*Pointer); ok {
				pt = ptr.Elem
			}
			if pn, ok := pt.(*Named); ok && pn.origin().Obj == tn {
				takesT = true
				break
			}
		}
		returnsT := false
		for _, r := range fn.Sig.Results {
			if rn, ok := r.(*Named); ok && rn.origin().Obj == tn {
				returnsT = true
				break
			}
		}
		if !takesT && returnsT {
			ctors = append(ctors, fn)
		} else if takesT && (!isExported(tn.Name) || isExported(fn.Name)) {
			bounds = append(bounds, fn)
		}
	}
	return ctors, bounds
}

func (c *checker) planFactLaw(law *Law) {
	p := law.FactPlan
	if p == nil {
		return
	}
	if law.Unrun != "" {
		return
	}
	if p.Fn != nil {
		if rowHolds(p.Fn.Sig.Uses) || p.Fn.Sig.Defects {
			law.Unrun = fmt.Sprintf("calling %s has a non-empty capability row or defects", p.Fn.Name)
			return
		}
		if !isFactFunctionSig(p.Spec.Fn) {
			law.Unrun = "its fact function is not pure and total"
			return
		}
	}
	if p.Kind == FactLawRecord {
		if p.Where.Fn == nil || !isFactFunctionSig(p.Where.Fn) {
			law.Unrun = "its invariant fact function is not pure and total"
			return
		}
	}

	builtParam := map[int]bool{}
	for idx := range p.ArgBuild {
		ab := &p.ArgBuild[idx]
		builtParam[ab.ParamIndex] = true
		if len(ab.Ctors) == 0 {
			law.Unrun = fmt.Sprintf("record %s has no pure constructor for derived law", ab.Record.Name)
			return
		}
		var playableCtors []*Func
		for _, ctor := range ab.Ctors {
			ok := true
			for _, cp := range ctor.Sig.Params {
				if c.ungeneratable(cp.Type) != "" {
					ok = false
					break
				}
			}
			if ok {
				playableCtors = append(playableCtors, ctor)
			}
		}
		if len(playableCtors) == 0 {
			law.Unrun = fmt.Sprintf("constructors of record %s have ungeneratable parameter types", ab.Record.Name)
			return
		}
		ab.Ctors = playableCtors
		var playableBounds []*Func
		for _, bd := range ab.Boundaries {
			ok := true
			for _, bp := range bd.Sig.Params {
				pt := bp.Type
				if ptr, isPtr := pt.(*Pointer); isPtr {
					pt = ptr.Elem
				}
				if pn, isNamed := pt.(*Named); isNamed && pn.origin().Obj == ab.Record {
					continue
				}
				if c.ungeneratable(bp.Type) != "" {
					ok = false
					break
				}
			}
			if ok {
				playableBounds = append(playableBounds, bd)
			}
		}
		ab.Boundaries = playableBounds
		if p.Kind == FactLawRecord && idx == 0 {
			p.Boundaries = playableBounds
		}
	}

	for i, v := range law.Params {
		if builtParam[i] {
			continue
		}
		if why := c.ungeneratable(v.Type); why != "" {
			law.Unrun = "its parameter " + v.Name + " has no generator: " + why
			return
		}
	}
	// Ties match identical non-built parameters without where.
	law.Ties = make([][]int, len(law.Params))
	for i, v := range law.Params {
		if builtParam[i] {
			continue
		}
		for j := 0; j < i; j++ {
			if !builtParam[j] && c.identical(v.Type, law.Params[j].Type) {
				law.Ties[i] = append(law.Ties[i], j)
			}
		}
	}
}

func (c *checker) checkFactLawPurity() {
	for _, law := range c.pkg.Laws {
		p := law.FactPlan
		if p == nil || law.Unrun != "" {
			continue
		}
		if p.Fn != nil {
			if p.Spec.Clause != nil && c.isFactBad(p.Spec.Clause) {
				law.Unrun = "its fact clause is invalid"
				continue
			}
			if !c.isValidPureTotalFact(p.Spec.Fn) {
				law.Unrun = "its fact function is not pure and total"
				continue
			}
		}
		if p.Kind == FactLawRecord {
			if p.Where.Fn == nil || !c.isValidPureTotalFact(p.Where.Fn) {
				law.Unrun = "its invariant fact function is not pure and total"
				continue
			}
		}
	}
}
