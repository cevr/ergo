package check

import (
	"sort"
	"sync/atomic"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// requirementKeyword is the spelling of a capability (requirement) row in
// source. The keyword is the only place the checker names it, so a rename of
// the keyword touches this constant and the syntax nodes only.
const requirementKeyword = "needs"

// Object is a named entity: a type, a function, a variable, a constant, a
// package, a builtin or a context.
type Object interface {
	name() string
	pos() syntax.Pos
}

// TypeName is a declared or predeclared type.
type TypeName struct {
	Name string
	Pkg  *Package
	Pos  syntax.Pos
	Type Type
	Decl *syntax.TypeDecl
	// Laws are the laws of an operation type, a duplicate name left out
	// (stage E3b, 196l). They are not part of the type's shape, so identity,
	// satisfaction and the lowering never read them.
	Laws []*Law
	// Harness is the test harness an operation type declares (harness.go),
	// or nil.
	Harness *Harness
	file    *fileInfo
	id      int
	// ctor is the type's constructor, which a generator builds its values
	// with (tests.go rule 3); ctorState is 0 before its package's check
	// plans it, 1 while it is planned and 2 once planned.
	ctor      *Func
	ctorState uint8
	// newOp and provides are an operation type's builders that its own
	// package declares (builders.go rules 1 and 2), planned with ctor.
	newOp    *Builder
	provides []*Builder
	// Refine is the refinement of a refined defined type (refine.go), or nil.
	Refine *Refinement
	// goType marks a declaration with Go's representation and method ABI,
	// as read from a binding. A runtime-backed Ergo type still has Ergo's
	// operation ABI.
	goType bool
	// testAuthority is nonzero only on a declaration the test runner supplies.
	testAuthority testAuthority
	// Provider is the resolved plan of a derived provider (script.go), or
	// nil.
	Provider *ProviderTypes
}

// ProviderTypes are the types a derived provider's plan names (patterns.md,
// Provider plans): Field, the generic type of each operation's field, and
// None, the arguments of an operation that takes none.
type ProviderTypes struct {
	Field, None *Named
	Wrapping    bool
}

// Constructor is the function a generator builds the type's values with
// (tests.go rule 3): New<T> of its package with no type parameters, one
// result T, no error or capability row and parameters its package
// generates. nil when the package declares none.
func (o *TypeName) Constructor() *Func { return o.ctor }

// BindsGoType reports whether the declaration uses Go's type and method
// ABI rather than Ergo's.
func (o *TypeName) BindsGoType() bool { return o != nil && o.goType }

// Func is a package function, extern included.
type Func struct {
	Name string
	Pkg  *Package
	Pos  syntax.Pos
	Decl *syntax.FuncDecl
	Ptr  bool // a 196m function whose first parameter is *owner
	Sig  *Signature
	// IntBits marks a "// ergo:builtin intbits" function whose signature
	// is a same-width sign change: a call of it lowers to the unchecked
	// conversion of its argument (types.md, Conversions 6).
	IntBits  bool
	file     *fileInfo
	state    int // signature: 0 none, 1 resolving, 2 done
	sigReady atomic.Bool

	// Inferred rows: true when the row is computed from the body
	// (rows.md, Capability rows 6; rows-and-constraints §7 amendment 1).
	inferErrors, inferUses bool
	errVar, useVar         *RowVar // the inferred rows' variables (class F)
	called                 bool

	// owner is set for a function x.f(…) reaches (196m): its first
	// parameter's type is owner, or *owner, a type declared in this
	// package. selfArgs are that parameter's type arguments, each a
	// distinct type parameter of the function, which a call on an instance
	// binds.
	owner    *Named
	selfArgs []syntax.Expr
	// opOwner is set in owner's place when the first parameter's type is
	// an operation type declared in this package, with no operation of
	// the function's name (G-ex-e-2): x.f(…) reaches the function, which
	// gives the type no operation and lowers as a plain call.
	opOwner *Named
	// same holds the later package functions of the same name (196m rule
	// 3), on the one the package scope holds; overloaded marks every
	// function of a valid group, which is called only as x.f(…).
	same       []*Func
	overloaded bool
	// size is the declaration's syntax nodes (bodySize), once known.
	size int
	// goExtern is a user extern's admitted adapter of its Go target's
	// binding (extern.go, Level 2), once checkExterns admits it.
	goExtern *GoExtern
	// goCall marks the Go calling convention of a binding or admitted
	// user extern, including a raw Go error for a fallible signature.
	goCall bool
	// primitive is a language call installed on its canonical declaration,
	// not on ordinary functions of the same name or Go target.
	primitive CallPrimitive
	// asWritten: the function's doc holds `// ergo:aswritten` and it is a
	// pure identity of one parameter (aswritten.go).
	asWritten bool
}

// CallsGo reports a declaration whose call uses Go's ABI, not Ergo's
// (including the ABI of an Ergo body bound to the runtime).
func (f *Func) CallsGo() bool { return f != nil && f.goCall }

// Var is a variable: a parameter, a local or a package-level let.
type Var struct {
	Name string
	Type Type
	Pos  syntax.Pos
	// id is the declaring identifier: a diagnostic about the name is
	// reported at it (owner.go). It is nil for a parameter written
	// without a name.
	id      *syntax.Ident
	used    bool
	param   bool
	pkg     bool
	group   *switchGroup // a type-switch or catch binding: used if any arm reads it
	bindRow bool         // a capability-row binding (needs X): an entry of the frame, not a value
	// let marks a name a local `let` binds (not a pattern's); mut a `let
	// mut` name, the only kind an assignment may target (D-D1). reassigned
	// records an assignment rooted at a mut name (Q3).
	let, mut, reassigned bool
	// byValue is the value of a single-name `let mut` with no written
	// type, which gave the name its type: an assignment of another variant
	// of a union names the let to write (K3; assignStmt).
	byValue syntax.Expr
	// undiagnosed: a local bound to a value typing treats as invalid with no
	// diagnostic of its own (provisional.go).
	undiagnosed bool
	// refused marks a refused binder: a refused type test's placeholder or
	// a binder with its own diagnostic (D-D3). Only a read in a value
	// position finds it; every other lookup sees through it (lookupPast).
	refused bool
	// freshRef marks a let of a fresh Go handle: a field read through it
	// charges nothing (gofresh.go).
	freshRef bool
}

// Mut reports a `let mut` name, the only kind an assignment or a borrow
// `&x` may write (D-D1): any other variable keeps its value for its
// lifetime.
func (o *Var) Mut() bool { return o.mut }

// Const is a predeclared constant (true, false).
type Const struct {
	Name string
	Type Type
	Val  bool
}

// PkgName is an imported package's name in a file.
type PkgName struct {
	Name string
	Pos  syntax.Pos
	Pkg  *Package
	used bool
	spec *syntax.ImportSpec
	// broken marks an import that failed (reported at the import): its
	// name is bound to an empty package, so a use of it adds nothing (D3).
	broken bool
}

// Builtin is a predeclared function such as len or append, or the with
// construct.
type Builtin struct{ Name string }

// capBinding is a written capability-row binding in a function's frame: the
// bare name of a capability the row lists (rows-and-constraints §7
// amendment 3).
type capBinding struct {
	tn  *TypeName
	at  syntax.Pos
	who string
}

func (o *capBinding) name() string    { return o.tn.Name }
func (o *capBinding) pos() syntax.Pos { return o.at }

// TypeNameOf returns the canonical *TypeName referenced by o, unwrapping a
// function-frame capability binding (*capBinding) to its capability *TypeName.
func TypeNameOf(o Object) *TypeName {
	switch o := o.(type) {
	case *TypeName:
		return o
	case *capBinding:
		return o.tn
	}
	return nil
}

// Context is a context: a named context (Decl), an inline context literal
// (Lit), or a local context, the literal a body's `let x = context { … }`
// binds (Lit, Local; rows.md, Context 9). A local context is a recipe: one
// object, made by the context pass, shared by every with that names it.
type Context struct {
	Name string
	Pos  syntax.Pos
	Decl *syntax.ContextDecl
	// Lit is the syntax of an inline or a local context, nil for a named
	// context. All share the binding summary and ownership facts.
	Lit *syntax.ContextLit
	// Local marks a local context: Name is its let's name, and Lit the
	// literal the let binds.
	Local bool
	// needs and fails are a local context's summary: the capabilities and
	// the failures its provider expressions charge, checked once at its let
	// and charged at each with that builds it (rows.md, Context 9).
	needs, fails *Row
	file         *fileInfo
	binds        *capSet // capabilities the context binds; nil until resolved
	own          *capSet // the context's own entries (contextSummaries)
	// unknown marks a context that embeds, directly or not, a context that does
	// not exist (reported at the embedding): what it binds is unknown, so
	// a with of it discharges everything (D3; M18).
	unknown bool
	// budget marks the context whose summary or body passed the package's
	// context budget (contextsum.go): it gets the budget S111.
	budget bool
	pkg    *Package
	// Entries are the context's own entries as written, in source order, made
	// when its body is checked (a named, inline or local context alike): its
	// provider entries, and an entry per embedding that points to the
	// embedded context. Provider reads the
	// resolved bindings, shared with the contexts that embed it.
	Entries []*ContextEntry
	// Overrides are this context's own replace overrides, so a replaced
	// provider stays traceable: in its replace entries' source order, and
	// for one capability each overridden entry once, in the order the context
	// pass meets them (contexts by name, then entries in source order). An
	// embedded context's own overrides are on it (Entries[i].Embedded): a
	// replace of a replace is one override on each context (contextsum.go,
	// finishBody).
	Overrides []Override
	// TestAmbient is the prelude's TestAmbient for a named context whose
	// header says `needs TestAmbient` (rows.md, Test's ambient), nil for any
	// other: its build may require the test's ambient, which the test
	// runner provides, so only a test's with or a law run builds it.
	// headerRead marks the header read (contextTestAmbient).
	TestAmbient *Named
	// TestLoopback is the runner's separate loopback grant, when listed.
	TestLoopback *Named
	headerRead   bool
}

func (o *TypeName) name() string { return o.Name }
func (o *Func) name() string     { return o.Name }
func (o *Var) name() string      { return o.Name }
func (o *Const) name() string    { return o.Name }
func (o *PkgName) name() string  { return o.Name }
func (o *Builtin) name() string  { return o.Name }
func (o *Context) name() string  { return o.Name }

// A record field and an operation are Objects, so Defs records their
// declaring names (spec D-A4, invariant 1).
func (o *Field) name() string     { return o.Name }
func (o *Field) pos() syntax.Pos  { return o.Pos }
func (o *Method) name() string    { return o.Name }
func (o *Method) pos() syntax.Pos { return o.Pos }

func (o *TypeName) pos() syntax.Pos { return o.Pos }
func (o *Func) pos() syntax.Pos     { return o.Pos }
func (o *Var) pos() syntax.Pos      { return o.Pos }
func (o *Const) pos() syntax.Pos    { return syntax.NoPos }
func (o *PkgName) pos() syntax.Pos  { return o.Pos }
func (o *Builtin) pos() syntax.Pos  { return syntax.NoPos }
func (o *Context) pos() syntax.Pos  { return o.Pos }

// switchGroup ties the per-arm variables of one type-switch or catch
// binding: the binding is read when any arm reads it (rows.md, Totality 1).
type switchGroup struct{ used bool }

// Scope is a lexical frame.
type Scope struct {
	parent *Scope
	names  map[string]Object
	// frame marks a function body's frame: its parameters, its written
	// capability-row bindings and its top-level locals
	// (rows-and-constraints §7 amendment 3).
	frame bool
	// barrier marks a with block or a trailing block: return,
	// break and continue may not cross it (grammar.md, Statements 5).
	barrier bool
}

func newScope(parent *Scope) *Scope { return &Scope{parent: parent, names: map[string]Object{}} }

func (s *Scope) lookup(name string) (Object, *Scope) {
	for sc := s; sc != nil; sc = sc.parent {
		if o, ok := sc.names[name]; ok {
			return o, sc
		}
	}
	return nil, nil
}

func (s *Scope) insert(name string, o Object) {
	if name == "_" {
		return
	}
	s.names[name] = o
}

// ReExports is each exported name of p's scope that names an object p does
// not declare (a `// ergo:alias` re-export of a prelude type or function)
// or a builtin a `// ergo:builtin` directive declares, by name: the names
// p's importers spell for objects whose own package is elsewhere or none.
func (p *Package) ReExports() map[string]Object {
	out := map[string]Object{}
	if p == nil || p.Scope == nil {
		return out
	}
	for name, o := range p.Scope.names {
		if !isExported(name) {
			continue
		}
		switch o := o.(type) {
		case *Builtin:
			out[name] = o
		case *TypeName:
			if o.Pkg != nil && o.Pkg != p {
				out[name] = o
			}
		case *Func:
			if o.Pkg != nil && o.Pkg != p {
				out[name] = o
			}
		}
	}
	return out
}

// Exported returns the package's exported objects, sorted by name: its
// summary for importers (grammar.md, Visibility 2).
func (p *Package) Exported() []Object {
	var out []Object
	for name, o := range p.Scope.names {
		if isExported(name) {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].name() < out[j].name() })
	return out
}

// DeclaresName reports whether name is declared in p's package scope or
// named contexts.
func (p *Package) DeclaresName(name string) bool {
	if p == nil {
		return false
	}
	if p.Scope != nil {
		if _, ok := p.Scope.names[name]; ok {
			return true
		}
	}
	_, ok := p.Contexts[name]
	return ok
}

// Lookup returns the object bound directly to name in p's package scope
// (including re-exported aliases), or nil if none.
func (p *Package) Lookup(name string) Object {
	if p == nil || p.Scope == nil {
		return nil
	}
	return p.Scope.names[name]
}

type fileInfo struct {
	syntax  *syntax.File
	index   int
	scope   *Scope // the file's import names
	imports []*PkgName
}

// methods returns the method set of the origin of n, keyed by name.
func (n *Named) method(name string) *Func {
	o := n.origin()
	if o.methods == nil {
		return nil
	}
	return o.methods[name]
}

// opFunc is the package function on the operation type n named name, or
// nil (G-ex-e-2).
func (n *Named) opFunc(name string) *Func { return n.origin().opFuncs[name] }

func (n *Named) addMethod(f *Func) bool {
	if n.methods == nil {
		n.methods = map[string]*Func{}
	}
	if _, dup := n.methods[f.Name]; dup {
		return false
	}
	n.methods[f.Name] = f
	n.mlist = append(n.mlist, f)
	return true
}
