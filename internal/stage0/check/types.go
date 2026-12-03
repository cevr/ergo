package check

import (
	"math/bits"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Type is a checked type. Named types are nominal: two are identical only
// when they come from one declaration with identical type arguments.
type Type interface {
	String() string
	aType()
}

// BasicKind is the kind of a basic type.
type BasicKind int

// The basic kinds. A literal takes one of these types, or a declared type
// over one, from its context (196u); there are no untyped kinds.
const (
	Invalid BasicKind = iota
	Bool
	String
	Int
	Int8
	Int16
	Int32
	Int64
	Uint
	Uint8
	Uint16
	Uint32
	Uint64
	Uintptr
	Float32
	Float64
	Complex64
	Complex128
	Duration
)

// Basic is a predeclared basic type.
type Basic struct {
	Kind BasicKind
	Name string
}

// Named is a declared type: a struct, an interface (a capability or an
// interface type), a union or a machine. An instance of a generic
// declaration has Orig set and TArgs filled; the origin has TParams.
type Named struct {
	Obj     *TypeName
	Orig    *Named
	TArgs   []Type
	TParams []*TypeParam

	under      Type
	underReady atomic.Bool
	def        Type             // origin only: the type a defined type `type N T` is defined over
	methods    map[string]*Func // origin only, keyed: method sets are linear
	// opFuncs, on an operation type's origin only, are the package
	// functions whose first parameter is the operation type: x.f(…)
	// reaches them after its operations (types.md, Methods 1; G-ex-e-2).
	// They are no methods: they give the type no operation.
	opFuncs map[string]*Func
	mlist   []*Func
	state   int // 0 unresolved, 1 resolving, 2 resolved
	foreign bool
	ctx     *checker // the checker that created an instance; it substitutes the body lazily
	// alias is the type that `type A = B` names when B is an existing type
	// (types.md, Unions 7): every use of A resolves to it, so no type
	// holds this Named (resolvedType, aliasOf).
	alias        Type
	aliasShallow bool // the alias's target is being read shallowly (aliasOf)
	// impls, on an origin only, are the operation types its implements
	// clause names, at its own type parameters; implExprs are their
	// expressions (implements.go).
	impls     []*Named
	implExprs []syntax.Expr
}

// Alias returns the type a declaration `type A = B` names when its one
// variant is an existing type, and nil for every other declaration.
func (n *Named) Alias() Type {
	return n.origin().alias
}

// Struct is a struct type.
type Struct struct {
	Fields []*Field
	// includes are the `..R` members of a record declaration, in source
	// order, until expandIncludes splices R's fields in (include.go).
	includes  []*include
	expanding bool // its includes are being spliced in (an inclusion cycle)
	// obj is the record declaration whose body this is (an instance keeps
	// its origin's), so its package owns the fields: a defined type over the
	// record shares this body and so the package (authority.go).
	obj *TypeName
}

// Field is a struct field.
type Field struct {
	Name string
	Type Type
	Pos  syntax.Pos
	// WireKey is the explicit codec key on the declaring field, or empty
	// for the default. WireFieldName reads it through Origin, so included
	// and instantiated fields keep one authoritative declaration.
	WireKey string
	// origin is the field of the record declaration that declares this
	// field: the field itself in its own record, the included record's
	// field in a record that includes it with `..R` (types.md, Structs 7),
	// and the generic declaration's field in an instance. nil means the
	// field itself.
	origin *Field
	// provider is the Ergo NewF and Call of a derived provider's field
	// whose field type is declared in Ergo (provider.go), or nil.
	provider *ProviderCalls
}

// Origin is the declaration of f: two fields have the same declaration
// when their origins are one field. A spread copies a field only from a
// field of the same declaration (types.md, Structs 3).
func (f *Field) Origin() *Field {
	if f.origin != nil {
		return f.origin
	}
	return f
}

// Interface is an interface: method signatures (an operation type when it
// is named) and a type-set member, or a predeclared constraint (lent,
// wire, comparable; 196g).
type Interface struct {
	Methods []*Method
	Set     TypeSet // the predeclared constraint's type set; SetAll for a method set
	// Terms is the type-set member `~int | ~int64` (typeset.go; types.md,
	// Generics 2), nil when the operation type has none. An operation
	// type with one is a constraint only.
	Terms []*Term
	// ConstraintOnly operation types lower by copies: a generic operation
	// or a type referring to its claimant has no dynamic representation.
	ConstraintOnly bool
	selfUses       []*SelfType
	// byName holds the methods sorted by name, once, when the type is
	// resolved (go/types NewInterfaceType): identity reads it and never
	// sorts (round 11 M3).
	byName []*Method
	// obj is the operation type's declaration (an instance keeps its
	// origin's), so its package owns the unexported operations; nil for a
	// predeclared constraint and the context protocol (authority.go).
	obj *TypeName
	// includes are the operation types its members `..I` include, at
	// this instance's type arguments (implements.go).
	includes []*Named
}

// TypeSet is the predeclared constraint a universe name gives (types.md,
// Generics 2): comparable admits the types with == that cannot panic, a
// structural predicate with no finite set of terms, so it stays a
// language name; lent admits every type and keeps none; wire (types.md,
// Codecs 1) admits the types with a wire form. ordered and number are no
// longer here: they are type-set members declared in the prelude, and
// every operator a type parameter takes comes from its set's terms
// (typeset.go), for std and user code alike.
type TypeSet uint8

// The type sets.
const (
	SetAll        TypeSet = iota // every type: a method set or no constraint
	SetWire                      // wire: the types with a wire form
	SetComparable                // comparable
)

func (s TypeSet) String() string {
	switch s {
	case SetWire:
		return "wire"
	case SetComparable:
		return "comparable"
	}
	return "any"
}

// Method is a method of an interface.
type Method struct {
	Name string
	Sig  *Signature
	Pos  syntax.Pos
	// pkg is the package that declares an unexported operation, part of
	// its identity as in Go (grammar.md, Visibility 2): an inner of lib
	// and an inner of main are different operations. Nil for an exported
	// one and for a checker-built protocol (contextProtocol).
	pkg *Package
}

// Union is a closed set of struct variants.
type Union struct {
	Variants []Type
	// Bad: a variant failed to resolve (reported), so a case that names no
	// listed variant may name the lost one: no case diagnostic follows (D3).
	Bad bool
	// Row is set for a row value, the value type of an error row: the type
	// of a `case err:` binding and of an error row parameter in a type
	// position (rows.md, Catch 7; types.md, Generics 1; q47). Variants are
	// its elements. Its identity is the row's set, and it lowers to a Go
	// error. A declared union's underlying type has no Row.
	Row *Row
}

// MachineType is a `machine[S, E]` declaration's type.
type MachineType struct {
	State, Signal Type
}

// Slice is []T.
type Slice struct{ Elem Type }

// Array is the fixed array [N]T (196y): a value of Len elements.
type Array struct {
	Len  int64
	Elem Type
}

// Map is map[K]V.
type Map struct{ Key, Elem Type }

// Pointer is *T, a borrow: only a parameter or receiver type.
type Pointer struct{ Elem Type }

// NoopFunc reports func() with no rows and no type parameters: a pure
// function of nothing to nothing, whose one behaviour is to return. Its
// generator is that function (LAW-GEN-FUNC), so a record that holds one,
// such as a provider's Wait, is generated.
func NoopFunc(s *Signature) bool {
	return len(s.TParams) == 0 && len(s.Params) == 0 && len(s.Results) == 0 && s.Errors.Empty() && s.Uses.Empty() && !s.Entry && !s.Defects
}

// Signature is a function type: parameters, value results and two rows. A
// declaration's signature also holds its type parameters, every one
// declared in brackets (196g). NBracket counts the ones a written type
// argument list names: all of them, less those a 196m call's first
// argument binds (selfSig).
type Signature struct {
	TParams  []*TypeParam
	NBracket int
	Params   []*Var
	Results  []Type
	// Fallible records an explicit failure contract. Substituting its row
	// to empty makes the instance infallible (Interface assignability 1).
	Fallible bool
	Errors   *Row
	Uses     *Row
	// NonEscaping marks the type of a parameter written as a function
	// type without `escaping` (196e; types.md, Function values 2): a value
	// of it lives no longer than the call that received it (escaping.go).
	// It is part of the type's identity, so func(g func()) and
	// func(g escaping func()) are distinct types; assignability ignores it
	// at the top level and escaping.go refuses the use instead. Added in
	// check-v1 stage E2 (additive).
	NonEscaping bool
	// Entry marks the type of an entry's send, a parameter written
	// `entry func(…)` (runtime.md, Machines and actors 14): the runner
	// gives a value of it to a machine's work, and no Ergo code makes one,
	// since a value of another function type is not assignable to it
	// (assignability). It is part of the type's identity.
	Entry bool
	// Takes lists the parameters a written `takes` clause names, by index
	// into Params, in the clause's order; TakesSelf is a bare `takes` of an
	// operation: the value the operation is called on (resource ownership A1; resources
	// R19). Function-type identity reads them in A3 (Gap 39).
	Takes     []int
	TakesSelf bool
	// MutSelf marks an operation written `mut Bump()`: it writes its
	// receiver, so a type argument's function on mut T implements it at a
	// constraint, and a generic body calls it on a mut T only (types.md,
	// Generics 2; MODES-4).
	MutSelf bool
	// Defects marks a function signature written with `defects`
	// (NO-UNREACHABLE §3): its body may execute `die` or call `defects`
	// functions. Plain fits marked; marked does not satisfy unmarked.
	Defects bool
}

// Kind is the kind of a type parameter (rows-and-constraints §3: by
// position).
type Kind int

// The kinds.
const (
	KindType   Kind = iota // a type
	KindErrors             // an error row
	KindUses               // a capability row
)

func (k Kind) String() string {
	switch k {
	case KindErrors:
		return "an error row"
	case KindUses:
		return "a capability row"
	}
	return "a type"
}

// joinKinds is the kind of a parameter seen in positions of kinds a and b
// (types.md, Generics 1; q47). An error row parameter may also stand in a
// type position, where it names the row's value type, so a type and an
// error row join to the error row. Any other two kinds conflict.
func joinKinds(a, b Kind) (Kind, bool) {
	switch {
	case a == b:
		return a, true
	case a == KindType && b == KindErrors, a == KindErrors && b == KindType:
		return KindErrors, true
	}
	return a, false
}

// TypeParam is a type or row parameter.
type TypeParam struct {
	Name       string
	Kind       Kind
	Constraint Type // nil for none: every type, no operation but assignment
	Pos        syntax.Pos
	// Slot marks an error row parameter of a function that stands alone as
	// a type argument of a generic type in the function's signature, such
	// as F in `func Await[T, F](a Async[T, F]) T fails F` (CK-rowarg). Go
	// must see the argument's value type there, so the lowering makes it a
	// Go type parameter constrained by error: one error type when its row
	// has one element, error otherwise (types.md, Generics 6 and 8).
	Slot bool
	// Own is the mark own, [T own]: a resource may bind the parameter,
	// and the declaration's body is held to it, as to a resource's
	// value (types.md, Generics 9; EXM2). A parameter without it binds
	// plain data only.
	Own      bool
	conflict bool // a kind conflict, already reported: resolves to nothing
	id       int
}

// SelfType names the claimant within an operation type or its member law.
// Args is nil for bare Self. The owner gives the meaning of the positions,
// including when an operation is inherited through an include.
type SelfType struct {
	Args   []Type
	owner  *Named
	source string // operation or law, for a failed reapplication
}

// Reapplied is a type parameter's claimant with its claim arguments
// replaced by Args. It becomes a named type in a concrete copy.
type Reapplied struct {
	Param *TypeParam
	Args  []Type
}

// RowVar is the inferred row of a function that writes no row (class F):
// the error row or the capability row of an unexported function, one
// variable each, as the only element of the signature's row. Types never
// change: inference writes the row it solves into the variable's side slot,
// never into the signature. While the function's component is inferred the
// variable is unbound, and a type that holds it keys no cache that outlives
// the inference (intern.go). When the component is final the variable is
// bound for good, and resolving a row replaces it by its solution.
type RowVar struct {
	Fn    *Func
	Kind  Kind // KindErrors or KindUses
	sol   *Row // the solution so far (final when final is set); no variable
	final bool

	// A use of a generic function's variable (a call, an explicit
	// instantiation, a saved value) is the variable of with a delayed
	// substitution m of the function's type parameters: its row is the
	// solution with m applied (round 12 M1; rustc EarlyBinder). ctx is the
	// check that made the use.
	of  *RowVar
	m   map[*TypeParam]Type
	ctx *checker
}

// root is the variable itself, for a use.
func (v *RowVar) root() *RowVar {
	if v.of != nil {
		return v.of
	}
	return v
}

// Solution returns the variable's solved row (final after the check), with
// a use's substitution applied.
func (v *RowVar) Solution() *Row {
	if v.of != nil && v.ctx != nil {
		v.ctx.lazyMu.Lock()
		r, _ := v.ctx.types.varRow(v)
		v.ctx.lazyMu.Unlock()
		return r
	}
	return v.root().sol
}

// Final reports a variable bound for good; a final variable with no
// solution is the empty row.
func (v *RowVar) Final() bool { return v.root().final }

// RowArg is a row bound to a row-kinded type parameter: the type argument of
// E in Task[T, E] or a row inferred for E or R.
type RowArg struct{ Row *Row }

// Wired is the row element wired[T] for a wire type parameter T: the
// failures of decode[T], which only T's type argument decides (types.md,
// Codecs 2; owner q80). Substitution replaces it by the argument's wire
// row (typeops.go subst), so an instance's row is concrete. Uses marks
// the element of a needs row: the capabilities of T's codec functions
// (types.md, Codecs 9; q141), which an instance replaces by the needs of
// the argument's Wire and ParseX functions.
type Wired struct {
	T    *TypeParam
	Uses bool
}

// Tuple is the value of a call with several results.
type Tuple struct{ Types []Type }

// noValue is the "type" of an expression with no value, and the binding of a
// result-position type parameter by a block with no value (Q3).
type noValue struct{}

// NoValue is the one no-value type.
var NoValue Type = &noValue{}

func (*Basic) aType()       {}
func (*Named) aType()       {}
func (*Struct) aType()      {}
func (*Interface) aType()   {}
func (*Union) aType()       {}
func (*MachineType) aType() {}
func (*Slice) aType()       {}
func (*Array) aType()       {}
func (*Map) aType()         {}
func (*Pointer) aType()     {}
func (*Signature) aType()   {}
func (*TypeParam) aType()   {}
func (*SelfType) aType()    {}
func (*Reapplied) aType()   {}
func (*RowArg) aType()      {}
func (*Wired) aType()       {}
func (*Tuple) aType()       {}
func (*noValue) aType()     {}
func (*RowVar) aType()      {}

// Typ holds the basic types by kind.
var Typ = func() []*Basic {
	names := map[BasicKind]string{
		Invalid: "invalid type", Bool: "bool", String: "string", Int: "int", Int8: "int8", Int16: "int16", Int32: "int32", Int64: "int64",
		Uint: "uint", Uint8: "uint8", Uint16: "uint16", Uint32: "uint32", Uint64: "uint64", Uintptr: "uintptr",
		Float32: "float32", Float64: "float64", Complex64: "complex64", Complex128: "complex128", Duration: "duration",
	}
	out := make([]*Basic, Duration+1)
	for k := range out {
		out[k] = &Basic{Kind: BasicKind(k), Name: names[BasicKind(k)]}
	}
	return out
}()

var invalid = Typ[Invalid]

func (t *Basic) String() string { return t.Name }

// IsTransitionalPreludeType reports whether o is currently re-exported in the
// transitional prelude scope (such as option.Option/Some/None or collections.Seq
// until NO-PRELUDE removes prelude re-exports). It reads the declaration's
// package path and name, not its identity, so a type a snapshot decodes
// prints as the one the prelude scope holds.
func IsTransitionalPreludeType(o *TypeName) bool {
	if o == nil || o.Pkg == nil || !preludeOnce.done.Load() || preludeOnce.r.scope == nil {
		return false
	}
	p, ok := preludeOnce.r.scope.names[o.Name].(*TypeName)
	return ok && (p == o || p.Pkg != nil && p.Pkg.Path == o.Pkg.Path)
}

func (t *Named) String() string {
	if IsProviderMap(t) {
		return mapTypeString(t) // mapprovider.go
	}
	name := t.Obj.Name
	if t.Obj.Pkg != nil && t.Obj.Pkg.qualify && !IsTransitionalPreludeType(t.Obj) {
		name = t.Obj.Pkg.Name + "." + name
	}
	// A trailing row argument left empty is not written (machines.Machine[S,
	// E, O] has its F, R and W rows empty): the text is the source's.
	args := t.TArgs
	for len(args) > 0 {
		r, ok := args[len(args)-1].(*RowArg)
		if !ok || !r.Row.Empty() {
			break
		}
		args = args[:len(args)-1]
	}
	if len(args) > 0 {
		parts := make([]string, len(args))
		for i, a := range args {
			parts[i] = a.String()
		}
		name += "[" + strings.Join(parts, ", ") + "]"
	}
	return name
}
func (t *Struct) String() string {
	parts := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		parts[i] = f.Name + " " + f.Type.String()
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}
func (t *Interface) String() string {
	if t.Set != SetAll || len(t.Methods) == 0 && t.Terms == nil {
		return t.Set.String()
	}
	var parts []string
	if t.Terms != nil {
		parts = append(parts, termsText(t.Terms))
	}
	for _, m := range t.Methods {
		parts = append(parts, m.Name+strings.TrimPrefix(m.Sig.String(), "func"))
	}
	return "{ " + strings.Join(parts, ", ") + " }"
}
func (t *Union) String() string {
	if t.Row != nil {
		// A row value is its row's set: it prints sorted, as every row
		// does (Row.list), never in the order the check first met its
		// elements (CK-ROWVALUE-PRINT).
		return t.Row.String()
	}
	parts := make([]string, len(t.Variants))
	for i, v := range t.Variants {
		parts[i] = v.String()
	}
	return strings.Join(parts, " | ")
}
func (t *MachineType) String() string {
	return "machine[" + t.State.String() + ", " + t.Signal.String() + "]"
}
func (t *Slice) String() string { return "[]" + t.Elem.String() }
func (t *Array) String() string {
	return "[" + strconv.FormatInt(t.Len, 10) + "]" + t.Elem.String()
}
func (t *Map) String() string { return "Map[" + t.Key.String() + ", " + t.Elem.String() + "]" }

// A borrow prints as Ergo writes it, the mode word mut before the type
// (MODES-2, q169), so a message and a generated source say mut T.
func (t *Pointer) String() string { return "mut " + t.Elem.String() }
func (t *Signature) String() string {
	var b strings.Builder
	b.WriteString("func(")
	for i, p := range t.Params {
		if i > 0 {
			b.WriteString(", ")
		}
		if s, ok := p.Type.(*Signature); ok && !s.NonEscaping {
			b.WriteString("own ")
		}
		if s, ok := p.Type.(*Signature); ok && s.Entry {
			b.WriteString("entry ")
		}
		// A taken parameter is written own (resources R19): the clause is
		// part of the type's identity (Gap 39), so its text is too.
		if _, fn := p.Type.(*Signature); !fn && slices.Contains(t.Takes, i) {
			b.WriteString("own ")
		}
		b.WriteString(p.Type.String())
	}
	b.WriteString(")")
	results := make([]string, 0, len(t.Results))
	for _, r := range t.Results {
		results = append(results, r.String())
	}
	switch {
	case len(results) == 1:
		b.WriteString(" " + results[0])
	case len(results) > 1:
		b.WriteString(" (" + strings.Join(results, ", ") + ")")
	}
	// The error row is spelled as the decided signature writes it. A
	// signature is printed by what its identity compares (identical): a
	// written fails whose row is empty, a row parameter left out or bound
	// to {}, prints as no failure, as the type it is. Fallible stays the
	// lowering's fact that the Go function has an error result.
	if errs := t.Errors.String(); errs != "" {
		b.WriteString(" fails " + errs)
	}
	if uses := t.Uses.String(); uses != "" {
		b.WriteString(" " + requirementKeyword + " " + uses)
	}
	if t.Defects {
		b.WriteString(" defects")
	}
	return b.String()
}
func (t *TypeParam) String() string { return t.Name }
func (t *SelfType) String() string  { return selfTypeText("Self", t.Args) }
func (t *Reapplied) String() string { return selfTypeText(t.Param.Name, t.Args) }

func selfTypeText(name string, args []Type) string {
	if len(args) == 0 {
		return name
	}
	text := make([]string, len(args))
	for i, a := range args {
		text[i] = a.String()
	}
	return name + "[" + strings.Join(text, ", ") + "]"
}
func (v *RowVar) String() string {
	if sol := v.Solution(); sol != nil {
		return sol.String()
	}
	return "the inferred row of " + v.root().Fn.Name
}
func (t *RowArg) String() string { return t.Row.String() }
func (t *Wired) String() string  { return "wired[" + t.T.Name + "]" }
func (t *Tuple) String() string {
	parts := make([]string, len(t.Types))
	for i, x := range t.Types {
		parts[i] = x.String()
	}
	return "(" + strings.Join(parts, ", ") + ")"
}
func (*noValue) String() string { return "no value" }

// ---------------------------------------------------------------- rows

// Row is a closed set of error types or capabilities, plus row parameters in
// a generic signature (rows.md: a row is a set; order and repetition carry no
// meaning). Elements are kept sorted by their interned ids (intern.go), so
// set operations merge in linear time and dedup by id. Every operation that
// may intern takes the check's table; a row built by another check is
// re-interned in this one, never written to. Printing sorts the elements by
// typeString (String, list), so output does not follow id order.
const rowSmallMax = 8

type rowNode struct {
	id          int32
	t           Type
	pri         uint32
	size        uint32
	left, right *rowNode
}

func rowPri(id int32) uint32 {
	x := uint32(id) + 0x9e3779b9
	x = (x ^ (x >> 16)) * 0x85ebca6b
	x = (x ^ (x >> 13)) * 0xc2b2ae35
	return x ^ (x >> 16)
}

func rowNodeSize(n *rowNode) uint32 {
	if n == nil {
		return 0
	}
	return n.size
}

func rowNodeHas(n *rowNode, id int32) bool {
	for n != nil {
		if id < n.id {
			n = n.left
		} else if id > n.id {
			n = n.right
		} else {
			return true
		}
	}
	return false
}

func rowNodeInsert(n *rowNode, id int32, t Type, pri uint32, depth *int) (*rowNode, bool) {
	if n == nil {
		return &rowNode{id: id, t: t, pri: pri, size: 1}, true
	}
	*depth++
	if id < n.id {
		left, added := rowNodeInsert(n.left, id, t, pri, depth)
		if !added {
			return n, false
		}
		cur := &rowNode{id: n.id, t: n.t, pri: n.pri, size: n.size + 1, left: left, right: n.right}
		if cur.left.pri > cur.pri {
			l := cur.left
			rotatedRight := &rowNode{id: cur.id, t: cur.t, pri: cur.pri, size: 1 + rowNodeSize(l.right) + rowNodeSize(cur.right), left: l.right, right: cur.right}
			return &rowNode{id: l.id, t: l.t, pri: l.pri, size: cur.size, left: l.left, right: rotatedRight}, true
		}
		return cur, true
	}
	if id > n.id {
		right, added := rowNodeInsert(n.right, id, t, pri, depth)
		if !added {
			return n, false
		}
		cur := &rowNode{id: n.id, t: n.t, pri: n.pri, size: n.size + 1, left: n.left, right: right}
		if cur.right.pri > cur.pri {
			r := cur.right
			rotatedLeft := &rowNode{id: cur.id, t: cur.t, pri: cur.pri, size: 1 + rowNodeSize(cur.left) + rowNodeSize(r.left), left: cur.left, right: r.left}
			return &rowNode{id: r.id, t: r.t, pri: r.pri, size: cur.size, left: rotatedLeft, right: r.right}, true
		}
		return cur, true
	}
	return n, false
}

func rowNodeCollect(n *rowNode, elems *[]Type, ids *[]int32) {
	if n == nil {
		return
	}
	rowNodeCollect(n.left, elems, ids)
	*elems = append(*elems, n.t)
	if ids != nil {
		*ids = append(*ids, n.id)
	}
	rowNodeCollect(n.right, elems, ids)
}

func buildRowTree(elems []Type, ids []int32) *rowNode {
	if len(ids) == 0 {
		return nil
	}
	stack := make([]*rowNode, 0, len(ids))
	for i, id := range ids {
		cur := &rowNode{id: id, t: elems[i], pri: rowPri(id), size: 1}
		var last *rowNode
		for len(stack) > 0 && stack[len(stack)-1].pri < cur.pri {
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			top.right = last
			top.size = 1 + rowNodeSize(top.left) + rowNodeSize(top.right)
			last = top
		}
		cur.left = last
		if len(stack) > 0 {
			stack[len(stack)-1].right = cur
		}
		stack = append(stack, cur)
	}
	var root *rowNode
	for i := len(stack) - 1; i >= 0; i-- {
		n := stack[i]
		n.right = root
		n.size = 1 + rowNodeSize(n.left) + rowNodeSize(n.right)
		root = n
	}
	return root
}

type rowTreeEntry struct {
	root     *rowNode
	rowID    int32
	elems    []Type
	ids      []int32
	flatOnce sync.Once
}

func (e *rowTreeEntry) flat() ([]Type, []int32) {
	e.flatOnce.Do(func() {
		if e.elems != nil {
			return
		}
		elems := make([]Type, 0, e.root.size)
		ids := make([]int32, 0, e.root.size)
		rowNodeCollect(e.root, &elems, &ids)
		e.elems, e.ids = elems, ids
	})
	return e.elems, e.ids
}

type Row struct {
	elems []Type
	ids   []int32
	tab   *typeTable // the table of ids; nil for an empty row
	rid   int32      // >0: interned row id; <0: -(treeIndex+1) in tab.trees
	// vars: an element is a row variable (class F). infer: an element's id
	// was built while a variable in it was unbound, so it holds only until
	// that variable's component is final (intern.go local).
	vars, infer bool
	gen         int32 // the table's inference generation when the ids were built
}

func newRow() *Row { return &Row{} }

func (r *Row) tree() *rowNode {
	if r == nil || r.rid >= 0 || r.tab == nil {
		return nil
	}
	return r.tab.trees[int(-r.rid-1)].root
}

// Empty reports whether the row has no element.
func (r *Row) Empty() bool { return r == nil || (len(r.elems) == 0 && r.rid >= 0) }

func (r *Row) len() int {
	if r == nil {
		return 0
	}
	if tree := r.tree(); tree != nil {
		return int(tree.size)
	}
	return len(r.elems)
}

func (r *Row) flat() ([]Type, []int32) {
	if r == nil {
		return nil, nil
	}
	if r.rid < 0 && r.tab != nil {
		return r.tab.trees[int(-r.rid-1)].flat()
	}
	return r.elems, r.ids
}

func (r *Row) flattened() *Row {
	if r == nil || r.rid >= 0 || r.tab == nil {
		return r
	}
	e := r.tab.trees[int(-r.rid-1)]
	elems, ids := e.flat()
	return &Row{elems: elems, ids: ids, tab: r.tab, rid: e.rowID, vars: r.vars, infer: r.infer, gen: r.gen}
}

// Elems returns the row's elements in the check's identity order, which
// depends on the source alone. Print them with String.
func (r *Row) Elems() []Type {
	if r == nil {
		return nil
	}
	if r.rid < 0 && r.tab != nil {
		elems, _ := r.tab.trees[int(-r.rid-1)].flat()
		return elems
	}
	return r.elems
}

func (r *Row) find(id int32) (int, bool) {
	if r == nil {
		return 0, false
	}
	_, ids := r.flat()
	i := sort.Search(len(ids), func(i int) bool { return ids[i] >= id })
	return i, i < len(ids) && ids[i] == id
}

func (r *Row) hasID(id int32) bool {
	if r == nil {
		return false
	}
	if tree := r.tree(); tree != nil {
		return rowNodeHas(tree, id)
	}
	_, ok := r.find(id)
	return ok
}

// has reports whether t is an element.
func (r *Row) has(tab *typeTable, t Type) bool {
	if tab.out {
		return true
	}
	r = tab.set(r)
	tab.charge(1)
	if tab.out {
		return true
	}
	return r.hasID(tab.id(t))
}

func (r *Row) with(tab *typeTable, t Type) *Row {
	if tab.out {
		return tab.unknownRow()
	}
	if ra, ok := t.(*RowArg); ok {
		return r.union(tab, ra.Row)
	}
	if n, ok := t.(*Named); ok && tab.rowOf != nil {
		// A named row in a row is its members (namedrow.go): a row is a
		// set of error types, and the name stands for its set.
		if nr := tab.rowOf(n); nr != nil {
			return r.union(tab, nr)
		}
	}
	r = tab.local(r)
	if tab.out {
		return tab.unknownRow()
	}
	id, inf := tab.intern(t)
	if tab.out {
		return tab.unknownRow()
	}
	if r != nil && r.rid >= 0 && len(r.ids) < rowSmallMax {
		i, ok := r.find(id)
		if ok {
			return r
		}
		tab.charge(1 + len(r.ids))
		if tab.out {
			return tab.unknownRow()
		}
		_, isVar := t.(*RowVar)
		out := &Row{tab: tab, gen: tab.gen, vars: isVar, infer: inf}
		out.vars, out.infer = out.vars || r.vars, out.infer || r.infer
		out.elems = append(append(append(make([]Type, 0, len(r.elems)+1), r.elems[:i]...), t), r.elems[i:]...)
		out.ids = append(append(append(make([]int32, 0, len(r.ids)+1), r.ids[:i]...), id), r.ids[i:]...)
		return out
	}
	if r == nil {
		tab.charge(1)
		if tab.out {
			return tab.unknownRow()
		}
		_, isVar := t.(*RowVar)
		return &Row{tab: tab, gen: tab.gen, vars: isVar, infer: inf, elems: []Type{t}, ids: []int32{id}}
	}
	tree := r.tree()
	if tree == nil {
		tree = buildRowTree(r.elems, r.ids)
	}
	depth := 1
	next, added := rowNodeInsert(tree, id, t, rowPri(id), &depth)
	if !added {
		tab.charge(depth)
		if tab.out {
			return tab.unknownRow()
		}
		return r
	}
	tab.charge(depth)
	if tab.out {
		return tab.unknownRow()
	}
	_, isVar := t.(*RowVar)
	return tab.newTreeRow(next, isVar || r.vars, inf || r.infer)
}

func (r *Row) union(tab *typeTable, o *Row) *Row {
	if tab.out {
		return tab.unknownRow()
	}
	if o.Empty() {
		if r == nil {
			return &Row{}
		}
		return r
	}
	if r.Empty() {
		return o
	}
	r, o = tab.local(r), tab.local(o)
	if tab.out {
		return tab.unknownRow()
	}
	nr, no := r.len(), o.len()
	if nr < no {
		r, o = o, r
		nr, no = no, nr
	}
	if nr >= rowSmallMax && no*max(1, bits.Len(uint(nr))) < nr {
		tree := r.tree()
		if tree == nil {
			tree = buildRowTree(r.elems, r.ids)
			tab.charge(nr)
			if tab.out {
				return tab.unknownRow()
			}
		}
		oe, oi := o.flat()
		steps := 0
		changed := false
		for i, id := range oi {
			depth := 1
			next, added := rowNodeInsert(tree, id, oe[i], rowPri(id), &depth)
			steps += depth
			if added {
				tree = next
				changed = true
			}
		}
		tab.charge(steps)
		if tab.out {
			return tab.unknownRow()
		}
		if !changed && r.rid < 0 {
			return r
		}
		return tab.newTreeRow(tree, r.vars || o.vars, r.infer || o.infer)
	}
	re, ri := r.flat()
	oe, oi := o.flat()
	tab.charge(len(ri) + len(oi))
	if tab.out {
		return tab.unknownRow()
	}
	out := &Row{tab: tab, gen: tab.gen, vars: r.vars || o.vars, infer: r.infer || o.infer, elems: make([]Type, 0, len(re)+len(oe)), ids: make([]int32, 0, len(ri)+len(oi))}
	i, j := 0, 0
	for i < len(ri) || j < len(oi) {
		switch {
		case j >= len(oi) || i < len(ri) && ri[i] < oi[j]:
			out.elems, out.ids = append(out.elems, re[i]), append(out.ids, ri[i])
			i++
		case i >= len(ri) || oi[j] < ri[i]:
			out.elems, out.ids = append(out.elems, oe[j]), append(out.ids, oi[j])
			j++
		default:
			out.elems, out.ids = append(out.elems, re[i]), append(out.ids, ri[i])
			i++
			j++
		}
	}
	return out
}

// minus returns the elements of r that are not in o.
func (r *Row) minus(tab *typeTable, o *Row) *Row {
	out := &Row{}
	if tab.out || r.Empty() {
		return out
	}
	r, o = tab.set(r), tab.set(o)
	if tab.out {
		return out
	}
	nr, no := r.len(), o.len()
	if nr == 0 {
		return out
	}
	if no == 0 {
		return r.flattened()
	}
	if nr*max(1, bits.Len(uint(no))) < no {
		re, ri := r.flat()
		tab.charge(nr * max(1, bits.Len(uint(no))))
		if tab.out {
			return out
		}
		if nr == 1 {
			if o.hasID(ri[0]) {
				return out
			}
			out.tab, out.gen, out.vars, out.infer = tab, tab.gen, r.vars, r.infer
			out.elems, out.ids = re, ri
			return out
		}
		for i, id := range ri {
			if o.hasID(id) {
				continue
			}
			out.tab, out.gen, out.vars, out.infer = tab, tab.gen, r.vars, r.infer
			out.elems, out.ids = append(out.elems, re[i]), append(out.ids, id)
		}
		return out
	}
	r, o = r.flattened(), o.flattened()
	tab.charge(len(r.elems) + len(o.elems))
	if tab.out {
		return out
	}
	j := 0
	for i, id := range r.ids {
		for o != nil && j < len(o.ids) && o.ids[j] < id {
			j++
		}
		if o != nil && j < len(o.ids) && o.ids[j] == id {
			continue
		}
		out.tab, out.gen, out.vars, out.infer = tab, tab.gen, r.vars, r.infer
		out.elems, out.ids = append(out.elems, r.elems[i]), append(out.ids, id)
	}
	return out
}

// without returns the elements of r whose ids are not in drop: minus
// against a hash set of ids, linear in r (a catch's arms, handlers.go).
func (r *Row) without(tab *typeTable, drop map[int32]bool) *Row {
	out := &Row{}
	if tab.out || r.Empty() {
		return out
	}
	r = tab.set(r)
	if tab.out {
		return out
	}
	re, ri := r.flat()
	tab.charge(len(ri))
	if tab.out {
		return out
	}
	for i, id := range ri {
		if drop[id] {
			continue
		}
		out.tab, out.gen, out.vars, out.infer = tab, tab.gen, r.vars, r.infer
		out.elems, out.ids = append(out.elems, re[i]), append(out.ids, id)
	}
	return out
}

// subsetOf reports whether every element of r is in o.
func (r *Row) subsetOf(tab *typeTable, o *Row) bool {
	return r.minus(tab, o).Empty()
}

// unknown reports whether the row holds invalid, through its variables'
// solutions: the row reached a refused class G member, whose written
// signature stays but whose row is no evidence, so the row may hold more
// than it lists (rows.md, Inference 6). A check of absence, which holds only
// if the row lacks something (try or catch on an expression that cannot
// fail, a type not in the caught row, an unreachable rest arm, a bare
// generic arm with no instance, a return of no value), is silent on an
// unknown row, as a type check is on an invalid type (D3). A check of
// presence (an unhandled failure, Catch 4, S101, a row wider than a
// function type's or an interface method's) reads the known part, so an
// error that holds whatever the row turns out to be is still reported.
// invalid is an element like any other, so bindings, joins, instantiation,
// inference and row parameters carry it with no side table (go/types
// Typ[Invalid], rustc ty::Error, TypeScript errorType).
func (r *Row) unknown(tab *typeTable) bool {
	return !r.Empty() && r.has(tab, invalid)
}

// known returns the row without invalid: the elements that are evidence.
func (r *Row) known(tab *typeTable) *Row {
	if !r.unknown(tab) {
		return r
	}
	return r.without(tab, map[int32]bool{tab.id(invalid): true})
}

func (r *Row) equal(tab *typeTable, o *Row) bool {
	r, o = tab.set(r), tab.set(o)
	return len(r.Elems()) == len(o.Elems()) && r.subsetOf(tab, o)
}

// list prints the elements in typeString order (ties, which only distinct
// declarations of one name can make, keep the identity order). A row
// variable prints as its solution so far; invalid prints as nothing.
func (r *Row) list(sep string) string {
	elems := r.Elems()
	if r != nil && r.vars {
		var flat []Type
		for _, e := range elems {
			if v, ok := e.(*RowVar); ok && v.Solution() != nil {
				flat = append(flat, v.Solution().Elems()...)
				continue
			} else if ok && v.root().final {
				continue
			}
			flat = append(flat, e)
		}
		elems = flat
	}
	keys := make([]string, len(elems))
	for i, e := range elems {
		keys[i] = typeString(e)
	}
	order := make([]int, len(elems))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return keys[order[a]] < keys[order[b]] })
	parts := make([]string, 0, len(elems))
	for i, k := range order {
		// A solved variable may repeat an element the row lists.
		if i > 0 && elems[k] == elems[order[i-1]] {
			continue
		}
		// An unknown row's invalid is never printed (Row.unknown).
		if elems[k] == Type(invalid) {
			continue
		}
		parts = append(parts, elems[k].String())
	}
	return strings.Join(parts, sep)
}

func (r *Row) String() string { return r.list(" | ") }

// typeString is a type's canonical text for printing order only: package
// paths qualify names, and it carries no identity (two distinct declarations
// of one name print alike). The checker compares, caches and indexes types
// by their interned ids (intern.go), never by this string; a test keeps its
// callers to printing.
func typeString(t Type) string {
	switch t := t.(type) {
	case *Named:
		orig := t.origin()
		key := orig.Obj.Name
		if orig.Obj.Pkg != nil {
			key = orig.Obj.Pkg.Path + "." + key
		}
		if len(t.TArgs) > 0 {
			parts := make([]string, len(t.TArgs))
			for i, a := range t.TArgs {
				parts[i] = typeString(a)
			}
			key += "[" + strings.Join(parts, ",") + "]"
		}
		return key
	case *TypeParam:
		return "$" + t.Name
	case *RowArg:
		return "{" + t.Row.list("|") + "}"
	case *Wired:
		if t.Uses {
			return "wiredneeds[$" + t.T.Name + "]"
		}
		return "wired[$" + t.T.Name + "]"
	case *Slice:
		return "[]" + typeString(t.Elem)
	case *Array:
		return "[" + strconv.FormatInt(t.Len, 10) + "]" + typeString(t.Elem)
	case *Map:
		return "Map[" + typeString(t.Key) + "," + typeString(t.Elem) + "]"
	case *Pointer:
		return "*" + typeString(t.Elem)
	case *Signature:
		var b strings.Builder
		b.WriteString("func(")
		for _, p := range t.Params {
			b.WriteString(typeString(p.Type) + ",")
		}
		b.WriteString(")(")
		for _, r := range t.Results {
			b.WriteString(typeString(r) + ",")
		}
		b.WriteString(")e{" + t.Errors.list("|") + "}u{" + t.Uses.list("|") + "}")
		return b.String()
	case *Tuple:
		parts := make([]string, len(t.Types))
		for i, x := range t.Types {
			parts[i] = typeString(x)
		}
		return "(" + strings.Join(parts, ",") + ")"
	}
	return t.String()
}

// ---------------------------------------------------------------- helpers

// under returns the underlying type of t: a Named type's declaration body
// (substituted for an instance), and t itself otherwise.
func under(t Type) Type {
	if n, ok := t.(*Named); ok {
		return n.underlying()
	}
	return t
}

func (c *checker) under(t Type) Type {
	if n, ok := t.(*Named); ok {
		return n.underlyingFor(c)
	}
	return t
}

func (c *checker) asInterface(t Type) *Interface {
	i, _ := c.under(t).(*Interface)
	return i
}

func (c *checker) asStruct(t Type) *Struct {
	s, _ := c.under(t).(*Struct)
	return s
}

func (n *Named) underlying() Type {
	return n.underlyingFor(nil)
}

func (n *Named) underlyingFor(active *checker) Type {
	if n.underReady.Load() {
		return n.under
	}
	if n.Orig == nil && (n.Obj == nil || !n.Obj.Pkg.Host()) {
		if n.under == nil {
			return invalid
		}
		return n.under
	}
	if n.Orig == nil && n.Obj != nil && n.Obj.Pkg.Host() {
		h := n.Obj.Pkg.host
		if h != nil && h.loadingTypes.Load() {
			if n.state == 0 {
				h.c.resolveNamedLocked(n)
			}
			if n.under != nil {
				return n.under
			}
			return invalid
		}
		// Host types are resolved at load time before any external reader sees the package.
		if n.under != nil {
			n.underReady.Store(true)
			return n.under
		}
		return invalid
	}
	if n.Orig != nil {
		ctx := n.ctx
		if ctx == nil {
			return invalid
		}
		if active != ctx {
			ctx.lazyMu.Lock()
			defer ctx.lazyMu.Unlock()
		}
		if n.underReady.Load() {
			return n.under
		}
		if n.under == nil {
			n.under = n.Orig.instanceUnder(n)
		}
		if n.under != nil {
			n.underReady.Store(true)
		}
		return n.under
	}
	return invalid
}

func (n *Named) origin() *Named {
	if n.Orig != nil {
		return n.Orig
	}
	return n
}

func isBasic(t Type, kinds ...BasicKind) bool {
	b, ok := t.(*Basic)
	if !ok {
		return false
	}
	for _, k := range kinds {
		if b.Kind == k {
			return true
		}
	}
	return false
}

func isInteger(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && (b.Kind >= Int && b.Kind <= Uintptr)
}

func isUnsigned(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && b.Kind >= Uint && b.Kind <= Uintptr
}

func isFloat(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && (b.Kind == Float32 || b.Kind == Float64)
}

// isComplex reports a complex type. Complex values have arithmetic and ==,
// no ordering, and convert only to and from complex types (Go's rules; Q5
// admits every Go numeric type, N2). There is no imaginary literal and no
// complex, real or imag builtin, so no literal is complex.
func isComplex(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && (b.Kind == Complex64 || b.Kind == Complex128)
}

func isNumeric(t Type) bool { return isInteger(t) || isFloat(t) || isComplex(t) }

func isString(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && (b.Kind == String)
}

func isBoolean(t Type) bool {
	b, ok := under(t).(*Basic)
	return ok && (b.Kind == Bool)
}

func isDuration(t Type) bool { return isBasic(t, Duration) }

func isInvalid(t Type) bool { return t == nil || t == Type(invalid) }

// containsInvalid reports whether an invalid type occurs in t's structure:
// a mismatch involving it would cascade from a reported mistake (D3). A
// declared type counts when its own body is invalid or holds an invalid
// part (a refused defined type, `type N []Unknown`), which its declaration
// reported; the walk does not go on through the named types inside that
// body, so it ends on a recursive type.
func containsInvalid(t Type) bool { return invalidIn(t, true) }

// invalidIn is containsInvalid; body says whether a defined type's body is
// walked (true at the top, false inside that body, so a named type there
// counts only when its own body is invalid).
func invalidIn(t Type, body bool) bool {
	switch t := t.(type) {
	case nil:
		return true
	case *Named:
		o := t.origin()
		if o.state != 2 {
			return false
		}
		return isInvalid(o.under) || body && o.def != nil && invalidIn(o.under, false)
	case *Basic:
		return t == invalid
	case *Pointer:
		return invalidIn(t.Elem, body)
	case *Slice:
		return invalidIn(t.Elem, body)
	case *Array:
		return invalidIn(t.Elem, body)
	case *Map:
		return invalidIn(t.Key, body) || invalidIn(t.Elem, body)
	case *Tuple:
		for _, e := range t.Types {
			if invalidIn(e, body) {
				return true
			}
		}
	case *Signature:
		for _, p := range t.Params {
			if invalidIn(p.Type, body) {
				return true
			}
		}
		for _, r := range t.Results {
			if invalidIn(r, body) {
				return true
			}
		}
	}
	return false
}

func asStruct(t Type) *Struct {
	s, _ := under(t).(*Struct)
	return s
}

func asUnion(t Type) *Union {
	if u, ok := t.(*Union); ok {
		// The binding of a catch arm with several types (rows.md, Catch 7).
		return u
	}
	if _, ok := t.(*Named); !ok {
		return nil
	}
	u, _ := under(t).(*Union)
	return u
}

func asInterface(t Type) *Interface {
	i, _ := under(t).(*Interface)
	return i
}

// isCapability reports whether t is a capability: a named interface with
// method signatures (types.md, Capabilities 1), or the predeclared
// go.Foreign.
func isCapability(t Type) bool { return isCapabilityFor(nil, t) }

func (c *checker) isCapability(t Type) bool { return isCapabilityFor(c, t) }

func isCapabilityFor(c *checker, t Type) bool {
	n, ok := t.(*Named)
	if !ok {
		return false
	}
	if n.foreign {
		return true
	}
	if n.Obj != nil && n.Obj.Pkg.Host() {
		// A Go interface (io.Reader) is a host type: a value, not an
		// authority (docs/spec/interop.md).
		return false
	}
	if len(n.origin().TParams) > 0 {
		// A generic operation type is a capability once its type
		// arguments are written and concrete (types.md, Capabilities 7):
		// Store[Job], never Store or Store[T].
		steps := 0
		if n.Orig == nil {
			return false
		}
		for _, a := range n.TArgs {
			if hasParam(a, &steps) {
				return false
			}
		}
	}
	i, ok := n.underlyingFor(c).(*Interface)
	return ok && !i.ConstraintOnly && len(i.Methods) > 0
}

// isStructNamed reports whether t is a named struct type: a possible error
// type and union variant. A type still
// being declared (on a cycle through the declaration that asks) has no
// underlying type yet; its declaration decides, so the answer does not
// depend on the order of the declarations.
func isStructNamed(t Type) bool {
	n, ok := t.(*Named)
	if !ok {
		return false
	}
	if o := n.origin(); o.state == 1 && o.Obj != nil && o.Obj.Decl != nil {
		_, ok = o.Obj.Decl.Spec.(*syntax.StructType)
		return ok
	}
	_, ok = n.underlying().(*Struct)
	return ok
}

// field is s's first field named name and its index, or nil and -1. It
// reads Fields and writes nothing: a struct is shared by every check
// that imports its package (the std importer's packages are read by
// concurrent checks), so a lookup must not fill a cache (go/types
// scans a struct's fields the same way, lookup.go).
func (s *Struct) field(name string) (*Field, int) {
	for i, f := range s.Fields {
		if f.Name == name {
			return f, i
		}
	}
	return nil, -1
}

// Includes are the operation types the members `..I` include, at this
// instance's type arguments: the owners of the operations it does not
// declare itself.
func (i *Interface) Includes() []*Named { return i.includes }

// method is i's first method named name, or nil. Like Struct.field it
// reads Methods and writes nothing: an interface is shared by
// concurrent checks.
func (i *Interface) method(name string) *Method {
	for _, m := range i.Methods {
		if m.Name == name {
			return m
		}
	}
	return nil
}
