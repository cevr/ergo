package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Patterns (196p, 196t; check-v1 D-B3 and D-B4). A match whose arms a Go
// type switch or expression switch cannot express (record, nested, tuple,
// bool or binding patterns, several subjects) lowers to a decision tree of
// nested Go switches that tests each value at most once on every path
// (matchtree.go, M1). The subjects are evaluated once, left to right, into
// temporaries before any test. The checker proved the match total (Info
// contract 3), so a default branch that no row reaches panics with a named
// defect (noCase) where Go needs one.
//
// A match whose tree passes its size bound, or that takes a shape the tree
// does not model, lowers flat (flatPatternMatch): one Go expressionless
// switch, each arm's condition its patterns' tests over the subjects,
// joined with || for several patterns and && inside one pattern, so a type
// assertion runs only after its test passed.
//
// Prior art: OCaml's and ReScript's matching compiler builds a decision
// tree over the clause matrix and shares tests across rows (Maranget
// 2008), with shared actions as static exceptions (Le Fessant and Maranget
// 2001); Gleam builds a decision tree (Jacobs 2021) since v1.11; Erlang
// and Elixir compile case to select_val jump tables (v3_kernel). This
// lowering builds the tree; the flat form leaves sharing to Go's compiler.

// patBind is a binding a pattern makes: Var takes the Go value val.
type patBind struct {
	v   *check.Var
	val string
}

// simpleTypeMatch reports a match a Go type switch lowers: one subject of
// an interface type, and arms of type tests, wildcards and a single `T as
// x`. A test of a sub-union (`case A as a`, types.md Unions 1) is no
// variant's case: the match takes the pattern lowering, which tests it
// (typeTest).
func (fc *funcCtx) simpleTypeMatch(s *syntax.TypeSwitchStmt) bool {
	if len(s.Subjects) != 1 || !fc.isSum(fc.typeOf(s.Subjects[0].X)) {
		return false
	}
	subject := fc.typeOf(s.Subjects[0].X)
	for _, cl := range s.Clauses {
		for _, item := range cl.List {
			p := fc.l.info.Patterns[item]
			if p == nil {
				return false
			}
			switch p.Kind {
			case check.PatWildcard:
			case check.PatTypeTest:
				if fc.subUnionTest(p.Type, subject) {
					return false
				}
			case check.PatAs:
				if len(cl.List) != 1 || len(p.Elems) != 1 || p.Elems[0].Kind != check.PatTypeTest || p.Var == nil {
					return false
				}
				if fc.subUnionTest(p.Elems[0].Type, subject) {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// subUnionTest reports a type test of want on a value of subject that
// names a declared union other than the subject's own: a sub-union, whose
// variants are some of the subject's (types.md, Unions 1).
func (fc *funcCtx) subUnionTest(want, subject check.Type) bool {
	return declaredUnion(want) && fc.goType(want) != fc.goType(subject)
}

// patternMatch lowers any other match, its arms yielding to d.
func (fc *funcCtx) patternMatch(s syntax.Stmt, subjects []syntax.Expr, clauses []*syntax.CaseClause, d dest) bool {
	if fc.l.info.Matches[s] == nil {
		ice(s, "a match with no Matches entry")
	}
	if len(clauses) == 0 {
		// A match of no arm: the checker took it as total, so a subject
		// has no value (a Never; types.md, Never) and the match never
		// runs. It is the Go panic of Unreachable, a terminating
		// statement, in every lowering; its subjects are not evaluated,
		// but a subject that names a local is read, so a local bound only
		// to be matched (`let n = q.Pop() … match n {}`) is used in Go.
		for _, x := range subjects {
			if id, ok := unparen(x).(*syntax.Ident); ok {
				if _, local := fc.l.info.Uses[id].(*check.Var); local {
					fc.line("_ = " + fc.operands([]syntax.Expr{x}, false)[0])
				}
			}
		}
		fc.line("panic(" + fc.atSite(s, s.Pos(), fc.l.rt()+".UnreachableAt("+strconv.Quote("a match on a value of a type with none")+", "+strconv.Quote(fc.l.siteText(s))+")") + ")")
		return true
	}
	vals := fc.operands(subjects, false)
	types := make([]check.Type, len(subjects))
	for i, x := range subjects {
		types[i] = fc.typeOf(x)
		if !fc.isConst(x) {
			t := fc.temp("s")
			fc.line(t + " := " + vals[i])
			fc.line("_ = " + t)
			vals[i] = t
		}
	}
	arms := fc.matchArms(clauses, d)
	if tree := fc.matchTree(s, vals, types, arms); tree != nil {
		return fc.emitMatchTree(s, tree, arms, treeExit{needed: d.needsDefault, write: func() { fc.noCase(s) }})
	}
	return fc.flatPatternMatch(s, vals, types, clauses, d)
}

// matchArms is a match's clauses as the tree's arms, each body yielding to
// d.
func (fc *funcCtx) matchArms(clauses []*syntax.CaseClause, d dest) []treeArm {
	arms := make([]treeArm, len(clauses))
	for k, cl := range clauses {
		for _, item := range cl.List {
			p := fc.l.info.Patterns[item]
			if p == nil {
				ice(item, "a case with no Patterns entry")
			}
			arms[k].alts = append(arms[k].alts, p)
		}
		arms[k].body = func() bool { return fc.scoped(cl, func() bool { return fc.yieldList(cl.Body, d) }) }
	}
	return arms
}

// flatPatternMatch lowers a match to one expressionless Go switch, an arm
// per case: the lowering of a match whose tree is too large or takes a
// shape the tree does not model (matchtree.go).
func (fc *funcCtx) flatPatternMatch(s syntax.Stmt, vals []string, types []check.Type, clauses []*syntax.CaseClause, d dest) bool {
	subjects := vals
	fc.line("switch {")
	fc.enterSwitch()
	terminates, hasDefault := true, false
	for _, cl := range clauses {
		var conds []string
		var binds [][]patBind
		always := len(cl.List) == 0
		for _, item := range cl.List {
			p := fc.l.info.Patterns[item]
			if p == nil {
				ice(item, "a case with no Patterns entry")
			}
			var tests []string
			var b []patBind
			if len(subjects) == 1 {
				fc.pattern(p, vals[0], types[0], item, &tests, &b)
			} else {
				if p.Kind != check.PatTuple || len(p.Elems) != len(subjects) {
					ice(item, "a case of a match on %d subjects is not a tuple of %d patterns", len(subjects), len(subjects))
				}
				for j, e := range p.Elems {
					fc.pattern(e, vals[j], types[j], item, &tests, &b)
				}
			}
			cond := strings.Join(tests, " && ")
			if cond == "" {
				always = true
				cond = "true"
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
		terminates = fc.scoped(cl, func() bool { return fc.yieldList(cl.Body, d) }) && terminates
		fc.depth--
	}
	if !hasDefault && d.needsDefault(terminates) {
		hasDefault = true
		fc.line("default:")
		fc.noCase(s)
	}
	fc.leaveSwitch()
	fc.line("}")
	return terminates && hasDefault
}

// bindArm declares an arm's bindings. With several patterns each binds the
// same variables (D-B3 rule 6), from whichever pattern matched.
func (fc *funcCtx) bindArm(conds []string, binds [][]patBind) {
	if len(binds) == 0 || len(binds[0]) == 0 {
		return
	}
	if len(binds) == 1 {
		for _, b := range binds[0] {
			name := fc.declare(b.v)
			fc.line(name + " := " + b.val)
			if !fc.l.reads[b.v] {
				fc.line("_ = " + name)
			}
		}
		return
	}
	for _, b := range binds[0] {
		name := fc.declare(b.v)
		fc.line("var " + name + " " + fc.goType(b.v.Type))
		if !fc.l.reads[b.v] {
			fc.line("_ = " + name)
		}
	}
	for i, list := range binds {
		head := "} else if " + conds[i] + " {"
		switch {
		case i == 0:
			head = "if " + conds[i] + " {"
		case i == len(binds)-1:
			head = "} else {"
		}
		fc.line(head)
		for _, b := range list {
			fc.line("\t" + fc.locals[b.v] + " = " + b.val)
		}
	}
	fc.line("}")
}

// pattern appends the Go tests that val, of the checked type t, matches p,
// and the bindings p makes.
func (fc *funcCtx) pattern(p *check.Pattern, val string, t check.Type, site syntax.Node, tests *[]string, binds *[]patBind) {
	switch p.Kind {
	case check.PatWildcard:
	case check.PatBind:
		if p.Var != nil {
			*binds = append(*binds, patBind{p.Var, val})
		}
	case check.PatConst:
		*tests = append(*tests, val+" == "+fc.constant(p.Type, p.Value, site))
	case check.PatTypeTest:
		fc.typeTest(p.Type, val, t, tests)
	case check.PatRecord:
		inner := fc.typeTest(p.Type, val, t, tests)
		named, ok := p.Type.(*check.Named)
		if !ok {
			ice(site, "a record pattern of the type %s", p.Type)
		}
		st, ok := named.Underlying().(*check.Struct)
		if !ok {
			ice(site, "a record pattern of the non-record %s", p.Type)
		}
		td := fc.l.typeDecl(named.Obj, site)
		for _, f := range p.Fields {
			var ft check.Type
			for _, sf := range st.Fields {
				if sf.Name == f.Name {
					ft = sf.Type
				}
			}
			goName, ok := td.fieldName[f.Name]
			if ft == nil || !ok {
				ice(site, "%s has no field %s", p.Type, f.Name)
			}
			fc.pattern(f.Pattern, inner+"."+goName, ft, site, tests, binds)
		}
	case check.PatTuple:
		tup, ok := underlying(t).(*check.Tuple)
		if !ok || len(tup.Types) != len(p.Elems) {
			ice(site, "a tuple pattern of %d elements against %s", len(p.Elems), t)
		}
		for i, e := range p.Elems {
			fc.pattern(e, val+"."+tupleField(i), tup.Types[i], site, tests, binds)
		}
	case check.PatAs:
		if len(p.Elems) != 1 {
			ice(site, "an as pattern without one inner pattern")
		}
		fc.pattern(p.Elems[0], val, t, site, tests, binds)
		if p.Var != nil {
			*binds = append(*binds, patBind{p.Var, fc.narrow(val, t, p.Var.Type)})
		}
	default:
		ice(site, "an unknown pattern kind")
	}
}

// typeTest appends the test that val, of type t, holds the type want, and
// returns val narrowed to want. A test of t itself always holds.
func (fc *funcCtx) typeTest(want check.Type, val string, t check.Type, tests *[]string) string {
	if fc.subUnionTest(want, t) && (fc.l.flatUnionOf(t) != nil || fc.l.flatUnionOf(want) != nil) {
		// A sub-union's test, `case A as a` (subunion.go).
		*tests = append(*tests, fc.subUnionTests(want, t, val, fc.site))
		return fc.unionInto(t, want, val, fc.site)
	}
	if fu := fc.l.flatUnionOf(t); fu != nil && fc.goType(want) != fc.goType(t) {
		// A flat union tests its tag (flatunion.go).
		k := fu.tagOf(want)
		if k < 0 {
			flatBail(fc.site, fu)
		}
		*tests = append(*tests, fu.test(val, k))
		return fu.flatNarrow(&fc.typeCtx, val, k)
	}
	if fu := fc.l.flatUnionOf(want); fu != nil && fc.goType(want) != fc.goType(t) {
		flatBail(fc.site, fu) // no interface value holds a flat union
	}
	if !fc.isInterface(t) || fc.goType(want) == fc.goType(t) {
		return val
	}
	if fc.l.namedRow(want) {
		// A named row is Go's error, which every error is: the test is
		// of its variants (namedrow.go), and the value narrows to it as
		// an error.
		*tests = append(*tests, fc.subUnionTests(want, t, val, fc.site))
		return fc.unionInto(t, want, val, fc.site)
	}
	*tests = append(*tests, fc.l.isHelper()+"["+fc.goType(want)+"]("+val+")")
	return val + ".(" + fc.goType(want) + ")"
}

// narrow converts val of type t to to: a type assertion out of a union or
// operation type, which the tests before it proved. A declared union is an
// interface that a row value (a Go error) does not implement statically,
// so `case U as u:` of a union that names a row (rows.md, Catch 9) asserts
// too; another interface takes val as it is.
func (fc *funcCtx) narrow(val string, t, to check.Type) string {
	if fc.subUnionTest(to, t) && (fc.l.flatUnionOf(t) != nil || fc.l.flatUnionOf(to) != nil) {
		return fc.unionInto(t, to, val, fc.site) // subunion.go
	}
	if fu := fc.l.flatUnionOf(t); fu != nil && fc.goType(to) != fc.goType(t) {
		k := fu.tagOf(to)
		if k < 0 {
			flatBail(fc.site, fu)
		}
		return fu.flatNarrow(&fc.typeCtx, val, k)
	}
	if fc.l.flatUnionOf(to) != nil && fc.goType(to) != fc.goType(t) {
		flatBail(fc.site, fc.l.flatUnionOf(to)) // an interface value narrowed to a flat union
	}
	if !fc.isInterface(t) || fc.goType(to) == fc.goType(t) {
		return val
	}
	if fc.isInterface(to) && !declaredUnion(to) {
		return val
	}
	return val + ".(" + fc.goType(to) + ")"
}

// declaredUnion reports a named union type: its Go form is the sealed
// interface its variants implement.
func declaredUnion(t check.Type) bool {
	n, ok := t.(*check.Named)
	if !ok {
		return false
	}
	_, ok = n.Underlying().(*check.Union)
	return ok
}

// tupleField is the Go field name of a tuple's i-th element.
func tupleField(i int) string { return "F" + strconv.Itoa(i) }

// underlying is the type t is defined over, at every level of definition,
// or t itself. A value of a type defined over a tuple is a Go value of a
// defined struct type, so its elements are read as its fields (C45).
func underlying(t check.Type) check.Type {
	if n, ok := t.(*check.Named); ok {
		return n.Underlying()
	}
	return t
}

// isHelper is the generic Go function that reports whether an interface
// value holds a type, emitted once.
func (l *lowerer) isHelper() string {
	name := l.pkgName(pkgKey{"is", nil}, "ergoIs")
	key := pkgKey{"is", nil}
	if !l.texts[key] {
		l.texts[key] = true
		l.gen.WriteString("func " + name + "[T any](x any) bool {\n\t_, ok := x.(T)\n\treturn ok\n}\n\n")
	}
	return name
}

// letPattern lowers a let that destructures: `let P = e`, whose pattern the
// checker proved irrefutable (D-B5), so it binds with no test; `let q, r =
// e` over a tuple (196t); and `let a, b = x, y`, evaluated left to right.
func (fc *funcCtx) letPattern(spec *syntax.VarSpec) {
	bindAll := func(binds []patBind) {
		for _, b := range binds {
			name := fc.declare(b.v)
			fc.line("var " + name + " " + fc.goType(b.v.Type) + " = " + b.val)
			if !fc.l.reads[b.v] {
				fc.line("_ = " + name)
			}
		}
		// Each owned name receives its value in this step (R8), and the
		// let's temporaries end with it (R43).
		for _, b := range binds {
			fc.ownVar(b.v, spec)
		}
		fc.releaseAt(spec)
	}
	switch {
	case spec.Pattern != nil && len(spec.Values) == 1:
		p := fc.l.info.Patterns[spec.Pattern]
		if p == nil {
			ice(spec.Pattern, "a let pattern with no Patterns entry")
		}
		if fc.tupleLet(spec, p) {
			return
		}
		x := spec.Values[0]
		t := fc.typeOf(x)
		if c, ok := fc.l.info.Implicit[x]; ok {
			t = c.To
		}
		v := fc.temp("p")
		fc.line(v + " := " + fc.assigned(x))
		fc.line("_ = " + v)
		var tests []string
		var binds []patBind
		fc.pattern(p, v, t, spec.Pattern, &tests, &binds)
		bindAll(binds)
	case spec.Pattern == nil && len(spec.Values) == 1 && len(spec.Names) > 1:
		x := spec.Values[0]
		tup, ok := underlying(fc.typeOf(x)).(*check.Tuple)
		if !ok || len(tup.Types) != len(spec.Names) {
			unreachable(spec, ruleLetNames, "a let of %d names whose value is not a tuple of %d elements", len(spec.Names), len(spec.Names))
		}
		v := fc.temp("p")
		fc.line(v + " := " + fc.value(x))
		fc.line("_ = " + v)
		var binds []patBind
		for i, id := range spec.Names {
			if w, ok := fc.l.info.Defs[id].(*check.Var); ok {
				binds = append(binds, patBind{w, fc.elemAt(x, i, v+"."+tupleField(i))})
			}
		}
		bindAll(binds)
	case spec.Pattern == nil && len(spec.Values) == len(spec.Names):
		vals := fc.operands(spec.Values, true)
		var binds []patBind
		for i, id := range spec.Names {
			if w, ok := fc.l.info.Defs[id].(*check.Var); ok {
				binds = append(binds, patBind{w, vals[i]})
			} else if !fc.isConst(spec.Values[i]) {
				fc.line("_ = " + vals[i])
			}
		}
		bindAll(binds)
	default:
		ice(spec, "a let whose names and values do not pair")
	}
}
