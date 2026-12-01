package residue

import (
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"ergo.local/prototype/internal/residue/source"
)

// A kept answer is keyed by the code that made it, not by the executable:
// the text of the declarations of this package its work reaches, and the
// files of the module's packages those declarations name (their package
// closure). An edit to a package no rule's code reaches (runtime/v1, the
// lowering) keeps every answer; an edit to one rule's file reruns the
// rules whose code reaches what changed.
//
// The reach is read from the source and is a superset by construction: a
// declaration reaches every top-level name it spells (wherever a local
// shadows it), every method whose name it selects, a type reaches its
// methods, and an import no selector of its file names is reached by
// every declaration of that file. The work of a memo is the union of the
// declarations on its goroutine's stack, so a function passed in from a
// caller is counted with the caller.

// codeDecl is one top-level declaration of this package: the top-level
// names and method names it spells, the module's package directories it
// selects from, and the digest of its text and those imports.
type codeDecl struct {
	Refs    []string
	Imports []string
	Sum     [32]byte
}

// codeGraph is the package's declarations, read from files whose digest
// is Own. A node is a name, "T.m" for a method m of T, or "init#N".
type codeGraph struct {
	Own   string
	Decls map[string]codeDecl
}

// readCodeGraph reads the graph of the non-test Go files src holds (file
// name to bytes); module is the module path. It is a pure function of
// them.
func readCodeGraph(src map[string][]byte, module string) codeGraph {
	names := make([]string, 0, len(src))
	for n := range src {
		names = append(names, n)
	}
	slices.Sort(names)
	fset := token.NewFileSet()
	type pending struct {
		id    string
		node  ast.Node
		text  []byte
		local map[string]string // import name -> module package dir
		owned []string          // imports no selector of the file names
	}
	var nodes []pending
	top := map[string]bool{}
	methods := map[string][]string{} // method name -> its node ids
	byType := map[string][]string{}  // type name -> its method node ids
	inits := 0
	for _, name := range names {
		data := src[name]
		f, err := parser.ParseFile(fset, name, data, parser.SkipObjectResolution)
		if err != nil {
			// An unparsable file: one node every root reaches, so an edit
			// to it changes every key.
			nodes = append(nodes, pending{id: "init#" + name, text: data})
			continue
		}
		local := map[string]string{}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			dir, ok := strings.CutPrefix(p, module+"/")
			if !ok {
				continue
			}
			n := path.Base(p)
			if imp.Name != nil {
				n = imp.Name.Name
			}
			local[n] = dir
		}
		selected := map[string]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok {
				if x, ok := s.X.(*ast.Ident); ok {
					selected[x.Name] = true
				}
			}
			return true
		})
		var owned []string
		for n, dir := range local {
			if !selected[n] {
				owned = append(owned, dir)
			}
		}
		slices.Sort(owned)
		text := func(n ast.Node) []byte {
			return data[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset]
		}
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				id := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					id = recvType(d.Recv.List[0].Type) + "." + d.Name.Name
					byType[recvType(d.Recv.List[0].Type)] = append(byType[recvType(d.Recv.List[0].Type)], id)
					methods[d.Name.Name] = append(methods[d.Name.Name], id)
				} else if id == "init" {
					inits++
					id = "init#" + strconv.Itoa(inits)
				} else {
					top[id] = true
				}
				nodes = append(nodes, pending{id: id, node: d, text: text(d), local: local, owned: owned})
			case *ast.GenDecl:
				if d.Tok == token.IMPORT {
					continue
				}
				// A group is one node under each of its names (an iota
				// group's values depend on each other).
				var ids []string
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.TypeSpec:
						ids = append(ids, s.Name.Name)
					case *ast.ValueSpec:
						for _, n := range s.Names {
							if n.Name != "_" {
								ids = append(ids, n.Name)
							}
						}
					}
				}
				if len(ids) == 0 {
					// var _ = …: an assertion, reached by every root.
					inits++
					ids = []string{"init#" + strconv.Itoa(inits)}
				}
				for _, id := range ids {
					if !strings.HasPrefix(id, "init#") {
						top[id] = true
					}
					nodes = append(nodes, pending{id: id, node: d, text: text(d), local: local, owned: owned})
				}
			}
		}
	}
	g := codeGraph{Decls: map[string]codeDecl{}}
	own := sha256.New()
	for _, name := range names {
		sum := sha256.Sum256(src[name])
		own.Write([]byte(name + "\x00"))
		own.Write(sum[:])
	}
	g.Own = hex.EncodeToString(own.Sum(nil))
	for _, p := range nodes {
		refs, imports := map[string]bool{}, map[string]bool{}
		for _, dir := range p.owned {
			imports[dir] = true
		}
		if p.node != nil {
			ast.Inspect(p.node, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.Ident:
					if top[n.Name] {
						refs[n.Name] = true
					}
				case *ast.SelectorExpr:
					if x, ok := n.X.(*ast.Ident); ok {
						if dir, ok := p.local[x.Name]; ok {
							imports[dir] = true
						}
					}
					for _, m := range methods[n.Sel.Name] {
						refs[m] = true
					}
				}
				return true
			})
		}
		for _, m := range byType[p.id] {
			refs[m] = true
		}
		delete(refs, p.id)
		d := g.Decls[p.id]
		d.Refs = sortedCopy(append(d.Refs, keys(refs)...))
		d.Imports = sortedCopy(append(d.Imports, keys(imports)...))
		h := sha256.New()
		h.Write(d.Sum[:])
		h.Write(p.text)
		for _, dir := range d.Imports {
			h.Write([]byte("\x00" + dir))
		}
		copy(d.Sum[:], h.Sum(nil))
		g.Decls[p.id] = d
	}
	return g
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// recvType is the type name of a method's receiver.
func recvType(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

// reach is the declarations roots reach in g, with every init node and
// the report type T. A root g lacks ("*", or a literal of a variable's
// initializer) reaches every declaration.
func (g codeGraph) reach(roots []string) []string {
	seen := map[string]bool{}
	queue := []string{"T"}
	for id := range g.Decls {
		if strings.HasPrefix(id, "init#") {
			queue = append(queue, id)
		}
	}
	queue = append(queue, roots...)
	for len(queue) > 0 {
		id := queue[len(queue)-1]
		queue = queue[:len(queue)-1]
		if seen[id] {
			continue
		}
		d, ok := g.Decls[id]
		if !ok {
			continue
		}
		seen[id] = true
		queue = append(queue, d.Refs...)
	}
	return sortedCopy(keys(seen))
}

// codeState is a run's code keys: the graph, the module's file digests
// (kept beside the store) and each root set's key.
var codeState struct {
	mu     sync.Mutex
	root   string
	module string
	graph  codeGraph
	files  *source.Cache
	keys   map[string]string
}

// codeStart reads this package's source under root into the graph (kept
// is the last run's, used while the files are the same) and keeps the
// module's file digests in sources ("" keeps none).
func codeStart(root, sources string, kept codeGraph) error {
	c := &codeState
	c.root, c.keys = root, map[string]string{}
	c.files = source.Load(sources)
	mod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return err
	}
	c.module = ""
	for line := range strings.SplitSeq(string(mod), "\n") {
		if m, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			c.module = strings.Trim(strings.TrimSpace(m), `"`)
			break
		}
	}
	dir := filepath.Join(root, Dir)
	ents, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	own := sha256.New()
	var names []string
	for _, e := range ents {
		n := e.Name()
		if e.Type().IsRegular() && strings.HasSuffix(n, ".go") && !strings.HasSuffix(n, "_test.go") {
			names = append(names, n)
		}
	}
	for _, n := range names {
		sum, err := c.files.Sum(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		own.Write([]byte(n + "\x00"))
		own.Write(sum[:])
	}
	if hex.EncodeToString(own.Sum(nil)) == kept.Own && kept.Decls != nil {
		c.graph = kept
		return nil
	}
	src := map[string][]byte{}
	for _, n := range names {
		data, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			return err
		}
		src[n] = data
	}
	c.graph = readCodeGraph(src, c.module)
	return nil
}

// codeKey is the key of the code roots reach: the reached declarations'
// digests and the closure of the module's packages they select from.
func codeKey(roots []string) string {
	c := &codeState
	id := strings.Join(roots, "\x00")
	c.mu.Lock()
	defer c.mu.Unlock()
	if k, ok := c.keys[id]; ok {
		return k
	}
	reached := c.graph.reach(roots)
	all := false
	for _, r := range roots {
		if _, ok := c.graph.Decls[r]; !ok {
			all = true
		}
	}
	if all {
		reached = reached[:0]
		for d := range c.graph.Decls {
			reached = append(reached, d)
		}
		slices.Sort(reached)
	}
	h := sha256.New()
	dirs := map[string]bool{}
	for _, d := range reached {
		decl := c.graph.Decls[d]
		h.Write([]byte(d + "\x00"))
		h.Write(decl.Sum[:])
		for _, dir := range decl.Imports {
			dirs[dir] = true
		}
	}
	closure, err := c.files.Closure(c.root, sortedCopy(keys(dirs))...)
	if err != nil {
		// No closure (a package gone): a key no answer has.
		closure.Digest = "error\x00" + err.Error()
	}
	h.Write([]byte(closure.Digest))
	k := hex.EncodeToString(h.Sum(nil))
	c.keys[id] = k
	return k
}

// residuePkg is this package's import path, as a function's name starts.
var residuePkg = reflect.TypeOf(T{}).PkgPath() + "."

// funcRoot is the node of the function named name (runtime's spelling),
// "" outside this package; "*" for a literal of a variable's initializer.
func funcRoot(name string) string {
	rest, ok := strings.CutPrefix(name, residuePkg)
	if !ok {
		return ""
	}
	if strings.HasPrefix(rest, "(") {
		typ, m, _ := strings.Cut(rest[1:], ").")
		typ = strings.TrimPrefix(typ, "*")
		typ, _, _ = strings.Cut(typ, "[")
		m, _, _ = strings.Cut(m, ".")
		return typ + "." + m
	}
	if i := strings.IndexAny(rest, ".["); i >= 0 {
		rest = rest[:i]
	}
	if rest == "init" || rest == "glob" {
		return "*"
	}
	return rest
}

// checkRoot is the node of a rule's check.
func checkRoot(check func(TB)) string {
	fn := runtime.FuncForPC(reflect.ValueOf(check).Pointer())
	if fn == nil {
		return "*"
	}
	if r := funcRoot(fn.Name()); r != "" {
		return r
	}
	return "*"
}

// infra is the run's own machinery: it is on every stack and decides no
// answer, so it is no memo's root.
var infra = map[string]bool{"Run": true, "memo": true, "memoFile": true, "recordWork": true, "recordInputs": true}

// stackRoots is the nodes of this package's functions on the calling
// goroutine's stack: the code a memo's work can run.
func stackRoots() []string {
	var id [64]uintptr
	pcs := id[:]
	n := runtime.Callers(2, pcs)
	if roots, ok := stackCache.Load(id); ok {
		return roots.([]string)
	}
	roots := framesRoots(pcs, n)
	stackCache.Store(id, roots)
	return roots
}

// stackCache is stackRoots' answer by the stack's program counters.
var stackCache sync.Map

// framesRoots is stackRoots' answer for the stack pcs[:n].
func framesRoots(pcs []uintptr, n int) []string {
	frames := runtime.CallersFrames(pcs[:n])
	seen := map[string]bool{}
	for {
		f, more := frames.Next()
		if r := funcRoot(f.Function); r != "" && !infra[r] {
			seen[r] = true
		}
		if !more {
			break
		}
	}
	if n == len(pcs) {
		seen["*"] = true // a stack deeper than we look: every declaration
	}
	return sortedCopy(keys(seen))
}
