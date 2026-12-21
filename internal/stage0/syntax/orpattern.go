package syntax

// Nested or-patterns (FK7a). A case's top level lists its alternatives
// with commas, as Go's `case a, b:` does; inside a tuple element, a record
// pattern's field and parentheses, where a comma means the next element,
// `|` separates alternatives: `case (Plan | Supplies, Cancel):`. The
// parser expands such a case into the patterns it means, one per
// combination of alternatives, in order (`case (Plan, Cancel), (Supplies,
// Cancel):`), so the checker's rules for a case with several patterns
// (rows.md, Totality 1: each binds the same names, reachability,
// totality) and the lowering hold for it unchanged. The written patterns
// stay on the clause for the formatter.
//
// Prior art: OCaml, Rust (since 1.53) and F# allow `|` at any depth of a
// pattern; Gleam and Elixir allow alternatives only at the top of a clause
// (Gleam `1 | 2 ->`, Elixir none: a guard or a second clause); Go's switch
// lists them with commas. Rust's compiler also expands an or-pattern into
// its alternatives before building the decision tree (match lowering's
// candidate splitting), as here.

// maxAlternatives bounds the patterns one case expands to: the product of
// its alternatives grows with each nested |, and a case of more is
// clearer split.
const maxAlternatives = 64

// holdsOr reports whether the pattern x holds an OrPattern.
func holdsOr(x Expr) bool {
	found := false
	Inspect(x, func(n Node) bool {
		if _, ok := n.(*OrPattern); ok {
			found = true
		}
		return !found
	})
	return found
}

// expandPattern is the patterns x means, one per combination of its
// alternatives, left to right. A node that holds no OrPattern is shared,
// not copied; a node above one is copied with its expanded children.
func expandPattern(x Expr) []Expr {
	switch x := x.(type) {
	case *OrPattern:
		var out []Expr
		for _, a := range x.Alts {
			out = append(out, expandPattern(a)...)
		}
		return out
	case *TupleExpr:
		return product(x.Elts, func(elts []Expr) Expr {
			c := *x
			c.Elts = elts
			return &c
		}, x)
	case *CompositeLit:
		return product(x.Elts, func(elts []Expr) Expr {
			c := *x
			c.Elts = elts
			return &c
		}, x)
	case *KeyValueExpr:
		return each(x.Value, x, func(v Expr) Expr {
			c := *x
			c.Value = v
			return &c
		})
	case *AsPattern:
		return each(x.X, x, func(v Expr) Expr {
			c := *x
			c.X = v
			return &c
		})
	case *ParenExpr:
		return each(x.X, x, func(v Expr) Expr {
			c := *x
			c.X = v
			return &c
		})
	}
	return []Expr{x}
}

// each is x's copies, one per pattern its child means; x itself when the
// child holds no alternative.
func each(child, x Expr, mk func(Expr) Expr) []Expr {
	alts := expandPattern(child)
	if len(alts) == 1 && alts[0] == child {
		return []Expr{x}
	}
	out := make([]Expr, len(alts))
	for i, a := range alts {
		out[i] = mk(a)
	}
	return out
}

// letAlternatives is list with each local `let P = e` whose pattern holds
// an or-pattern made the match it means (FK7b): `match e { case
// alternatives: rest }`, where rest is the statements after the let in
// list, so the alternatives' names bind over them as the let's would.
// The match's From says it was a let; the checker checks it as one
// (rows.md, Totality 6) and every later consumer reads the match. The
// parser refuses such a let with a type or with mut.
func letAlternatives(list []Stmt) []Stmt {
	for i := len(list) - 1; i >= 0; i-- {
		d, ok := list[i].(*DeclStmt)
		if !ok || len(d.Decl.Specs) != 1 {
			continue
		}
		spec := d.Decl.Specs[0]
		if spec.Pattern == nil || len(spec.Values) != 1 || !holdsOr(spec.Pattern) {
			continue
		}
		rest := append([]Stmt(nil), list[i+1:]...)
		m := alternativesMatch(d.Decl.Var, spec.Assign, spec.Values[0], spec.Pattern, rest, "let")
		list = append(list[:i:i], m)
	}
	return list
}

// forAlternatives makes a for whose element pattern holds an or-pattern
// bind the element to a name of its own and match it on each iteration
// (FK7b): `for k, v in x { b }` is `for k, e in x { match e { case
// alternatives of v: b } }`. The name is no Ergo identifier, so no source
// name meets it.
func forAlternatives(s *RangeStmt) {
	if s.Value == nil || !holdsOr(s.Value) {
		return
	}
	pat := s.Value
	elem := &Ident{NamePos: pat.Pos(), Name: forElement}
	s.Value = elem
	use := &Ident{NamePos: pat.Pos(), Name: forElement}
	m := alternativesMatch(s.For, s.Body.Lbrace, use, pat, s.Body.List, "for")
	s.Body = &BlockStmt{Lbrace: s.Body.Lbrace, List: []Stmt{m}, Rbrace: s.Body.Rbrace}
}

// forElement is the name a for with alternatives binds its element to.
const forElement = "for·element"

// alternativesMatch is `match subject { case alternatives of pat: body }`
// at kw, made from a let's or a for's pattern. Its Lbrace is the let's `=`
// (the for's `{`), so the let reads back as written (decode_view_test.go
// asWritten).
func alternativesMatch(kw, lbrace Pos, subject, pat Expr, body []Stmt, from string) *TypeSwitchStmt {
	cl := &CaseClause{Case: pat.Pos(), List: expandPattern(pat), Written: []Expr{pat}, Colon: pat.End(), Body: body}
	return &TypeSwitchStmt{Switch: kw, Subjects: []*TypeGuard{{X: subject}}, Lbrace: lbrace, Clauses: []*CaseClause{cl}, Rbrace: lastEnd(body, pat.End()) - 1, From: from}
}

// lastEnd is where the last statement of body ends, or end for none: the
// made match spans what it holds.
func lastEnd(body []Stmt, end Pos) Pos {
	if len(body) == 0 {
		return end
	}
	return body[len(body)-1].End()
}

// product is one copy of x per combination of its elements' patterns,
// the first element varying slowest; x itself when no element holds an
// alternative.
func product(elts []Expr, mk func([]Expr) Expr, x Expr) []Expr {
	combos := [][]Expr{nil}
	same := true
	for _, e := range elts {
		alts := expandPattern(e)
		if len(alts) != 1 || alts[0] != e {
			same = false
		}
		var next [][]Expr
		for _, c := range combos {
			for _, a := range alts {
				next = append(next, append(append([]Expr(nil), c...), a))
			}
		}
		combos = next
	}
	if same {
		return []Expr{x}
	}
	out := make([]Expr, len(combos))
	for i, c := range combos {
		out[i] = mk(c)
	}
	return out
}
