package lower

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"go/ast"
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The IR path's package split (compile-speed CS10; docs/tooling.md,
// "Package split"). LowerIR leaves each function the IR builder lowers
// without a Go body, and the patched compile reads its body from an IR
// file. The split places these functions as it places any other, counting
// the names an IR body uses as its function's references, and writes each
// Go package's IR bodies to an IR file of its own, ergoir.json in the
// package's folder: one IR file and one compile per package, so an edit
// of one Ergo package's bodies changes one IR file.
//
// The patched compile resolves an IR body's names in its own package's
// scope (toolchain/ir: typ, call). A name an IR body uses that the split
// places in another package is declared again in the body's package,
// under the name the IR spells: a type as an alias of the other package's
// type, a function as a function that calls the other package's (Go
// inlines it). A field or method name an IR body selects counts as a
// member use in its package, so the split's renames reach the IR too.
//
// Prior art: Gleam and ReScript write one host module per source module
// and qualify every cross-module reference in the host's own syntax; here
// the IR has no qualified names, so the importing package declares what
// it uses, as a Go file would import it.

// irSplit is the IR of a module the split places.
type irSplit struct {
	ir *irFile
	// owner is each function's group, names the package-scope names its
	// body uses (its receiver's type included), members the field and
	// method names.
	owner   []int
	names   [][]string
	members [][]string
	// uses are, by package, the names of other packages its IR bodies use.
	uses map[int]map[string]bool
	// groupOf is the group of each package-scope name of main.go.
	groupOf map[string]int
	// qualify are, by package, the generic types of other packages its
	// IR bodies use, each with its qualified spelling (path.Name), which
	// the decoder resolves through the package's imports.
	qualify map[int]map[string]string
	// lets are, by package, the package lets of other packages its IR
	// bodies read, each with the getter function that reads it.
	lets map[int]map[string]string
}

// set records key's value in m[k].
func set(m map[int]map[string]string, k int, key, value string) {
	if m[k] == nil {
		m[k] = map[string]string{}
	}
	m[k][key] = value
}

// newIRSplit reads the references of ir's bodies; groupOf is the group
// of each package-scope name of main.go.
func newIRSplit(ir *irFile, groupOf map[string]int) (*irSplit, string) {
	s := &irSplit{ir: ir, uses: map[int]map[string]bool{}, groupOf: groupOf, qualify: map[int]map[string]string{}, lets: map[int]map[string]string{}}
	for i := range ir.Funcs {
		fn := &ir.Funcs[i]
		recv, method, isMethod := strings.Cut(fn.Name, ".")
		g, ok := groupOf[recv]
		if !ok {
			return nil, "the IR function " + fn.Name + " is not declared in main.go"
		}
		names, members := map[string]bool{}, map[string]bool{}
		if isMethod {
			members[method] = true
		}
		fn.walk(func(n *string) {
			if _, ok := groupOf[*n]; ok {
				names[*n] = true
			}
		}, func(m *string) { members[*m] = true })
		s.owner = append(s.owner, g)
		s.names = append(s.names, slices.Sorted(maps.Keys(names)))
		s.members = append(s.members, slices.Sorted(maps.Keys(members)))
	}
	return s, ""
}

// foreign records that package p's IR bodies use name, which another
// package declares.
func (s *irSplit) foreign(p int, name string) {
	if s.uses[p] == nil {
		s.uses[p] = map[string]bool{}
	}
	s.uses[p][name] = true
}

// splitDefs are main.go's package-scope declarations: each name's node
// (*ast.FuncDecl, *ast.TypeSpec or *ast.ValueSpec) and the index of its
// declaration.
type splitDefs struct {
	node map[string]ast.Node
	decl map[string]int
}

func (d splitDefs) add(name string, n ast.Node, i int) {
	d.node[name], d.decl[name] = n, i
}

// foreignDecls writes, into each package's extra text, the declarations
// of the names its IR bodies use from other packages: text spells a part
// of a declaration as a package spells it, qualified a name of another
// package. It reports why it cannot, "" when it can.
//
// GP-SPLIT-OWN, in IR forms the decoder already reads (no patch change):
// a generic type, which the decoder instantiates only as a named type, is
// spelled qualified in the bodies (goPath is its path.Name, its import a
// blank one); a package let, which Go cannot alias, is read through a
// getter function of package k, the IR's global a call of it (Go inlines
// it). A let is never written after its initialization, which runs
// before package k's.
func (s *irSplit) foreignDecls(defs splitDefs, taken map[string]bool, text func(k, decl int, n ast.Node) string, qualified func(k int, name string) string, goPath func(name string) string, extra []bytes.Buffer) string {
	for _, k := range slices.Sorted(maps.Keys(s.uses)) {
		for _, name := range slices.Sorted(maps.Keys(s.uses[k])) {
			decl := defs.decl[name]
			switch n := defs.node[name].(type) {
			case *ast.TypeSpec:
				if n.TypeParams != nil {
					set(s.qualify, k, name, goPath(name))
					continue
				}
				extra[k].WriteString("\ntype " + name + " = " + qualified(k, name) + "\n")
			case *ast.ValueSpec:
				if n.Type == nil {
					return "an IR body uses the untyped variable " + name + " of another package"
				}
				get := freshName(taken, "ergoLet")
				set(s.lets, k, name, get)
				extra[k].WriteString("\nfunc " + get + "() " + text(k, decl, n.Type) + " {\n\treturn " + qualified(k, name) + "\n}\n")
			case *ast.FuncDecl:
				// A generic function calls its instance at its own type
				// parameters.
				tps, targs := tparamsText(k, decl, n.Type.TypeParams, text), tparamNames(n.Type.TypeParams)
				var params, args []string
				for _, field := range n.Type.Params.List {
					typ := text(k, decl, field.Type)
					count := max(1, len(field.Names))
					for range count {
						arg := freshName(taken, "ergoArg")
						params = append(params, arg+" "+typ)
						if _, variadic := field.Type.(*ast.Ellipsis); variadic {
							arg += "..."
						}
						args = append(args, arg)
					}
				}
				results, ret := "", ""
				if n.Type.Results != nil {
					results, ret = " "+text(k, decl, n.Type.Results), "return "
				}
				extra[k].WriteString("\nfunc " + name + tps + "(" + strings.Join(params, ", ") + ")" + results + " {\n\t" + ret + qualified(k, name) + targs + "(" + strings.Join(args, ", ") + ")\n}\n")
			default:
				return "an IR body uses the variable " + name + " of another package"
			}
		}
	}
	return ""
}

// tparamsText is a type parameter list as package k spells it, with its
// brackets; "" for none.
func tparamsText(k, decl int, l *ast.FieldList, text func(k, decl int, n ast.Node) string) string {
	if l == nil || len(l.List) == 0 {
		return ""
	}
	return text(k, decl, l)
}

// tparamNames are a type parameter list's names as type arguments,
// [T, U]; "" for none.
func tparamNames(l *ast.FieldList) string {
	if l == nil || len(l.List) == 0 {
		return ""
	}
	var names []string
	for _, f := range l.List {
		for _, n := range f.Names {
			names = append(names, n.Name)
		}
	}
	return "[" + strings.Join(names, ", ") + "]"
}

// importPaths are, by package, the Go import paths (keys of local) that
// its IR bodies' qualified names spell.
func (s *irSplit) importPaths(pkgOf func(i int) int, local map[string]string) map[int]map[string]bool {
	out := map[int]map[string]bool{}
	for i := range s.ir.Funcs {
		p := pkgOf(i)
		see := func(n *string) {
			// A qualified name is path.Name; a package call ("pcall")
			// spells its package's path alone.
			q := strings.TrimLeft(*n, "[]*")
			if _, ok := local[q]; !ok {
				at := strings.LastIndex(q, ".")
				if at <= 0 {
					return
				}
				if q = q[:at]; local[q] == "" {
					return
				}
			}
			if out[p] == nil {
				out[p] = map[string]bool{}
			}
			out[p][q] = true
		}
		s.ir.Funcs[i].walk(see, func(*string) {})
	}
	return out
}

// freshName is a name with prefix that taken lacks, then taken.
func freshName(taken map[string]bool, prefix string) string {
	for n := 0; ; n++ {
		name := prefix + strconv.Itoa(n)
		if !taken[name] {
			taken[name] = true
			return name
		}
	}
}

// files are the IR files of the split module: each package's bodies,
// renamed as the split renames, in the package's folder. The root always
// has one, so a module built through IR names its root's file.
func (s *irSplit) files(pkgOf func(i int) int, rename map[string]string, plan *splitPlan) ([]File, int, error) {
	byPkg := map[int][]irFunc{1: nil}
	for i := range s.ir.Funcs {
		// Renamed in place: the split no longer falls back to the
		// one-package IR once it writes the IR files, and an error here
		// fails the lowering (lowerIRSplit). A JSON round trip of each
		// function copied it before GP-SPLIT-EDIT, half of the split's
		// own work.
		fn := &s.ir.Funcs[i]
		p := pkgOf(i)
		renamed := func(n *string) {
			if r, ok := rename[*n]; ok {
				*n = r
			}
		}
		own := func(n *string) {
			// A name of another package keeps its spelling: its alias or
			// forwarding function in p has it. A name of no declaration
			// of main.go (int, error) is no package-scope name.
			if q, ok := s.qualify[p][*n]; ok {
				*n = q
				return
			}
			if _, declared := s.groupOf[*n]; declared && !s.uses[p][*n] {
				renamed(n)
			}
		}
		recv, method, isMethod := strings.Cut(fn.Name, ".")
		renamed(&recv)
		fn.Name = recv
		if isMethod {
			renamed(&method)
			fn.Name += "." + method
		}
		// Another package's let is a call of its getter in p.
		fn.eachExpr(func(x *irExpr) {
			if get, ok := s.lets[p][x.Name]; ok && x.K == "global" {
				x.K, x.Name = "call", get
			}
		})
		fn.walk(own, renamed)
		byPkg[p] = append(byPkg[p], *fn)
	}
	var out []File
	withIR := 0
	for _, p := range slices.Sorted(maps.Keys(byPkg)) {
		funcs := byPkg[p]
		if len(funcs) > 0 {
			withIR++
		}
		sort.Slice(funcs, func(a, b int) bool { return funcs[a].Name < funcs[b].Name })
		data, err := json.Marshal(&irFile{V: s.ir.V, Files: s.ir.Files, Funcs: funcs})
		if err != nil {
			return nil, 0, err
		}
		out = append(out, File{Path: path.Join(plan.pkgs[p].dir, IRFileName), Data: data})
	}
	return out, withIR, nil
}

// irHash is the digest of a module's IR files, in path order.
func irHash(files []File) string {
	h := sha256.New()
	for _, f := range files {
		if path.Base(f.Path) == IRFileName {
			h.Write([]byte(f.Path + "\x00"))
			h.Write(f.Data)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// eachExpr calls f on every expression of fn's body.
func (fn *irFunc) eachExpr(f func(*irExpr)) {
	var expr func(x *irExpr)
	var stmts func(list []*irStmt)
	expr = func(x *irExpr) {
		if x == nil {
			return
		}
		f(x)
		expr(x.X)
		expr(x.Y)
		for _, a := range x.Args {
			expr(a)
		}
		for _, e := range x.Elems {
			expr(e)
		}
		stmts(x.Body)
	}
	stmts = func(list []*irStmt) {
		for _, s := range list {
			expr(s.X)
			expr(s.Y)
			stmts(s.Then)
			stmts(s.Else)
			stmts(s.Body)
			for _, c := range s.Cases {
				stmts(c.Body)
			}
		}
	}
	stmts(fn.Body)
}

// walk calls name on every package-scope name fn's body spells (a called
// function, a package variable, the named part of a type) and member on
// every field and method name; each may respell it.
func (fn *irFunc) walk(name, member func(*string)) {
	// typ respells each package-scope name of a type spelling: a generic
	// instance's own name and its type arguments (Option[Room], FLIP F1),
	// a slice's, a pointer's or a map's element.
	typ := func(t *string) {
		s := *t
		var out strings.Builder
		for i := 0; i < len(s); {
			j := i
			// An import path (a pcall's package, a runtime type's
			// qualifier) is one name: its slashes do not split it.
			for j < len(s) && (isSpellingName(s[j]) || s[j] == '/') {
				j++
			}
			if j == i {
				out.WriteByte(s[i])
				i++
				continue
			}
			// A dotted name (path.Name, a path alone) is another
			// package's: the respellers keep it, and importPaths reads it.
			n := s[i:j]
			name(&n)
			out.WriteString(n)
			i = j
		}
		*t = out.String()
	}
	var expr func(x *irExpr)
	var stmts func(list []*irStmt)
	expr = func(x *irExpr) {
		if x == nil {
			return
		}
		switch x.K {
		case "call", "global":
			name(&x.Name)
		case "mcall", "field":
			member(&x.Name)
		}
		typ(&x.T)
		for i := range x.Keys {
			member(&x.Keys[i])
		}
		expr(x.X)
		expr(x.Y)
		for _, a := range x.Args {
			expr(a)
		}
		for _, e := range x.Elems {
			expr(e)
		}
		stmts(x.Body)
	}
	stmts = func(list []*irStmt) {
		for _, s := range list {
			expr(s.X)
			expr(s.Y)
			stmts(s.Then)
			stmts(s.Else)
			stmts(s.Body)
			for _, c := range s.Cases {
				for i := range c.Types {
					typ(&c.Types[i])
				}
				stmts(c.Body)
			}
		}
	}
	for i := range fn.Locals {
		typ(&fn.Locals[i].Type)
	}
	stmts(fn.Body)
}
