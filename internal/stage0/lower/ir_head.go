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
//     (rows.md, Capability rows 7), the field that holds the scope of the
//     owning with in force (inforce.go), and the program's entry: the function Go's main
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
	"maps"
	"path"
	"reflect"
	"slices"
	"sort"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// irHead is an IR file's head.
type irHead struct {
	Imports []irHeadImport `json:"imports"`
	Types   []irHeadType   `json:"types"`
	Funcs   []irHeadFunc   `json:"funcs"`
	Vars    []irHeadVar    `json:"vars"`
	Bodies  []irFunc       `json:"bodies"`
	Task    *irHeadTask    `json:"task,omitempty"`
	Scope   *irHeadScope   `json:"scope,omitempty"`
	Entry   *irHeadEntry   `json:"entry,omitempty"`
	Reads   []irHeadRead   `json:"reads,omitempty"`
	Tabs    []irHeadTab    `json:"tabs,omitempty"`
}

// irHeadTab is a pure function's memo table (tabulate.go): the Go
// text's flags and values arrays and the function that fills an entry
// by calling Func. A reader that keeps no table reads flags[i].Ready()
// as false and Fill(i, a…) as Func(a…): the function is pure, so the
// call returns what the table would.
type irHeadTab struct {
	Func  string `json:"func"`
	Flags string `json:"flags"`
	Vals  string `json:"vals"`
	Fill  string `json:"fill"`
}

// irHeadRead is a getter the Go text declares and the IR has no body of:
// Func returns the Go package variable Var (path.Name) as it is
// (ir_govar.go, goVarGetter), so a reader of the IR alone may give it the
// value its target knows (runtime.GOOS) without reading the Go text.
type irHeadRead struct {
	Func string `json:"func"`
	Var  string `json:"var"`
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
	Text    []irHeadText `json:"text,omitempty"`
	// Ergo is the name a failure report prints before the record's text
	// (runtime.md, Exit causes), for a record of the entry's failure row:
	// the record's own name for one whose Error the program writes
	// (text.go, errorMethod), package.Name for one a binding's Go type
	// reports (its Error prints the Ergo name and fields).
	Ergo string `json:"ergo,omitempty"`
}

// irHeadText is one field of a record's text (runtime.md, Text) in the
// order the text writes them, the record's declaration order: Label is
// the field's Ergo name the text prints, Field the struct field that
// holds it.
type irHeadText struct {
	Label string `json:"label"`
	Field string `json:"field"`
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

// irHeadScope is the role of the environment's field that holds the scope
// of the innermost owning with in force (inforce.go, envWith): its Go type,
// a pointer to the runtime's frame scope, and the field. The program
// carries it only when it holds a row.
type irHeadScope struct {
	Type  string `json:"type"`
	Field string `json:"field"`
}

// irHeadEntry is the program's entry: Go's main builds the environment
// Env with the task in its task field and calls Func with it; Fails says
// Func returns the program's failure (an error) for the exit report.
// Host are the capabilities the host provides in that environment.
type irHeadEntry struct {
	Func  string      `json:"func"`
	Env   string      `json:"env"`
	Fails bool        `json:"fails"`
	Host  []string    `json:"host"`
	Exit  *irHeadExit `json:"exit,omitempty"`
	// Failures are the types of Func's failure row, as the IR spells
	// them, in the row's order. The head declares each; one whose type
	// has an Ergo name is reported as "error: " + Ergo + "{" + its Text's
	// "Label:value" joined by spaces + "}", and a reader refuses a
	// program whose row holds one without an Ergo name.
	Failures []string `json:"failures,omitempty"`
}

// irHeadExit is main's exit cause (runtime.md, Exit causes): the Go type
// of the failure runtime/v1's exit report ends the program with by its own
// status (report: v1.Exit), and its fields that hold the status and the
// message. The entry's head declares the type and its fields' types
// (headExitTypes), as reflect reads them from the runtime.
type irHeadExit struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// headExitTypes are the exit cause of a failing entry and the head types
// that declare it: v1.Exit as a struct, and each field type of a package
// as the defined type of its basic kind, spelled as the IR spells a Go
// package's type (path.Name).
func headExitTypes() (*irHeadExit, []irHeadType) {
	t := reflect.TypeFor[v1.Exit]()
	spell := func(t reflect.Type) string {
		if t.PkgPath() == "" {
			return t.Name()
		}
		return t.PkgPath() + "." + t.Name()
	}
	var types []irHeadType
	var fields []irHeadVar
	for i := range t.NumField() {
		f := t.Field(i)
		if f.Type.PkgPath() != "" {
			types = append(types, irHeadType{Name: spell(f.Type), Kind: "defined", Of: f.Type.Kind().String()})
		}
		fields = append(fields, irHeadVar{Name: f.Name, Type: spell(f.Type)})
	}
	types = append(types, irHeadType{Name: spell(t), Kind: "struct", Fields: fields})
	code, _ := t.FieldByName("Code")
	message, _ := t.FieldByName("Message")
	return &irHeadExit{Type: spell(t), Code: code.Name, Message: message.Name}, types
}

// headRecord records, for the head, the declaration of each Go package's
// type t names that the program's Go text does not declare (a type of the
// runtime or of a Go package an extern binds: a failure record, a result),
// from the checker's resolution of it: a record as a struct of its fields
// (each field's type spelled as the IR spells it, and recorded in turn), a
// defined type over a basic one as that. A reader of the IR then lays the
// record out as any of the program's own (a flat worker's
// ergoFlat[V, path.Denied], a host failure, a result of fs.Info).
func (b *irBuilder) headRecord(t check.Type, site syntax.Node) {
	if b.l.ir == nil {
		return
	}
	switch u := t.(type) {
	case *check.Slice:
		b.headRecord(u.Elem, site)
	case *check.Pointer:
		b.headRecord(u.Elem, site)
	case *check.Map:
		b.headRecord(u.Key, site)
		b.headRecord(u.Elem, site)
	case *check.Tuple:
		for _, e := range u.Types {
			b.headRecord(e, site)
		}
	case *check.Named:
		if _, ok := check.GoRefElem(u); ok {
			// go.Ref[T] is a Go *T the IR passes as is: no reader lays
			// out T, and its fields name what the program may never
			// name (an Option, another import), which the naming pass
			// gave no name.
			return
		}
		if len(u.TArgs) > 0 || len(u.TParams) > 0 {
			for _, a := range u.TArgs {
				b.headRecord(a, site)
			}
			return
		}
		name := b.spelling(b.fc.goType(u))
		if !strings.Contains(name, "/") {
			return // the program's own Go text declares it
		}
		h := &b.l.ir.head
		if h.records == nil {
			h.records = map[string]irHeadType{}
		}
		if _, ok := h.records[name]; ok {
			return
		}
		switch under := u.Underlying().(type) {
		case *check.Struct:
			h.records[name] = irHeadType{Name: name, Kind: "struct", Fields: []irHeadVar{}}
			fields := []irHeadVar{}
			for _, f := range under.Fields {
				fields = append(fields, irHeadVar{Name: f.Name, Type: b.goType(f.Type, site)})
			}
			h.records[name] = irHeadType{Name: name, Kind: "struct", Fields: fields}
		case *check.Basic:
			h.records[name] = irHeadType{Name: name, Kind: "defined", Of: b.goType(under, site)}
		}
	}
}

// irHeadExtras are what the builder records for the head while it lowers:
// the bodies keyed by their receiver type, the task's role and the entry.
type irHeadExtras struct {
	bodies []irFunc
	task   *irHeadTask
	scope  *irHeadScope
	entry  *irHeadEntry
	texts  map[string][]irHeadText
	reads  map[string]string
	// records are the Go package types the IR names and the Go text does
	// not declare, by their IR spelling (headRecord).
	records map[string]irHeadType
	// failures are the report of each record of the entry's failure row,
	// by its IR spelling (headFailures).
	failures map[string]irHeadFailure
	tabs     []irHeadTab
}

// irHeadFailure is what a failure report prints of a record: its Ergo
// name and, for a record whose text the program does not write, its
// fields (a binding's Go type, whose Error prints them in declaration
// order, as a record's text does).
type irHeadFailure struct {
	ergo string
	text []irHeadText
}

// headTab records the memo table of the function fname (tabulate.go).
func (l *lowerer) headTab(fname, flags, vals, fill string) {
	if l.ir == nil {
		return
	}
	l.ir.head.tabs = append(l.ir.head.tabs, irHeadTab{Func: fname, Flags: flags, Vals: vals, Fill: fill})
}

// headFailures records the entry's failure row from the checker's
// resolution of main's signature: each member's IR spelling, in the
// row's order, and for a record its report. A record whose declaration
// binds a Go type (`extern go P.T type T {…}`) is reported by that type's
// Error, which prints package.Name and the fields; any other record's
// Error is the program's (text.go, errorMethod), which prints its name
// and the text headText records.
func (l *lowerer) headFailures(main *check.Func, fc *funcCtx) []string {
	if l.ir == nil || main.Sig.Errors == nil {
		return nil
	}
	b := &irBuilder{fc: fc, l: l, st: l.ir, locals: map[*check.Var]int{}, env: -1}
	var out []string
	for _, t := range main.Sig.Errors.Elems() {
		name := b.goType(t, main.Decl.Name)
		out = append(out, name)
		n, ok := t.(*check.Named)
		if !ok || n.Obj == nil || n.Obj.Decl == nil {
			continue
		}
		rec, ok := n.Underlying().(*check.Struct)
		if !ok {
			continue
		}
		if l.ir.head.failures == nil {
			l.ir.head.failures = map[string]irHeadFailure{}
		}
		if n.Obj.Decl.Extern == nil {
			l.ir.head.failures[name] = irHeadFailure{ergo: n.Obj.Name}
			continue
		}
		text := []irHeadText{}
		for _, f := range rec.Fields {
			text = append(text, irHeadText{Label: f.Name, Field: f.Name})
		}
		l.ir.head.failures[name] = irHeadFailure{ergo: n.Obj.Pkg.Name + "." + n.Obj.Name, text: text}
	}
	return out
}

// headText records the text of the record type goType (as the Go text
// spells it) the program writes: its fields in the text's order.
func (l *lowerer) headText(goType string, text []irHeadText) {
	if l.ir == nil {
		return
	}
	if l.ir.head.texts == nil {
		l.ir.head.texts = map[string][]irHeadText{}
	}
	l.ir.head.texts[goType] = text
}

// headRead records that the getter name returns the Go package variable
// v (path.Name) as it is.
func (l *lowerer) headRead(name, v string) {
	if l.ir == nil {
		return
	}
	if l.ir.head.reads == nil {
		l.ir.head.reads = map[string]string{}
	}
	l.ir.head.reads[name] = v
}

// headAdapterMethod records the IR body of an operations adapter's method
// (calls.go, operations) that forwards to its table function: receiver a
// (local 0), the task (local 1), then the operation's n parameters. A
// table function that takes the environment is given the one the Go text
// computes (headEnvPrelude: locals e and c after the parameters); call is
// built over those locals; ret says the method returns its value.
func (l *lowerer) headAdapterMethod(adapter, method string, call *irExpr, ret bool, envFree bool, n int) {
	if l.ir == nil {
		return
	}
	k := "expr"
	if ret {
		k = "ret"
	}
	f := irFunc{Name: adapter + "." + method}
	if !envFree {
		f.Locals = []irLocal{{Name: "e", Type: "*" + l.env()}, {Name: "c", Type: l.env()}}
		f.Body = headEnvPrelude(l.env(), 2+n, 3+n)
	}
	f.Body = append(f.Body, &irStmt{K: k, X: call})
	l.ir.head.bodies = append(l.ir.head.bodies, f)
}

// headEnvPrelude is the IR of the Go text's choice of an adapter method's
// environment (calls.go, operations): e := a.env; when e is nil or runs
// another task, c := Env{task: t} (a copy of *e with the caller's task
// when e is set) and e = &c. e and c are locals e and c of env's types.
func headEnvPrelude(env string, e, c int) []*irStmt {
	local := func(i int) *irExpr { return &irExpr{K: "local", I: i} }
	null := func() *irExpr { return &irExpr{K: "nil", T: "*" + env} }
	task := func(x *irExpr) *irExpr { return &irExpr{K: "field", Name: envTask, X: x} }
	return []*irStmt{
		{K: "def", Local: e, X: &irExpr{K: "field", Name: "env", X: local(0)}},
		{K: "if", X: &irExpr{K: "bin", Op: "||", X: &irExpr{K: "bin", Op: "==", X: local(e), Y: null()}, Y: &irExpr{K: "bin", Op: "!=", X: task(local(e)), Y: local(1)}}, Then: []*irStmt{
			{K: "def", Local: c, X: &irExpr{K: "lit", T: env, Elems: []*irExpr{local(1)}, Keys: []string{envTask}}},
			{K: "if", X: &irExpr{K: "bin", Op: "!=", X: local(e), Y: null()}, Then: []*irStmt{
				{K: "set", Local: c, X: &irExpr{K: "deref", X: local(e)}},
				{K: "store", X: task(&irExpr{K: "addr", X: local(c)}), Y: local(1)},
			}},
			{K: "set", Local: e, X: &irExpr{K: "addr", X: local(c)}},
		}},
	}
}

// headForward is the call an adapter's method makes of the table
// function fd over the method's locals: the environment (local 2+n, the
// prelude's e) when fd takes one, its receiver a.v (by address or by
// value as fd takes it; ptrSource says v holds a pointer) and its n
// parameters, after the receiver (local 0) and the task (local 1).
func headForward(fd *funcDecl, ptrSource bool, n int) *irExpr {
	recv := &irExpr{K: "field", Name: "v", X: &irExpr{K: "local"}}
	switch {
	case fd.ptr && !ptrSource:
		recv = &irExpr{K: "addr", X: recv}
	case !fd.ptr && ptrSource:
		recv = &irExpr{K: "deref", X: recv}
	}
	var lead, args []*irExpr
	if !fd.envFree {
		lead = []*irExpr{{K: "local", I: 2 + n}}
	}
	for i := range n {
		args = append(args, &irExpr{K: "local", I: 2 + i})
	}
	if fd.method != nil {
		return &irExpr{K: "mcall", Name: fd.name, X: recv, Args: append(lead, args...)}
	}
	return &irExpr{K: "call", Name: fd.name, Args: slices.Concat(lead, []*irExpr{recv}, args)}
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
		for _, g := range files {
			if path.Dir(g.Path) != dir || !strings.HasSuffix(g.Path, ".go") || strings.HasSuffix(g.Path, "_test.go") {
				continue
			}
			headGoFile(&h, g.Data)
		}
		signed := map[string]bool{}
		for _, s := range h.Funcs {
			signed[s.Name] = true
		}
		main := extras.entry != nil && signed[extras.entry.Func]
		for _, b := range extras.bodies {
			if signed[b.Name] {
				h.Bodies = append(h.Bodies, b)
			}
		}
		for name, v := range extras.reads {
			if signed[name] {
				h.Reads = append(h.Reads, irHeadRead{Func: name, Var: v})
			}
		}
		for j, t := range h.Types {
			if text, ok := extras.texts[t.Name]; ok && t.Kind == "struct" {
				h.Types[j].Text = text
			}
		}
		for _, t := range extras.tabs {
			if signed[t.Fill] || signed[t.Func] {
				h.Tabs = append(h.Tabs, t)
			}
		}
		if main {
			h.Task, h.Scope, h.Entry = extras.task, extras.scope, extras.entry
			if extras.entry != nil {
				h.Entry = headEntryAsSigned(*extras.entry, h.Funcs)
				if h.Entry.Fails {
					exit, types := headExitTypes()
					h.Entry.Exit = exit
					h.Types = append(h.Types, types...)
				}
			}
		}
		declared := map[string]bool{}
		for _, t := range h.Types {
			declared[t.Name] = true
		}
		// The Go package types the file names (its bodies and locals, the
		// head's signatures, a record added here), each declared once.
		names := slices.Sorted(maps.Keys(extras.records))
		for added := true; added; {
			added = false
			pre, _ := json.Marshal(h)
			text := slices.Concat(f.Data, pre)
			for _, n := range names {
				if !declared[n] && bytes.Contains(text, []byte(n)) {
					declared[n] = true
					h.Types = append(h.Types, extras.records[n])
					added = true
				}
			}
		}
		if h.Entry != nil {
			// The report of each record of the entry's failure row.
			for j, t := range h.Types {
				fl, ok := extras.failures[t.Name]
				if !ok || t.Kind != "struct" || !slices.Contains(h.Entry.Failures, t.Name) {
					continue
				}
				h.Types[j].Ergo = fl.ergo
				if fl.text != nil {
					h.Types[j].Text = fl.text
				}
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

// headGoFile adds the declarations of the Go file src to h, each as
// written: it gives no name a meaning (q7). The entry's package is the one
// that signs the function the builder's entry fact names (headedFiles), so
// Go's main, its init functions and blank declarations are listed like any
// other and named by nothing a body reaches.
func headGoFile(h *irHead, src []byte) {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "", src, parser.SkipObjectResolution)
	if err != nil {
		return
	}
	paths := map[string]string{}
	for _, is := range file.Imports {
		p := strings.Trim(is.Path.Value, `"`)
		name := path.Base(p)
		if is.Name != nil {
			name = is.Name.Name
		}
		paths[name] = p
		if !slices.Contains(h.Imports, irHeadImport{Name: name, Path: p}) {
			h.Imports = append(h.Imports, irHeadImport{Name: name, Path: p})
		}
	}
	headQualify(file, paths)
	for _, d := range file.Decls {
		switch d := d.(type) {
		case *ast.FuncDecl:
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
					h.Types = append(h.Types, headType(s))
				case *ast.ValueSpec:
					if d.Tok != token.VAR || s.Type == nil {
						continue
					}
					for _, n := range s.Names {
						h.Vars = append(h.Vars, irHeadVar{Name: n.Name, Type: headExpr(s.Type)})
					}
				}
			}
		}
	}
}

// headQualify spells each package-qualified name of file by its package's
// path (path.Name), as the IR's bodies and locals spell a Go package's
// type: the Go text's import name (`ergo.Denied`) is the text's own
// choice, and one type under two spellings is two types to a reader of
// the IR (a flat worker's *ergoFlat[string, ergo.Denied] beside the
// locals' ergoFlat[string, github.com/cevr/ergo/runtime/v1.Denied]).
func headQualify(file *ast.File, paths map[string]string) {
	ast.Inspect(file, func(n ast.Node) bool {
		if s, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := s.X.(*ast.Ident); ok {
				if p, ok := paths[id.Name]; ok {
					s.X = &ast.Ident{NamePos: id.NamePos, Name: p}
				}
			}
		}
		return true
	})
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
	sort.SliceStable(h.Reads, func(i, j int) bool { return h.Reads[i].Func < h.Reads[j].Func })
	sort.SliceStable(h.Tabs, func(i, j int) bool { return h.Tabs[i].Func < h.Tabs[j].Func })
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
