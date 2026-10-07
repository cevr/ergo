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
	if !t.isEffect() {
		c.diagnostic("EF105", "recover requires an Effect value", e.Span)
	}
	payload := invalidTypeID
	if _, exists := c.program.Errors[e.Name]; !exists {
		c.diagnostic("EF102", "unknown failure "+e.Name, e.Span)
	} else if slices.Contains(builtinErrors(), e.Name) {
		c.diagnostic("EF106", "recover binds a declared error payload; handle builtin failure "+e.Name+" with catch", e.Span)
	} else {
		payload = c.canonicalRef(typeRef(e.Name))
		if !c.hasRow(t, true, e.Name) {
			c.diagnostic("EF107", "effect does not admit failure "+e.Name, e.Span)
		}
	}
	node := handler.node()
	if handler.isEffect() || node == nil || node.Kind != "callable" {
		c.diagnostic("EF106", "recovery handler must be a function value accepting "+e.Name, e.Right.Span)
		return t
	}
	if len(node.Args) != 1 || (payload != invalidTypeID && !c.assignable(payload, node.Args[0], 0)) {
		c.diagnostic("EF106", "recovery handler must accept exactly the "+e.Name+" payload", e.Right.Span)
	}
	if result := c.node(node.Result); (result == nil || result.Kind != "never") && !c.assignable(node.Result, t.resultID(), 0) {
		c.diagnostic("EF106", "recovery handler must return "+c.displayTypeID(t.resultID()), e.Right.Span)
	}
	// The recovered recipe publishes either the original success or the
	// handler's invocation result. Join both result ownerships and both
	// capture sets: dropping either branch would turn an acquisition into a
	// false borrowed proof.
	argument := c.checkedDataID(payload, nil, nil)
	handled := c.callbackResultOwnership(handler.callableEvidence, []checkedExpression{argument}, node.Result, 0)
	t.setOwnership(mergeFacts(t.ownershipFacts(), handled))
	t.setCaptures(mergeFacts(t.captureFacts(), handler.captureFacts()))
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
