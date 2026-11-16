package lower

import (
	"maps"
	"slices"
	"strconv"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// handoverAppend is the IR of an Append the hand-over takes (handover.go,
// the emitter's handoverAppend), or nil for one Go's append writes; args
// and irArgs are its operands before the value rule's clip (valueSource).
//
//   - A one-extender site (own-lineage) calls v1.LineageAppend with the
//     site's token, &ergoLineages[i]: in place when the source is the
//     slice this site made last, else a copy. Its source is not clipped,
//     as the emitter's valueSource leaves it (the token is the proof). A
//     test build calls LineageAppendCheck.
//   - An Append on a dead field path (own-field) is Go's append in place
//     (the value rule's inPlace); a test build calls v1.AppendPoison.
//
// Every Append records its form in the copy report, and a shortcut its
// site, as the emitter's does; the records are kept until the body is
// built (noted), so a body that falls back to the emitter is not counted
// twice.
func (b *irBuilder) handoverAppend(x *syntax.CallExpr, c *check.Call, irArgs []*irExpr, p irPos) *irExpr {
	vf := b.l.vals
	if vf == nil || !preludeAppend(c.Func) || len(irArgs) != 2 || len(callOperands(x, c)) != 2 {
		return nil
	}
	helper := ""
	lineage := false
	b.noted(func() {
		switch {
		case vf.lineage[x]:
			lineage, helper = true, "LineageAppend"
			if !b.fc.lineageOK(x) {
				helper = "LineageAppendCheck"
			}
		case vf.field[x]:
			if !b.fc.ownFieldOK(x) {
				helper = "AppendPoison"
			}
		case vf.inPlace[x] && valueRule():
			b.fc.copySite(x, "in place", "a rebinding p = p.Append(x) of a let mut or a borrow root, or a dead unshared local (V3)")
		default:
			b.fc.copySite(x, "copy", "the source may be read again and is no field path that one site extends")
		}
	})
	if helper == "" {
		return nil
	}
	s, ok := underOf(b.l.info.Types[callOperands(x, c)[0]]).(*check.Slice)
	if !ok {
		irNo("hand-over Append of a non-slice")
	}
	args := irArgs
	if lineage {
		b.l.lineageToken(x) // numbers the site: the package declares ergoLineages (lineageDecl)
		arr := b.l.pkgName(lineagesKey, "ergoLineages")
		cell := &irExpr{K: "index", Pos: p, X: &irExpr{K: "global", Pos: p, Name: arr}, Y: &irExpr{K: "const", Pos: p, T: "int", V: strconv.Itoa(b.l.lineages[x])}}
		args = append([]*irExpr{{K: "addr", Pos: p, X: cell}}, irArgs...)
	}
	return &irExpr{K: "pcall", Pos: p, T: runtimeImport, Name: helper, V: b.goType(s.Elem, x), Args: args}
}

// noted runs f, which records copy report sites and shortcuts taken (the
// emitter's admissions), and keeps those records for the end of the body:
// notesDone applies them when the body is built, and a body that falls
// back drops them, since the emitter records its own.
func (b *irBuilder) noted(f func()) {
	s := &b.l.stats
	n := len(s.Copies)
	taken := maps.Clone(s.Taken)
	f()
	sites := slices.Clone(s.Copies[n:])
	s.Copies = s.Copies[:n]
	var took []string
	for k, v := range s.Taken {
		for i := taken[k]; i < v; i++ {
			took = append(took, k)
		}
	}
	s.Taken = taken
	b.notes = append(b.notes, func() {
		s.Copies = append(s.Copies, sites...)
		for _, k := range took {
			b.l.took(k)
		}
	})
}

// notesDone applies the records noted kept, once the body is built.
func (b *irBuilder) notesDone() {
	for _, f := range b.notes {
		f()
	}
	b.notes = nil
}
