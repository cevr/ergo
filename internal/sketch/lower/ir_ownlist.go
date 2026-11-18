package lower

// IR builder: owned locals in a frame scope, the list form (FLIP F7
// OPC-LIST; the split with FORK is run-dir OPC-LIST/fork-hook.md).
//
// A body whose frame is a frame scope (GP-FRAME's openScope: it starts a
// task, registers an exit action or receives a Task; or a plain frame,
// v1.NewOwnerScope, that the static form declines, OPC-LIST2) owns its
// values in the scope's list, as the emitter's own, owning and ownRelease write
// them (release.go): each owned local gets its handle from the scope,
//
//	h := (&fs).Owner()
//	v1.Owning(h, v, func(x T) { x.Close(env.task) })
//
// a hand-off (Info.Handoffs: an own receiver such as a Task's Wait, an own
// parameter) gives up the handle's entry (v1.Hand), a scope that ends
// inside the frame releases its values (h.Release(), Info.Releases), and
// the scope's End, which openScope defers, releases the rest at the exit,
// last registered first.
//
// Not built yet, refused as before: a value whose release is generated
// from its parts (glue), a reassigned owned local, and
// what FORK's ownBodyChecks refuses but a try's failure exit.
//
// Prior art: Swift's and Rust's drops are static, per scope, as the
// static form is; a frame that starts tasks needs a dynamic list because
// a task's owner outlives the call that started it (Trio's nursery,
// Kotlin's coroutineScope own their children the same way).

import (
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	v1 "ergo.local/prototype/runtime/v1"
)

// irList is the frame scope's owned locals being built.
type irList struct {
	owner   map[*check.Var]int  // each registered local's *v1.Owned local
	pending map[*check.Var]bool // bound and not yet registered (listLet)
	// keys are the places with planned releases (Info.Releases) the
	// builder has not reached yet (releaseAt deletes each).
	keys map[syntax.Node]bool
	// ret is the local the return being built hands off (listReturning),
	// kept in its entry until the exit (R10; the emitter's fc.returned).
	ret *syntax.Ident
}

// openList starts the list form of f's body when its frame is a frame
// scope: the body's checks are FORK's static ones (ownBodyChecks), but
// for a try's failure exit, which the scope's End releases from the list.
func (b *irBuilder) openList(f *check.Func) {
	if b.frame == 0 || b.own != nil || b.list != nil {
		return
	}
	b.list = &irList{owner: map[*check.Var]int{}, pending: map[*check.Var]bool{}, keys: map[syntax.Node]bool{}}
	b.ownBodyChecks(f.Decl.Body, &irOwn{keys: b.list.keys})
	// The body's own scope ends at the frame's exit: the scope's End
	// releases its values, in the same order (last registered first).
	delete(b.list.keys, f.Decl.Body)
	// A field taken in place (Info.FieldTakes, R39) leaves its record's
	// entry through v1.Owned.TakeField, which this form does not write:
	// the generated release would release the field again.
	syntax.Inspect(f.Decl.Body, func(n syntax.Node) bool {
		if sel, ok := n.(*syntax.SelectorExpr); ok {
			if _, taken := b.l.info.FieldTakes[sel]; taken {
				irNo("owned local")
			}
		}
		return true
	})
	// A place whose plan names no owned local or owned temporary (a for
	// header's plain temporaries) has nothing for releaseAt to write.
	for k := range b.list.keys {
		if !b.listReleases(b.l.info.Releases[k]) {
			delete(b.list.keys, k)
		}
	}
}

// listReleases reports a plan rs with a value releaseAt releases or
// refuses: an owned local, or an owned temporary.
func (b *irBuilder) listReleases(rs []check.Release) bool {
	for _, r := range rs {
		if r.Var != nil && b.l.info.OwnedVars[r.Var] != nil || r.Var == nil && b.l.info.OwnedTemps[r.Temp] != nil {
			return true
		}
	}
	return false
}

// listReturning marks x, when it is a local, as the value the return
// being built hands off (ret, a return or a tail: the emitter's
// fc.returned); the result undoes the mark.
func (b *irBuilder) listReturning(x syntax.Expr) func() {
	l := b.list
	if l == nil {
		return func() {}
	}
	prev := l.ret
	l.ret, _ = unparen(x).(*syntax.Ident)
	return func() { l.ret = prev }
}

// listScope is the runtime constructor of a frame scope: a plain frame,
// which opens it only for its owned values, opens an owner scope, whose
// end is no interruption point (the emitter's openFrame).
func listScope(fr *frame) string {
	if fr.plain {
		return "NewOwnerScope"
	}
	return "NewScope"
}

// listParams opens the list form of f's body and registers its taken
// parameters, params, each in its own entry, before the body runs (the
// emitter's ownVar on a parameter).
func (b *irBuilder) listParams(f *check.Func, params []*check.Var) []*irStmt {
	if !b.l.ownsParams(params) {
		return nil
	}
	b.openList(f)
	var out []*irStmt
	for _, v := range params {
		if v == nil || b.l.info.OwnedVars[v] == nil {
			continue
		}
		i, ok := b.locals[v]
		if !ok {
			irNo("owned parameters")
		}
		out = append(out, b.listLet(v, i, f.Decl)...)
	}
	return out
}

// listPending records an owned local bound in a frame scope.
func (b *irBuilder) listPending(v *check.Var) {
	if b.list == nil {
		irNo("owned local")
	}
	b.list.pending[v] = true
}

// listLet registers v, bound to the local i, in its own entry of the
// frame scope's list, right after the binding: the step that receives
// the value (R8; the emitter's own).
func (b *irBuilder) listLet(v *check.Var, i int, site syntax.Node) []*irStmt {
	d := b.l.info.OwnedVars[v]
	if d == nil {
		return nil
	}
	if b.list == nil {
		irNo("owned local")
	}
	delete(b.list.pending, v)
	if _, again := b.list.owner[v]; again {
		irNo("owned local") // a second registration: reassignOwned's form
	}
	p := b.pos(site, site.Pos())
	typ := b.goType(v.Type, site)
	rel := b.listReleaseFunc(d, v.Type, typ, site, p)
	h := b.temp("own", "*"+b.spelling(b.l.rt()+".Owned"), p)
	b.list.owner[v] = h
	b.keepImport("var _ = " + b.l.rt() + ".NewScope")
	owner := &irExpr{K: "mcall", Pos: p, Name: "Owner", X: b.frameArg(p)}
	return []*irStmt{
		{K: "def", Pos: p, Local: h, X: owner},
		{K: "expr", Pos: p, X: b.ownCall(listOwning(d), typ, p, &irExpr{K: "local", Pos: p, I: h}, &irExpr{K: "local", Pos: p, I: i}, rel)},
	}
}

// ownSite is the owning frame's declaration, where a generic Close's type
// arguments are read (closeCall): the static frame's, or the list form's
// body's.
func (b *irBuilder) ownSite() syntax.Node {
	if b.own != nil {
		return b.own.site
	}
	return b.fc.site
}

// listReleaseFunc is the Go function literal that releases a value of v's
// type, typ, at the scope's end: with its checked Close (the emitter's
// ownRelease and providerRelease), or its generated release, part by part
// (listGlueFunc, ir_glue.go; v1.OwningParts).
func (b *irBuilder) listReleaseFunc(d *check.Drop, t check.Type, typ string, site syntax.Node, p irPos) *irExpr {
	if d.Glue() {
		return b.listGlueFunc(d, typ, site, p) // ir_glue.go (OPC-GLUE)
	}
	x := b.temp("owned", typ, p)
	end := p
	return &irExpr{K: "func", Pos: p, T: "func(" + typ + ")", Params: []int{x}, End: &end, Body: b.listClose(d, t, typ, x, site, p)}
}

// listClose is the statements that release x, a local of d's type t (Go
// type typ), with its checked Close: a std operation type's runtime Close,
// given the caller's task when it takes one (a Task, a Set), or a
// program's own Close, a generic one with the value's type arguments
// (closeCall).
func (b *irBuilder) listClose(d *check.Drop, t check.Type, typ string, x int, site syntax.Node, p irPos) []*irStmt {
	cl := d.Close
	if cl == nil || cl.HostClose() {
		irNo("owned local") // a host release: the emitter's
	}
	switch {
	case cl.Func == nil && cl.Op != nil:
		n, ok := cl.Receiver.(*check.Named)
		if !ok || !b.l.runtimeNamed(n, site) || !strings.HasPrefix(typ, "*") {
			irNo("owned local")
		}
		name := n.Obj.Name + "." + cl.Op.Name
		if _, bound := runtimeBindings()[name]; !bound {
			irNo("owned local")
		}
		body, err := runtimeBody(name)
		if err != nil || len(body.Params) != 0 || len(body.Results) != 0 {
			irNo("owned local")
		}
		var args []*irExpr
		for _, h := range body.Hidden {
			if h != v1.CallerTask || b.env < 0 {
				irNo("owned local")
			}
			args = append(args, &irExpr{K: "field", Pos: p, Name: envTask, X: &irExpr{K: "local", Pos: p, I: b.env}})
		}
		return []*irStmt{{K: "expr", Pos: p, X: &irExpr{K: "mcall", Pos: p, Name: memberName(cl.Op.Name), X: &irExpr{K: "local", Pos: p, I: x}, Args: args}}}
	case cl.Func != nil:
		px := b.temp("ownedAt", "*"+typ, p)
		c, ok := b.closeCall(irSlot{t: t, d: d}, b.env, px, p)
		if !ok || b.env < 0 {
			irNo("owned local")
		}
		return []*irStmt{
			{K: "def", Pos: p, Local: px, X: b.addrOf(x, p)},
			{K: "expr", Pos: p, X: c},
		}
	}
	irNo("owned local")
	return nil
}

// listHand is the read e of id, a use of the owned local v that hands it
// off: the entry is given up first (v1.Hand), so the scope's End does not
// release a value another owner took; a returned local is kept in it
// until the exit (v1.Returned, R10), so a defect in a later release of the
// frame releases it too (the emitter's handoff).
func (b *irBuilder) listHand(id *syntax.Ident, v *check.Var, e *irExpr) *irExpr {
	l := b.list
	if l == nil {
		irNo("owned local")
	}
	h, ok := l.owner[v]
	if !ok {
		irNo("owned local") // not registered on this path
	}
	name := "Hand"
	switch {
	case id == l.ret:
		name = "Returned"
	case b.l.info.ReturnedTemps[id]:
		irNo("owned local") // an arm's tail of a returned if or match
	}
	return b.ownCall(name, b.goType(v.Type, id), e.Pos, &irExpr{K: "local", Pos: e.Pos, I: h}, e)
}

// listRelease releases v's entry where its scope ends inside the frame
// (Info.Releases; the emitter's Owned.Release): a handed-off entry is
// already empty, and Release ignores it.
func (b *irBuilder) listRelease(v *check.Var, p irPos) *irStmt {
	if b.list == nil {
		irNo("statement that releases owned values")
	}
	h, ok := b.list.owner[v]
	if !ok {
		irNo("statement that releases owned values") // not registered on this path
	}
	return &irStmt{K: "expr", Pos: p, X: &irExpr{K: "mcall", Pos: p, Name: "Release", X: &irExpr{K: "local", Pos: p, I: h}}}
}

// listVisited stops a body that left an owned local unregistered, or a
// place with planned releases unreached (a scope the builder does not
// release yet, such as a catch arm's: its values would wait for the
// frame's exit), as the static form's ownVisited does.
func (b *irBuilder) listVisited() {
	if b.list == nil || len(b.reasons) > 0 {
		return
	}
	if len(b.list.keys) > 0 {
		irNo("statement that releases owned values")
	}
	if len(b.list.pending) > 0 {
		irNo("owned local")
	}
}
