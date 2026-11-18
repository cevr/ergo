package v1

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	runtimefiles "ergo.local/prototype/runtime"
)

// Source holds this package's runtime files as the one embed owner,
// runtime/embed.go, holds them. This file is not among them: it serves
// only the compiler.
var Source = runtimefiles.Package("v1")

// SourceFiles names the files of Source that the lowering copies today:
// runtime.go alone, which imports no other runtime package. The lowering
// of the std packages task, scope and queue (check-v1 stage D) copies
// runtimefiles.Files("runtime/v1") instead, every file of this package and
// of runtime/rt, which it imports.
var SourceFiles = []string{"runtime.go"}

// rtPath is the import path of runtime/rt, whose *Task is the hidden task.
const rtPath = runtimefiles.Module + "/runtime/rt"

// Hidden is a hidden parameter of a std extern's Go body: an argument the
// Ergo signature does not show and the lowering supplies at the call
// (docs/spec/stdlib.md, Hidden arguments). Its Go type alone names it: no
// Ergo type lowers to *Scope, Site, *rt.Task, Sleeper, GraphOf or
// ContextPackage.
type Hidden string

const (
	// Frame, a *Scope, is the frame scope of the innermost source function
	// at the call (in an exit action's block, the frame the lowering made
	// for that function; the scope routes to the action's frame itself), or,
	// in the block of a with that owns a resource, that with's scope
	// (Scope.OpenWith): the tasks the block starts belong to the with, and
	// an exit action still registers on the function's frame (OnExit).
	Frame Hidden = "frame"
	// CallSite, a Site, is the call's Ergo identity: the called declaration
	// and the call's source position.
	CallSite Hidden = "site"
	// CallerTask, an *rt.Task, is the task that runs the call.
	CallerTask Hidden = "task"
	// CallerScheduler, a Sleeper, is the Scheduler capability of the
	// caller's environment: the provider the program bound, so a test
	// Scheduler controls the time the body waits (timeout.After).
	CallerScheduler Hidden = "scheduler"
	// Graph, a GraphOf, gives the graph of the machine whose states and
	// signals are the body's type parameters S and E (binsize BS7).
	Graph Hidden = "graph"
	// ReadingPackage is the package that declares the context-read extern.
	ReadingPackage Hidden = "context-package"
	// ResultRelease, a Releaser[T], is the generated release of the call's
	// result type T, or nil when T holds no resource (#197 L8 B4, Gap 47):
	// a boundary that drops a successful result releases it.
	ResultRelease Hidden = "release"
)

// hiddenOrder is the order hidden parameters take, each at most once.
var hiddenOrder = []Hidden{Frame, CallSite, CallerTask, CallerScheduler, Graph, ReadingPackage, ResultRelease}

// Body is the Go shape of one std extern's body: a function of this
// package, or, for an operation of a type that a std extern returns, the
// method of that name on the Go type the extern's body returns.
type Body struct {
	// TypeParams are the Go type parameters of a function, or of the
	// method's receiver type, in order. An Ergo row parameter has none
	// (docs/spec/stdlib.md, Types 2). Nil for a function type parameter.
	TypeParams []TypeParam
	// Hidden are the leading hidden parameters, in hiddenOrder.
	Hidden []Hidden
	// Params are the parameters after them, one per Ergo parameter, in
	// order.
	Params []Param
	// Results are the Go result types, as written: the Ergo value results,
	// then error when the Ergo signature has an error row.
	Results []string
	// Pure reports a body marked //ergo:pure that passed the reviewed
	// rules (pureRefusal): a call of it runs no capability, starts no task
	// and calls no unknown code, so the checker's footprint treats the call
	// as transparent (docs/spec/stdlib.md, Pure bodies).
	Pure bool
	// CallbacksOnly reports a function whose only unknown code is its own
	// function parameters (callbacksOnly, read from its source): it calls
	// them, its package's own functions and methods by the same rule,
	// rt.PointRunning, a pure Go package, Go's builtins, and Lock or Unlock
	// of a sync.Mutex field, and starts no goroutine. The checker's
	// footprint takes a call of it as running its callbacks' frames and
	// nothing else (check.callbackCall; FORK POLL-LEAF): sync.Modify's
	// RefModify.
	CallbacksOnly bool
	// Host reports a body marked //ergo:host: it reaches host state (a
	// file, a stream, the environment, a process, the clock, the host's
	// random source), so a std function that calls it holds the host
	// authority (docs/spec/stdlib.md, Host packages 7). An exported body
	// that reaches a host member (hostReach) and is not marked is refused.
	Host bool
	// Owned names the body's owned form, from a directive line
	// "//ergo:owned Name" in its doc comment: a body of the same shape
	// that takes its first argument over, so it may keep that argument's
	// storage in its result with no copy (an unsafe one is listed in
	// internal/residue/testdata/unsafe.txt). The lowering calls it only where the
	// first argument is consumed: no binding reads that storage after the
	// call (docs/spec/types.md, Bindings 2, consumed arguments).
	Owned string
	// Check names the checking form of an owned form, from a directive
	// line "//ergo:check Name" in its doc comment: a body of the same
	// shape that a test build calls where the run build calls the owned
	// form (lower/shortcuts.go). It copies as the plain body does and then
	// poisons the storage the owned form would have taken over, so a read
	// that the consumption proof missed reads poison.
	Check string
	// View names the body's view form, from a directive line
	// "//ergo:view Name" in its doc comment: a body of the same shape that
	// shares its argument's storage with its result, where the plain body
	// copies it (BytesView for StringsBytes; LAWFFI LF2b). The lowering
	// calls it only as a whole argument of a Go call whose parameter's
	// reads fact is validated and allows a view (lower/view.go); it is
	// listed in internal/residue/testdata/unsafe.txt.
	View string
	// Wait is the body's waiting policy, from the directive line
	// "//ergo:wait KIND" of its doc comment (WaitKinds): which task a call
	// of it waits on, or none. It is "" for a body with no mark, which no
	// extern may bind (the lowering's emitter refuses it): a body states
	// that it does not wait (STD-NOPRIV NP4d; docs/spec/interop.md, Trusted
	// Go).
	Wait string
	// Release is the body's release route, from "//ergo:release ROUTE"
	// (caller: the body of a checked Close, masked on the caller's task;
	// frame: an exit action, masked on its frame's task), or "".
	Release string
	// BridgeTarget and BridgeProvider are "//ergo:bridge TARGET PROVIDER":
	// the body stands for the prelude extern whose Go target is TARGET,
	// with its first operand a zero-field PROVIDER the call erases (the
	// host Sleep of LiveScheduler).
	BridgeTarget, BridgeProvider string
	// Package is the import path of the body's package: runtime/v1 (Path)
	// or one of its leaves (Leaves), which the lowering imports to call it.
	Package string
}

// WaitMark, ReleaseMark and BridgeMark start the directive lines of a
// body's calling policy (Body.Wait, Body.Release, Body.BridgeTarget).
const (
	WaitMark    = "//ergo:wait "
	ReleaseMark = "//ergo:release "
	BridgeMark  = "//ergo:bridge "
)

// WaitKinds are the waiting policies a body states, each with whether it
// takes the caller's task (CallerTask) to wait on or to start under:
//   - none: the body never waits;
//   - caller: it waits on the caller's task, and a stop of it ends the wait;
//   - handle: it waits on the task of the handle it is given;
//   - drain: an uninterruptible stop and completed drain;
//   - child: the caller is the parent of the children it starts and joins;
//   - member: the caller becomes the first member of a clock's domain;
//   - parent: the caller is the parent of the task it starts;
//   - settle: it waits until the rest of a manual clock's domain is parked;
//   - end: it waits, uninterruptibly, for an actor's runner to end.
var WaitKinds = map[string]bool{
	"none": false, "caller": true, "handle": false, "drain": false, "child": true,
	"member": true, "parent": true, "settle": true, "end": true,
}

// ReleaseRoutes are the release routes a body states, each with whether it
// takes the caller's task.
var ReleaseRoutes = map[string]bool{"caller": true, "frame": false}

// BodyNames is the name of every exported function and method of Source
// that BodyOf reads, sorted, a refused one included.
func BodyNames() []string {
	names := make([]string, len(bodyTable))
	for i, r := range bodyTable {
		names[i] = r.name // the rows are sorted by name
	}
	return names
}

// Bodies are the Go bodies of a package other than runtime/v1 that follows
// the hidden-argument convention: a trusted module's own Go package
// (docs/spec/interop.md, Trusted Go). Its files name v1's hidden types
// through their import of runtime/v1 (*v1.Scope, v1.Site, v1.Sleeper,
// v1.ContextPackage, v1.Releaser[T]) and the task as *rt.Task.
type Bodies struct{ decls goDecls }

// ReadBodies parses the non-test Go files at the root of fsys.
func ReadBodies(fsys fs.FS) (Bodies, error) {
	d, err := parseDeclsIn(fsys, false, "")
	return Bodies{d}, err
}

// Body is the body of the exported function name under BodyOf's rules,
// with three more. It is a plain function: a method's receiver and a
// type parameter are the package's own types, which no Ergo type lowers
// to. It states its waiting policy (WaitMark), since the lowering calls a
// body by its policy and none is assumed. It states no release route, no
// bridge and no owned form, which are the runtime's own.
func (b Bodies) Body(name string) (Body, error) {
	if g, ok := b.decls[name]; ok && g.fn != nil && (g.fn.Recv != nil || g.fn.Type.TypeParams != nil) {
		return Body{}, fmt.Errorf("%s is a method or a generic function; a module's body is a plain function", name)
	}
	body, err := b.decls.body(name)
	if err != nil {
		return Body{}, errors.New(strings.Replace(err.Error(), "runtime/v1: ", "", 1))
	}
	switch {
	case body.Wait == "":
		return Body{}, fmt.Errorf("%s states no %sKIND (%s)", name, WaitMark, kindList(WaitKinds))
	case body.Release != "" || body.BridgeTarget != "" || body.Owned != "" || body.Check != "" || body.View != "":
		return Body{}, fmt.Errorf("%s states a release route, a bridge, an owned form, a checking form or a view form, which only runtime/v1's bodies state", name)
	}
	return body, nil
}

// PureMark is the directive line that marks a body pure, in the doc
// comment of an exported top-level function.
const PureMark = "//ergo:pure"

// HostMark is the directive line that marks a body that reaches host
// state, in the doc comment of an exported function or method.
const HostMark = "//ergo:host"

// OwnedMark starts the directive line that names a body's owned form
// (Body.Owned): "//ergo:owned Name".
const OwnedMark = "//ergo:owned "

// CheckMark starts the directive line that names an owned form's checking
// form (Body.Check): "//ergo:check Name".
const CheckMark = "//ergo:check "

// ViewMark starts the directive line that names a body's view form
// (Body.View): "//ergo:view Name".
const ViewMark = "//ergo:view "

// HostImports are the Go packages each of whose members reaches host
// state, but those HostImportsExcept names. hostReach refuses an unmarked
// body that names one.
var HostImports = []string{"os", "os/exec", "os/signal", "syscall", "net"}

// HostImportsExcept names, for a package of HostImports, the members that
// reach no host state: net.Pipe joins two in-memory ends, and net.Conn and
// net.Addr are interface types, whose methods a body calls through a value
// (hostReach follows no call through an interface value: the value's
// maker is the claim). syscall.ECONNREFUSED is an errno constant a body
// compares a failure with (httpDoErr). The local Network (http_local.go)
// reaches them and nothing else of those packages.
var HostImportsExcept = map[string][]string{
	"net":     {"Pipe", "Conn", "Addr"},
	"syscall": {"ECONNREFUSED"},
}

// HostMembers names, for a Go package outside HostImports, its members
// that reach host state: time's are PureImportHostMembers' (the clock, its
// timers, the local zone), and math/rand/v2's are its top-level draws
// from the host-seeded global source. Every other member computes on its
// arguments (rand.New over a seeded PCG is a program's stream).
var HostMembers = map[string][]string{
	"time": PureImportHostMembers["time"],
	"math/rand/v2": {"ExpFloat64", "Float32", "Float64", "Int", "Int32", "Int32N", "Int64", "Int64N", "IntN",
		"N", "NormFloat64", "Perm", "Shuffle", "Uint", "Uint32", "Uint32N", "Uint64", "Uint64N", "UintN"},
}

// hostMember reports whether member of the Go package path reaches host
// state.
func hostMember(path, member string) bool {
	return slices.Contains(HostImports, path) && !slices.Contains(HostImportsExcept[path], member) || slices.Contains(HostMembers[path], member)
}

// PureImports are the Go packages a file may import when one of its bodies
// is marked pure: packages that compute on values and reach no host state,
// except the members PureImportsExcept names.
var PureImports = []string{"strings", "strconv", "unicode", "unicode/utf8", "unicode/utf16", "slices", "sort", "math", "math/bits", "path/filepath", "encoding/hex", "encoding/base64", "crypto/sha256", "hash/crc32"}

// PureImportsExcept names, for a package of PureImports, its members that
// reach host state. A marked body that names one is refused. filepath.Abs
// reads the working directory; EvalSymlinks, Glob, Walk and WalkDir read
// the file system. Every other member of path/filepath is lexical.
var PureImportsExcept = map[string][]string{
	"path/filepath": {"Abs", "EvalSymlinks", "Glob", "Walk", "WalkDir"},
}

// PureImportHostMembers are the Go packages, beyond PureImports, that the
// file of a marked body may import, each with its members that read host
// state: the marked body may not name one, as a package member or as a
// method (std-align S2b). Go's time computes on instants and durations,
// but these read the host's clock, arm its timers or read its zone: Parse
// reads the local zone for a zone abbreviation, so a pure body parses with
// ParseInLocation and UTC. They stay out of PureImports, which is also the
// list a user extern may bind (check, G9): a user extern binds a whole
// package, so no member could be refused there. encoding/csv reads and
// writes the io.Reader and io.Writer it is given; a pure body can give it
// only a strings.Reader or a strings.Builder, since its file imports
// neither io nor os (std-csv U4), so it has no member to refuse.
var PureImportHostMembers = map[string][]string{
	"encoding/csv": nil,
	"time":         {"Now", "Since", "Until", "Sleep", "After", "AfterFunc", "Tick", "NewTicker", "NewTimer", "Local", "LoadLocation", "Parse"},
}

// TypeParam is one Go type parameter of a body: its name and its
// constraint as written (any, comparable).
type TypeParam struct {
	Name, Constraint string
}

// Param is one Go parameter that stands for an Ergo parameter.
type Param struct {
	// Type is the parameter's Go type, as written in the body's source.
	Type string
	// Func is the shape of a function-typed parameter, the Go function the
	// body calls: its own leading hidden parameters (the task that runs the
	// block, for task.Go) follow the same convention. Nil otherwise.
	Func *Body
	// Funcs is the shape of each element of a parameter that is a slice
	// of functions, such as the blocks of tasks.Race: the lowering adapts
	// each element as it adapts a Func. Nil otherwise.
	Funcs *Body
}

// BodyOf returns the Go shape of the body named name in Source: "Go" for
// the function Go, "Queue.Push" for the method Push of Queue. It fails when
// there is no such exported declaration, or when its parameters break the
// convention: a hidden type after an Ergo parameter, out of order or twice.
// It reads bodyTable, which TestBodyTableIsCurrent generates from Source
// with goDecls.body and fails on when it is stale, so it parses nothing
// (CHK1).
func BodyOf(name string) (Body, error) {
	i, ok := slices.BinarySearchFunc(bodyTable, name, func(r bodyRow, name string) int { return strings.Compare(r.name, name) })
	if !ok {
		return Body{}, fmt.Errorf("runtime/v1: no exported Go body %s", name)
	}
	f := bodyTable[i].fact
	if f.refusal != "" {
		return Body{}, errors.New(f.refusal)
	}
	return f.body, nil
}

// bodyRow is one row of bodyTable: a BodyOf name and its fact.
type bodyRow struct {
	name string
	fact bodyFact
}

// bodyFact is a body's shape, or the text of the error goDecls.body
// refuses it with.
type bodyFact struct {
	body    Body
	refusal string
}

// sourceDecls returns Source parsed, once per process, and counts the
// read (SourceReads).
func sourceDecls() (goDecls, error) {
	sourceReads.Add(1)
	return parsedSource()
}

// parsedSource parses Source and each leaf's source once per process.
var parsedSource = sync.OnceValues(func() (goDecls, error) { return parseSources() })

// sourceReads counts the reads of the parsed Source in this process.
var sourceReads atomic.Int64

// SourceReads returns how many times this process read Source's parsed
// declarations, the first of which parses every runtime/v1 Go file (CHK1).
// A check reads none: the body facts it needs are a generated table
// (bodyTable), so TestCheckWorkGrowsWithImports holds the count still
// across a check. It counts work, never time.
func SourceReads() int64 { return sourceReads.Load() }

// Path is the import path of runtime/v1.
const Path = runtimefiles.Module + "/runtime/v1"

// Leaves are the leaf packages of runtime/v1, by name: the package Path/LEAF
// in the directory runtime/v1/LEAF (binsize BS1). A leaf holds the bodies
// whose Go packages no other body needs (crypto/sha256, encoding/csv,
// os/exec, math/rand/v2, net/http, encoding/json, log/slog): the Go linker keeps the init task of every
// imported package, so a program imports a leaf only when it calls one of
// its bodies, and a program that calls none links none of those packages.
// A leaf may import runtime/v1; runtime/v1 imports no leaf. A name is
// unique across runtime/v1 and its leaves (sourceDecls), so a body is named
// by its Go name alone, as before, and PackageOf finds its package.
var Leaves = []string{"csv", "digest", "exec", "http", "rand", "redacted", "rpc"}

// HostText is the import path of the gofmt leaf, which makes fmt the
// runtime's text of a value the core cannot write without it (rt.Text,
// rt.TypedText; binsize BS2). It declares no body: a program imports it
// for its init alone, when it imports go or names a body of hostTextUsers.
const HostText = Path + "/gofmt"

// hostTextUsers are the exported declarations of runtime/v1 that can
// write a value with rt.TypedText: a machine's state in the defect of a
// timer that is not positive. TestHostTextUsersAreListed holds the list
// against the call graph of runtime/v1.
var hostTextUsers = []string{"MachineChild", "MachineStart", "MachineSupervise", "MachineTimerNotPositive", "MachineTimerPanic"}

// NeedsHostText reports whether a program that names the runtime/v1
// declaration name imports the gofmt leaf (HostText).
func NeedsHostText(name string) bool { return slices.Contains(hostTextUsers, name) }

// HostWalk is the import path of the hostwalk leaf, which gives the
// runtime its reflective walk of a recovered actor's state for the hosts
// the recover made (rt.Held; binsize BS8). It declares no body: a program
// imports it for its init alone, when it names a body of hostWalkUsers.
const HostWalk = Path + "/hostwalk"

// hostWalkUsers are the exported declarations of runtime/v1 that make a
// host (takeHost): only a host a recover made is walked for (heldHosts),
// so a program that makes none never walks. TestHostWalkUsersAreListed
// holds the list against the call graph.
var hostWalkUsers = []string{"NewHost"}

// NeedsHostWalk reports whether a program that names the runtime/v1
// declaration name imports the hostwalk leaf (HostWalk).
func NeedsHostWalk(name string) bool { return slices.Contains(hostWalkUsers, name) }

// Owns reports whether the Go package path is runtime/v1 or one of its
// leaves: the packages whose exported functions are std bodies.
func Owns(path string) bool {
	leaf, ok := strings.CutPrefix(path, Path+"/")
	return path == Path || ok && slices.Contains(Leaves, leaf)
}

// taskStarters are the exported bodies of runtime/rt (named "rt.F"),
// runtime/v1 and its leaves whose code may start a goroutine: a go
// statement, or rt.Go and the task spawn it reaches.
// TestTaskStartersAreListed holds the table against the typed call graph
// of runtime/rt, runtime/v1 and the leaves. It errs toward a longer table:
// only a goroutine its review found runs no program code (the stdin
// reader, quietGoroutines) is left out; a reader of a child process's
// output still counts. The table serves the compiler only (FORK-REFFUSE),
// so it lives here, outside the runtime a program links.
var taskStarters = map[string]bool{
	"After": true, "ExecReplay": true, "ExecRun": true, "ExecSpawn": true, "ExecStart": true, "ExecWaitFor": true, "Go": true,
	"HTTPDo": true, "HTTPDoInto": true, "HTTPFetch": true, "HTTPFetchInto": true, "HTTPFetchLocal": true, "HTTPFetchLocalInto": true, "HTTPServe": true,
	"MachineChild": true, "MachineStart": true, "MachineSupervise": true,
	"RPCCall": true, "RPCExitLines": true, "RPCExits": true, "TasksGo": true, "TasksGoOwned": true, "TasksRace": true, "TasksTransform": true,
	"rt.After": true, "rt.AfterSpan": true, "rt.Go": true, "rt.GoMasked": true, "rt.GoShielded": true, "rt.MapSpan": true, "rt.RaceSpan": true,
}

// StartsTasks reports whether the body name of the runtime package path
// ("Go", "Queue.Push"; runtime/rt's, as the prelude's Sleep binds) may
// start a goroutine (taskStarters). known is false for a path that is not
// the runtime's: its body was not reviewed, and starts is true. A program
// none of whose packages binds such a body runs its code on one task
// (check.StartsTasks), so no sync.Ref of it is reached from two goroutines
// at once.
func StartsTasks(path, name string) (starts, known bool) {
	switch {
	case path == rtPath:
		return taskStarters["rt."+name], true
	case Owns(path):
		return taskStarters[name], true
	case slices.Contains(PureImports, path):
		return false, true // a pure Go package computes on values
	}
	return true, false
}

// callbacksOnly reports whether the function g, of shape b, runs no unknown
// code but its own function parameters (Body.CallbacksOnly). It takes no
// hidden parameter (no task: it never polls) and at least one function,
// whose shape takes none either. Every call in its body is one of:
//   - a call of one of those parameters (in its own body only);
//   - a Go builtin (panic, len, …);
//   - rt.PointRunning, the explorer's scheduling point;
//   - a member of a pure Go package (PureImports);
//   - Lock or Unlock on a field whose type is sync.Mutex or sync.RWMutex;
//   - a function or method of the package, whose body is held to the same
//     rule with no callback of its own (every method of that name).
//
// A go statement, a function literal or any other call (a function value,
// an interface's method, another package's function) refuses it. The rule
// reads syntax only, so it errs toward refusing.
func callbacksOnly(g goDecl, b Body) bool {
	if g.fn.Recv != nil || len(b.Hidden) > 0 || g.index == nil {
		return false
	}
	var callbacks []string
	for _, p := range b.Params {
		if p.Func != nil && len(p.Func.Hidden) > 0 {
			return false
		}
	}
	for _, field := range g.fn.Type.Params.List {
		if _, ok := field.Type.(*ast.FuncType); ok {
			for _, id := range field.Names {
				callbacks = append(callbacks, id.Name)
			}
		}
	}
	if len(callbacks) == 0 {
		return false
	}
	ok := true
	seen := map[ast.Node]bool{}
	var walk func(body ast.Node, locals map[string]string, callbacks []string)
	walk = func(body ast.Node, locals map[string]string, callbacks []string) {
		if seen[body] {
			return
		}
		seen[body] = true
		ast.Inspect(body, func(n ast.Node) bool {
			if !ok {
				return false
			}
			switch n := n.(type) {
			case *ast.GoStmt, *ast.FuncLit:
				ok = false
			case *ast.CallExpr:
				switch fn := ast.Unparen(n.Fun).(type) {
				case *ast.Ident:
					switch {
					case slices.Contains(callbacks, fn.Name), types.Universe.Lookup(fn.Name) != nil:
					case len(g.index.funcs[fn.Name]) > 0:
						for _, d := range g.index.funcs[fn.Name] {
							walk(d.node.(*ast.FuncDecl).Body, d.locals, nil)
						}
					default:
						ok = false
					}
				case *ast.IndexExpr, *ast.IndexListExpr:
					ok = false // an instantiated call: read the plain form only
				case *ast.SelectorExpr:
					ok = callbackSelector(fn, locals, g.index, func(m reachDecl) { walk(m.node.(*ast.FuncDecl).Body, m.locals, nil) })
				default:
					ok = false
				}
			}
			return ok
		})
	}
	walk(g.fn.Body, g.locals, callbacks)
	return ok
}

// callbackSelector reports whether the call of fn, a selector, keeps a
// body callbacksOnly: rt.PointRunning, a pure Go package's member, Lock or
// Unlock of a mutex field, or a method of the package (each one walked by
// method).
func callbackSelector(fn *ast.SelectorExpr, locals map[string]string, index *declIndex, method func(reachDecl)) bool {
	if id, ok := fn.X.(*ast.Ident); ok {
		if p, ok := locals[id.Name]; ok {
			return p == rtPath && fn.Sel.Name == "PointRunning" || slices.Contains(PureImports, p)
		}
	}
	if fn.Sel.Name == "Lock" || fn.Sel.Name == "Unlock" {
		if f, ok := fn.X.(*ast.SelectorExpr); ok {
			ts := index.fields[f.Sel.Name]
			return len(ts) > 0 && !slices.ContainsFunc(ts, func(t string) bool { return t != "sync.Mutex" && t != "sync.RWMutex" })
		}
		return false
	}
	ms := index.methods[fn.Sel.Name]
	for _, m := range ms {
		method(m)
	}
	return len(ms) > 0
}

// PackageOf returns the import path of the package of runtime/v1 or its
// leaves that declares the exported Go declaration name ("HexEncode",
// "Stream.IntN", "HexMalformed"), or "" when none does.
func PackageOf(name string) string {
	decls, err := sourceDecls()
	if err != nil {
		return ""
	}
	return decls[name].pkg
}

// BodyIn is BodyOf for an extern that names its body in the package path:
// it fails when the body named name is in another package.
func BodyIn(path, name string) (Body, error) {
	body, err := BodyOf(name)
	if err == nil && body.Package != path {
		return Body{}, fmt.Errorf("runtime/v1: the body %s is in %s, not in %s", name, body.Package, path)
	}
	return body, err
}

// parseSources parses Source and the source of each leaf: the declarations
// of runtime/v1 and its leaves, a name unique across them.
func parseSources() (goDecls, error) {
	decls, err := parseDecls(Source, Path)
	if err != nil {
		return nil, err
	}
	for _, leaf := range Leaves {
		path := Path + "/" + leaf
		leafDecls, err := parseDecls(runtimefiles.Package("v1/"+leaf), path)
		if err != nil {
			return nil, err
		}
		for name, d := range leafDecls {
			if other, ok := decls[name]; ok {
				return nil, fmt.Errorf("runtime/v1: %s is declared in %s and in %s; a body name is unique across runtime/v1 and its leaves", name, other.pkg, path)
			}
			decls[name] = d
		}
	}
	return decls, nil
}

// goDecl is one exported function, method or type of a parsed package,
// with the local name its file gives runtime/rt, the import paths of its
// file, and the package's names of functions and variables at top level.
type goDecl struct {
	// pkg is the import path of the declaring package: Path or a leaf;
	// "" for a trusted module's own package (ReadBodies).
	pkg string
	fn  *ast.FuncDecl
	typ *ast.TypeSpec
	// q names runtime/rt and runtime/v1 as the file writes them (quals).
	q       quals
	imports []string
	// locals are the file's import paths by the local name it gives them.
	locals map[string]string
	values map[string]bool // shared by every goDecl of one parse
	index  *declIndex      // shared by every goDecl of one parse
}

// declIndex holds every top-level function and variable of a parsed
// package, exported or not, by name, with its file's local import names:
// the graph hostReach walks.
type declIndex struct {
	funcs, vars map[string][]reachDecl
	// methods are the package's methods by name, of any type, exported or
	// not; fields are the types of its struct fields by field name, as
	// written (callbacksOnly).
	methods map[string][]reachDecl
	fields  map[string][]string
}

// reachDecl is one declaration that hostReach may visit.
type reachDecl struct {
	node   ast.Node
	locals map[string]string
}

// goDecls are the exported functions, methods and types of a package's
// non-test files, by name ("Go", "Queue.Push", "Closed").
type goDecls map[string]goDecl

// GoType is the shape of an exported type of Source, which an Ergo type
// declaration names as its Go type (`extern go …/runtime/v1.Closed type
// Closed {}`; docs/spec/stdlib.md, The body contract; STD-NOPRIV NP4c).
// The declaration states the binding, so no table keyed by an Ergo name
// says which std type is which Go type.
type GoType struct {
	// Arity is the number of its type parameters.
	Arity int
	// Struct reports a plain struct type (no alias, no embedded field),
	// whose field names are Fields, in order.
	Struct bool
	Fields []string
	// Package is the import path of the type's package: runtime/v1 (Path)
	// or one of its leaves (Leaves).
	Package string
	// Basic is the predeclared Go type a defined type is over
	// (`type Code int`), or "".
	Basic string
}

// TypeOf returns the shape of the exported type name of Source, and
// whether there is one. It reads the generated table (typeTable), so no
// check parses Source (CHK1).
func TypeOf(name string) (GoType, bool) {
	i, ok := slices.BinarySearchFunc(typeTable, name, func(r typeRow, name string) int { return strings.Compare(r.name, name) })
	if !ok {
		return GoType{}, false
	}
	return typeTable[i].typ, true
}

// typeRow is one row of typeTable: a TypeOf name and its shape.
type typeRow struct {
	name string
	typ  GoType
}

// TypeIn is TypeOf for a declaration that names the type in the package
// path: there is none when the type is in another package (BodyIn).
func TypeIn(path, name string) (GoType, bool) {
	t, ok := TypeOf(name)
	return t, ok && t.Package == path
}

// goType is the shape of the exported type name of the parse.
func (d goDecls) goType(name string) (GoType, bool) {
	g, ok := d[name]
	if !ok || g.typ == nil {
		return GoType{}, false
	}
	t := GoType{Arity: g.typ.TypeParams.NumFields(), Package: g.pkg}
	if fields, err := d.structFieldsOf(name, t.Arity); err == nil {
		t.Struct = true
		if len(fields) > 0 {
			t.Fields = fields
		}
	}
	if id, ok := g.typ.Type.(*ast.Ident); ok && !g.typ.Assign.IsValid() && types.Universe.Lookup(id.Name) != nil {
		if _, basic := types.Universe.Lookup(id.Name).Type().(*types.Basic); basic {
			t.Basic = id.Name
		}
	}
	return t, true
}

// StructFields returns the field names, in order, of the exported struct
// type named name in Source. A record whose declaration names a
// Go type of Source (TypeOf) has that struct's fields.
// It fails when there is no such struct type.
func StructFields(name string) ([]string, error) {
	return StructFieldsOf(name, 0)
}

// StructFieldsOf is StructFields for a declaration with arity type
// parameters. A generic std storage record binds a generic Go record;
// matching arity prevents accidentally binding an instance to a plain type.
func StructFieldsOf(name string, arity int) ([]string, error) {
	decls, err := sourceDecls()
	if err != nil {
		return nil, err
	}
	return decls.structFieldsOf(name, arity)
}

func (d goDecls) structFields(name string) ([]string, error) {
	return d.structFieldsOf(name, 0)
}

func (d goDecls) structFieldsOf(name string, arity int) ([]string, error) {
	g, ok := d[name]
	if !ok || g.typ == nil {
		return nil, fmt.Errorf("runtime/v1: no exported Go type %s", name)
	}
	st, ok := g.typ.Type.(*ast.StructType)
	if !ok || g.typ.Assign.IsValid() || g.typ.TypeParams.NumFields() != arity {
		return nil, fmt.Errorf("runtime/v1: %s is not a non-generic struct type", name)
	}
	fields := []string{}
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			return nil, fmt.Errorf("runtime/v1: %s embeds a field", name)
		}
		for _, n := range f.Names {
			fields = append(fields, n.Name)
		}
	}
	return fields, nil
}

// parseDecls parses every non-test Go file at the root of fsys, the package
// whose import path is pkg: runtime/v1's own package (or a fixture of it),
// whose hidden types are unqualified, or one of its leaves, which names
// them through its import of runtime/v1.
func parseDecls(fsys fs.FS, pkg string) (goDecls, error) {
	return parseDeclsIn(fsys, pkg == Path, pkg)
}

// parseDeclsIn parses every non-test Go file at the root of fsys, the
// package pkg: v1's own package when own, or another package, which names
// v1's hidden types through its import of runtime/v1.
func parseDeclsIn(fsys fs.FS, own bool, pkg string) (goDecls, error) {
	names, err := fs.Glob(fsys, "*.go")
	if err != nil {
		return nil, err
	}
	decls := goDecls{}
	values := map[string]bool{}
	index := &declIndex{funcs: map[string][]reachDecl{}, vars: map[string][]reachDecl{}, methods: map[string][]reachDecl{}, fields: map[string][]string{}}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		// Comments carry the PureMark.
		f, err := parser.ParseFile(fset, name, data, parser.SkipObjectResolution|parser.ParseComments)
		if err != nil {
			return nil, err
		}
		q := quals{}
		if own {
			q.v1 = "."
		}
		var imports []string
		locals := map[string]string{}
		for _, imp := range f.Imports {
			p, _ := strconv.Unquote(imp.Path.Value)
			imports = append(imports, p)
			local := importName(p)
			if imp.Name != nil {
				local = imp.Name.Name
			}
			locals[local] = p
			if p == rtPath {
				q.rt = local
			}
			if p == Path && !own {
				q.v1 = local
			}
		}
		for _, d := range f.Decls {
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.TYPE {
				for _, s := range gd.Specs {
					if st, ok := s.(*ast.TypeSpec).Type.(*ast.StructType); ok {
						for _, field := range st.Fields.List {
							for _, n := range field.Names {
								index.fields[n.Name] = append(index.fields[n.Name], types.ExprString(field.Type))
							}
						}
					}
					if ts := s.(*ast.TypeSpec); ts.Name.IsExported() {
						decls[ts.Name.Name] = goDecl{pkg: pkg, typ: ts, q: q, imports: imports, locals: locals, values: values, index: index}
					}
				}
				continue
			}
			if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				for _, s := range gd.Specs {
					for _, n := range s.(*ast.ValueSpec).Names {
						if n.Name == "_" {
							continue // `var _ = x` (unsupported_os.go) names no value a body can read
						}
						values[n.Name] = true
						index.vars[n.Name] = append(index.vars[n.Name], reachDecl{s, locals})
					}
				}
				continue
			}
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			if fn.Recv == nil {
				values[fn.Name.Name] = true
				index.funcs[fn.Name.Name] = append(index.funcs[fn.Name.Name], reachDecl{fn, locals})
			} else {
				index.methods[fn.Name.Name] = append(index.methods[fn.Name.Name], reachDecl{fn, locals})
			}
			if !fn.Name.IsExported() {
				continue
			}
			key := fn.Name.Name
			if fn.Recv != nil && len(fn.Recv.List) == 1 {
				key = recvName(fn.Recv.List[0].Type) + "." + key
			}
			decls[key] = goDecl{pkg: pkg, fn: fn, q: q, imports: imports, locals: locals, values: values, index: index}
		}
	}
	return decls, nil
}

// importName is the name an import of path gives its package with no
// name of its own: the last element, or the one before a major version
// element ("rand" for math/rand/v2), as Go's packages declare.
func importName(path string) string {
	elems := strings.Split(path, "/")
	last := elems[len(elems)-1]
	if len(elems) > 1 && len(last) > 1 && last[0] == 'v' && strings.Trim(last[1:], "0123456789") == "" {
		return elems[len(elems)-2]
	}
	return last
}

// recvName is the base type name of a receiver: Queue for *Queue[T].
func recvName(e ast.Expr) string {
	for {
		switch x := e.(type) {
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.IndexListExpr:
			e = x.X
		case *ast.Ident:
			return x.Name
		default:
			return ""
		}
	}
}

func (d goDecls) body(name string) (Body, error) {
	g, ok := d[name]
	if !ok || g.fn == nil {
		return Body{}, fmt.Errorf("runtime/v1: no exported Go body %s", name)
	}
	b, err := goShape(g.fn.Type, g.q)
	if err != nil {
		return Body{}, fmt.Errorf("runtime/v1: %s: %w", name, err)
	}
	b.Package = g.pkg
	if b.TypeParams, err = d.typeParams(g.fn); err != nil {
		return Body{}, fmt.Errorf("runtime/v1: %s: %w", name, err)
	}
	b.Host = marked(g.fn, HostMark)
	if marked(g.fn, PureMark) {
		if b.Host {
			return Body{}, fmt.Errorf("runtime/v1: %s is marked both %s and %s", name, PureMark, HostMark)
		}
		if why := pureRefusal(g, b); why != "" {
			return Body{}, fmt.Errorf("runtime/v1: %s is marked %s, but %s", name, PureMark, why)
		}
		b.Pure = true
	}
	b.CallbacksOnly = !b.Host && callbacksOnly(g, b)
	if !b.Host {
		if via := hostReach(g); via != "" {
			return Body{}, fmt.Errorf("runtime/v1: %s reaches host state (%s) but is not marked %s", name, via, HostMark)
		}
	}
	for _, f := range []struct {
		mark, what string
		to         *string
	}{{OwnedMark, "owned form", &b.Owned}, {CheckMark, "checking form", &b.Check}, {ViewMark, "view form", &b.View}} {
		form := directiveName(g.fn, f.mark)
		if form == "" {
			continue
		}
		o, ok := d[form]
		if !ok || o.fn == nil || o.fn.Recv != nil || g.fn.Recv != nil {
			return Body{}, fmt.Errorf("runtime/v1: %s names the %s %s, which is no exported function", name, f.what, form)
		}
		ob, err := goShape(o.fn.Type, o.q)
		if err != nil {
			return Body{}, fmt.Errorf("runtime/v1: %s: %w", form, err)
		}
		if ob.TypeParams, err = d.typeParams(o.fn); err != nil {
			return Body{}, fmt.Errorf("runtime/v1: %s: %w", form, err)
		}
		if len(b.Params) == 0 || !sameShape(b, ob) {
			return Body{}, fmt.Errorf("runtime/v1: the %s %s of %s has another shape", f.what, form, name)
		}
		*f.to = form
	}
	if err := policy(g.fn, &b); err != nil {
		return Body{}, fmt.Errorf("runtime/v1: %s: %w", name, err)
	}
	return b, nil
}

// policy reads the calling-policy directives of fn's doc comment into b
// (WaitMark, ReleaseMark, BridgeMark): each at most once, a known kind, and
// a body whose policy takes the caller's task takes it as a hidden
// argument.
func policy(fn *ast.FuncDecl, b *Body) error {
	if fn.Doc == nil {
		return nil
	}
	seen := map[string]bool{}
	for _, c := range fn.Doc.List {
		for _, mark := range []string{WaitMark, ReleaseMark, BridgeMark} {
			arg, ok := strings.CutPrefix(c.Text, mark)
			if !ok {
				continue
			}
			if seen[mark] {
				return fmt.Errorf("%s is written twice", strings.TrimSpace(mark))
			}
			seen[mark] = true
			fields := strings.Fields(arg)
			switch mark {
			case WaitMark:
				caller, known := WaitKinds[arg]
				if len(fields) != 1 || !known {
					return fmt.Errorf("%s%s names no wait kind (%s)", WaitMark, arg, kindList(WaitKinds))
				}
				if caller && !slices.Contains(b.Hidden, CallerTask) {
					return fmt.Errorf("it waits by %s on the caller's task but takes no hidden *rt.Task", arg)
				}
				b.Wait = arg
			case ReleaseMark:
				caller, known := ReleaseRoutes[arg]
				if len(fields) != 1 || !known {
					return fmt.Errorf("%s%s names no release route (%s)", ReleaseMark, arg, kindList(ReleaseRoutes))
				}
				if caller && !slices.Contains(b.Hidden, CallerTask) {
					return fmt.Errorf("it releases on the caller's task but takes no hidden *rt.Task")
				}
				b.Release = arg
			case BridgeMark:
				if len(fields) != 2 {
					return fmt.Errorf("%s takes a Go target and a provider", strings.TrimSpace(BridgeMark))
				}
				b.BridgeTarget, b.BridgeProvider = fields[0], fields[1]
			}
		}
	}
	if (b.Release != "" || b.BridgeTarget != "") && b.Wait == "" {
		return fmt.Errorf("it states a release or a bridge but no %s", strings.TrimSpace(WaitMark))
	}
	return nil
}

// kindList is the sorted keys of kinds, for a refusal.
func kindList(kinds map[string]bool) string {
	return strings.Join(slices.Sorted(maps.Keys(kinds)), ", ")
}

// sameShape reports whether a and b have one Go shape, with no function
// parameter.
func sameShape(a, b Body) bool {
	if !slices.Equal(a.TypeParams, b.TypeParams) || !slices.Equal(a.Hidden, b.Hidden) || !slices.Equal(a.Results, b.Results) || len(a.Params) != len(b.Params) {
		return false
	}
	for i, p := range a.Params {
		q := b.Params[i]
		if p.Type != q.Type || p.Func != nil || p.Funcs != nil || q.Func != nil || q.Funcs != nil {
			return false
		}
	}
	return true
}

// directiveName is the name a directive line of fn's doc comment that
// starts with mark (OwnedMark, CheckMark) gives, or "".
func directiveName(fn *ast.FuncDecl, mark string) string {
	if fn.Doc == nil {
		return ""
	}
	for _, c := range fn.Doc.List {
		if name, ok := strings.CutPrefix(c.Text, mark); ok {
			return strings.TrimSpace(name)
		}
	}
	return ""
}

// marked reports a function whose doc comment holds the directive line.
func marked(fn *ast.FuncDecl, directive string) bool {
	if fn.Doc == nil {
		return false
	}
	for _, c := range fn.Doc.List {
		if c.Text == directive {
			return true
		}
	}
	return false
}

// hostReach names the first host member (hostMember) that the body g
// reaches, or "". It walks the body and every declaration of the package
// the body names, at any depth: a top-level function or variable by its
// name, and a method by its name on any receiver, since the walk has no
// types (so it may visit more than the call reaches, never less). A
// selector on an import names a member of that package. Calls into
// runtime/rt and through a function or interface value are not followed:
// the declaration is the claim there (a Sleeper's Sleep).
func hostReach(g goDecl) string {
	seen := map[ast.Node]bool{}
	queue := []reachDecl{{g.fn, g.locals}}
	via := ""
	for len(queue) > 0 && via == "" {
		d := queue[0]
		queue = queue[1:]
		if seen[d.node] {
			continue
		}
		seen[d.node] = true
		var visit func(n ast.Node) bool
		visit = func(n ast.Node) bool {
			if via != "" {
				return false
			}
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok {
					if p, ok := d.locals[id.Name]; ok {
						if hostMember(p, x.Sel.Name) {
							via = p + "." + x.Sel.Name
						}
						return false
					}
				}
				ast.Inspect(x.X, visit)
				return false
			case *ast.Ident:
				if g.index != nil {
					queue = append(queue, g.index.funcs[x.Name]...)
					queue = append(queue, g.index.vars[x.Name]...)
				}
			}
			return true
		}
		ast.Inspect(d.node, visit)
	}
	return via
}

// pureRefusal is why the marked body g, of shape b, may not be pure, or "".
// The mark is a reviewed claim; these rules are its mechanical part. The
// body is a top-level function that takes no hidden argument and no
// function. Its file imports only PureImports and the packages of
// PureImportHostMembers, and the body names none of those packages'
// host-reading members, so no host state is in reach. Its body names no function or variable of this package at top
// level, so it reaches no other body and no package state; and it starts no
// goroutine and uses no channel.
func pureRefusal(g goDecl, b Body) string {
	if g.fn.Recv != nil {
		return "it is a method; only a function may be pure"
	}
	for _, p := range g.imports {
		if _, guarded := PureImportHostMembers[p]; !slices.Contains(PureImports, p) && !guarded {
			return fmt.Sprintf("its file imports %s, which is not in %v", p, PureImports)
		}
	}
	for local, p := range g.locals {
		if local == "." && len(PureImportsExcept[p]) > 0 {
			return fmt.Sprintf("its file dot-imports %s, whose members %v reach the host", p, PureImportsExcept[p])
		}
	}
	if len(b.Hidden) > 0 {
		return fmt.Sprintf("it takes the hidden %s parameter", b.Hidden[0])
	}
	for i, p := range b.Params {
		if p.Func != nil {
			return fmt.Sprintf("its parameter %d is a function, whose code is unknown", i+1)
		}
	}
	var host []string
	for _, p := range g.imports {
		host = append(host, PureImportHostMembers[p]...)
	}
	why := ""
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		if why != "" {
			return false
		}
		switch x := n.(type) {
		case *ast.SelectorExpr:
			if slices.Contains(host, x.Sel.Name) {
				why = fmt.Sprintf("its body names %s, which reads host state (PureImportHostMembers)", x.Sel.Name)
				return false
			}
			// x.Sel names a field, a method or an imported package's
			// member, never a top-level name of this package; x.X is
			// walked by the same rules, nested selectors included.
			if id, ok := x.X.(*ast.Ident); ok && slices.Contains(PureImportsExcept[g.locals[id.Name]], x.Sel.Name) {
				why = fmt.Sprintf("its body names %s.%s, which reaches the host (PureImportsExcept)", id.Name, x.Sel.Name)
				return false
			}
			ast.Inspect(x.X, visit)
			return false
		default:
			return pureNode(n, g.values, &why)
		}
	}
	ast.Inspect(g.fn.Body, visit)
	return why
}

// pureNode sets why when n breaks the body rule of pureRefusal, and
// reports whether to inspect n's children. An identifier that a local
// declaration shadows is refused too: the rule is conservative.
func pureNode(n ast.Node, values map[string]bool, why *string) bool {
	switch x := n.(type) {
	case *ast.Ident:
		if values[x.Name] {
			*why = fmt.Sprintf("its body names %s, a top-level function or variable of the package", x.Name)
		}
	case *ast.GoStmt:
		*why = "its body starts a goroutine"
	case *ast.SendStmt, *ast.SelectStmt:
		*why = "its body uses a channel"
	case *ast.UnaryExpr:
		if x.Op == token.ARROW {
			*why = "its body uses a channel"
		}
	}
	return *why == ""
}

// typeParams are a function's own type parameters, or a method's: the
// names its receiver gives them, with the constraints of the receiver
// type's declaration.
func (d goDecls) typeParams(fn *ast.FuncDecl) ([]TypeParam, error) {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return fieldParams(fn.Type.TypeParams, nil), nil
	}
	recv := fn.Recv.List[0].Type
	base := recvName(recv)
	g, ok := d[base]
	if !ok || g.typ == nil {
		return nil, fmt.Errorf("the receiver type %s is not declared", base)
	}
	if star, ok := recv.(*ast.StarExpr); ok {
		recv = star.X
	}
	var names []string
	switch x := recv.(type) {
	case *ast.IndexExpr:
		names = append(names, types.ExprString(x.Index))
	case *ast.IndexListExpr:
		for _, ix := range x.Indices {
			names = append(names, types.ExprString(ix))
		}
	}
	decl := fieldParams(g.typ.TypeParams, nil)
	if len(names) != len(decl) {
		return nil, fmt.Errorf("the receiver names %d type parameters of %s's %d", len(names), base, len(decl))
	}
	return fieldParams(g.typ.TypeParams, names), nil
}

// fieldParams lists a type-parameter list, renamed by names when given.
func fieldParams(list *ast.FieldList, names []string) []TypeParam {
	if list == nil {
		return nil
	}
	var out []TypeParam
	for _, f := range list.List {
		for _, n := range f.Names {
			name := n.Name
			if names != nil {
				name = names[len(out)]
			}
			out = append(out, TypeParam{Name: name, Constraint: types.ExprString(f.Type)})
		}
	}
	return out
}

// goShape reads a Go function type under the hidden-argument convention.
func goShape(ft *ast.FuncType, q quals) (Body, error) {
	var b Body
	next := 0 // the index in hiddenOrder a further hidden parameter may take
	for _, field := range ft.Params.List {
		n := max(len(field.Names), 1)
		for range n {
			h, hidden := hiddenOf(field.Type, q)
			switch {
			case hidden && len(b.Params) > 0:
				return Body{}, fmt.Errorf("the hidden %s parameter follows an Ergo parameter", h)
			case hidden:
				i := slices.Index(hiddenOrder, h)
				if i < next {
					return Body{}, fmt.Errorf("the hidden %s parameter is out of order or repeated (order: %v)", h, hiddenOrder)
				}
				next = i + 1
				b.Hidden = append(b.Hidden, h)
			default:
				p := Param{Type: types.ExprString(field.Type)}
				if inner, ok := field.Type.(*ast.FuncType); ok {
					fb, err := goShape(inner, q)
					if err != nil {
						return Body{}, fmt.Errorf("function parameter %d: %w", len(b.Params)+1, err)
					}
					p.Func = &fb
				}
				if at, ok := field.Type.(*ast.ArrayType); ok && at.Len == nil {
					if inner, ok := at.Elt.(*ast.FuncType); ok {
						fb, err := goShape(inner, q)
						if err != nil {
							return Body{}, fmt.Errorf("function slice parameter %d: %w", len(b.Params)+1, err)
						}
						p.Funcs = &fb
					}
				}
				b.Params = append(b.Params, p)
			}
		}
	}
	if ft.Results != nil {
		for _, field := range ft.Results.List {
			for range max(len(field.Names), 1) {
				b.Results = append(b.Results, types.ExprString(field.Type))
			}
		}
	}
	return b, nil
}

// quals are the names a file gives runtime/rt and runtime/v1: rt is its
// local name of runtime/rt or ""; v1 is "." in runtime/v1's own files,
// whose hidden types are unqualified, its local name of runtime/v1 in
// another package's file, or "" in a file that imports neither.
type quals struct{ rt, v1 string }

// v1Type reports whether e names runtime/v1's type name as the file
// writes it: name in v1's own files, v1.name in another package's.
func (q quals) v1Type(e ast.Expr, name string) bool {
	switch x := e.(type) {
	case *ast.Ident:
		return q.v1 == "." && x.Name == name
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		return ok && q.v1 != "" && q.v1 != "." && id.Name == q.v1 && x.Sel.Name == name
	}
	return false
}

// hiddenOf names the hidden parameter whose Go type e is: *Scope, Site,
// *rt (the file's name for runtime/rt).Task, Sleeper, GraphOf,
// ContextPackage or Releaser[T], v1's types qualified as the file names v1 (quals).
func hiddenOf(e ast.Expr, q quals) (Hidden, bool) {
	switch x := e.(type) {
	case *ast.IndexExpr:
		if q.v1Type(x.X, "Releaser") {
			return ResultRelease, true
		}
	case *ast.StarExpr:
		if q.v1Type(x.X, "Scope") {
			return Frame, true
		}
		if y, ok := x.X.(*ast.SelectorExpr); ok {
			if id, ok := y.X.(*ast.Ident); ok && q.rt != "" && id.Name == q.rt && y.Sel.Name == "Task" {
				return CallerTask, true
			}
		}
	default:
		for name, h := range map[string]Hidden{"Site": CallSite, "Sleeper": CallerScheduler, "ContextPackage": ReadingPackage, "GraphOf": Graph} {
			if q.v1Type(e, name) {
				return h, true
			}
		}
	}
	return "", false
}
