package fix

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketchfront"
)

// RunUnreachable migrates only calls whose checked binding is the legacy
// prelude declaration. A text search selects files to check, not edits.
func RunUnreachable(opts Options) (Report, error) {
	rep := Report{Files: map[string]string{}}
	ed := &editor{texts: map[string]string{}}
	lits := map[string]goLit{}
	seen := map[string]bool{}
	var failure error
	file := func(name string, f *syntax.File, p *check.Package) {
		if seen[name] || f == nil || p == nil || !strings.Contains(f.Src, "Unreachable") {
			return
		}
		seen[name] = true
		ed.texts[name] = f.Src
		var calls []*syntax.CallExpr
		continues := map[syntax.Pos]bool{}
		syntax.Inspect(f, func(n syntax.Node) bool {
			// At the end of a left operand, an operator would become
			// part of the reason. This also covers a call at the end
			// of a unary operand that is itself the left operand.
			switch x := n.(type) {
			case *syntax.BinaryExpr:
				continues[x.X.End()] = true
			case *syntax.CatchExpr:
				continues[x.X.End()] = true
			case *syntax.SelectorExpr:
				continues[x.X.End()] = true
			case *syntax.IndexExpr:
				continues[x.X.End()] = true
			case *syntax.SliceExpr:
				continues[x.X.End()] = true
			case *syntax.CallExpr:
				continues[x.Fun.End()] = true
				if len(x.Args) == 1 && x.Trailing == nil && !x.TrailingFunc && check.IsUnreachable(p.Info.Calls[x]) {
					calls = append(calls, x)
				}
			}
			return true
		})
		for _, x := range calls {
			rewriteUnreachable(ed, name, f, x, continues[x.End()])
			rep.Written = append(rep.Written, Written{File: name, Text: "unreachable", Site: fmt.Sprint(f.Line(x.Pos()))})
		}
	}
	single := func(name, src string) {
		if !strings.Contains(src, "Unreachable") {
			return
		}
		f, err := syntax.Parse(src)
		if err == nil {
			p, _ := check.Check("main", []*syntax.File{f}, nil)
			file(name, f, p)
		}
	}
	var roots []string
	for _, dir := range opts.Paths {
		p, err := filepath.Abs(dir)
		if err != nil {
			return rep, err
		}
		roots = append(roots, p)
	}
	stdRoot := ""
	if opts.StdRoot != "" {
		var err error
		stdRoot, err = filepath.Abs(opts.StdRoot)
		if err != nil {
			return rep, err
		}
		roots = append(roots, stdRoot)
		for _, pkgPath := range append([]string{stdlib.PreludePath}, stdlib.Packages()...) {
			dir := stdRoot
			if pkgPath != stdlib.PreludePath {
				dir = filepath.Join(dir, filepath.FromSlash(pkgPath))
			}
			if !hasUnreachable(ergoFiles(dir)) {
				continue
			}
			var p *check.Package
			if pkgPath == stdlib.PreludePath {
				p = check.PreludePackage()
			} else if p, err = check.Std.Import(pkgPath); err != nil {
				return rep, err
			}
			for _, f := range p.Files() {
				name := filepath.Join(dir, filepath.Base(f.Name))
				if src, err := os.ReadFile(name); err != nil || string(src) != f.Src {
					return rep, fmt.Errorf("%s differs from this ergo's embedded std; build ergo from this std before applying its bound fixes", name)
				}
				file(name, f, p)
			}
		}
	}
	for _, root := range roots {
		if opts.Go {
			err := walkGo(root, func(name string) error {
				if !hasUnreachable([]string{name}) {
					return nil
				}
				ls, texts, err := goLitsMatching(name, func(text string) bool {
					return strings.Contains(text, "Unreachable")
				})
				for i, l := range ls {
					lits[l.name()] = l
					single(l.name(), texts[i])
				}
				return err
			})
			if err != nil {
				return rep, err
			}
		}
		packages := map[string]bool{}
		checkDir := func(dir, only string) {
			if packages[dir] || !hasUnreachable(ergoFiles(dir)) {
				return
			}
			packages[dir] = true
			a, err := sketchfront.CheckDir(dir)
			if err != nil {
				if failure == nil {
					failure = err
				}
				return
			}
			abs, p, files, ok := a.RootPackage()
			if !ok {
				return // no checked bindings in this package
			}
			for _, f := range files {
				if f == nil {
					continue
				}
				name := filepath.Join(abs, filepath.Base(f.Name))
				if only == "" || name == only {
					file(name, f, p)
				}
			}
		}
		if err := walk(root, func(name string) {
			if stdRoot != "" && stdFile(stdRoot, name) {
				return
			}
			dir := filepath.Dir(name)
			if name == root && inModule(dir) && !testdataPath(dir) {
				checkDir(dir, name)
				return
			}
			if !packages[dir] && !testdataPath(dir) && (dir == root || inModule(dir)) {
				checkDir(dir, "")
				return
			}
			if packages[dir] {
				return
			}
			src, err := os.ReadFile(name)
			if err == nil {
				single(name, string(src))
			} else if failure == nil {
				failure = err
			}
		}, func(module string) {
			if module == stdRoot {
				return
			}
			targets, err := sketchfront.DiscoverPackages(module)
			if err != nil {
				if failure == nil {
					failure = err
				}
				return
			}
			for _, target := range targets {
				checkDir(target.Dir, "")
			}
		}); err != nil {
			return rep, err
		}
	}
	if failure != nil {
		return rep, failure
	}
	for _, path := range slices.Sorted(maps.Keys(ed.edits)) {
		out, err := ed.apply(path)
		if err != nil {
			return rep, fmt.Errorf("%s: %w", path, err)
		}
		rep.Files[path] = out
	}
	goFiles, err := spliceGo(lits, rep.Files)
	if err != nil {
		return rep, err
	}
	for path := range lits {
		delete(rep.Files, path)
	}
	for path, src := range goFiles {
		rep.Files[path] = src
	}
	if opts.Write {
		for _, path := range slices.Sorted(maps.Keys(rep.Files)) {
			if err := os.WriteFile(path, []byte(rep.Files[path]), 0o644); err != nil {
				return rep, err
			}
		}
	}
	return rep, nil
}

func inModule(dir string) bool {
	for {
		if _, err := os.Stat(filepath.Join(dir, sketchfront.ModFile)); err == nil {
			return true
		}
		parent := filepath.Dir(dir)
		if dir == parent {
			return false
		}
		dir = parent
	}
}

func testdataPath(dir string) bool {
	return slices.Contains(strings.Split(dir, string(filepath.Separator)), "testdata")
}

func hasUnreachable(files []string) bool {
	for _, f := range files {
		if src, err := os.ReadFile(f); err == nil && strings.Contains(string(src), "Unreachable") {
			return true
		}
	}
	return false
}

func rewriteUnreachable(ed *editor, name string, f *syntax.File, call *syntax.CallExpr, wrap bool) {
	arg := call.Args[0]
	lead := "unreachable "
	end := ""
	if wrap {
		lead, end = "("+lead, ")"
	}
	left, right := int(call.Pos()), int(call.Rparen)
	// Preserve comments, but not the punctuation that made this a call.
	// Separate edits leave the argument available to a nested fix.
	prefix := gapComments(f, syntax.Pos(left), arg.Pos())
	suffix := gapComments(f, arg.End(), syntax.Pos(right))
	if strings.Contains(suffix, "\n") {
		// A line comment following the reason would insert a
		// semicolon before a closing parenthesis or other delimiter.
		prefix += suffix
		suffix = ""
	} else if suffix != "" {
		suffix = " " + strings.TrimRight(suffix, " ")
	}
	ed.add(name, edit{from: left, to: int(arg.Pos()), text: lead + prefix})
	ed.add(name, edit{from: int(arg.End()), to: right + 1, text: suffix + end})
}

// gapComments returns comments in a removed call delimiter's span. A
// newline after a line comment is part of the separation, not the comment.
func gapComments(f *syntax.File, from, to syntax.Pos) string {
	var out strings.Builder
	for _, g := range f.Comments {
		if g.End() <= from {
			continue
		}
		if g.Pos() >= to {
			break
		}
		for _, c := range g.List {
			if from <= c.Pos() && c.End() <= to {
				out.WriteString(f.Src[c.Pos():c.End()])
				if strings.HasPrefix(c.Text, "//") {
					out.WriteByte('\n')
				} else {
					out.WriteByte(' ')
				}
			}
		}
	}
	return out.String()
}
