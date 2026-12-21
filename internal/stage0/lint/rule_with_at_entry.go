package lint

import (
	"path"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// withAtEntry is the layout rule for choosing implementations in one place
// (AGENTS.md: "each binary's package cmd/<name> … binds them in a context
// and is the only place that chooses them"; tsgo strictEffectProvide,
// effect-oxlint noInlineProvide). A with that converts a value of a
// program package's type into a capability picks the implementation; one
// that binds a capability value passed down picks nothing, and one of std
// providers (a virtual clock, a script) picks no program implementation.
// A package-level named context picks the same way, by its own entries and
// the contexts it embeds, wherever a with of it stands: its declaration is
// where the choice is written.
//
// The pick stands only in a file of the binary's package (directly in cmd/NAME), or a program
// of one source text), in a test file, or in a function option functions
// lists as DIR.Name (DIR the package's folder under the module root:
// run.Listed). A test file is one named *_test.ergo, which the build
// without tests never reads (Tests 1, S104), or one that declares a test
// or a law, as Go's _test.go files hold tests and their helpers, or one
// that declares only unexported named contexts and the unexported helpers
// they reach: the bindings of the test build's law runs (types.md, Laws 10,
// Under a context). No other package can name such a context or value, and
// a with of it in a function is reported at that with, so the run build
// never builds it unreported.
var withAtEntry = &Rule{
	Name:    "with-at-entry",
	Code:    "L112",
	Doc:     "A with or a named context that picks a program's implementation outside the binary's package (cmd/NAME) or a file of tests and laws chooses it away from the entry; move the choice to the entry.",
	Instead: "bind it in the binary's package (cmd/NAME), or in a test file for the tests",
	Default: Warning,
	Check:   checkWithAtEntry,
	Options: options(func() functionOptions { return functionOptions{} }, nil),
}

func checkWithAtEntry(p *Pass) {
	if entryFile(p.Rel()) || testFile(p.File) || testName(p.Rel()) {
		return
	}
	listed := p.Options.(functionOptions).Functions
	for _, d := range p.File.Decls {
		if cd, ok := d.(*syntax.ContextDecl); ok {
			w := p.Package.Contexts[cd.Name.Name]
			if w == nil || w.Decl != cd {
				continue
			}
			if t := contextPick(w, map[*check.Context]bool{}); t != nil {
				p.Report(cd.Name.Pos(), cd.Name.End(), "this context picks a program implementation ("+t.String()+") away from the entry")
			}
			continue
		}
		f, ok := d.(*syntax.FuncDecl)
		if !ok || f.Body == nil {
			continue
		}
		if fn, _ := p.Info.Defs[f.Name].(*check.Func); listedFunction(p.Rel(), fn, listed) {
			continue
		}
		syntax.Inspect(f.Body, func(n syntax.Node) bool {
			x, ok := n.(*syntax.CallExpr)
			if !ok {
				return true
			}
			w := p.Info.Withs[x]
			if w == nil {
				return true
			}
			for _, t := range w.ImplementationTypes() {
				if check.ProgramType(t) {
					p.ReportInstead(x.Pos(), x.Fun.End(), "this with picks a program implementation ("+t.String()+") away from the entry", "bind it in the binary's package (cmd/NAME) and pass the capability down", nil)
					break
				}
			}
			return true
		})
	}
}

// testName reports a file the build without tests never reads (Tests 1,
// S104): one whose name ends in _test.ergo. A rule file reads no package
// strings (residue, LintRulesReadNoSpelling), so the suffix is matched as
// a path pattern.
func testName(rel string) bool {
	ok, _ := path.Match("*_test.ergo", path.Base(rel))
	return ok
}

// testFile reports a file of tests (withAtEntry): one that declares a
// test or a law, or only unexported named contexts and the helpers they
// need, as Go's _test.go files hold tests and their helpers: unexported
// immutable lets, unexported types (with the functions whose receiver or
// first parameter is such a type) and unexported functions that the
// contexts name, directly or through another such helper. No other
// package can name a helper, so the run build never reaches it.
func testFile(f *syntax.File) bool {
	for _, d := range f.Decls {
		switch d.(type) {
		case *syntax.TestDecl, *syntax.LawDecl:
			return true
		}
	}
	var contexts []syntax.Node
	helpers := map[string][]syntax.Node{}
	var funcs []*syntax.FuncDecl
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *syntax.ImportDecl:
		case *syntax.ContextDecl:
			if exported(d.Name.Name) {
				return false
			}
			contexts = append(contexts, d)
		case *syntax.VarDecl:
			name, ok := wiringLet(d)
			if !ok {
				return false
			}
			helpers[name] = append(helpers[name], d)
		case *syntax.TypeDecl:
			if d.Extern != nil || exported(d.Name.Name) {
				return false
			}
			helpers[d.Name.Name] = append(helpers[d.Name.Name], d)
		case *syntax.FuncDecl:
			if d.Extern != nil {
				return false
			}
			funcs = append(funcs, d)
		default:
			return false
		}
	}
	if len(contexts) == 0 {
		return false
	}
	// A function belongs to the helper type it is declared on; else it is
	// a helper of its own, which must be unexported.
	for _, fn := range funcs {
		// helperOwner's empty answer names no helper, so its lookup is nil.
		if t := helperOwner(fn); helpers[t] != nil {
			helpers[t] = append(helpers[t], fn)
			continue
		}
		if exported(fn.Name.Name) {
			return false
		}
		helpers[fn.Name.Name] = append(helpers[fn.Name.Name], fn)
	}
	needed := map[string]bool{}
	for work := contexts; len(work) > 0; {
		n := work[len(work)-1]
		work = work[:len(work)-1]
		syntax.Inspect(n, func(x syntax.Node) bool {
			if id, ok := x.(*syntax.Ident); ok && helpers[id.Name] != nil && !needed[id.Name] {
				needed[id.Name] = true
				work = append(work, helpers[id.Name]...)
			}
			return true
		})
	}
	return len(needed) == len(helpers)
}

// helperOwner is the type name a function is declared on: its receiver's
// type, else its first parameter's, when that is a plain name.
func helperOwner(fn *syntax.FuncDecl) string {
	l := fn.Recv
	if l == nil || len(l.List) == 0 {
		if fn.Type == nil {
			return ""
		}
		l = fn.Type.Params
	}
	if l == nil || len(l.List) == 0 {
		return ""
	}
	t := l.List[0].Type
	if s, ok := t.(*syntax.StarExpr); ok {
		t = s.X
	}
	if id, ok := t.(*syntax.Ident); ok {
		return id.Name
	}
	return ""
}

// wiringLet is the name of d when it is a value a test-wiring file may
// hold: one unexported name, immutable, no Go binding.
func wiringLet(d *syntax.VarDecl) (string, bool) {
	if d.Extern != nil || d.Mut.IsValid() || len(d.Specs) != 1 || len(d.Specs[0].Names) != 1 {
		return "", false
	}
	name := d.Specs[0].Names[0].Name
	return name, !exported(name)
}

// contextPick is the first program type that w converts into a capability
// by its own entries or by a context it embeds, at any depth; nil when it
// picks none.
func contextPick(w *check.Context, seen map[*check.Context]bool) check.Type {
	if w == nil || seen[w] {
		return nil
	}
	seen[w] = true
	for _, e := range w.Entries {
		if t := contextPick(e.Embedded, seen); t != nil {
			return t
		}
		for _, conv := range e.Conversions {
			if conv.Kind != 0 && conv.From != nil && check.ProgramType(conv.From) {
				return conv.From
			}
		}
	}
	return nil
}
