package lower

// IR builder: matches and catches with patterns (FLIP F7 patterns). See
// ir_match.go and matchtree.go.
//
// A match whose cases are more than type tests (records, tuples, literals,
// bindings, several subjects) and a catch with record patterns or `case
// err:` lower through the emitter's decision tree (matchTree): the IR
// builds the same tree and writes it as IR switches, so both paths test
// the same columns in the same order and run the same arm.
//
//   - A column of a sealed interface is a "tswitch"; each case asserts its
//     variant into the case's bound local, as typeMatch does.
//   - A column of a flat union is a "switch" on its tag; each case reads
//     the variant's slot (narrow).
//   - A constant column is a "switch" with a case of constants.
//   - A record or tuple column the rows read without a test is its fields,
//     read again where a cell tests them.
//
// The tree names its columns by Go text: the subject k is "\x01k", a
// field read appends ".Field" and a type switch's narrowed value is its
// bound name. The IR reads each name back as a local and its field
// chain (path).
//
// An arm that one leaf reaches is written at that leaf. An arm that
// several leaves reach (an or-pattern, or a row the tree copied) is
// written once after the tree, where the emitter writes it behind a label:
// its leaves set its bindings, declared before the tree, and an arm
// number, and an if chain on the number runs it. A body that returns or
// yields runs the same way in both.
//
// The compiler's scope marks must not go back in the source (past,
// ir_match.go). The tree's own switches and cases open at a cursor that
// only moves on; an arm body's blocks keep their source positions, and the
// tree writes arm bodies in its own order, so a tree that would write an
// arm's blocks before blocks already written keeps the source body ("match
// tree out of source order"). An arm with no block goes anywhere. A match
// the tree does not take (the emitter's flat lowering) keeps the source
// body too ("match the tree does not take").

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// patArm is an arm of a pattern match or catch: its patterns and the
// builder of its body.
type patArm struct {
	alts []*check.Pattern
	body func() []*irStmt
}

// patTree writes one tree. Every column name the tree uses is a local of
// env with a field chain; cursor is the position the next scope opens at.
type patTree struct {
	b      *irBuilder
	site   syntax.Node
	expr   syntax.Expr // a site for constants (the first subject)
	arms   []patArm
	env    map[string]int
	consts map[string]*check.Pattern // a constant's Go text to its pattern
	ctors  map[string]check.Type     // a variant's Go type to its type
	shared map[int]bool
	armNo  int // the local of the shared arm's number, or -1
	fail   func(p irPos) []*irStmt
	cursor irPos
}

// patternMatch is a match of TypeSwitchStmt s that simpleTypeMatch does
// not take; ret and to are tailTo's.
func (b *irBuilder) patternMatch(s *syntax.TypeSwitchStmt, ret bool, to *yieldTo) []*irStmt {
	subjects := make([]syntax.Expr, len(s.Subjects))
	for i, g := range s.Subjects {
		subjects[i] = g.X
		if len(b.l.info.Releases[g]) > 0 || len(b.l.info.Releases[g.X]) > 0 {
			irNo("match subject that releases owned values")
		}
		if _, ok := b.l.info.Implicit[g.X]; ok {
			irNo("match subject with an implicit conversion")
		}
	}
	if call, ok := unparen(subjects[0]).(*syntax.CallExpr); ok && len(subjects) == 1 {
		if c := b.l.info.Calls[call]; c != nil && c.Kind == check.CallFunc && preludeGet(c.Func) {
			irNo("match on Get") // getmatch.go's comma-ok form
		}
	}
	for _, x := range subjects {
		if id, ok := unparen(x).(*syntax.Ident); ok && b.fc.scalarIdent(id) != nil {
			irNo("match on a scalar-form local")
		}
	}
	p := b.pos(s, s.Pos())
	var pre []*irStmt
	locals := make([]int, len(subjects))
	types := make([]check.Type, len(subjects))
	for i, x := range subjects {
		t := b.l.info.Types[x]
		if t == nil {
			irNo("expression without a type")
		}
		types[i] = t
		vp, v := b.value(x)
		pre = append(pre, vp...)
		at := past(p, pre)
		locals[i] = b.temp("s"+strconv.Itoa(b.next), b.goType(t, x), at)
		pre = append(pre, &irStmt{K: "def", Pos: at, Local: locals[i], X: v})
	}
	arms := make([]patArm, len(s.Clauses))
	for k, cl := range s.Clauses {
		for _, item := range cl.List {
			pt := b.l.info.Patterns[item]
			if pt == nil {
				irNo("case without its pattern")
			}
			arms[k].alts = append(arms[k].alts, pt)
		}
		body := cl.Body
		arms[k].body = func() []*irStmt { return b.arm(body, ret, to) }
	}
	fail := func(at irPos) []*irStmt {
		if !ret && to == nil {
			return nil
		}
		return []*irStmt{b.noCaseStmt(s, at)}
	}
	return append(pre, b.patternTree(s, subjects[0], locals, types, arms, fail, past(p, pre), ret && to == nil)...)
}

// catchHasPatterns reports a catch whose arms are more than type tests and
// a single `T as e` (catch's form).
func (b *irBuilder) catchHasPatterns(x *syntax.CatchExpr) bool {
	for _, a := range x.Arms {
		for _, te := range a.Types {
			p := b.l.info.Patterns[te]
			if p == nil {
				return false // catch refuses it
			}
			switch {
			case p.Kind == check.PatTypeTest:
			case p.Kind == check.PatAs && len(a.Types) == 1 && len(p.Elems) == 1 && p.Elems[0].Kind == check.PatTypeTest && p.Var != nil:
			default:
				return true
			}
		}
	}
	return false
}

// patternCatch is the catch x with patterns (the emitter's patternCatch):
// inside `if err != nil`, the tree on the one error value of the row
// type; an error no arm takes passes on (fails the frame under try,
// panics in a total catch).
func (b *irBuilder) patternCatch(x *syntax.CatchExpr, m *check.Match, partial bool) ([]*irStmt, *irExpr) {
	call := b.fallibleCall(x.X)
	if call == nil {
		irNo("catch of a non-call")
	}
	pre, v, e := b.bind(call)
	p := b.pos(x, x.Catch)
	result := -1
	if m.Result != nil {
		rt := b.goType(m.Result, x)
		if v >= 0 && b.l.info.Types[call] == nil {
			irNo("catch value of another type")
		}
		result = b.temp("caught", rt, p)
		pre = append(pre, &irStmt{K: "def", Pos: p, Local: result, X: &irExpr{K: "zero", Pos: p, T: rt}})
	}
	arms := make([]patArm, len(x.Arms))
	for k, a := range x.Arms {
		for _, te := range a.Types {
			pt := b.l.info.Patterns[te]
			if pt == nil {
				irNo("catch arm without a pattern")
			}
			arms[k].alts = append(arms[k].alts, pt)
		}
		arm := a
		arms[k].body = func() []*irStmt { return b.armBody(arm, result, m.Result) }
	}
	kind := "panic"
	if partial && b.fc.frame.fallible {
		kind = "fail"
	}
	fail := func(at irPos) []*irStmt {
		return []*irStmt{{K: kind, Pos: at, X: &irExpr{K: "local", Pos: at, I: e}}}
	}
	row := &check.Union{Variants: m.Subjects}
	tree := b.patternTree(x, call, []int{e}, []check.Type{row}, arms, fail, p, false)
	end := b.pos(x, x.Rbrace)
	ifs := &irStmt{K: "if", Pos: p, End: end, X: b.notNil(e, p), Then: tree}
	if result >= 0 && v >= 0 {
		ifs.ElsePos, ifs.ElseEnd = end, end
		val := b.variantInto(b.l.info.Types[call], m.Result, &irExpr{K: "local", Pos: end, I: v}, call)
		ifs.Else = []*irStmt{{K: "set", Pos: end, Local: result, X: val}}
	}
	pre = append(pre, ifs)
	if result < 0 {
		return pre, nil
	}
	return pre, &irExpr{K: "local", Pos: p, I: result}
}

// noCaseStmt is the emitter's defect of a match no case matched (noCase).
func (b *irBuilder) noCaseStmt(s syntax.Node, p irPos) *irStmt {
	path, line, col := b.l.locate(s, s.Pos())
	at := strconv.Itoa(line) + ":" + strconv.Itoa(col)
	if _, ok := b.l.sourceOf(s); !ok {
		at = path + ":" + at
	}
	return &irStmt{K: "panic", Pos: p, X: &irExpr{K: "const", Pos: p, T: "string", V: "ergo: defect: no case of the match at " + at + " matched"}}
}

// patternTree is the tree of the subjects in locals (of types types) over
// arms, as statements; fail writes a default that no row reaches; at is
// where the tree opens; terminates marks arm bodies that end the function
// (a returning match), so the last shared arm needs no test.
func (b *irBuilder) patternTree(site syntax.Node, expr syntax.Expr, locals []int, types []check.Type, arms []patArm, fail func(irPos) []*irStmt, at irPos, terminates bool) []*irStmt {
	vals := make([]string, len(locals))
	t := &patTree{b: b, site: site, expr: expr, arms: arms, env: map[string]int{}, consts: map[string]*check.Pattern{}, ctors: map[string]check.Type{}, shared: map[int]bool{}, armNo: -1, fail: fail, cursor: at}
	for i, l := range locals {
		vals[i] = "\x01" + strconv.Itoa(i)
		t.env[vals[i]] = l
	}
	tarms := make([]treeArm, len(arms))
	for k, a := range arms {
		tarms[k].alts = a.alts
		for _, p := range a.alts {
			t.collect(p)
		}
	}
	tree := b.fc.matchTree(site, vals, types, tarms)
	if tree == nil {
		irNo("match the tree does not take")
	}
	leaves := make([]int, len(arms))
	first := make([]*mleaf, len(arms))
	tree.walk(func(n *mnode) {
		if n.leaf != nil {
			if leaves[n.leaf.arm] == 0 {
				first[n.leaf.arm] = n.leaf
			}
			leaves[n.leaf.arm]++
		}
	})
	var out []*irStmt
	var shared []int
	for arm, k := range leaves {
		if k > 1 {
			shared = append(shared, arm)
			t.shared[arm] = true
		}
	}
	if len(shared) > 0 {
		t.armNo = b.temp("arm", "int", at)
		out = append(out, &irStmt{K: "def", Pos: at, Local: t.armNo, X: &irExpr{K: "const", Pos: at, T: "int", V: "0"}})
		for _, arm := range shared {
			for _, bd := range first[arm].binds {
				if _, dup := b.locals[bd.v]; dup {
					irNo("local declared twice")
				}
				i := b.temp(bd.v.Name, t.bindType(bd.v.Type), at)
				b.locals[bd.v] = i
				out = append(out, &irStmt{K: "var", Pos: at, Local: i})
			}
		}
	}
	out = append(out, t.node(tree)...)
	if len(shared) == 0 {
		return out
	}
	// The shared arms, after the tree, by their number: an if chain, whose
	// else blocks all end where the chain ends.
	var chain []*irStmt
	var ifs []*irStmt
	for k, arm := range shared {
		p := t.cursor
		if k == len(shared)-1 && terminates {
			// Every other path returned: only this arm is left.
			body := t.body(arms[arm])
			if len(ifs) == 0 {
				chain = body
			} else {
				last := ifs[len(ifs)-1]
				last.ElsePos, last.Else = p, body
			}
			break
		}
		cond := &irExpr{K: "bin", Pos: p, Op: "==", X: &irExpr{K: "local", Pos: p, I: t.armNo}, Y: &irExpr{K: "const", Pos: p, T: "int", V: strconv.Itoa(arm + 1)}}
		s := &irStmt{K: "if", Pos: p, X: cond}
		s.Then = t.body(arms[arm])
		s.End = t.cursor
		if len(ifs) == 0 {
			chain = []*irStmt{s}
		} else {
			last := ifs[len(ifs)-1]
			last.ElsePos, last.Else = p, []*irStmt{s}
		}
		ifs = append(ifs, s)
	}
	for _, s := range ifs {
		if s.Else != nil {
			s.ElseEnd = t.cursor
		}
	}
	return append(out, chain...)
}

// bindType is the Go type of a tree binding of type t. The row value of
// `case err:` (D-C3) is the caught Go error itself: it is admitted here,
// and only here, because the tree binds the error the catch already holds
// (a row value elsewhere needs a conversion into it the IR has no form
// for: a record field of a row type keeps the source body).
func (t *patTree) bindType(vt check.Type) string {
	if u, ok := vt.(*check.Union); ok && t.b.fc.goType(u) == "error" {
		return "error"
	}
	return t.b.goType(vt, t.site)
}

// body is arm a's statements. Their scopes (blocks) open where the
// source has them, so they must come at or after the cursor: a tree that
// would write an arm whose blocks come before ones already written keeps
// the source body. An arm with no block can go anywhere.
func (t *patTree) body(a patArm) []*irStmt {
	out := a.body()
	lo, hi, ok := blockSpan(out)
	if !ok {
		return out
	}
	if posBefore(lo, t.cursor) {
		irNo("match tree out of source order")
	}
	t.cursor = hi
	return out
}

// blockSpan is the first and last position of the blocks of list (the
// scopes the compiler opens), at any depth; ok is false when it has none.
func blockSpan(list []*irStmt) (lo, hi irPos, ok bool) {
	note := func(p irPos) {
		if p == (irPos{}) {
			return
		}
		if !ok || posBefore(p, lo) {
			lo = p
		}
		if !ok || posBefore(hi, p) {
			hi = p
		}
		ok = true
	}
	var walk func([]*irStmt)
	walk = func(list []*irStmt) {
		for _, s := range list {
			if s.Then != nil || s.Else != nil || s.Body != nil || s.Cases != nil || s.K == "if" || s.K == "while" || s.K == "count" || s.K == "range" || s.K == "switch" || s.K == "tswitch" {
				note(s.Pos)
				note(s.End)
				note(s.ElsePos)
				note(s.ElseEnd)
			}
			for _, c := range s.Cases {
				note(c.Pos)
				walk(c.Body)
			}
			walk(s.Then)
			walk(s.Else)
			walk(s.Body)
		}
	}
	walk(list)
	return lo, hi, ok
}

// collect records the constants and variant types of p and its parts by
// the Go text the tree labels its cases with (treeBuilder.head).
func (t *patTree) collect(p *check.Pattern) {
	fc := t.b.fc
	switch p.Kind {
	case check.PatConst:
		t.consts[fc.constant(p.Type, p.Value, t.site)] = p
	case check.PatTypeTest, check.PatRecord:
		t.ctors[fc.goType(p.Type)] = p.Type
	}
	for _, e := range p.Elems {
		t.collect(e)
	}
	for _, f := range p.Fields {
		t.collect(f.Pattern)
	}
}

// posBefore reports p before q in the same file.
func posBefore(p, q irPos) bool {
	return p[0] == q[0] && (p[1] < q[1] || p[1] == q[1] && p[2] < q[2])
}

// path is the column name s as an IR value: a local of env and its field
// chain.
func (t *patTree) path(s string, p irPos) *irExpr {
	parts := strings.Split(s, ".")
	l, ok := t.env[parts[0]]
	if !ok {
		irNo("match column %q", s)
	}
	e := &irExpr{K: "local", Pos: p, I: l}
	for _, f := range parts[1:] {
		e = &irExpr{K: "field", Pos: p, Name: f, X: e}
	}
	return e
}

// local is the column s in a local: itself when it is one, else a new
// local of type ct defined from it (appended to out).
func (t *patTree) local(s string, ct check.Type, out *[]*irStmt) int {
	if l, ok := t.env[s]; ok {
		return l
	}
	p := t.cursor
	l := t.b.temp("c", t.b.goType(ct, t.site), p)
	*out = append(*out, &irStmt{K: "def", Pos: p, Local: l, X: t.path(s, p)})
	t.env[s] = l
	return l
}

// node writes n.
func (t *patTree) node(n *mnode) []*irStmt {
	b := t.b
	switch {
	case n.leaf != nil:
		return t.leaf(n.leaf)
	case n.fail:
		irNo("match tree that fails outside a default")
	}
	var out []*irStmt
	p := t.cursor
	sw := &irStmt{K: "switch", Pos: p}
	var fu *flatUnion
	subj := -1
	switch {
	case n.typeSwitch:
		subj = t.local(n.operand, n.t, &out)
		if fu = b.flatOf(n.t); fu != nil {
			sw.X = b.tagOf(subj, p)
		} else if b.fc.isInterface(n.t) {
			sw.K, sw.X = "tswitch", &irExpr{K: "local", Pos: p, I: subj}
		} else {
			irNo("match column of type %s", n.t)
		}
	default:
		if b.scalarBasic(n.t) == nil {
			irNo("match on a value of type %s", n.t)
		}
		b.goType(n.t, t.site)
		sw.X = t.path(n.operand, p)
	}
	for _, c := range n.cases {
		cp := t.cursor
		ic := &irCase{Pos: cp}
		if n.typeSwitch {
			vt, ok := t.ctors[c.label]
			if !ok {
				irNo("match case %s", c.label)
			}
			gt := b.goType(vt, t.site)
			bound := b.temp(n.bound, gt, cp)
			var val *irExpr
			if fu != nil {
				k := fu.tagOf(vt)
				if k < 0 {
					irNo("case of another type")
				}
				ic.Vals = []*irExpr{{K: "const", Pos: cp, T: "uint8", V: strconv.Itoa(k)}}
				val = b.narrow(fu, subj, k, cp, t.site)
			} else {
				ic.Types = []string{gt}
				val = &irExpr{K: "assert", Pos: cp, T: gt, X: &irExpr{K: "local", Pos: cp, I: subj}}
			}
			t.env[n.bound] = bound
			ic.Body = append(ic.Body, &irStmt{K: "def", Pos: cp, Local: bound, X: val})
		} else {
			cp := t.consts[c.label]
			if cp == nil {
				irNo("match case %s", c.label)
			}
			ic.Vals = []*irExpr{b.constant(n.t, cp.Value, t.expr, ic.Pos)}
		}
		ic.Body = append(ic.Body, t.node(c.child)...)
		sw.Cases = append(sw.Cases, ic)
	}
	sw.ElsePos = t.cursor
	if n.def.fail {
		sw.Else = t.fail(t.cursor)
	} else {
		sw.Else = t.node(n.def)
		if len(sw.Else) == 0 {
			sw.Else = nil
		}
	}
	sw.End = t.cursor
	return append(out, sw)
}

// leaf writes a leaf: its arm's bindings and body, or for a shared arm the
// bindings' values and the arm's number.
func (t *patTree) leaf(lf *mleaf) []*irStmt {
	b := t.b
	var out []*irStmt
	p := t.cursor
	if t.shared[lf.arm] {
		for _, bd := range lf.binds {
			l, ok := b.locals[bd.v]
			if !ok {
				irNo("shared arm binding")
			}
			out = append(out, &irStmt{K: "set", Pos: p, Local: l, X: t.path(bd.val, p)})
		}
		return append(out, &irStmt{K: "set", Pos: p, Local: t.armNo, X: &irExpr{K: "const", Pos: p, T: "int", V: strconv.Itoa(lf.arm + 1)}})
	}
	a := t.arms[lf.arm]
	for _, bd := range lf.binds {
		if _, dup := b.locals[bd.v]; dup {
			irNo("local declared twice")
		}
		l := b.temp(bd.v.Name, t.bindType(bd.v.Type), p)
		b.locals[bd.v] = l
		out = append(out, &irStmt{K: "def", Pos: p, Local: l, X: t.path(bd.val, p)})
	}
	return append(out, t.body(a)...)
}
