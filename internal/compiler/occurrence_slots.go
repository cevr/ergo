package compiler

// An expression occurrence is a tree of evidence slots. Every field of
// checkedExpression, and of the evidence types reachable from it, belongs to
// exactly one class:
//
//   - evidence: ownership facts and the occurrences that carry them. Every
//     rewrite of an occurrence (summary abstraction, execution binding,
//     instantiation) visits these slots through mapOccurrenceFacts, and every
//     branch join combines them through joinOccurrence.
//   - rows: evaluation rows, combined by row union.
//   - metadata: projection and identity data. A join keeps equal values and
//     drops unequal ones; rewrites leave it unchanged.
//
// TestEvidenceSchemaIsClassified walks every type reachable from
// checkedExpression and requires each field to appear here, so a new slot
// cannot be forgotten by a join or a rewrite as `child` and `fields` were.
type occurrenceSlotClass uint8

const (
	occurrenceEvidence occurrenceSlotClass = iota + 1
	occurrenceRows
	occurrenceMetadata
)

// occurrenceSlots classifies the fields of the evidence types. A metadata
// field's type is not descended into by the schema test.
var occurrenceSlots = map[string]occurrenceSlotClass{
	"checkedExpression.fields":           occurrenceEvidence,
	"checkedExpression.value":            occurrenceEvidence,
	"checkedExpression.child":            occurrenceEvidence,
	"checkedExpression.callableEvidence": occurrenceEvidence,
	"checkedExpression.evaluation":       occurrenceRows,
	"checkedExpression.executed":         occurrenceRows,
	"checkedExpression.callableDecl":     occurrenceMetadata,
	"checkedExpression.application":      occurrenceMetadata,
	"checkedExpression.identity":         occurrenceMetadata,
	"checkedExpression.lexicalBinding":   occurrenceMetadata,

	"CheckedValue.arena":     occurrenceMetadata,
	"CheckedValue.contract":  occurrenceMetadata,
	"CheckedValue.ownership": occurrenceEvidence,
	"CheckedValue.captures":  occurrenceEvidence,

	"ExpressionEvaluation.failureRow": occurrenceRows,
	"ExpressionEvaluation.serviceRow": occurrenceRows,

	"OwnershipFact.Path":                occurrenceEvidence,
	"OwnershipFact.Status":              occurrenceEvidence,
	"OwnershipFact.Region":              occurrenceEvidence,
	"OwnershipFact.Origin":              occurrenceMetadata,
	"OwnershipFact.source":              occurrenceEvidence,
	"OwnershipFact.sourceSet":           occurrenceEvidence,
	"OwnershipFact.ownerKind":           occurrenceEvidence,
	"OwnershipFact.potentialOwner":      occurrenceEvidence,
	"OwnershipFact.remainder":           occurrenceEvidence,
	"OwnershipFact.remainderExclusions": occurrenceEvidence,
	"OwnershipFact.callbackRelation":    occurrenceEvidence,
	"OwnershipFact.exec":                occurrenceEvidence,
	"OwnershipFact.layer":               occurrenceEvidence,
	"OwnershipFact.relationEnv":         occurrenceEvidence,

	// A callback-result relation is resolved by instantiateCallbackFacts;
	// its argument occurrences are evidence of the deferred invocation.
	"callbackResultRelation.key":       occurrenceMetadata,
	"callbackResultRelation.callee":    occurrenceEvidence,
	"callbackResultRelation.arguments": occurrenceEvidence,
	"callbackResultRelation.result":    occurrenceMetadata,
	"callbackResultRelation.path":      occurrenceEvidence,
	"callbackResultRelation.held":      occurrenceEvidence,
	"callbackResultRelation.effect":    occurrenceEvidence,

	"callableEvidence.callees":       occurrenceMetadata,
	"callableEvidence.count":         occurrenceEvidence,
	"callableEvidence.unresolved":    occurrenceEvidence,
	"callableEvidence.parameter":     occurrenceMetadata,
	"callableEvidence.parameterName": occurrenceEvidence,
	"callableEvidence.parameterPath": occurrenceEvidence,
}

// occurrenceFactSlot names the fact-carrying slots of one occurrence.
type occurrenceFactSlot uint8

const (
	// ownershipSlot is what the occurrence's value (or, for a recipe, its
	// execution) produces.
	ownershipSlot occurrenceFactSlot = iota
	// capturesSlot is what the occurrence already holds.
	capturesSlot
	// childSlot is the result evidence of a Fiber's child.
	childSlot
)

// mapOccurrenceFacts rewrites every fact slot of an occurrence and of its
// field occurrences with one function. Field tables are shared and
// immutable, so the rewrite copies the tables it changes.
func mapOccurrenceFacts(e checkedExpression, rewrite func(occurrence checkedExpression, slot occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact) checkedExpression {
	out := e
	out.value = e.value.withOccurrenceFacts(rewrite(e, ownershipSlot, e.ownershipFacts()), rewrite(e, capturesSlot, e.captureFacts()))
	if len(e.child) > 0 {
		out.child = rewrite(e, childSlot, cloneFacts(e.child))
	}
	if e.fields != nil {
		out.fields = make(map[string]checkedExpression, len(e.fields))
		for name, field := range e.fields {
			out.fields[name] = mapOccurrenceFacts(field, rewrite)
		}
	}
	return out
}

// mapFieldFacts rewrites only the field occurrences of e.
func mapFieldFacts(fields map[string]checkedExpression, rewrite func(occurrence checkedExpression, slot occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact) map[string]checkedExpression {
	if fields == nil {
		return nil
	}
	out := make(map[string]checkedExpression, len(fields))
	for name, field := range fields {
		out[name] = mapOccurrenceFacts(field, rewrite)
	}
	return out
}

// joinOccurrence joins the evidence and metadata slots of two alternatives
// with the same value contract. Contract rows are joined by
// joinContractRows; evaluation rows belong to the enclosing expression.
func (c *checker) joinOccurrence(a, b checkedExpression, span Span) checkedExpression {
	t := c.joinOccurrenceSlots(a, b)
	t.fields = c.joinExpressionFields(a, b, span, 0, new(int))
	return t
}

// joinOccurrenceSlots joins every slot of one occurrence except its field
// table, whose join is bounded by the caller's field budget.
func (c *checker) joinOccurrenceSlots(a, b checkedExpression) checkedExpression {
	t := a.clone()
	t.setOwnership(mergeFacts(a.ownershipFacts(), b.ownershipFacts()))
	t.setCaptures(mergeFacts(a.captureFacts(), b.captureFacts()))
	t.child = mergeFacts(a.child, b.child)
	t.callableEvidence = joinCallableEvidence(a.callableEvidence, b.callableEvidence)
	if a.callableDecl != b.callableDecl {
		t.callableDecl = nil
	}
	if a.lexicalBinding != b.lexicalBinding {
		t.lexicalBinding = ""
	}
	return t
}
