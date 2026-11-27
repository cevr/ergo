package check

import (
	"fmt"
	"go/constant"
	"maps"
	"slices"
	"sort"
	"strings"

	"ergo.local/prototype/internal/sketch/derive"
	"ergo.local/prototype/internal/sketch/syntax"
	v1 "ergo.local/prototype/runtime/v1"
)

// The Info contract (check-v1 spec, "Interface to lower-v1"). The lowering
// reads only Check's result and the syntax tree: it never re-derives a
// type, a row or a resolution, and a package with any diagnostic is not
// lowered. In a package with no diagnostic:
//
//  1. Complete: every expression in a body or a package let has a Types
//     entry, every identifier a Defs or Uses entry, every call a Calls
//     entry, every pattern a Patterns entry, every match and catch a
//     Matches entry, every for-in a Loops entry and every with a Withs
//     entry per operand (With.Next), whose Entries hold its context's
//     providers of what its block needs, with their conversions; the context
//     itself holds the rest (Context.Provider, Context.Overrides,
//     Context.Entries, for a named, local or inline context alike;
//     TestInfoComplete). A package name before a dot and a built-in callee
//     are no values and have no Types entry. A local context's let name has
//     its *Context as its Defs entry, and its uses theirs as Uses entries;
//     its literal has no Types entry, as a with's inline literal has none.
//  2. Final: no type in Info is invalid or holds a row variable; a type
//     parameter appears only inside its own generic declaration. The one
//     exception is go/types': the name in an explicit instantiation
//     Fn[int] keeps its generic type (round-4 M3).
//  3. Proved: a Match is total, so the lowering adds no default arm except
//     a catch's defect re-panic (rows.md, Catch 6).
//  4. Deterministic: every slice in Package and in Info's values is in
//     source order or by name, never in map order.
//
// Each stage of check-v1 populates the entries of the forms it checks;
// stage A populates every form the merge-round checker types.
//
// Tree names: the tree keeps parse-v1's desugared nodes (spec D-A8, Q8).
// A syntax.VarDecl is a `let`; a SwitchStmt is a `match` on literal
// patterns; a TypeSwitchStmt is any other `match`; a CallExpr whose Fun is
// the identifier `with` is a `with` block; a ContextDecl is a package-level
// context `let`; a RangeStmt is a `for … in`; a ForStmt is a `for` on a
// condition.
//
// Stage B forms (all additive):
//   - A bare record with no fields in value position, `return Pending` or
//     the receiver of `Runner.Each(f)`, is an Ident (or a pkg.T selector)
//     whose Uses entry is the record's *TypeName and whose Types entry is
//     the record type: the lowering writes Pending{}.
//   - An inline variant `Declined{ Reason string }` is a *TypeName in
//     Package.Types, after its union, whose Decl is a TypeDecl the checker
//     builds: its Name is the VariantSpec's (with a Defs entry), its Spec a
//     StructType over the VariantSpec's fields, and its TypeParams the
//     union's parameters the fields mention, as new identifiers that are
//     not in the tree (no Defs entry).
//   - A defined type `type N T` is a *Named whose Underlying is T's and
//     whose Defined is T; a record or union has a nil Defined.
//   - Every pattern node of a match, catch, let or for has a Patterns entry
//     (a ParenExpr shares its inner node's), and a binding's Var is its
//     Defs entry. A package-level `let P = e` defines each name of P as a
//     package *Var.
//     The frozen tree stores a local let's single bare name in VarSpec.Names
//     even when it tests a known type or constant (VarSpec.Pattern is nil).
//     In that case Info.Patterns holds its pattern, Uses names the referred
//     object, and Defs has no binder. Lowering reads that pattern first.
//   - A tuple value `(a, b)` and a tuple type have the *Tuple type; a
//     function's one result may be a tuple, and `let q, r = f()`
//     destructures it.

// Package is a checked package. Std reports its std identity.
type Package struct {
	Path  string
	Name  string
	Scope *Scope
	// Derive is the package's derive record (derive.go): its plan
	// functions, for importers, and the matchers its bundles lower.
	Derive *derive.Package
	// cellConvs is, by cell type of this package, a cell conversion into
	// it that the package makes (CellProvider).
	cellConvs map[*Named]Conversion
	// Contexts is the context namespace: contexts are named only by with and by
	// context embedding, so they do not collide with types (fixture with-name).
	Contexts map[string]*Context
	// Funcs is every function, extern included, in source order;
	// same-named functions (196m rule 3) keep separate *Func.
	Funcs []*Func
	// Types is every declared type in source order: records, operation
	// types, unions and defined types.
	Types []*TypeName
	// functionClaims indexes checked structural receivers by the identity
	// of the contract whose package owns the claims.
	functionClaims map[*Named][]*functionClaim
	// Tests is every test block with its parameters (stage E, 196l).
	Tests []*Test
	// Laws is every law of the package in source order, top-level and
	// member, a duplicate name included (stage E3b, 196l; law-top). The
	// run build never runs one; the test build runs them through LawRuns.
	Laws []*Law
	// LawExportedHelpers are the exported functions that would be law
	// helpers (lawplace.go, rule 2) if they were not exported: every user
	// in the package is a law, a test or a helper, declared in a file of
	// laws (one with nothing else). ergo fix unexports the ones no other
	// package names. In source order.
	LawExportedHelpers []*syntax.FuncDecl
	// LawHelpers are the declarations ergo fix moves beside their first
	// user (lawplace.go), in source order.
	LawHelpers []LawHelper
	// LawRuns are the laws the package's test build runs or reports
	// (laws.go, rule 7): its own laws and the laws of its imports that it
	// is the least package to see bound to a provider.
	LawRuns []LawRun
	// Info is the checker's result for the lowering.
	Info *Info
	// ErrorTypes are, by the owner of the body whose error row names them,
	// the struct types this package names in an error row (types.md, Error
	// types 1; owners.go); returning a value of one is a failure in a body
	// that sees the owner. IsErrorType reads them.
	ErrorTypes map[FactOwner]map[*Named]bool
	// Clauses are the inferred rows of the package's functions as the
	// clauses that write them, under Options.Infer (clausefix.go).
	Clauses []ClauseFix

	qualify bool // print its types with the package name
	// std marks the prelude and each package the std importer serves (C30,
	// check-v1 stage E4). Only prelude and stdImporter.Import set it, before
	// the package is checked; Std reads it.
	std bool
	// module is the module the package belongs to, as its loader names it
	// ("" when it has none), and trusted reports that the root module
	// vouches for the Go it binds (ergo.mod `trust`; docs/spec/interop.md,
	// Trusted Go): its externs may bind the Ergo runtime under the body
	// contract. The loader sets both through GoTrust before the check; the
	// toolchain vouches for the packages it ships.
	module  string
	trusted bool
	// unfed are the law bindings of this package that no case of its own
	// feeds, left to its module (lawmodule.go, ReportUnfed), and fed the
	// providers its named contexts run each law against. Only the
	// package's own check writes them; a snapshot carries neither.
	unfed []unfedBinding
	fed   []fedBinding
	// unprovided are its member laws, each with the error its module
	// reports when no package of the module runs the law (ReportUnfed).
	unprovided []unfedBinding
	// goBodies are the bodies its externs bind in its module's own Go
	// packages, by extern target (moduleDoor; docs/spec/interop.md,
	// Trusted Go 3). Only the package's own check writes it.
	goBodies map[string]v1.Body
	// goSource are the effect-free bodies of goBodies standing alone
	// (v1.Bodies.Source; LAWFFI LF2m), for the licence run's driver.
	goSource map[string]GoBodySource
	// withSpent is the with meter's work when the package's own check
	// finished, plus one; 0 is a package this process did not check (a
	// decoded one). WithWork reads it.
	withSpent int
	// host is the binding a Go package is read from (gobinding.go); nil
	// for an Ergo package.
	host *hostPkg
	// owners holds the owner of every node of a body the program does not
	// own (owners.go); OwnerOf reads it.
	owners map[syntax.Node]FactOwner
	files  []*fileInfo
	// builtinFuncs are the prelude's functions on unnamed built-in receiver
	// types by receiver kind and name (D-D6, D-D8), which x.f(…) reaches;
	// nil in every other package.
	builtinFuncs map[builtinKey]*Func
	// testBuilds are, in a test package (fstest), the builders it declares
	// for each operation type of the package it tests (builders.go rule
	// 2). Only the package's own check writes it.
	testBuilds map[*TypeName][]*Builder
	// testOf is the package this one tests, the role its loader gives it
	// (CheckTest, builders.go rule 2); nil for a package that is no test
	// package. Set before the package is checked.
	testOf *Package
	// lawSelf is the package-owned instance cache for standalone law readings.
	lawSelf *checker
	// pendingAliases holds `// ergo:alias <target>` type re-exports declared in
	// bootstrap std packages before prelude exists; prelude() resolves and clears them.
	pendingAliases map[string]string
}

// Std reports a std package: the prelude or a package of the embedded
// standard library, which only the std importer checks (C30, added in
// check-v1 stage E4). A program package never has it, whatever its path,
// so the lowering keys std's namespaces on it, not on a path string.
func (p *Package) Std() bool { return p != nil && p.std }

// Trusted reports whether the root module vouches for the Go that p binds
// (GoTrust): its externs may bind the Ergo runtime under the body contract.
func (p *Package) Trusted() bool { return p != nil && p.trusted }

// Prelude reports the prelude, the std package whose exported names every
// package sees without an import.
func (p *Package) Prelude() bool { return p != nil && p == prelude().pkg }

// Host reports whether p is a Go package read from its binding (import go;
// docs/spec/interop.md).
func (p *Package) Host() bool { return p != nil && p.host != nil }

// Files is the package's source files in the order the checker met them.
// A std package's files carry their embedded file name (syntax.File.Name),
// so a reader can name the file that holds any node of the package: the
// lowering locates a std body's nodes through them (lower/sources.go).
func (p *Package) Files() []*syntax.File {
	out := make([]*syntax.File, len(p.files))
	for i, f := range p.files {
		out[i] = f.syntax
	}
	return out
}

// Info records the checker's results for the lowering.
type Info struct {
	// Carries is the sorted Go import paths that the package of main
	// carries into the binary for their initialization: an import go of a
	// package whose binding declares nothing (time/tzdata; interop.md,
	// Checking 6). The lowering imports each as `_ "path"`.
	Carries []string
	// Types is every expression's final type; a literal carries its one
	// type (196u). A signed literal is one literal: `-128` where int8 is
	// expected has Types and Values entries (int8, -128) on the signed
	// expression, and the literal 128 under the sign, with any parentheses
	// around it, has none, so the lowering emits int8(-128) and never
	// int8(128).
	Types map[syntax.Expr]Type
	// Values is every constant expression's exact value, already checked
	// against its type.
	Values map[syntax.Expr]constant.Value
	// Defs is every declaring identifier: declarations, parameters, type
	// parameters, let, pattern, as, case err and loop bindings.
	Defs map[*syntax.Ident]Object
	// Uses is every referring identifier.
	Uses map[*syntax.Ident]Object
	// Calls is every call.
	Calls map[*syntax.CallExpr]*Call
	// WirePairs are the by-name wire forms (types.md, Codecs 1) that this
	// package's encode and decode calls reach, by type (L11).
	WirePairs map[*TypeName]*WirePair
	// Closes is a resolved R1 Close identity at a declaration, a function
	// reference, an operation selector or a call. An entry proves a method
	// with no operands or results and an empty failure row (R2). A field
	// called Close and an unrelated function or method have no entry.
	// Added by runtime semantics stage 3a; general resource ownership remains resource ownership's.
	Closes map[syntax.Node]*Close
	// Implicit is every implicit conversion at an assignment site, keyed
	// by the assigned expression. The checker's one assignability relation
	// produces it with the clause that admitted the value (types.md,
	// Assignability); the lowering never derives a conversion again.
	Implicit map[syntax.Expr]Conversion
	// Spreads is, for every spread `T{..s, …}` whose base s has a record
	// type other than T, the fields of T it copies from s, in T's order
	// (types.md, Structs 3; owner q43). A field T names is not listed. An
	// update with a base of exactly T has no entry: it copies the base.
	Spreads map[*syntax.CompositeLit][]Spread
	// ImplicitElems is, for a value of several elements that a multi-name
	// let (`let a, b Store = pair()`) or a return of several results takes
	// apart, each element's implicit conversion in order, a zero
	// Conversion where an element makes none. A value is listed only when
	// one of its elements makes a conversion. Added in check-v1 stage D3a
	// (additive).
	ImplicitElems map[syntax.Expr][]Conversion
	// Patterns is every pattern of a match, catch, let and for.
	Patterns map[syntax.Expr]*Pattern
	// Matches is every match (SwitchStmt, TypeSwitchStmt) and catch
	// (CatchExpr).
	Matches map[syntax.Node]*Match
	// Tails is every block-final expression statement whose value is the
	// block's value, with that type; an absent statement is discarded.
	Tails map[syntax.Stmt]Type
	// Literals is every function literal and trailing block, with its
	// final rows (196a).
	Literals map[syntax.Node]*Signature
	// ValueCaptures is every escaping function literal or trailing block
	// that captures a let mut local of an enclosing frame, with those
	// locals in order of first capture. No write to such a local follows
	// the capture (types.md, Function values 3; owner q60), so the
	// lowering binds a copy of each when the literal is made.
	ValueCaptures map[syntax.Node][]*Var
	// LocalFrames is every function literal a let binds to a local that
	// only runs in place: a non-escaping frame (check/escaping.go,
	// localFrames).
	LocalFrames map[*syntax.FuncLit]bool
	// Relends is every &x whose x is a mut parameter: the borrow it holds
	// passed on, of x's type mut T, not a borrow of the parameter (types.md,
	// Borrows 1). Every lowering passes x itself.
	Relends map[*syntax.UnaryExpr]bool
	// Loops is every for-in.
	Loops map[*syntax.RangeStmt]*Loop
	// Withs is every with site.
	Withs map[*syntax.CallExpr]*With
	// ContextValues is every conversion of a context to a Context[R] value
	// (rows.md, Context values), keyed by the converted expression without
	// its parentheses. Its With fact builds the providers of R: Contexts,
	// Discharged (R, sorted), Entries and Acquired, and it has no Next.
	ContextValues map[syntax.Expr]*With
	// InitOrder is every package-level let with an initializer, in Go's
	// initialization order (go/types Info.InitOrder): a let comes after
	// every let its initializer refers to, directly or through functions,
	// and otherwise in declaration order. The lowering runs them in this
	// order inside the program's root task (stage C round 2 review m1).
	InitOrder []*Initializer
	// Footprints is every frame's footprint (rows.md, Footprints; runtime semantics
	// stage 1): each function with a body (*syntax.FuncDecl), function
	// literal (*syntax.FuncLit), trailing block of a call other than with
	// (*syntax.BlockStmt; a with block runs in its enclosing frame), named
	// context (*syntax.ContextDecl, the builder a with of it runs), package
	// let (*syntax.VarSpec), test (*syntax.TestDecl) and law
	// (*syntax.LawDecl, OwnerLaw's, so no build reads it; stage E3b). The
	// lowering places interruption points only in a frame whose footprint
	// is not Empty (runtime.md, I1) and never derives a footprint again.
	// Added for runtime semantics stage 1 (additive).
	Footprints map[syntax.Node]Footprint
	// Reads is, for each function of the package with a body, keyed by
	// its *syntax.FuncDecl, what the body reads of each parameter, one
	// ReadSet per parameter in order (reads.go). The lowering compares
	// only the read fields of a component's record argument (NS2b;
	// stdlib.md, UI 13). Added in NS2b (additive).
	Reads map[syntax.Node][]ReadSet
	// Instances is every instantiation of a generic function (D-E1; stage
	// B round 2 m6): a call of one, keyed by the *syntax.CallExpr, whether
	// its type arguments are written, inferred or bound by a dot call's
	// receiver; and an instantiation used as a value, Max[int], keyed by
	// the *syntax.IndexExpr. Added in check-v1 stage E1 (additive).
	Instances map[syntax.Expr]*Instance
	// MachineEntries is each machine declaration's entries as the checker
	// resolved them, keyed by the declaration (MACHINE-EXPR; runtime.md,
	// Machines and actors 1): an entry that is refused, or not written, is
	// nil.
	MachineEntries map[*TypeName]*MachineEntries
	// ReturnedValues is every expression a return or a function body's
	// tail gives back whose type is an error type, true when the
	// function's declared result makes it the success value and false
	// when it is a failure (K1, fs1; rows.md, Error rows 4). The checker
	// decides it by type identity; the lowering reads it and never
	// compares types again (batch-12 M1: two packages named errs).
	ReturnedValues map[syntax.Expr]bool
	// TryCovers is each right operand that a try in operand position
	// covers (q105; grammar.md, Expressions 1): the operand Y of a binary
	// expression whose left operand holds the try on its operator spine,
	// mapped to the leftmost such try. Every fallible value evaluated in
	// Y propagates, as under the try itself (cover.go).
	TryCovers map[syntax.Expr]*syntax.TryExpr
	// Releases is the release plan of the ownership pass (resource ownership L8 A2;
	// resources R5, R10, R21, R41, R43; ownership.go): what is still owned,
	// in release order (last acquired first), where control leaves a place.
	// Keys: a scope (*syntax.BlockStmt, *syntax.CaseClause,
	// *syntax.CatchArm) at its normal end; a statement, or the header
	// expression of an if, match or for, for the temporaries it owns; an
	// exit edge (*syntax.ReturnStmt, *syntax.BranchStmt) for everything it
	// leaves; the assigned *syntax.Ident of an assignment for the old value
	// (R41). A missing key releases nothing. Added in L8 A2 (additive).
	Releases map[syntax.Node][]Release
	// TryReleases is the release plan of a try's failure edge that leaves
	// the function: everything it leaves. It is a map of its own because a
	// try that starts a header is the header expression too (`match try
	// f() {`), and that key in Releases holds the header's temporaries,
	// which end on the normal path. The entry holds the paths of the try's
	// own operand; a failure of a right operand it covers (TryCovers) adds
	// none, since both release lowerings release a failure exit from what
	// the frame holds at run time (presence bits, the scope list).
	TryReleases map[*syntax.TryExpr][]Release
	// OwnedVars and OwnedTemps are the values the ownership pass gives an
	// owner (L8 B1): each owned local and taken parameter, and each
	// temporary a statement owns (R43), with the release the lowering
	// registers for it: the call of its type's checked Close, or the
	// generated release of its parts (Drop, L8 B2). The lowering registers
	// each in the step that receives the value (R8). Added in L8 B1
	// (additive).
	OwnedVars  map[*Var]*Drop
	OwnedTemps map[syntax.Expr]*Drop
	// PartHands marks each OwnedTemps operand that is a moved part of a
	// value still being built (a tuple or composite literal, a call's
	// arguments): its statement owns it while a later part may still leave
	// (a failed try, a defect, a stop), and it moves to that value when the
	// value is built. The lowering removes its entry there (R43). Added in
	// 16a fix r1 (additive).
	PartHands map[syntax.Expr]bool
	// ArmHeld marks a lent if, match, catch or with (an OwnedTemps
	// result) that some tail yields by lending an enclosing name, and
	// LentYields marks each such tail. Its statement owns the result only
	// on the paths of the other tails, so the lowering registers it where
	// one of them yielded (R43, the mHold rule; OWGEN). Added in OWGEN
	// (additive).
	ArmHeld    map[syntax.Expr]bool
	LentYields map[syntax.Expr]bool
	// HeldIn maps an if, match, catch or with that is the tail of an arm
	// of a lent one to that enclosing form: its value is the enclosing
	// form's statement temporary, so its tails that lend a name clear
	// the enclosing form's flag (ArmHeld). Added in OWGEN round 2.
	HeldIn map[syntax.Expr]syntax.Expr
	// Replaced is, for each record update or spread `T{..base, …}` whose
	// value does not copy a field of its base that holds a resource (a
	// field it names, or a field of a spread's base that T lacks), those
	// fields in release order: each is a temporary of the statement (its
	// Temp, a key of OwnedTemps that is no node of the tree), owned from
	// when the value is built and released at the statement's end (R43).
	// Added in 16a fix r2 (additive).
	Replaced map[*syntax.CompositeLit][]Replaced
	// TaskCaptures records the resource captures handed to the root of a
	// started task (R12). A repeated callback only lends them: the root
	// owns and releases them once, outside all runs of the callback.
	TaskCaptures map[syntax.Node]*TaskCapture
	// ResultDrops is the release of the result of a std call whose runtime
	// body takes the hidden ResultRelease (v1.Releaser): a boundary that
	// drops a successful result releases it (Gap 47, L8 B4). A call whose
	// result holds no resource has none; the lowering passes nil.
	ResultDrops map[*syntax.CallExpr]*Drop
	// CloseParts is, for a written Close whose receiver type holds
	// resources in its parts, the release of those parts that the Close's
	// function runs after its body (Drop.Own, R3).
	CloseParts map[*Func]*Drop
	// ReturnedTemps is each new value a return gives while its frame owns
	// a value its exit releases: the value is an owned temporary
	// (OwnedTemps) that the return hands off with v1.Returned, so a defect
	// in a later release of the frame releases it too (R10). An owned
	// local that an arm of a returned if or match yields is recorded too:
	// its hand-off keeps its entry the same way.
	ReturnedTemps map[syntax.Expr]bool
	// ArmValues is, for an if, match, catch or with used as a value, the
	// release of its value when an arm still releases a value after its
	// tail made or moved the result (the tail statement's temporaries, the
	// arm's locals). The lowering registers the result where an arm yields
	// it and hands it off after the form, so a defect in such a release
	// releases it too (R43: the obligation starts at production; OWGEN
	// FU4). Added in OWGEN round 2 (additive).
	ArmValues map[syntax.Expr]*Drop
	// FieldTakes is each field taken in place (`b.r.Close()`, R39, Gap
	// 38): the owned record's local and the field's index. The lowering
	// marks the field on the record's entry there, and the generated
	// release skips it. Added in L8 B2 (additive).
	FieldTakes map[*syntax.SelectorExpr]FieldTake
	// MethodValues is each x.f that is not called and takes the function
	// f on x's type as a value (types.md, Methods 2): f with x bound when
	// the expression is evaluated, as Go's method value. A generic f has
	// every type parameter bound by x's type, and its instance is
	// Instances[x]. Added in CV1 (additive).
	MethodValues map[*syntax.SelectorExpr]*Func
	// etaMethodValues is each literal that is the exact eta closure of a
	// method value with the same meaning (etamethodvalue.go), for lint
	// (EtaMethodValue). It is not exported: only a program's own files
	// are fixed, never an imported package's.
	etaMethodValues map[*syntax.FuncLit]*syntax.SelectorExpr
	// Handoffs is each use of an owned local or taken parameter that
	// hands it off (a move or a take), with the owned local it hands off:
	// the ident's own, or the root of the borrow a Close is called through
	// (`let p = &h; p.Close()`). The lowering removes that local's entry
	// there. Added in L8 B1 (additive).
	Handoffs map[*syntax.Ident]*Var
	// PatternOwners transfers sources only on entry to the selected match
	// arm, then registers its disjoint bindings in written order (R39).
	PatternOwners map[*syntax.CaseClause]PatternOwners
	// Takes is the inferred takes clause of each unexported function with
	// a body and no written clause (L8 A3; takes.go): the indexes into
	// its signature's Params that it takes, ascending. A written clause is
	// in Signature.Takes; a function that takes nothing has no key. Added
	// in L8 A3 (additive).
	Takes map[*Func][]int
	// FactUses records every checked call site of a function with `given`
	// value-tied fact clauses, together with whether the requirement was
	// established from flow/decidable facts (`facts.md`).
	FactUses []FactUse
	// BoundaryExits records each exit edge of a record-invariant boundary
	// that writes T (via *T param or returned T), including failure exits,
	// excluding defects (`facts.md`, Record invariants 5).
	BoundaryExits []BoundaryExit
}

// FactUse records one call-site verification of a `given` fact clause.
type FactUse struct {
	Call    *syntax.CallExpr
	Func    *Func
	Spec    FactSpec
	Places  []string
	Decided bool
}

// BoundaryExit records an exit of a boundary function where a written record T
// must preserve its invariant `where P(it)`.
type BoundaryExit struct {
	Func   *Func
	Record *TypeName
	Node   syntax.Node
	Param  *Var
	Fail   bool
}

// Release is one value a place releases: an owned local or taken
// parameter (Var), or a temporary the statement owns (Temp). Flag marks a
// value owned on some paths only: the release runs when the value was not
// handed off (a drop flag, resources R21).
// Replaced is one field of an update's or a spread's base that the value
// built does not copy (Info.Replaced): the base's field and the key of its
// release in OwnedTemps.
type Replaced struct {
	Field *Field
	Temp  syntax.Expr
}

type Release struct {
	Var  *Var
	Temp syntax.Expr
	Flag bool
	// Fields are the record's fields taken in place on every path (a bit
	// per field index; R39, Gap 38): the generated Close skips them.
	// MaybeFields are those taken on some paths only: each has a drop
	// flag. Added in L8 A4 (additive).
	Fields, MaybeFields uint64
}

// PatternOwners is the ownership step after pattern tests and bindings,
// before the selected arm runs. A failed production reaches no such step.
type PatternOwners struct {
	Sources  []Release
	Bindings []*Var
}

// Instance is one instantiation of a generic function.
type Instance struct {
	// Func is the generic function.
	Func *Func
	// TypeArgs are its type arguments, one for each of Func's type
	// parameters in their order: a type, or a *RowArg for a row parameter.
	TypeArgs []Type
	// Witnesses are, for each type parameter whose constraint is an
	// operation type (a method set, 196m), in parameter order, the
	// operations its type argument supplies. The lowering passes each as
	// one extra leading value (a struct of function fields), not as Go
	// methods (stage E1 orchestrator answer 2).
	Witnesses []Witness
}

// Witness is the operations a type argument supplies for one type
// parameter whose constraint is an operation type.
type Witness struct {
	// Param is the generic function's constrained type parameter; Arg is
	// its type argument.
	Param *TypeParam
	Arg   Type
	// Ops are the constraint's operations in its declared order.
	Ops []WitnessOp
}

// WitnessOp is one operation of a witness.
type WitnessOp struct {
	Name string
	// Sig is the operation as a function of Arg: Arg first, then the
	// operation's parameters, with the instance's type arguments
	// substituted. The witness holds a function value of this type.
	Sig *Signature
	// Func is the package function (196m) that implements the operation
	// for Arg. It is nil when Arg is itself a type parameter of the
	// enclosing function, whose own witness supplies the operation by
	// Name, or an operation type, whose value carries it.
	Func *Func
	// Inst is Func's instance when Func is generic: its type arguments
	// bound by Arg (a 196m function on Box[T] for Box[int]) and its own
	// witnesses.
	Inst *Instance
}

// Initializer is one package-level initializer: Vars are the names it
// binds (several for a let with a pattern or `let q, r = e`; a name `_`
// is a Var with no Defs entry) and Value its initializer expression.
type Initializer struct {
	Vars  []*Var
	Value syntax.Expr
}

func newInfo() *Info {
	return &Info{
		Types:          map[syntax.Expr]Type{},
		Values:         map[syntax.Expr]constant.Value{},
		Defs:           map[*syntax.Ident]Object{},
		Uses:           map[*syntax.Ident]Object{},
		Calls:          map[*syntax.CallExpr]*Call{},
		Closes:         map[syntax.Node]*Close{},
		Implicit:       map[syntax.Expr]Conversion{},
		Spreads:        map[*syntax.CompositeLit][]Spread{},
		ImplicitElems:  map[syntax.Expr][]Conversion{},
		Patterns:       map[syntax.Expr]*Pattern{},
		Matches:        map[syntax.Node]*Match{},
		Tails:          map[syntax.Stmt]Type{},
		Literals:       map[syntax.Node]*Signature{},
		ValueCaptures:  map[syntax.Node][]*Var{},
		LocalFrames:    map[*syntax.FuncLit]bool{},
		Relends:        map[*syntax.UnaryExpr]bool{},
		Loops:          map[*syntax.RangeStmt]*Loop{},
		Withs:          map[*syntax.CallExpr]*With{},
		ContextValues:  map[syntax.Expr]*With{},
		Footprints:     map[syntax.Node]Footprint{},
		Reads:          map[syntax.Node][]ReadSet{},
		Instances:      map[syntax.Expr]*Instance{},
		MachineEntries: map[*TypeName]*MachineEntries{},

		ReturnedValues: map[syntax.Expr]bool{},
		TryCovers:      map[syntax.Expr]*syntax.TryExpr{},
		Releases:       map[syntax.Node][]Release{},
		TryReleases:    map[*syntax.TryExpr][]Release{},
		OwnedVars:      map[*Var]*Drop{},
		OwnedTemps:     map[syntax.Expr]*Drop{},
		PartHands:      map[syntax.Expr]bool{},
		ArmHeld:        map[syntax.Expr]bool{},
		LentYields:     map[syntax.Expr]bool{},
		HeldIn:         map[syntax.Expr]syntax.Expr{},
		Replaced:       map[*syntax.CompositeLit][]Replaced{},
		TaskCaptures:   map[syntax.Node]*TaskCapture{},
		ResultDrops:    map[*syntax.CallExpr]*Drop{},
		CloseParts:     map[*Func]*Drop{},
		ReturnedTemps:  map[syntax.Expr]bool{},
		ArmValues:      map[syntax.Expr]*Drop{},
		FieldTakes:     map[*syntax.SelectorExpr]FieldTake{},
		MethodValues:   map[*syntax.SelectorExpr]*Func{},
		Handoffs:       map[*syntax.Ident]*Var{},
		PatternOwners:  map[*syntax.CaseClause]PatternOwners{},
		Takes:          map[*Func][]int{},
	}
}

// MachineEntries are a machine declaration's entries (MACHINE-EXPR): each
// is an expression of its Machine field's type, checked as a package let's
// value is (no failure, no capability), in the scope of the declaration's
// own type parameters. Start is the initial entry when it is a function of
// an input (V4); an initial value has no entry here.
type MachineEntries struct {
	Start, Step, After, Work, Exit *MachineEntry
	// Conv is the conversion of the declaration's own value, at its own
	// type parameters, to its Machine (or InputMachine), or nil when an
	// entry is refused: a generic machine's lowering builds its Machine
	// once from it, in its type parameters.
	Conv *Conversion
}

// MachineEntry is one entry of a machine declaration.
//
// A *name entry* names a declared function, Func, or an instance of a
// generic one, Func with TypeArgs written in the declaration's type
// parameters (step: stepT[T]): a call of the entry is a call of Func, and a
// name step's graph is read from Func's body (runtime.md, Machines and
// actors 15.1). Any other expression is a *computed entry* (Func is nil):
// its value is computed once, as a package let's is, and a computed step
// has no graph ("no graph: computed step").
type MachineEntry struct {
	Expr     syntax.Expr
	Func     *Func
	TypeArgs []Type
	// Type is the entry's function type in the declaration's type
	// parameters, rows included: a step's are the Machine's F and R
	// (Machines and actors 8).
	Type *Signature
}

// Computed reports a computed entry: one that names no function.
func (e *MachineEntry) Computed() bool { return e != nil && e.Func == nil }

// recordInstance records the instantiation of the generic function fn at
// x with targs, one for each of fn's type parameters, and the witness of
// each parameter an operation type constrains.
func (c *checker) recordInstance(x syntax.Expr, fn *Func, targs []Type) {
	if c.silent > 0 {
		return
	}
	if inst := c.instanceOf(fn, targs, x); inst != nil {
		c.pkg.Info.Instances[x] = inst
	}
}

// instanceOf is the instance of the generic function fn at targs, with its
// witnesses, or nil when fn is not generic or a type argument is missing.
// A witness operation implemented by a generic function carries that
// function's complete instance in turn. Reuse completed instances and
// diagnose a dependency on an active instance; never truncate a chain.
// Growing polymorphic recursion is rejected by checkInstantiationCycles.
func (c *checker) instanceOf(fn *Func, targs []Type, at syntax.Node) *Instance {
	inst, why := c.witnessInstance(fn, targs)
	if why != "" {
		c.errorf(at, CodeType, "%s", why)
	}
	return inst
}

// witnessInstance constructs the same complete fact without publishing a
// diagnostic. Assignability returns its reason to the conversion's caller,
// which owns the source expression and file; a generic declaration is not
// a conversion site.
func (c *checker) witnessInstance(fn *Func, targs []Type) (*Instance, string) {
	type entry struct {
		inst *Instance
		done bool
	}
	seen := map[*Func][]*entry{}
	var path []string
	var build func(*Func, []Type) (*Instance, string)
	build = func(fn *Func, targs []Type) (*Instance, string) {
		if fn == nil || fn.Sig == nil || len(fn.Sig.TParams) == 0 {
			return nil, ""
		}
		if len(targs) != len(fn.Sig.TParams) {
			return nil, fmt.Sprintf("cannot complete the witness instance of %s: missing type arguments", fn.Name)
		}
		for _, t := range targs {
			if t == nil || isInvalid(t) {
				return nil, fmt.Sprintf("cannot complete the witness instance of %s: missing type arguments", fn.Name)
			}
		}
		var args []string
		for _, t := range targs {
			args = append(args, t.String())
		}
		name := fn.Name + "[" + strings.Join(args, ", ") + "]"
		for _, prev := range seen[fn] {
			same := true
			for i, arg := range targs {
				same = same && c.identical(arg, prev.inst.TypeArgs[i])
			}
			if !same {
				continue
			}
			if prev.done {
				return prev.inst, ""
			}
			return nil, fmt.Sprintf("instantiation cycle in witnesses: %s", strings.Join(append(path, name), " -> "))
		}
		inst := &Instance{Func: fn, TypeArgs: targs}
		e := &entry{inst: inst}
		seen[fn] = append(seen[fn], e)
		path = append(path, name)
		defer func() { path = path[:len(path)-1] }()
		if why := c.instanceWitnesses(inst, build); why != "" {
			return nil, why
		}
		e.done = true
		return inst, ""
	}
	return build(fn, targs)
}

// instanceWitnesses fills every operation's signature and implementing
// instance. A failed dependency invalidates the whole instance.
func (c *checker) instanceWitnesses(inst *Instance, build func(*Func, []Type) (*Instance, string)) string {
	fn, targs := inst.Func, inst.TypeArgs
	m := paramMap(fn.Sig.TParams, targs)
	for i, tp := range fn.Sig.TParams {
		if tp.Kind != KindType || tp.Constraint == nil {
			continue
		}
		constraint := c.subst(tp.Constraint, m)
		if why := c.satisfies(targs[i], constraint); why != "" {
			return fmt.Sprintf("cannot complete the witness of %s: %s", fn.Name, why)
		}
		it := asInterface(constraint)
		if it == nil || len(it.Methods) == 0 {
			continue
		}
		w := Witness{Param: tp, Arg: targs[i]}
		for _, op := range it.Methods {
			method, f := c.methodOf(targs[i], op.Name)
			var bound []Type
			if role, ok := constraint.(*Named); ok {
				if impl, args := c.functionProvider(targs[i], role, op.Name, nil); impl != nil {
					f, bound, method = impl, args, op.Sig
				}
			}
			if method == nil {
				if c.clauseUnmet(targs[i], it) {
					// The clause failed at the type (S106 there); the
					// program does not build, and the use stays silent.
					return ""
				}
				return fmt.Sprintf("cannot complete the witness of %s: %s has no operation %s", fn.Name, targs[i], op.Name)
			}
			sig := *op.Sig
			self := targs[i]
			if op.Sig.MutSelf {
				// mut Bump(): the witness's function writes its receiver
				// through a pointer (Generics 2; MODES-4).
				self = &Pointer{Elem: self}
			}
			sig.Params = append([]*Var{{Name: "self", Type: self}}, op.Sig.Params...)
			wo := WitnessOp{Name: op.Name, Sig: &sig, Func: f}
			// A generic operation's function has its own type parameters
			// beyond the receiver's: its instance is the call's, in a copy
			// (GENERIC-OP), never the witness's.
			if f != nil && f.Sig != nil && len(f.Sig.TParams) > 0 && len(op.Sig.TParams) == 0 {
				var why string
				if bound == nil {
					bound = receiverTypeArgs(targs[i], f)
				}
				wo.Inst, why = build(f, bound)
				if why != "" {
					return why
				}
			}
			w.Ops = append(w.Ops, wo)
		}
		inst.Witnesses = append(inst.Witnesses, w)
	}
	return ""
}

// receiverTypeArgs is a 196m function's instance bound by its receiver.
func receiverTypeArgs(self Type, f *Func) []Type {
	if p, ok := self.(*Pointer); ok {
		self = p.Elem
	}
	bound := selfBinding(self, f)
	args := make([]Type, len(f.Sig.TParams))
	for i, tp := range f.Sig.TParams {
		args[i] = bound[tp]
	}
	return args
}

// ProviderTypeArgs are the type arguments of f, the function that provides
// a generic operation for self, at a call of that operation with own, the
// operation's type arguments (Call.TypeArgs): those self's type arguments
// bind, then own in order for the rest (types.md, Interface assignability,
// Generic operations). Nil when the counts do not match.
func ProviderTypeArgs(self Type, f *Func, own []Type) []Type {
	args := receiverTypeArgs(self, f)
	k := 0
	for i := range args {
		if args[i] != nil {
			continue
		}
		if k >= len(own) {
			return nil
		}
		args[i] = own[k]
		k++
	}
	if k != len(own) {
		return nil
	}
	return args
}

// ProvidingFunc is the package function that provides the operation name
// for the named type t (Methods 4), or nil.
func ProvidingFunc(t Type, name string) *Func {
	if p, ok := t.(*Pointer); ok {
		t = p.Elem
	}
	if n, ok := t.(*Named); ok {
		return n.method(name)
	}
	return nil
}

// ConstraintOnly reports whether an operation type only lowers by copies.
func ConstraintOnly(t Type) bool { return copiesOnly(t) }

// CallKind is what a call calls.
type CallKind int

const (
	// CallFunc calls a declared function, Func; a dot call x.f(…) (196m)
	// has Recv, lowered as the first argument.
	CallFunc CallKind = iota
	// CallOp calls an operation of an operation-type value: Op on Recv.
	// Recv may be a value of a type parameter (or a pointer to one) whose
	// method-set constraint declares Op (D-E1; check-v1 stage E1).
	CallOp
	// CallProviderOp calls an operation of a capability, Op, on the
	// provider the nearest with binds (types.md, Capabilities 2).
	CallProviderOp
	// CallFuncValue calls a function value.
	CallFuncValue
	// CallConversion converts its one argument to Type.
	CallConversion
	// CallLen is the len built-in.
	CallLen
	// CallWith is a with block; Info.Withs holds its site.
	CallWith
	// CallPrelude is not produced since check-v1 stage D3a: a prelude dot
	// call, xs.Append(x), m.Get(k) or m.Delete(k), is a CallFunc with Recv
	// and the full TypeArgs (D-D6, D-D8). The constant stays for compatibility;
	// TypeArgs changed meaning for generic dot calls in stage D3a.
	CallPrelude
	// CallLawOp calls Op, an operation of the operation type that declares
	// the law around it, by its bare name (196l, spec D-E4): no receiver, no
	// charge (Needs is empty), and Fails is the operation's failure row,
	// which joins the law's. It stands only in a law body, which neither
	// build lowers: laws are checked, not run. Added in check-v1
	// stage E3b (additive).
	CallLawOp
	// CallGoError is go.Is or go.As (Name "go.Is" or "go.As"); Type is
	// As's type argument (IG5, goerror.go). Added in IG5 (additive).
	CallGoError
	// CallEncode is the encode built-in, encode(v, w): Type is v's type,
	// a wire one (types.md, Codecs). Added in L11.
	CallEncode
	// CallDecode is the decode built-in, decode[T](r): Type is T and Fails
	// its derived row (wireRow). Added in L11.
	CallDecode
	// CallEmbed is the compile-time embedded[T](pattern) initializer.
	CallEmbed
	// CallPattern is a where's matches(it, `…`) in the ParseN and NWhere
	// a refinement derives: Pattern is the compiled pattern, and the call
	// is true when it matches the whole of its first argument (types.md,
	// Refinements 11). Added in FKre.
	CallPattern
	// CallHash is the hash built-in, hash(k): the uint64 hash of a value
	// of a comparable type, generated from its declared type as == is
	// (types.md, Maps; CONSTRAINTS C5).
	CallHash
	// CallTestSeed is the run's --seed, a uint64, which only the rewrite of
	// a harnessed test calls (harness.go, rule 3). Added in P1b.
	CallTestSeed
	// CallTestShown is ergo·shown(left, right): the runner's text of a
	// failed comparison's operands (": left L, right R" and the line diff
	// of two strings), which only the rewrite of a harnessed test's
	// assert calls (harness.go, rule 3). Added in P1c.
	CallTestShown
	// CallTestSource is ergo·source(file): the path ergo test was given,
	// the test binary's --source, or file when none is given, for a
	// harnessed test's replay command; only the rewrite calls it
	// (harness.go, rule 3). Added in P1c.
	CallTestSource
	// CallTestReport is ergo·report(message): the test fails with message
	// as its whole report, as a failed assert ends it; only the rewrite of
	// a harnessed test calls it, with its harness's failure (harness.go,
	// rule 3). Added in P1c.
	CallTestReport
	// CallTestFile is ergo·file(): the base name of the file that holds
	// the call, as the runner's reports name it; only the rewrite of a
	// harnessed test calls it (harness.go, rule 3). Added in P1c.
	CallTestFile
	// CallKindCount bounds the call kinds. Keep it last: exhaustive
	// consumers must account for a newly admitted kind.
	CallKindCount
)

// Call is one call site.
type Call struct {
	Kind CallKind
	// Embed is the loader's immutable asset snapshot for CallEmbed.
	Embed *Embed
	// Func is the called function (CallFunc).
	Func *Func
	// Op is the called operation of an operation type or capability
	// (CallOp, CallProviderOp).
	Op *Method
	// Name named a CallPrelude's library function; empty since stage D3a.
	Name string
	// Recv is the receiver of a dot call or an operation call; nil
	// otherwise.
	Recv syntax.Expr
	// TypeArgs are the type arguments of a generic function, written,
	// inferred or bound by a dot call's receiver (D-D8), one for each of
	// its type parameters, in its parameter order. Changed meaning in D3a:
	// formerly a generic dot call recorded only the remaining parameters.
	TypeArgs []Type
	// Type is a conversion's target type.
	Type Type
	// Fails and Needs are the callee's error and capability rows at this
	// site, after substitution. A with's Fails is the row its block's
	// tails pass through (rows.md, With 6).
	Fails, Needs *Row
	// StartsTask reports a call whose result holds a running task the
	// caller then owns, a Task or a tasks.Set (running.go; L8 B3t):
	// task.Go, tasks.NewSet, or a function, function value or operation
	// that returns one. The caller needs a frame scope (frames.go), and
	// its footprint starts a task.
	StartsTask bool
	// Site is the prelude's CallSite when the call leaves out its callee's
	// final CallSite parameter, and the lowering passes the call's own
	// position after the written arguments (types.md, Call sites); nil
	// otherwise. Added in unit L3 (additive).
	Site *Named
	// Pattern is a CallPattern's compiled pattern.
	Pattern *Matcher
}

// RecvIsParam reports whether c's receiver is its callee's first
// parameter: a dot call x.f(…) of a declared function (196m), whose
// signature lists the receiver first. A Go-bound method's signature lists
// no receiver (its binding declares it apart, hostClauses), so its
// parameter i is the call's argument i; nor does an operation's.
func (c *Call) RecvIsParam() bool {
	if c == nil || c.Kind != CallFunc || c.Recv == nil {
		return false
	}
	return c.Func == nil || c.Func.Decl == nil || c.Func.Decl.Recv == nil
}

// BorrowsReceiver is a declared function call that passes its receiver
// through a mutable borrow, including a structural function claim.
func (c *Call) BorrowsReceiver() bool {
	if c == nil || c.Recv == nil || c.Func == nil {
		return false
	}
	if c.Func.Ptr {
		return true
	}
	f := c.Func
	if f.Decl == nil || f.Decl.Implements == nil || len(f.Sig.Params) == 0 {
		return false
	}
	_, ptr := f.Sig.Params[0].Type.(*Pointer)
	return ptr
}

// ReadsClaimReceiver is a function-form receiver passed by value. A mut
// operation can use it, but its caller then reads the borrowed value.
func (c *Call) ReadsClaimReceiver() bool {
	return c.RecvIsParam() && c.Func != nil && c.Func.Decl != nil &&
		c.Func.Decl.Implements != nil && !c.BorrowsReceiver()
}

// ConversionKind is an implicit conversion's kind.
type ConversionKind int

const (
	// ConvVariant puts a variant into its union.
	ConvVariant ConversionKind = iota + 1
	// ConvOperations puts a value into an operation type; Table maps each
	// operation name to the function that implements it.
	ConvOperations
	// ConvRow puts an error row's value into a union.
	ConvRow
	// ConvMachine puts a machine declaration's value into the prelude's
	// Machine[S, E, O, F, R, W] (README Gap 46): Table["Step"] is the
	// machine's step function.
	ConvMachine
	// ConvWiden puts a value of a declared union into a declared union
	// that holds each of its variants (types.md, Assignability 4;
	// DECL-VALUES Design B (b)): the value is the same variant.
	ConvWiden
)

// Conversion is an implicit conversion at an assignment site: From's value
// becomes To.
type Conversion struct {
	Kind     ConversionKind
	From, To Type
	Table    map[string]*Func
	// Cell marks an operations conversion of a value provider whose
	// functions take *From: the value moves into a cell, a new place the
	// operations write (types.md, Interface assignability 6; cells.go).
	Cell bool
	// Instances carries each generic Table function's complete instance,
	// including the witnesses required by its constraints. The lowering
	// consumes this fact rather than resolving the receiver again.
	Instances map[string]*Instance
	// Entries are a machine conversion's (ConvMachine) entries by their
	// Machine field, Start, Step, After, Work and Exit, each with its type
	// at From's type arguments (MACHINE-EXPR). A name entry is in Table too
	// (and Instances, when it is an instance); a computed entry is only
	// here, and the lowering and the evaluator call it through its value.
	Entries map[string]*MachineEntry
}

// PatternKind is a pattern's form.
type PatternKind int

const (
	PatWildcard PatternKind = iota + 1 // _
	PatBind                            // a name: Var
	PatTypeTest                        // a type: Type
	PatRecord                          // T{F: p, …}: Type and Fields
	PatConst                           // a literal: Value of Type
	PatTuple                           // (p, q): Elems
	PatAs                              // p as x: Elems[0] and Var
)

// Pattern is one pattern node.
type Pattern struct {
	Kind   PatternKind
	Var    *Var
	Type   Type
	Value  constant.Value
	Fields []FieldPattern
	Elems  []*Pattern
}

// FieldPattern is one field of a record pattern.
type FieldPattern struct {
	Name    string
	Pattern *Pattern
}

// Match is one match or catch.
type Match struct {
	// Subjects are the subject types: one, or a tuple's elements; a catch's
	// subjects are its error row's elements.
	Subjects []Type
	// Arms counts the arms, a case _ included.
	Arms int
	// Result is the match's value type, nil for a statement.
	Result Type
	// Partial marks try … catch: the failures no arm catches escape.
	Partial bool
}

// LoopDomain is what a for-in iterates (D-D4): a slice, a Map, a prelude
// Range[T] over an integer T, a prelude Seq[T], or a string's runes (L4).
type LoopDomain int

const (
	LoopSlice LoopDomain = iota + 1
	LoopMap
	LoopRange
	LoopSeq
	// LoopString iterates a string's runes as Go's range does: the
	// position is the byte offset of the rune's first byte, an invalid
	// byte is U+FFFD of width one.
	LoopString
)

// Loop is one for-in.
type Loop struct {
	Domain LoopDomain
	// Elem is the element type, Pos the position type (an index or a Map
	// key); Pos is nil when there is none.
	Elem, Pos Type
	// Bindings are the loop's binding objects, in source order.
	Bindings []*Var
}

// With is one with site. Its size is bounded by its body, never by its
// context (round-4 review M1): the context's resolved bindings are shared, and a
// with points to them through Contexts.
type With struct {
	// Contexts are the resolved named or inline contexts bound. Contexts[0] is the shared,
	// resolved context: Context.Provider and Context.EachProvider read every
	// capability it binds, Context.Overrides what its replaces overrode.
	Contexts []*Context
	// Discharged are the capabilities the block's row needs that this with
	// discharges, by name: each charge of the block that no inner with
	// discharged (rows.md, With 2 and 3). A capability the context binds and
	// the block never needs is not listed.
	Discharged []Type
	// Entries holds one entry per discharged
	// capability: Entries[i] is the provider entry that binds
	// Discharged[i] once replace and embedding are resolved (rows.md,
	// Context 7), Contexts[0].Provider(Discharged[i]). An entry of several
	// capabilities appears at each of its capabilities; its conversion for
	// Discharged[i] is the one at that capability's index in its Caps.
	//
	// The release needs of an inner with's acquisitions are needs of the
	// block too: a release runs in the environment outside the inner with,
	// so this with discharges each one it binds (withOwnership).
	Entries []*ContextEntry
	// Acquired are the provider entries this with builds, in
	// their acquisition order (resources.md, Context ownership; withown.go):
	// the entries of Entries, and each entry whose capability an acquired
	// provider uses while it is built. Each entry is one acquisition,
	// however many capabilities it binds. An overridden entry and an entry
	// that nothing the block needs reaches are not acquired. Named, local and
	// inline contexts use the same fact: a local context named by two withs
	// is acquired, and released, once per with. The with owns each
	// provider it builds from a new value; one that names a place is lent
	// to it (Acquisition.Lent).
	Acquired []*Acquisition
	// Context is the context binding a with of a context value opens
	// (runtime.md, G1), nil for a with of a context. Such a with has no Contexts
	// and discharges nothing.
	Value *ContextBinding
	// Installs is the Context[R] type of a with whose operand is a context
	// value made by a conversion (rows.md, Context values), nil otherwise.
	// Such a with builds nothing: it installs the value's providers, and
	// Discharged lists what its block charges of R, with no Entries.
	Installs *Named
	// Next is the fact of the with's next operand, nil for the last:
	// Info.Withs holds the first operand's, and `with A, B { b }` has the
	// facts `with A { with B { b } }` would have, A's Next being B's
	// (rows.md, With 7).
	Next *With
}

// ContextBinding is the operand of `with v { … }` when v's type satisfies
// the context-binding protocol (runtime.md, G1): two functions on the type,
// `contextKey(v T) string` and `contextText(v T) string`, each with empty
// error and capability rows. The names are unexported, so the protocol adds
// nothing to the surface of the package that declares T. The protocol is structural: the checker never
// reads the package or the name of the function that made v. The lowering
// evaluates the operand once, calls Key and Text on it, and binds Text
// under Key for the block and for every task started inside it.
type ContextBinding struct {
	// Type is the operand's type.
	Type Type
	// Key and Text are the protocol's functions on Type.
	Key, Text *Func
	// KeyInst and TextInst are the instances of Key and Text at Type when
	// they are generic: their type arguments bound by Type's (as a dot
	// call's receiver binds them, D-D8), with a witness for each type
	// parameter an operation type constrains; nil when the function is
	// not generic. Added in check-v1 stage E6b (additive).
	KeyInst, TextInst *Instance
}

// Acquisition is one provider entry a with builds: the
// entry, the indexes of the capabilities in Entry.Caps it still binds in
// the with's context or that a later replace entry is built over (the
// later entry's binding then overrides it in the environment), and its
// provider's resolved Close (Info.Closes), nil
// when the provider is not a resource. The with releases each resource
// once, in reverse acquisition order, on every exit of its block.
type Acquisition struct {
	Entry *ContextEntry
	Caps  []int
	Close *Close
	// Drop is the generated release of a provider whose type holds a
	// resource in its parts (L8 B2; resources R3, R11): the with releases
	// it through Drop, which runs Close first; nil when Close alone is the
	// release, or for a plain provider. Added in L8 B2 (additive).
	Drop *Drop
	// Lent marks a resource provider that names a place (a local, a
	// parameter, a package let, or a field path of one): the with borrows
	// it for its block, as an argument is borrowed (resources R11, R16),
	// and its owner releases it. Close and Drop still name the provider's
	// release, but the with runs neither. A lending with opens a scope as
	// an owning one does (its tasks are drained at the block's end, and a
	// held context made in it is dead after it). Added in WITH-LEND
	// (additive).
	Lent bool
}

// Releases reports an acquisition the with releases.
func (a *Acquisition) Releases() bool { return !a.Lent && (a.Close != nil || a.Drop != nil) }

// Scoped reports an acquisition that makes its with open a scope: one the
// with releases, or a resource it lends.
func (a *Acquisition) Scoped() bool { return a.Releases() || a.Lent }

// Override is a binding a replace overrode (Context.Overrides): Entry no
// longer binds Cap, By does. The overridden entry is not built for that
// capability; an entry of several capabilities that still binds another
// one is built for it.
type Override struct {
	Cap       Type
	Entry, By *ContextEntry
}

// ContextEntry is one entry of a named context, as written: a provider for
// capabilities, or an embedded context.
type ContextEntry struct {
	// Replace marks a `replace Cap: provider` entry.
	Replace bool
	// Caps are the capabilities the entry provides, in key order; none for
	// an embedding.
	Caps []Type
	// Provider is the provider expression; nil for an embedding.
	Provider syntax.Expr
	// Conversions put the provider into each capability, in Caps order: a
	// ConvOperations table, or the zero Conversion when the provider's type
	// is the capability itself. Implicit holds the same conversion at
	// Provider when the entry has one capability.
	Conversions []Conversion
	// Embedded is the embedded context; nil for a provider entry.
	Embedded *Context
	// Uses are the capabilities of its context that the provider uses while
	// it is built (rows.md, Context 4), as a row's elements: a with that
	// acquires the entry acquires their providers first.
	Uses []Type

	// seq orders a package's named context entries: the context pass meets the
	// contexts by name, then their entries in source order (contextPass.own).
	// Two packages' entries share seq values; pkg, the path of the package
	// whose checker made the entry, orders them (entryBefore).
	seq int
	pkg string
}

// entryBefore is the context pass's entry order over a whole program: by
// the path of the entry's package, then by seq within it. Both keys come
// from the source, so the order, and every builder and adapter emitted in
// it, is the same in every run (wf10 NONDET1: with seq alone, an embedded
// imported context's entry tied with a local one, and an unstable sort of a
// map's keys put either first).
func entryBefore(a, b *ContextEntry) bool {
	if a.pkg != b.pkg {
		return a.pkg < b.pkg
	}
	return a.seq < b.seq
}

// Test is a test block (stage E, 196l).
type Test struct {
	Name   string
	Decl   *syntax.TestDecl
	Params []*Var
	// Ties are, for each parameter, the earlier parameters of an
	// identical type whose drawn value a generated case may repeat
	// (Law.Ties; runtime.md, Tests).
	Ties [][]int

	file *fileInfo // the declaring file, selected while the test is checked
}

// Law is a law (196l, spec D-E4): a top-level declaration or a member of an
// operation type. The test build of the least package that sees it and a
// binding of its slots runs it (laws.go, rule 7). Its name has no
// value: Info.Defs maps the name to the Law, and no scope holds it. Added
// in check-v1 stage E3b (additive). Since law-top, Owner is nil for a
// top-level law (a contract change: the field was always set before).
type Law struct {
	Name  string
	Decl  *syntax.LawDecl
	Owner *TypeName // the operation type that declares it; nil at top level
	Pkg   *Package  // the package that declares it
	// Machine is the machine type that declares it (MU6), with Owner nil:
	// a machine law's body has the scope of a top-level law's.
	Machine *TypeName
	// Targets are the variants of the machine's state that a reachability
	// law (Decl.Reach) names, in order.
	Targets []*Named
	// Pred is the predicate of an invariant law (`always p`, `sometimes
	// p`; X2): a pure package function from the machine's state to bool.
	// nil when the law has none or the predicate was refused.
	Pred *Func
	// FuncsRewrite is the checked form of a rewrite over function
	// parameters (funcrewrite.go, FuncRewrite.OverFuncs), nil for any
	// other law; FuncRewrite is then nil.
	FuncsRewrite *FuncRewrite
	// TParams are a top-level rewrite law's own type parameters (`law
	// L[T, U](…) { lhs } == { rhs }`, owner q234): a site's types
	// instantiate them. nil for any other law (a member law is generic in
	// its owner's).
	TParams []*TypeParam
	// Params are its parameters, in source order; a field with no name
	// holds one "_".
	Params   []*Var
	selfUses []*SelfType
	// Fails is the inferred failure row of its body: a failure that
	// escapes it refutes the law when ergo test runs it.
	Fails *Row
	// Slots are the operation types the law quantifies over (laws.go,
	// rule 7): its owner first, for a member law, then each parameter of an
	// operation type, in order. A run binds each slot to a provider
	// (Package.LawRuns).
	Slots []LawSlot
	// Unrun is why ergo test does not run the law, "" when it does: a
	// parameter with no generator or a generic operation type.
	Unrun string
	// Where holds the refinement of each parameter that takes a where
	// (refine.go), at its index in Params; nil without any.
	Where []*Refinement
	// Ties are, for each parameter, the earlier parameters of an
	// identical type, neither with a where, whose drawn value a generated
	// case may repeat, so that a run reaches equal arguments (the tie
	// rule; runtime.md, Tests; CONSTRAINTS C2). A parameter of a generic
	// owner's type parameter ties with another of the same parameter.
	Ties [][]int
	// Admit holds, at the index of each parameter whose where names an
	// earlier parameter or an operation of the law's type (CONSTRAINTS
	// C5; lawwhere.go), the admission law of that where: a law over the
	// parameters up to it whose body is the where. A case is admitted
	// when every admission holds. nil without any.
	Admit []*Law
	// Sometimes is true for an existential law (`law Name sometimes(...)`).
	Sometimes bool
	// Near holds, at the same index, the earlier parameter of an
	// identical type that the where names, whose near variants the run
	// searches for the parameter's value, or -1.
	Near []int
	// Admits is the law an admission law belongs to (Admit), or nil.
	Admits *Law
	// Rewrite is the checked form of a rewrite law (Decl.Rewrite; types.md,
	// Laws 14), nil for any other law or one whose shape was refused.
	Rewrite *Rewrite
	// Subjects are a top-level law's subjects (lawplace.go, rule 1), the
	// ones it names first, then the ones its helpers name; nil for a member,
	// machine or derived law.
	Subjects []LawSubject
	// FixSubjects are its subjects as ergo fix reads them: with the
	// exported declarations of a file of laws that only laws and tests use
	// read as helpers too (Package.LawHelpers).
	FixSubjects []LawSubject
	// FuncRewrite is the checked form of a top-level rewrite law over
	// functions (Decl.Equation; funcrewrite.go), nil for any other law or
	// one outside the rewrite's scope.
	FuncRewrite *FuncRewrite
	// FactPlan is the checked form of a derived value-tied fact or record
	// invariant law (`gives`, `keeps [when]`, record `where`; facts_laws.go),
	// nil for any user-written law.
	FactPlan *FactLawPlan

	// A transient projection of a checked claim rewrite, not kept on
	// the declaration. The checked binding holds its persisted inputs.
	rewriteClaim *LawProvider
	rewriteInfo  *Info
	rewriteRead  func(Type) Type

	file *fileInfo // the declaring file, selected while the law is checked
}

// FactLawKind classifies a derived value-tied fact law.
type FactLawKind uint8

const (
	FactLawGives  FactLawKind = iota + 1 // gives postcondition law
	FactLawKeeps                         // keeps preservation law
	FactLawRecord                        // record invariant constructor/boundary preservation law
)

// FactLawRecordArg specifies how one parameter of a derived fact law builds a
// record with construction authority/where via a constructor and boundaries.
type FactLawRecordArg struct {
	ParamIndex int
	Record     *TypeName
	Ctors      []*Func
	Boundaries []*Func
	StepCount  int
}

// FactLawPlan specifies how check, eval, and lower execute a derived fact law.
type FactLawPlan struct {
	Kind       FactLawKind
	Anchor     syntax.Node // original FactClause or TypeDecl node in source
	Fn         *Func       // target function (for gives/keeps) or nil (for record law)
	TArgs      []Type      // instantiated type arguments of Fn (when Fn is generic)
	Spec       FactSpec    // the gives or keeps clause (when Kind != FactLawRecord)
	Givens     []FactSpec  // precondition clauses of Fn
	Record     *TypeName   // record type (for FactLawRecord)
	Where      RecordWhereFact
	ArgBuild   []FactLawRecordArg // record parameters constructed via constructors+boundaries
	ExtraFree  int                // number of trailing quantified free/wildcard parameters
	Boundaries []*Func            // boundary functions exercised (for FactLawRecord)
}

// LawSlot is an operation type a law quantifies over (Law.Slots): its
// owner (Param -1) or its parameter Param.
type LawSlot struct {
	Param int
	Type  *Named
}

// LawRun is a law a package's test build reports (Package.LawRuns): the
// bindings of its slots that this package runs (laws.go, rule 7). A law
// of the package with no binding here, or one that does not run
// (Law.Unrun), has a LawRun with no bindings.
type LawRun struct {
	Law *Law
	// Bindings each hold one provider per slot of Law.Slots, in order. A
	// law with no slots that runs has one empty binding.
	Bindings [][]LawProvider
	// Contexts are the named contexts of this package that bind the
	// law's owner, each a run of its own (lawcontexts.go).
	Contexts []LawContext
}

// LawProvider is a provider bound to a law's slot (LawRun.Bindings). Unrun
// is why it does not run, "" when it does: its values have no generator.
//
// Ctor is the provider's constructor when its values have no generator
// and its package declares New<P> (laws.go, lawConstructor; fs4): each
// case calls it, with generated arguments, instead of generating a value.
//
// Slot is the operation type the provider converts to: the slot's type, or
// for a law of a generic operation type the instance its operations fix
// (Store[Job] for a provider of Store[T] whose Put takes a Job; laws.go,
// rule 7). Params are then the law's parameter types at that instance,
// one per parameter, for the owner's provider of such a law; nil
// otherwise.
//
// Ptr is a borrow provider (types.md, Laws 10): Type's operations take
// *Type, so *Type provides the slot and Type does not. The case's Type is
// built as any provider's is (by Ctor, or generated), and the run binds
// its address; Conv converts from *Type.
//
// Native is a provider whose constructor or operations call Go (README
// Gap 17): its build holds go.Foreign, which the test binary's law case holds and
// nothing else under a test does (types.md, Laws 10; owner q277). The
// native run builds it; the check-time evaluator, which runs no Go,
// reports the binding native, never passed.
type LawProvider struct {
	Native bool
	// Value lends the runner's fresh provider record to pointer operations.
	// It grants no implicit conversion to a user operation-type value.
	Value  bool
	Type   *Named
	Conv   Conversion
	Ctor   *Func
	Unrun  string
	Slot   *Named
	Params []Type
	Ptr    bool
	// Witnesses are, for a law of a generic operation type whose type
	// parameter operations constrain, the witness of each such parameter
	// at the provider's instance (lawWitnesses), in order.
	Witnesses []Witness

	// A constraint-only contract is not a value to build. The claim is the
	// written root, Slot is its projection to the law's declaring contract,
	// and At is the concrete type whose operations and values the law uses.
	Claim        *Named
	ClaimExpr    syntax.Expr
	At           *Named
	ClaimType    Type
	ClaimAt      Type
	ClaimHead    *Func
	LawTypeArgs  []Type
	ClaimSlot    *Named
	ClaimRewrite *FuncRewrite
	// ClaimCtor is the result-inferred constructor for concrete Self inputs.
	ClaimCtor       *Func
	ClaimCtorArgs   []Type
	ClaimCtorParams []Type
	// ClaimFeed is the one private input a named context must supply, plus one.
	ClaimFeed int

	// noGenerator marks a missing input to a generated case: a provider
	// it cannot build honestly, or a parameter with no generator.
	// reportUnfedProviders records the binding for LAW-UNFED.
	noGenerator bool
}

// A law is an Object, so Defs records its declaring name.
func (o *Law) name() string    { return o.Name }
func (o *Law) pos() syntax.Pos { return o.Decl.Name.Pos() }

// A type parameter is an Object, so Defs records its declaring name.
func (o *TypeParam) name() string    { return o.Name }
func (o *TypeParam) pos() syntax.Pos { return o.Pos }

// def records a declaring identifier (Info.Defs).
func (c *checker) def(id *syntax.Ident, o Object) {
	if s, ok := c.relSeeds[id]; ok {
		if v, ok := o.(*Var); ok {
			c.relHit[id] = true
			c.chargeOwned(id, v.Type, s)
		}
	}
	if c.silent == 0 && id != nil && id.Name != "_" && !c.synthetic[id] {
		c.pkg.Info.Defs[id] = o
	}
}

// callInfo is x's Calls entry, made on first use; under silent checking it
// is a scratch entry that Info never sees.
func (c *checker) callInfo(x *syntax.CallExpr) *Call {
	if c.silent > 0 {
		return &Call{}
	}
	call := c.pkg.Info.Calls[x]
	if call == nil {
		call = &Call{}
		c.pkg.Info.Calls[x] = call
	}
	return call
}

// recordCall fills x's Calls entry after its callee resolved: the kind,
// what it calls and the receiver of a dot call. The rows came from result.
func (c *checker) recordCall(x *syntax.CallExpr, fun operand) {
	call := c.callInfo(x)
	sel, _ := unparen(x.Fun).(*syntax.SelectorExpr)
	if ix, ok := unparen(x.Fun).(*syntax.IndexExpr); ok {
		sel, _ = unparen(ix.X).(*syntax.SelectorExpr)
	}
	recv := func() syntax.Expr {
		if sel == nil {
			return nil
		}
		if id, ok := sel.X.(*syntax.Ident); ok {
			if _, isPkg := c.pkg.Info.Uses[id].(*PkgName); isPkg {
				return nil // a qualified name pkg.f, not a dot call
			}
		}
		return sel.X
	}
	switch {
	case fun.mode == modeType:
		call.Kind, call.Type = CallConversion, fun.typ
	case fun.mode == modeBuiltin:
		call.Kind = builtinKind(fun.obj.(*Builtin))
		if b, _ := fun.obj.(*Builtin); b != nil && goErrorBuiltin(b) {
			call.Kind, call.Name, call.Type = CallGoError, b.Name, fun.targ
		}
	case fun.mode == modeCapFn:
		call.Kind, call.Op = CallProviderOp, fun.method
	case fun.fn != nil:
		call.Kind, call.Func, call.Recv = CallFunc, fun.fn, recv()
		if fun.mode == modeValue && len(fun.self) > 0 {
			// x binds every type parameter of f (D-D8); a call that
			// infers the rest records them all in callGeneric.
			call.TypeArgs = fullTypeArgs(fun.fn, fun.self, nil)
			c.recordInstance(x, fun.fn, call.TypeArgs)
		} else if inst := c.pkg.Info.Instances[unparen(x.Fun)]; fun.mode == modeValue && inst != nil {
			// (Max[int])(1): the parenthesised instance is a value whose
			// instantiation was recorded on its index expression; the call
			// calls that instance.
			call.TypeArgs = inst.TypeArgs
			c.pkg.Info.Instances[x] = inst
		}
	case fun.method != nil:
		call.Kind, call.Op, call.Recv = CallOp, fun.method, recv()
	default:
		call.Kind = CallFuncValue
	}
}

// recordWith records a with site, one With per operand frame, chained by
// Next in operand order: the operand's context, and the capabilities the
// block needed from it with their entries, which the block's charges found
// (withFrame), sorted by name. It reads nothing of the context's summary,
// so its work and its size are the block's. The sites are listed innermost
// operand first, each with the frames around it (withOwnership).
func (c *checker) recordWith(x *syntax.CallExpr, frames []*withFrame) {
	if c.silent > 0 {
		return
	}
	withs := make([]*With, len(frames))
	for i, f := range frames {
		w := &With{Value: f.value, Installs: f.installs}
		if f.context != nil {
			w.Contexts = []*Context{f.context}
		}
		if !f.unknown && len(f.caps) > 0 {
			order := make([]int, len(f.caps))
			keys := make([]capKey, len(f.caps))
			for i, cap := range f.caps {
				order[i] = i
				keys[i], _ = keyOf(cap)
			}
			sort.Slice(order, func(a, b int) bool { return keys[order[a]].compare(keys[order[b]]) < 0 })
			for _, i := range order {
				w.Discharged = append(w.Discharged, f.caps[i])
				if w.Contexts != nil {
					w.Entries = append(w.Entries, f.entries[i])
				}
			}
		}
		if i > 0 {
			withs[i-1].Next = w
		}
		withs[i] = w
		f.with = w
	}
	c.pkg.Info.Withs[x] = withs[0]
	c.callInfo(x).Kind = CallWith
	// Operand i's environment is the scope around its frame, a persistent
	// version shared, never copied (chargeRelease).
	for i := len(frames) - 1; i >= 0; i-- {
		c.withSites = append(c.withSites, withSite{x: x, operand: i, w: withs[i], file: c.cur, t: c.fn.t, outer: frames[i].outer})
	}
}

// Provider returns the entry that binds cap in a with of w, once replace
// and embedding are resolved (rows.md, Context 7), or nil when w binds no
// cap. It reads the context's summary, shared with every context that embeds w
// and every with of it (contextsum.go): a lookup reads at most the summary's
// height, O(log n) of the capabilities w reaches. Its conversion for cap is
// the one at cap's index in the entry's Caps.
func (w *Context) Provider(cap Type) *ContextEntry {
	k, ok := keyOf(cap)
	if !ok {
		return nil
	}
	if n := w.binds.node(k); n != nil {
		return n.entry
	}
	return nil
}

// EachProvider calls f on each capability w binds, by name, with the entry
// that binds it (Provider), until f returns false.
func (w *Context) EachProvider(f func(cap Type, e *ContextEntry) bool) {
	if w.binds == nil {
		return
	}
	if len(w.binds.extra) > 0 {
		// Only inline contexts have an overlay. Merge it with embedded
		// bindings in qualified-name order, suppressing overridden entries.
		var nodes []*capNode
		for _, n := range w.binds.extra {
			nodes = append(nodes, n)
		}
		var collect func(*capNode)
		collect = func(n *capNode) {
			if n == nil {
				return
			}
			collect(n.left)
			if w.binds.extra[n.key] == nil {
				nodes = append(nodes, n)
			}
			collect(n.right)
		}
		collect(w.binds.root)
		sort.Slice(nodes, func(i, j int) bool { return nodes[i].key.compare(nodes[j].key) < 0 })
		for _, n := range nodes {
			if !f(n.t, n.entry) {
				return
			}
		}
		return
	}
	var walk func(n *capNode) bool
	walk = func(n *capNode) bool {
		for n != nil {
			if !walk(n.left) || !f(n.t, n.entry) {
				return false
			}
			n = n.right
		}
		return true
	}
	walk(w.binds.root)
}

// finishInfo resolves the rows Info holds once every body is final, so no
// row variable remains (invariant 2), and without invalid, which is the
// check's mark of an unknown row and no failure a client can name
// (Row.unknown).
func (c *checker) finishInfo() {
	for _, x := range inSourceOrder(c, slices.Collect(maps.Keys(c.pkg.Info.Calls))) {
		call := c.pkg.Info.Calls[x]
		switch call.Kind {
		case CallFunc, CallFuncValue, CallOp, CallProviderOp, CallLawOp:
			call.StartsTask = c.running(c.pkg.Info.Types[x]) != nil
		}
		if call.Kind == CallFunc && releasesResult(call.Func) {
			if d, bad := c.dropOf(c.pkg.Info.Types[x]); d != nil && bad == nil {
				c.pkg.Info.ResultDrops[x] = d
			}
		}
		if call.Fails != nil {
			call.Fails = c.types.resolve(call.Fails).known(c.types)
		}
		if call.Needs != nil {
			call.Needs = c.types.resolve(call.Needs).known(c.types)
		}
	}
	for _, x := range inSourceOrder(c, slices.Collect(maps.Keys(c.pkg.Info.Literals))) {
		sig := c.pkg.Info.Literals[x]
		if sig.Errors.unknown(c.types) || sig.Uses.unknown(c.types) {
			s := *sig
			s.Errors, s.Uses = sig.Errors.known(c.types), sig.Uses.known(c.types)
			c.pkg.Info.Literals[x] = &s
		}
	}
	for p, name := range c.asNames {
		p.Var, _ = c.pkg.Info.Defs[name].(*Var)
	}
	// A function's type keeps its row variables (inference writes the
	// solution beside them); Info holds the solved rows (invariant 2).
	memo := map[Type]Type{}
	for _, x := range inSourceOrder(c, slices.Collect(maps.Keys(c.pkg.Info.Types))) {
		t := c.pkg.Info.Types[x]
		if r := c.finalType(t, memo); r != t {
			c.pkg.Info.Types[x] = r
		}
	}
}

// finalType is t with every row variable in a function type's rows
// replaced by its solution; t itself when it holds none. Named types are
// not entered: their bodies are declared, with written rows.
func (c *checker) finalType(t Type, memo map[Type]Type) Type {
	if r, ok := memo[t]; ok {
		return r
	}
	out := t
	switch t := t.(type) {
	case *Signature:
		if len(t.TParams) > 0 {
			break // a generic function's own type (an explicit instantiation's name)
		}
		s := *t
		changed := false
		s.Params = make([]*Var, len(t.Params))
		for i, p := range t.Params {
			s.Params[i] = p
			if pt := c.finalType(p.Type, memo); pt != p.Type {
				q := *p
				q.Type = pt
				s.Params[i] = &q
				changed = true
			}
		}
		s.Results = make([]Type, len(t.Results))
		for i, r := range t.Results {
			s.Results[i] = c.finalType(r, memo)
			changed = changed || s.Results[i] != r
		}
		if e := c.types.resolve(t.Errors).known(c.types); e != t.Errors {
			s.Errors, changed = e, true
		}
		if u := c.types.resolve(t.Uses).known(c.types); u != t.Uses {
			s.Uses, changed = u, true
		}
		if changed {
			out = &s
		}
	case *Slice:
		if e := c.finalType(t.Elem, memo); e != t.Elem {
			out = &Slice{Elem: e}
		}
	case *Array:
		if e := c.finalType(t.Elem, memo); e != t.Elem {
			out = &Array{Len: t.Len, Elem: e}
		}
	case *Pointer:
		if e := c.finalType(t.Elem, memo); e != t.Elem {
			out = &Pointer{Elem: e}
		}
	case *Map:
		k, e := c.finalType(t.Key, memo), c.finalType(t.Elem, memo)
		if k != t.Key || e != t.Elem {
			out = &Map{Key: k, Elem: e}
		}
	case *Tuple:
		ts := make([]Type, len(t.Types))
		changed := false
		for i, e := range t.Types {
			ts[i] = c.finalType(e, memo)
			changed = changed || ts[i] != e
		}
		if changed {
			out = &Tuple{Types: ts}
		}
	}
	memo[t] = out
	return out
}

// tail records a block-final expression statement whose value is the
// block's value (Info.Tails).
func (c *checker) tail(s syntax.Stmt, t Type) {
	if c.silent == 0 && t != nil && !isInvalid(t) {
		c.pkg.Info.Tails[s] = t
	}
}

// pattern records a pattern node (Info.Patterns) and returns it.
func (c *checker) pattern(x syntax.Expr, p *Pattern) *Pattern {
	if c.silent == 0 && x != nil {
		c.pkg.Info.Patterns[x] = p
	}
	return p
}

// asPattern records `core as name`: its Var is the binding, filled in by
// finishInfo once the arm has declared it.
func (c *checker) asPattern(x syntax.Expr, core *Pattern, name *syntax.Ident) *Pattern {
	p := c.pattern(x, &Pattern{Kind: PatAs, Elems: []*Pattern{core}})
	if c.silent == 0 {
		if c.asNames == nil {
			c.asNames = map[*Pattern]*syntax.Ident{}
		}
		c.asNames[p] = name
	}
	return p
}

// match records a match or catch (Info.Matches).
func (c *checker) match(n syntax.Node, m *Match) {
	if c.silent == 0 {
		c.pkg.Info.Matches[n] = m
	}
}

// loop records a for-in (Info.Loops).
func (c *checker) loop(s *syntax.RangeStmt, l *Loop) {
	if c.silent == 0 {
		c.pkg.Info.Loops[s] = l
	}
}

// implicit records at x the implicit conversion that assignability chose
// for an assignment (Info.Implicit): a variant or a row value into its
// union, or a value into an operation type with its operations' functions.
// An assignment that makes none records nothing.
func (c *checker) implicit(x syntax.Expr, a assignment) {
	if c.silent > 0 || x == nil || a.conv.Kind == 0 {
		return
	}
	c.pkg.Info.Implicit[x] = a.conv
}

// implicitElems records at x, a value of several elements that a
// multi-name let or a return of several results takes apart, the implicit
// conversion of each element (Info.ImplicitElems), when one of them makes
// one.
func (c *checker) implicitElems(x syntax.Expr, as []assignment) {
	if c.silent > 0 || x == nil {
		return
	}
	converts := false
	for _, a := range as {
		converts = converts || a.conv.Kind != 0
	}
	if !converts {
		return
	}
	convs := make([]Conversion, len(as))
	for i, a := range as {
		convs[i] = a.conv
	}
	c.pkg.Info.ImplicitElems[x] = convs
}

func isUnion(t Type) bool {
	_, ok := under0(t).(*Union)
	return ok
}

// isRowValue reports the type of a `case err:` binding, an anonymous union
// of error types (D-C3).
func isRowValue(t Type) bool {
	u, ok := t.(*Union)
	return ok && u.Row != nil
}
