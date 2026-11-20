package lower

import (
	"go/constant"
	"slices"
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// Bodies (spec D4). Statements lower to Go statements in the source
// function's own Go function: a with block, a catch and a match are Go
// blocks and switches inside it, never closures, so return, try and defer
// keep their frame. Every operand is evaluated once, left to right
// (expr.go); a statement that yields no Go value is written for its
// effects alone.

// frame is the Go function being written: a declared function or a
// function literal.
type frame struct {
	result   check.Type // nil when it returns no value
	fallible bool
	// unit marks a function value with no result: its Go form returns
	// struct{}{} before the error, the uniform shape (typeCtx.funcType;
	// errReturn writes each such return).
	unit bool
	// scope is the Go name of the frame scope, "" when the frame opens
	// none (stage D3b, Rule 2).
	scope string
	// with is the Go name of the scope of the innermost owning with around
	// the code being written, "" outside one (calls.go, with): the scope
	// that owns the tasks the code starts or receives (frameScope).
	with string
	// polls reports a frame whose footprint is not empty (Info.Footprints;
	// runtime.md, I1): it checks for a stop before each capability call's
	// operands and at the end of each loop iteration. Entry placement is a separate checker
	// fact read by entryPoll. A pure frame has no point.
	polls bool
	// law marks a law's own frame in the test build (tests.go, lawDecl):
	// its Go result is bool, and a returned value of a defined type over
	// bool converts to it.
	law bool
	// plain marks a frame that opens its scope only for its owned values
	// (release.go): its end is no interruption point (v1.NewOwnerScope).
	plain bool
	// static is the state of a plain frame lowered in the static release
	// form (static.go, P-L8); nil for the list form.
	static *staticFrame
	// inline marks the frame of an inlined body (inline.go): a return
	// assigns its site's variables and jumps past its block.
	inline *inlineRet
	// slot marks the body of a slot variant (slot.go): a return writes
	// its variant through the slot pointers and returns the tag.
	slot *scalarLocal
}

// newFrame is the only frame constructor. Every frame-opening path uses it,
// so the source-derived frame catalog sees new paths at their call sites.
func newFrame(result check.Type, fallible, polls bool) *frame {
	return &frame{result: result, fallible: fallible, polls: polls}
}

// framePolls reads the footprint the checker recorded for a frame's key
// (Info.Footprints) from info, the package that declares it. The lowering
// never derives a footprint: a frame with no entry is a checker bug.
func framePolls(info *check.Info, key syntax.Node) bool {
	return !frameFootprint(info, key).Empty()
}

func frameFootprint(info *check.Info, key syntax.Node) check.Footprint {
	fp, ok := info.Footprints[key]
	if !ok {
		ice(key, "a frame with no Footprints entry")
	}
	return fp
}

// entryPoll reads the checker's placement fact. Call after the environment
// and any owned frame scope are bound, before executing the source body.
func (fc *funcCtx) entryPoll(info *check.Info, key syntax.Node) {
	if frameFootprint(info, key).EntryPoll {
		fc.at(key)
		fc.poll(key)
	}
}

// poll writes the interruption point of an impure frame (runtime.md, I1):
// the running task's Check, which unwinds the task once it is asked to stop
// outside a mask. A pure frame writes nothing.
func (fc *funcCtx) poll(site syntax.Node) {
	if fc.frame == nil {
		ice(site, "an interruption point outside a frame")
	}
	if fc.frame.polls {
		fc.line(taskOf(fc.envExpr(site)) + ".Check()")
	}
}

// loopCtx is an enclosing for loop: break and continue inside a match,
// which lowers to a Go switch, name it by a label (spec D4: match does not
// own break and continue).
type loopCtx struct {
	label    string
	switches int // Go switches between the loop and the current statement
	// next labels the back-edge poll that ends each iteration of a polling
	// loop: a continue jumps to it (loopBody). Empty until a continue needs it.
	next string
	// polled: every iteration that reaches the back edge has polled
	// through a callee, so the loop takes no back-edge poll and its
	// continue is Go's (pollplace.go).
	polled bool
}

// funcCtx writes one Go function body.
type funcCtx struct {
	// tupleInto is the tuple let whose arm tail is the call being lowered
	// (tuplelet.go): an inlined body of that call writes its names.
	tupleInto *tupleInto
	typeCtx
	// inGroup is the component call whose own call is being written
	// inside its group (uigroup.go), so that call is not a group again.
	inGroup *syntax.CallExpr
	// preset holds the Go locals a component call's computed arguments
	// were evaluated into before its group (uigroup.go): its own call
	// reads them, so each argument is evaluated once.
	preset map[syntax.Expr]string
	scope  *namer
	out    *strings.Builder
	depth  int
	locals map[*check.Var]string
	// cells are the immutable locals a let binds by a provider cell
	// conversion, with it (cells.go).
	cells map[*check.Var]check.Conversion
	// cellConcrete marks the cell locals declared by their adapter's Go
	// type (noteCell).
	cellConcrete map[*check.Var]bool
	// held are the owned locals a bodiless taking call hands off only once
	// it returns (release.go, holdTaken).
	held       map[*syntax.Ident]bool
	frame      *frame
	acquiring  *acquireFlow         // a native acquisition callback, in this same source frame
	stmtCall   *syntax.CallExpr     // the call callStmt lowers, whose value is dropped (drop.go, builtin delete)
	env        string               // the current environment pointer, which every Go function the lowering writes binds
	goDirect   map[syntax.Node]bool // Go functions of import go passed as Go's own to a Go function parameter (goCall)
	goCompare  []readsCompare       // the test build's compares of reads operands, written after their Go call (gofacts.go)
	directives bool
	// marks writes a cover mark where a body with directives writes its
	// //line directive (Unit.CoverMarks): a std body of a coverage build.
	marks bool
	loops []*loopCtx
	// tries counts the try expressions being lowered: inside one, every
	// fallible value propagates (196r: try covers the expression to its
	// right).
	tries int
	// failJump is the call whose inlined failing returns the site being
	// lowered places (failJump, inline.go): a catch's or a try's operand.
	failJump syntax.Expr
	// owner is the Ergo name of the source declaration being lowered (a
	// function, a package let, a context), the Func of its call identities
	// (#230); a function literal inherits it.
	owner string
	// lastPos is the position of the last //line directive written.
	lastPos syntax.Pos
	// lastNode is the node whose position lastPos is.
	lastNode syntax.Node
	// witness names the Go parameter that holds the operations of each of
	// the function's type parameters a method set constrains (witness.go).
	witness map[*check.TypeParam]string
	// static is the known witness of a copy for one (witspec.go): its
	// operations are called directly.
	static map[*check.TypeParam]*check.Witness
	// header counts the statement headers being lowered (header.go): inside
	// one, a composite literal of the TypeName form is parenthesized.
	header int
	// rawErr is the Go call whose error a plain catch takes unread
	// (plainCatch): the call leaves Go's error as it is, since only its
	// nil test is read (goErrorOf).
	rawErr syntax.Expr
	// returned is the owned local the frame is returning (retExpr): its
	// hand-off keeps its entry until the frame's exit is known
	// (release.go, v1.Returned).
	returned *syntax.Ident
	// inPlaceTail is the last value of an in-place literal, s or (x, s)
	// (refown.go, inPlaceLit): it returns x, or nothing.
	inPlaceTail syntax.Expr
	// Result positions of control expressions in a law frame. The selected
	// branch writes its position alongside its value; ordinary subexpressions
	// do not become the primary site of an enclosing comparison.
	resultSites map[syntax.Expr]string
	resultNames map[string]string
	// plain marks the callback parameters of a known variant, whose Go
	// type is the plain func(…) R, and plainLits the pure literals a call
	// passes to one (known.go).
	plain     map[*check.Var]bool
	plainLits map[*syntax.FuncLit]bool
	// inl is the inline site (plus one) of the code being written, which
	// its directives name (inline.go, tagPath); inlDepth counts the sites
	// around it; lits are the literals an inlined body's callback
	// parameters stand for; inlined is the value of the call callText
	// just inlined.
	inl      int
	inlDepth int
	// pendingKnown is the fold of the match whose subject is being
	// lowered, until its inlined call takes it (knownmatch.go).
	pendingKnown *knownMatch
	lits         map[*check.Var]*litSub
	// argOf is an inlined body's operand for each parameter, as the caller
	// wrote it (seen through the caller's own inlined parameters): a rule
	// that needs the operand's syntax, a literal or a constant, reads it
	// through the parameter (argSource; repeat.go).
	argOf   map[*check.Var]syntax.Expr
	inlined *operand
	// hot marks an inlined body whose site is on a loop path (inline.go,
	// onLoopPath): its own sites run once per iteration too.
	hot bool
	// recs are the record parameters of a copy for a known record and
	// the record each stands for (record.go).
	recs map[*check.Var]*knownRec
	// provs are the operation-type parameters of a copy for a known
	// provider and the provider each stands for (provider.go).
	provs map[*check.Var]*knownProv
	// scalarSet are the locals of the body being written that take the
	// scalar form, and scalars those declared so far (scalar.go).
	scalarSet map[*check.Var]bool
	scalars   map[*check.Var]*scalarLocal
	// joinAt is the join local each inlined call writes (scalar.go).
	joinAt map[*syntax.CallExpr]*scalarLocal
	// slotAt is the caller-frame slot each call may write instead of
	// returning a box, and slotTemps the match subjects so written
	// (slot.go).
	slotAt    map[*syntax.CallExpr]*slotSite
	slotTemps []*scalarLocal
	// heapVars are the bindings of a Map entry (getmatch.go): their parts
	// are boxes already on the heap (scalar.go, settled).
	heapVars map[*check.Var]bool
	// goGeneric reports a Go function with type parameters, where Go
	// declares no local type.
	goGeneric bool
	// heldOf maps the Go result variable of a lent if, match, catch or
	// with whose statement owns its value on some paths only
	// (Info.ArmHeld) to the Go flag that says this path made it;
	// heldExpr maps the expression to the same flag (armHeldVar).
	heldOf   map[string]string
	heldExpr map[syntax.Expr]string
	// armOf maps the Go result variable of a value form whose arms own
	// their value until the form ends (Info.ArmValues) to the form;
	// armDone holds the forms an arm registered in (armValueVar).
	armOf   map[string]syntax.Expr
	armDone map[syntax.Expr]bool
	// path is the statement lists around the code being written, each
	// with the inline growth its path has taken (growth.go).
	path []*growthAcct
	// bounds are the facts in force at the code being written (bounds.go).
	bounds []*boundFact
	// factLocal reports a local of the IR builder's body (ir_bounds.go),
	// which stable takes as it takes the emitter's locals; nil outside one.
	factLocal func(*check.Var) bool
}

func newFuncCtx(l *lowerer, scope *namer, directives bool) *funcCtx {
	return &funcCtx{typeCtx: typeCtx{l: l, params: map[*check.TypeParam]string{}}, out: &strings.Builder{}, scope: scope, locals: map[*check.Var]string{}, directives: directives, witness: map[*check.TypeParam]string{}}
}

// innerFuncCtx opens a new frame while retaining the enclosing signature's
// type bindings and witnesses. These facts and captured local names are
// shared; execution state (environment, frame, loops and tries) is fresh.
func (fc *funcCtx) innerFuncCtx() *funcCtx {
	return &funcCtx{typeCtx: fc.typeCtx, out: &strings.Builder{}, scope: fc.scope, locals: fc.locals, directives: fc.directives, marks: fc.marks, owner: fc.owner, witness: fc.witness, static: fc.static, hot: fc.onLoopPath()}
}

// line writes one Go line at the current depth.
func (fc *funcCtx) line(s string) {
	fc.out.WriteString(strings.Repeat("\t", fc.depth) + s + "\n")
}

// at writes the //line directive of n, so the Go lines that follow map to
// n's source line and column.
func (fc *funcCtx) at(n syntax.Node) {
	fc.site = n
	if fc.directives && n != nil && n.Pos().IsValid() {
		_, src, line, column := fc.l.at(n, n.Pos())
		fc.writeDir(Directive(fc.tagPath(src), line, column))
		fc.lastPos, fc.lastNode = n.Pos(), n
	} else if fc.marks && n != nil && n.Pos().IsValid() {
		if path, line, column, ok := fc.l.find(n, n.Pos()); ok {
			fc.out.WriteString(CoverMark(path, line, column))
		}
	}
}

// atSite prefixes val, the Go text of an operation that can raise a
// defect (an index or slice out of range, a division by zero, a negative
// shift count, a nil dereference), with the inline /*line*/ directive of
// pos, the operation's .ergo position. The defect then names that line
// exactly, on whatever Go line go/format puts the operation (stage C
// round 2 review m3).
func (fc *funcCtx) atSite(n syntax.Node, pos syntax.Pos, val string) string {
	if !fc.directives || !pos.IsValid() {
		return val
	}
	_, src, line, column := fc.l.at(n, pos)
	return InlineDirective(fc.tagPath(src), line, column) + val
}

func (fc *funcCtx) temp(base string) string { return fc.scope.alloc(base) }

// body writes a function body and closes it so Go sees every path end: a
// value-returning body that may fall off its end ends in a panic, which a
// checked program never reaches, and a fallible body with no value returns
// nil.
func (fc *funcCtx) body(list []syntax.Stmt) {
	if fc.yieldList(list, dest{kind: destReturn}) {
		return
	}
	switch {
	case fc.frame.result != nil:
		fc.line("panic(\"ergo: unreachable: the function's end\")")
	case fc.frame.inline != nil:
		// An inlined body falls through to its site's label.
	case fc.frame.fallible:
		fc.line(fc.errReturn("nil"))
	}
}

// errReturn is the Go return of the error err, with no value, from the
// current frame: a unit frame (a function value with no result) returns
// struct{}{} first.
func (fc *funcCtx) errReturn(err string) string {
	if fc.frame.unit {
		return "return struct{}{}, " + err
	}
	return "return " + err
}

// stmts writes a statement list and reports whether its Go form ends in a
// terminating statement (Go spec, Terminating statements).
func (fc *funcCtx) stmts(list []syntax.Stmt) bool {
	defer fc.enterList(list)()
	terminates := false
	for i := 0; i < len(list); i++ {
		if n := fc.rewriteWindow(list[i:]); n > 0 {
			// A rewritten window of provider calls (rewrite.go).
			i += n - 1
			terminates = false
			continue
		}
		if n := fc.chainSwitch(list, i); n > 0 {
			// A run of comparisons of one value, as one switch (chainswitch.go).
			i += n - 1
			terminates = false
			continue
		}
		s := list[i]
		terminates = fc.stmt(s)
		if !terminates {
			fc.releaseAt(s) // the statement's temporaries (R43)
		}
	}
	return terminates
}

// block writes a nested statement list one level deeper.
func (fc *funcCtx) block(list []syntax.Stmt) bool {
	fc.depth++
	t := fc.stmts(list)
	fc.depth--
	return t
}

// stmt writes one statement and reports whether it is terminating in Go.
func (fc *funcCtx) stmt(s syntax.Stmt) bool {
	fc.at(s)
	switch s := s.(type) {
	case *syntax.DeclStmt:
		fc.let(s.Decl)
	case *syntax.AssignStmt:
		fc.assign(s)
		fc.killAssigned(s) // bounds.go: the write ends the facts over its root
	case *syntax.ReturnStmt:
		fc.ret(s)
		return true
	case *syntax.ExprStmt:
		fc.exprStmt(s.X)
		// Unreachable(reason) is a Go panic statement, which Go counts as
		// terminating (defect.go): nothing after it is written (go vet:
		// unreachable code).
		return fc.unreachableCall(s.X) != nil
	case *syntax.BlockStmt:
		fc.line("{")
		t := fc.scoped(s, func() bool { return fc.block(s.List) })
		fc.line("}")
		return t
	case *syntax.IfStmt:
		return fc.ifYield(s, dest{})
	case *syntax.ForStmt:
		return fc.forStmt(s)
	case *syntax.BranchStmt:
		fc.branch(s)
		return true
	case *syntax.TypeSwitchStmt:
		return fc.typeMatch(s, dest{})
	case *syntax.SwitchStmt:
		return fc.valueMatch(s, dest{})
	case *syntax.RangeStmt:
		return fc.rangeStmt(s)
	case *syntax.AssertStmt:
		fc.assert(s) // the test build only (tests.go)
	case *syntax.SkipStmt:
		fc.skip(s) // the test build only (tests.go)
	default:
		unreachable(s, ruleParser, "a statement of the kind %T", s)
	}
	return false
}

// let lowers a local let: a Go variable of the checked type, so a literal
// keeps its one type (196u).
func (fc *funcCtx) let(d *syntax.VarDecl) {
	for _, spec := range d.Specs {
		if spec.Pattern != nil || len(spec.Names) != 1 || len(spec.Values) > 1 {
			fc.letPattern(spec)
			continue
		}
		id := spec.Names[0]
		if p := fc.l.info.Patterns[id]; p != nil && p.Kind != check.PatBind {
			// A known single name remains in Names in the frozen syntax,
			// but has no binder. The checker proved this test irrefutable.
			fc.discard(spec.Values[0])
			continue
		}
		if w, ok := fc.l.info.Defs[id].(*check.Context); ok && w.Local {
			// A local context is a recipe (rows.md, Context 9): its let
			// lowers to nothing, and each with that names it builds its
			// providers in place (calls.go, with).
			continue
		}
		v, ok := fc.l.info.Defs[id].(*check.Var)
		if id.Name == "_" {
			if len(spec.Values) == 1 {
				fc.discard(spec.Values[0])
			}
			continue
		}
		if !ok {
			ice(id, "the let %s has no Defs entry", id.Name)
		}
		goType := fc.goType(v.Type)
		if len(spec.Values) == 0 {
			name := fc.declare(v)
			if def := fc.defaultValue(v.Type); def != "" {
				fc.line("var " + name + " " + goType + " = " + def)
			} else {
				fc.line("var " + name + " " + goType)
			}
		} else if sl := fc.scalarOf(v); sl != nil {
			// A loop-carried union local as its tag and slots (scalar.go).
			fc.scalarLet(v, sl, spec.Values[0], d.Mut.IsValid())
			continue
		} else {
			val := fc.assigned(spec.Values[0])
			if !d.Mut.IsValid() && fc.l.localConst(v) {
				// A constant read only where Go's fold cannot fail
				// (forms.go, localConst), written as its checked value: the
				// initializer's text may read a package let through v1.Let.
				fc.l.stats.Consts++
				fc.line("const " + fc.declare(v) + " " + goType + " = " + fc.constant(v.Type, fc.l.info.Values[spec.Values[0]], spec.Values[0]))
			} else if !d.Mut.IsValid() && fc.noteCell(v, spec.Values[0], val) { // cells.go
				// The cell's adapter, by its own Go type (cellLocal).
				name := fc.declare(v)
				fc.line(name + " := " + val)
			} else if !fc.aliasLet(v, val) {
				name := fc.declare(v)
				fc.line("var " + name + " " + goType + " = " + val)
			}
			fc.assumeLet(v, spec.Values[0]) // bounds.go
		}
		if !fc.l.reads[v] {
			fc.line("_ = " + fc.locals[v])
		}
		fc.ownVar(v, id)   // the step that receives the value (R8)
		fc.releaseAt(spec) // the let's temporaries (R43)
	}
}

// declare names a local variable.
func (fc *funcCtx) declare(v *check.Var) string {
	name := fc.scope.alloc(v.Name)
	fc.locals[v] = name
	return name
}

// assign lowers x = e and x op= e. The target's operands are evaluated
// first, then the value (Go's two-phase assignment); an op-assignment reads
// its target before the value.
func (fc *funcCtx) assign(s *syntax.AssignStmt) {
	if len(s.Lhs) != 1 || len(s.Rhs) != 1 {
		unreachable(s, ruleParser, "an assignment of several values")
	}
	op := ""
	switch s.Tok {
	case syntax.ASSIGN:
	default:
		text := s.Tok.String()
		if !strings.HasSuffix(text, "=") || text == "==" || text == ":=" {
			unreachable(s, ruleParser, "the assignment %s", text)
		}
		op = strings.TrimSuffix(text, "=")
	}
	if sl := fc.scalarIdent(s.Lhs[0]); sl != nil && op == "" {
		// A call may write the local's slots itself (slot.go).
		v, _ := fc.l.info.Uses[unparen(s.Lhs[0]).(*syntax.Ident)].(*check.Var)
		call := joinCall(s.Rhs[0])
		site := fc.slotOffer(call, sl, fc.slotGathered(v))
		before := fc.l.stats.Inlined
		val := fc.assigned(s.Rhs[0])
		if !fc.slotTaken(call, site, val) {
			fc.scatterKept(sl, val, fc.settled(s.Rhs[0], before)) // scalar.go
		}
		return
	}
	if fc.mapStore(s) {
		fc.discard(s.Rhs[0]) // forms.go
		return
	}
	rhsEmits := fc.emits(s.Rhs[0])
	// x *= y of floats is x = T(x * y): the product rounds (floatLowering,
	// expr.go), so the place is fixed first, as when the value emits.
	product := op == "*" && floatLowering != "fuse" && isFloatType(fc.typeOf(s.Lhs[0]))
	target := fc.target(s.Lhs[0], rhsEmits || product)
	if op == "" {
		if fc.updateSelf(s, target) {
			return
		}
		mark := fc.out.Len()
		val := fc.assigned(s.Rhs[0])
		if fc.reassignOwned(s.Lhs[0], target, val) {
			return
		}
		fc.line(target + " = " + fc.joinResult(mark, val))
		return
	}
	if rhsEmits || product {
		old := fc.temp("old")
		fc.line(old + " := " + target)
		val := fc.value(s.Rhs[0])
		if product {
			fc.line(target + " = " + fc.goType(fc.typeOf(s.Lhs[0])) + "(" + old + " * " + val + ")")
			return
		}
		fc.line(target + " = " + old + " " + op + " " + val)
		return
	}
	fc.line(target + " " + op + "= " + fc.value(s.Rhs[0]))
}

// target is an assignment target's Go text: a place. One order holds for
// every place (spec D4): the place is fixed, left to right, before anything
// evaluated after it (later). A place is a variable, a dereferenced pointer
// *p, a field of a place, a field through a pointer, an element of a slice
// or an element of an array place, nested in any order. The values that
// pick the place, a pointer, a slice and an index, are bound to temporaries
// when something after them writes statements, so a later operand that
// reassigns a variable cannot move the place.
func (fc *funcCtx) target(x syntax.Expr, later bool) string {
	switch x := x.(type) {
	case *syntax.Ident:
		if x.Name == "_" {
			return "_" // a discard: _ = e evaluates e
		}
		return fc.ident(x)
	case *syntax.ParenExpr:
		return fc.target(x.X, later)
	case *syntax.StarExpr:
		// *p: the place p points at, p bound first.
		base := fc.value(x.X)
		if later {
			base = fc.spill(base)
		}
		return "(*" + base + ")"
	case *syntax.SelectorExpr:
		if _, isPtr := fc.typeOf(x.X).(*check.Pointer); isPtr {
			base := fc.value(x.X)
			if later && !fc.fixedName(x.X) {
				base = fc.spill(base)
			}
			return base + "." + fc.fieldName(x)
		}
		return fc.target(x.X, later) + "." + fc.fieldName(x)
	case *syntax.IndexExpr:
		if len(x.Indices) != 1 {
			unreachable(x, ruleAccepted, "an assignment target indexed by %d expressions", len(x.Indices))
		}
		var base string
		indexEmits := fc.emits(x.Indices[0])
		switch fc.typeOf(x.X).(type) {
		case *check.Slice, *check.Map:
			// A Map write is total (D-D4, the Map rule): it inserts or
			// replaces the entry.
			base = fc.value(x.X)
			if later || indexEmits {
				base = fc.spill(base)
			}
		default:
			base = fc.target(x.X, later || indexEmits)
		}
		// A Map key takes its implicit conversion (a variant into a flat
		// union's key, flatunion.go).
		index := fc.assigned(x.Indices[0])
		if later && !fc.isConst(x.Indices[0]) {
			index = fc.spill(index)
		}
		return base + "[" + index + "]"
	}
	unreachable(x, ruleAccepted, "an assignment target of the kind %T", x)
	return ""
}

// joinResult is val, the Go text of an assignment's value, as the call
// itself when the value's only statement, written since mark, binds val to
// that call: `v := f(x)` then `p.f = v` becomes `p.f = f(x)`. The value is
// the same, and the body small enough for Go to inline (an appender on a
// provider's buffer). In a body with //line directives the call's line is
// framed by its own directive and the one of the rest of the statement
// (identify); the joined call keeps its position as an inline /*line*/
// directive, and the statement's directive stays before the assignment,
// so a std body and its copy in a user module lower alike
// (join-under-directive).
func (fc *funcCtx) joinResult(mark int, val string) string {
	if !strings.HasPrefix(val, "v") {
		return val
	}
	all := fc.out.String()
	emitted := all[mark:]
	keep, at := "", ""
	if fc.directives {
		lines := strings.SplitAfter(emitted, "\n")
		if len(lines) != 4 || lines[3] != "" || !strings.HasPrefix(lines[0], "//line ") || !strings.HasPrefix(lines[2], "//line ") {
			return val
		}
		at = "/*line " + strings.TrimSuffix(strings.TrimPrefix(lines[0], "//line "), "\n") + "*/"
		emitted, keep = lines[1], lines[2]
	}
	prefix := strings.Repeat("\t", fc.depth) + val + " := "
	call, ok := strings.CutPrefix(emitted, prefix)
	if !ok || !strings.HasSuffix(call, "\n") || strings.Count(call, "\n") != 1 {
		return val
	}
	fc.out.Reset()
	fc.out.WriteString(all[:mark] + keep)
	return at + strings.TrimSuffix(call, "\n")
}

// tailCall rewrites a return written since mark as `t := f(x)` then
// `return t` (or `return t, nil`) into `return f(x)` (`return f(x),
// nil`): the same call, in the same order, with nothing between, not even
// a //line directive. Go's inliner charges the temporary 5 more: Ergo's
// atomic Bool.Swap costs 25 with it and 20 without, and a big caller
// inlines only callees of cost 20 or less (REUSE POLL-ENTRY; the
// runtime/v1 body it replaces writes the return directly). It applies to
// every body, std or not (std is ordinary: TestStdCopyAgrees).
func (fc *funcCtx) tailCall(mark int) {
	all := fc.out.String()
	lines := strings.SplitAfter(all[mark:], "\n")
	if len(lines) != 3 || lines[2] != "" {
		return
	}
	ind := strings.Repeat("\t", fc.depth)
	def, ok := strings.CutPrefix(lines[0], ind)
	if !ok {
		return
	}
	name, call, ok := strings.Cut(def, " := ")
	if !ok || !isGoIdent(name) {
		return
	}
	rest, ok := strings.CutPrefix(lines[1], ind+"return "+name)
	if !ok || rest != "\n" && rest != ", nil\n" {
		return
	}
	fc.out.Reset()
	fc.out.WriteString(all[:mark])
	fc.out.WriteString(ind + "return " + strings.TrimSuffix(call, "\n") + rest)
}

// isGoIdent reports a Go identifier of letters, digits and underscores.
func isGoIdent(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for _, c := range s {
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// fixedName reports a name no assignment can change (a parameter or a
// plain let), so a later operand cannot move a place it picks and it needs
// no temporary: `t.out = f(t.out)` on a borrowed t stays one statement,
// which keeps a provider's appender small enough for Go to inline.
func (fc *funcCtx) fixedName(x syntax.Expr) bool {
	id, ok := unparen(x).(*syntax.Ident)
	if !ok {
		return false
	}
	v, ok := fc.l.info.Uses[id].(*check.Var)
	return ok && !v.Mut()
}

// isPlace reports whether x is a place target can lower: an addressable
// Go expression.
func (fc *funcCtx) isPlace(x syntax.Expr) bool {
	switch x := x.(type) {
	case *syntax.Ident:
		_, ok := fc.l.info.Uses[x].(*check.Var)
		return ok
	case *syntax.ParenExpr:
		return fc.isPlace(x.X)
	case *syntax.StarExpr:
		return true
	case *syntax.SelectorExpr:
		if id, ok := x.X.(*syntax.Ident); ok {
			if _, isPkg := fc.l.info.Uses[id].(*check.PkgName); isPkg {
				return false
			}
		}
		if _, isPtr := fc.typeOf(x.X).(*check.Pointer); isPtr {
			return true
		}
		return fc.isPlace(x.X)
	case *syntax.IndexExpr:
		if len(x.Indices) != 1 {
			return false
		}
		switch fc.typeOf(x.X).(type) {
		case *check.Slice:
			return true
		case *check.Map, *check.Signature:
			return false
		}
		return fc.isPlace(x.X)
	}
	return false
}

// place is the address of the receiver x of a *T function: the place's
// address when x is a place, fixed before anything later (target); else
// x's value in a temporary, whose address Go can take.
func (fc *funcCtx) place(x syntax.Expr, later bool) string {
	if fc.isPlace(x) {
		if id, ok := unparen(x).(*syntax.Ident); ok && fc.l.info.Handoffs[id] != nil {
			// A taking receiver passed by its address: its entry ends here.
			fc.line("_ = " + fc.handoff(id, fc.ident(id), false))
		}
		fc.takeField(x)
		return "&" + fc.target(x, later)
	}
	t := fc.temp("r")
	fc.line(t + " := " + fc.value(x))
	return "&" + t
}

// ret lowers return. A value of an error type is a failure (types.md, Error
// types 2); an untried fallible value returns its value and error as they
// are.
func (fc *funcCtx) ret(s *syntax.ReturnStmt) {
	f := fc.frame
	if len(s.Results) > 1 {
		unreachable(s, ruleOneResult, "a return of %d values", len(s.Results))
	}
	if len(s.Results) == 0 {
		if f.fallible {
			fc.sourceReturn("nil")
		} else {
			fc.sourceReturn()
		}
		return
	}
	fc.retExpr(s.Results[0])
}

// returnsErrorType reports a returned value of an error type that the
// frame's declared result makes the success value, not a failure (K1,
// fs1; rows.md Error rows 4). The checker decides it by type identity and
// records it (Info.ReturnedValues); the lowering holds no second identity
// rule, so two packages that share a name never meet by text (batch-12 M1).
func (fc *funcCtx) returnsErrorType(x syntax.Expr) bool {
	return fc.l.info.ReturnedValues[x]
}

// failureValue reports a returned x that is a failure, not a value: an
// error type's value (types.md, Error types 2) that is not the frame's
// declared result and not an untried fallible value.
func (fc *funcCtx) failureValue(x syntax.Expr) bool {
	p := fc.l.bodyPkg()
	return !fc.fallibleExpr(x) && fc.l.isErrorValue(fc.typeOf(x), p, p.OwnerOf(x)) && !fc.returnsErrorType(x)
}

// retExpr is shared by explicit return and a checked function-body tail.
// The source expression is retained so calls and directives keep their site.
func (fc *funcCtx) retExpr(x syntax.Expr) {
	f := fc.frame
	if fc.inPlaceTail != nil && x == fc.inPlaceTail {
		// The cell keeps what s holds (refown.go, inPlaceLit).
		if f.result == nil {
			fc.sourceReturn("nil")
			return
		}
		x = unparen(x).(*syntax.TupleExpr).Elts[0]
	}
	// Whether the value is a failure is decided by the returning body's
	// own view (owners.go): a type only a test's row names is a value in
	// a production body, in the test build too.
	if fc.failureValue(x) {
		fc.fail(fc.value(x))
		return
	}
	if f.slot != nil && fc.acquiring == nil {
		fc.slotReturn(f.slot, x) // slot.go
		return
	}
	if fc.fallibleExpr(x) {
		o := fc.expr(x)
		switch {
		case f.result != nil && o.val != "":
			fc.returnFallible(x, o)
		case f.result != nil:
			ice(x, "a fallible return with no value in a function with a result")
		default:
			if o.val != "" {
				fc.line("_ = " + o.val)
			}
			fc.sourceReturn(o.err)
		}
		return
	}
	if f.result == nil {
		// A no-value call returned for its effect: return f().
		fc.exprStmt(x)
		if f.fallible {
			fc.sourceReturn("nil")
		} else {
			fc.sourceReturn()
		}
		return
	}
	if f.inline != nil && f.inline.known != nil && fc.acquiring == nil && !f.law {
		fc.knownReturn(f.inline.known, x) // knownmatch.go
		return
	}
	if f.inline != nil && f.inline.tuple != nil && fc.acquiring == nil && !f.law && !f.fallible {
		fc.tupleReturn(f.inline.tuple, x, f.result) // tuplelet.go
		return
	}
	if f.inline != nil && f.inline.join != nil && fc.acquiring == nil && !f.law {
		fc.joinReturn(f.inline.join, x) // scalar.go
		return
	}
	if id, ok := unparen(x).(*syntax.Ident); ok {
		fc.returned = id
	}
	mark := fc.out.Len()
	defer fc.tailCall(mark)
	val := fc.assigned(x)
	fc.returned = nil
	val = fc.returnedTemp(check.ReturnedKey(x), val)
	if f.law {
		val = fc.lawResult(x, val, "nil")
	}
	if f.fallible {
		fc.sourceReturn(val, "nil")
	} else {
		fc.sourceReturn(val)
	}
}

// lawResult checks a law's result where it is returned, before the caller
// loses the chosen tail's position. It evaluates the result once. A typed
// failure still propagates, rather than refuting its zero bool value.
func (fc *funcCtx) lawResult(x syntax.Expr, val, err string) string {
	held := fc.scope.alloc("held")
	fc.line(held + " := bool(" + val + ")")
	cond := "!" + held
	if err != "nil" {
		cond = err + " == nil && " + cond
	}
	fc.line("if " + cond + " { " + fc.l.helper("Refuted") + "(" + fc.resultSite(x) + ", " + strconv.Quote(fc.l.siteText(fc.l.tests.law.Decl)) + ") }")
	return held
}

func (fc *funcCtx) resultSite(x syntax.Expr) string {
	if t, ok := unparen(x).(*syntax.TryExpr); ok {
		return fc.resultSite(t.X)
	}
	if site := fc.resultSites[unparen(x)]; site != "" {
		return site
	}
	return strconv.Quote(fc.l.siteText(unparen(x)))
}

func (fc *funcCtx) trackResultSite(x syntax.Expr, name string) string {
	if fc.frame == nil || !fc.frame.law || name == "" {
		return ""
	}
	if fc.resultSites == nil {
		fc.resultSites = map[syntax.Expr]string{}
		fc.resultNames = map[string]string{}
	}
	site := fc.temp("site")
	fc.line(site + " := " + strconv.Quote(fc.l.siteText(x)))
	fc.line("_ = " + site) // a control expression may be only a subexpression
	fc.resultSites[unparen(x)], fc.resultNames[name] = site, site
	return site
}

// returnedTemp hands off val, the new value x a return gives, which its
// frame owns until its exit is known (Info.ReturnedTemps, R10): kept, so
// a defect in a later release of the frame releases it too.
func (fc *funcCtx) returnedTemp(x syntax.Expr, val string) string {
	if !fc.l.info.ReturnedTemps[x] {
		return val
	}
	if _, ok := x.(*syntax.Ident); ok {
		return val // a returned local: its hand-off kept it (fc.returned)
	}
	if st := fc.staticState(); st != nil {
		if _, ok := st.bit[x]; ok {
			return fc.staticHand(x, val, true, x)
		}
	}
	h := fc.l.owned[x]
	if h == "" {
		ice(x, "a returned value the frame owns was never registered (ownTemp)")
	}
	return fc.runtimeCall("Returned", fc.ownBinding("Returned", x), "", "", []string{h, val}, "", nil, nil, x)
}

// fail leaves the current frame with err (rows.md, Escapes): the frame's
// zero value and the error.
func (fc *funcCtx) fail(err string) {
	if fc.acquiring != nil {
		fc.line("return nil, " + err)
		return
	}
	f := fc.frame
	if !f.fallible {
		fc.line("panic(" + err + ")")
		return
	}
	if in := f.inline; in != nil {
		fc.line(in.err + " = " + err)
		if in.fail != "" {
			fc.line("goto " + in.fail)
			return
		}
		fc.line("goto " + in.label)
		return
	}
	if f.slot != nil {
		fc.line("return 0, " + err) // no slot written (slot.go)
		return
	}
	if f.result != nil {
		fc.line("return " + fc.zero(f.result) + ", " + err)
		return
	}
	fc.line(fc.errReturn(err))
}

// exprStmt writes an expression statement for its effects.
func (fc *funcCtx) exprStmt(x syntax.Expr) {
	fc.discard(x)
}

// discard evaluates x and drops its value: a call is a Go call statement,
// and any other value is assigned to the blank identifier.
func (fc *funcCtx) discard(x syntax.Expr) {
	x = unparen(x)
	// A package function's explicit type arguments construct a pure function
	// value. Discarding it evaluates no receiver or argument and needs no
	// adapter (in particular, no inferred generic-value instance).
	if ix, ok := x.(*syntax.IndexExpr); ok {
		if id, named := unparen(ix.X).(*syntax.Ident); named {
			if _, function := fc.l.info.Uses[id].(*check.Func); function {
				return
			}
		}
	}
	if call := fc.unreachableCall(x); call != nil {
		fc.unreachableStmt(call)
		return
	}
	if call, ok := x.(*syntax.CallExpr); ok && fc.dropHook(call) {
		return // a named point outside the test build (hook.go)
	}
	if call, ok := x.(*syntax.CallExpr); ok {
		if c := fc.l.info.Calls[call]; c != nil && c.Kind != check.CallWith && c.Kind != check.CallConversion && c.Kind != check.CallLen && c.Kind != check.CallGoError && !(fc.tries > 0 && fc.fallibleExpr(call)) {
			if text := fc.callStmt(call); text != "" {
				fc.line(text)
			}
			return
		}
	}
	o := fc.expr(x)
	if o.err != "" {
		if fc.tries == 0 {
			ice(x, "an untried fallible expression in a statement")
		}
		fc.propagate(o.err)
	}
	if o.val != "" {
		fc.line("_ = " + o.val)
	}
}

// forStmt lowers a conditional loop. The condition is evaluated at the top
// of every iteration, inside the loop, so a condition with effects runs once
// per test; a loop with no condition and no break is terminating.
func (fc *funcCtx) forStmt(s *syntax.ForStmt) bool {
	// bounds.go: a write in the body ends, at the head, the facts over
	// what it writes; the condition's facts hold in the body.
	fc.killWritten(s.Body)
	mark := fc.factMark()
	defer fc.factReset(mark)
	loop := &loopCtx{polled: fc.iterationPolls(s.Body)} // pollplace.go
	fc.loops = append(fc.loops, loop)
	saved := fc.out
	fc.out = &strings.Builder{}
	breaks := false
	// The poll ends the iteration (loopBody); a condition that writes
	// statements runs at the top of the next one.
	if s.Cond == nil || !fc.emits(s.Cond) && len(fc.l.info.Releases[s.Cond]) == 0 {
		if s.Cond == nil {
			fc.line("for {")
		} else {
			fc.line("for " + fc.headerValue(s.Cond) + " {")
			breaks = true
		}
	} else {
		fc.line("for {")
		fc.depth++
		cond := fc.headerValue(s.Cond)
		fc.line("if !(" + cond + ") {")
		fc.line("\tbreak")
		fc.line("}")
		fc.depth--
		breaks = true
	}
	breaks = fc.containsBreak(s.Body) || breaks
	if s.Cond != nil {
		fc.assume(s.Cond)
	}
	fc.loopBody(s, loop, s.Body)
	fc.line("}")
	body := fc.out.String()
	fc.out = saved
	fc.loops = fc.loops[:len(fc.loops)-1]
	if loop.label != "" {
		fc.out.WriteString(loop.label + ":\n")
	}
	fc.out.WriteString(body)
	return !breaks
}

// rangeStmt lowers a for-in over the domain the checker recorded
// (Info.Loops, D-D4). A slice, a Map and a string are Go's range; a Range[T] counts
// from Start up to End, End excluded, evaluated once; a Seq[T] is Go's
// range over func: the Seq keeps the uniform function shape of every Ergo
// function value (funcType), so the loop adapts it to iter.Seq[T]'s
// shape, and a break makes yield return false. Each binding is a Go
// variable declared in the body, so a function literal captures one
// iteration's value. A for-in can complete, so it is never terminating.
func (fc *funcCtx) rangeStmt(s *syntax.RangeStmt) bool {
	l := fc.l.info.Loops[s]
	if l == nil {
		ice(s, "a for-in with no Loops entry")
	}
	x := fc.headerValue(s.X)
	if l.Domain == check.LoopRange || l.Domain == check.LoopSeq {
		x = fc.spill(x)
	}
	if target := fc.reserveTarget(s, l.Domain); target != "" {
		count := "len(" + x + ")"
		if l.Domain == check.LoopRange {
			count = fc.rangeCount(s.X, x)
		}
		fc.reserve(target, count) // reserve.go
	}
	fc.killWritten(s.Body) // bounds.go, as forStmt
	// A fill, a move or a collect is a call when its guard holds, and the
	// loop below otherwise (loops.go).
	if idiom := fc.loopIdiomOf(s, l); idiom != nil {
		n, _ := fc.typeOf(s.X).(*check.Named)
		td := fc.l.typeDecl(n.Obj, s.X)
		fc.loopIdiomHead(s, idiom, x+"."+td.fieldName["Start"], x+"."+td.fieldName["End"])
		defer func() {
			fc.depth--
			fc.line("}")
		}()
	}
	loop := &loopCtx{polled: fc.iterationPolls(s.Body)} // pollplace.go
	fc.loops = append(fc.loops, loop)
	saved := fc.out
	fc.out = &strings.Builder{}
	pos, elem := "_", "_"
	if bound(s.Key) {
		pos = fc.temp("k")
	}
	if bound(s.Value) {
		elem = fc.temp("v")
	}
	switch l.Domain {
	case check.LoopSlice, check.LoopMap, check.LoopString:
		// A string is Go's range over its runes, at byte offsets (L4).
		switch {
		case pos == "_" && elem == "_":
			fc.line("for range " + x + " {")
		case elem == "_":
			fc.line("for " + pos + " := range " + x + " {")
		default:
			fc.line("for " + pos + ", " + elem + " := range " + x + " {")
		}
	case check.LoopRange:
		n, ok := fc.typeOf(s.X).(*check.Named)
		if !ok {
			ice(s.X, "a Range domain typed %s", fc.typeOf(s.X))
		}
		td := fc.l.typeDecl(n.Obj, s.X)
		i := fc.temp("i")
		fc.line("for " + i + " := " + x + "." + td.fieldName["Start"] + "; " + i + " < " + x + "." + td.fieldName["End"] + "; " + i + "++ {")
		elem = i
	case check.LoopSeq:
		v := elem
		if v == "_" {
			v = fc.temp("v")
		}
		elemType := fc.goType(l.Elem)
		yield := fc.temp("yield")
		env := fc.envExpr(s)
		// The Seq's row is empty (its type has none), so its error is nil.
		callback := fc.envClosure(callerEnv, "_", s, func(_ string) ([]string, string, string) {
			return []string{v + " " + elemType}, " (bool, error)", "return " + yield + "(" + v + "), nil\n"
		})
		adapter := "func(" + yield + " func(" + elemType + ") bool) { _, _ = " + x + "(" + env + ", " + callback + ") }"
		if elem == "_" {
			fc.line("for range " + adapter + " {")
		} else {
			fc.line("for " + elem + " := range " + adapter + " {")
		}
	default:
		ice(s, "a for-in over the unknown domain %d", l.Domain)
	}
	fc.depth++
	// The bindings receive the element first; the poll ends the iteration
	// (loopBody).
	fc.loopBind(s.Key, pos, l.Pos)
	fc.loopBind(s.Value, elem, l.Elem)
	fc.depth--
	fc.loopBody(s, loop, s.Body)
	fc.line("}")
	body := fc.out.String()
	fc.out = saved
	fc.loops = fc.loops[:len(fc.loops)-1]
	if loop.label != "" {
		fc.out.WriteString(loop.label + ":\n")
	}
	fc.out.WriteString(body)
	return false
}

// loopBody writes a loop's body and then its back-edge poll (runtime.md,
// I1): the poll ends each iteration, on every path that continues the loop,
// since a continue jumps to it (branch). It never heads the body, so it
// never separates a delivered element (a Seq's or a Values loop's yield, a
// binding, a condition) from the body that receives it. When a continue
// jumps to the poll, the body is a Go block of its own, so the goto skips
// none of its declarations (Go spec, Goto statements).
func (fc *funcCtx) loopBody(s syntax.Stmt, loop *loopCtx, body *syntax.BlockStmt) {
	saved := fc.out
	fc.out = &strings.Builder{}
	// The iteration is a scope of its own (R6): what its body still owns
	// is released before the back-edge poll.
	terminates := fc.scoped(body, func() bool { return fc.block(body.List) })
	text := fc.out.String()
	fc.out = saved
	if loop.next == "" {
		fc.out.WriteString(text)
	} else {
		fc.depth++
		fc.line("{")
		fc.out.WriteString(text)
		fc.line("}")
		fc.depth--
		fc.line(loop.next + ":")
	}
	// A body that ends in a return or a break with no continue to jump to
	// the poll never reaches it: go vet calls a poll there unreachable.
	if n := len(body.List); loop.next == "" && n > 0 {
		if br, ok := body.List[n-1].(*syntax.BranchStmt); ok && br.Tok == syntax.BREAK {
			terminates = true
		}
	} else {
		terminates = false
	}
	if fc.frame.polls && !terminates && !loop.polled {
		fc.depth++
		fc.at(s)
		fc.poll(s)
		fc.depth--
	}
}

// bound reports a for binding that binds: present and not `_`.
func bound(p syntax.Expr) bool {
	if p == nil {
		return false
	}
	id, ok := p.(*syntax.Ident)
	return !ok || id.Name != "_"
}

// loopBind binds one for binding to val, the Go variable of the position
// or the element, of type t: a name, or an irrefutable pattern the checker
// proved (Info.Patterns).
func (fc *funcCtx) loopBind(p syntax.Expr, val string, t check.Type) {
	if !bound(p) {
		return
	}
	var binds []patBind
	id, _ := p.(*syntax.Ident)
	if v, ok := fc.l.info.Defs[id].(*check.Var); ok && id != nil {
		binds = append(binds, patBind{v, val})
	} else if pat := fc.l.info.Patterns[p]; pat != nil {
		// A pattern may bind nothing (`for T in ts` tests the type).
		fc.line("_ = " + val)
		var tests []string
		fc.pattern(pat, val, t, p, &tests, &binds)
	} else {
		ice(p, "a for binding with neither a Defs nor a Patterns entry")
	}
	for _, b := range binds {
		name := fc.declare(b.v)
		fc.line("var " + name + " " + fc.goType(b.v.Type) + " = " + b.val)
		if !fc.l.reads[b.v] {
			fc.line("_ = " + name)
		}
		// An owned element (a queue's Values(), Q7, R35) is the
		// iteration's own: registered as a let's, released at the
		// iteration's end, a break, a return or a failure.
		fc.ownVar(b.v, p)
	}
}

// containsBreak reports a break of this loop in its body: one not inside a
// nested loop.
func (fc *funcCtx) containsBreak(body *syntax.BlockStmt) bool {
	found := false
	var walk func(n syntax.Node) bool
	walk = func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.ForStmt, *syntax.RangeStmt, *syntax.FuncLit:
			return false
		case *syntax.BranchStmt:
			if n.Tok == syntax.BREAK {
				found = true
			}
		}
		return !found
	}
	for _, s := range body.List {
		syntax.Inspect(s, walk)
	}
	return found
}

// branch lowers break and continue to the innermost loop, by a label when a
// Go switch lies between them.
func (fc *funcCtx) branch(s *syntax.BranchStmt) {
	if len(fc.loops) == 0 {
		ice(s, "a break or continue outside a loop")
	}
	word := "break"
	if s.Tok == syntax.CONTINUE {
		word = "continue"
	}
	if a := fc.acquiring; a != nil && len(fc.loops) <= a.loops {
		code := "2"
		if s.Tok == syntax.CONTINUE {
			code = "3"
		}
		fc.line(a.flow + " = " + code)
		fc.line("return nil, nil")
		return
	}
	fc.releaseAt(s) // what the iterations' scopes still own (R6)
	loop := fc.loops[len(fc.loops)-1]
	if s.Tok == syntax.CONTINUE && fc.frame.polls && !loop.polled {
		// The back-edge poll ends the iteration (loopBody), so a continue
		// jumps to it rather than past it.
		if loop.next == "" {
			loop.next = fc.temp("next")
		}
		fc.line("goto " + loop.next)
		return
	}
	if loop.switches == 0 {
		fc.line(word)
		return
	}
	if loop.label == "" {
		loop.label = fc.temp("loop")
	}
	fc.line(word + " " + loop.label)
}

// enterSwitch and leaveSwitch track the Go switches inside the innermost
// loop.
func (fc *funcCtx) enterSwitch() {
	if len(fc.loops) > 0 {
		fc.loops[len(fc.loops)-1].switches++
	}
}

func (fc *funcCtx) leaveSwitch() {
	if len(fc.loops) > 0 {
		fc.loops[len(fc.loops)-1].switches--
	}
}

// typeMatch lowers a match on one subject with type patterns to a Go type
// switch. The checker proved it total (Info contract 3), so it has no
// default arm unless it writes case _.
func (fc *funcCtx) typeMatch(s *syntax.TypeSwitchStmt, d dest) bool {
	return fc.scoped(s, func() bool { return fc.typeMatchBody(s, d) })
}

func (fc *funcCtx) typeMatchBody(s *syntax.TypeSwitchStmt, d dest) bool {
	m := fc.l.info.Matches[s]
	if m == nil {
		ice(s, "a match with no Matches entry")
	}
	if done, terminates := fc.getMatch(s, d); done {
		return terminates // a match on m.Get(k): Go's comma-ok (getmatch.go)
	}
	if !fc.simpleTypeMatch(s) {
		subjects := make([]syntax.Expr, len(s.Subjects))
		for i, g := range s.Subjects {
			subjects[i] = g.X
		}
		return fc.patternMatch(s, subjects, s.Clauses, d)
	}
	type arm struct {
		key   syntax.Node
		types []string
		as    *check.Var
		body  []syntax.Stmt
		def   bool
	}
	var arms []arm
	bind := false
	seen := map[string]bool{}
	caseType := func(t check.Type, item syntax.Node) string {
		goType := fc.goType(t)
		if seen[goType] {
			unreachable(item, ruleCoveredCase, "a case of the Go type %s, which an earlier case of this match takes", goType)
		}
		seen[goType] = true
		return goType
	}
	for _, cl := range s.Clauses {
		a := arm{key: cl, body: cl.Body, def: len(cl.List) == 0}
		for _, item := range cl.List {
			p := fc.l.info.Patterns[item]
			if p == nil {
				ice(item, "a case with no Patterns entry")
			}
			switch p.Kind {
			case check.PatWildcard:
				a.def = true
			case check.PatTypeTest:
				a.types = append(a.types, caseType(p.Type, item))
			case check.PatAs:
				if len(cl.List) != 1 || len(p.Elems) != 1 || p.Elems[0].Kind != check.PatTypeTest || p.Var == nil {
					unreachable(item, ruleSimpleMatch, "an as pattern that is not one type test in a case of its own")
				}
				a.types = append(a.types, caseType(p.Elems[0].Type, item))
				a.as = p.Var
				bind = true
			default:
				unreachable(item, ruleSimpleMatch, "a pattern that is not a type test in a type switch")
			}
		}
		arms = append(arms, a)
	}
	var all []string
	for _, a := range arms {
		all = append(all, a.types...)
	}
	subjectType := fc.typeOf(s.Subjects[0].X)
	var subject string
	var km *knownMatch
	if sl := fc.scalarIdent(s.Subjects[0].X); sl != nil {
		// A scalar local: the switch reads its tag, each case its slot
		// (scalar.go); a case binds its slot before its body writes.
		subject = sl.name
	} else {
		// A subject the ownership pass owns (a call whose value holds a
		// resource, PO1) is registered and released after the arms, so
		// its value must be built: it keeps the switch.
		if len(fc.l.info.Releases[s.Subjects[0]]) == 0 && fc.l.info.OwnedTemps[s.Subjects[0].X] == nil {
			var types [][]string
			var defs, binds []bool
			for _, a := range arms {
				types, defs, binds = append(types, a.types), append(defs, a.def), append(binds, a.as != nil && len(a.types) == 1)
			}
			km = fc.knownMatchFor(s.Subjects[0].X, subjectType, types, defs, binds)
		}
		saved := fc.pendingKnown
		fc.pendingKnown = km
		subject = fc.matchSubject(s.Subjects[0], km) // slot.go
		fc.pendingKnown = saved
	}
	if km != nil && km.taken {
		// Case of the known constructor (knownmatch.go): the returns
		// jumped to the arms; the arms follow as blocks.
		fc.l.stats.Folded++
		if km.general {
			fc.knownGeneral(km, subject, subjectType, all, s)
		}
		// With no general return, every return jumped to its arm: the
		// inlined block terminates, and nothing is written after it (go
		// vet: unreachable code).
		terminates := true
		end := fc.temp("kn")
		ended := false
		for i, a := range arms {
			if !km.used[i] {
				continue
			}
			fc.line(km.labels[i] + ":")
			fc.line("{")
			fc.depth++
			if a.as != nil {
				name := fc.declare(a.as)
				fc.line(name + " := " + km.payload[slices.Index(km.variantGo, a.types[0])])
				if !fc.l.reads[a.as] {
					fc.line("_ = " + name)
				}
			}
			t := fc.scoped(a.key, func() bool { return fc.yieldList(a.body, d) })
			fc.depth--
			fc.line("}")
			if !t {
				fc.line("goto " + end)
				ended = true
			}
			terminates = terminates && t
		}
		if ended {
			// A statement for the label, which may end a case clause: `_ =
			// 0` on a line of its own, which gofmt keeps as written (FT5).
			fc.line(end + ":")
			fc.line("_ = 0")
		}
		return terminates
	}
	if len(fc.l.info.Releases[s.Subjects[0]]) > 0 {
		subject = fc.spill(subject)
		fc.releaseAt(s.Subjects[0])
	}
	// A match on a flat union switches on its tag too (flatunion.go): the
	// subject is read once, into a local the cases read again.
	if fc.l.flatUnionOf(subjectType) != nil {
		t := fc.temp("s")
		fc.line(t + " := " + subject)
		subject = t
	}
	ts := fc.tagSwitchOf(subject, subjectType, all, s)
	flat := ts != nil
	tagOf := func(goType string) int { return ts.tags[slices.Index(all, goType)] }
	head := "switch " + subject + ".(type) {"
	narrowed := ""
	switch {
	case flat:
		head, bind = ts.head, false
	case bind:
		narrowed = fc.temp("v")
		head = "switch " + narrowed + " := " + subject + ".(type) {"
	}
	fc.line(head)
	fc.enterSwitch()
	// Go: a switch with a default whose every arm terminates is terminating.
	terminates, hasDefault := true, false
	for _, a := range arms {
		hasDefault = hasDefault || a.def
		switch {
		case a.def:
			fc.line("default:")
		case flat:
			var labels []string
			for _, t := range a.types {
				labels = append(labels, strconv.Itoa(tagOf(t)))
			}
			fc.line("case " + strings.Join(labels, ", ") + ":")
		default:
			fc.line("case " + strings.Join(a.types, ", ") + ":")
		}
		fc.depth++
		if a.as != nil {
			name := fc.declare(a.as)
			val := narrowed
			if flat {
				val = ts.variant(tagOf(a.types[0]))
			}
			fc.line(name + " := " + val)
			if !fc.l.reads[a.as] {
				fc.line("_ = " + name)
			}
		} else if bind {
			fc.line("_ = " + narrowed)
		}
		terminates = fc.scoped(a.key, func() bool { return fc.yieldList(a.body, d) }) && terminates
		fc.depth--
	}
	if !hasDefault && d.needsDefault(terminates) {
		hasDefault = true
		fc.line("default:")
		if bind {
			fc.line("\t_ = " + narrowed)
		}
		fc.noCase(s)
	}
	fc.leaveSwitch()
	fc.line("}")
	return terminates && hasDefault
}

// valueMatch lowers a match on constant patterns to a Go expression switch,
// or a match with no subject to an if chain.
func (fc *funcCtx) valueMatch(s *syntax.SwitchStmt, d dest) bool {
	if fc.l.info.Matches[s] == nil {
		ice(s, "a value match with no Matches entry")
	}
	if s.Tag == nil {
		ice(s, "a match with no subject; the checker refuses it as undecided syntax")
	}
	tag := fc.headerValue(s.Tag)
	fc.line("switch " + tag + " {")
	fc.enterSwitch()
	terminates, hasDefault := true, false
	seen := map[string]bool{}
	for _, cl := range s.Clauses {
		var values []string
		def := false
		for _, item := range cl.List {
			p := fc.l.info.Patterns[item]
			if p == nil {
				ice(item, "a value case with no Patterns entry")
			}
			switch p.Kind {
			case check.PatWildcard:
				def = true
			case check.PatConst:
				key := caseKey(p.Type, p.Value)
				if seen[key] {
					unreachable(item, ruleCoveredCase, "a case value that an earlier case of this match takes")
				}
				seen[key] = true
				values = append(values, fc.constant(p.Type, p.Value, item))
			default:
				unreachable(item, ruleLiteralCases, "a value match case that is not a literal")
			}
		}
		if def || len(cl.List) == 0 {
			hasDefault = true
			fc.line("default:")
		} else {
			fc.line("case " + strings.Join(values, ", ") + ":")
		}
		fc.depth++
		terminates = fc.scoped(cl, func() bool { return fc.yieldList(cl.Body, d) }) && terminates
		fc.depth--
	}
	if !hasDefault && d.needsDefault(terminates) {
		hasDefault = true
		fc.line("default:")
		fc.noCase(s)
	}
	fc.leaveSwitch()
	fc.line("}")
	return terminates && hasDefault
}

// caseKey is a case constant's value in its type, as Go compares switch
// cases: a float rounded to its width, so two literals that round to one
// float32 are one value.
func caseKey(t check.Type, v constant.Value) string {
	if b, ok := t.(*check.Basic); ok {
		switch b.Kind {
		case check.Float32:
			f, _ := constant.Float32Val(constant.ToFloat(v))
			return "f32:" + strconv.FormatFloat(float64(f), 'g', -1, 32)
		case check.Float64:
			f, _ := constant.Float64Val(constant.ToFloat(v))
			return "f64:" + strconv.FormatFloat(f, 'g', -1, 64)
		}
	}
	if isInteger(t) {
		if i := constant.ToInt(v); i.Kind() == constant.Int {
			return "int:" + i.ExactString()
		}
	}
	return v.Kind().String() + ":" + v.ExactString()
}

// isInterface reports a type that lowers to a Go interface: a union or an
// operation type.
func (fc *funcCtx) isInterface(t check.Type) bool {
	if _, row := t.(*check.Union); row {
		return true // a row value, a Go error
	}
	n, ok := t.(*check.Named)
	if !ok || isGoRef(n) || fc.l.runtimeNamed(n, fc.site) {
		// A std type is the runtime's concrete Go type; go.Ref[T] is Go's
		// *T, which has no declaration of its own (GB1: a record pattern
		// Some{Value: c} on an Option[go.Ref[T]] reaches here).
		return false
	}
	td := fc.l.typeDecl(n.Obj, fc.site)
	if td.kind == kindDefined {
		return fc.isInterface(td.defined)
	}
	if td.kind == kindUnion && fc.l.flatUnionOf(n) != nil {
		return false // a struct of a tag and slots (flatunion.go)
	}
	return td.kind == kindUnion || td.kind == kindOps
}
