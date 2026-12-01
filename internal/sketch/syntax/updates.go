package syntax

// Updates functions (grammar.md, Declarations 20). `func F(p mut X, a A)
// updates G` has no written body: it means `*p = (*p).G(a)`. The decoder
// gives it that body, every node at G's position, so the checker, after
// its own rule on G (check/updates.go), and the lowering read an ordinary
// function; the formatter prints the written `updates G`.

// updatesBody is the body f's `updates G` means.
func updatesBody(f *FuncDecl) *BlockStmt {
	at, end := f.Updates.Pos(), f.Updates.End()
	var params []*Ident
	if f.Type != nil && f.Type.Params != nil {
		for _, field := range f.Type.Params.List {
			params = append(params, field.Names...)
		}
	}
	if len(params) == 0 {
		return &BlockStmt{Lbrace: at, Rbrace: end - 1}
	}
	name := func(id *Ident) *Ident { return &Ident{NamePos: at, Name: id.Name} }
	args := make([]Expr, 0, len(params)-1)
	for _, id := range params[1:] {
		args = append(args, name(id))
	}
	place := func() Expr { return &StarExpr{Star: at, X: name(params[0])} }
	call := &CallExpr{Fun: &SelectorExpr{X: &ParenExpr{Lparen: at, X: place(), Rparen: end - 1}, Sel: &Ident{NamePos: at, Name: f.Updates.Name}}, Lparen: end - 1, Args: args, Rparen: end - 1}
	assign := &AssignStmt{Lhs: []Expr{place()}, TokPos: at, Tok: ASSIGN, Rhs: []Expr{call}}
	return &BlockStmt{Lbrace: at, List: []Stmt{assign}, Rbrace: end - 1}
}
