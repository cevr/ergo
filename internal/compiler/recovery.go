package compiler

import (
	"slices"
	"strconv"
	"strings"
)

// recoverFailure checks `recipe.recover<E>(handler)`. The handler is an
// ordinary callable value which receives the declared E payload. Recovery
// eliminates exactly E from the recipe's carried failure row and adds the
// handler's own success, failure and service contract. It constructs a new
// recipe; neither the original recipe nor the handler runs here.
//
// Only a solitary typed E failure reaches the handler at run time. Defects,
// interruption and composite causes (including cleanup failures) propagate
// unchanged, as for the pure catch fallback.
func (c *checker) recoverFailure(e *Expr, env map[string]checkedExpression, inEffect bool) checkedExpression {
	t := c.expr(e.Left, env, inEffect)
	if c.abstractRow(t.failureRow()) {
		c.diagnostic("EF125", "recovery of an abstract row requires an unsupported row difference constraint", e.Span)
	}
	handler := c.expr(e.Right, env, false)
	c.expect(t.isEffect(), "EF105", "recover requires an Effect value", e.Span, t)
	payload := invalidTypeID
	if _, exists := c.program.Errors[e.Name]; !exists {
		c.diagnostic("EF102", "unknown failure "+e.Name, e.Span)
	} else if slices.Contains(builtinErrors(), e.Name) {
		c.diagnostic("EF106", "recover binds a declared error payload; handle builtin failure "+e.Name+" with catch", e.Span)
	} else {
		payload = c.canonicalRef(typeRef(e.Name))
		c.expect(c.hasRow(t, true, e.Name), "EF107", "effect does not admit failure "+e.Name, e.Span, t)
	}
	node := handler.node()
	if handler.isEffect() || node == nil || node.Kind != "callable" {
		c.expect(false, "EF106", "recovery handler must be a function value accepting "+e.Name, e.Right.Span, handler)
		return t
	}
	if len(node.Args) != 1 || (payload != invalidTypeID && !c.assignable(payload, node.Args[0], 0)) {
		c.diagnostic("EF106", "recovery handler must accept exactly the "+e.Name+" payload", e.Right.Span)
	}
	if result := c.node(node.Result); (result == nil || result.Kind != "never") && !c.assignable(node.Result, t.resultID(), 0) {
		c.diagnostic("EF106", "recovery handler must return "+c.displayTypeID(t.resultID()), e.Right.Span)
	}
	// The recovered recipe publishes either the original success or the
	// handler's invocation result. Join both complete result occurrences
	// (ownership, held captures and field evidence) and both capture sets:
	// dropping either branch would turn an acquisition into a false borrowed
	// proof.
	argument := c.checkedDataID(payload, c.failurePayloadOwnership(payload), nil)
	handled := c.handlerResult(handler.callableEvidence, argument, node.Result, t.resultID(), node.Mode == "effect", e.Span)
	t.setOwnership(mergeFacts(t.ownershipFacts(), handled.ownership))
	t.setCaptures(mergeFacts(mergeFacts(t.captureFacts(), heldFacts(handler, 0)), handled.captures))
	if handled.succeeds {
		t.fields = c.joinKnownFields(t.resultID(), t.fields, handled.fields, e.Span)
	}
	// A callable produced by the handler has no named-callee evidence.
	t.callableEvidence = joinCallableEvidence(t.callableEvidence, callableEvidence{})
	t.callableDecl = nil
	failures := remove(c.rowLabels(t.failureRow()), e.Name)
	services := c.rowLabels(t.serviceRow())
	if node.Mode == "effect" {
		failures = union(failures, c.rowLabels(node.FailureRow))
		services = union(services, c.rowLabels(node.ServiceRow))
	}
	t.value = c.recontractRows(t, c.internRow(failures), c.internRow(services))
	return t
}

// failurePayloadOwnership is the provenance of a payload handed to a recovery
// handler. `fail` refuses a payload owned by a scope it leaves, so each
// payload handle is borrowed from outside the failing recipe or acquired by
// it. Failure rows carry no finer summary, so every handle is treated as
// acquired: owned by the executor of the recovered recipe's layer, Exec(0).
func (c *checker) failurePayloadOwnership(payload TypeID) []OwnershipFact {
	facts := c.unknownOwnershipID(payload)
	for i := range facts {
		facts[i] = withOwner(facts[i], execOwner(0))
		facts[i].Origin = failurePayloadOrigin
	}
	return normalizeFacts(facts)
}

const failurePayloadOrigin = "failure-payload"

// handledResult is one recovery handler invocation's successful occurrence,
// numbered like the recovered recipe: the handler runs inside the failing
// execution, so its result is that execution's success. A handler proven
// never to succeed has succeeds false and contributes only its rows.
type handledResult struct {
	ownership []OwnershipFact
	captures  []OwnershipFact
	fields    map[string]checkedExpression
	succeeds  bool
}

// handlerResult summarizes one invocation of a recovery handler. An effect
// handler's invocation layer is the recovered recipe's layer 0; a pure
// handler's result is that layer's success, one binder deeper than the
// handler's own numbering.
func (c *checker) handlerResult(evidence callableEvidence, argument checkedExpression, result, layout TypeID, effect bool, span Span) handledResult {
	layers := c.invocationLayers(result, effect)
	shift := 0
	if !effect {
		shift = 1
	}
	env := make([]OwnershipFact, layers+1)
	for i := range env {
		env[i] = execOwner(i + shift)
	}
	invoked := c.invocationEvidence(evidence, []checkedExpression{argument}, result, effect, env, 0)
	out := handledResult{ownership: invoked.ownership, captures: shiftHeldLayers(invoked.captures, shift), fields: invoked.fields, succeeds: true}
	if !evidence.unresolved && evidence.count > 0 && evidence.parameter == nil {
		out.succeeds = slices.ContainsFunc(evidence.callees[:evidence.count], func(f *Function) bool { return !f.returnsNever })
	}
	return out
}

// joinKnownFields joins two field evidence maps for values of one layout.
// Missing evidence on either side may denote any value, so the join is
// missing too rather than the other side's narrower evidence.
func (c *checker) joinKnownFields(layout TypeID, a, b map[string]checkedExpression, span Span) map[string]checkedExpression {
	if a == nil || b == nil {
		return nil
	}
	left, right := c.checkedDataID(layout, nil, nil), c.checkedDataID(layout, nil, nil)
	left.fields, right.fields = a, b
	return c.joinExpressionFields(left, right, span, 0, new(int))
}

// recoverFailure lowers recovery to efRecover. The recipe and handler values
// are evaluated in source order when the recovered recipe is constructed; the
// handler is invoked only inside the runtime recovery path, so a pure handler
// panic becomes a defect of that recipe.
func (g *goEmitter) recoverFailure(e *Expr, effect bool, ret string, out *strings.Builder) string {
	left := g.expr(e.Left, effect, ret, out)
	program := g.temp()
	out.WriteString(program + " := " + left + "\n")
	right := g.expr(e.Right, false, ret, out)
	handler := g.temp()
	out.WriteString(handler + " := " + right + "\n")
	valueType := g.resultType(e)
	invoke := "return " + handler + "(efPayload)"
	if node := e.Right.checked.node(); node == nil || node.Mode != "effect" {
		value := handler + "(efPayload)"
		if node != nil && canonicalVoidType(g.program.semantic, node.Result) {
			value = "struct{}{}"
			invoke = handler + "(efPayload)\n"
		} else {
			invoke = ""
		}
		invoke = "return func(efContext) efExit[" + valueType + "] {\n" + invoke + "return er.Succeed[" + valueType + "](" + value + ")\n}"
	}
	return "efRecover(" + program + ", " + strconv.Quote(e.Name) + ", func(efPayload efType_" + goIdent(e.Name) + ") efEffect[" + valueType + "] {\n" + invoke + "\n})"
}
