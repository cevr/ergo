package lower

// IR builder: the IR file's head (NB-4, the native route's input; the IR
// contract in docs/specs/native-backend/architecture.md).
//
// An IR body names Go types, functions and variables that the emitted Go
// text declares: the program's records and operation types, the
// environment, the operations adapters, the functions' signatures. The
// Go compiler reads those from the text; a reader of the IR alone (the
// native route) cannot. The head makes the IR file self-describing: each
// IR file gets one "head" object, after its bodies, that states
//
//   - the package's imports, types (struct fields, interface methods,
//     aliases and defined types), function signatures and variables, read
//     from the package's own Go files by go/parser, as the Go compiler
//     reads them: structure, never a name's meaning;
//   - the bodies the text writes and the IR has none of, as IR functions:
//     an operations adapter's methods (calls.go, operations), when the
//     table function is pure, so the method only forwards;
//   - the roles a reader cannot see in a name: the task type, the
//     environment's field that holds it and its poll method
//     (rows.md, Capability rows 7), and the program's entry: the function Go's main
//     runs, the environment it builds and whether it fails.
//
// The head is additive: the derivative's ergoir decoder
// (cmd/compile/internal/ergoir) reads v, files and funcs with
// json.Unmarshal and ignores it, so the lowered Go and its compile are
// unchanged. Only the IR file's digest line in the Go text changes with
// the file.

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"sort"
	"strings"
)

// irHead is an IR file's head.
type irHead struct {
	Imports []irHeadImport `json:"imports"`
	Types   []irHeadType   `json:"types"`
	Funcs   []irHeadFunc   `json:"funcs"`
	Vars    []irHeadVar    `json:"vars"`
	Bodies  []irFunc       `json:"bodies"`
	Task    *irHeadTask    `json:"task,omitempty"`
	Entry   *irHeadEntry   `json:"entry,omitempty"`
}

type irHeadImport struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// irHeadType is a declared type: Kind "struct" (Fields), "interface"
// (Methods), "alias" or "defined" (Of, the type it is or is made from).
// Params are a generic type's type parameters, as written.
type irHeadType struct {
	Name    string       `json:"name"`
	Kind    string       `json:"kind"`
	Params  []string     `json:"params,omitempty"`
	Fields  []irHeadVar  `json:"fields,omitempty"`
	Methods []irHeadFunc `json:"methods,omitempty"`
	Of      string       `json:"of,omitempty"`
}

// irHeadFunc is a signature: a function's (Name F, or T.M for a method
// of T, Recv its receiver's type) or an interface method's. TParams
// are a generic function's type parameters.
type irHeadFunc struct {
	Name    string   `json:"name"`
	Recv    string   `json:"recv,omitempty"`
	TParams []string `json:"tparams,omitempty"`
	Params  []string `json:"params"`
	Results []string `json:"results"`
}

type irHeadVar struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// irHeadTask is the running task's role: its Go type, the environment's
// field that holds it, and the method that polls it (an interruption
// point, runtime.md).
type irHeadTask struct {
	Type  string `json:"type"`
	Field string `json:"field"`
	Poll  string `json:"poll"`
}

// irHeadEntry is the program's entry: Go's main builds the environment
// Env with the task in its task field and calls Func with it; Fails says
// Func returns the program's failure (an error) for the exit report.
// Host are the capabilities the host provides in that environment.
type irHeadEntry struct {
	Func  string   `json:"func"`
	Env   string   `json:"env"`
	Fails bool     `json:"fails"`
	Host  []string `json:"host"`
}

// irHeadExtras are what the builder records for the head while it lowers:
// the bodies keyed by their receiver type, the task's role and the entry.
type irHeadExtras struct {
	bodies []irFunc
	task   *irHeadTask
	entry  *irHeadEntry
}

// headAdapterMethod records the IR body of an operations adapter's method
// (calls.go, operations) that forwards to a pure table function: receiver
// a (local 0), the task (local 1), then the operation's parameters. call
// is built over those locals; ret says the method returns its value.
func (l *lowerer) headAdapterMethod(adapter, method string, call *irExpr, ret bool) {
	if l.ir == nil {
		return
	}
	k := "expr"
	if ret {
		k = "ret"
	}
	l.ir.head.bodies = append(l.ir.head.bodies, irFunc{Name: adapter + "." + method, Body: []*irStmt{{K: k, X: call}}})
}

// headForward is the call an adapter's method makes of the pure table
// function fd over the method's locals: its receiver a.v (by address or
// by value as fd takes it; ptrSource says v holds a pointer) and its n
// parameters, after the receiver (local 0) and the task (local 1).
func headForward(fd *funcDecl, ptrSource bool, n int) *irExpr {
	recv := &irExpr{K: "field", Name: "v", X: &irExpr{K: "local"}}
	switch {
	case fd.ptr && !ptrSource:
		recv = &irExpr{K: "addr", X: recv}
	case !fd.ptr && ptrSource:
		recv = &irExpr{K: "deref", X: recv}
	}
	var args []*irExpr
	for i := range n {
		args = append(args, &irExpr{K: "local", I: 2 + i})
	}
	if fd.method != nil {
		return &irExpr{K: "mcall", Name: fd.name, X: recv, Args: args}
	}
	return &irExpr{K: "call", Name: fd.name, Args: append([]*irExpr{recv}, args...)}
}

// headedFiles is files with the head spliced into each IR file: the
// structure of the Go files beside it, and extras' bodies and roles in
// the IR file of the package whose Go files declare their methods.
func headedFiles(files []File, extras irHeadExtras) []File {
	out := slices.Clone(files)
	for i, f := range files {
		if path.Base(f.Path) != IRFileName {
			continue
		}
		dir := path.Dir(f.Path)
		h := irHead{Imports: []irHeadImport{}, Types: []irHeadType{}, Funcs: []irHeadFunc{}, Vars: []irHeadVar{}, Bodies: []irFunc{}}
		main := false
		for _, g := range files {
			if path.Dir(g.Path) != dir || !strings.HasSuffix(g.Path, ".go") || strings.HasSuffix(g.Path, "_test.go") {
				continue
			}
			if headGoFile(&h, g.Data) {
				main = true
			}
		}
		signed := map[string]bool{}
		for _, s := range h.Funcs {
			signed[s.Name] = true
		}
		for _, b := range extras.bodies {
			if signed[b.Name] {
				h.Bodies = append(h.Bodies, b)
			}
		}
		if main {
			h.Task, h.Entry = extras.task, extras.entry
			if extras.entry != nil {
				h.Entry = headEntryAsSigned(*extras.entry, h.Funcs)
			}
		}
		sortHead(&h)
		data, err := json.Marshal(h)
		if err != nil || len(f.Data) < 2 || f.Data[len(f.Data)-1] != '}' {
			continue
		}
		out[i].Data = slices.Concat(f.Data[:len(f.Data)-1], []byte(`,"head":`), data, []byte("}"))
	}
	return out
}

// headEntryAsSigned is e with its environment named as the entry's Go
// signature names it: a split program's environment is declared in its
// shared package and qualified here.
func headEntryAsSigned(e irHeadEntry, funcs []irHeadFunc) *irHeadEntry {
	for _, s := range funcs {
		if s.Name == e.Func && len(s.Params) == 1 && strings.HasPrefix(s.Params[0], "*") {
			e.Env = s.Params[0][1:]
		}
	}
	return &e
}

// irHeadless is the IR file data without the head headedFiles spliced
// into it: what go build's IR decoder reads, and what irKeyed's digest
// keys. A key of the file is written by encoding/json, so the head's
// marker never stands inside a string, where a quote is escaped.
func irHeadless(data []byte) []byte {
	at := bytes.Index(data, []byte(`,"head":`))
	if at < 0 {
		return data
	}
	return slices.Concat(data[:at], []byte("}"))
}

// headGoFile adds the declarations of the Go file src to h and reports
// whether it declares Go's func main.
func headGoFile(h *irHead, src []byte) bool {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return false
	}
	main := false
	for _, is := range file.Imports {
		p := strings.Trim(is.Path.Value, `"`)
		name := path.Base(p)
		if is.Name != nil {
			name = is.Name.Name
		}
		if !slices.Contains(h.Imports, irHeadImport{Name: name, Path: p}) {
			h.Imports = append(h.Imports, irHeadImport{Name: name, Path: p})
		}
	}
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil && d.Name.Name == "main" {
				main = true
				continue
			}
			if d.Name.Name == "init" || d.Name.Name == "_" {
				continue
			}
			f := headSig(d.Name.Name, d.Type)
			if d.Recv != nil && len(d.Recv.List) == 1 {
				f.Recv = headExpr(d.Recv.List[0].Type)
				f.Name = headRecvName(d.Recv.List[0].Type) + "." + d.Name.Name
			}
			h.Funcs = append(h.Funcs, f)
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					if s.Name.Name == "_" {
						continue
					}
					h.Types = append(h.Types, headType(s))
				case *ast.ValueSpec:
					if d.Tok != token.VAR || s.Type == nil {
						continue
					}
					for _, n := range s.Names {
						if n.Name != "_" {
							h.Vars = append(h.Vars, irHeadVar{Name: n.Name, Type: headExpr(s.Type)})
						}
					}
				}
			}
		}
	}
	return main
}

func headType(s *ast.TypeSpec) irHeadType {
	t := irHeadType{Name: s.Name.Name}
	if s.TypeParams != nil {
		for _, p := range s.TypeParams.List {
			for _, n := range p.Names {
				t.Params = append(t.Params, n.Name+" "+headExpr(p.Type))
			}
		}
	}
	switch x := s.Type.(type) {
	case *ast.StructType:
		t.Kind = "struct"
		t.Fields = []irHeadVar{}
		for _, f := range x.Fields.List {
			ty := headExpr(f.Type)
			if len(f.Names) == 0 {
				t.Fields = append(t.Fields, irHeadVar{Name: headRecvName(f.Type), Type: ty})
			}
			for _, n := range f.Names {
				t.Fields = append(t.Fields, irHeadVar{Name: n.Name, Type: ty})
			}
		}
	case *ast.InterfaceType:
		t.Kind = "interface"
		t.Methods = []irHeadFunc{}
		for _, m := range x.Methods.List {
			ft, ok := m.Type.(*ast.FuncType)
			if !ok || len(m.Names) != 1 {
				t.Of += headExpr(m.Type) + ";"
				continue
			}
			t.Methods = append(t.Methods, headSig(m.Names[0].Name, ft))
		}
	default:
		t.Kind = "defined"
		if s.Assign.IsValid() {
			t.Kind = "alias"
		}
		t.Of = headExpr(s.Type)
	}
	return t
}

func headSig(name string, ft *ast.FuncType) irHeadFunc {
	f := irHeadFunc{Name: name, Params: headList(ft.Params), Results: headList(ft.Results)}
	if ft.TypeParams != nil {
		for _, p := range ft.TypeParams.List {
			for _, n := range p.Names {
				f.TParams = append(f.TParams, n.Name)
			}
		}
	}
	return f
}

func headList(fl *ast.FieldList) []string {
	out := []string{}
	if fl == nil {
		return out
	}
	for _, f := range fl.List {
		ty := headExpr(f.Type)
		n := max(len(f.Names), 1)
		for range n {
			out = append(out, ty)
		}
	}
	return out
}

// headRecvName is the type name a receiver or an embedded field names.
func headRecvName(x ast.Expr) string {
	for {
		switch e := x.(type) {
		case *ast.StarExpr:
			x = e.X
		case *ast.IndexExpr:
			x = e.X
		case *ast.IndexListExpr:
			x = e.X
		case *ast.SelectorExpr:
			return e.Sel.Name
		case *ast.Ident:
			return e.Name
		default:
			return headExpr(x)
		}
	}
}

func headExpr(x ast.Expr) string { return types.ExprString(x) }

// sortHead orders the head's lists by name, so the head is a function of
// the declarations and not of the text's order.
func sortHead(h *irHead) {
	sort.Slice(h.Imports, func(i, j int) bool { return h.Imports[i].Path < h.Imports[j].Path })
	sort.SliceStable(h.Types, func(i, j int) bool { return h.Types[i].Name < h.Types[j].Name })
	sort.SliceStable(h.Funcs, func(i, j int) bool { return h.Funcs[i].Name < h.Funcs[j].Name })
	sort.SliceStable(h.Vars, func(i, j int) bool { return h.Vars[i].Name < h.Vars[j].Name })
	sort.SliceStable(h.Bodies, func(i, j int) bool { return h.Bodies[i].Name < h.Bodies[j].Name })
}

// irHeadOf is the head of the IR file data, or false when it has none.
func irHeadOf(data []byte) (irHead, bool) {
	var f struct {
		Head *irHead `json:"head"`
	}
	if err := json.NewDecoder(bytes.NewReader(data)).Decode(&f); err != nil || f.Head == nil {
		return irHead{}, false
	}
	return *f.Head, true
}
