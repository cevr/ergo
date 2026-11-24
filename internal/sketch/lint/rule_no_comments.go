package lint

import (
	"ergo.local/prototype/internal/report"
	"ergo.local/prototype/internal/sketch/syntax"
)

// noComments is the owner's rule (NO-COMMENTS, 2026-11-22: "if the code
// is not self-explanatory, then we need to refactor it"; of package
// overviews, "Remove them too"; 2026-11-24: "lets just ban comments, even
// docstrings", "Ergo too"): Ergo source keeps no comment. The one form
// it keeps is a machine line (syntax.MachineLine) at the end of the doc
// of a top-level declaration or of a member of a top-level type, which a
// reader on main decides by. It reads the tree alone, so `ergo fix`
// removes what it reports in a file that does not check, std's too.
var noComments = &Rule{
	Name:    "no-comments",
	Code:    "L163",
	Doc:     "A comment says what the code should say.",
	Instead: "say it in the code: a name, a function or type that carries it, a refinement or a law that makes it true; ergo fix removes the comment",
	Default: Error,
	Check:   checkNoComments,
	SafeFix: true,
}

func checkNoComments(p *Pass) {
	for _, b := range BannedComments(p.File) {
		fix := &report.Fix{InsertAt: b.From, Replace: b.To - b.From, Text: b.Text}
		p.ReportFix(b.Group.Pos(), b.Group.End(), "this comment says what the code should say", fix)
	}
}

// Banned is one comment group the rule refuses and the edit that removes
// it: the bytes [From, To) of the file become Text.
type Banned struct {
	Group    *syntax.CommentGroup
	From, To int
	Text     string
	// Decl is the handle of the top-level declaration the group sits in
	// or above ("Name", "Name#test", "Name#law"), "" past the last one.
	Decl string
	// Position is where the group stands: trailing (after code on its
	// line), doc (a declaration's doc comment), header (before the first
	// declaration), body (in a body) or loose.
	Position string
}

// BannedComments is every comment group of f, in source order, with its
// removal. Of a doc that ends in machine lines (machineDocs) only the
// lines before them are banned, as one group.
func BannedComments(f *syntax.File) []Banned {
	var out []Banned
	var docs, machine map[*syntax.CommentGroup]bool
	var bodies [][2]syntax.Pos
	for _, g := range f.Comments {
		if docs == nil {
			docs, bodies, machine = docComments(f), bodySpans(f), machineDocs(f)
		}
		banned := g
		if machine[g] {
			k := len(g.List)
			for k > 0 && syntax.MachineLine(g.List[k-1].Text) {
				k--
			}
			if k == 0 {
				continue
			}
			banned = &syntax.CommentGroup{List: g.List[:k]}
		}
		from, to, text := removal(f.Src, int(banned.Pos()), int(banned.End()))
		out = append(out, Banned{Group: banned, From: from, To: to, Text: text, Decl: enclosing(f, g.Pos()), Position: position(f, g, docs, bodies)})
	}
	return out
}

func position(f *syntax.File, g *syntax.CommentGroup, docs map[*syntax.CommentGroup]bool, bodies [][2]syntax.Pos) string {
	switch {
	case !aloneOnLine(f.Src, int(g.Pos())):
		return "trailing"
	case docs[g]:
		return "doc"
	case len(f.Decls) == 0 || g.End() <= f.Decls[0].Pos():
		return "header"
	case inBody(bodies, g.Pos()):
		return "body"
	}
	return "loose"
}

// machineDocs is the doc comments that may end in machine lines: the Doc
// the parser attaches (an own-line group whose last line is directly
// above the declaration) of a top-level declaration, and of a member of a
// top-level type (a record field, an operation, an included operation
// type, a law of an operation type or a machine). A local, a context
// entry and a machine entry are not among them.
func machineDocs(f *syntax.File) map[*syntax.CommentGroup]bool {
	out := map[*syntax.CommentGroup]bool{}
	add := func(g *syntax.CommentGroup) {
		if g != nil {
			out[g] = true
		}
	}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.TypeDecl:
			add(d.Doc)
			memberDocs(d, add)
		case *syntax.FuncDecl:
			add(d.Doc)
		case *syntax.ContextDecl:
			add(d.Doc)
		case *syntax.LawDecl:
			add(d.Doc)
		case *syntax.TestDecl:
			add(d.Doc)
		case *syntax.ImportDecl:
			add(d.Doc)
		case *syntax.VarDecl:
			add(d.Doc)
		}
	}
	return out
}

// memberDocs adds the docs of the members of a type.
func memberDocs(d *syntax.TypeDecl, add func(*syntax.CommentGroup)) {
	switch s := d.Spec.(type) {
	case *syntax.StructType:
		if s.Fields != nil {
			for _, fl := range s.Fields.List {
				add(fl.Doc)
			}
		}
	case *syntax.InterfaceType:
		for _, fl := range s.Includes {
			add(fl.Doc)
		}
		for _, fl := range s.Methods {
			add(fl.Doc)
		}
		for _, l := range s.Laws {
			add(l.Doc)
		}
	case *syntax.MachineType:
		for _, l := range s.Laws {
			add(l.Doc)
		}
	}
}

// enclosing is the handle of the top-level declaration that holds pos or
// that pos documents (the first declaration after it), or "".
func enclosing(f *syntax.File, pos syntax.Pos) string {
	for _, d := range f.Decls {
		if pos < d.Pos() || pos < d.End() {
			return declHandle(d)
		}
	}
	return ""
}

func declHandle(d syntax.Decl) string {
	switch d := d.(type) {
	case *syntax.TypeDecl:
		return d.Name.Name
	case *syntax.FuncDecl:
		return d.Name.Name
	case *syntax.ContextDecl:
		return d.Name.Name
	case *syntax.LawDecl:
		return d.Name.Name + "#law"
	case *syntax.TestDecl:
		return d.Name.Name + "#test"
	case *syntax.VarDecl:
		if len(d.Specs) > 0 && len(d.Specs[0].Names) > 0 {
			return d.Specs[0].Names[0].Name
		}
	}
	return ""
}
