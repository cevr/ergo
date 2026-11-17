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
// from its parts (glue), a generic Close, a returned owned local (R10's
// Returned), a reassigned one, and what FORK's ownBodyChecks refuses.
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
	// returned are the uses that a return hands off, which this form does
	// not build (R10).
	returned map[*syntax.Ident]bool
}

// openList starts the list form of f's body when its frame is a frame
// scope: the body's checks are FORK's static ones (ownBodyChecks), and the
// uses a return hands off are recorded.
func (b *irBuilder) openList(f *check.Func) {
	if b.frame == 0 || b.own != nil || b.list != nil {
		return
	}
	b.list = &irList{owner: map[*check.Var]int{}, pending: map[*check.Var]bool{}, returned: map[*syntax.Ident]bool{}}
	b.ownBodyChecks(f.Decl.Body, &irOwn{keys: map[syntax.Node]bool{}})
	mark := func(x syntax.Expr) {
		if id, ok := unparen(x).(*syntax.Ident); ok {
			b.list.returned[id] = true
		}
	}
	syntax.Inspect(f.Decl.Body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.FuncLit:
			return false
		case *syntax.ReturnStmt:
			for _, x := range n.Results {
				mark(x)
			}
		case *syntax.ExprStmt:
			mark(n.X) // a tail that yields the local
		}
		return true
	})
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
		{K: "expr", Pos: p, X: b.ownCall("Owning", typ, p, &irExpr{K: "local", Pos: p, I: h}, &irExpr{K: "local", Pos: p, I: i}, rel)},
	}
}

// listReleaseFunc is the Go function literal that releases a value of v's
// type, typ, with its checked Close (the emitter's ownRelease and
// providerRelease): a std operation type's runtime Close, given the
// caller's task when it takes one (a Task, a Set), or a program's own
// non-generic Close.
func (b *irBuilder) listReleaseFunc(d *check.Drop, t check.Type, typ string, site syntax.Node, p irPos) *irExpr {
	cl := d.Close
	if d.Glue() || cl == nil || cl.HostClose() {
		irNo("owned local") // a generated or host release: the emitter's
	}
	x := b.temp("owned", typ, p)
	var call *irExpr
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
		call = &irExpr{K: "mcall", Pos: p, Name: memberName(cl.Op.Name), X: &irExpr{K: "local", Pos: p, I: x}, Args: args}
	case cl.Func != nil && len(cl.Func.Sig.TParams) == 0:
		px := b.temp("ownedAt", "*"+typ, p)
		c, ok := b.closeCall(irSlot{t: t, d: d}, b.env, px, p)
		if !ok || b.env < 0 {
			irNo("owned local")
		}
		end := p
		return &irExpr{K: "func", Pos: p, T: "func(" + typ + ")", Params: []int{x}, End: &end, Body: []*irStmt{
			{K: "def", Pos: p, Local: px, X: b.addrOf(x, p)},
			{K: "expr", Pos: p, X: c},
		}}
	default:
		irNo("owned local")
	}
	end := p
	return &irExpr{K: "func", Pos: p, T: "func(" + typ + ")", Params: []int{x}, End: &end, Body: []*irStmt{{K: "expr", Pos: p, X: call}}}
}

// listHand is the read e of id, a use of the owned local v that hands it
// off: the entry is given up first (v1.Hand), so the scope's End does not
// release a value another owner took (the emitter's handoff).
func (b *irBuilder) listHand(id *syntax.Ident, v *check.Var, e *irExpr) *irExpr {
	l := b.list
	if l == nil {
		irNo("owned local")
	}
	h, ok := l.owner[v]
	if !ok || l.returned[id] || b.l.info.ReturnedTemps[id] {
		irNo("owned local") // not registered on this path, or returned (R10)
	}
	return b.ownCall("Hand", b.goType(v.Type, id), e.Pos, &irExpr{K: "local", Pos: e.Pos, I: h}, e)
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

// listVisited stops a body that left an owned local unregistered.
func (b *irBuilder) listVisited() {
	if b.list != nil && len(b.reasons) == 0 && len(b.list.pending) > 0 {
		irNo("owned local")
	}
}
