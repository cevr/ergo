package residue

import (
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/scripts/mutants/anchor"
	"strconv"
)

// declSpansDiffer says how anchor.ErgoDecls's named spans differ from the
// parser's top-level declarations of src, or "".
func declSpansDiffer(src []byte) string {
	f, err := syntax.Parse(string(src))
	if err != nil {
		return "does not parse: " + err.Error()
	}
	type span struct{ start, end int }
	var parsed []span
	for _, d := range f.Decls {
		if _, ok := d.(*syntax.ImportDecl); ok {
			continue
		}
		if fd, ok := d.(*syntax.FuncDecl); ok && fd.Derived != nil {
			continue
		}
		if ld, ok := d.(*syntax.LawDecl); ok && (ld.Derived != nil || ld.Pair != nil) {
			continue
		}
		start := int(d.Pos())
		if doc := declDoc(d); doc != nil && len(doc.List) > 0 {
			start = int(doc.List[0].Pos())
		}
		parsed = append(parsed, span{start, int(d.End())})
	}
	var lined []anchor.Decl
	for _, d := range anchor.ErgoDecls(src) {
		if d.Name != "" {
			lined = append(lined, d)
		}
	}
	if len(lined) != len(parsed) {
		return "the lines give " + strconv.Itoa(len(lined)) + " named declarations, the parser " + strconv.Itoa(len(parsed))
	}
	for i, p := range parsed {
		l := lined[i]
		switch {
		case l.Start != p.start:
			return l.Name + " starts at byte " + strconv.Itoa(l.Start) + ", the parser's declaration at " + strconv.Itoa(p.start)
		case l.End < p.end:
			return l.Name + " ends at byte " + strconv.Itoa(l.End) + ", before the parser's end " + strconv.Itoa(p.end)
		case i+1 < len(parsed) && l.End > parsed[i+1].start:
			return l.Name + " runs into the next declaration"
		}
	}
	return ""
}

// declDoc is a top-level declaration's doc comment, or nil.
func declDoc(d syntax.Decl) *syntax.CommentGroup {
	switch d := d.(type) {
	case *syntax.FuncDecl:
		return d.Doc
	case *syntax.TypeDecl:
		return d.Doc
	case *syntax.VarDecl:
		return d.Doc
	case *syntax.ContextDecl:
		return d.Doc
	case *syntax.LawDecl:
		return d.Doc
	case *syntax.TestDecl:
		return d.Doc
	}
	return nil
}
