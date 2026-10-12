package compiler

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
)

// Spike #134 option H, review 2 M1: the prototype of `ef fix` for the owned
// fork rule. It wraps in `scope { }` only the region from a fork to the
// statement-level observation of its handle (a join or an interrupt) in the
// same block, and only when nothing inside the new scope runs anything
// except the owned forks and their joins, plus pure local computation
// (review 4, Major 1; the orchestrator's structural rule). The rule never
// trusts a call by its name or by the purity of its operands:
//
//   - the fork's operand only builds a recipe: a name, or a call on names,
//     literals and pure constructors, optionally under the timeout and
//     provide postfixes (review 3, Major 1a: Go evaluates the operand under
//     the caller's owner before forking);
//   - no handler appears anywhere in the region, neither on an observation
//     nor on a fork operand: catch, recover and orFail are reported, since
//     a handler's code runs under whichever owner runs it (review 4, r1, r2);
//   - every observation is a whole statement, `run h.join()`,
//     `run h.interrupt()` or `let v = run h.join()`;
//   - every other statement of the region is a `let` of a pure local value
//     (names, literals, constructors, comparisons and boolean operators):
//     no `run` of any service or function, whatever its name (review 4, r8:
//     Clock and Console are replaceable services), no fork, no block, no fail;
//   - the handle is used nowhere except at its observations;
//   - only the region's last statement may fail, so at every exit of the
//     region every child it started has been observed;
//   - no name bound in the region is used after it, except the last
//     statement's own `let`, which becomes `let v = scope { ... }`.
//
// So the only code that executes inside the new scope is the forked
// recipes, each in its own child owner as before, and the joins. The
// children are the last things registered with the dynamic owner when they
// start and are done when the region ends, so the exits, the outputs, the
// failures, the owner's LIFO close order and the resources each owner holds
// are unchanged. One observation does change (review 3, Major 1b): the owner
// tree. A joined child stays listed under the enclosing owner today, and
// after the fix it is listed under the new scope, which has closed; so a
// later Runtime.inspect reports fewer children. That difference is
// documented and asserted, not hidden.
// Everything else is left alone and reported with a reason and a manual
// migration.

// FixReport is one fork that the fix leaves for manual migration.
type FixReport struct {
	Function string
	Line     int
	Reason   string
	Manual   string
}

// FixResult is the outcome of fixing one source.
type FixResult struct {
	Source  string
	Wrapped int
	Reports []FixReport
}

const (
	fixFireAndForget = "fire-and-forget child: the handle is never joined or interrupted in the forking block"
	fixHandleEscapes = "the handle is used other than at a statement-level join or interrupt (returned, passed, stored, raced or cancelled)"
	fixNotStatement  = "the fork is not the value of a let statement"
	fixRegionActs    = "a statement inside the fork-to-join region runs something other than the forks and their joins (a service or function call, whatever its name), forks, opens a block or fails"
	fixRegionHandler = "the region contains a handler (catch, recover or orFail), whose code would run under the new scope instead of the enclosing owner"
	fixEarlyFailure  = "an observation that can fail is followed by another observation, so a failure would leave a child running"
	fixBindingAfter  = "a name bound inside the region is used after it"
	fixUnchecked     = "the legacy source does not check, so the region's failure rows are unknown"
	fixRecipeResult  = "the joined value is itself a recipe, which a scope block cannot yield"
	fixUnparsed      = "the legacy source does not parse"
	fixOperandActs   = "an operand of the fork may run, acquire or fail when it is evaluated; only names, literals and pure constructors are proved inert"
)

var fixManual = map[string]string{
	fixFireAndForget: "put the fork in the scope that should own the child: usually the caller's (pass the recipe up and fork it there), or the provide block whose provision the child should live as long as (layer worker entries are not part of option H; see U-workers)",
	fixHandleEscapes: "keep the handle inside one scope; return the child's result instead of the handle, or fork the recipe where the handle is used",
	fixNotStatement:  "bind the fork with let inside a scope",
	fixRegionActs:    "move the other statements out of the region, or wrap it by hand and decide which owner what they run belongs to",
	fixRegionHandler: "join plainly inside the scope and apply the handler to the scope's result outside it, or wrap by hand and decide which owner the handler's work belongs to",
	fixEarlyFailure:  "join the children in an order where only the last observation can fail, or wrap by hand and accept that the failure interrupts the siblings",
	fixBindingAfter:  "return the value from the scope block, or wrap a larger region by hand",
	fixUnchecked:     "fix the legacy diagnostics first",
	fixRecipeResult:  "run the joined recipe inside the scope, or wrap by hand",
	fixUnparsed:      "fix the syntax error first",
	fixOperandActs:   "bind the operand first (let x = run ...) in the owner that should hold what it acquires, then fork the recipe over the bound value; or wrap by hand",
}

// Spike134Fix rewrites source so that every fork it can wrap without a
// behaviour change sits in a scope. It checks the source under today's rules.
func Spike134Fix(source string) FixResult {
	previous, had := os.LookupEnv("EFFRA_SPIKE134_OWNED")
	os.Unsetenv("EFFRA_SPIKE134_OWNED")
	r := CompileFor(source, "go")
	if had {
		os.Setenv("EFFRA_SPIKE134_OWNED", previous)
	}
	program := r.Program
	if program == nil {
		parsed, _ := parse(source)
		program = parsed
	}
	f := &fixer{source: source, checked: r.Checked}
	if program == nil {
		return FixResult{Source: source, Reports: []FixReport{{Reason: fixUnparsed, Manual: fixManual[fixUnparsed]}}}
	}
	functions := append([]*Function{}, program.Functions...)
	for _, provider := range program.Providers {
		functions = append(functions, provider.Methods...)
	}
	f.records, f.enums = map[string]bool{}, map[string]bool{}
	for _, record := range program.Records {
		f.records[record.Name] = true
	}
	for _, enum := range program.Enums {
		f.enums[enum.Name] = true
	}
	for _, function := range functions {
		if function.Body == nil {
			continue
		}
		f.function = function.Name
		f.block(function.Body)
	}
	sort.Slice(f.edits, func(i, j int) bool { return f.edits[i].start > f.edits[j].start })
	out := source
	for _, edit := range f.edits {
		out = out[:edit.start] + edit.text + out[edit.end:]
	}
	sort.SliceStable(f.reports, func(i, j int) bool { return f.reports[i].Line < f.reports[j].Line })
	return FixResult{Source: out, Wrapped: len(f.edits), Reports: f.reports}
}

type fixEdit struct {
	start, end int
	text       string
}

type fixer struct {
	source   string
	checked  bool
	function string
	edits    []fixEdit
	reports  []FixReport
	records  map[string]bool
	enums    map[string]bool
}

// pureValue reports an operand whose evaluation runs nothing, acquires
// nothing and fails nothing: a name, a literal, a field or enum member of a
// pure value, or a record or enum constructor applied to pure operands
// (review 3, Major 1a; re-plan decision 2). Anything else, including a call
// of an ordinary function, is not proved inert.
func (f *fixer) pureValue(e *Expr) bool {
	if e == nil {
		return true
	}
	switch e.Kind {
	case "name", "string", "integer", "bool", "void":
		return true
	case "unary":
		return e.Left != nil && e.Left.Kind == "integer"
	case "member":
		return f.pureValue(e.Left)
	case "construct":
		for _, field := range e.Fields {
			if !f.pureValue(field.Value) {
				return false
			}
		}
		return e.Left == nil || e.Left.Kind == "name" || e.Left.Kind == "member"
	case "call":
		constructor := e.Left != nil && ((e.Left.Kind == "name" && f.records[e.Left.Name]) ||
			(e.Left.Kind == "member" && e.Left.Left != nil && e.Left.Left.Kind == "name" && f.enums[e.Left.Left.Name]))
		if !constructor || len(e.Fields) > 0 {
			return false
		}
		for _, arg := range e.Args {
			if !f.pureValue(arg) {
				return false
			}
		}
		return true
	}
	return false
}

// pureRecipe reports a fork operand whose evaluation only builds a recipe:
// a name, or a call of a function or service operation on pure operands,
// optionally under the recipe postfixes (timeout, provide, provideLayer, and
// catch, recover and orFail, which fixRegionHandler then refuses) with pure
// operands. The callee is not restricted: a plain fn that returns a recipe
// runs its body when the operand is evaluated, inside the new scope, and a
// plain fn performs no effect (review 5, Optional 1). Go evaluates a fork's
// operand before efFork, under the caller's owner (emit_go.go), so an
// acquisition in it would move into the new scope and close early (review 3,
// f1).
func (f *fixer) pureRecipe(e *Expr) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case "name":
		return true
	case "call":
		callee := e.Left != nil && (e.Left.Kind == "name" || (e.Left.Kind == "member" && e.Left.Left != nil && e.Left.Left.Kind == "name"))
		if !callee || len(e.Fields) > 0 {
			return false
		}
		for _, arg := range e.Args {
			if !f.pureValue(arg) {
				return false
			}
		}
		return true
	case "timeout", "provide", "provideLayer", "catch", "recover", "orFail":
		// Building a postfix is pure when its operands are. Whether a handler
		// may appear at all is decided separately (fixRegionHandler).
		return f.pureRecipe(e.Left) && f.pureValue(e.Right)
	}
	return false
}

// pureLocal reports a value computed locally without running, acquiring or
// failing: a pure value, or comparisons and boolean operators over pure
// locals. Arithmetic is excluded conservatively, not because a failure is
// known: i64 division needs a divisor the checker proves nonzero (EF150) and
// i64 overflow wraps on both targets (review 5, Optional 1), but keeping the
// admitted operators to those defined on every operand keeps the rule's
// proof obligation to the operators themselves.
func (f *fixer) pureLocal(e *Expr) bool {
	if e != nil && e.Kind == "binary" {
		switch e.Name {
		case "==", "!=", "<", "<=", ">", ">=", "&&", "||":
			return f.pureLocal(e.Left) && f.pureLocal(e.Right)
		}
		return false
	}
	return f.pureValue(e)
}

// fixContainsHandler reports a catch, recover or orFail anywhere in e.
func fixContainsHandler(e *Expr) bool {
	found := false
	fixWalk(e, func(x *Expr) bool {
		if x.Kind == "catch" || x.Kind == "recover" || x.Kind == "orFail" ||
			(x.Kind == "call" && x.Left != nil && x.Left.Kind == "member" && slices.Contains([]string{"catch", "recover", "orFail"}, x.Left.Name)) {
			found = true
		}
		return !found
	})
	return found
}

// plainObservation is the handle observed by a statement that is exactly
// `run h.join()`, `run h.interrupt()` or `let v = run h.join()`.
func plainObservation(s *Statement) string {
	if (s.Kind != "expr" && s.Kind != "let") || s.Payload != nil || s.Value == nil || s.Value.Kind != "run" {
		return ""
	}
	e := s.Value.Left
	if e == nil || e.Kind != "call" || len(e.Args) != 0 || len(e.Fields) != 0 || e.Left == nil || e.Left.Kind != "member" ||
		(e.Left.Name != "join" && e.Left.Name != "interrupt") || e.Left.Left == nil || e.Left.Left.Kind != "name" {
		return ""
	}
	return e.Left.Left.Name
}

func (f *fixer) report(span Span, reason string) {
	f.reports = append(f.reports, FixReport{Function: f.function, Line: span.Line, Reason: reason, Manual: fixManual[reason]})
}

// candidate is a `let h = fork X` statement at index at.
type candidate struct {
	at     int
	name   string
	span   Span
	last   int
	failed []int // indexes of observations that can fail
	obs    []int
}

func (f *fixer) block(b *Block) {
	if b == nil {
		return
	}
	var candidates []*candidate
	for i, s := range b.Statements {
		if s.Kind == "let" && s.Value != nil && s.Value.Kind == "fork" && !fixContainsFork(s.Value.Left) {
			candidates = append(candidates, &candidate{at: i, name: s.Name, span: s.Value.Span, last: -1})
			continue
		}
		// Forks directly in this statement (not in a nested block) cannot be
		// wrapped; nested blocks are fixed on their own.
		for _, fork := range fixDirectForks(s) {
			reason := fixNotStatement
			if s.Kind == "expr" && s.Value == fork {
				reason = fixFireAndForget
			}
			f.report(fork.Span, reason)
		}
		for _, nested := range fixNestedBlocks(s) {
			f.block(nested)
		}
	}
	var fixable []*candidate
	for _, c := range candidates {
		operand := b.Statements[c.at].Value.Left
		if !f.pureRecipe(operand) {
			f.report(c.span, fixOperandActs)
			continue
		}
		if fixContainsHandler(operand) {
			f.report(c.span, fixRegionHandler)
			continue
		}
		reason := f.observations(b, c)
		if reason != "" {
			f.report(c.span, reason)
			continue
		}
		fixable = append(fixable, c)
	}
	// Merge overlapping regions.
	sort.Slice(fixable, func(i, j int) bool { return fixable[i].at < fixable[j].at })
	var groups [][]*candidate
	for _, c := range fixable {
		if n := len(groups); n > 0 && c.at <= groupEnd(groups[n-1]) {
			groups[n-1] = append(groups[n-1], c)
			continue
		}
		groups = append(groups, []*candidate{c})
	}
	for _, group := range groups {
		f.region(b, group)
	}
}

func groupEnd(group []*candidate) int {
	end := -1
	for _, c := range group {
		end = max(end, c.last)
	}
	return end
}

// observations finds the statement-level observations of c's handle after
// its fork and returns a reason when the handle is used any other way.
func (f *fixer) observations(b *Block, c *candidate) string {
	for j := c.at + 1; j < len(b.Statements); j++ {
		s := b.Statements[j]
		if s.Kind == "let" && s.Name == c.name {
			return fixHandleEscapes
		}
		refs := fixCountName(s, c.name)
		if refs == 0 {
			continue
		}
		observation := fixObservation(s, c.name)
		if refs != 1 || observation == nil {
			return fixHandleEscapes
		}
		c.obs = append(c.obs, j)
		c.last = j
		if !f.checked || len(observation.Executed.Failures) > 0 {
			c.failed = append(c.failed, j)
		}
	}
	if c.last < 0 {
		return fixFireAndForget
	}
	return ""
}

func (f *fixer) region(b *Block, group []*candidate) {
	start, end := group[0].at, groupEnd(group)
	forks := map[int]bool{}
	observations := map[int]bool{}
	var failing []int
	for _, c := range group {
		forks[c.at] = true
		for _, j := range c.obs {
			observations[j] = true
		}
		failing = append(failing, c.failed...)
	}
	fail := func(reason string) {
		for _, c := range group {
			f.report(c.span, reason)
		}
	}
	for k := start; k <= end; k++ {
		s := b.Statements[k]
		if forks[k] {
			continue
		}
		if reason := f.regionStatement(s, observations[k]); reason != "" {
			fail(reason)
			return
		}
	}
	for _, j := range failing {
		if j != end {
			if !f.checked {
				fail(fixUnchecked)
			} else {
				fail(fixEarlyFailure)
			}
			return
		}
	}
	last := b.Statements[end]
	for k := start; k <= end; k++ {
		s := b.Statements[k]
		if s.Kind != "let" || (k == end) {
			continue
		}
		for later := end + 1; later < len(b.Statements); later++ {
			if fixCountName(b.Statements[later], s.Name) > 0 {
				fail(fixBindingAfter)
				return
			}
		}
	}
	tail := end == len(b.Statements)-1 && last.Kind == "expr"
	if observation := fixObservationOf(last, group); observation != nil && (tail || last.Kind == "let") && (!f.checked || observation.checked.isEffect()) {
		fail(fixRecipeResult)
		return
	}
	first := b.Statements[start]
	from := first.Extent.Offset
	to := last.Extent.Offset + last.Extent.Length
	prefix := ""
	body := f.source[from:to]
	if last.Kind == "let" {
		eq := strings.Index(f.source[last.NameSpan.Offset+last.NameSpan.Length:], "=")
		valueStart := last.NameSpan.Offset + last.NameSpan.Length + eq + 1
		for valueStart < len(f.source) && (f.source[valueStart] == ' ' || f.source[valueStart] == '\t') {
			valueStart++
		}
		prefix = "let " + last.Name + " = "
		body = f.source[from:last.Extent.Offset] + f.source[valueStart:to]
	}
	// A region that ends in a statement position discards its value, so the
	// scope yields void rather than a value nobody reads.
	closing := ""
	if !tail && last.Kind == "expr" {
		closing = "; void"
	}
	text := prefix + "scope { " + body + closing + " }"
	if strings.Contains(body, "\n") {
		indent := fixIndent(f.source, from)
		body = strings.ReplaceAll(body, "\n", "\n    ")
		if closing != "" {
			closing = "\n" + indent + "    void"
		}
		text = prefix + "scope {\n" + indent + "    " + body + closing + "\n" + indent + "}"
	}
	f.edits = append(f.edits, fixEdit{start: from, end: to, text: text})
}

func fixIndent(source string, offset int) string {
	lineStart := strings.LastIndex(source[:offset], "\n") + 1
	i := lineStart
	for i < offset && (source[i] == ' ' || source[i] == '\t') {
		i++
	}
	return source[lineStart:i]
}

// fixObservation returns the `run` expression that observes name when s is a
// statement whose one use of name is `run name.join()` or `run
// name.interrupt()`, optionally followed by catch, recover or orFail.
func fixObservation(s *Statement, name string) *Expr {
	var found *Expr
	fixWalkShallow(s, func(e *Expr) bool {
		if found != nil {
			return false
		}
		if e.Kind == "run" && fixObservedName(e.Left) == name {
			found = e
			return false
		}
		return true
	})
	return found
}

func fixObservedName(e *Expr) string {
	for e != nil {
		switch {
		case e.Kind == "call" && e.Left != nil && e.Left.Kind == "member" && (e.Left.Name == "join" || e.Left.Name == "interrupt"):
			if e.Left.Left != nil && e.Left.Left.Kind == "name" {
				return e.Left.Left.Name
			}
			return ""
		case e.Kind == "catch" || e.Kind == "recover" || e.Kind == "orFail":
			e = e.Left
		case e.Kind == "call" && e.Left != nil && e.Left.Kind == "member" && slices.Contains([]string{"catch", "recover", "orFail"}, e.Left.Name):
			e = e.Left.Left
		default:
			return ""
		}
	}
	return ""
}

// regionStatement returns the reason a statement inside a region would
// run code under the new scope, or "" when it runs nothing but an
// observation (when observation is true) or computes a pure local value.
func (f *fixer) regionStatement(s *Statement, observation bool) string {
	var handler bool
	fixWalkStatement(s, func(e *Expr) bool {
		if fixContainsHandler(e) {
			handler = true
		}
		return false
	})
	if handler {
		return fixRegionHandler
	}
	if observation {
		if plainObservation(s) == "" {
			return fixRegionActs
		}
		return ""
	}
	if s.Kind == "let" && s.Payload == nil && f.pureLocal(s.Value) {
		return ""
	}
	return fixRegionActs
}

func fixCountName(s *Statement, name string) int {
	count := 0
	fixWalkStatement(s, func(e *Expr) bool {
		if e.Kind == "name" && e.Name == name {
			count++
		}
		return true
	})
	return count
}

func fixContainsFork(e *Expr) bool {
	found := false
	fixWalk(e, func(x *Expr) bool {
		if x.Kind == "fork" {
			found = true
		}
		return !found
	})
	return found
}

// fixDirectForks are the forks of s outside every nested block and every
// scope.
func fixDirectForks(s *Statement) []*Expr {
	var forks []*Expr
	var visit func(e *Expr)
	visit = func(e *Expr) {
		if e == nil || e.Kind == "scope" {
			return
		}
		if e.Kind == "fork" {
			forks = append(forks, e)
		}
		visit(e.Left)
		visit(e.Right)
		for _, a := range e.Args {
			visit(a)
		}
		for _, fv := range e.Fields {
			visit(fv.Value)
		}
	}
	visit(s.Value)
	visit(s.Payload)
	return forks
}

// fixNestedBlocks are the blocks of s outside every scope.
func fixNestedBlocks(s *Statement) []*Block {
	return append(fixExprBlocks(s.Value), fixExprBlocks(s.Payload)...)
}

func fixExprBlocks(e *Expr) []*Block {
	var blocks []*Block
	var visit func(e *Expr)
	visit = func(e *Expr) {
		if e == nil || e.Kind == "scope" {
			return
		}
		if e.Then != nil {
			blocks = append(blocks, e.Then)
		}
		if e.Else != nil {
			blocks = append(blocks, e.Else)
		}
		for _, arm := range e.Arms {
			if arm.Body != nil {
				blocks = append(blocks, arm.Body)
			}
		}
		visit(e.Left)
		visit(e.Right)
		for _, a := range e.Args {
			visit(a)
		}
		for _, fv := range e.Fields {
			visit(fv.Value)
		}
	}
	visit(e)
	return blocks
}

func fixWalkStatement(s *Statement, visit func(*Expr) bool) {
	fixWalk(s.Value, visit)
	fixWalk(s.Payload, visit)
}

// fixWalk visits e and its subexpressions, including nested blocks.
func fixWalk(e *Expr, visit func(*Expr) bool) {
	if e == nil || !visit(e) {
		return
	}
	fixWalk(e.Left, visit)
	fixWalk(e.Right, visit)
	for _, a := range e.Args {
		fixWalk(a, visit)
	}
	for _, fv := range e.Fields {
		fixWalk(fv.Value, visit)
	}
	for _, b := range []*Block{e.Then, e.Else} {
		if b != nil {
			for _, s := range b.Statements {
				fixWalkStatement(s, visit)
			}
		}
	}
	for _, arm := range e.Arms {
		if arm.Body != nil {
			for _, s := range arm.Body.Statements {
				fixWalkStatement(s, visit)
			}
		}
	}
}

func (r FixReport) String() string {
	return fmt.Sprintf("%s:%d: %s; manual: %s", r.Function, r.Line, r.Reason, r.Manual)
}

// fixObservationOf is the observation in s of any handle of group.
func fixObservationOf(s *Statement, group []*candidate) *Expr {
	for _, c := range group {
		if observation := fixObservation(s, c.name); observation != nil {
			return observation
		}
	}
	return nil
}

// fixWalkShallow visits the expressions of s without entering nested blocks,
// so an observation inside an if or match branch is not statement-level.
func fixWalkShallow(s *Statement, visit func(*Expr) bool) {
	var walk func(e *Expr)
	walk = func(e *Expr) {
		if e == nil || !visit(e) {
			return
		}
		walk(e.Left)
		walk(e.Right)
		for _, a := range e.Args {
			walk(a)
		}
		for _, fv := range e.Fields {
			walk(fv.Value)
		}
	}
	walk(s.Value)
	walk(s.Payload)
}
