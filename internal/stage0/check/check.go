package check

import (
	"fmt"
	"io/fs"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unicode"
	"unicode/utf8"
	"weak"

	"github.com/cevr/ergo/internal/stage0/stdlib"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// Importer resolves an import path to a checked package (Go types2's seam).
type Importer interface {
	Import(path string) (*Package, error)
}

// GoTrust is an Importer that names the module of the package it checks and
// whether the root module vouches for that module's Go (ergo.mod `trust`;
// docs/spec/interop.md, Trusted Go). The checker reads it from the
// importer a caller passes, never from the default std importer, so a
// package with no module is trusted by no one.
type GoTrust interface {
	TrustsGo() (module string, trusted bool)
}

// GoSource is an Importer that reads the Go source of the module's own Go
// packages: GoPackage returns the files of the package at the Go import
// path path, and whether path is a package of the module's own (go.mod
// beside ergo.mod). An extern of a trusted package binds a body there
// under the hidden-argument convention (moduleDoor; docs/spec/interop.md,
// Trusted Go 3). The checker parses the files and runs no Go tool.
type GoSource interface {
	GoPackage(path string) (fs.FS, bool)
}

// Diagnostic is a located checker diagnostic. Offset and Length are a UTF-8
// byte span into the source of the file at index File; Line and Column are
// 1-based, and Column counts bytes.
type Diagnostic struct {
	Code    string
	Message string
	File    int
	Offset  int
	Length  int
	Line    int
	Column  int
	// Fix is the clause edit of an S101 or S102 (clausefix.go)
	// (clausefix.go), or nil.
	Fix *ClauseFix
}

func (d Diagnostic) String() string {
	return fmt.Sprintf("%d:%d: %s %s", d.Line, d.Column, d.Code, d.Message)
}

// Check checks the parsed files of one package with the import path path.
// It returns the package and every diagnostic, sorted by file in the
// canonical order, then offset, length, code and message.
// A nil importer resolves the standard library only.
//
// The checker meets the files in their canonical order (canon.go: by
// name, then by content), not in the order of files, which it does not
// change. A diagnostic's File is the index of its file in files. Two
// files with the same non-empty Name are an internal compiler error.
func Check(path string, files []*syntax.File, imp Importer) (*Package, []Diagnostic) {
	return CheckTest(path, files, imp, nil)
}

// CheckTest is Check for a package whose loader gives it the role of under's
// test package (builders.go, rule 2; nil for none): its New<X> functions
// may build under's operation types. The role comes from the loader, which
// knows the package's import path whether it is the program's root
// (checked as main) or an import (TestedPath), so a package checks the
// same either way.
func CheckTest(path string, files []*syntax.File, imp Importer, under *Package) (*Package, []Diagnostic) {
	return CheckTestOptions(path, files, imp, under, Options{})
}

// CheckTestOptions is CheckTest in the modes opts selects (clausefix.go).
func CheckTestOptions(path string, files []*syntax.File, imp Importer, under *Package, opts Options) (*Package, []Diagnostic) {
	return check(path, files, imp, under, opts)
}

func check(path string, files []*syntax.File, imp Importer, under *Package, opts Options) (*Package, []Diagnostic) {
	var module string
	var trusted bool
	if g, ok := imp.(GoTrust); ok {
		module, trusted = g.TrustsGo()
	}
	if imp == nil {
		imp = Std
	}
	res := opts.expanded
	if res == nil {
		r := expandDerives(path, files, imp, opts) // derive.go
		res = &r
	}
	allFiles := files
	if len(res.GeneratedFiles) > 0 {
		allFiles = cloneFileList(files, res.GeneratedFiles)
	}
	order := canonicalFiles(allFiles)
	met := make([]*syntax.File, len(order))
	rank := make([]int, len(order))
	for i, k := range order {
		met[i] = allFiles[k]
		rank[k] = i
	}
	c := newChecker(path, imp, prelude().scope)
	c.opts = opts
	c.derive = res.Record
	c.deriveRes = *res
	c.pkg.module, c.pkg.trusted = module, trusted
	c.pkg.testOf = under
	c.placeLaws = lawPlacementReported || opts.PlaceLaws
	pkg := c.run(met)
	rewrite := len(c.mapSites) > 0 && !opts.mapsRewritten
	shapes := !opts.shapesWritten && c.writeShapes() // mapshape.go
	if rewrite || shapes {
		if rewrite {
			rewriteMapSites(c.mapSites, met)
			opts.mapsRewritten = true
		}
		// The forms of Maps with a provider are now calls of the table's
		// functions (mapprovider.go), and each provider with a normal
		// form has its derived function (mapshape.go): check the
		// rewritten package.
		opts.shapesWritten = true
		opts.expanded = res
		return check(path, files, imp, under, opts)
	}
	c.finishTypeBudget()
	for i, d := range c.diags {
		if d.File >= 0 && d.File < len(met) && isGeneratedFile(met[d.File], *res) && res.RemapDiag != nil {
			if origIdx, mapped, ok := res.RemapDiag(met[d.File], d); ok && origIdx >= 0 && origIdx < len(files) {
				mapped.File = rank[origIdx]
				c.diags[i] = mapped
			}
		}
	}
	for _, d := range res.Diags {
		if d.File >= 0 && d.File < len(files) {
			d.File = rank[d.File]
		}
		c.diags = append(c.diags, d)
	}
	if pkg != nil {
		pkg.Derive = res.Record
		if len(res.FileOrigins) > 0 {
			gen := make(map[*syntax.File]bool, len(res.FileOrigins))
			for gf := range res.FileOrigins {
				gen[gf] = true
			}
			pkg.generatedFiles = gen
		}
		if opts.Infer {
			pkg.Clauses = c.inferredClauses()
			for i := range pkg.Clauses {
				pkg.Clauses[i].File = order[pkg.Clauses[i].File]
			}
		}
	}
	// Every report has a current file (owner.go), so File is the index of
	// a file as met, its rank in the canonical order. Sort by it, so the
	// order of the list is a function of the sources (canon.go), and only
	// then map File to the caller's index.
	ds := c.sorted()
	if d, ok := externCNativeOnly(met); ok {
		ds = []Diagnostic{d} // extern.go: stage 0 is not the route of extern c
	}
	for i := range ds {
		ds[i].File = order[ds[i].File]
		if ds[i].Fix != nil {
			ds[i].Fix.File = ds[i].File
		}
	}
	return pkg, ds
}

// CheckSource parses and checks one source text as a package.
func CheckSource(src string) (*Package, []Diagnostic) {
	file, err := syntax.Parse(src)
	if err != nil {
		var e *syntax.Error
		if se, ok := err.(*syntax.Error); ok {
			e = se
			return nil, []Diagnostic{{Code: e.Code, Message: e.Message, Offset: e.Offset, Length: e.Length, Line: e.Line, Column: e.Column}}
		}
		return nil, []Diagnostic{{Code: CodeSyntax, Message: err.Error()}}
	}
	return Check("main", []*syntax.File{file}, nil)
}

type checker struct {
	// Set only while checking the canonical predeclared types.
	testAuthorities map[string]testAuthority
	opts            Options
	// inConstraint counts the constraint positions being resolved (a
	// bracket constraint, an implements clause, an include, a type-set
	// term): only there may a type with a type set be written (typExpr).
	inConstraint int
	// deferBounds counts the positions where an instance's bounds wait
	// (instantiateExprs): an implements clause, whose bound may be met by
	// the clause itself (`type Level int implements Ranked[Level]`;
	// checkImplementsClauses checks it, S106 at the clause), and a bracket
	// constraint, whose bound may name a parameter whose constraint is not
	// set yet (`[T Ranked[T]]`; checked once all are set, boundsUnmet).
	deferBounds int
	derive      *DeriveRecord      // the package's content-mapper derive record (derive.go)
	deriveRes   DeriveExpandResult // active inline derive expansion state
	// neverOrigins caches, per union origin, whether a variant holds a
	// Never (switchUnion.mayHoldNever; types.md, Never).
	neverOrigins map[*Union]bool
	// placeLaws reports S115 (lawplace.go, lawPlacementReported).
	placeLaws bool
	// closeOp is the release contract's operation name (closeName).
	closeOp string
	// caught is the call a catch being checked catches (handlers.go).
	caught   *caughtCall
	cover    tryCover // tries in operand position (cover.go)
	pkg      *Package
	core     *Package
	imp      Importer
	ownGo    *GoBindings // the Go packages of an importer that is no GoImporter
	universe *Scope      // the universe and the prelude
	files    []*fileInfo
	diags    []Diagnostic
	seen     map[string]bool
	silent   int
	shallow  int       // an alias's target is read with the Named types it names, bodies unread (aliasOf)
	tests    testState // tests and assert (tests.go)
	// relSeeds are the nodes whose owned value's release needs a
	// capability, found by a first check of the package; the second check
	// charges each where its frame is typed (releaseneeds.go). relHit
	// records the charged ones.
	relSeeds map[syntax.Node]relSeed
	relHit   map[syntax.Node]bool
	// wireNeeds are the codec functions reached whose needs row is
	// inferred, checked once the rows are final (wirecall.go).
	wireNeeds []wireNeed
	// lateEdges are, per function, the ParseX of this package with an
	// inferred needs row that its decodes reach; a second check orders
	// the bodies by them (wireEdges; wirecall.go).
	lateEdges, wireEdges map[*syntax.FuncDecl][]*syntax.FuncDecl
	// withNeeds are the with operands whose providers' release needs a
	// capability that no outer with provides and no written row holds,
	// found by the first check; withSeeds are the same, read by the
	// second check, which charges each where the with is typed, and
	// withHit records the charged ones (releaseneeds.go).
	withNeeds, withSeeds map[withOperand][]relCap
	withHit              map[withNeedKey]bool
	// refusedBinders holds the binders the reporting pass has already
	// refused by name (a pattern name that names a package object, a
	// prelude name), so the binder rules add no second diagnostic (D3).
	refusedBinders map[binderKey]bool
	// aliases are the resolved `import name path` specs, read by
	// checkImportAliases once every package-level name is declared (D-D7).
	aliases []importAlias
	// writeTarget is the assignment target lhs is typing, so a Map entry
	// there is a write (admitted) and anywhere else a read (S108; D2).
	writeTarget syntax.Expr
	// refusedMembers holds the class G members the reporting pass refused,
	// with which of their inferred rows (errors, capabilities) the body
	// exceeded, so a reference from a later component has those rows
	// unknown and the others as they are (groupRef, unknownSig).
	refusedMembers map[*Func][2]bool
	// inferredRefs holds each identifier the reference walk resolves to a
	// package function with an inferred row, which class G may refuse, so
	// a call typing skips is classified by the names it holds, typed or
	// not (namesRefused; C46).
	inferredRefs map[*syntax.Ident]*Func
	// dupNames holds the package names declared more than once (declare):
	// which declaration is kept depends on the order, so a decision that
	// reads the kept one is a follow-on of the duplicate (collectSelfFuncs).
	dupNames map[string]bool
	// pureArgs are the arguments of pure parameters (durable.go), which
	// checkPureArgs judges once the footprints are known.
	pureArgs []pureArg
	// dropped are the calls whose result a statement discards, which
	// checkDroppedResults judges once the footprints are known.
	dropped []droppedCall
	// raises memoizes raisesByName.
	raises map[*Func]bool
	// unassigned are the never-reassigned let mut locals, which
	// checkDroppedResults reports once the dropped calls are judged.
	unassigned []unassignedLocal
	// lawPreds are the invariant laws whose predicate checkLawPreds judges
	// pure once the footprints are known (machinelaw.go).
	lawPreds []*Law
	// fairs memoizes fairOf: each machine's fairness, its entries checked
	// once (machinelaw.go).
	fairs map[*TypeName]map[*TypeName]string
	// withSites are the with sites the reporting pass recorded, inner
	// before outer, for the context ownership pass (withown.go).
	withSites []withSite
	// contextValueSites are the conversions to Context[R] (contextvalues.go).
	contextValueSites []contextValueSite
	// contextOwners is the one index from an entry to the context that declares
	// it, shared by the ownership and footprint passes (withown.go).
	contextOwners contextOwners

	// cur is the file the running pass selected: a diagnostic is reported
	// in it, and its node must lie in it (owner.go). owners indexes each
	// node of the package's trees by its file, built at the first report;
	// origins maps each node the checker made to the node it was made from
	// (made, clone), so it lies in that node's file. cur is the semantic
	// context of a pass; owners and origins are where its nodes come from.
	cur     *fileInfo
	owners  map[syntax.Node]*fileInfo
	origins map[syntax.Node]syntax.Node
	// instance caches the instances of generic named types by their
	// interned id: (origin, type argument ids), looked up before building.
	instance map[int32]*Named
	lazyMu   *sync.Mutex
	// inferInstances and inferSubjects hold the instances and switch
	// subjects whose ids depend on an unbound row variable: the current
	// component's inference context, discarded when it is final (class F).
	inferInstances map[int32]*Named
	// includesExpanded is set once expandIncludes ran: a record resolved
	// later splices its includes in as it resolves (include.go).
	includesExpanded bool
	// declOps memoizes declaredOps of a resolved named type (implements.go).
	declOps       map[*Named][]*Named
	inferSubjects map[any]*switchUnion
	// settled marks the functions of a component that converged, whose
	// reporting pass reads the published solutions; widened records a
	// reporting pass that computed a wider row (an invariant the tests
	// assert).
	settled map[*Func]bool
	widened []string
	// refs holds each body's lexical references to package functions and
	// vars (refs.go, class H): the body graph's edges. valueRefs holds each
	// body's class G value uses, also lexical (refWalker).
	refs      map[any]map[any]bool
	valueRefs map[any]map[*Func][2]useSite
	// Class G (rows.go pinGroup): group holds the functions of the
	// component being checked. groupValue records which rows (errors,
	// capabilities) of each member with an inferred row have a value use
	// inside the component; such a row is pinned empty, and grew records
	// which of them its body exceeds.
	group      map[*Func]bool
	groupValue map[*Func][2]groupSite
	lits       []*litFrame // the literal frames being checked, innermost last
	// walkOps counts the steps that read a literal's kind (litTypeOf,
	// elemOf), the reference walk's and, on a refusal route, typing's,
	// which reads a literal's kind as the walk does: an operation count for the
	// linear-growth tests (round 17 M2).
	walkOps int
	// resMemo caches holdsResource, mayHoldResource and mayHoldAny (the
	// walk's modes) by interned type id; resSteps counts the walk's visits
	// (resource.go).
	resMemo [3]map[int32]bool
	// handleMemo caches holdsHandle by interned type id (handle.go).
	handleMemo map[int32]bool
	resSteps   int
	// ownSteps counts the ownership pass's work: nodes visited and state
	// slots copied or joined (ownership.go), for the growth guard.
	ownSteps int
	// providing is set while a provider is checked against its capability
	// (providerAssignability): R22 does not apply there.
	providing bool
	// capture, when not nil, lets the next assignability admit a provider
	// whose operations need go.Foreign or Ambient beyond the operation
	// type's row, and records which: the site that builds the provider is
	// charged them (captureForeign; README Gap 17; HOST-ROW). assignability
	// takes it and clears it, so no nested check inherits it.
	capture *captured
	// cellTypes memoizes cellType by origin; cellHolds memoizes holdsCell's
	// final answers; cellSites are the type arguments checkCells decides
	// (cells.go).
	cellTypes map[*Named]bool
	cellHolds map[int32]*Named
	cellSites []cellSite
	// cellSteps counts holdsCell's walk steps, the cost the tests bound;
	// cellBudget, set only by a test, stops the walk past that many steps
	// (cellWalk; CK-MAPGROW).
	cellSteps, cellBudget int
	// encodeLend is set while encode's writer operand, or decode's reader
	// operand, is converted to the Writer or the Reader: neither keeps
	// it, so a value that holds a cell may cross to it there (types.md,
	// Interface assignability 6).
	encodeLend bool
	// typeNamedFuncs are the functions that share a type's name: members
	// of their first parameter's type once it is known (Methods 3).
	typeNamedFuncs []*Func
	// hostCall is set while the arguments of a call of a Go function are
	// checked: R22 does not apply to a direct Go interface argument;
	// hostClauses supplies the independent takes/lent ownership policy.
	hostCall bool
	// resourceSites are the map keys and taken parameters A1's late pass
	// decides (resource.go); the seen sets keep one site per syntax node.
	resourceSites []resourceSite
	// ownMarkSites are the type arguments the late own-mark check decides
	// (resource.go, checkOwnMarks; types.md, Generics 9).
	ownMarkSites []ownMarkSite
	// ownershipSites are the places a value meets an operation type
	// without Close (R22): a type argument bound by one, and a conversion
	// in a generic body; ownershipSeen keeps one site per node and type
	// parameter (resource.go).
	ownershipSites []ownershipSite
	ownershipSeen  map[ownershipKey]bool
	ownSeen        map[*syntax.Field]bool // own parameter fields whose sites are recorded
	mapKeysSeen    map[syntax.Expr]bool
	// typeNodes are the expressions checked as types (a conversion's
	// callee, a composite literal's type): the Task use rule skips them.
	typeNodes map[syntax.Expr]bool
	// intoInvalid are the values assigned to a target of no type (a
	// refused field, result or let type): the refusal is reported there,
	// so the Task use rule adds nothing for them.
	intoInvalid map[syntax.Expr]bool
	// contexts meters the context summaries' work against the package's budget
	// (contextsum.go; nil when the package has no context).
	contexts *contextMeter
	// contextsDone is set once contextSummaries has run.
	contextsDone bool
	// contextLimit, set only by tests, replaces the budget of a package of
	// the given context size.
	contextLimit func(size int) int
	// withs meters the pushes of the with scopes against the package's
	// with budget (withBudget); withLimit, set only by tests, replaces that
	// budget for a package of the given source size. withRefused is the
	// first with operand whose push did not fit, in its file, reported
	// once at the end of the run (reportWithBudget).
	withs        *contextMeter
	withLimit    func(size int) int
	withRefused  *withRefusal
	hasTypeLimit bool
	typeLimitVal int
	// contextComp maps each named context to its embedding component (contextSummaries).
	contextComp map[*Context]*contextComp
	// contextBodies holds each context body's summary, decided once (contextSummaries,
	// finished by bodySummary).
	contextBodies map[*syntax.ContextBody]*bodySum
	// contextEntries holds the Info record of each named context's provider
	// entry, made once by the context pass (contextPass.own) and filled in when
	// the context's body is checked (contextBody).
	contextEntries map[*syntax.ContextEntry]*ContextEntry
	// nodeCheck replaces checkNode in converge for the synthetic oscillation
	// test (nil otherwise); convergeChecks counts converge's checks.
	nodeCheck      func(*bodyNode) bool
	convergeChecks int
	grew           map[*Func][2]bool
	// asNames holds each as pattern's binding name until finishInfo.
	asNames map[*Pattern]*syntax.Ident
	// nodeOrder is the source order of the package's nodes (sourceorder.go).
	nodeOrder map[syntax.Node]int
	// literals keeps isLiteral's answer for each operation it has seen.
	literals map[syntax.Expr]bool
	// callee is the selector a call is about to check as its callee: only
	// there does x.f reach a package function on x's type (196m rule 4).
	callee *syntax.SelectorExpr
	// calleeIndex is the index around callee, x.f[…](…), or nil: its
	// brackets are type arguments only when f has bracket type parameters
	// x does not bind (selfCall; round 8 review m1).
	calleeIndex *syntax.IndexExpr
	// elidedLit is the elided literal an array, slice or map literal is
	// about to check as an element or key, and elidedAs reads the type it
	// gives it as the reference walk reads it (elementValue, compositeLit),
	// only on a refusal route.
	elidedLit *syntax.CompositeLit
	elidedAs  func() litType
	// selfRes, set while resolveSelfCalls types the bodies with pending
	// calls x.f(…), receives what each such call resolves to: a 196m
	// function, or nil for another member (selector, selfCall).
	selfRes map[*syntax.SelectorExpr]*Func
	// selfFinal, set only by a test, receives the function each x.f(…) of
	// a 196m function resolves to in the reporting pass.
	selfFinal map[*syntax.SelectorExpr]*Func
	kinds     declKinds // solved bracket kinds of the package's generic types
	init      initDeps  // references of each package-level body (initialization order)
	// totalitySteps records each match or irrefutable-pattern proof reported
	// (not silent), in check order: the deterministic cost the tests bound.
	totalitySteps []int
	// usefulSteps records reachability steps (zero for irrefutable patterns).
	usefulSteps []int
	// totalityBudgets records each totality solver's budget (solverFor).
	totalityBudgets []int
	patternCosts    []patternCost // work and allocation receipts at the source boundary
	// bodyEdges counts the edges of the body graph: linear in the source
	// (round-3 M5), and bounded by a test.
	bodyEdges int
	// bodyNodes counts the bodies of the body graph; selfChecks counts the
	// body checks of settling and worklistSteps the bodies and edges the
	// worklists of settling and converge visit (round 8 review M1: linear).
	bodyNodes, selfChecks, worklistSteps int
	// workNodes counts the work of the body checks in syntax nodes: each
	// check of a body adds the body's size (bodySize), in every pass
	// (round 8 review M1: linear in the source, bounded by a test).
	workNodes int
	// settleOnly, set only by a test, is selfSettleOnly for one check.
	settleOnly bool
	// Typing's record of the callback frames it checks (round 8 review M2):
	// frameGen holds, for each function literal, trailing block and with
	// block, the body check that last typed it, frameInv and frameRef the
	// body check that last skipped it as invalid-diagnosed or as
	// refused-by-class-G (provisional.go), and bodyGen each body's latest
	// check (beginBodyCheck). A class G use the walk finds inside a frame
	// counts unless the frame is invalid-diagnosed in the body's latest
	// check (liveUses, reportedUses), so the walk never decides by itself
	// which callee is invalid. guardTrace, set only by a test, receives the
	// verdict liveUses first read for each frame and the check it read
	// (RefWalkProblems).
	frameGen       map[syntax.Node]int
	frameInv       map[syntax.Node]int
	frameRef       map[syntax.Node]int
	bodyGen        map[any]int
	curGen, genSeq int
	guardTrace     map[syntax.Node]frameVerdict
	// pinKept holds, for each body of the component being checked, the
	// class G uses inside callback frames that the pin counted
	// (pinGroup), which reportGroup filters with the reporting pass.
	pinKept map[any][]guardedUse
	// Undiagnosed reads (provisional.go; round 9 review M1): rowsOpen is
	// set while a cyclic component's rows are still being inferred,
	// undiagSeq counts the reads of an undiagnosed value, and stmtMark and
	// callMark are undiagSeq at the start of the current statement and call.
	rowsOpen                      int
	undiagSeq, stmtMark, callMark int
	// use is how the expression use.x, checked next, is used (tails.go,
	// exprAs): a with, try or catch reads it to know whether its value is
	// discarded (D-C1).
	use useAt
	// Row reads (provisional.go readRow; round 11 review): openRowSeq
	// counts the reads of a row that holds an unsolved variable of a
	// member of the component being checked.
	openRowSeq int
	// useGens, set only by a test, receives the body checks in which typing
	// resolved each identifier (RefWalkProblems: an independent witness
	// of which frames a check typed).
	useGens map[*syntax.Ident][]int
	// guardedRefs holds each body's class G uses inside callback frames
	// (refWalker.guarded), beside valueRefs.
	guardedRefs map[any][]guardedUse
	// variantOps counts the variant-index work that resolves type-switch
	// cases: a constructor inserted, a node visited, a type argument
	// compared, a wildcard candidate checked. Linear in the source
	// (round-5 M2, round-7 M4), and bounded by tests.
	variantOps int
	// instancesMade counts the generic instances created: a default-only
	// switch over generic unions creates none (round-6 M5), bounded by a
	// test.
	instancesMade int
	// inferOps counts the constraint-guard work of generic calls: linear
	// in each signature (round-8 M4), bounded by a test.
	inferOps int
	// types is the check's hash-consing table (intern.go): the one identity
	// for comparing, caching and indexing types. vindex holds the variant
	// index of each union this check switches on (variantindex.go).
	// subjects shares one switchUnion per union instance, so its caches are
	// built once per instance, not once per switch subject (round-9 M1).
	types    *typeTable
	vindex   map[*Union]*variantIndex
	subjects map[any]*switchUnion
	mono     monoState // the instantiation graph (instantiation cycles)

	// errorTypes are, by owner, the origin error types an error row of this
	// package names (owners.go), each with the first row element that names
	// it in source order; owner is the owner of the body being checked,
	// whose view decides what is an error type.
	errorTypes map[FactOwner]map[*Named]syntax.Expr
	owner      FactOwner
	funcs      []*Func // every package function and method, in source order
	vars       []*pkgVar
	machines   []*TypeName
	// entryState is, per machine entry, whether it is being checked or
	// done (machineentry.go).
	entryState map[machineEntryKey]int
	guarded    map[*Func]bool // steps of exported machines: rows written (export guard)

	// The reach graph for context cycles (rows.md, Context 5).
	reach     map[any]*reachNode
	providers map[*Named][]*Named // capability → provider types bound to it anywhere

	// variants holds the record each inline variant `Name{…}` of a union
	// declares (spec D-B1), and synthetic the identifiers the checker made
	// for those records' type parameters: they are not in the tree, so
	// Info.Defs does not list them.
	variants  map[*syntax.VariantSpec]*TypeName
	synthetic map[*syntax.Ident]bool
	// slotBounds caches slotBound by generic type (slotbound.go).
	slotBounds map[*Named][]string
	// pkgPatterns holds the package-level lets that bind several names
	// from one value (a pattern, or `let q, r = e`), each checked once.
	pkgPatterns map[*syntax.VarSpec]*pkgPattern
	// mapSites are the syntax forms of a Map with a provider that check
	// rewrites to the table's functions and checks again (mapprovider.go).
	mapSites []mapSite
	// mapInstances holds `Map[K, V]` read as the package's own Map (L6).
	mapInstances map[*syntax.MapType]*syntax.IndexExpr
	// refining is set while checkRefinements reports; refusedWheres are
	// the spans of the refused wheres of each file, inside which a later
	// pass reports nothing: the derived declarations repeat the where
	// (refine.go).
	refining      bool
	refusedWheres map[*fileInfo][][2]syntax.Pos
	// patternCalls are the matches calls of the derived ParseN and NWhere
	// of each refined type with a pattern (refine_pattern.go).
	patternCalls map[*syntax.CallExpr]*Matcher

	fn *funcCtx // the body being checked
}

type pkgVar struct {
	obj      *Var
	spec     *syntax.VarSpec
	idx      int
	file     *fileInfo
	done     bool // checked with diagnostics
	checking bool // being checked: a self-reference stops here
	// initCycle: the var is on a reported initialization cycle; its type
	// is invalid, so no use of it cascades (D3).
	initCycle bool
	// size is the initializer's syntax nodes (bodySize), once known.
	size int
	// name is the declaring identifier; group is set for a let that binds
	// several names from one value (its first member checks it for all).
	name  *syntax.Ident
	group *pkgPattern
}

// pkgPattern is a package-level let that binds several names from one
// value: `let (a, b) = e`, `let Order{Total: t} = e` or `let q, r = e`.
type pkgPattern struct {
	spec    *syntax.VarSpec
	members []*pkgVar
}

var nextID struct {
	sync.Mutex
	n int
}

func newID() int {
	nextID.Lock()
	defer nextID.Unlock()
	nextID.n++
	return nextID.n
}

func newChecker(path string, imp Importer, universe *Scope) *checker {
	pkg := &Package{Path: path, Scope: newScope(universe), Contexts: map[string]*Context{}, Info: newInfo()}
	c := &checker{
		pkg:            pkg,
		placeLaws:      lawPlacementReported,
		imp:            imp,
		universe:       universe,
		seen:           map[string]bool{},
		instance:       map[int32]*Named{},
		lazyMu:         new(sync.Mutex),
		types:          newTypeTable(),
		inferInstances: map[int32]*Named{},
		inferSubjects:  map[any]*switchUnion{},
		settled:        map[*Func]bool{},
		errorTypes:     map[FactOwner]map[*Named]syntax.Expr{},
		guarded:        map[*Func]bool{},
		reach:          map[any]*reachNode{},
		providers:      map[*Named][]*Named{},

		variants:    map[*syntax.VariantSpec]*TypeName{},
		synthetic:   map[*syntax.Ident]bool{},
		pkgPatterns: map[*syntax.VarSpec]*pkgPattern{},
		origins:     map[syntax.Node]syntax.Node{},

		refusedBinders: map[binderKey]bool{},
		refusedMembers: map[*Func][2]bool{},
		inferredRefs:   map[*syntax.Ident]*Func{},
		dupNames:       map[string]bool{},
	}
	c.types.c = c
	c.types.substRow = c.substRow
	return c
}

const (
	typeBudgetPerNode = 16
	typeBudgetFloor   = 1 << 16
)

// TypeLimit is the type budget of a package whose files hold nodes syntax nodes.
func TypeLimit(nodes int) int { return typeBudgetPerNode*nodes + typeBudgetFloor }

var (
	typeWorkMu  sync.Mutex
	typeWorkMap = map[weak.Pointer[Package]]int{}
)

func recordTypeWork(pkg *Package, work int) {
	if pkg == nil {
		return
	}
	wp := weak.Make(pkg)
	typeWorkMu.Lock()
	_, had := typeWorkMap[wp]
	typeWorkMap[wp] = work
	typeWorkMu.Unlock()
	if !had {
		runtime.AddCleanup(pkg, func(w weak.Pointer[Package]) {
			typeWorkMu.Lock()
			delete(typeWorkMap, w)
			typeWorkMu.Unlock()
		}, wp)
	}
}

// TypeWork returns the type table work spent by this package's own check;
// ok is false for a package not checked in this process (e.g. a snapshot).
func (p *Package) TypeWork() (work int, ok bool) {
	if p == nil {
		return 0, false
	}
	wp := weak.Make(p)
	typeWorkMu.Lock()
	work, ok = typeWorkMap[wp]
	typeWorkMu.Unlock()
	return work, ok
}

func (c *checker) replayTypeBudget() *Func {
	if len(c.funcs) == 0 {
		return c.types.refusedFn
	}
	savedTypes := c.types
	savedCur := c.cur
	savedFn := c.fn
	c.silent++
	defer func() {
		c.silent--
		c.types = savedTypes
		c.cur = savedCur
		c.fn = savedFn
	}()
	tmp := newTypeTable()
	tmp.c = c
	tmp.limit = savedTypes.limit
	tmp.limitSet = true
	tmp.work = savedTypes.preBodyWork
	tmp.substRow = c.substRow
	tmp.rowOf = c.namedRowOf
	c.types = tmp
	if tmp.work > tmp.limit {
		tmp.out = true
		return nil
	}
	for _, f := range c.funcs {
		if f.Decl == nil || f.Decl.Body == nil {
			continue
		}
		c.checkFuncBody(f)
		if tmp.out {
			return f
		}
	}
	return savedTypes.refusedFn
}

func (c *checker) finishTypeBudget() {
	if c == nil || c.types == nil {
		return
	}
	if c.pkg != nil {
		recordTypeWork(c.pkg, c.types.work)
	}
	if !c.types.out || c.types.reported {
		return
	}
	c.types.reported = true
	savedCur := c.cur
	c.types.reporting = true
	defer func() {
		c.types.reporting = false
		c.cur = savedCur
	}()
	refFn := c.replayTypeBudget()
	if refFn != nil && refFn.Decl != nil && refFn.Decl.Name != nil && refFn.file != nil {
		c.cur = refFn.file
		c.errorf(refFn.Decl.Name, CodeType, "the types of this package need more work than its type budget; the work passed it in function %s: split the function, or name the row it builds as a union and write that name (D16)", refFn.Name)
		return
	}
	fi := c.types.refusedCur
	if fi == nil && len(c.files) > 0 {
		fi = c.files[0]
	}
	if fi != nil && fi.syntax != nil {
		c.cur = fi
		var at syntax.Node = fi.syntax
		if len(fi.syntax.Decls) > 0 {
			at = fi.syntax.Decls[0]
		}
		c.errorf(at, CodeType, "the types of this package need more work than its type budget: split large types or declarations (D16)")
	}
}

// errorf reports a diagnostic at the node's span in the current file,
// which must hold the node (owner.go).
func (c *checker) errorf(n syntax.Node, code, format string, args ...any) {
	if c.silent > 0 || (c.types != nil && c.types.out && !c.types.reporting) {
		return
	}
	c.assertOwner(n, code, format, args)
	c.report(n.Pos(), n.End(), code, format, args...)
}

// errorIn reports a diagnostic at the span pos..end inside the node at (a
// keyword, a brace, the end of a block) in the current file, which must
// hold at (owner.go). The whole span lies inside at:
// at.Pos() <= pos <= end <= at.End(), both positions valid; an empty span
// (end == pos) marks the one place pos, which may be at's end.
func (c *checker) errorIn(at syntax.Node, pos, end syntax.Pos, code, format string, args ...any) {
	if c.silent > 0 || (c.types != nil && c.types.out && !c.types.reporting) {
		return
	}
	c.assertOwner(at, code, format, args)
	if !pos.IsValid() || !end.IsValid() || pos < at.Pos() || end < pos || end > at.End() {
		panic(fmt.Sprintf("check: internal compiler error: %s reported %s %q at %d..%d, outside its %T at %d..%d", reporter(), code, fmt.Sprintf(format, args...), pos, end, at, at.Pos(), at.End()))
	}
	c.report(pos, end, code, format, args...)
}

// report records a diagnostic at pos..end of the current file; errorf and
// errorIn are its only callers, so every report has passed the owner check.
func (c *checker) report(pos, end syntax.Pos, code, format string, args ...any) {
	d := Diagnostic{Code: code, Message: fmt.Sprintf(format, args...)}
	if !c.refining && c.cur != nil {
		for _, s := range c.refusedWheres[c.cur] {
			if pos >= s[0] && pos <= s[1] {
				return // the derived declarations of a refused where (refine.go)
			}
		}
	}
	if c.cur != nil {
		f := c.cur.syntax
		d.File = c.cur.index
		if pos.IsValid() {
			if int(pos) > len(f.Src) {
				pos = syntax.Pos(len(f.Src))
			}
			d.Offset = int(pos)
			d.Line, d.Column = f.Position(pos)
			length := 0
			if end.IsValid() && end > pos {
				length = int(end - pos)
			}
			// A span stays on its first line, so every surface underlines
			// the construct where the diagnostic is reported.
			if nl := strings.IndexByte(f.Src[pos:min(int(pos)+length, len(f.Src))], '\n'); nl >= 0 {
				length = nl
				// A construct that goes on past its first line is cut
				// before a comment that ends that line, and before the
				// blanks in front of it.
				i := sort.Search(len(f.Comments), func(i int) bool { return f.Comments[i].Pos() > pos })
				if i < len(f.Comments) && int(f.Comments[i].Pos()) < int(pos)+length {
					length = int(f.Comments[i].Pos() - pos)
				}
				for length > 0 && (f.Src[int(pos)+length-1] == ' ' || f.Src[int(pos)+length-1] == '\t') {
					length--
				}
			}
			for length > 0 && int(pos)+length < len(f.Src) && !utf8.RuneStart(f.Src[int(pos)+length]) {
				length++
			}
			d.Length = length
		}
	}
	key := fmt.Sprintf("%d:%d:%s:%s", d.File, d.Offset, d.Code, d.Message)
	if c.seen[key] {
		return
	}
	c.seen[key] = true
	c.diags = append(c.diags, d)
}

// sorted is the diagnostics sorted by file as met (the canonical order for
// Check, the given order for a std package), then offset, length, code and
// message: one total order of what a diagnostic shows. File must still be
// the index of the file as met.
func (c *checker) sorted() []Diagnostic {
	c.finishTypeBudget()
	out := append([]Diagnostic(nil), c.diags...)
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Offset != b.Offset {
			return a.Offset < b.Offset
		}
		if a.Length != b.Length {
			return a.Length < b.Length
		}
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Message < b.Message
	})
	return out
}

func isExported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}

// ---------------------------------------------------------------- universe

// universeState is the universe a process builds once (universe).
type universeState struct {
	sync.Once
	scope     *Scope
	errorName *TypeName
	goPkg     *Package
	ref       *Named // go.Ref
	any       *Named // go.Any
}

var universeOnce universeState

// universe is the predeclared block: the basic types, the constraints
// lent, comparable and the codec one, true,
// false and len, the one built-in function (the v1 language, fourth round, item 2;
// removedBuiltins names the Ergo form of each Go built-in it drops), and
// with, the construct (grammar.md, Reserved names 2).
func universe() *Scope {
	universeOnce.Do(func() {
		s := newScope(nil)
		u := &Package{Path: "", Name: "", Scope: s}
		basic := func(name string, k BasicKind) {
			s.insert(name, &TypeName{Name: name, Pkg: u, Type: Typ[k], id: newID()})
		}
		// `any` is not predeclared (D-E2): it is an unknown name.
		for _, k := range []BasicKind{Bool, String, Int, Int8, Int16, Int32, Int64, Uint, Uint8, Uint16, Uint32, Uint64, Uintptr, Float32, Float64, Complex64, Complex128, Duration} {
			basic(Typ[k].Name, k)
		}
		basic("byte", Uint8)
		basic("rune", Int32)
		// The predeclared constraints (D-E1): each names a type set.
		// ordered and number are the prelude's type sets (prelude.ergo).
		for _, set := range []TypeSet{SetWire, SetComparable} {
			s.insert(set.String(), &TypeName{Name: set.String(), Pkg: u, Type: &Interface{Set: set}, id: newID()})
		}
		errName := &TypeName{Name: "error", Pkg: u, id: newID()}
		errName.Type = &Named{Obj: errName, under: &Interface{}, state: 2}
		universeOnce.errorName = errName
		s.insert("error", errName)
		s.insert("true", &Const{Name: "true", Type: Typ[Bool], Val: true})
		s.insert("false", &Const{Name: "false", Type: Typ[Bool], Val: false})
		for _, name := range []string{"len", "hash", "with", "encode", "decode", "embedded", WiredName} {
			s.insert(name, &Builtin{Name: name})
		}
		// go.Foreign (a capability) and go.Error (an error type) are
		// predeclared for extern go bindings (grammar.md, Declarations 3).
		// go.Error { Text string } is the failure of a Go call whose last
		// result is an error; it keeps Go's error (IG5, goerror.go).
		goPkg := &Package{Path: "go", Name: "go", Scope: newScope(nil), qualify: true}
		foreign := &TypeName{Name: "Foreign", Pkg: goPkg, id: newID()}
		foreign.Type = &Named{Obj: foreign, under: &Interface{}, state: 2, foreign: true}
		goErr := &TypeName{Name: "Error", Pkg: goPkg, id: newID()}
		goErr.Type = &Named{Obj: goErr, under: &Struct{Fields: []*Field{{Name: "Text", Type: Typ[String]}}}, state: 2}
		goPkg.Scope.insert("Foreign", foreign)
		goPkg.Scope.insert("Error", goErr)
		// go.Is and go.As read a go.Error's native chain (IG5, goerror.go).
		goPkg.Scope.insert("Is", &Builtin{Name: "go.Is"})
		goPkg.Scope.insert("As", &Builtin{Name: "go.As"})
		// go.New[T]() is Go's new(T), held as a go.Ref[T] (GBX1, gonew.go).
		goPkg.Scope.insert("New", &Builtin{Name: "go.New"})
		// go.Zero[T]() is Go's zero T, the base a Go struct literal
		// spreads from (GBX5b, gonew.go).
		goPkg.Scope.insert("Zero", &Builtin{Name: "go.Zero"})
		// go.Ref[T] is a Go pointer that is stored, returned or held in a
		// collection: an opaque handle, never nil (owner q32, q38;
		// docs/spec/interop.md). Ergo's own *T stays a borrow.
		ref := &TypeName{Name: "Ref", Pkg: goPkg, id: newID()}
		// Declared go.Ref[T own]: its T admits a resource by the mark, as a
		// user type's does (types.md, Generics 9; GEN9-GENERAL).
		refT := &TypeParam{Name: "T", Own: true, id: newID()}
		ref.Type = &Named{Obj: ref, TParams: []*TypeParam{refT}, under: &Pointer{Elem: refT}, state: 2}
		goPkg.Scope.insert("Ref", ref)
		universeOnce.ref = ref.Type.(*Named)
		// go.Any is Go's empty interface at the import go boundary (GB2;
		// docs/spec/interop.md, Type mapping): a value with a Go form goes
		// in (goany.go), and only go.As[T] takes one out. Ergo has no any:
		// no operator, match or Ergo record field takes a go.Any.
		anyName := &TypeName{Name: "Any", Pkg: goPkg, id: newID()}
		anyName.Type = &Named{Obj: anyName, under: &Interface{}, state: 2}
		goPkg.Scope.insert("Any", anyName)
		universeOnce.any = anyName.Type.(*Named)
		universeOnce.goPkg = goPkg
		s.insert("go", &PkgName{Name: "go", Pkg: goPkg, used: true})
		universeOnce.scope = s
	})
	return universeOnce.scope
}

// ---------------------------------------------------------------- prelude and std

type preludeResult struct {
	scope *Scope
	pkg   *Package
	core  *Package
	// ops are the prelude's exported operations, which are in no scope.
	ops   map[string]*Func
	diags []Diagnostic
}

// preludeState is the prelude a process checks once (prelude).
type preludeState struct {
	sync.Once
	done atomic.Bool
	r    preludeResult
}

var preludeOnce preludeState

// preludeImp is the importer that checked the prelude's bootstrap packages
// (isBootstrapStd) from source, or nil. The prelude is one per process, so
// they are too: another importer takes them from it, or its packages would
// meet the prelude's types as distinct ones (option.Option[T] and the
// prelude's Option[T]) and core's ergo:alias re-exports would stay
// unresolved.
var preludeImp *stdImporter

// prelude checks the embedded prelude once per process. Its exported
// declarations form the scope above the universe for every other package.
func prelude() preludeResult {
	preludeOnce.Do(func() {
		u := universe()
		imp := Std.(*stdImporter)
		preludeImp = imp
		optPkg, err := imp.importPreludeDep("option")
		if err != nil {
			panic("check: std option does not check: " + err.Error())
		}
		colPkg, err := imp.importPreludeDep("collections")
		if err != nil {
			panic("check: std collections does not check: " + err.Error())
		}
		corePkg, err := imp.importPreludeDep("core")
		if err != nil {
			panic("check: std core does not check: " + err.Error())
		}
		parent := newScope(u)
		reexports := make([]Object, 0, 4)
		for _, tn := range optPkg.Types {
			if isExported(tn.Name) {
				parent.insert(tn.Name, tn)
				reexports = append(reexports, tn)
			}
		}
		if o := colPkg.Scope.names["Seq"]; o != nil {
			parent.insert("Seq", o)
			reexports = append(reexports, o)
		}
		var files []*syntax.File
		for _, name := range sortedKeys(stdlib.Prelude()) {
			f, err := syntax.Parse(stdlib.Prelude()[name])
			if err != nil {
				panic("check: the prelude does not parse: " + err.Error())
			}
			f.Name = name // the embedded name, which the lowering reports (Files)
			if name == builtinFileName {
				builtinFile = f // the built-in receiver operations (builtin.ergo)
			}
			files = append(files, f)
		}
		if builtinFile == nil {
			panic("check: the prelude has no " + builtinFileName)
		}
		c := newChecker(stdlib.PreludePath, nil, parent)
		c.core = corePkg
		c.pkg.std = true
		c.pkg.trusted = true // the toolchain vouches for what it ships
		c.pkg.module = StdModule
		c.testAuthorities = map[string]testAuthority{
			"TestAmbient":  testAuthorityAmbient,
			"TestLoopback": testAuthorityLoopback,
		}
		pkg := c.run(files)
		c.finishTypeBudget()
		pkg.qualify = false
		// Install the language call forms once, on the canonical
		// declarations. The lowering only sees the resulting action.
		if f, ok := pkg.Scope.names["Unreachable"].(*Func); ok {
			f.primitive = PrimitiveDefect
		}
		if f, ok := pkg.Scope.names["InForce"].(*Func); ok {
			f.primitive = PrimitiveCaptureContext
		}
		scope := newScope(u)
		for _, o := range reexports {
			name := o.name()
			pkg.Scope.insert(name, o)
			scope.insert(name, o)
		}
		for name, target := range corePkg.pendingAliases {
			if orig, ok := pkg.Scope.names[target].(*TypeName); ok {
				corePkg.Scope.names[name] = orig
			}
		}
		for _, fi := range corePkg.files {
			for _, d := range fi.syntax.Decls {
				td, ok := d.(*syntax.TypeDecl)
				if !ok || td.Name == nil {
					continue
				}
				if target, ok := corePkg.pendingAliases[td.Name.Name]; ok {
					if orig, ok := pkg.Scope.names[target].(*TypeName); ok {
						corePkg.Info.Defs[td.Name] = orig
					}
				}
			}
		}
		corePkg.pendingAliases = nil
		coll := map[Object]bool{}
		for _, f := range pkg.builtinFuncs {
			coll[f] = true
		}
		ops := map[string]*Func{}
		for name, o := range pkg.Scope.names {
			if tn, isType := o.(*TypeName); !isExported(name) && (!isType || !typeSetOnly(tn.Type)) {
				// The prelude's type sets, ordered and number, are in
				// scope with their lowercase names, as comparable is: a
				// constraint is spelled like the universe's names. The
				// rule reads the declaration's shape, never its name.
				continue
			}
			// An operation is reached by x.f(…), not a name in scope: a
			// function on slices or Maps (D-D8) or on a type the prelude
			// declares (196m, as Sleep on LiveScheduler). A program may
			// declare a function of its name (the decided preview's func
			// Get on a local type; a program's own Scheduler provider's
			// Sleep).
			if f, ok := o.(*Func); ok && (coll[o] || f.owner != nil) {
				ops[name] = f
				continue
			}
			scope.insert(name, o)
		}
		preludeOnce.r = preludeResult{scope: scope, pkg: pkg, core: corePkg, ops: ops, diags: c.sorted()}
		preludeOnce.done.Store(true)
	})
	return preludeOnce.r
}

// PreludeDiagnostics returns the prelude's own diagnostics (none when the
// embedded source is valid; a test pins it).
func PreludeDiagnostics() []Diagnostic { return prelude().diags }

// PreludePackage is the checked prelude, as every package sees it: the
// root a test build of the prelude's own laws lowers (stage0front.CheckStd,
// NIH-75), since no import names it.
func PreludePackage() *Package { return prelude().pkg }

// stdImporter imports the embedded standard library, checking each package
// once per process. A std package may import another (io imports strings),
// so the lock guards only the table: each package is checked inside its own
// sync.Once, which a nested import of another path does not hold. The std
// has no import cycle (a cycle would wait on its own Once; TestStdImportsAreAcyclic).
//
// With an installed snapshot (InstallBase; snapshot.InstallStd), a
// package's first import decodes it from the snapshot instead.
type stdImporter struct {
	mu      sync.Mutex
	entries map[string]*stdEntry
	work    Work // guarded by mu
	snap    SnapshotSource
	// order lists the std packages in the order they became available
	// (checked or decoded), so each follows its imports (ExportStd).
	order []string
	ready map[string]bool
	// sources reads a package's files; nil reads the embedded std
	// (stdlib.Package). A test gives a library of its own.
	sources func(path string) (map[string]string, bool)
	noCount int // guarded by mu: prelude bootstrap loads do not inflate program Work
	// affected, when non-nil, limits local source checking to overridden std
	// packages and their dependents, delegating unaffected packages to Std.
	affected map[string]bool
}

// stdEntry is one std package, checked once.
type stdEntry struct {
	once sync.Once
	pkg  *Package
	err  error
}

// Std is the importer of the embedded standard library (std).
//
// Import may be called from several goroutines (each package is checked
// or decoded once), but the checker is single-use-at-a-time: the packages
// Std hands out are shared by every check, and a check completes their
// lazy parts (a host binding's declarations, the underlying type of an
// instance a std package wrote) on first read, so two checks must not run
// at once. Nothing in the product checks concurrently (ergo dev serializes
// its requests).
var Std Importer = newStdImporter()

func newStdImporter() *stdImporter {
	return &stdImporter{entries: map[string]*stdEntry{}, ready: map[string]bool{}}
}

// isBootstrapStd reports a low-level std package checked above the
// universe before the transitional prelude scope (core -> option ->
// collections).
func isBootstrapStd(path string) bool {
	return path == "collections" || path == "option" || path == "core"
}

func (s *stdImporter) importPreludeDep(path string) (*Package, error) {
	s.mu.Lock()
	s.noCount++
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.noCount--
		s.mu.Unlock()
	}()
	return s.Import(path)
}

func (s *stdImporter) Import(path string) (*Package, error) {
	if s.affected != nil && !s.affected[path] {
		return Std.Import(path)
	}
	if p := preludeImp; p != nil && p != s && s.affected == nil && isBootstrapStd(path) && preludeOnce.done.Load() {
		return p.Import(path)
	}
	s.mu.Lock()
	e := s.entries[path]
	if e == nil {
		e = &stdEntry{}
		s.entries[path] = e
	}
	snap := s.snap
	s.mu.Unlock()
	e.once.Do(func() {
		if snap != nil {
			if pkg, ok := snap.Load(path, s.decoded); ok {
				e.pkg = pkg
				return
			}
		}
		e.pkg, e.err = s.load(path)
		if e.err == nil {
			s.available(path)
		}
	})
	return e.pkg, e.err
}

// available records that the package at path is checked or decoded; a
// path that failed to load is neither, and StdSnapshotNow reads this order.
func (s *stdImporter) available(path string) {
	s.mu.Lock()
	if !s.ready[path] {
		s.ready[path] = true
		s.order = append(s.order, path)
	}
	s.mu.Unlock()
}

// decoded counts a package segment decoded from the snapshot; its Load
// calls it under the snapshot's lock, for each segment in import order.
// The snapshot does not carry the std mark: a std segment's package is
// std, as load marks a std package it checks, and a module segment's is
// not.
func (s *stdImporter) decoded(path string, pkg *Package) {
	s.mu.Lock()
	module := strings.Contains(path, "\x00") // ModuleSegment
	if module {
		s.work.ModulePackagesDecoded++
	} else if !isBootstrapStd(path) {
		// A prelude bootstrap package is checked above the universe and is
		// not program work (importPreludeDep): the base carries it, so its
		// import decodes a segment without counting one.
		s.work.StdPackagesDecoded++
	}
	s.mu.Unlock()
	if !module {
		pkg.std = true
		s.available(path)
	}
}

// installPrelude makes the prelude a decoded snapshot's base holds this
// process's prelude, marked std as the checked one is (prelude).
func installPrelude(r preludeResult) {
	preludeOnce.Do(func() {
		for _, o := range r.scope.names {
			if tn, ok := o.(*TypeName); ok && tn.Pkg != nil {
				tn.Pkg.std = true
			}
		}
		if r.core != nil {
			r.core.std = true
		}
		r.pkg.std = true
		preludeOnce.r = r
		preludeOnce.done.Store(true)
	})
}

// importAll imports every package the embedded std holds, in path order,
// so a snapshot of std has them all (StdSnapshotNow).
func (s *stdImporter) importAll() error {
	for _, path := range stdlib.Packages() {
		if _, err := s.Import(path); err != nil {
			return err
		}
	}
	return nil
}

// Work counts the std work an importer did (CHK1, CHK1b): the std package
// files it parsed and the std packages it checked from source, and the std
// packages it decoded from an installed snapshot, and the bytes it read
// from that snapshot (CHK1c). The prelude is not counted. A check's work
// must grow with the std packages it imports, not with the std (the
// counted check budget, TestCheckWorkGrowsWithImports and
// TestStdDecodeGrowsWithImports); it counts work, never time.
// ModulePackagesDecoded counts the packages of required modules decoded
// from the snapshot (InstalledPackage, NP5).
type Work struct {
	StdFilesParsed        int64
	StdPackagesChecked    int64
	StdPackagesDecoded    int64
	StdSnapshotBytesRead  int64
	ModulePackagesDecoded int64
}

// WorkDone returns the Work of the Std importer in this process so far.
func WorkDone() Work { return Std.(*stdImporter).done() }

func (s *stdImporter) done() Work {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.work
	if s.snap != nil {
		w.StdSnapshotBytesRead = s.snap.BytesRead()
	}
	return w
}

// count adds files parsed and packages checked to s's Work.
func (s *stdImporter) count(files, packages int64) {
	s.mu.Lock()
	if s.noCount == 0 {
		s.work.StdFilesParsed += files
		s.work.StdPackagesChecked += packages
	}
	s.mu.Unlock()
}

// IsTestFileName reports whether a std package file named name is a test
// file: an import checks a package's build files and skips its test files.
func IsTestFileName(name string) bool { return isTestFileName(name) }

// load checks the std package at path.
func (s *stdImporter) load(path string) (*Package, error) {
	read := s.sources
	if read == nil {
		read = stdlib.Package
	}
	sources, ok := read(path)
	if !ok {
		return nil, fmt.Errorf("no package %q", path)
	}
	// A package imported is its build: its test files (testonly.go) are
	// read only when the package itself is under test, by its loader.
	build := make(map[string]string, len(sources))
	for name, text := range sources {
		if !isTestFileName(name) {
			build[name] = text
		}
	}
	sources = build
	s.count(int64(len(sources)), 1)
	var files []*syntax.File
	names := sortedKeys(sources)
	texts := make([]string, len(names))
	for i, name := range names {
		texts[i] = sources[name]
	}
	parsed, errs := syntax.ParseFiles(texts)
	for i, name := range names {
		f, err := parsed[i], errs[i]
		if err != nil {
			return nil, fmt.Errorf("std package %q does not parse: %v", path, err)
		}
		f.Name = name // the embedded name, which the lowering reports (Files)
		files = append(files, f)
	}
	parent := universe()
	if !isBootstrapStd(path) {
		parent = prelude().scope
	}
	c := newChecker(path, s, parent)
	c.pkg.std = true
	c.pkg.trusted = true     // the toolchain vouches for what it ships
	c.pkg.module = StdModule // its laws are judged over std as one module (lawmodule.go)
	c.pkg.testOf = s.testOf(path)
	pkg := c.run(files)
	c.finishTypeBudget()
	var err error
	if len(c.diags) > 0 {
		// The importer says why, with the first diagnostic and its file, so
		// the import does not read as an unknown package (TM: actor's
		// "unknown package tasks" hid tasks' S101).
		d := c.sorted()[0]
		at := ""
		if d.File >= 0 && d.File < len(files) {
			at = files[d.File].Name + ":"
		}
		err = &ImportError{Path: path, Reason: fmt.Sprintf("%s%s", at, d), Broken: true}
	}
	return pkg, err
}

// StdOverlay is an opaque stdlib overlay importer constructed only by
// StdOverlayImporter.
type StdOverlay struct {
	imp *stdImporter
}

// Import delegates to the overlaid std importer.
func (o *StdOverlay) Import(path string) (*Package, error) {
	if o == nil || o.imp == nil {
		return Std.Import(path)
	}
	return o.imp.Import(path)
}

// StdOverrideProvider is implemented by loaders that carry an explicit
// StdOverlay for in-memory stdlib mutations (e.g. ergo test --mutants).
type StdOverrideProvider interface {
	StdOverride() *StdOverlay
}

// StdOverlayImporter returns a StdOverlay that checks std packages in
// overrides (and any std package that transitively imports one) from source
// with the replacement file texts, delegating unaffected std packages to Std
// so every unaffected std package keeps its exact identity.
func StdOverlayImporter(overrides map[string]map[string]string) *StdOverlay {
	if len(overrides) == 0 {
		return nil
	}
	affected := map[string]bool{}
	for path := range overrides {
		affected[path] = true
	}
	all := stdlib.Packages()
	changed := true
	for changed {
		changed = false
		for _, p := range all {
			if affected[p] {
				continue
			}
			srcs, ok := stdlib.Package(p)
			if !ok {
				continue
			}
			for _, text := range srcs {
				for dep := range affected {
					if strings.Contains(text, "import "+dep+"\n") || strings.Contains(text, "import "+dep+" ") || strings.Contains(text, "import "+dep+"\r") {
						affected[p] = true
						changed = true
						break
					}
				}
				if affected[p] {
					break
				}
			}
		}
	}
	s := newStdImporter()
	s.affected = affected
	s.sources = func(path string) (map[string]string, bool) {
		base, ok := stdlib.Package(path)
		if !ok {
			return nil, false
		}
		if ov := overrides[path]; len(ov) > 0 {
			merged := make(map[string]string, len(base))
			for k, v := range base {
				merged[k] = v
			}
			for k, v := range ov {
				merged[k] = v
			}
			return merged, true
		}
		return base, true
	}
	return &StdOverlay{imp: s}
}

// StdFixture checks files as the std package at path, as Std checks an
// embedded one, with Std for its imports: the package is std, so its
// externs may bind runtime/v1 and its types may name runtime/v1 Go types.
// It serves tests of std bindings that need a std package the embedded
// library does not have (lower's TestStdRecordsKeyedByPackage). The
// compiler never calls it, and no Ergo source can reach it.
func StdFixture(path string, files []*syntax.File) (*Package, []Diagnostic) {
	c := newChecker(path, Std, prelude().scope)
	c.pkg.std = true
	c.pkg.trusted = true
	c.pkg.module = StdModule
	c.pkg.testOf = Std.(*stdImporter).testOf(path)
	pkg := c.run(files)
	c.finishTypeBudget()
	return pkg, c.sorted()
}

// testOf is the std package whose test package is at path (fstest's fs),
// or nil (TestedPath).
func (s *stdImporter) testOf(path string) *Package {
	base, ok := TestedPath(path)
	if !ok {
		return nil
	}
	if _, isStd := stdlib.Package(base); !isStd {
		return nil
	}
	under, err := s.Import(base)
	if err != nil {
		return nil
	}
	return under
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
