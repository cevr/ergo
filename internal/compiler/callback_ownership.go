package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
)

// Callable flow evidence is independent from ownership of its eventual result.
type callableEvidence struct {
	callees       [8]*Function
	count         int
	parameter     *Function
	parameterName string
	parameterPath string
	unresolved    bool
}

type callbackResultRelation struct {
	key       string
	callee    callableEvidence
	arguments []checkedExpression
	result    TypeID
	path      string
}

func namedCallableEvidence(f *Function) callableEvidence {
	var evidence callableEvidence
	evidence.callees[0] = f
	evidence.count = 1
	return evidence
}

func joinCallableEvidence(a, b callableEvidence) callableEvidence {
	if a == b {
		return a
	}
	if a.parameter != nil || b.parameter != nil || a.unresolved || b.unresolved || a.count == 0 || b.count == 0 {
		return callableEvidence{unresolved: true}
	}
	result := a
	for _, f := range b.callees[:b.count] {
		if slices.Contains(result.callees[:result.count], f) {
			continue
		}
		if result.count == len(result.callees) {
			return callableEvidence{unresolved: true}
		}
		result.callees[result.count] = f
		result.count++
	}
	slices.SortFunc(result.callees[:result.count], func(a, b *Function) int { return strings.Compare(a.Identity, b.Identity) })
	return result
}

func substituteCallableEvidence(evidence callableEvidence, f *Function, arguments []checkedExpression) callableEvidence {
	if evidence.parameter != f {
		return evidence
	}
	for i, p := range f.Params {
		if p.Name == evidence.parameterName && i < len(arguments) {
			if value, known := fieldOccurrence(arguments[i], evidence.parameterPath); known {
				return value.callableEvidence
			}
			return callableEvidence{unresolved: true}
		}
	}
	return callableEvidence{unresolved: true}
}

// Interning retained semantic evidence, rather than occurrence addresses,
// makes recursive summary convergence and relation storage explicitly finite.
func (c *checker) callbackRelation(callee callableEvidence, arguments []checkedExpression, result TypeID, path string) *callbackResultRelation {
	var key strings.Builder
	writeEvidence := func(e callableEvidence) {
		if e.parameter != nil {
			key.WriteString(e.parameter.Identity)
			key.WriteByte(':')
			key.WriteString(e.parameterName)
			key.WriteByte(':')
			key.WriteString(e.parameterPath)
		}
		for _, f := range e.callees[:e.count] {
			key.WriteString(f.Identity)
			key.WriteByte(',')
		}
		fmt.Fprintf(&key, "/%t;", e.unresolved)
	}
	writeEvidence(callee)
	fmt.Fprintf(&key, "%d:%s;", result, path)
	writeFacts := func(facts []OwnershipFact) {
		fmt.Fprintf(&key, "facts:%d;", len(facts))
		for _, fact := range facts {
			fmt.Fprintf(&key, "%q:%q:%q:%q:%q:%t:%d:%t:%t:%q;", fact.Path, fact.Status, fact.Region, fact.Origin, fact.source, fact.sourceSet, fact.ownerKind, fact.potentialOwner, fact.remainder, fact.remainderExclusions)
			if fact.callbackRelation != nil {
				key.WriteString(fact.callbackRelation.key)
			}
		}
	}
	visits := 0
	var writeOccurrence func(checkedExpression, int) bool
	writeOccurrence = func(argument checkedExpression, depth int) bool {
		visits++
		if depth > 32 || visits > 4096 || key.Len() > 1<<20 {
			return false
		}
		fmt.Fprintf(&key, "%d;", argument.valueID())
		writeEvidence(argument.callableEvidence)
		writeFacts(argument.ownershipFacts())
		writeFacts(argument.captureFacts())
		writeFacts(argument.child)
		fmt.Fprintf(&key, "rows:%d:%d:%d:%d;", argument.evaluation.failureRowID(), argument.evaluation.serviceRowID(), argument.executed.failureRowID(), argument.executed.serviceRowID())
		names := []string{}
		for name := range argument.fields {
			names = append(names, name)
		}
		slices.Sort(names)
		fmt.Fprintf(&key, "fields:%d;", len(names))
		for _, name := range names {
			fmt.Fprintf(&key, "%q;", name)
			if !writeOccurrence(argument.fields[name], depth+1) {
				return false
			}
		}
		return key.Len() <= 1<<20
	}
	for _, argument := range arguments {
		if !writeOccurrence(argument, 0) {
			return nil
		}
	}
	sum := sha256.Sum256([]byte(key.String()))
	id := hex.EncodeToString(sum[:])
	if relation := c.callbackRelations[id]; relation != nil {
		return relation
	}
	if len(c.callbackRelations) >= 4096 {
		return nil
	}
	if c.callbackRelations == nil {
		c.callbackRelations = map[string]*callbackResultRelation{}
	}
	relation := &callbackResultRelation{key: id, callee: callee, arguments: append([]checkedExpression{}, arguments...), result: result, path: path}
	c.callbackRelations[id] = relation
	return relation
}

func (c *checker) callbackResultOwnership(callee callableEvidence, arguments []checkedExpression, result TypeID, depth int) []OwnershipFact {
	if depth < 32 && !callee.unresolved && callee.count > 0 {
		var facts []OwnershipFact
		for _, f := range callee.callees[:callee.count] {
			facts = mergeFacts(facts, c.instantiateCallbackFacts(f.Ownership, f, arguments, depth+1))
		}
		return facts
	}
	layout := result
	if node := c.node(result); node != nil && node.Kind == "recipe" {
		// A returned recipe's own ownership describes what executing it
		// returns; the handles it holds are its captures.
		layout = node.Result
	}
	facts := c.unknownOwnershipID(layout)
	for i := range facts {
		facts[i].potentialOwner = true
		facts[i].Origin = "callback-result"
		facts[i].ownerKind = ownershipOwnerCallbackResult
		if depth < 32 && !callee.unresolved && callee.parameter != nil {
			facts[i].callbackRelation = c.callbackRelation(callee, arguments, result, facts[i].Path)
		}
	}
	return facts
}

// producedRecipeCaptures is the held-capture evidence of a recipe returned by
// one invocation of callable evidence: the handles the produced recipe holds.
// A named, non-generic callee has a summary. Any other callee (a parameter,
// joined or unresolved evidence, a generic declaration) is an opaque producer.
func (c *checker) producedRecipeCaptures(evidence callableEvidence, arguments []checkedExpression, effect bool) []OwnershipFact {
	if evidence.unresolved || evidence.count == 0 || evidence.parameter != nil {
		return opaqueProducedCaptures(arguments, effect)
	}
	var captures []OwnershipFact
	for _, f := range evidence.callees[:evidence.count] {
		if f.returnsNever {
			continue
		}
		if len(f.TypeParameters) > 0 || len(f.RowParameters) > 0 {
			captures = mergeFacts(captures, opaqueProducedCaptures(arguments, f.Effect))
			continue
		}
		captures = mergeFacts(captures, c.instantiateCallbackFacts(f.Captures, f, arguments, 0))
	}
	return captures
}

// opaqueProducedCaptures conservatively summarizes a recipe returned by a
// producer whose body is not summarized. It may hold anything it was given.
// An effect producer may also hold what it acquired while running; that
// belongs to whichever owner runs the invocation, so it is owned by the
// executing owner like any deferred acquisition. Owned-by-runner bounds every
// other possibility: anything else it can reference is visible at the call
// and therefore owned by an enclosing, longer-lived owner.
func opaqueProducedCaptures(arguments []checkedExpression, effect bool) []OwnershipFact {
	var facts []OwnershipFact
	for _, argument := range arguments {
		facts = append(facts, collapseRecipeFacts(heldFacts(argument))...)
	}
	if effect {
		facts = append(facts, OwnershipFact{Status: "owned", Region: "deferred", Origin: opaqueProducerOrigin, ownerKind: ownershipOwnerDeferred})
	}
	return normalizeFacts(facts)
}

const opaqueProducerOrigin = "opaque-producer"

// operationResult is the evidence of a service operation's result. The
// operation runs in whichever provider is in scope, so it is an opaque
// producer: every managed handle its success may contain is possibly owned,
// and a possibly owned result is owned by the executing owner until a proof
// says otherwise. A returned recipe's handles are its held captures and its
// own success stays deferred to the run of that recipe. No provider
// provision discharges this evidence yet.
func (c *checker) operationResult(result TypeID, arguments []checkedExpression, effect bool) (ownership, captures []OwnershipFact) {
	layout := result
	if node := c.node(result); node != nil && node.Kind == "recipe" {
		layout = node.Result
		captures = opaqueProducedCaptures(arguments, effect)
	}
	ownership = c.unknownOwnershipID(layout)
	for i := range ownership {
		ownership[i].Region = "deferred"
		ownership[i].ownerKind = ownershipOwnerDeferred
		if !ownership[i].potentialOwner {
			ownership[i].Status = "owned"
			ownership[i].Origin = operationResultOrigin
		}
	}
	return normalizeFacts(ownership), captures
}

const operationResultOrigin = "operation-result"

func (c *checker) instantiateCallbackFacts(facts []OwnershipFact, f *Function, arguments []checkedExpression, depth int) []OwnershipFact {
	var out []OwnershipFact
	for _, fact := range facts {
		relation := fact.callbackRelation
		if relation != nil && depth >= 32 {
			fact.callbackRelation = nil
			fact.potentialOwner = true
			fact.Origin = "callback-result-budget"
		}
		if relation == nil || depth >= 32 {
			out = append(out, instantiateCheckedFacts([]OwnershipFact{fact}, f.Params, arguments)...)
			continue
		}
		bound := make([]checkedExpression, len(relation.arguments))
		for i, argument := range relation.arguments {
			bound[i] = argument.clone()
			bound[i].callableEvidence = substituteCallableEvidence(argument.callableEvidence, f, arguments)
			bound[i].setOwnership(c.instantiateCallbackFacts(argument.ownershipFacts(), f, arguments, depth+1))
		}
		callee := substituteCallableEvidence(relation.callee, f, arguments)
		resolved := c.callbackResultOwnership(callee, bound, relation.result, depth+1)
		resolved = materializeExecutionFacts(resolved, fact.Region, fact.ownerKind)
		matched := false
		for _, value := range resolved {
			if !ownershipPathMatches(value.Path, relation.path) {
				continue
			}
			value.Path = fact.Path
			out = append(out, value)
			matched = true
		}
		if !matched {
			fact.callbackRelation = nil
			out = append(out, fact)
		}
	}
	return normalizeFacts(out)
}

// Module helpers retain obligations for their caller. Closing nested scopes
// and unresolved record/foreign callbacks cannot discharge them.
func (c *checker) unsafePotentialOwner(facts []OwnershipFact) bool {
	for _, fact := range facts {
		deferred := fact.ownerKind == ownershipOwnerCallbackResult || fact.ownerKind == ownershipOwnerInvocationResult || (fact.ownerKind == ownershipOwnerLexical && fact.Region == "invocation")
		if fact.potentialOwner && (c.region != "invocation" || fact.callbackRelation == nil || !deferred) {
			return true
		}
	}
	return false
}
