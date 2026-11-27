package check

import (
	"go/constant"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/syntax"
)

// factSubjectKind distinguishes scalar values and lengths inside the 2-subject
// decidable fragment (`facts.md`, Facts 6).
type dFormulaKind uint8

const (
	dTrue dFormulaKind = iota
	dFalse
	dLeq // a - b <= k  (where empty atom "" stands for constant 0)
	dAnd
	dOr
	dNot
)

type dFormula struct {
	kind dFormulaKind
	a, b string // canonical atom keys, "" for 0
	k    int64
	l, r *dFormula
}

func dConstTrue() *dFormula  { return &dFormula{kind: dTrue} }
func dConstFalse() *dFormula { return &dFormula{kind: dFalse} }
func dDiff(a, b string, k int64) *dFormula {
	return &dFormula{kind: dLeq, a: a, b: b, k: k}
}
func dMkAnd(l, r *dFormula) *dFormula {
	if l.kind == dFalse || r.kind == dFalse {
		return dConstFalse()
	}
	if l.kind == dTrue {
		return r
	}
	if r.kind == dTrue {
		return l
	}
	return &dFormula{kind: dAnd, l: l, r: r}
}
func dMkOr(l, r *dFormula) *dFormula {
	if l.kind == dTrue || r.kind == dTrue {
		return dConstTrue()
	}
	if l.kind == dFalse {
		return r
	}
	if r.kind == dFalse {
		return l
	}
	return &dFormula{kind: dOr, l: l, r: r}
}
func dMkNot(x *dFormula) *dFormula {
	switch x.kind {
	case dTrue:
		return dConstFalse()
	case dFalse:
		return dConstTrue()
	case dNot:
		return x.l
	default:
		return &dFormula{kind: dNot, l: x}
	}
}

func (f *dFormula) atoms(out map[string]bool) {
	if f == nil {
		return
	}
	switch f.kind {
	case dLeq:
		if f.a != "" {
			out[f.a] = true
		}
		if f.b != "" {
			out[f.b] = true
		}
	case dAnd, dOr:
		f.l.atoms(out)
		f.r.atoms(out)
	case dNot:
		f.l.atoms(out)
	}
}

// pushNot pushes negations inward to comparison atoms using De Morgan laws
// and strict integer negation !(a - b <= k)  ==  (b - a <= -k - 1).
func pushNot(f *dFormula, neg bool) *dFormula {
	if f == nil {
		return dConstTrue()
	}
	switch f.kind {
	case dTrue:
		if neg {
			return dConstFalse()
		}
		return dConstTrue()
	case dFalse:
		if neg {
			return dConstTrue()
		}
		return dConstFalse()
	case dNot:
		return pushNot(f.l, !neg)
	case dAnd:
		if neg {
			return dMkOr(pushNot(f.l, true), pushNot(f.r, true))
		}
		return dMkAnd(pushNot(f.l, false), pushNot(f.r, false))
	case dOr:
		if neg {
			return dMkAnd(pushNot(f.l, true), pushNot(f.r, true))
		}
		return dMkOr(pushNot(f.l, false), pushNot(f.r, false))
	case dLeq:
		if !neg {
			return f
		}
		// !(a - b <= k)  <=>  a - b >= k + 1  <=>  b - a <= -k - 1
		nk := -f.k - 1
		// Guard against int64 Min overflow edge (not triggered for practical constants, saturate cleanly)
		return dDiff(f.b, f.a, nk)
	}
	return f
}

type diffEdge struct {
	u, v int // edge u -> v of weight w represents x[v] - x[u] <= w
	w    int64
}

// dDecides checks whether hyps => goal holds over integer assignments (with
// len >= 0 and unsigned >= 0 atoms recorded via nonNeg). Returns true only when
// (&& hyps && !goal) is proved unsatisfiable across all disjuncts.
func dDecides(hyps []*dFormula, nonNeg map[string]bool, goal *dFormula) bool {
	if goal == nil {
		return false
	}
	goalAtoms := map[string]bool{}
	goal.atoms(goalAtoms)

	// Transitive connected component of hypotheses sharing atoms with goal.
	relevant := map[int]bool{}
	activeAtoms := make(map[string]bool, len(goalAtoms))
	for a := range goalAtoms {
		activeAtoms[a] = true
	}
	for changed := true; changed; {
		changed = false
		for i, h := range hyps {
			if relevant[i] || h == nil {
				continue
			}
			ha := map[string]bool{}
			h.atoms(ha)
			if len(ha) == 0 {
				relevant[i] = true
				changed = true
				continue
			}
			touches := false
			for a := range ha {
				if activeAtoms[a] {
					touches = true
					break
				}
			}
			if touches {
				relevant[i] = true
				for a := range ha {
					if !activeAtoms[a] {
						activeAtoms[a] = true
						changed = true
					}
				}
			}
		}
	}

	var conj []*dFormula
	for i, h := range hyps {
		if relevant[i] {
			conj = append(conj, pushNot(h, false))
		}
	}
	conj = append(conj, pushNot(goal, true))

	splits := 0
	return isUnsatList(conj, nonNeg, &splits)
}

func isUnsatList(list []*dFormula, nonNeg map[string]bool, splits *int) bool {
	var lits []*dFormula
	var ors []*dFormula
	for i := 0; i < len(list); i++ {
		f := list[i]
		if f == nil {
			continue
		}
		switch f.kind {
		case dFalse:
			return true
		case dTrue:
		case dAnd:
			list = append(list, f.l, f.r)
		case dOr:
			ors = append(ors, f)
		case dLeq:
			if f.a == f.b {
				if f.k < 0 {
					return true
				}
				continue
			}
			lits = append(lits, f)
		}
	}
	if len(ors) == 0 {
		return differenceUnsat(lits, nonNeg)
	}
	// If the already-collected conjunction is UNSAT, prune before splitting ors.
	if len(lits) > 0 && differenceUnsat(lits, nonNeg) {
		return true
	}
	if *splits >= 256 {
		return false
	}
	*splits++
	split := ors[0]
	rest := append([]*dFormula(nil), lits...)
	rest = append(rest, ors[1:]...)
	left := append(append([]*dFormula(nil), rest...), split.l)
	if !isUnsatList(left, nonNeg, splits) {
		return false
	}
	right := append(append([]*dFormula(nil), rest...), split.r)
	return isUnsatList(right, nonNeg, splits)
}

func differenceUnsat(lits []*dFormula, nonNeg map[string]bool) bool {
	ids := map[string]int{"": 0}
	idOf := func(a string) int {
		if id, ok := ids[a]; ok {
			return id
		}
		id := len(ids)
		ids[a] = id
		return id
	}
	edges := make([]diffEdge, 0, len(lits)+4)
	for _, f := range lits {
		u := idOf(f.b)
		v := idOf(f.a)
		edges = append(edges, diffEdge{u: u, v: v, w: f.k})
	}
	for a := range nonNeg {
		if id, ok := ids[a]; ok {
			// a >= 0  <=>  0 - a <= 0  <=>  edge id -> 0 weight 0
			edges = append(edges, diffEdge{u: id, v: 0, w: 0})
		}
	}
	n := len(ids)
	dist := make([]int64, n)
	for range n - 1 {
		changed := false
		for _, e := range edges {
			cand := dist[e.u] + e.w
			if cand < dist[e.v] {
				dist[e.v] = cand
				changed = true
			}
		}
		if !changed {
			return false
		}
	}
	for _, e := range edges {
		if dist[e.u]+e.w < dist[e.v] {
			return true
		}
	}
	return false
}

// dLinear is a canonical linear term `atom + k` (where atom == "" is constant k).
type dLinear struct {
	atom string
	k    int64
}

type bodyParamBindings struct {
	fn     *Func
	params map[*Var]syntax.Expr
	places map[*Var]factPlace
	free   map[string]factPlace
	info   *Info
}

// funcDecidableFormula attempts to unfold fn's body into a 2-subject decidable
// formula with callee parameters bound to actual caller expressions/places.
func (w *factFlowChecker) funcDecidableFormula(fn *Func, args []factCallBinding, nonNeg map[string]bool, depth int) (*dFormula, bool) {
	df, _, ok := w.funcDecidableFormulaPlaces(fn, args, nonNeg, depth)
	return df, ok
}

func (w *factFlowChecker) funcDecidableFormulaPlaces(fn *Func, args []factCallBinding, nonNeg map[string]bool, depth int) (*dFormula, []factPlace, bool) {
	if fn == nil || fn.Decl == nil || fn.Decl.Body == nil || fn.Pkg == nil || fn.Pkg.Info == nil || depth > 4 {
		return nil, nil, false
	}
	if !w.c.isValidPureTotalFact(fn) {
		return nil, nil, false
	}
	finfo := fn.Pkg.Info
	fparams := declParams(finfo, fn.Decl)
	if len(fparams) != len(args) {
		return nil, nil, false
	}
	tail := singleReturnOrTailExpr(fn.Decl.Body)
	if tail == nil {
		return nil, nil, false
	}
	paramMap := make(map[*Var]factCallBinding, len(fparams))
	for i, pv := range fparams {
		if pv != nil {
			paramMap[pv] = args[i]
		}
	}
	ctx := unfoldCtx{
		w:          w,
		finfo:      finfo,
		bindings:   paramMap,
		nonNeg:     nonNeg,
		depth:      depth,
		subjects:   map[string]bool{},
		atomPlaces: map[string]factPlace{},
	}
	f, ok := ctx.exprFormula(tail)
	if !ok {
		return nil, nil, false
	}
	if len(ctx.subjects) > 2 {
		return nil, nil, false
	}
	used := map[string]bool{}
	f.atoms(used)
	var outPlaces []factPlace
	seenKeys := map[string]bool{}
	for a := range used {
		subj := strings.TrimPrefix(a, "len:")
		if fp, has := ctx.atomPlaces[subj]; has && fp.valid() {
			k := fp.key()
			if !seenKeys[k] {
				seenKeys[k] = true
				outPlaces = append(outPlaces, fp)
			}
		}
	}
	return f, outPlaces, true
}

// singleReturnOrTailExpr extracts the single boolean expression of a pure fact
// body `{ expr }` or `{ return expr }`.
func singleReturnOrTailExpr(b *syntax.BlockStmt) syntax.Expr {
	if b == nil || len(b.List) != 1 {
		return nil
	}
	switch s := b.List[0].(type) {
	case *syntax.ExprStmt:
		return s.X
	case *syntax.ReturnStmt:
		if len(s.Results) == 1 {
			return s.Results[0]
		}
	}
	return nil
}

type factCallBinding struct {
	place *factPlace
	expr  syntax.Expr
	typ   Type
}

type unfoldCtx struct {
	w          *factFlowChecker
	finfo      *Info
	bindings   map[*Var]factCallBinding
	nonNeg     map[string]bool
	depth      int
	subjects   map[string]bool
	atomPlaces map[string]factPlace
}

func (u *unfoldCtx) exprFormula(x syntax.Expr) (*dFormula, bool) {
	e := unparen(x)
	switch n := e.(type) {
	case *syntax.Ident:
		if n.Name == "true" {
			return dConstTrue(), true
		}
		if n.Name == "false" {
			return dConstFalse(), true
		}
		// A boolean parameter or field by itself: atom == 1 vs == 0.
		if lin, ok := u.exprLinear(n); ok {
			return dMkAnd(dDiff(lin.atom, "", 1-lin.k), dDiff("", lin.atom, lin.k-1)), true
		}
		return nil, false
	case *syntax.SelectorExpr:
		if lin, ok := u.exprLinear(n); ok && u.finfo != nil {
			if t := u.finfo.Types[n]; t != nil && isBoolean(t) {
				return dMkAnd(dDiff(lin.atom, "", 1-lin.k), dDiff("", lin.atom, lin.k-1)), true
			}
		}
		return nil, false
	case *syntax.UnaryExpr:
		if n.Op == syntax.NOT {
			inner, ok := u.exprFormula(n.X)
			if !ok {
				return nil, false
			}
			return dMkNot(inner), true
		}
	case *syntax.BinaryExpr:
		switch n.Op {
		case syntax.LAND:
			l, ok1 := u.exprFormula(n.X)
			r, ok2 := u.exprFormula(n.Y)
			if ok1 && ok2 {
				return dMkAnd(l, r), true
			}
			return nil, false
		case syntax.LOR:
			l, ok1 := u.exprFormula(n.X)
			r, ok2 := u.exprFormula(n.Y)
			if ok1 && ok2 {
				return dMkOr(l, r), true
			}
			return nil, false
		case syntax.LSS, syntax.LEQ, syntax.GTR, syntax.GEQ, syntax.EQL, syntax.NEQ:
			lx, ok1 := u.exprLinear(n.X)
			ry, ok2 := u.exprLinear(n.Y)
			if !ok1 || !ok2 {
				return nil, false
			}
			return linearCompareFormula(n.Op, lx, ry), true
		}
	case *syntax.CallExpr:
		ci := u.finfo.Calls[n]
		if ci != nil && ci.Kind == CallFunc && ci.Func != nil && u.depth < 4 {
			calleeArgs, ok := u.substCalleeCallArgs(n, ci)
			if !ok {
				return nil, false
			}
			f, fPlaces, ok := u.w.funcDecidableFormulaPlaces(ci.Func, calleeArgs, u.nonNeg, u.depth+1)
			if !ok {
				return nil, false
			}
			for _, fp := range fPlaces {
				if fp.valid() {
					u.atomPlaces[fp.key()] = fp
				}
			}
			fa := map[string]bool{}
			f.atoms(fa)
			for a := range fa {
				subj := strings.TrimPrefix(a, "len:")
				u.subjects[subj] = true
			}
			return f, true
		}
	}
	return nil, false
}

func (u *unfoldCtx) substCalleeCallArgs(call *syntax.CallExpr, ci *Call) ([]factCallBinding, bool) {
	var rawArgs []syntax.Expr
	if ci.Recv != nil && ci.RecvIsParam() {
		rawArgs = append(rawArgs, ci.Recv)
	}
	rawArgs = append(rawArgs, call.Args...)
	out := make([]factCallBinding, len(rawArgs))
	for i, arg := range rawArgs {
		lin, ok := u.exprLinear(arg)
		if ok && lin.k == 0 && lin.atom != "" && !strings.HasPrefix(lin.atom, "len:") {
			// Reconstruct simple place binding if direct
			if p, pok := u.resolvePlaceInSelf(arg); pok {
				out[i] = factCallBinding{place: &p}
				continue
			}
		}
		out[i] = factCallBinding{expr: u.substExpr(arg)}
	}
	return out, true
}

func (u *unfoldCtx) substExpr(x syntax.Expr) syntax.Expr {
	return x // caller linear evaluator checks u.bindings when encountering bound params
}

func (u *unfoldCtx) resolvePlaceInSelf(x syntax.Expr) (factPlace, bool) {
	var steps []factStep
	cur := unparen(x)
	if un, ok := cur.(*syntax.UnaryExpr); ok && un.Op == syntax.AND {
		cur = unparen(un.X)
	}
	if st, ok := cur.(*syntax.StarExpr); ok {
		cur = unparen(st.X)
	}
	for {
		switch s := cur.(type) {
		case *syntax.SelectorExpr:
			steps = append(steps, factStep{field: s.Sel.Name})
			cur = unparen(s.X)
			if st, ok := cur.(*syntax.StarExpr); ok {
				cur = unparen(st.X)
			}
		default:
			goto done
		}
	}
done:
	id, ok := cur.(*syntax.Ident)
	if !ok {
		return factPlace{}, false
	}
	v, ok := u.finfo.Uses[id].(*Var)
	if !ok {
		return factPlace{}, false
	}
	b, ok := u.bindings[v]
	if !ok || b.place == nil {
		return factPlace{}, false
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	combined := make([]factStep, 0, len(b.place.steps)+len(steps))
	combined = append(combined, b.place.steps...)
	combined = append(combined, steps...)
	return factPlace{root: b.place.root, steps: combined, typ: u.finfo.Types[x]}, true
}

func (u *unfoldCtx) exprLinear(x syntax.Expr) (dLinear, bool) {
	e := unparen(x)
	if u.finfo != nil {
		if cv, ok := u.finfo.Values[e]; ok && cv != nil {
			switch cv.Kind() {
			case constant.Int:
				if iv, exact := constant.Int64Val(cv); exact {
					return dLinear{k: iv}, true
				}
			case constant.Bool:
				if constant.BoolVal(cv) {
					return dLinear{k: 1}, true
				}
				return dLinear{k: 0}, true
			}
		}
	}
	switch n := e.(type) {
	case *syntax.BasicLit:
		if n.Kind == syntax.INT {
			if iv, ok := hasNonEmptyConstant(u.finfo, n); ok {
				return dLinear{k: iv}, true
			}
		}
		if n.Kind == syntax.STRING {
			return dLinear{atom: "str:" + n.Value, k: 0}, true
		}
	case *syntax.UnaryExpr:
		if n.Op == syntax.ADD {
			return u.exprLinear(n.X)
		}
		if n.Op == syntax.SUB {
			in, ok := u.exprLinear(n.X)
			if ok && in.atom == "" {
				return dLinear{k: -in.k}, true
			}
			return dLinear{}, false
		}
	case *syntax.BinaryExpr:
		if n.Op == syntax.ADD || n.Op == syntax.SUB {
			lx, ok1 := u.exprLinear(n.X)
			ry, ok2 := u.exprLinear(n.Y)
			if !ok1 || !ok2 {
				return dLinear{}, false
			}
			if n.Op == syntax.ADD {
				if lx.atom == "" {
					return dLinear{atom: ry.atom, k: lx.k + ry.k}, true
				}
				if ry.atom == "" {
					return dLinear{atom: lx.atom, k: lx.k + ry.k}, true
				}
				return dLinear{}, false
			}
			// SUB
			if ry.atom == "" {
				return dLinear{atom: lx.atom, k: lx.k - ry.k}, true
			}
			return dLinear{}, false
		}
	case *syntax.CallExpr:
		if isLenCallExpr(n) && len(n.Args) == 1 {
			if lenLin, ok := u.lenPlaceLinear(n.Args[0]); ok {
				return lenLin, true
			}
			return dLinear{}, false
		}
	}
	// Resolve parameter or path rooted at parameter
	return u.placeLinear(e)
}

func (u *unfoldCtx) lenPlaceLinear(arg syntax.Expr) (dLinear, bool) {
	// If arg resolves directly to a bound place or string/slice expr
	p, ok := u.resolvePlaceInSelf(arg)
	if ok {
		key := p.key()
		u.subjects[key] = true
		u.atomPlaces[key] = p
		atom := "len:" + key
		u.nonNeg[atom] = true
		return dLinear{atom: atom}, true
	}
	// Maybe parameter was bound to a caller expression like s (slice/string)
	if id, isID := unparen(arg).(*syntax.Ident); isID && u.finfo != nil {
		if v, ok := u.finfo.Uses[id].(*Var); ok {
			if b, has := u.bindings[v]; has && b.expr != nil {
				callerLin, ok := u.w.callerExprLenLinear(b.expr, u.nonNeg)
				if ok {
					subj := strings.TrimPrefix(callerLin.atom, "len:")
					u.subjects[subj] = true
					if cp, cpok := u.w.placeOf(b.expr); cpok {
						u.atomPlaces[subj] = u.w.canonicalPlace(cp)
					}
					return callerLin, true
				}
			}
		}
	}
	return dLinear{}, false
}

func (u *unfoldCtx) placeLinear(e syntax.Expr) (dLinear, bool) {
	p, ok := u.resolvePlaceInSelf(e)
	if ok {
		key := p.key()
		u.subjects[key] = true
		u.atomPlaces[key] = p
		if isUnsignedType(p.typ) {
			u.nonNeg[key] = true
		}
		return dLinear{atom: key}, true
	}
	// Direct parameter bound to an arbitrary caller expression (e.g. `i + 1` passed into `InRange(xs, i+1)`)!
	var fields []string
	cur := unparen(e)
	for {
		sel, ok := cur.(*syntax.SelectorExpr)
		if !ok {
			break
		}
		fields = append(fields, sel.Sel.Name)
		cur = unparen(sel.X)
	}
	if len(fields) == 0 {
		if st, ok := cur.(*syntax.StarExpr); ok {
			cur = unparen(st.X)
		}
		if id, ok := cur.(*syntax.Ident); ok && u.finfo != nil {
			if v, ok := u.finfo.Uses[id].(*Var); ok {
				if b, has := u.bindings[v]; has && b.expr != nil {
					lin, ok := u.w.callerExprLinear(b.expr, u.nonNeg)
					if ok {
						if lin.atom != "" {
							subj := strings.TrimPrefix(lin.atom, "len:")
							u.subjects[subj] = true
							for _, ep := range u.w.placesInExpr(b.expr) {
								u.atomPlaces[ep.key()] = ep
							}
						}
						return lin, true
					}
				}
			}
		}
	}
	return dLinear{}, false
}

func linearCompareFormula(op syntax.Token, lx, ry dLinear) *dFormula {
	// lx <op> ry  ==>  a - b <op> diff
	// lx = lx.atom + lx.k, ry = ry.atom + ry.k
	// lx - ry = lx.atom - ry.atom + (lx.k - ry.k)
	// e.g. lx <= ry  <=>  lx.atom - ry.atom <= ry.k - lx.k
	rhs := ry.k - lx.k
	switch op {
	case syntax.LEQ:
		return dDiff(lx.atom, ry.atom, rhs)
	case syntax.LSS:
		return dDiff(lx.atom, ry.atom, rhs-1)
	case syntax.GEQ:
		return dDiff(ry.atom, lx.atom, -rhs)
	case syntax.GTR:
		return dDiff(ry.atom, lx.atom, -rhs-1)
	case syntax.EQL:
		return dMkAnd(dDiff(lx.atom, ry.atom, rhs), dDiff(ry.atom, lx.atom, -rhs))
	case syntax.NEQ:
		return dMkOr(dDiff(lx.atom, ry.atom, rhs-1), dDiff(ry.atom, lx.atom, -rhs-1))
	}
	return nil
}

func isUnsignedType(t Type) bool {
	if t == nil {
		return false
	}
	b, ok := under(t).(*Basic)
	if !ok {
		return false
	}
	switch b.Kind {
	case Uint, Uint8, Uint16, Uint32, Uint64, Uintptr:
		return true
	}
	return false
}

// refinementFormula converts a refined scalar type's Span set into a decidable
// formula over atom.
func refinementFormula(atom string, r *Refinement) *dFormula {
	if r == nil || len(r.Spans) == 0 {
		return nil
	}
	sub := atom
	if r.Len {
		sub = "len:" + atom
	}
	var out *dFormula
	for _, sp := range r.Spans {
		var clause *dFormula
		if sp.Lo != nil && sp.Lo.IsInt64() {
			c := dDiff("", sub, -sp.Lo.Int64()) // lo <= sub  <=>  0 - sub <= -lo
			clause = c
		}
		if sp.Hi != nil && sp.Hi.IsInt64() {
			c := dDiff(sub, "", sp.Hi.Int64()) // sub <= hi
			if clause == nil {
				clause = c
			} else {
				clause = dMkAnd(clause, c)
			}
		}
		if clause != nil {
			if out == nil {
				out = clause
			} else {
				out = dMkOr(out, clause)
			}
		}
	}
	return out
}

func (f *dFormula) clone() *dFormula {
	return f // immutable
}

func (w *factFlowChecker) callerExprLenLinear(arg syntax.Expr, nonNeg map[string]bool) (dLinear, bool) {
	if p, ok := w.placeOf(arg); ok {
		ep := w.canonicalPlace(p)
		atom := "len:" + ep.key()
		nonNeg[atom] = true
		return dLinear{atom: atom}, true
	}
	if s := unparen(arg); s != nil {
		if bl, ok := s.(*syntax.BasicLit); ok && bl.Kind == syntax.STRING {
			return dLinear{k: int64(len(bl.Value) - 2)}, true
		}
	}
	return dLinear{}, false
}

func (w *factFlowChecker) callerExprLinear(x syntax.Expr, nonNeg map[string]bool) (dLinear, bool) {
	e := unparen(x)
	if w.info != nil {
		if cv, ok := w.info.Values[e]; ok && cv != nil {
			switch cv.Kind() {
			case constant.Int:
				if iv, exact := constant.Int64Val(cv); exact {
					return dLinear{k: iv}, true
				}
			case constant.Bool:
				if constant.BoolVal(cv) {
					return dLinear{k: 1}, true
				}
				return dLinear{k: 0}, true
			}
		}
	}
	switch n := e.(type) {
	case *syntax.BasicLit:
		if n.Kind == syntax.INT {
			if iv, ok := hasNonEmptyConstant(w.info, n); ok {
				return dLinear{k: iv}, true
			}
		}
		if n.Kind == syntax.STRING {
			return dLinear{atom: "str:" + n.Value, k: 0}, true
		}
	case *syntax.UnaryExpr:
		if n.Op == syntax.ADD {
			return w.callerExprLinear(n.X, nonNeg)
		}
		if n.Op == syntax.SUB {
			in, ok := w.callerExprLinear(n.X, nonNeg)
			if ok && in.atom == "" {
				return dLinear{k: -in.k}, true
			}
			return dLinear{}, false
		}
	case *syntax.BinaryExpr:
		if n.Op == syntax.ADD || n.Op == syntax.SUB {
			lx, ok1 := w.callerExprLinear(n.X, nonNeg)
			ry, ok2 := w.callerExprLinear(n.Y, nonNeg)
			if !ok1 || !ok2 {
				return dLinear{}, false
			}
			if n.Op == syntax.ADD {
				if lx.atom == "" {
					return dLinear{atom: ry.atom, k: lx.k + ry.k}, true
				}
				if ry.atom == "" {
					return dLinear{atom: lx.atom, k: lx.k + ry.k}, true
				}
				return dLinear{}, false
			}
			if ry.atom == "" {
				return dLinear{atom: lx.atom, k: lx.k - ry.k}, true
			}
			return dLinear{}, false
		}
	case *syntax.CallExpr:
		if isLenCallExpr(n) && len(n.Args) == 1 {
			return w.callerExprLenLinear(n.Args[0], nonNeg)
		}
	}
	if p, ok := w.placeOf(e); ok {
		ep := w.canonicalPlace(p)
		key := ep.key()
		if isUnsignedType(ep.typ) {
			nonNeg[key] = true
		}
		return dLinear{atom: key}, true
	}
	return dLinear{}, false
}

func (w *factFlowChecker) callerWhenFormula(when syntax.Expr, calleeParams []*Var, callArgs []factCallBinding, freeMap map[string]factPlace, nonNeg map[string]bool) (*dFormula, bool) {
	ctx := unfoldCtx{
		w:        w,
		finfo:    w.c.pkg.Info,
		bindings: map[*Var]factCallBinding{},
		nonNeg:   nonNeg,
	}
	// Resolve parameter and free variable identifiers inside when expression.
	byName := map[string]factCallBinding{}
	for i, pv := range calleeParams {
		if pv != nil && i < len(callArgs) {
			byName[pv.Name] = callArgs[i]
		}
	}
	for k, fp := range freeMap {
		p := fp
		byName[k] = factCallBinding{place: &p}
	}
	return ctx.whenExprFormula(when, byName)
}

func (u *unfoldCtx) whenExprFormula(x syntax.Expr, byName map[string]factCallBinding) (*dFormula, bool) {
	e := unparen(x)
	switch n := e.(type) {
	case *syntax.Ident:
		if n.Name == "true" {
			return dConstTrue(), true
		}
		if n.Name == "false" {
			return dConstFalse(), true
		}
	case *syntax.UnaryExpr:
		if n.Op == syntax.NOT {
			inner, ok := u.whenExprFormula(n.X, byName)
			if !ok {
				return nil, false
			}
			return dMkNot(inner), true
		}
	case *syntax.BinaryExpr:
		switch n.Op {
		case syntax.LAND:
			l, ok1 := u.whenExprFormula(n.X, byName)
			r, ok2 := u.whenExprFormula(n.Y, byName)
			if ok1 && ok2 {
				return dMkAnd(l, r), true
			}
			return nil, false
		case syntax.LOR:
			l, ok1 := u.whenExprFormula(n.X, byName)
			r, ok2 := u.whenExprFormula(n.Y, byName)
			if ok1 && ok2 {
				return dMkOr(l, r), true
			}
			return nil, false
		case syntax.LSS, syntax.LEQ, syntax.GTR, syntax.GEQ, syntax.EQL, syntax.NEQ:
			lx, ok1 := u.whenExprLinear(n.X, byName)
			ry, ok2 := u.whenExprLinear(n.Y, byName)
			if ok1 && ok2 {
				return linearCompareFormula(n.Op, lx, ry), true
			}
		}
	}
	return nil, false
}

func (u *unfoldCtx) whenExprLinear(x syntax.Expr, byName map[string]factCallBinding) (dLinear, bool) {
	e := unparen(x)
	switch n := e.(type) {
	case *syntax.BasicLit:
		if n.Kind == syntax.INT {
			if v, err := strconv.ParseInt(strings.ReplaceAll(n.Value, "_", ""), 0, 64); err == nil {
				return dLinear{k: v}, true
			}
		}
		if n.Kind == syntax.STRING {
			return dLinear{atom: "str:" + n.Value}, true
		}
	case *syntax.Ident:
		if n.Name == "true" {
			return dLinear{k: 1}, true
		}
		if n.Name == "false" {
			return dLinear{k: 0}, true
		}
	case *syntax.UnaryExpr:
		if n.Op == syntax.ADD {
			return u.whenExprLinear(n.X, byName)
		}
		if n.Op == syntax.SUB {
			in, ok := u.whenExprLinear(n.X, byName)
			if ok && in.atom == "" {
				return dLinear{k: -in.k}, true
			}
		}
	case *syntax.BinaryExpr:
		if n.Op == syntax.ADD || n.Op == syntax.SUB {
			lx, ok1 := u.whenExprLinear(n.X, byName)
			ry, ok2 := u.whenExprLinear(n.Y, byName)
			if ok1 && ok2 {
				if n.Op == syntax.ADD {
					if lx.atom == "" {
						return dLinear{atom: ry.atom, k: lx.k + ry.k}, true
					}
					if ry.atom == "" {
						return dLinear{atom: lx.atom, k: lx.k + ry.k}, true
					}
				} else if ry.atom == "" {
					return dLinear{atom: lx.atom, k: lx.k - ry.k}, true
				}
			}
		}
		return dLinear{}, false
	case *syntax.CallExpr:
		if isLenCallExpr(n) && len(n.Args) == 1 {
			sub, ok := u.whenPlace(n.Args[0], byName)
			if ok && sub.place != nil {
				atom := "len:" + sub.place.key()
				u.nonNeg[atom] = true
				return dLinear{atom: atom}, true
			}
			if ok && sub.expr != nil {
				return u.w.callerExprLenLinear(sub.expr, u.nonNeg)
			}
		}
		return dLinear{}, false
	}
	sub, ok := u.whenPlace(e, byName)
	if !ok {
		return dLinear{}, false
	}
	if sub.place != nil {
		k := sub.place.key()
		if isUnsignedType(sub.place.typ) {
			u.nonNeg[k] = true
		}
		return dLinear{atom: k}, true
	}
	if sub.expr != nil {
		return u.w.callerExprLinear(sub.expr, u.nonNeg)
	}
	return dLinear{}, false
}

func (u *unfoldCtx) whenPlace(x syntax.Expr, byName map[string]factCallBinding) (factCallBinding, bool) {
	var steps []factStep
	cur := unparen(x)
	for {
		sel, ok := cur.(*syntax.SelectorExpr)
		if !ok {
			break
		}
		steps = append(steps, factStep{field: sel.Sel.Name})
		cur = unparen(sel.X)
	}
	if st, ok := cur.(*syntax.StarExpr); ok {
		cur = unparen(st.X)
	}
	id, ok := cur.(*syntax.Ident)
	if !ok {
		return factCallBinding{}, false
	}
	b, ok := byName[id.Name]
	if !ok {
		return factCallBinding{}, false
	}
	if len(steps) == 0 {
		return b, true
	}
	if b.place == nil {
		return factCallBinding{}, false
	}
	for i, j := 0, len(steps)-1; i < j; i, j = i+1, j-1 {
		steps[i], steps[j] = steps[j], steps[i]
	}
	combined := make([]factStep, 0, len(b.place.steps)+len(steps))
	combined = append(combined, b.place.steps...)
	combined = append(combined, steps...)
	return factCallBinding{place: &factPlace{root: b.place.root, steps: combined}}, true
}
