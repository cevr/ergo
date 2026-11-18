package lower

// IR builder: a value's generated release, part by part (FLIP OPC-GLUE),
// the emitter's glue (release.go glueWith, glueGen) on the IR for the
// frame scope's list form (ir_ownlist.go).
//
// The release is one Go function literal registered with v1.OwningParts:
//
//	func(x T, taken uint64) {
//		drop := (&fs).Drop()
//		var release1 func(U) // a type reached more than once, or from itself
//		release1 = func(y U) { … }
//		drop.Part(func() { x's own Close })
//		if taken&(1<<k) == 0 { part := x.F; … }   // fields, last declared first
//		for i := len(x.Es) - 1; i >= 0; i-- { … } // elements, last first
//		drop.End()
//	}
//
// Each part's checked Close runs through the one v1.Drop, after an earlier
// part's defect, every defect kept (R9). Not built yet, refused as before
// ("owned local"): a Map's values, an operation type's drained values, a
// union's active variant.
//
// Prior art: Rust's drop glue and Swift's value witness destroy are the
// same recursive walk, generated per type; both are static functions,
// where this one is a literal per registration, as the emitter writes it.

import (
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// irGlue is one generated release being built.
type irGlue struct {
	b     *irBuilder
	p     irPos
	site  syntax.Node
	drop  int                     // the *v1.Drop local
	fns   map[*check.Drop]int     // each local release function's local
	defs  map[*check.Drop]*irStmt // its definition
	order []*check.Drop
}

// listOwning is the registration of a value whose release is d: its
// generated release takes the fields taken in place (v1.OwningParts).
func listOwning(d *check.Drop) string {
	if d.Glue() {
		return "OwningParts"
	}
	return "Owning"
}

// listGlueFunc is the Go function literal that releases a value of d's
// type, typ, part by part, skipping the top record's fields set in its
// taken mask (the emitter's ownRelease of a generated release).
func (b *irBuilder) listGlueFunc(d *check.Drop, typ string, site syntax.Node, p irPos) *irExpr {
	g := &irGlue{b: b, p: p, site: site, fns: map[*check.Drop]int{}, defs: map[*check.Drop]*irStmt{}}
	x := b.temp("owned", typ, p)
	taken := b.temp("taken", "uint64", p)
	g.drop = b.temp("drop", "*"+b.spelling(b.l.rt()+".Drop"), p)
	top := g.parts(d, x, taken)
	body := []*irStmt{{K: "def", Pos: p, Local: g.drop, X: &irExpr{K: "mcall", Pos: p, Name: "Drop", X: b.frameArg(p)}}}
	for _, n := range g.order {
		body = append(body, &irStmt{K: "var", Pos: p, Local: g.fns[n]})
	}
	for _, n := range g.order {
		body = append(body, g.defs[n])
	}
	body = append(body, top...)
	body = append(body, &irStmt{K: "expr", Pos: p, X: &irExpr{K: "mcall", Pos: p, Name: "End", X: g.local(g.drop)}})
	end := p
	return &irExpr{K: "func", Pos: p, T: "func(" + typ + ", uint64)", Params: []int{x, taken}, End: &end, Body: body}
}

func (g *irGlue) local(i int) *irExpr { return &irExpr{K: "local", Pos: g.p, I: i} }

func (g *irGlue) num(n int) *irExpr {
	return &irExpr{K: "const", Pos: g.p, T: "int", V: strconv.Itoa(n)}
}

func (g *irGlue) bin(op string, x, y *irExpr) *irExpr {
	return &irExpr{K: "bin", Pos: g.p, Op: op, X: x, Y: y}
}

// release is the statements that release the local x, a value of d's
// type: one part, its checked Close, or the call of d's local function.
func (g *irGlue) release(d *check.Drop, x int) []*irStmt {
	if !d.Glue() {
		return g.part(d, x)
	}
	fn, ok := g.fns[d]
	if !ok {
		b, p := g.b, g.p
		typ := b.goType(d.Type, g.site)
		fn = b.temp("release", "func("+typ+")", p)
		g.fns[d] = fn
		g.order = append(g.order, d)
		y := b.temp("v", typ, p)
		end := p
		// Set before its parts: a type reached from itself calls it.
		def := &irStmt{K: "set", Pos: p, Local: fn}
		g.defs[d] = def
		def.X = &irExpr{K: "func", Pos: p, T: "func(" + typ + ")", Params: []int{y}, End: &end, Body: g.parts(d, y, -1)}
	}
	return []*irStmt{{K: "expr", Pos: g.p, X: &irExpr{K: "vcall", Pos: g.p, X: g.local(fn), Args: []*irExpr{g.local(x)}}}}
}

// part is one part's release: the checked Close of d's type on x, run by
// the drop (v1.Drop.Part).
func (g *irGlue) part(d *check.Drop, x int) []*irStmt {
	b, p := g.b, g.p
	typ := b.goType(d.Type, g.site)
	end := p
	fn := &irExpr{K: "func", Pos: p, T: "func()", End: &end, Body: b.listClose(&check.Drop{Type: d.Type, Close: d.Close}, d.Type, typ, x, g.site, p)}
	return []*irStmt{{K: "expr", Pos: p, X: &irExpr{K: "mcall", Pos: p, Name: "Part", X: g.local(g.drop), Args: []*irExpr{fn}}}}
}

// parts is the statements that release x part by part (R3): the type's
// own Close, then its fields last first, skipping those set in the local
// taken (the top value only; -1 for none), then its elements last first.
func (g *irGlue) parts(d *check.Drop, x, taken int) []*irStmt {
	b, p := g.b, g.p
	var out []*irStmt
	if d.Close != nil {
		out = append(out, g.part(d, x)...)
	}
	if len(d.Fields) > 0 {
		names := (&glueGen{fc: b.fc, site: g.site}).fieldNames(d.Type) // release.go
		for _, f := range d.Fields {
			y := b.temp("part", b.goType(f.Drop.Type, g.site), p)
			rel := append([]*irStmt{{K: "def", Pos: p, Local: y, X: &irExpr{K: "field", Pos: p, Name: names(f), X: g.local(x)}}}, g.release(f.Drop, y)...)
			if taken >= 0 && f.Index < 64 {
				free := g.bin("==", g.bin("&", g.local(taken), b.bitConst(f.Index, p)), &irExpr{K: "const", Pos: p, T: "uint64", V: "0"})
				out = append(out, &irStmt{K: "if", Pos: p, End: p, X: free, Then: rel})
				continue
			}
			out = append(out, &irStmt{K: "block", Pos: p, End: p, Body: rel})
		}
	}
	if d.Elem != nil {
		switch underOf(d.Type).(type) {
		case *check.Slice, *check.Array:
			i := b.temp("i", "int", p)
			e := b.temp("e", b.goType(d.Elem.Type, g.site), p)
			body := append([]*irStmt{{K: "def", Pos: p, Local: e, X: &irExpr{K: "index", Pos: p, X: g.local(x), Y: g.local(i)}}}, g.release(d.Elem, e)...)
			body = append(body, &irStmt{K: "set", Pos: p, Local: i, X: g.bin("-", g.local(i), g.num(1))})
			out = append(out,
				&irStmt{K: "def", Pos: p, Local: i, X: g.bin("-", &irExpr{K: "len", Pos: p, X: g.local(x)}, g.num(1))},
				&irStmt{K: "while", Pos: p, End: p, X: g.bin(">=", g.local(i), g.num(0)), Body: body})
		default:
			irNo("owned local") // a Map's values: the emitter's
		}
	}
	if d.Drain != nil || len(d.Variants) > 0 {
		irNo("owned local") // drained values, a union's variant: the emitter's
	}
	return out
}
