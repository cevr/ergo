package check

import (
	"fmt"
	"slices"
	"strings"

	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
)

type factStep struct {
	field string
	index string // constant or binding key when indexed; "" for field step
	anyIx bool   // true if index is unknown/dynamic expression
}

type factPlace struct {
	root  Object
	steps []factStep
	typ   Type
}

func (p factPlace) valid() bool { return p.root != nil }

func (p factPlace) key() string {
	if p.root == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("%p", p.root))
	for _, s := range p.steps {
		if s.field != "" {
			b.WriteByte('.')
			b.WriteString(s.field)
		} else {
			b.WriteByte('[')
			b.WriteString(s.index)
			b.WriteByte(']')
		}
	}
	return b.String()
}

func (p factPlace) display(params []*Var) string {
	if p.root == nil {
		return "_"
	}
	var b strings.Builder
	b.WriteString(p.root.name())
	for _, s := range p.steps {
		if s.field != "" {
			b.WriteByte('.')
			b.WriteString(s.field)
		} else {
			b.WriteByte('[')
			b.WriteString(s.index)
			b.WriteByte(']')
		}
	}
	return b.String()
}

func (p factPlace) overlaps(o factPlace) bool {
	if p.root == nil || o.root == nil || p.root != o.root {
		return false
	}
	n := min(len(p.steps), len(o.steps))
	for i := 0; i < n; i++ {
		a, b := p.steps[i], o.steps[i]
		if a.field != "" || b.field != "" {
			if a.field != b.field {
				return false
			}
			continue
		}
		if !a.anyIx && !b.anyIx && a.index != "" && b.index != "" && a.index != b.index {
			return false
		}
	}
	return true
}

func factPlacesEqual(a, b []factPlace) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].key() != b[i].key() {
			return false
		}
	}
	return true
}

type factItem struct {
	fn        *Func
	typeArgs  []Type
	args      []factPlace
	deps      []factPlace
	neg       bool
	decidable bool
}

func (f factItem) subjectPlaces() []factPlace {
	if len(f.deps) > 0 {
		return f.deps
	}
	return f.args
}

func (f factItem) key() string {
	var b strings.Builder
	if f.neg {
		b.WriteByte('!')
	}
	b.WriteString(fmt.Sprintf("%p(", f.fn))
	for i, a := range f.args {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(a.key())
	}
	b.WriteByte(')')
	return b.String()
}

type factHyp struct {
	formula *dFormula
	places  []factPlace
}

type pendingOptionFact struct {
	callee *Func
	targs  []Type
	args   []factCallBinding
	specs  []FactSpec
}

type factEnv struct {
	facts       []factItem
	hyps        []factHyp
	nonNeg      map[string]bool
	optionGives map[*Var]pendingOptionFact
	terminated  bool
	breaks      []*factEnv
	breakTarget bool
}

func newFactEnv() *factEnv {
	return &factEnv{
		nonNeg:      map[string]bool{},
		optionGives: map[*Var]pendingOptionFact{},
	}
}

func (e *factEnv) clone() *factEnv {
	out := &factEnv{
		facts:       append([]factItem(nil), e.facts...),
		hyps:        append([]factHyp(nil), e.hyps...),
		nonNeg:      make(map[string]bool, len(e.nonNeg)),
		optionGives: make(map[*Var]pendingOptionFact, len(e.optionGives)),
		terminated:  e.terminated,
		breakTarget: e.breakTarget,
	}
	for k, v := range e.nonNeg {
		out.nonNeg[k] = v
	}
	for k, v := range e.optionGives {
		out.optionGives[k] = v
	}
	return out
}

func (e *factEnv) addFact(item factItem) {
	if item.fn == nil {
		return
	}
	k := item.key()
	for _, ex := range e.facts {
		if ex.key() == k {
			return
		}
	}
	e.facts = append(e.facts, item)
}

func (e *factEnv) addHyp(f *dFormula, places []factPlace) {
	if f == nil || f.kind == dTrue {
		return
	}
	e.hyps = append(e.hyps, factHyp{formula: f, places: places})
}

func (e *factEnv) killPlace(w factPlace) {
	if !w.valid() {
		return
	}
	kept := e.facts[:0]
	for _, f := range e.facts {
		hit := false
		for _, a := range f.subjectPlaces() {
			if a.overlaps(w) {
				hit = true
				break
			}
		}
		if !hit {
			kept = append(kept, f)
		}
	}
	e.facts = kept

	keptHyps := e.hyps[:0]
	for _, h := range e.hyps {
		hit := false
		for _, p := range h.places {
			if p.overlaps(w) {
				hit = true
				break
			}
		}
		if !hit {
			keptHyps = append(keptHyps, h)
		}
	}
	e.hyps = keptHyps

	for v, pg := range e.optionGives {
		if v == w.root {
			delete(e.optionGives, v)
			continue
		}
		for _, b := range pg.args {
			if b.place != nil && b.place.overlaps(w) {
				delete(e.optionGives, v)
				break
			}
		}
	}
}

func intersectFactEnvs(a, b *factEnv) *factEnv {
	out := newFactEnv()
	seen := map[string]bool{}
	for _, fb := range b.facts {
		seen[fb.key()] = true
	}
	for _, fa := range a.facts {
		if seen[fa.key()] {
			out.facts = append(out.facts, fa)
		}
	}
	// Preserve hypotheses identical in both branches
	hseen := map[string]bool{}
	for _, hb := range b.hyps {
		hseen[formulaKey(hb.formula)] = true
	}
	for _, ha := range a.hyps {
		if hseen[formulaKey(ha.formula)] {
			out.hyps = append(out.hyps, ha)
		}
	}
	for k, v := range a.nonNeg {
		if b.nonNeg[k] && v {
			out.nonNeg[k] = true
		}
	}
	for k, va := range a.optionGives {
		if vb, ok := b.optionGives[k]; ok && va.callee == vb.callee {
			out.optionGives[k] = va
		}
	}
	return out
}

func formulaKey(f *dFormula) string {
	if f == nil {
		return ""
	}
	switch f.kind {
	case dTrue:
		return "T"
	case dFalse:
		return "F"
	case dLeq:
		return fmt.Sprintf("(%s-%s<=%d)", f.a, f.b, f.k)
	case dAnd:
		return "(&" + formulaKey(f.l) + "," + formulaKey(f.r) + ")"
	case dOr:
		return "(|" + formulaKey(f.l) + "," + formulaKey(f.r) + ")"
	case dNot:
		return "(!" + formulaKey(f.l) + ")"
	}
	return ""
}

type factFlowChecker struct {
	c           *checker
	info        *Info
	curFn       *Func
	aliases     map[*Var][]factPlace
	litWrites   map[*syntax.FuncLit][]factPlace
	varClosures map[*Var][]*syntax.FuncLit
	loopWrites  map[syntax.Node][]loopWrite
	bounds      map[*Func]*TypeName // record invariant tn where curFn is boundary
	boundaryTNs []*TypeName
}

type loopWrite struct {
	place     factPlace
	viaCall   bool
	calleeSig *Signature
	callArgs  []factPlace
	borrowIdx int
}

func (c *checker) needsFactsFlow() bool {
	seen := map[Type]bool{}
	var hasType func(t Type) bool
	hasType = func(t Type) bool {
		if t == nil || seen[t] {
			return false
		}
		seen[t] = true
		switch x := t.(type) {
		case *Pointer:
			return hasType(x.Elem)
		case *Slice:
			return hasType(x.Elem)
		case *Array:
			return hasType(x.Elem)
		case *Map:
			return hasType(x.Key) || hasType(x.Elem)
		case *Tuple:
			for _, el := range x.Types {
				if hasType(el) {
					return true
				}
			}
		case *Signature:
			if len(x.Facts) > 0 {
				return true
			}
			for _, p := range x.Params {
				if p != nil && hasType(p.Type) {
					return true
				}
			}
			for _, r := range x.Results {
				if hasType(r) {
					return true
				}
			}
		case *Named:
			orig := x.origin()
			if orig.Obj != nil && orig.Obj.WhereFact != nil {
				return true
			}
			for _, a := range x.TArgs {
				if hasType(a) {
					return true
				}
			}
			if orig.under != nil {
				switch u := orig.under.(type) {
				case *Signature:
					return hasType(u)
				case *Interface:
					for _, m := range u.Methods {
						if m.Sig != nil && hasType(m.Sig) {
							return true
						}
					}
				}
			}
		case *Interface:
			for _, m := range x.Methods {
				if m.Sig != nil && hasType(m.Sig) {
					return true
				}
			}
		}
		return false
	}
	for _, tn := range c.pkg.Types {
		if tn.WhereFact != nil || hasType(tn.Type) {
			return true
		}
	}
	for _, fn := range c.funcs {
		if fn.Sig != nil && hasType(fn.Sig) {
			return true
		}
	}
	if c.pkg.Info != nil {
		for _, litSig := range c.pkg.Info.Literals {
			if litSig != nil && hasType(litSig) {
				return true
			}
		}
		for _, ci := range c.pkg.Info.Calls {
			if ci == nil {
				continue
			}
			if ci.Func != nil && ci.Func.Sig != nil && hasType(ci.Func.Sig) {
				return true
			}
			if ci.Op != nil && ci.Op.Sig != nil && hasType(ci.Op.Sig) {
				return true
			}
		}
		for _, t := range c.pkg.Info.Types {
			if hasType(t) {
				return true
			}
		}
		for _, obj := range c.pkg.Info.Defs {
			if v, ok := obj.(*Var); ok && hasType(v.Type) {
				return true
			}
		}
	}
	return false
}

func (c *checker) checkFactsAndFlow() {
	c.validateFactPurity()
	if c.pkg.Info == nil || !c.needsFactsFlow() {
		return
	}
	w := &factFlowChecker{
		c:           c,
		info:        c.pkg.Info,
		aliases:     map[*Var][]factPlace{},
		litWrites:   map[*syntax.FuncLit][]factPlace{},
		varClosures: map[*Var][]*syntax.FuncLit{},
		loopWrites:  map[syntax.Node][]loopWrite{},
	}
	saved := c.cur
	for _, fn := range c.funcs {
		if fn.Decl == nil || fn.Decl.Body == nil || fn.Decl.Extern != nil {
			continue
		}
		c.cur = fn.file
		w.checkFunc(fn)
	}
	for _, t := range c.tests.all {
		if t.Decl == nil || t.Decl.Body == nil {
			continue
		}
		c.cur = t.file
		w.checkBodyRoot(nil, nil, t.Decl.Body, newFactEnv())
	}
	for _, law := range c.pkg.Laws {
		if law.FactPlan != nil || law.Decl == nil || law.Decl.Body == nil {
			continue
		}
		c.cur = law.file
		w.checkBodyRoot(nil, nil, law.Decl.Body, newFactEnv())
	}
	c.cur = saved
}

func (w *factFlowChecker) checkFunc(fn *Func) {
	w.curFn = fn
	w.boundaryTNs = w.boundaryRecordsFor(fn)
	env := newFactEnv()
	sig := fn.Sig
	params := declParams(w.info, fn.Decl)

	w.scanBodyMeta(fn.Decl.Body)

	// Record parameter scalar refinements and unsigned non-negativity
	for _, p := range params {
		if p == nil {
			continue
		}
		fp := factPlace{root: p, typ: p.Type}
		if r := RefinementOf(p.Type); r != nil {
			if f := refinementFormula(fp.key(), r); f != nil {
				env.addHyp(f, []factPlace{fp})
			}
		}
		if isUnsignedType(p.Type) {
			env.nonNeg[fp.key()] = true
		}
	}

	// Seed entry `given` clauses
	if sig != nil {
		for _, fs := range sig.Facts {
			if fs.Kind != syntax.FactGiven || w.c.isFactBad(fs.Clause) || fs.Fn == nil {
				continue
			}
			callBindings := w.paramBindingsFromParams(params)
			if places, ok := w.substFactPlaces(fs, params, callBindings); ok {
				var deps []factPlace
				if f, hypPlaces, fok := w.funcDecidableFormulaPlaces(fs.Fn, w.placesToBindings(places), env.nonNeg, 0); fok {
					deps = hypPlaces
					if len(hypPlaces) == 0 {
						hypPlaces = places
					}
					env.addHyp(f, hypPlaces)
				}
				env.addFact(factItem{fn: fs.Fn, typeArgs: fs.TypeArgs, args: places, deps: deps})
			}
		}
	}

	// Seed record invariant entry facts at boundaries (Record invariants 3-4)
	for _, tn := range w.boundaryTNs {
		wf := tn.WhereFact
		if wf == nil || wf.Fn == nil || fn == wf.Fn {
			continue
		}
		for _, p := range params {
			if p == nil || !w.matchesRecordType(p.Type, tn) {
				continue
			}
			fp := factPlace{root: p, typ: p.Type}
			if ptr, isPtr := p.Type.(*Pointer); isPtr {
				fp.typ = ptr.Elem
			}
			var deps []factPlace
			if f, hypPlaces, ok := w.funcDecidableFormulaPlaces(wf.Fn, []factCallBinding{{place: &fp, typ: fp.typ}}, env.nonNeg, 0); ok {
				deps = hypPlaces
				if len(hypPlaces) == 0 {
					hypPlaces = []factPlace{fp}
				}
				env.addHyp(f, hypPlaces)
			}
			env.addFact(factItem{fn: wf.Fn, typeArgs: wf.TypeArgs, args: []factPlace{fp}, deps: deps})
		}
	}

	// Seed outside-package invariant facts on parameters whose record has WhereFact (Record invariants 4)
	for _, p := range params {
		if p == nil {
			continue
		}
		if wf, derefType := w.outsideWhereFact(p.Type); wf != nil {
			fp := factPlace{root: p, typ: derefType}
			var deps []factPlace
			if f, hypPlaces, ok := w.funcDecidableFormulaPlaces(wf.Fn, []factCallBinding{{place: &fp, typ: fp.typ}}, env.nonNeg, 0); ok {
				deps = hypPlaces
				if len(hypPlaces) == 0 {
					hypPlaces = []factPlace{fp}
				}
				env.addHyp(f, hypPlaces)
			}
			env.addFact(factItem{fn: wf.Fn, typeArgs: wf.TypeArgs, args: []factPlace{fp}, deps: deps})
		}
	}

	w.checkStmtList(fn.Decl.Body.List, env, true, fn.Decl.Body)
	if !env.terminated {
		w.recordBoundaryExitNode(fn.Decl.Body, nil, false)
	}
	w.curFn = nil
	w.boundaryTNs = nil
}

func (w *factFlowChecker) checkBodyRoot(fn *Func, params []*Var, body *syntax.BlockStmt, env *factEnv) {
	w.scanBodyMeta(body)
	w.checkStmtList(body.List, env, false, body)
}

func (w *factFlowChecker) boundaryRecordsFor(fn *Func) []*TypeName {
	if fn == nil || fn.Sig == nil {
		return nil
	}
	var out []*TypeName
	for _, tn := range w.c.pkg.Types {
		if tn.WhereFact == nil || fn == tn.WhereFact.Fn {
			continue
		}
		if isExported(tn.Name) && !isExported(fn.Name) {
			continue
		}
		if w.fnTakesOrReturnsRecord(fn.Sig, tn) {
			out = append(out, tn)
		}
	}
	return out
}

func (w *factFlowChecker) fnTakesOrReturnsRecord(sig *Signature, tn *TypeName) bool {
	if sig == nil {
		return false
	}
	for _, p := range sig.Params {
		if p != nil && w.matchesRecordType(p.Type, tn) {
			return true
		}
	}
	for _, r := range sig.Results {
		if w.resultContainsRecord(r, tn) {
			return true
		}
	}
	return false
}

func (w *factFlowChecker) matchesRecordType(t Type, tn *TypeName) bool {
	if t == nil || tn == nil {
		return false
	}
	if ptr, ok := t.(*Pointer); ok {
		t = ptr.Elem
	}
	n, ok := t.(*Named)
	return ok && n.origin().Obj == tn
}

func (w *factFlowChecker) resultContainsRecord(t Type, tn *TypeName) bool {
	if w.matchesRecordType(t, tn) {
		return true
	}
	if elem, ok := optionPayloadType(t); ok && w.matchesRecordType(elem, tn) {
		return true
	}
	if tup, ok := under(t).(*Tuple); ok {
		for _, el := range tup.Types {
			if w.matchesRecordType(el, tn) {
				return true
			}
		}
	}
	return false
}

func (w *factFlowChecker) outsideWhereFact(t Type) (*RecordWhereFact, Type) {
	if t == nil {
		return nil, nil
	}
	base := t
	if ptr, ok := base.(*Pointer); ok {
		base = ptr.Elem
	}
	n, ok := base.(*Named)
	if !ok || n.origin().Obj == nil || n.origin().Obj.Pkg == w.c.pkg {
		return nil, nil
	}
	wf := n.origin().Obj.WhereFact
	if wf == nil || wf.Fn == nil {
		return nil, nil
	}
	return wf, base
}

func (w *factFlowChecker) boundaryWritesRecord(fn *Func, tn *TypeName) (writesParam []*Var, writesResult bool) {
	if fn == nil || fn.Sig == nil {
		return nil, false
	}
	params := declParams(w.info, fn.Decl)
	for _, p := range params {
		if p != nil && isPointer(p.Type) && w.matchesRecordType(p.Type, tn) {
			writesParam = append(writesParam, p)
		}
	}
	for _, r := range fn.Sig.Results {
		if w.resultContainsRecord(r, tn) {
			writesResult = true
			break
		}
	}
	return writesParam, writesResult
}

func (w *factFlowChecker) recordBoundaryExitNode(node syntax.Node, retExprs []syntax.Expr, isFail bool) {
	if w.curFn == nil || len(w.boundaryTNs) == 0 {
		return
	}
	for _, tn := range w.boundaryTNs {
		wParams, wRes := w.boundaryWritesRecord(w.curFn, tn)
		if len(wParams) == 0 && !wRes {
			continue
		}
		for _, vp := range wParams {
			w.info.BoundaryExits = append(w.info.BoundaryExits, BoundaryExit{
				Func:   w.curFn,
				Record: tn,
				Node:   node,
				Param:  vp,
				Fail:   isFail,
			})
		}
		if wRes && !isFail {
			w.info.BoundaryExits = append(w.info.BoundaryExits, BoundaryExit{
				Func:   w.curFn,
				Record: tn,
				Node:   node,
				Fail:   false,
			})
		}
	}
}

func (w *factFlowChecker) scanBodyMeta(body *syntax.BlockStmt) {
	w.aliases = map[*Var][]factPlace{}
	w.litWrites = map[*syntax.FuncLit][]factPlace{}
	w.varClosures = map[*Var][]*syntax.FuncLit{}
	w.loopWrites = map[syntax.Node][]loopWrite{}
	if body == nil {
		return
	}
	// Pass 1: collect local borrow aliases and closure variable mappings
	syntax.Inspect(body, func(n syntax.Node) bool {
		if ds, ok := n.(*syntax.DeclStmt); ok {
			for _, sp := range ds.Decl.Specs {
				if len(sp.Names) == 1 && len(sp.Values) == 1 {
					if v, ok := w.info.Defs[sp.Names[0]].(*Var); ok {
						val := unparen(sp.Values[0])
						if u, ok := val.(*syntax.UnaryExpr); ok && u.Op == syntax.AND {
							if p, pok := w.rawPlaceOf(u.X); pok {
								w.aliases[v] = append(w.aliases[v], p)
							}
						} else if lit, ok := val.(*syntax.FuncLit); ok {
							w.varClosures[v] = append(w.varClosures[v], lit)
						}
					}
				}
			}
		}
		return true
	})
	// Pass 1b: propagate closure variable aliases `let g = f`
	for changed := true; changed; {
		changed = false
		syntax.Inspect(body, func(n syntax.Node) bool {
			if ds, ok := n.(*syntax.DeclStmt); ok {
				for _, sp := range ds.Decl.Specs {
					if len(sp.Names) == 1 && len(sp.Values) == 1 {
						if v, ok := w.info.Defs[sp.Names[0]].(*Var); ok {
							if id, ok := unparen(sp.Values[0]).(*syntax.Ident); ok {
								if srcVar, ok := w.info.Uses[id].(*Var); ok && len(w.varClosures[srcVar]) > 0 {
									for _, lit := range w.varClosures[srcVar] {
										if !slices.Contains(w.varClosures[v], lit) {
											w.varClosures[v] = append(w.varClosures[v], lit)
											changed = true
										}
									}
								}
							}
						}
					}
				}
			}
			return true
		})
	}
	// Pass 2: collect FuncLit writes
	syntax.Inspect(body, func(n syntax.Node) bool {
		if lit, ok := n.(*syntax.FuncLit); ok && lit.Body != nil {
			w.litWrites[lit] = w.collectWritesInNode(lit.Body)
		}
		return true
	})
	// Pass 3: collect loop writes
	syntax.Inspect(body, func(n syntax.Node) bool {
		switch s := n.(type) {
		case *syntax.ForStmt:
			if s.Body != nil {
				w.loopWrites[s] = w.collectLoopWrites(s.Cond, s.Body)
			}
		case *syntax.RangeStmt:
			if s.Body != nil {
				w.loopWrites[s] = w.collectLoopWrites(nil, s.Body)
			}
		}
		return true
	})
}

func (w *factFlowChecker) collectWritesInNode(root syntax.Node) []factPlace {
	var out []factPlace
	syntax.Inspect(root, func(n syntax.Node) bool {
		switch s := n.(type) {
		case *syntax.AssignStmt:
			for _, lhs := range s.Lhs {
				if p, ok := w.rawPlaceOf(lhs); ok {
					out = append(out, w.canonicalPlace(p))
				}
			}
		case *syntax.CallExpr:
			ci := w.info.Calls[s]
			for _, bp := range w.callBorrowedPlaces(s, ci) {
				out = append(out, bp.place)
			}
		}
		return true
	})
	return out
}

func (w *factFlowChecker) collectLoopWrites(nodes ...syntax.Node) []loopWrite {
	var out []loopWrite
	for _, root := range nodes {
		if root == nil {
			continue
		}
		syntax.Inspect(root, func(n syntax.Node) bool {
			switch s := n.(type) {
			case *syntax.AssignStmt:
				for _, lhs := range s.Lhs {
					if p, ok := w.rawPlaceOf(lhs); ok {
						out = append(out, loopWrite{place: w.canonicalPlace(p)})
					}
				}
			case *syntax.CallExpr:
				ci := w.info.Calls[s]
				if w.isFactCallClean(ci) {
					return true
				}
				csig := w.calleeSig(s, ci)
				allArgs := w.callArgPlaces(s, ci)
				for _, bp := range w.callBorrowedPlaces(s, ci) {
					out = append(out, loopWrite{
						place:     bp.place,
						viaCall:   true,
						calleeSig: csig,
						callArgs:  allArgs,
						borrowIdx: bp.paramIdx,
					})
				}
				// Closure calls inside loop
				if id, ok := unparen(s.Fun).(*syntax.Ident); ok {
					if v, ok := w.info.Uses[id].(*Var); ok {
						for _, lit := range w.varClosures[v] {
							for _, wp := range w.litWrites[lit] {
								out = append(out, loopWrite{place: wp})
							}
						}
					}
				}
				for _, arg := range s.Args {
					if lit, ok := unparen(arg).(*syntax.FuncLit); ok {
						for _, wp := range w.litWrites[lit] {
							out = append(out, loopWrite{place: wp})
						}
					}
				}
			}
			return true
		})
	}
	return out
}

type borrowedPlaceInfo struct {
	paramIdx int
	place    factPlace
}

func (w *factFlowChecker) callBorrowedPlaces(call *syntax.CallExpr, ci *Call) []borrowedPlaceInfo {
	var out []borrowedPlaceInfo
	if ci == nil {
		return out
	}
	sig := w.calleeSig(call, ci)
	if ci.Recv != nil && ci.RecvIsParam() && sig != nil && len(sig.Params) > 0 && isPointer(sig.Params[0].Type) {
		if p, ok := w.placeOf(ci.Recv); ok {
			out = append(out, borrowedPlaceInfo{paramIdx: 0, place: w.canonicalPlace(p)})
		}
	}
	for i, arg := range call.Args {
		pi := i
		if ci.Kind == CallFunc {
			pi = argParam(ci, i)
		}
		isBorrowArg := false
		if u, ok := unparen(arg).(*syntax.UnaryExpr); ok && u.Op == syntax.AND {
			isBorrowArg = true
		} else if sig != nil && pi >= 0 && pi < len(sig.Params) && isPointer(sig.Params[pi].Type) {
			isBorrowArg = true
		}
		if isBorrowArg {
			if p, ok := w.placeOf(arg); ok {
				out = append(out, borrowedPlaceInfo{paramIdx: pi, place: w.canonicalPlace(p)})
			}
		}
	}
	return out
}

func (w *factFlowChecker) calleeSig(call *syntax.CallExpr, ci *Call) *Signature {
	if ci == nil {
		return nil
	}
	switch ci.Kind {
	case CallFunc:
		if ci.Func != nil {
			if inst := w.info.Instances[call]; inst != nil {
				m := paramMap(ci.Func.Sig.TParams, inst.TypeArgs)
				if sub, ok := w.c.subst(ci.Func.Sig, m).(*Signature); ok {
					return sub
				}
			}
			return ci.Func.Sig
		}
	case CallOp, CallProviderOp, CallLawOp:
		if ci.Op != nil {
			return ci.Op.Sig
		}
	case CallFuncValue:
		if s, ok := under(w.info.Types[call.Fun]).(*Signature); ok {
			return s
		}
	}
	return nil
}

func (w *factFlowChecker) isFactCallClean(ci *Call) bool {
	if ci == nil || ci.Kind != CallFunc || ci.Func == nil {
		return false
	}
	return w.c.isValidPureTotalFact(ci.Func)
}

func (w *factFlowChecker) checkStmtList(list []syntax.Stmt, env *factEnv, isFuncBody bool, blockNode syntax.Node) {
	for idx, st := range list {
		if env.terminated {
			break
		}
		isLast := idx == len(list)-1
		w.checkStmt(st, env, isFuncBody && isLast)
	}
}

func (w *factFlowChecker) checkStmt(st syntax.Stmt, env *factEnv, isTail bool) {
	if st == nil || env.terminated {
		return
	}
	switch s := st.(type) {
	case *syntax.BlockStmt:
		w.checkStmtList(s.List, env, isTail, s)
	case *syntax.ExprStmt:
		w.checkExpr(s.X, env, true)
	case *syntax.DeclStmt:
		if s.Decl != nil {
			for _, sp := range s.Decl.Specs {
				w.checkVarSpec(sp, env)
			}
		}
	case *syntax.AssignStmt:
		for _, rhs := range s.Rhs {
			w.checkExpr(rhs, env, true)
		}
		for i, lhs := range s.Lhs {
			if p, ok := w.placeOf(lhs); ok {
				cp := w.canonicalPlace(p)
				env.killPlace(cp)
				if s.Tok == syntax.ASSIGN && i < len(s.Rhs) {
					if lin, ok := w.callerExprLinear(s.Rhs[i], env.nonNeg); ok {
						// Only safe if rhs does not self-reference the just-killed target
						rhsPlaces := w.placesInExpr(s.Rhs[i])
						selfRef := false
						for _, rp := range rhsPlaces {
							if rp.overlaps(cp) {
								selfRef = true
								break
							}
						}
						if !selfRef {
							env.addHyp(linearCompareFormula(syntax.EQL, dLinear{atom: cp.key()}, lin), append([]factPlace{cp}, rhsPlaces...))
						}
					}
				}
			}
		}
	case *syntax.ReturnStmt:
		for _, r := range s.Results {
			w.checkExpr(r, env, true)
		}
		isFail := false
		for _, r := range s.Results {
			if isErr, has := w.info.ReturnedValues[r]; has && !isErr {
				isFail = true
			}
		}
		w.recordBoundaryExitNode(s, s.Results, isFail)
		env.terminated = true
	case *syntax.BranchStmt:
		if s.Tok == syntax.BREAK {
			w.recordBreak(env)
		}
		env.terminated = true
	case *syntax.DieStmt:
		w.checkExpr(s.X, env, true)
		env.terminated = true // defect exit is exempt from boundary exit checks
	case *syntax.AssertStmt:
		tEnv, _ := w.evalBoolCond(s.X, env)
		// Assert panics on false, so tEnv holds afterwards
		*env = *tEnv
	case *syntax.AlwaysStmt, *syntax.SometimesStmt:
	case *syntax.IfStmt:
		prevBreaks := env.breaks
		tEnv, fEnv := w.evalBoolCond(s.Cond, env)
		tEnv.breaks = nil
		fEnv.breaks = nil
		if s.Body != nil {
			w.checkStmtList(s.Body.List, tEnv, isTail, s.Body)
		}
		if s.Else != nil {
			w.checkStmt(s.Else, fEnv, isTail)
		}
		allBreaks := append(prevBreaks, tEnv.breaks...)
		allBreaks = append(allBreaks, fEnv.breaks...)
		switch {
		case tEnv.terminated && fEnv.terminated:
			env.terminated = true
			env.breaks = allBreaks
		case tEnv.terminated:
			*env = *fEnv
			env.breaks = allBreaks
		case fEnv.terminated:
			*env = *tEnv
			env.breaks = allBreaks
		default:
			merged := intersectFactEnvs(tEnv, fEnv)
			merged.breaks = allBreaks
			*env = *merged
		}
	case *syntax.ForStmt:
		// Kill facts at loop head written in body/cond/post (Facts 3)
		for _, lw := range w.loopWrites[s] {
			w.applyLoopWriteKill(env, lw)
		}
		var tEnv, fEnv *factEnv
		if s.Cond != nil {
			tEnv, fEnv = w.evalBoolCond(s.Cond, env)
		} else {
			tEnv = env.clone()
			fEnv = env.clone()
		}
		tEnv.breakTarget = true
		tEnv.breaks = nil
		if s.Body != nil {
			w.checkStmtList(s.Body.List, tEnv, false, s.Body)
		}
		if s.Cond == nil {
			if len(tEnv.breaks) == 0 {
				env.terminated = true
			} else {
				merged := tEnv.breaks[0].clone()
				for _, be := range tEnv.breaks[1:] {
					merged = intersectFactEnvs(merged, be)
				}
				*env = *merged
			}
		} else {
			merged := fEnv
			for _, be := range tEnv.breaks {
				merged = intersectFactEnvs(merged, be)
			}
			*env = *merged
		}
	case *syntax.RangeStmt:
		w.checkExpr(s.X, env, true)
		for _, lw := range w.loopWrites[s] {
			w.applyLoopWriteKill(env, lw)
		}
		bodyEnv := env.clone()
		bodyEnv.breakTarget = true
		bodyEnv.breaks = nil
		if s.Body != nil {
			w.checkStmtList(s.Body.List, bodyEnv, false, s.Body)
		}
		merged := env.clone()
		for _, be := range bodyEnv.breaks {
			merged = intersectFactEnvs(merged, be)
		}
		*env = *merged
	case *syntax.SwitchStmt:
		var tags []syntax.Expr
		if s.Tag != nil {
			tags = []syntax.Expr{s.Tag}
		}
		w.checkMatch(tags, s.Clauses, env, isTail)
	case *syntax.TypeSwitchStmt:
		var tags []syntax.Expr
		for _, sg := range s.Subjects {
			if sg != nil && sg.X != nil {
				tags = append(tags, sg.X)
			}
		}
		w.checkMatch(tags, s.Clauses, env, isTail)
	}
}

func (w *factFlowChecker) recordBreak(env *factEnv) {
	// Capture state into current loop's break slice via env.breaks
	env.breaks = append(env.breaks, env.clone())
}

func (w *factFlowChecker) applyLoopWriteKill(env *factEnv, lw loopWrite) {
	if !lw.place.valid() {
		return
	}
	if !lw.viaCall || lw.calleeSig == nil {
		env.killPlace(lw.place)
		return
	}
	// If call has unconditional keeps for an in-scope fact, keep only those facts;
	// kill all others overlapping lw.place (including hypotheses).
	preserved := []factItem{}
	for _, f := range env.facts {
		touches := false
		for _, a := range f.subjectPlaces() {
			if a.overlaps(lw.place) {
				touches = true
				break
			}
		}
		if touches && w.factPreservedUnconditionallyAtLoop(f, lw) {
			preserved = append(preserved, f)
		}
	}
	env.killPlace(lw.place)
	for _, p := range preserved {
		env.addFact(p)
	}
}

func (w *factFlowChecker) factPreservedUnconditionallyAtLoop(f factItem, lw loopWrite) bool {
	if f.neg {
		return false
	}
	for _, ks := range lw.calleeSig.Facts {
		if ks.Kind != syntax.FactKeeps || ks.Fn != f.fn || ks.WhenExpr != nil {
			continue
		}
		if len(ks.Args) != len(f.args) {
			continue
		}
		match := true
		for j, ka := range ks.Args {
			switch ka.Kind {
			case FactArgWild:
			case FactArgParam:
				if ka.Param < 0 || ka.Param >= len(lw.callArgs) {
					match = false
					break
				}
				cp := applyArgSteps(lw.callArgs[ka.Param], ka.Fields)
				if !cp.valid() || cp.key() != f.args[j].key() {
					match = false
				}
			default:
				match = false
			}
		}
		if match {
			return true
		}
	}
	return false
}

func (w *factFlowChecker) checkMatch(tags []syntax.Expr, clauses []*syntax.CaseClause, env *factEnv, isTail bool) {
	var givesPending *pendingOptionFact
	for i, tagExpr := range tags {
		pf := w.checkExprGives(tagExpr, env)
		if i == 0 {
			givesPending = pf
		}
	}
	if len(clauses) == 0 {
		return
	}
	var nonTerm []*factEnv
	for _, cc := range clauses {
		if cc == nil {
			continue
		}
		armEnv := env.clone()
		armEnv.breaks = nil
		if givesPending != nil && w.caseBindsSomeOrSuccess(cc) {
			w.applyCaseGives(cc, givesPending, armEnv)
		}
		w.checkStmtList(cc.Body, armEnv, isTail, cc)
		env.breaks = append(env.breaks, armEnv.breaks...)
		if !armEnv.terminated {
			nonTerm = append(nonTerm, armEnv)
		}
	}
	switch len(nonTerm) {
	case 0:
		env.terminated = true
	default:
		merged := nonTerm[0]
		for _, ne := range nonTerm[1:] {
			merged = intersectFactEnvs(merged, ne)
		}
		merged.breaks = env.breaks
		*env = *merged
	}
}

func isSomePatternNode(p *Pattern) bool {
	if p == nil {
		return false
	}
	for p.Kind == PatAs && len(p.Elems) > 0 {
		p = p.Elems[0]
	}
	if p.Kind != PatTypeTest && p.Kind != PatRecord {
		return false
	}
	n, ok := p.Type.(*Named)
	return ok && n.Obj != nil && n.Obj.Name == "Some" && n.Obj.Pkg != nil && n.Obj.Pkg.Path == "option"
}

func someStructPayloadType(t Type) (Type, bool) {
	if p, ok := optionPayloadType(t); ok {
		return p, true
	}
	if n, ok := t.(*Named); ok {
		if st, ok := n.Underlying().(*Struct); ok {
			for _, f := range st.Fields {
				if f.Name == "Value" {
					return f.Type, true
				}
			}
		}
	}
	return nil, false
}

func (w *factFlowChecker) caseBindsSomeOrSuccess(cc *syntax.CaseClause) bool {
	if len(cc.List) == 0 {
		return false
	}
	for _, pat := range cc.List {
		if isSomePatternNode(w.info.Patterns[pat]) {
			return true
		}
	}
	return false
}

func (w *factFlowChecker) applyCaseGives(cc *syntax.CaseClause, pf *pendingOptionFact, armEnv *factEnv) {
	var payloadPlace *factPlace
	for _, pat := range cc.List {
		p := w.info.Patterns[pat]
		if !isSomePatternNode(p) {
			continue
		}
		if p.Kind == PatAs && p.Var != nil {
			fp := factPlace{root: p.Var, steps: []factStep{{field: "Value"}}}
			if typ, ok := someStructPayloadType(p.Var.Type); ok {
				fp.typ = typ
			}
			payloadPlace = &fp
			break
		}
		if p.Kind == PatRecord {
			for _, fld := range p.Fields {
				if fld.Pattern != nil && fld.Pattern.Var != nil {
					fp := factPlace{root: fld.Pattern.Var, typ: fld.Pattern.Var.Type}
					payloadPlace = &fp
					break
				}
			}
			if payloadPlace != nil {
				break
			}
		}
	}
	if payloadPlace == nil {
		return
	}
	for _, gs := range pf.specs {
		if gs.Kind != syntax.FactGives || gs.Fn == nil {
			continue
		}
		if places, ok := w.substGivesFactPlaces(gs, pf.args, *payloadPlace); ok {
			var deps []factPlace
			if f, hypPlaces, fok := w.funcDecidableFormulaPlaces(gs.Fn, w.placesToBindings(places), armEnv.nonNeg, 0); fok {
				deps = hypPlaces
				if len(hypPlaces) == 0 {
					hypPlaces = places
				}
				armEnv.addHyp(f, hypPlaces)
			}
			armEnv.addFact(factItem{fn: gs.Fn, typeArgs: gs.TypeArgs, args: places, deps: deps})
		}
	}
}

func (w *factFlowChecker) checkVarSpec(sp *syntax.VarSpec, env *factEnv) {
	if sp == nil {
		return
	}
	var givesPending []*pendingOptionFact
	for _, val := range sp.Values {
		pf := w.checkExprGives(val, env)
		givesPending = append(givesPending, pf)
	}
	if sp.Pattern != nil {
		// Tuple / pattern var declarations may define vars via Defs
		syntax.Inspect(sp.Pattern, func(n syntax.Node) bool {
			if id, ok := n.(*syntax.Ident); ok {
				if v, ok := w.info.Defs[id].(*Var); ok {
					vp := factPlace{root: v, typ: v.Type}
					if r := RefinementOf(v.Type); r != nil {
						if f := refinementFormula(vp.key(), r); f != nil {
							env.addHyp(f, []factPlace{vp})
						}
					}
				}
			}
			return true
		})
		return
	}
	for i, name := range sp.Names {
		v, ok := w.info.Defs[name].(*Var)
		if !ok || v == nil {
			continue
		}
		vp := factPlace{root: v, typ: v.Type}
		if r := RefinementOf(v.Type); r != nil {
			if f := refinementFormula(vp.key(), r); f != nil {
				env.addHyp(f, []factPlace{vp})
			}
		}
		if isUnsignedType(v.Type) {
			env.nonNeg[vp.key()] = true
		}
		if !v.mut && i < len(sp.Values) {
			if lin, ok := w.callerExprLinear(sp.Values[i], env.nonNeg); ok {
				places := append([]factPlace{vp}, w.placesInExpr(sp.Values[i])...)
				env.addHyp(linearCompareFormula(syntax.EQL, dLinear{atom: vp.key()}, lin), places)
			}
		}
		if i < len(givesPending) && givesPending[i] != nil {
			pf := givesPending[i]
			if pf.callee != nil && pf.callee.Sig != nil && len(pf.callee.Sig.Results) == 1 {
				if _, isOpt := optionPayloadType(pf.callee.Sig.Results[0]); isOpt {
					env.optionGives[v] = *pf
					continue
				}
			}
			for _, gs := range pf.specs {
				if gs.Kind != syntax.FactGives || gs.Fn == nil {
					continue
				}
				if places, ok := w.substGivesFactPlaces(gs, pf.args, vp); ok {
					var deps []factPlace
					if f, hypPlaces, fok := w.funcDecidableFormulaPlaces(gs.Fn, w.placesToBindings(places), env.nonNeg, 0); fok {
						deps = hypPlaces
						if len(hypPlaces) == 0 {
							hypPlaces = places
						}
						env.addHyp(f, hypPlaces)
					}
					env.addFact(factItem{fn: gs.Fn, typeArgs: gs.TypeArgs, args: places, deps: deps})
				}
			}
		}
	}
}

func (w *factFlowChecker) checkExprGives(x syntax.Expr, env *factEnv) *pendingOptionFact {
	u := unparen(x)
	switch e := u.(type) {
	case *syntax.Ident:
		if v, ok := w.info.Uses[e].(*Var); ok {
			if pf, exists := env.optionGives[v]; exists {
				cp := pf
				return &cp
			}
		}
	case *syntax.TryExpr:
		pf := w.checkExprGives(e.X, env)
		// On try failure edge, record failure exit for boundary *T params
		w.recordBoundaryExitNode(e, nil, true)
		return pf
	case *syntax.CatchExpr:
		baseEnv := env.clone()
		pf := w.checkExprGives(e.X, env)
		allExit := true
		var mergedArms *factEnv
		for _, arm := range e.Arms {
			if arm == nil {
				continue
			}
			armEnv := baseEnv.clone()
			w.checkStmtList(arm.Body, armEnv, false, arm)
			if !armEnv.terminated {
				allExit = false
				if mergedArms == nil {
					mergedArms = armEnv
				} else {
					mergedArms = intersectFactEnvs(mergedArms, armEnv)
				}
			}
		}
		if !allExit {
			if mergedArms != nil {
				*env = *intersectFactEnvs(env, mergedArms)
			}
			return nil
		}
		return pf
	case *syntax.CallExpr:
		return w.checkCallExpr(e, env)
	}
	w.checkExpr(x, env, true)
	return nil
}

func (w *factFlowChecker) checkExpr(x syntax.Expr, env *factEnv, descendClosures bool) {
	if x == nil || w.c.typeNodes[x] {
		return
	}
	switch e := unparen(x).(type) {
	case *syntax.CallExpr:
		if id, ok := e.Fun.(*syntax.Ident); ok && id.Name == "with" {
			// `with ctx... { body }`: trailing block runs in place!
			for i, a := range e.Args {
				if i == len(e.Args)-1 {
					if lit, ok := a.(*syntax.FuncLit); ok && lit.Body != nil {
						w.checkStmtList(lit.Body.List, env, false, lit.Body)
						continue
					}
				}
				w.checkExpr(a, env, descendClosures)
			}
			if e.Trailing != nil {
				w.checkStmtList(e.Trailing.List, env, false, e.Trailing)
			}
			return
		}
		w.checkCallExpr(e, env)
		if descendClosures && e.Trailing != nil {
			w.checkStmtList(e.Trailing.List, newFactEnv(), false, e.Trailing)
		}
	case *syntax.FuncLit:
		// Closures and non-with callbacks start fresh (Facts 1)
		if descendClosures && e.Body != nil {
			litEnv := newFactEnv()
			if sig := w.info.Literals[e]; sig != nil {
				params := funcTypeParams(w.info, e.Type)
				for _, fs := range sig.Facts {
					if fs.Kind == syntax.FactGiven && fs.Fn != nil {
						if places, ok := w.substFactPlaces(fs, params, w.paramBindingsFromParams(params)); ok {
							litEnv.addFact(factItem{fn: fs.Fn, typeArgs: fs.TypeArgs, args: places})
						}
					}
				}
			}
			w.checkStmtList(e.Body.List, litEnv, false, e.Body)
		}
	case *syntax.TryExpr:
		w.checkExpr(e.X, env, descendClosures)
		w.recordBoundaryExitNode(e, nil, true)
	case *syntax.CatchExpr:
		baseEnv := env.clone()
		w.checkExpr(e.X, env, descendClosures)
		for _, arm := range e.Arms {
			armEnv := baseEnv.clone()
			w.checkStmtList(arm.Body, armEnv, false, arm)
		}
	case *syntax.BinaryExpr:
		if e.Op == syntax.LAND || e.Op == syntax.LOR {
			_, _ = w.evalBoolCond(e, env.clone())
			return
		}
		w.checkExpr(e.X, env, descendClosures)
		w.checkExpr(e.Y, env, descendClosures)
	case *syntax.UnaryExpr:
		w.checkExpr(e.X, env, descendClosures)
	case *syntax.ParenExpr:
		w.checkExpr(e.X, env, descendClosures)
	case *syntax.SelectorExpr:
		w.checkExpr(e.X, env, descendClosures)
	case *syntax.IndexExpr:
		w.checkExpr(e.X, env, descendClosures)
		for _, ix := range e.Indices {
			w.checkExpr(ix, env, descendClosures)
		}
	case *syntax.SliceExpr:
		w.checkExpr(e.X, env, descendClosures)
		w.checkExpr(e.Low, env, descendClosures)
		w.checkExpr(e.High, env, descendClosures)
	case *syntax.CompositeLit:
		for _, el := range e.Elts {
			if kv, ok := el.(*syntax.KeyValueExpr); ok {
				w.checkExpr(kv.Value, env, descendClosures)
			} else {
				w.checkExpr(el, env, descendClosures)
			}
		}
		w.checkExpr(e.Base, env, descendClosures)
	case *syntax.TupleExpr:
		for _, el := range e.Elts {
			w.checkExpr(el, env, descendClosures)
		}
	case *syntax.IfStmt:
		w.checkStmt(e, env, false)
	case *syntax.SwitchStmt:
		w.checkStmt(e, env, false)
	case *syntax.TypeSwitchStmt:
		w.checkStmt(e, env, false)
	case *syntax.ContextLit:
		if e.Body != nil {
			for _, ent := range e.Body.Entries {
				w.checkExpr(ent.Value, env, descendClosures)
			}
		}
	}
}

func (w *factFlowChecker) evalBoolCond(x syntax.Expr, env *factEnv) (tEnv, fEnv *factEnv) {
	if x == nil {
		return env.clone(), env.clone()
	}
	u := unparen(x)
	switch e := u.(type) {
	case *syntax.UnaryExpr:
		if e.Op == syntax.NOT {
			te, fe := w.evalBoolCond(e.X, env)
			return fe, te
		}
		w.checkExpr(e.X, env, true)
		return env.clone(), env.clone()
	case *syntax.BinaryExpr:
		if e.Op == syntax.LAND {
			t1, f1 := w.evalBoolCond(e.X, env)
			t2, _ := w.evalBoolCond(e.Y, t1)
			fOut := f1.clone()
			if df, places, ok := w.callerBoolFormula(e, fOut.nonNeg); ok {
				fOut.addHyp(pushNot(df, true), places)
			}
			return t2, fOut
		}
		if e.Op == syntax.LOR {
			t1, f1 := w.evalBoolCond(e.X, env)
			t2, f2 := w.evalBoolCond(e.Y, f1)
			tOut := intersectFactEnvs(t1, t2)
			for k, v := range t1.nonNeg {
				if v {
					tOut.nonNeg[k] = true
				}
			}
			for k, v := range t2.nonNeg {
				if v {
					tOut.nonNeg[k] = true
				}
			}
			if df, places, ok := w.callerBoolFormula(e, tOut.nonNeg); ok {
				tOut.addHyp(df, places)
			}
			return tOut, f2
		}
		w.checkExpr(e.X, env, true)
		w.checkExpr(e.Y, env, true)
		tOut := env.clone()
		fOut := env.clone()
		if lx, ok1 := w.callerExprLinear(e.X, tOut.nonNeg); ok1 {
			if ry, ok2 := w.callerExprLinear(e.Y, tOut.nonNeg); ok2 {
				if df := linearCompareFormula(e.Op, lx, ry); df != nil {
					places := append(w.placesInExpr(e.X), w.placesInExpr(e.Y)...)
					tOut.addHyp(df, places)
					fOut.addHyp(pushNot(df, true), places)
					for k, v := range tOut.nonNeg {
						fOut.nonNeg[k] = v
					}
				}
			}
		}
		return tOut, fOut
	case *syntax.CallExpr:
		w.checkCallExpr(e, env)
		tOut := env.clone()
		fOut := env.clone()
		ci := w.info.Calls[e]
		if ci != nil && ci.Kind == CallFunc && ci.Func != nil && w.c.isValidPureTotalFact(ci.Func) {
			if places, bindings, ok := w.callPlacesIfAllPlaces(e, ci); ok {
				var targs []Type
				if inst := w.info.Instances[e]; inst != nil {
					targs = inst.TypeArgs
				}
				var deps []factPlace
				if df, hypPlaces, dok := w.funcDecidableFormulaPlaces(ci.Func, bindings, tOut.nonNeg, 0); dok {
					deps = hypPlaces
					if len(hypPlaces) == 0 {
						hypPlaces = places
					}
					tOut.addHyp(df, hypPlaces)
					fOut.addHyp(pushNot(df, true), hypPlaces)
					for k, v := range tOut.nonNeg {
						fOut.nonNeg[k] = v
					}
				}
				tOut.addFact(factItem{fn: ci.Func, typeArgs: targs, args: places, deps: deps})
				fOut.addFact(factItem{fn: ci.Func, typeArgs: targs, args: places, deps: deps, neg: true})
			}
		}
		return tOut, fOut
	}
	w.checkExpr(x, env, true)
	return env.clone(), env.clone()
}

func (w *factFlowChecker) callerBoolFormula(x syntax.Expr, nonNeg map[string]bool) (*dFormula, []factPlace, bool) {
	u := unparen(x)
	switch e := u.(type) {
	case *syntax.UnaryExpr:
		if e.Op == syntax.NOT {
			df, ps, ok := w.callerBoolFormula(e.X, nonNeg)
			if !ok {
				return nil, nil, false
			}
			return pushNot(df, true), ps, true
		}
	case *syntax.BinaryExpr:
		if e.Op == syntax.LAND {
			l, lp, ok1 := w.callerBoolFormula(e.X, nonNeg)
			r, rp, ok2 := w.callerBoolFormula(e.Y, nonNeg)
			if ok1 && ok2 {
				return dMkAnd(l, r), append(lp, rp...), true
			}
			return nil, nil, false
		}
		if e.Op == syntax.LOR {
			l, lp, ok1 := w.callerBoolFormula(e.X, nonNeg)
			r, rp, ok2 := w.callerBoolFormula(e.Y, nonNeg)
			if ok1 && ok2 {
				return dMkOr(l, r), append(lp, rp...), true
			}
			return nil, nil, false
		}
		if lx, ok1 := w.callerExprLinear(e.X, nonNeg); ok1 {
			if ry, ok2 := w.callerExprLinear(e.Y, nonNeg); ok2 {
				if df := linearCompareFormula(e.Op, lx, ry); df != nil {
					places := append(w.placesInExpr(e.X), w.placesInExpr(e.Y)...)
					return df, places, true
				}
			}
		}
	case *syntax.CallExpr:
		ci := w.info.Calls[e]
		if ci != nil && ci.Kind == CallFunc && ci.Func != nil && w.c.isValidPureTotalFact(ci.Func) {
			if places, bindings, ok := w.callPlacesIfAllPlaces(e, ci); ok {
				if df, dok := w.funcDecidableFormula(ci.Func, bindings, nonNeg, 0); dok {
					return df, places, true
				}
			}
		}
	}
	return nil, nil, false
}

func (w *factFlowChecker) checkCallExpr(call *syntax.CallExpr, env *factEnv) *pendingOptionFact {
	ci := w.info.Calls[call]
	if ci != nil && ci.Recv != nil && ci.RecvIsParam() {
		w.checkExpr(ci.Recv, env, true)
	} else {
		w.checkExpr(call.Fun, env, true)
	}
	for _, a := range call.Args {
		w.checkExpr(a, env, true)
	}
	if ci == nil {
		return nil
	}
	sig := w.calleeSig(call, ci)
	if sig == nil {
		return nil
	}
	callBindings := w.buildCallBindings(call, ci)
	callPlaces := w.callArgPlaces(call, ci)

	// 1. Verify `given` clauses against pre-call flow env (Facts 4, 6)
	var calleeName string
	var calleePkg *Package
	switch {
	case ci.Func != nil:
		calleeName = ci.Func.Name
		calleePkg = ci.Func.Pkg
	case ci.Op != nil:
		calleeName = ci.Op.Name
	default:
		if id, ok := unparen(call.Fun).(*syntax.Ident); ok {
			calleeName = id.Name
		} else {
			calleeName = "function"
		}
	}
	for _, fs := range sig.Facts {
		if fs.Kind != syntax.FactGiven || fs.Fn == nil || w.c.isFactBad(fs.Clause) {
			continue
		}
		reqPlaces, okPlaces := w.substFactPlaces(fs, sig.Params, callBindings)
		reqBindings := w.substFactBindings(fs, callBindings)
		met := w.satisfiesFact(env, fs, reqPlaces, reqBindings, okPlaces)
		w.info.FactUses = append(w.info.FactUses, FactUse{
			Call:    call,
			Func:    ci.Func,
			Spec:    fs,
			Places:  formatPlaces(reqPlaces),
			Decided: met,
		})
		if !met {
			w.reportUnmetGiven(call, calleePkg, calleeName, fs, reqBindings, reqPlaces, okPlaces)
		}
	}

	// 2. Kill closure-captured `let mut` writes (Facts 3)
	if id, ok := unparen(call.Fun).(*syntax.Ident); ok {
		if v, ok := w.info.Uses[id].(*Var); ok {
			for _, lit := range w.varClosures[v] {
				for _, wp := range w.litWrites[lit] {
					env.killPlace(wp)
				}
			}
		}
	}
	for _, a := range call.Args {
		if lit, ok := unparen(a).(*syntax.FuncLit); ok {
			for _, wp := range w.litWrites[lit] {
				env.killPlace(wp)
			}
		} else if id, ok := unparen(a).(*syntax.Ident); ok {
			if v, ok := w.info.Uses[id].(*Var); ok {
				for _, lit := range w.varClosures[v] {
					for _, wp := range w.litWrites[lit] {
						env.killPlace(wp)
					}
				}
			}
		}
	}

	// 3. Apply borrow kills & `keeps` preservation (Facts 3, 5)
	if !w.isFactCallClean(ci) {
		borrows := w.callBorrowedPlaces(call, ci)
		if len(borrows) > 0 {
			preEnv := env.clone()
			var preserved []factItem
			for _, f := range env.facts {
				touches := false
				for _, bp := range borrows {
					for _, a := range f.subjectPlaces() {
						if a.overlaps(bp.place) {
							touches = true
							break
						}
					}
					if touches {
						break
					}
				}
				if touches && !f.neg && w.factKeptAtCall(preEnv, f, sig, callPlaces, callBindings) {
					preserved = append(preserved, f)
				}
			}
			for _, bp := range borrows {
				env.killPlace(bp.place)
			}
			for _, p := range preserved {
				env.addFact(p)
			}
		}
	}

	// 4. Apply non-`it` `gives` directly (e.g. `gives Valid(*b)`), and return `it` pending `gives`
	var hasGives bool
	for _, fs := range sig.Facts {
		if fs.Kind != syntax.FactGives || fs.Fn == nil || w.c.isFactBad(fs.Clause) {
			continue
		}
		hasGives = true
		usesIt := false
		for _, a := range fs.Args {
			if a.Kind == FactArgIt {
				usesIt = true
				break
			}
		}
		if !usesIt {
			if places, ok := w.substFactPlaces(fs, sig.Params, callBindings); ok {
				var deps []factPlace
				if f, hypPlaces, fok := w.funcDecidableFormulaPlaces(fs.Fn, w.placesToBindings(places), env.nonNeg, 0); fok {
					deps = hypPlaces
					if len(hypPlaces) == 0 {
						hypPlaces = places
					}
					env.addHyp(f, hypPlaces)
				}
				env.addFact(factItem{fn: fs.Fn, typeArgs: fs.TypeArgs, args: places, deps: deps})
			}
		}
	}
	if !hasGives {
		return nil
	}
	var targs []Type
	if inst := w.info.Instances[call]; inst != nil {
		targs = inst.TypeArgs
	}
	return &pendingOptionFact{
		callee: ci.Func,
		targs:  targs,
		args:   callBindings,
		specs:  sig.Facts,
	}
}

func (w *factFlowChecker) satisfiesFact(env *factEnv, fs FactSpec, reqPlaces []factPlace, reqBindings []factCallBinding, okPlaces bool) bool {
	// Outside-package record invariant rule (Record invariants 4): P holds on any
	// value of type T outside T's package.
	if len(fs.Args) == 1 && len(reqBindings) == 1 && reqBindings[0].typ != nil {
		if wf, _ := w.outsideWhereFact(reqBindings[0].typ); wf != nil && wf.Fn == fs.Fn {
			return true
		}
	}
	// Syntactic match on places
	if okPlaces {
		for _, f := range env.facts {
			if !f.neg && f.fn == fs.Fn && factPlacesEqual(f.args, reqPlaces) {
				return true
			}
		}
	}
	// 2-subject decidable fragment match
	goal, ok := w.funcDecidableFormula(fs.Fn, reqBindings, env.nonNeg, 0)
	if !ok {
		return false
	}
	hyps := make([]*dFormula, 0, len(env.hyps))
	for _, h := range env.hyps {
		hyps = append(hyps, h.formula)
	}
	return dDecides(hyps, env.nonNeg, goal)
}

func (w *factFlowChecker) factKeptAtCall(preEnv *factEnv, f factItem, sig *Signature, callPlaces []factPlace, callBindings []factCallBinding) bool {
	for _, ks := range sig.Facts {
		if ks.Kind != syntax.FactKeeps || ks.Fn != f.fn || len(ks.Args) != len(f.args) {
			continue
		}
		freeMap := map[string]factPlace{}
		matched := true
		for j, ka := range ks.Args {
			switch ka.Kind {
			case FactArgWild:
			case FactArgFree:
				if prev, exists := freeMap[ka.Free]; exists {
					if prev.key() != f.args[j].key() {
						matched = false
					}
				} else {
					freeMap[ka.Free] = f.args[j]
				}
			case FactArgParam:
				if ka.Param < 0 || ka.Param >= len(callPlaces) {
					matched = false
					break
				}
				cp := applyArgSteps(callPlaces[ka.Param], ka.Fields)
				if !cp.valid() || cp.key() != f.args[j].key() {
					matched = false
				}
			default:
				matched = false
			}
			if !matched {
				break
			}
		}
		if !matched {
			continue
		}
		if ks.WhenExpr == nil {
			return true
		}
		if ks.WhenFn != nil {
			wPlaces := make([]factPlace, 0, len(ks.WhenArgs))
			okAll := true
			for _, wa := range ks.WhenArgs {
				switch wa.Kind {
				case FactArgFree:
					fp, ok := freeMap[wa.Free]
					if !ok {
						okAll = false
						break
					}
					wPlaces = append(wPlaces, fp)
				case FactArgParam:
					if wa.Param < 0 || wa.Param >= len(callPlaces) {
						okAll = false
						break
					}
					cp := applyArgSteps(callPlaces[wa.Param], wa.Fields)
					if !cp.valid() {
						okAll = false
						break
					}
					wPlaces = append(wPlaces, cp)
				default:
					okAll = false
				}
			}
			if !okAll {
				continue
			}
			wBindings := w.placesToBindings(wPlaces)
			if w.satisfiesFact(preEnv, FactSpec{Fn: ks.WhenFn, Args: ks.WhenArgs}, wPlaces, wBindings, true) {
				return true
			}
			continue
		}
		// Boolean comparison `when C` (e.g. `x != r`)
		goal, ok := w.callerWhenFormula(ks.WhenExpr, sig.Params, callBindings, freeMap, preEnv.nonNeg)
		if !ok {
			continue
		}
		hyps := make([]*dFormula, 0, len(preEnv.hyps))
		for _, h := range preEnv.hyps {
			hyps = append(hyps, h.formula)
		}
		if dDecides(hyps, preEnv.nonNeg, goal) {
			return true
		}
	}
	return false
}

func (w *factFlowChecker) reportUnmetGiven(
	call *syntax.CallExpr,
	calleePkg *Package,
	calleeName string,
	fs FactSpec,
	bindings []factCallBinding,
	places []factPlace,
	okPlaces bool,
) {
	calleeLabel := calleeName
	if calleePkg != nil && calleePkg != w.c.pkg && calleePkg.Path != stdlib.PreludePath {
		calleeLabel = w.importQualifier(calleePkg) + "." + calleeName
	}
	argsText := make([]string, len(bindings))
	for i, b := range bindings {
		var fa FactArg
		if i < len(fs.Args) {
			fa = fs.Args[i]
		}
		if okPlaces && i < len(places) && places[i].valid() {
			argsText[i] = w.formatArgForDiag(fa, places[i], b.expr)
		} else if b.expr != nil {
			s := strings.TrimPrefix(exprSnippet(w.c.cur, b.expr), "&")
			if len(fa.Fields) > 0 {
				s += "." + strings.Join(fa.Fields, ".")
			}
			argsText[i] = s
		} else {
			argsText[i] = "_"
		}
	}
	argStr := strings.Join(argsText, ", ")
	needName := fs.Fn.Name
	if fs.Fn.Pkg != nil && fs.Fn.Pkg != calleePkg && fs.Fn.Pkg != w.c.pkg && fs.Fn.Pkg.Path != stdlib.PreludePath {
		needName = fs.Fn.Pkg.Name + "." + fs.Fn.Name
	}
	checkName := fs.Fn.Name
	if fs.Fn.Pkg != nil && fs.Fn.Pkg != w.c.pkg && fs.Fn.Pkg.Path != stdlib.PreludePath {
		checkName = w.importQualifier(fs.Fn.Pkg) + "." + fs.Fn.Name
	}
	w.c.errorf(call, CodeType, "%s needs %s(%s); check it first: if %s(%s) { … }", calleeLabel, needName, argStr, checkName, argStr)
}

func (w *factFlowChecker) importQualifier(pkg *Package) string {
	if w.c.cur != nil {
		for _, pn := range w.c.cur.imports {
			if pn.Pkg == pkg {
				return pn.Name
			}
		}
	}
	return pkg.Name
}

func (w *factFlowChecker) formatArgForDiag(fa FactArg, p factPlace, raw syntax.Expr) string {
	if raw != nil {
		s := strings.TrimPrefix(exprSnippet(w.c.cur, raw), "&")
		if len(fa.Fields) > 0 {
			s += "." + strings.Join(fa.Fields, ".")
		}
		return s
	}
	return p.display(nil)
}

func exprSnippet(fi *fileInfo, x syntax.Expr) string {
	if fi != nil && fi.syntax != nil && x != nil {
		s, e := int(x.Pos()), int(x.End())
		if s >= 0 && e >= s && e <= len(fi.syntax.Src) {
			return fi.syntax.Src[s:e]
		}
	}
	return "_"
}

func (w *factFlowChecker) buildCallBindings(call *syntax.CallExpr, ci *Call) []factCallBinding {
	var raw []syntax.Expr
	if ci != nil && ci.Recv != nil && ci.RecvIsParam() {
		raw = append(raw, ci.Recv)
	}
	raw = append(raw, call.Args...)
	out := make([]factCallBinding, len(raw))
	for i, a := range raw {
		var tp *factPlace
		if p, ok := w.placeOf(a); ok {
			cp := w.canonicalPlace(p)
			tp = &cp
		}
		out[i] = factCallBinding{place: tp, expr: a, typ: w.info.Types[a]}
	}
	return out
}

func (w *factFlowChecker) callArgPlaces(call *syntax.CallExpr, ci *Call) []factPlace {
	bs := w.buildCallBindings(call, ci)
	out := make([]factPlace, len(bs))
	for i, b := range bs {
		if b.place != nil {
			out[i] = *b.place
		}
	}
	return out
}

func (w *factFlowChecker) callPlacesIfAllPlaces(call *syntax.CallExpr, ci *Call) ([]factPlace, []factCallBinding, bool) {
	bs := w.buildCallBindings(call, ci)
	ps := make([]factPlace, len(bs))
	for i, b := range bs {
		if b.place == nil || !b.place.valid() {
			return nil, nil, false
		}
		ps[i] = *b.place
	}
	return ps, bs, true
}

func (w *factFlowChecker) paramBindingsFromParams(params []*Var) []factCallBinding {
	out := make([]factCallBinding, len(params))
	for i, p := range params {
		if p != nil {
			fp := factPlace{root: p, typ: p.Type}
			out[i] = factCallBinding{place: &fp, typ: p.Type}
		}
	}
	return out
}

func (w *factFlowChecker) placesToBindings(places []factPlace) []factCallBinding {
	out := make([]factCallBinding, len(places))
	for i := range places {
		p := places[i]
		out[i] = factCallBinding{place: &p, typ: p.typ}
	}
	return out
}

func (w *factFlowChecker) substFactPlaces(fs FactSpec, _ []*Var, callArgs []factCallBinding) ([]factPlace, bool) {
	out := make([]factPlace, len(fs.Args))
	for i, a := range fs.Args {
		if a.Kind != FactArgParam || a.Param < 0 || a.Param >= len(callArgs) {
			return nil, false
		}
		if callArgs[a.Param].place == nil {
			return nil, false
		}
		p := applyArgSteps(*callArgs[a.Param].place, a.Fields)
		if !p.valid() {
			return nil, false
		}
		out[i] = p
	}
	return out, true
}

func (w *factFlowChecker) substFactBindings(fs FactSpec, callArgs []factCallBinding) []factCallBinding {
	out := make([]factCallBinding, len(fs.Args))
	for i, a := range fs.Args {
		if a.Kind != FactArgParam || a.Param < 0 || a.Param >= len(callArgs) {
			continue
		}
		b := callArgs[a.Param]
		if len(a.Fields) > 0 && b.place != nil {
			p := applyArgSteps(*b.place, a.Fields)
			out[i] = factCallBinding{place: &p, typ: p.typ}
			continue
		}
		if a.Deref && b.typ != nil {
			if ptr, ok := b.typ.(*Pointer); ok {
				b.typ = ptr.Elem
			}
		}
		out[i] = b
	}
	return out
}

func (w *factFlowChecker) substGivesFactPlaces(fs FactSpec, callArgs []factCallBinding, itPlace factPlace) ([]factPlace, bool) {
	out := make([]factPlace, len(fs.Args))
	for i, a := range fs.Args {
		switch a.Kind {
		case FactArgIt:
			p := applyArgSteps(itPlace, a.Fields)
			if !p.valid() {
				return nil, false
			}
			out[i] = p
		case FactArgParam:
			if a.Param < 0 || a.Param >= len(callArgs) || callArgs[a.Param].place == nil {
				return nil, false
			}
			p := applyArgSteps(*callArgs[a.Param].place, a.Fields)
			if !p.valid() {
				return nil, false
			}
			out[i] = p
		default:
			return nil, false
		}
	}
	return out, true
}

func applyArgSteps(base factPlace, fields []string) factPlace {
	if len(fields) == 0 {
		return base
	}
	steps := make([]factStep, 0, len(base.steps)+len(fields))
	steps = append(steps, base.steps...)
	for _, f := range fields {
		steps = append(steps, factStep{field: f})
	}
	return factPlace{root: base.root, steps: steps, typ: fieldSubType(base.typ, fields)}
}

func fieldSubType(t Type, fields []string) Type {
	cur := t
	for _, name := range fields {
		if cur == nil {
			return nil
		}
		if pt, ok := under(cur).(*Pointer); ok {
			cur = pt.Elem
		}
		st, ok := under(cur).(*Struct)
		if !ok {
			return nil
		}
		var next Type
		for _, f := range st.Fields {
			if f.Name == name {
				next = f.Type
				break
			}
		}
		cur = next
	}
	return cur
}

func (w *factFlowChecker) placeOf(x syntax.Expr) (factPlace, bool) {
	p, ok := w.rawPlaceOf(x)
	if !ok {
		return factPlace{}, false
	}
	return w.canonicalPlace(p), true
}

func (w *factFlowChecker) rawPlaceOf(x syntax.Expr) (factPlace, bool) {
	if x == nil {
		return factPlace{}, false
	}
	cur := unparen(x)
	if u, ok := cur.(*syntax.UnaryExpr); ok && u.Op == syntax.AND {
		cur = unparen(u.X)
	}
	if st, ok := cur.(*syntax.StarExpr); ok {
		cur = unparen(st.X)
	}
	var rev []factStep
	for {
		switch s := cur.(type) {
		case *syntax.SelectorExpr:
			rev = append(rev, factStep{field: s.Sel.Name})
			cur = unparen(s.X)
			if st, ok := cur.(*syntax.StarExpr); ok {
				cur = unparen(st.X)
			}
		case *syntax.IndexExpr:
			if len(s.Indices) != 1 {
				return factPlace{}, false
			}
			ix := unparen(s.Indices[0])
			step := factStep{}
			if k, ok := hasNonEmptyConstant(w.info, ix); ok {
				step.index = fmt.Sprintf("%d", k)
			} else if p, ok := w.rawPlaceOf(ix); ok && p.valid() && len(p.steps) == 0 {
				step.index = p.key()
			} else {
				step.anyIx = true
				step.index = "?"
			}
			rev = append(rev, step)
			cur = unparen(s.X)
		default:
			goto done
		}
	}
done:
	id, ok := cur.(*syntax.Ident)
	if !ok {
		return factPlace{}, false
	}
	o := w.info.Uses[id]
	if o == nil {
		o = w.info.Defs[id]
	}
	v, ok := o.(*Var)
	if !ok || v == nil {
		return factPlace{}, false
	}
	slices.Reverse(rev)
	typ := w.info.Types[x]
	if typ == nil {
		typ = v.Type
	}
	return factPlace{root: v, steps: rev, typ: typ}, true
}

func (w *factFlowChecker) canonicalPlace(p factPlace) factPlace {
	cur := p
	seen := map[*Var]bool{}
	for {
		v, ok := cur.root.(*Var)
		if !ok || seen[v] {
			break
		}
		als := w.aliases[v]
		if len(als) != 1 {
			break
		}
		seen[v] = true
		base := als[0]
		steps := make([]factStep, 0, len(base.steps)+len(cur.steps))
		steps = append(steps, base.steps...)
		steps = append(steps, cur.steps...)
		cur = factPlace{root: base.root, steps: steps, typ: cur.typ}
	}
	return cur
}

func (w *factFlowChecker) placesInExpr(x syntax.Expr) []factPlace {
	var out []factPlace
	syntax.Inspect(x, func(n syntax.Node) bool {
		if ex, ok := n.(syntax.Expr); ok {
			if p, pok := w.placeOf(ex); pok {
				out = append(out, p)
				return false
			}
		}
		return true
	})
	return out
}

func funcTypeParams(info *Info, ft *syntax.FuncType) []*Var {
	var out []*Var
	if ft == nil || ft.Params == nil {
		return nil
	}
	for _, field := range ft.Params.List {
		if len(field.Names) == 0 {
			out = append(out, nil)
			continue
		}
		for _, id := range field.Names {
			v, _ := info.Defs[id].(*Var)
			out = append(out, v)
		}
	}
	return out
}

func formatPlaces(ps []factPlace) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.display(nil)
	}
	return out
}
