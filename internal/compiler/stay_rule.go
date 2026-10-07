package compiler

// SPIKE (machine admission probe a): the static same-tag rule for the bundled
// effra/machines Step.Stay. It is keyed on the bundled template identity, never
// on a spelling, and resolves names through the checker's own lexical binding
// facts, so import aliases, user-declared look-alike Step enums and shadowed
// names cannot change the answer.
//
// Rule. In a function whose result is Step<S, O> and which has exactly one
// parameter of type S (the current state), a Step.Stay argument is checked
// against the variants the enclosing match arms have narrowed that parameter
// to. A visible path to a literal constructor of another variant is EF138.
// The current state itself (or a let alias of it) is always accepted. Helper
// calls are followed to a bounded depth with the caller's narrowing passed to
// the helper's state parameter; anything else is dynamic and keeps the
// runtime defect.

import (
	"fmt"
	"os"
	"slices"
	"strings"
)

const machinesStepTemplate = "template:effra/machines:module:Step"

const (
	maxStayHelperDepth = 4
	maxStayWork        = 1 << 14
)

// stayNarrowing is the set of variants the current state may have here.
// nil means unnarrowed: every declared variant.
type stayNarrowing map[string]bool

func (n stayNarrowing) admits(variant string) bool { return n == nil || n[variant] }

func (n stayNarrowing) refine(cell []*MatchPattern) stayNarrowing {
	out := stayNarrowing{}
	for _, pattern := range cell {
		if n.admits(pattern.VariantName) {
			out[pattern.VariantName] = true
		}
	}
	return out
}

func (n stayNarrowing) String() string {
	names := make([]string, 0, len(n))
	for name := range n {
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(names, " | ")
}

func (n stayNarrowing) qualified(enum string) string {
	names := strings.Split(n.String(), " | ")
	for i := range names {
		names[i] = enum + "." + names[i]
	}
	return strings.Join(names, " | ")
}

// stayPath is one visible way the Stay argument can be produced.
type stayPath struct {
	variant  string // literal constructor variant; "" for same/dynamic
	same     bool
	narrowed stayNarrowing // the state's narrowing where the literal is built
	span     Span
	via      []string // helper call chain, outermost first
}

type stayScope struct {
	function *Function
	state    TypeID
	enum     string
	states   map[string]bool  // binding IDs that denote the current state
	lets     map[string]*Expr // let binding ID -> initializer
	active   map[*Function]bool
	depth    int
}

type stayChecker struct {
	c     *checker
	facts *lexicalFacts
	work  int
}

// checkStaySameTag runs after the diagnostic-producing function pass. It needs
// complete lexical facts to resolve names by binding identity; without them it
// claims nothing and the runtime defect remains the only enforcement.
func (c *checker) checkStaySameTag() {
	facts := c.result.lexical
	if facts == nil || !facts.complete {
		return
	}
	s := &stayChecker{c: c, facts: facts}
	for _, f := range c.program.Functions {
		if _, original := facts.functions[f]; !original || f.Body == nil {
			continue
		}
		scope, ok := s.scopeFor(f, nil, map[*Function]bool{f: true}, 0)
		if !ok {
			continue
		}
		s.walkBlock(scope, f.Body, nil, func(message string, span Span) {
			c.diagnostic("EF138", message, span)
		})
	}
}

// stepState returns S when id is an application of the bundled Step.
func (s *stayChecker) stepState(id TypeID) (TypeID, bool) {
	n := s.c.node(id)
	if n == nil || n.Kind != "application" || n.Declaration != machinesStepTemplate || len(n.Args) != 2 {
		return invalidTypeID, false
	}
	return n.Args[0], true
}

// scopeFor identifies the state parameter of a Step-returning function. The
// Step type supplies S; the only extra fact is which parameter has type S,
// and it must be unique. inherited maps parameter names to "receives the
// caller's current state" when a helper is followed.
func (s *stayChecker) scopeFor(f *Function, inherited map[string]bool, active map[*Function]bool, depth int) (*stayScope, bool) {
	state, ok := s.stepState(f.returnID)
	if !ok {
		return nil, false
	}
	return s.scopeWithState(f, state, inherited, active, depth)
}

func (s *stayChecker) scopeWithState(f *Function, state TypeID, inherited map[string]bool, active map[*Function]bool, depth int) (*stayScope, bool) {
	scope := &stayScope{function: f, state: state, states: map[string]bool{}, lets: map[string]*Expr{}, active: active, depth: depth}
	if n := s.c.node(state); n != nil {
		scope.enum = n.Name
	}
	candidates := []Param{}
	for _, p := range f.Params {
		if p.typeID == state {
			candidates = append(candidates, p)
		}
	}
	for _, p := range candidates {
		if inherited != nil && !inherited[p.Name] {
			continue
		}
		if inherited == nil && len(candidates) != 1 {
			// Two parameters of type S: the Step type cannot say which one is
			// the current state. Conservative: no static claim.
			continue
		}
		scope.states[fmt.Sprintf("binding:parameter:%d", p.Span.Offset)] = true
	}
	return scope, len(scope.states) > 0 || inherited != nil
}

func (s *stayChecker) spend() bool {
	s.work++
	return s.work <= maxStayWork
}

// walkBlock visits every expression with the narrowing in force there.
func (s *stayChecker) walkBlock(scope *stayScope, b *Block, narrowed stayNarrowing, report func(string, Span)) {
	if b == nil {
		return
	}
	for _, statement := range b.Statements {
		if statement.Kind == "let" && statement.Value != nil {
			scope.lets[fmt.Sprintf("binding:let:%d", statement.NameSpan.Offset)] = statement.Value
		}
		s.walk(scope, statement.Value, narrowed, report)
		s.walk(scope, statement.Payload, narrowed, report)
	}
}

func (s *stayChecker) walk(scope *stayScope, e *Expr, narrowed stayNarrowing, report func(string, Span)) {
	if e == nil || !s.spend() {
		return
	}
	switch {
	case e.Kind == "match":
		for _, subject := range e.Args {
			s.walk(scope, subject, narrowed, report)
		}
		for _, arm := range e.Arms {
			armNarrowing, reachable := s.armNarrowing(scope, e, arm, narrowed)
			if !reachable {
				continue
			}
			s.walkBlock(scope, arm.Body, armNarrowing, report)
		}
		return
	case s.isStay(e):
		s.checkStay(scope, e, narrowed, report)
	case e.Kind == "call" && e.ResolvedFunction != nil:
		s.followStepHelper(scope, e, narrowed, report)
	}
	forEachExprChild(e, func(child *Expr) { s.walk(scope, child, narrowed, report) })
	s.walkBlock(scope, e.Then, narrowed, report)
	s.walkBlock(scope, e.Else, narrowed, report)
}

// armNarrowing intersects the narrowing with every cell whose subject is the
// current state. An arm the narrowing excludes is unreachable here.
func (s *stayChecker) armNarrowing(scope *stayScope, match *Expr, arm *MatchArm, narrowed stayNarrowing) (stayNarrowing, bool) {
	out := narrowed
	for index, subject := range match.Args {
		if index >= len(arm.Patterns) || !s.denotesState(scope, subject, 0) {
			continue
		}
		out = out.refine(arm.Patterns[index])
		if len(out) == 0 {
			return nil, false
		}
	}
	return out, true
}

func (s *stayChecker) binding(e *Expr) string {
	if e == nil || e.Kind != "name" {
		return ""
	}
	return s.facts.uses[e]
}

// denotesState follows let aliases of the current state by binding identity.
func (s *stayChecker) denotesState(scope *stayScope, e *Expr, depth int) bool {
	id := s.binding(e)
	if id == "" || depth > 16 {
		return false
	}
	if scope.states[id] {
		return true
	}
	if value, ok := scope.lets[id]; ok {
		return s.denotesState(scope, value, depth+1)
	}
	return false
}

func (s *stayChecker) isStay(e *Expr) bool {
	return e.Kind == "construct" && e.ResolvedTemplate != nil && e.ResolvedTemplate.Identity == machinesStepTemplate && e.Left != nil && e.Left.Name == "Stay"
}

func (s *stayChecker) checkStay(scope *stayScope, e *Expr, narrowed stayNarrowing, report func(string, Span)) {
	stepState, ok := s.stepState(e.checked.valueID())
	if !ok || stepState != scope.state {
		return
	}
	var argument *Expr
	for _, field := range e.Fields {
		if field.Name == "next" {
			argument = field.Value
		}
	}
	for _, path := range s.paths(scope, argument, narrowed, nil) {
		if path.variant == "" || path.narrowed == nil || len(path.narrowed) == 1 && path.narrowed[path.variant] {
			continue
		}
		message := fmt.Sprintf("Step.Stay keeps the current entry, so it cannot change the state tag: this arm narrows the state to %s but Stay constructs %s.%s; use Step.Go", path.narrowed.qualified(scope.enum), scope.enum, path.variant)
		if path.narrowed.admits(path.variant) {
			message = fmt.Sprintf("Step.Stay keeps the current entry, so it cannot change the state tag: this arm admits %s, so the literal %s.%s changes the tag for another alternative; split the arm or use Stay with the current state", path.narrowed.qualified(scope.enum), scope.enum, path.variant)
		}
		if len(path.via) > 0 {
			message += " (through helper " + strings.Join(path.via, " -> ") + ")"
		}
		report(message, e.Span)
	}
}

// paths is the bounded tail walk of a Stay argument. Literal constructors of
// S are visible tags; the current state is "same"; anything else is dynamic.
func (s *stayChecker) paths(scope *stayScope, e *Expr, narrowed stayNarrowing, via []string) []stayPath {
	if e == nil || !s.spend() {
		return []stayPath{{}}
	}
	if s.denotesState(scope, e, 0) {
		return []stayPath{{same: true, span: e.Span, via: via}}
	}
	switch e.Kind {
	case "name":
		if value, ok := scope.lets[s.binding(e)]; ok {
			return s.paths(scope, value, narrowed, via)
		}
	case "construct":
		if e.checked.valueID() == scope.state && e.Left != nil && e.Left.Kind == "member" {
			return []stayPath{{variant: e.Left.Name, narrowed: narrowed, span: e.Span, via: via}}
		}
	case "if":
		return append(s.blockPaths(scope, e.Then, narrowed, via), s.blockPaths(scope, e.Else, narrowed, via)...)
	case "match":
		out := []stayPath{}
		for _, arm := range e.Arms {
			armNarrowing, reachable := s.armNarrowing(scope, e, arm, narrowed)
			if reachable {
				out = append(out, s.blockPaths(scope, arm.Body, armNarrowing, via)...)
			}
		}
		return out
	case "call":
		if callee := e.ResolvedFunction; callee != nil && callee.returnID == scope.state && callee.Body != nil && !scope.active[callee] && scope.depth < maxStayHelperDepth {
			if _, original := s.facts.functions[callee]; original {
				inner := s.helperScope(scope, callee, e, scope.state)
				return s.blockPaths(inner, callee.Body, narrowed, append(slices.Clone(via), callee.Name))
			}
		}
	}
	return []stayPath{{span: e.Span, via: via}}
}

func (s *stayChecker) blockPaths(scope *stayScope, b *Block, narrowed stayNarrowing, via []string) []stayPath {
	if b == nil || len(b.Statements) == 0 {
		return []stayPath{{}}
	}
	for _, statement := range b.Statements {
		if statement.Kind == "let" && statement.Value != nil {
			scope.lets[fmt.Sprintf("binding:let:%d", statement.NameSpan.Offset)] = statement.Value
		}
	}
	last := b.Statements[len(b.Statements)-1]
	if last.Kind != "expr" {
		return []stayPath{{}}
	}
	return s.paths(scope, last.Value, narrowed, via)
}

// helperScope maps the caller's current state onto the callee parameters that
// receive it, so the callee is read under the caller's narrowing.
func (s *stayChecker) helperScope(caller *stayScope, callee *Function, call *Expr, state TypeID) *stayScope {
	active := map[*Function]bool{callee: true}
	for f := range caller.active {
		active[f] = true
	}
	inner := &stayScope{function: callee, state: state, enum: caller.enum, states: map[string]bool{}, lets: map[string]*Expr{}, active: active, depth: caller.depth + 1}
	for index, argument := range call.Args {
		if index < len(callee.Params) && s.denotesState(caller, argument, 0) {
			inner.states[fmt.Sprintf("binding:parameter:%d", callee.Params[index].Span.Offset)] = true
		}
	}
	return inner
}

// followStepHelper reads a Step-returning helper under the caller's narrowing
// when it receives the current state. Its own unnarrowed check runs separately.
func (s *stayChecker) followStepHelper(scope *stayScope, call *Expr, narrowed stayNarrowing, report func(string, Span)) {
	callee := call.ResolvedFunction
	if narrowed == nil || callee.Body == nil || scope.active[callee] || scope.depth >= maxStayHelperDepth {
		return
	}
	if _, original := s.facts.functions[callee]; !original {
		return
	}
	state, ok := s.stepState(callee.returnID)
	if !ok || state != scope.state {
		return
	}
	inner := s.helperScope(scope, callee, call, state)
	s.walkBlock(inner, callee.Body, narrowed, func(message string, _ Span) {
		report(message+" (through helper "+callee.Name+")", call.Span)
	})
}

// spikeUserGenericSignatures (SPIKE probe b only) admits user generic function
// signatures so the plan -> handle typing relation can be checked in source.
// The production home is a compiler-distributed effra/actors declaration.
func spikeUserGenericSignatures() bool { return os.Getenv("EFFRA_SPIKE_USER_GENERICS") == "1" }
