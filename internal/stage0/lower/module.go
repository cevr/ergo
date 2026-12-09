package lower

import (
	"fmt"
	"go/constant"
	"go/format"
	"go/token"
	"maps"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	runtimefiles "github.com/cevr/ergo/runtime"
	v1 "github.com/cevr/ergo/runtime/v1"
)

// The emitted module. Its main package is at the root. The runtime package
// keeps its import path, github.com/cevr/ergo/runtime/v1, through a replace
// of the compiler's module path by the ergo directory, which holds a copy of
// the runtime's source: so an extern go target names the Go package that
// implements it, the module needs no download and no go.sum, and the build
// key covers the runtime's exact bytes.
const (
	programModule = v1.ProgramModule
	runtimeModule = "github.com/cevr/ergo"
	runtimeDir    = "ergo"
	runtimeImport = runtimeModule + "/runtime/v1"
	taskImport    = runtimeModule + "/runtime/rt"
	// hostFSImport is the toolchain's plain Go package that os's Stat,
	// Lstat and ReadDir are bound to (HOST-ROW-3; gobind.ValueResults):
	// an import go package of the runtime's module, copied with it.
	hostFSImport = runtimeModule + "/runtime/v1/hostfs"
	goVersion    = "1.27"
)

// File is one file of the emitted Go module, at a slash-separated path
// relative to the module's root.
type File struct {
	Path string
	Data []byte
}

// Runtime returns the runtime files every emitted module holds, besides
// go.mod and main.go: the runtime module's go.mod and the source of
// runtime/v1 and of runtime/rt, which it imports, and of runtime/explore,
// which a test build's reachability laws call (machinelaws.go). The lowered main runs
// under v1.Main, whose defect report names Ergo call sites.
func Runtime() []File {
	files := []File{{Path: runtimeDir + "/go.mod", Data: []byte("module " + runtimeModule + "\n\ngo " + goVersion + "\n")}}
	// Every leaf of runtime/v1 is copied with it: a program imports only
	// the leaves it calls (rtRef), and the Go linker reads only imported
	// packages, so a leaf it does not import costs it no byte. The gofmt
	// and hostwalk leaves (v1.HostText, v1.HostWalk) are copied as well,
	// and hostfs, an import go package of the runtime's module.
	pkgs := []string{"runtime/v1", "runtime/explore", "runtime/testgen"}
	for _, leaf := range v1.Leaves {
		pkgs = append(pkgs, "runtime/v1/"+leaf)
	}
	pkgs = append(pkgs, strings.TrimPrefix(v1.HostText, runtimefiles.Module+"/"), strings.TrimPrefix(v1.HostWalk, runtimefiles.Module+"/"), strings.TrimPrefix(hostFSImport, runtimefiles.Module+"/"))
	src, err := runtimefiles.Files(pkgs...)
	if err != nil {
		panic("lower: the runtime source is not embedded: " + err.Error())
	}
	for _, f := range src {
		files = append(files, File{Path: path.Join(runtimeDir, f.Path), Data: f.Data})
	}
	return files
}

// moduleFiles are the emitted module's files: go.mod, go.sum when the
// program has one, and main.go.
func moduleFiles(m GoModule, code []byte) []File {
	files := []File{{Path: "go.mod", Data: goModFile(m)}}
	if m.Sum != "" {
		files = append(files, File{Path: "go.sum", Data: []byte(m.Sum)})
	}
	return append(files, File{Path: "main.go", Data: code})
}

// Refusal is a checked program that this lowering cannot lower yet: a form
// whose checker stage has not landed, or an extern with no Go body. It is
// located at the source construct, and names its owner.
type Refusal struct {
	// Source indexes the program's sources: the root unit's Sources, then
	// each import's, in Unit.Imports order. Path is that source's path.
	Source       int
	Path         string
	Offset       int // byte offset into the source
	Line, Column int // 1-based; the column counts bytes
	Message      string
}

// Refused is the error of a lowering that met refusals. Nothing is emitted.
type Refused struct{ Refusals []Refusal }

func (e *Refused) Error() string {
	if len(e.Refusals) == 0 {
		return "lower: refused"
	}
	r := e.Refusals[0]
	return fmt.Sprintf("%d:%d: %s", r.Line, r.Column, r.Message)
}

// refusal is the panic value that ends the lowering of one declaration.
type refusal struct {
	pos  syntax.Pos
	node syntax.Node // the node at pos, which locates its source file
	msg  string
	// src is the source file current where the refusal was raised, once
	// a leave has located it (sources.go).
	src     int
	located bool
	// flat is a flat union that met a form it does not lower (flatBail):
	// the program is lowered again with it an interface (flatunion.go).
	flat *check.TypeName
}

// Lower lowers the checked unit to the generated files of a Go module,
// go.mod and main.go; the module also holds Runtime's files, which the
// emission cache copies as a keyed input. Every form it lowers reads the checker's Info; a form it
// cannot lower yet is a Refusal at its source position, and a fact missing
// from Info is an internal compiler error at the site that needs it. The
// unit's package must have no diagnostic.
func Lower(u Unit) ([]File, error) {
	if err := u.Validate(); err != nil {
		return nil, err
	}
	l := newLowerer(u)
	code, err := l.program()
	if u.Copies != nil {
		u.Copies.Sites = copyReport(l.stats.Copies)
		u.Copies.Owned = l.ownedFuncs()
	}
	if err != nil {
		return nil, err
	}
	return l.withRecord(u, append(moduleFiles(u.Go, code), l.assetFiles()...)), nil
}

// withRecord is files with the producer record of a run build that read a
// ledger: it names the ledgers and the rewrites applied (ledger.go).
func (l *lowerer) withRecord(u Unit, files []File) []File {
	if ev, ok := u.Rewrite.(*LedgerEvidence); ok && l.rewrite != nil && HasRewriteLaws(u) {
		var levels map[string]int
		if l.ir != nil {
			levels = l.ir.funcApplied // the IR path's rewrites over functions
		}
		files = append(files, File{Path: "ergo_laws.go", Data: ev.record(l, l.rewrite.applied, levels)})
	}
	return files
}

// lowerPackage lowers the unit's package once: program runs the naming
// pass (naming.go), then lowers every body.
func lowerPackage(u Unit, noEntry bool) ([]byte, error) {
	l := newLowerer(u)
	l.noEntry = noEntry
	return l.program()
}

// pkgKey identifies a package-scope Go entity: its kind and its check
// object, or the text that identifies a generated one.
type pkgKey struct {
	kind string
	obj  any
}

// pkgEntry is a package-scope entity and its preferred name.
type pkgEntry struct {
	key  pkgKey
	base string
}

// pkgName is the Go name of a package-scope entity. The naming pass gives
// every one; after it, a new entity is a compiler defect: the pass and the
// lowering disagree on what the program needs.
func (l *lowerer) pkgName(key pkgKey, base string) string {
	if name, ok := l.pkgNames[key]; ok {
		return name
	}
	if l.prenamed && key.kind != "ops ABI" && !(key.kind == "adapter" && l.copyFacts != nil) {
		unreachable(l.file, ruleNamingPass, "the package-scope name %s (%s) has no name from the naming pass", base, key.kind)
	}
	name := l.packageScopeName(key, base) // pkgnames.go
	if l.lib != "" && key.kind != "export" && token.IsExported(name) {
		// A library's Go API is its entries alone (interop.md, A
		// library): every other package-scope name, a root or prelude
		// declaration, a fixed name such as Env, is unexported, so a Go
		// caller reaches nothing else and neither lowering's helpers are
		// API (LIB-ON-IR). It takes rule 3's spelling, ergo__<name>
		// (pkgnames.go), under "__", which no local holds: a lowered
		// body's own env parameter shadowed a fixed Env made env.
		name = l.names.alloc(HelperSpelling("", name))
	}
	l.pkgNames[key] = name
	if path, ok := key.obj.(string); ok && key.kind == "import" {
		if l.importNames == nil {
			l.importNames = map[string]string{}
		}
		l.importNames[name] = path
	}
	l.pkgOrder = append(l.pkgOrder, pkgEntry{key: key, base: base})
	return name
}

// lowerer holds the lowering of one package.
type lowerer struct {
	// canon is the checked unit in canonical form (canon.go): the only
	// place the lowering reads the unit's and the checker's lists from.
	canon *canonical
	// rewrite applies evidenced rewrite laws in the run build (rewrite.go);
	// nil applies none.
	rewrite *rewriter
	// ir collects the experimental IR bodies of LowerIR
	// (ir.go); nil in every other lowering.
	ir *irState
	// goModule is the root unit's Go requirements (hostPkg).
	goModule  GoModule
	pkg       *check.Package
	info      *check.Info
	copyFacts *check.Info // specialized body facts, when they are l.info
	copyPkg   *check.Package
	file      *syntax.File // the current source file (sources.go)
	src       string       // its admitted path, which //line directives name
	cur       int          // its index in srcs

	srcs []srcFile // every source file in canonical order (canon.srcs)
	// rowPlaces are the places a row gap can be found at in each
	// package's Info (rowgap.go, findRowPlaces), found once for each.
	rowPlaces map[*check.Info]*rowPlaces
	tpSrc     map[*check.TypeParam]int // each type parameter's source file (paramFile)
	nodeIDs   map[syntax.Node]int      // node identities for keys (nodeID)
	// groups is the group function of each generic frame type, nil for
	// one with none (uigroup.go, groupFrame).
	groups map[*check.Named]*check.Func
	// owned is the Go name of each owned value's entry (release.go, B1):
	// keyed by its *check.Var or its temporary's syntax.Expr.
	owned map[any]string
	// reassignedVars are the owned locals an assignment replaces (reassigned).
	reassignedVars map[*check.Var]bool
	// inPlaceVars is each owned local the code writes in place (inplace.go).
	inPlaceVars map[*check.Var]bool
	// handed is each part a value being built took over (handParts).
	handed map[syntax.Expr]bool
	// inPlace is the in-place form of the owned literal being lowered
	// (refown.go, inPlaceLit).
	inPlace map[syntax.Node]*inPlaceLit
	// Root registration callbacks for repeated moving task bodies (R12).
	captureRoots map[syntax.Node]string
	libs         []*check.Package // the libraries the program reaches (libraries)
	libsDone     bool
	goPkgs       []*check.Package            // the Go packages the program reaches (import go; libraryPackages)
	stdSrc       map[syntax.Node]int32       // the std nodes stdFileOf placed or answered: their file in stdFiles, -1 for none
	stdLibs      []*check.Package            // the reached std packages, in libraries order (stdFileOf)
	stdPlaced    map[syntax.Node]bool        // the std declarations whose every node stdSrc holds (placeStd)
	stdWalks     int                         // the placing walks placeStd made: at most one per std declaration
	stdFiles     []stdFile                   // the std files stdSrc names, by index
	stdFileIDs   map[*syntax.File]int32      // each file's index in stdFiles
	stdAdmit     map[syntax.Node]syntax.Node // each node a std admission law made, by its law's declaration (stdAdmissions)
	siteIDs      map[siteKey]siteNum         // each call position's CallSite Pkg and Id (siteid.go)
	sitePkgs     []sitePkg                   // the packages in the call-site numbering (siteid.go)
	initPkgs     []*check.Package            // the sourced libraries in initialization order
	importNames  map[string]string           // pkgNames' import entries by Go name: each import's path (importPath)

	names *namer // the Go package scope: every package-scope name (pkgnames.go)
	fixed *namer // its parent: the fixed generated names and the prelude's (pkgnames.go, rules 4 and 5)
	// leafImports and leafNames are the runtime's leaves, by import path
	// and by Go name: fixed names of rule 4 (pkgnames.go, reserveLeaves).
	leafImports, leafNames map[string]bool
	// pkgNamers number each non-root package's own declarations (pkgnames.go, rule 2).
	pkgNamers map[*check.Package]*namer
	pkgNames  map[pkgKey]string
	pkgOrder  []pkgEntry // in naming order
	prenamed  bool       // the naming pass is done
	bodies    int        // function bodies lowered (TestNamingWorkIsLinear)
	formats   int        // go/format runs
	raw       bool       // Unit.Raw: program skips go/format
	// unformatted skips go/format (the IR split, lowerIRSplit): only the
	// compiler reads the split's Go, and the split parses main.go itself,
	// so go/format's parse and print were the edit's second parse
	// (SPLIT-AST; owner rule via the orchestrator, 2026-11-19: Go only the
	// compiler reads needs no gofmt). unformattedText keeps the text before
	// anchoring, for a refused split's one-package main.go (formatMain).
	unformatted     bool
	unformattedText []byte

	// inlineOK holds the inline decisions, inlineGrown the body nodes each
	// Go function took in under the reference growth rule (growth.go),
	// inlineSites the inlined calls (inline.go), and
	// lastDir the last //line directive a body wrote. inlineCb holds the
	// functions whose body calls unknown code only through its callback
	// parameters (inlineRule).
	inlineOK    map[inlineKey]knownState
	inlineCb    map[*check.Func]bool
	inlineGrown map[*namer]int
	// hot are the functions called inside a loop (hot.go).
	hot map[*check.Func]bool
	// copyScopes are the Go functions that are copies for a known record
	// (record.go): they take copyGrowth.
	copyScopes  map[*namer]bool
	inlineSites []inlineSite
	inlineKeys  map[string]bool // the keys of inlineSites
	lastDir     string
	// coverMarks is Unit.CoverMarks: std bodies write cover marks.
	coverMarks bool
	// fresh holds the fresh temporaries (forms.go).
	fresh map[freshKey]bool
	// letUses counts each let's uses and its uses where a Go constant is
	// safe (forms.go, constFold).
	letUses map[*check.Var][2]int
	// localVals are the local lets that may be Go constants, by value
	// (forms.go, localLets).
	localVals map[*check.Var]constant.Value

	types  map[*check.TypeName]*typeDecl
	funcs  map[*check.Func]*funcDecl
	pure   map[*check.Func]bool       // the program's pure functions (pure.go), once computed
	free   map[*check.Func]bool       // the program's env-free functions (pure.go, isEnvFree), once computed
	known  map[*check.Func]knownState // known-callback variant decisions (known.go)
	closed map[*check.Func]knownState // closed-frame decisions (known.go)
	deps   map[*check.Func][]bool     // result-alias summaries (alias.go)
	kept   map[*check.Func][]bool     // kept-argument summaries (keeps.go)
	// carrying are the carried-parameter summaries and carried the
	// unions some call carries (carry.go, R3b).
	carrying map[*check.Func][]bool
	carried  map[*check.TypeName]bool
	stats    knownStats            // what known.go and alias.go did (tests only)
	vars     map[*check.Var]string // package-level lets
	consts   map[*check.Var]bool   // the lets lowered as Go constants (constLet)
	// constVals are those lets' values, which the bounds facts read
	// (bounds.go).
	constVals map[*check.Var]constant.Value
	// unstable are, per package, the let mut locals a bounds fact never
	// names (bounds.go, unstableVars).
	unstable map[*check.Info]map[*check.Var]bool
	// facts are the facts the run build exports (facts.go), once each.
	facts factSet
	// foreign are the foreign facts on Go call operands (gofacts.go),
	// rows of ergo inspect facts that no Go pass reads.
	foreign  []placedFact
	contexts map[contextSet]string
	adapters map[string]string // operation-table adapters by source and target Go types
	scripts  map[string]bool   // Script structs emitted, by instance key (script.go)
	texts    map[pkgKey]bool   // generated text functions emitted
	defaults map[pkgKey]bool   // generated default functions emitted (types.go, Defaults)
	equals   map[pkgKey]bool   // generated equality functions emitted (equal.go)
	wires    map[pkgKey]bool   // generated codec functions emitted (wire.go)
	clones   map[pkgKey]bool   // generated copy functions emitted (values.go)
	goVars   map[pkgKey]bool   // getters of Go package variables emitted (ir_govar.go)
	machines map[pkgKey]string // generated machine value functions emitted, to their Go result (ir_machine.go)
	// machineOfDone marks each generic machine whose conversion function
	// is written (machineentry.go).
	machineOfDone map[*check.TypeName]bool
	// entryCopies are the computed entries' copies, nil for an entry
	// whose call is not known (entrycopy.go).
	entryCopies      map[pkgKey]*entryCopy
	vals             *valueFacts              // the value rule's decisions (values.go)
	ownedWalks       int                      // value walks ownedParams made (TestOwnedParamsAgreeWithEveryWalk)
	sets             map[*check.TypeName]bool // type-set constraint interfaces emitted (ir_typeset.go)
	holds            map[*check.Named]holdState
	typeKeys         map[check.Type]string
	semanticTypeKeys map[check.Type]string
	reach            map[check.Type]reachSum // what reaches found of each type (refown.go)
	// directWriters are the sealed std types whose values encode writes
	// on directly (wiredirect.go), in typeKey order.
	directWriters []check.Type
	// directReaders are the types whose values decode reads directly
	// (wirereader.go), in typeKey order.
	directReaders []directReader
	// cellRewrites are the rewriters of std cell writers' laws, by
	// package (wiretext.go).
	cellRewrites map[*check.Package]*rewriter
	// cellFuncs are the cell writers' codec functions, by Go name, with
	// their entry-state variants (wiretext.go, cellVariant).
	cellFuncs map[string]*cellFunc
	// holdsVisits counts holdsMap calls (TestDefaultWorkIsLinear).
	holdsVisits int
	methods     map[*check.Package]map[*check.TypeName][]*check.Func

	envName   string
	envFields map[string]string // by typeKey
	// heldFacts is the held analysis and heldEmitted the copier
	// declarations written (inforce.go).
	heldFacts   *heldInfo
	heldEmitted map[string]bool
	envOrder    []envCap
	envFrom     bool // a host callback reuses a task's copy (closures.go, envMemoText)

	rtName, timeName, taskName string
	// lineages numbers the one-extender sites, each a Lineage of the
	// package's array (handover.go, own-lineage).
	lineages  map[*syntax.CallExpr]int
	embedName string
	embedUsed bool
	// rtLeaves are the leaves of runtime/v1 that main.go names (rtRef),
	// by import path.
	rtLeaves map[string]bool
	// hostText is set when main.go imports the gofmt leaf of runtime/v1
	// (v1.HostText) for its init: the program names a body that writes a
	// machine state (v1.NeedsHostText). A Go package's values need no fmt:
	// rt.Text writes any value.
	hostText bool
	// hostWalk is set when main.go imports the hostwalk leaf of runtime/v1
	// (v1.HostWalk) for its init: the program names a body that makes an
	// actor's host, which a recover may make (v1.NeedsHostWalk).
	hostWalk bool
	// probing is set while runtimeNamed asks runtimeType whether a std type
	// is the runtime's: runtimeType then names nothing, so no leaf import
	// is recorded for a reference main.go never writes (binsize BS8).
	probing bool
	// hostImports are the Go packages a lowered call of a user extern
	// names (hostPkg), imported under their reserved names.
	hostImports map[string]bool

	gen  strings.Builder // generated and library declarations, before any //line
	user strings.Builder // the user package's declarations, with //line
	// hashSeeded is whether gen holds the hash seed's declaration
	// (hashSeed, ir_mapprovider.go).
	hashSeeded bool

	// pending holds library declarations met while lowering, emitted into
	// gen until none is left.
	pending []func()

	refusals []Refusal
	reads    map[*check.Var]bool // locals that some expression reads

	readsDone    map[*check.Func]bool // std functions whose reads are in reads (readsOf)
	builtinDone  map[string]bool      // the reference's builtin helpers written (builtinHelper)
	patternsDone map[string]bool      // the pattern matchers written (refinematch.go)

	calls    []callIdent // the call table (calls.go)
	callSeen map[*syntax.CallExpr]bool
	decls    []declIdent // the declaration table (calls.go)
	declSeen map[syntax.Node]bool
	// inits is the Go code of each package-level initializer, by its
	// value, which initFunc runs in Info.InitOrder (review m1).
	inits map[syntax.Expr]string
	// machineInits are the initial values of the sourced packages'
	// machines, in the order they were lowered; initFunc runs them after
	// every let, in package initialization order (machine.go).
	machineInits []machineInitial
	// machineGraphs are the static graphs of the sourced packages'
	// machines, in the order they were lowered, and graphsUsed records that
	// an actor's start names ergoMachineGraph (machine.go, graphAccessor).
	machineGraphs []machineGraphEntry
	graphsUsed    bool
	// actorStarted records that the program starts a machine actor, whose
	// runner reads the table typeNamesInit registers.
	actorStarted bool
	// entryInits records that the entry calls ergoInit; program checks it
	// against hasInits once every declaration is lowered (F13).
	entryInits bool
	// recParams memoizes each function's record parameter, and specs are
	// the copies for known records made so far (record.go).
	recParams map[*check.Func]int
	specs     map[specKey]*specCopy
	monos     map[monoKey]*specCopy // monomorphic copies (mono.go)
	monoNames map[string]bool       // the copies' names (mono.go monoName)
	// provParams memoizes each function's operation-type parameter a copy
	// for a known provider is made for (provider.go).
	provParams map[*check.Func]int
	// tabs memoizes each function's table domain (tabulate.go), and
	// tabEmitted the functions whose table is written.
	tabs       map[*check.Func]*tabInfo
	tabEmitted map[*check.Func]bool
	// scalarMemo holds each body's locals in the scalar form (scalar.go).
	scalarMemo map[*syntax.BlockStmt]map[*check.Var]bool
	// slotGather holds the scalar locals some read of which may gather a union
	// value: 1 a read other than a match subject or a return, 2 a return (scalar.go, slot.go).
	slotGather map[*check.Var]uint8
	// flatSet are the program's flat unions (flatunion.go), decided at the
	// first question; flatOff the unions an earlier lowering of the
	// program bailed on, and flatBails those this lowering bails on.
	flatSet   map[*check.TypeName]*flatUnion
	flatOff   map[*check.TypeName]bool
	flatBails []*check.TypeName
	// niche reports that the flat Option of a go.Ref is the Go pointer
	// itself (flatunion.go, nicheAdmitted), decided with flatSet.
	niche bool
	// instances are the concrete instances of each generic type that the
	// program's types name (text.go, instancesOf), computed once.
	instances map[*check.TypeName][]check.Type

	// stdInits are the reached std packages with lets (stdLetPkgs),
	// computed once.
	stdInits *[]*check.Package
	// stdLetOf is the std let declaration and its package for each
	// variable of one, from the naming pass; stdLetQueued holds the
	// declarations a lowered body has reached, which alone are lowered
	// (reachStdLet, wf10 defects D6); stdLetInits counts the std let
	// declarations lowered (TestStdPackageLet).
	stdLetOf     map[*check.Var]stdLet
	stdLetQueued map[*syntax.VarDecl]bool
	stdLetInits  int
	// libLetOf is the constant let of a sourced library and its package
	// for each variable of one: lowered, as a std let is, where a body
	// reads it (constantLet); stdLetQueued holds its declaration too.
	libLetOf map[*check.Var]stdLet
	// initEnvArg is the entry's environment variable, which its call of
	// ergoInit passes (initSlot).
	initEnvArg string
	// reached is the reachable set of declarations (reach.go), nil when
	// every declaration is lowered.
	reached map[syntax.Decl]bool

	// noEntry lowers a package with an empty Go main instead of a call of
	// its main: the corpus test lowers library-shaped fixtures this way.
	noEntry bool
	// lib, when set, lowers a Go library package of that name instead of a
	// program (library.go, IG11); libImports are its own imports.
	lib        string
	libImports []string
	// goPackages is Unit.goPackages: lib is set, and every sourced
	// package exports (exportsOf).
	goPackages bool
	// matchTest is the match tree's test hook (matchtree.go): it can force
	// the flat lowering, the reference the match-tree property compares
	// with, and it counts the column kinds the trees split on. Only a test
	// sets it; nil otherwise.
	matchTest *matchTreeTest
	// tests is the test build's state (tests.go, LowerTests); nil in the
	// run build, which lowers no test.
	tests *testLowering

	// adapterConvs is the conversion of each adapter the naming pass
	// named, by key, so a codec function that names one can emit it
	// (wireread.go, wirewrite.go).
	adapterConvs map[string]check.Conversion
}

// sortedRefusals orders refusals by position and drops repeats: a
// declaration can be refused while it is named and again while it is
// lowered.
func sortedRefusals(list []Refusal) []Refusal {
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].Source != list[j].Source {
			return list[i].Source < list[j].Source
		}
		return list[i].Offset < list[j].Offset
	})
	var out []Refusal
	for _, r := range list {
		if n := len(out); n > 0 && out[n-1].Source == r.Source && out[n-1].Offset == r.Offset && out[n-1].Message == r.Message {
			continue
		}
		out = append(out, r)
	}
	return out
}

// newLowerer is the run build's lowerer of u.
func newLowerer(u Unit) *lowerer { return newBuildLowerer(u, nil) }

// newBuildLowerer is the lowerer of u for the run build (tests nil) or the
// test build, which decides the facts it reads (owners.go).
func newBuildLowerer(u Unit, tests *testLowering) *lowerer {
	l := lowererOf(canonicalize(u), u.Package, u.Go, tests)
	l.coverMarks = u.CoverMarks || coverMarksAll
	l.canon.funcRw = newFuncRewrites(u, tests != nil)
	if tests == nil && u.Rewrite != nil {
		l.rewrite = newRewriter(u.Package, u.Rewrite)
	}
	l.raw = u.Raw
	l.lib = u.lib
	if u.goPackages {
		l.lib, l.goPackages = goPackagesRoot, true
	}
	return l
}

// lowererOf is the lowerer of the canonical unit c of the package pkg, whose
// root unit requires the Go modules goModule.
// loweringWork, when set, is called with "lowerer" for each lowerer made
// and "body" for each function body lowered (emitBody), whatever entry
// point made them: the package tests' probe log counts the work of each
// test by it (split_test.go, probeLog). Nil outside the tests.
var loweringWork func(kind string)

func lowererOf(c *canonical, pkg *check.Package, goModule GoModule, tests *testLowering) *lowerer {
	if loweringWork != nil {
		loweringWork("lowerer")
	}
	l := &lowerer{
		tests:     tests,
		canon:     c,
		goModule:  goModule,
		pkg:       pkg,
		info:      pkg.Info,
		file:      c.srcs[0].file,
		src:       c.srcs[0].path,
		srcs:      c.srcs,
		pkgNames:  map[pkgKey]string{},
		types:     map[*check.TypeName]*typeDecl{},
		funcs:     map[*check.Func]*funcDecl{},
		vars:      map[*check.Var]string{},
		consts:    map[*check.Var]bool{},
		constVals: map[*check.Var]constant.Value{},
		contexts:  map[contextSet]string{},
		adapters:  map[string]string{},
		scripts:   map[string]bool{},
		texts:     map[pkgKey]bool{},
		defaults:  map[pkgKey]bool{},
		equals:    map[pkgKey]bool{},
		sets:      map[*check.TypeName]bool{},
		holds:     map[*check.Named]holdState{},
		typeKeys:  map[check.Type]string{},
		methods:   map[*check.Package]map[*check.TypeName][]*check.Func{},
		envFields: map[string]string{},
	}
	l.fixed, l.names = newPkgNamers() // pkgnames.go
	l.adapterConvs = map[string]check.Conversion{}
	l.reads = l.readVars()
	return l
}

// A lowering stops at a node in one of four ways, each with its own
// function, so every stop says what it is (TestRefusalsNameOpenOwners):
// refuse for a checked form that an open owner lowers later, ice for a
// missing Info fact, unreachable for a form a named checker or parser rule
// refuses, and entryError for a checked program that has no runnable main.

// stop ends the current declaration's lowering with a located refusal.
func stop(n syntax.Node, msg string) {
	var pos syntax.Pos
	if n != nil {
		pos = n.Pos()
	}
	panic(refusal{pos: pos, node: n, msg: msg})
}

// refuse stops at a form that the checker admits and the lowering does not
// lower yet. Its text names the open owner that lowers it (openOwners in
// TestRefusalsNameOpenOwners): an unsupported form stays a diagnostic.
func refuse(n syntax.Node, format string, args ...any) {
	stop(n, fmt.Sprintf(format, args...))
}

// ice is an internal compiler error: Info lacks a fact that an accepted
// program's form needs (the Info contract, check-v1 spec). It is located,
// and it never becomes unchecked Go.
func ice(n syntax.Node, format string, args ...any) {
	stop(n, "internal compiler error: "+fmt.Sprintf(format, args...)+" (the check-v1 Info contract)")
}

// unreachable is an internal compiler error at a form that rule refuses
// before the lowering meets it: a checker or parser rule, or an invariant
// of the lowering itself. The rules are the constants of unreachable.go; a
// rule that names a diagnostic code has a negative fixture
// (unreachableFixtures) that shows the rule refusing the form.
func unreachable(n syntax.Node, rule, format string, args ...any) {
	stop(n, "internal compiler error: "+fmt.Sprintf(format, args...)+"; unreachable by "+rule)
}

// entryError stops ergo build and ergo run of a checked program whose main
// the host cannot run. It is a rule of the entry, not a form waiting for an
// owner: a test build and a library build have no entry and never meet it.
func entryError(n syntax.Node, format string, args ...any) {
	stop(n, fmt.Sprintf(format, args...))
}

// guard runs f, turning a refusal into a recorded Refusal.
func (l *lowerer) guard(f func()) {
	defer func() {
		if r := recover(); r != nil {
			ref, ok := r.(refusal)
			if !ok {
				panic(r)
			}
			if ref.flat != nil {
				l.flatBails = append(l.flatBails, ref.flat)
			}
			// The refusal's node locates its file; else the file current
			// where it was raised (leave), else the current one.
			src := l.cur
			if i, ok := l.sourceOf(ref.node); ok {
				src = i
			} else if ref.located {
				src = ref.src
			}
			s := l.srcs[src]
			line, col := s.file.Position(ref.pos)
			l.refusals = append(l.refusals, Refusal{Source: s.unit, Path: s.admitted, Offset: int(ref.pos), Line: line, Column: col, Message: ref.msg})
		}
	}()
	f()
}

// program lowers the program and assembles main.go: the root package's
// declarations, file by file, then the lets of each sourced library, in
// initialization order (sources.go).
func (l *lowerer) program() ([]byte, error) {
	if err := l.missingImport(); err != nil {
		return nil, err
	}
	if statsHook != nil {
		defer func() { statsHook(l.stats) }()
	}
	l.nameAll()
	l.computeReach()
	main := l.mainFunc()
	l.eachDecl(l.pkg, func(d syntax.Decl) {
		if l.declReached(d) {
			l.decl(d)
		}
	})
	if l.ir != nil {
		l.ir.reachAll(l) // CensusStd and LowerIRSplitReaching only (ir.go)
	}
	// Every initializer of every reached declaration of a sourced package
	// is lowered here: its machines' initial values (F13), and its lets
	// where no reach set cuts the build (a test build, a library-shaped
	// lowering) or under the reference libLetLowering "reach". A library's
	// other declarations are lowered where they are used, and so are its
	// lets otherwise, as a std package's are (reachStdLet, wf10 defects D6;
	// libLetOnRead), so the entry leaves a slot for the call of ergoInit,
	// filled once every body is lowered.
	for _, p := range l.sourcedLibs() {
		l.eachDecl(p, func(d syntax.Decl) {
			if !l.declReached(d) {
				return
			}
			switch d := d.(type) {
			case *syntax.VarDecl:
				if l.libLetOnRead(p, d) {
					// Declared where a body reads it, as a std package's
					// let is (reachStdLet).
					return
				}
				l.packageLet(d)
			case *syntax.TypeDecl:
				if _, ok := d.Spec.(*syntax.MachineType); ok {
					tn, ok := p.Info.Defs[d.Name].(*check.TypeName)
					if !ok {
						ice(d.Name, "the type %s has no Defs entry", d.Name.Name)
					}
					l.emitType(l.useType(l.typeDecl(tn, d.Name)))
				}
			}
		})
	}
	var entry strings.Builder
	switch {
	case l.tests != nil:
		l.guard(func() { l.testEntry(&entry) })
	case l.lib != "":
		l.drainPending() // Reach std lets before the Go library's initOnce.
		l.guard(func() { l.exports(&entry) })
	case l.noEntry:
		entry.WriteString("func main() {}\n\n")
	case main == nil:
		l.guard(func() {
			entryError(l.file, "this program has no main function, so ergo build and ergo run have no entry point")
		})
	default:
		l.guard(func() { l.entry(&entry, main) })
	}
	l.drainPending()
	for x := range l.info.PartHands {
		// A part registered for its statement and never handed to the
		// value built from it would be released twice (handParts).
		if l.owned[x] != "" && !l.handed[x] {
			l.guard(func() {
				ice(x, "a part registered for its statement was never handed to the value built from it (handParts)")
			})
			break
		}
	}
	if len(l.flatBails) > 0 {
		return l.lowerAgain()
	}
	if len(l.refusals) == 0 && l.hasInits() && !l.entryInits && (l.tests != nil || (!l.noEntry && main != nil)) {
		// An entry with no slot for ergoInit would never run an
		// initializer: a value would start as Go's zero value (F13).
		// A refused entry emits no program, so it promises no init call;
		// keep its diagnostic instead of adding a follow-on internal error.
		l.guard(func() { ice(l.file, "the entry has no slot for the call of ergoInit") })
	}
	entryText := l.fillInitSlot(entry.String())
	if len(l.refusals) > 0 {
		return nil, &Refused{Refusals: sortedRefusals(l.refusals)}
	}
	if l.ir != nil {
		l.ir.inlineBodies(l) // ir_forms_inline.go: before the call table, which writes the inline table
		l.guard(func() { l.ir.flatEnd(l) })
		l.ir.projectWireWitnesses(l)
		if len(l.refusals) > 0 {
			return nil, &Refused{Refusals: sortedRefusals(l.refusals)}
		}
	}
	table := l.callTable()   // before the imports: it may name the runtime package
	table += l.lineageDecl() // likewise (handover.go)
	graphs := l.graphAccessor() + l.typeNamesInit()
	inits := l.initFunc()
	var out strings.Builder
	out.WriteString("// Code generated by ergo from " + path.Base(strings.ReplaceAll(l.srcs[0].path, "\\", "/")) + ". DO NOT EDIT.\n\npackage " + l.goPackage() + "\n\n")
	var imports []string
	if l.embedUsed {
		name := l.embedName
		if name == "" {
			name = "_"
		}
		imports = append(imports, name+` "embed"`)
	}
	if l.rtName != "" {
		imports = append(imports, l.rtName+" "+`"`+runtimeImport+`"`)
	}
	for _, leaf := range slices.Sorted(maps.Keys(l.rtLeaves)) {
		imports = append(imports, l.pkgNames[pkgKey{"import", leaf}]+" "+strconv.Quote(leaf))
	}
	if l.hostText {
		imports = append(imports, "_ "+strconv.Quote(v1.HostText))
	}
	if l.hostWalk {
		imports = append(imports, "_ "+strconv.Quote(v1.HostWalk))
	}
	if l.timeName != "" {
		imports = append(imports, l.timeName+` "time"`)
	}
	if l.taskName != "" {
		imports = append(imports, l.taskName+" "+`"`+taskImport+`"`)
	}
	for _, path := range slices.Sorted(maps.Keys(l.hostImports)) {
		imports = append(imports, l.pkgNames[pkgKey{"import", path}]+" "+strconv.Quote(path))
	}
	// A Go package the entry carries for its initialization (time/tzdata;
	// interop.md, Checking 6): Go's blank import.
	for _, path := range l.info.Carries {
		imports = append(imports, "_ "+strconv.Quote(path))
	}
	imports = append(imports, l.testImports()...)
	imports = append(imports, l.libImports...)
	if len(imports) > 0 {
		out.WriteString("import (\n\t" + strings.Join(imports, "\n\t") + "\n)\n\n")
	}
	// Entry, environment and library declarations come before the first
	// //line directive, so their lines stay main.go's.
	// The rest is written at once: one array of the final size (SL9b).
	out.Grow(len(entryText) + l.gen.Len() + len(table) + l.user.Len() + len(inits) + 4096)
	out.WriteString(entryText)
	l.envType(&out)
	out.WriteString(l.gen.String())
	out.WriteString(l.sitePkgDecls())
	out.WriteString(graphs)
	out.WriteString(table)
	out.WriteString(l.user.String())
	out.WriteString(inits)
	if l.raw {
		return anchorLines([]byte(out.String())), nil
	}
	if l.unformatted {
		l.unformattedText = []byte(out.String())
		return anchorLines(l.unformattedText), nil
	}
	l.formats++
	formatted, err := format.Source([]byte(out.String()))
	if err != nil {
		return []byte(out.String()), fmt.Errorf("lower: the emitted Go does not parse (a compiler defect): %w", err)
	}
	return anchorLines(formatted), nil
}

// drainPending lowers library bodies and any declarations they reach.
func (l *lowerer) drainPending() {
	for len(l.pending) > 0 {
		next := l.pending[0]
		l.pending = l.pending[1:]
		l.guard(next)
	}
}

// initSlotLine is the line an entry writes where it calls ergoInit, before
// the bodies that may reach a std let are lowered (reachStdLet).
const initSlotLine = "\t\t/*ergo:init*/\n"

// initSlot is the entry's slot for the call of ergoInit with the
// environment env; fillInitSlot fills it once every body is lowered.
func (l *lowerer) initSlot(env string) string {
	l.entryInits = true
	l.initEnvArg = env
	return initSlotLine
}

// fillInitSlot is entry with its slot replaced by the call of ergoInit,
// or by nothing when no initializer was lowered.
func (l *lowerer) fillInitSlot(entry string) string {
	call := ""
	if l.entryInits && l.hasInits() {
		call = "\t\t" + l.pkgName(pkgKey{"init", nil}, "ergoInit") + "(" + l.initEnvArg + ")\n"
	}
	return strings.Replace(entry, initSlotLine, call, 1)
}

// rt is the runtime package's name in main.go.
func (l *lowerer) rt() string {
	if l.rtName == "" {
		l.rtName = l.pkgName(pkgKey{"import", runtimeImport}, "ergo")
	}
	return l.rtName
}

// rtRef is the Go reference to the exported declaration name of runtime/v1
// or of one of its leaves (a body, a record or an operation type): through
// the import of the package that declares it (v1.PackageOf), so a program
// imports a leaf only when it names one of its declarations.
func (l *lowerer) rtRef(name string) string {
	if v1.NeedsHostText(name) {
		l.hostText = true
	}
	if v1.NeedsHostWalk(name) {
		l.hostWalk = true
	}
	pkg := v1.PackageOf(name)
	if pkg == "" || pkg == runtimeImport {
		return l.rt() + "." + name
	}
	if l.rtLeaves == nil {
		l.rtLeaves = map[string]bool{}
	}
	l.rtLeaves[pkg] = true
	return l.pkgName(pkgKey{"import", pkg}, leafName(pkg)) + "." + name
}

// leafName is the name main.go gives the import of the runtime leaf pkg.
func leafName(pkg string) string { return "ergo" + path.Base(pkg) }

// timePkg is the time package's name in main.go.
func (l *lowerer) timePkg() string {
	if l.timeName == "" {
		l.timeName = l.pkgName(pkgKey{"import", "time"}, "time")
	}
	return l.timeName
}

// taskPkg is the name in main.go of runtime/rt, whose Task the entry's body
// takes.
func (l *lowerer) taskPkg() string {
	if l.taskName == "" {
		l.taskName = l.pkgName(pkgKey{"import", taskImport}, "rt")
	}
	return l.taskName
}

// mainFunc is the package's main function, or nil.
func (l *lowerer) mainFunc() *check.Func {
	for _, f := range l.canon.funcs(l.pkg) {
		if f.Name == "main" && f.Decl != nil && f.Decl.Extern == nil {
			return f
		}
	}
	return nil
}

// entry writes Go's main: it binds the host's providers of main's
// capabilities, calls the program's main and reports its typed failure.
func (l *lowerer) entry(b *strings.Builder, main *check.Func) {
	fd := l.funcDecl(main)
	if len(main.Sig.Params) > 0 || len(main.Sig.Results) > 0 || len(main.Sig.TParams) > 0 {
		unreachable(main.Decl.Name, ruleMainSignature, "main has parameters, results or type parameters")
	}
	rt := l.rt()
	locals := newNamer(l.names) // main's locals reference only the names above
	name := l.pkgName(pkgKey{"host", "Console"}, "hostConsole")
	fields, provided := l.hostFields(main.Sig.Uses, name, nil, func(cap check.Type) {
		entryError(main.Decl.Name, "main needs %s, and the host provides only Console and Ambient; bind it with a with block inside main", cap)
	})
	if l.ir != nil {
		l.ir.head.task = &irHeadTask{Type: "*" + taskImport + ".Task", Field: envTask, Poll: taskPoll}
		if l.holdsRows() {
			l.ir.head.scope = &irHeadScope{Type: "*" + runtimeImport + ".Scope", Field: envWith}
		}
		l.ir.head.entry = &irHeadEntry{Func: fd.name, Env: l.env(), Fails: fd.fallible, Host: append([]string{}, provided...)}
		if fd.fallible {
			l.ir.head.entry.Failures = l.headFailures(main, newFuncCtx(l, locals, false)) // ir_head.go
		}
	}
	b.WriteString("func main() {\n")
	// A main that needs go.Foreign may write the host's stdout through
	// Go's os.Stdout, which v1's buffer cannot see, so its standard output
	// stays direct (stdlib.md io 11).
	if usesGoForeign(main.Sig.Uses) {
		b.WriteString("\t" + rt + ".StdoutDirect()\n")
	}
	// main runs as the root task under v1.Main, which reports its exit:
	// a typed failure, a defect with its Ergo call sites, or an
	// interruption (runtime.md, Exit causes). The environment holds that
	// task (stage D3b, Rule 1).
	b.WriteString("\t" + rt + ".Main(" + l.rootTask(locals, "error", fields, func(env string) string {
		s := l.initSlot(env)
		if fd.fallible {
			return s + "\t\treturn " + fd.name + "(" + env + ")\n"
		}
		return s + "\t\t" + fd.name + "(" + env + ")\n\t\treturn nil\n"
	}) + ")\n}\n\n" + l.hostDecl(name, provided, "the entry binds"))
}

// usesGoForeign reports a row that holds go.Foreign.
func usesGoForeign(uses *check.Row) bool {
	for _, cap := range rowElems(uses) {
		if n, ok := cap.(*check.Named); ok && check.IsGoForeign(n) {
			return true
		}
	}
	return false
}

// rootTask is the Go closure a root task runs (main's, the test build's,
// an exported function's): it takes the task, builds the root Env, which
// holds the task and the host's providers (fields), and runs body, which
// writes the statements that follow given the Env's name. It is the one
// writer of a root Env (stage D3b, Rule 1).
func (l *lowerer) rootTask(locals *namer, results string, fields []string, body func(env string) string) string {
	task, env := locals.alloc("t"), locals.alloc("env")
	all := append([]string{envTask + ": " + task}, fields...)
	return "func(" + task + " *" + l.taskPkg() + ".Task) " + results + " {\n" +
		"\t\t" + env + " := &" + l.env() + "{" + strings.Join(all, ", ") + "}\n" +
		body(env) + "\t}"
}

// hostFields are the root Env's fields that hold the host's provider, the
// type name, of each capability of uses, and provided adds, in order, each
// capability the host provides that it did not hold. The host's provider of
// each capability an entry binds is one adapter type with one method per
// capability (rows.md, Capability rows 4): Console's Println and Ambient's
// ambient. go.Foreign (import go) has no operation, so no code reads it
// from the environment: the checker's row is the authority (rows.md, Entry
// 4), and the environment holds nothing for it. unprovided is called with each
// other capability.
func (l *lowerer) hostFields(uses *check.Row, name string, provided []string, unprovided func(check.Type)) ([]string, []string) {
	var fields []string
	for _, cap := range rowElems(uses) {
		n, ok := cap.(*check.Named)
		if ok && check.IsGoForeign(n) {
			continue
		}
		if !ok || n.Obj.Pkg == nil || n.Obj.Pkg.Path != "prelude" || n.Obj.Name != "Console" && n.Obj.Name != "Ambient" {
			unprovided(cap)
			continue
		}
		if !slices.Contains(provided, n.Obj.Name) {
			provided = append(provided, n.Obj.Name)
		}
		fields = append(fields, l.envField(n)+": "+name+"{}")
	}
	return fields, provided
}

// hostDecl declares the host's provider name with a method per capability
// of provided, or is "" when provided is empty. of says whose capabilities
// they are.
func (l *lowerer) hostDecl(name string, provided []string, of string) string {
	if len(provided) == 0 {
		return ""
	}
	methods := ""
	for _, c := range provided {
		switch c {
		case "Console":
			// The runtime's Console prints a line; the capability's
			// operation takes the task first (rows.md, Rows 7).
			hl := newNamer(l.names)
			line := hl.alloc("line")
			methods += "func (" + name + ") " + memberName("Println") + "(_ *" + l.taskPkg() + ".Task, " + line + " string) { " + l.rt() + ".Console{}.Println(" + line + ") }\n\n"
		case "Ambient":
			// Ambient is the authority to choose the host (stdlib.md, Host
			// packages). Its one operation is unexported and never called:
			// the method only makes the adapter a value of Ambient.
			methods += "func (" + name + ") " + memberName("ambient") + "(_ *" + l.taskPkg() + ".Task) {}\n\n"
		}
	}
	return "// " + name + " is the host's provider of the capabilities " + of + ".\ntype " + name + " struct{}\n\n" + methods
}

// readVars is the set of variables some expression of the files that this
// build lowers reads, in the root package and its imports: every Use the build reads (owners.go) except a
// binder's own name, an assignment's target, which Go does not count as a
// use, and a read in a
// local context's literal, which is written only at a with that builds it
// (calls.go, with), so a local context no with names reads nothing. A std
// body is in no source of the program; its function adds its reads when it
// is first lowered (readsOf).
func (l *lowerer) readVars() map[*check.Var]bool {
	unread := map[*syntax.Ident]bool{}
	for _, s := range l.srcs {
		unreadIn(s.pkg.Info, s.file, unread)
	}
	reads := map[*check.Var]bool{}
	for p := range l.canon.sourced {
		info := p.Info
		for id, o := range info.Uses {
			// The checker records a binder's own name as a Use too; it reads nothing.
			if v, ok := o.(*check.Var); ok && !unread[id] && info.Defs[id] != o && l.readsFact(p, id) {
				reads[v] = true
			}
		}
	}
	return reads
}

// unreadIn adds to unread the identifiers under n that read nothing: an
// assignment's target and a local context literal's names (readVars).
func unreadIn(info *check.Info, n syntax.Node, unread map[*syntax.Ident]bool) {
	syntax.Inspect(n, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.AssignStmt:
			for _, lhs := range n.Lhs {
				if id, ok := lhs.(*syntax.Ident); ok {
					unread[id] = true
				}
			}
		case *syntax.CallExpr:
			if check.IsLenCall(info.Calls[n]) && info.Values[n] != nil {
				syntax.Inspect(n, func(m syntax.Node) bool {
					if id, ok := m.(*syntax.Ident); ok {
						unread[id] = true
					}
					return true
				})
			}
		case *syntax.VarSpec:
			if len(n.Names) == 1 && len(n.Values) == 1 {
				if w, ok := info.Defs[n.Names[0]].(*check.Context); ok && w.Local {
					syntax.Inspect(n.Values[0], func(m syntax.Node) bool {
						if id, ok := m.(*syntax.Ident); ok {
							unread[id] = true
						}
						return true
					})
				}
			}
		case *syntax.TypeSwitchStmt:
			if len(n.Clauses) == 0 {
				for _, g := range n.Subjects {
					if g != nil && g.X != nil {
						syntax.Inspect(g.X, func(m syntax.Node) bool {
							if id, ok := m.(*syntax.Ident); ok {
								unread[id] = true
							}
							return true
						})
					}
				}
			}
		}
		return true
	})
}

// readsOf adds the reads of f's body to l.reads when f is in no source of
// the program (a std body), once: its locals and parameters are f's own,
// so f's declaration holds every read of them. A Go variable that is read
// needs no `_ =` use (a statement that costs Go's inliner budget).
func (l *lowerer) readsOf(f *check.Func) {
	if f == nil || f.Decl == nil || f.Decl.Body == nil || f.Pkg == nil || f.Pkg.Info == nil || l.canon.sourced[f.Pkg] || l.readsDone[f] {
		return
	}
	if l.readsDone == nil {
		l.readsDone = map[*check.Func]bool{}
	}
	l.readsDone[f] = true
	info := f.Pkg.Info
	unread := map[*syntax.Ident]bool{}
	unreadIn(info, f.Decl, unread)
	syntax.Inspect(f.Decl, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok {
			if v, ok := info.Uses[id].(*check.Var); ok && !unread[id] && info.Defs[id] != info.Uses[id] && l.readsFact(f.Pkg, id) {
				l.reads[v] = true
			}
		}
		return true
	})
}
