package compiler

import (
	"maps"
	"slices"
)

// Failure payload evidence (design §4.1, §5.2). A recipe occurrence carries
// one payload occurrence per failure label of each of its layers: the owners
// of the handles the payload of that failure holds. A payload of layer d is
// produced while layer d executes, so it is numbered under the binders of
// layers 0 ... d: Exec(d) is an acquisition by the failing execution itself.
//
// An entry is evidence, possibly empty. A handle-carrying label of a layer's
// failure row without an entry has unknown payload owners: missing evidence
// fails closed (completeFailures), and only a handle-free payload needs no
// entry. A Fiber occurrence is numbered like its joined recipe: its child's
// failures are layer 0, closed terms owned by the closed child owner.

// failureKey names the payload of failure label raised by layer layer.
type failureKey struct {
	layer int
	label string
}

// failureEvidence maps each failure of an occurrence's layers to its payload
// facts. Maps are shared between occurrences and never mutated in place.
type failureEvidence map[failureKey][]OwnershipFact

// unknownPayloadOrigin labels the ⊤ owner of a payload without evidence.
const unknownPayloadOrigin = "failure-payload"

func cloneFailures(f failureEvidence) failureEvidence {
	if len(f) == 0 {
		return nil
	}
	out := make(failureEvidence, len(f))
	for key, facts := range f {
		out[key] = cloneFacts(facts)
	}
	return out
}

func clonePayloads(p map[string][]OwnershipFact) map[string][]OwnershipFact {
	if len(p) == 0 {
		return nil
	}
	out := make(map[string][]OwnershipFact, len(p))
	for label, facts := range p {
		out[label] = cloneFacts(facts)
	}
	return out
}

// mergeFailures joins two alternatives' payload evidence per failure. Both
// sides must already be complete for their own rows.
func mergeFailures(a, b failureEvidence) failureEvidence {
	if len(a) == 0 {
		return cloneFailures(b)
	}
	if len(b) == 0 {
		return cloneFailures(a)
	}
	out := cloneFailures(a)
	for key, facts := range b {
		if present, ok := out[key]; ok {
			out[key] = mergeFacts(present, facts)
			continue
		}
		out[key] = cloneFacts(facts)
	}
	return out
}

func mergePayloads(a, b map[string][]OwnershipFact) map[string][]OwnershipFact {
	if len(a) == 0 {
		return clonePayloads(b)
	}
	if len(b) == 0 {
		return clonePayloads(a)
	}
	out := clonePayloads(a)
	for label, facts := range b {
		if present, ok := out[label]; ok {
			out[label] = mergeFacts(present, facts)
			continue
		}
		out[label] = cloneFacts(facts)
	}
	return out
}

// shiftFailures moves every payload by delta layers and drops the payloads
// of layers which fall below zero (an executed layer).
func shiftFailures(f failureEvidence, delta int) failureEvidence {
	if len(f) == 0 {
		return nil
	}
	out := failureEvidence{}
	for key, facts := range f {
		key.layer += delta
		if key.layer < 0 {
			continue
		}
		out[key] = cloneFacts(facts)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// layerPayloads is the payload evidence of the failures of layer layer.
func layerPayloads(f failureEvidence, layer int) map[string][]OwnershipFact {
	var out map[string][]OwnershipFact
	for key, facts := range f {
		if key.layer != layer {
			continue
		}
		if out == nil {
			out = map[string][]OwnershipFact{}
		}
		out[key.label] = cloneFacts(facts)
	}
	return out
}

// withLayerPayloads replaces the payloads of layer layer.
func withLayerPayloads(f failureEvidence, layer int, payloads map[string][]OwnershipFact) failureEvidence {
	out := failureEvidence{}
	for key, facts := range f {
		if key.layer != layer {
			out[key] = cloneFacts(facts)
		}
	}
	for label, facts := range payloads {
		out[failureKey{layer, label}] = cloneFacts(facts)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mapFailureFacts rewrites the facts of every payload, keeping each entry.
func mapFailureFacts(f failureEvidence, rewrite func([]OwnershipFact) []OwnershipFact) failureEvidence {
	if len(f) == 0 {
		return nil
	}
	out := make(failureEvidence, len(f))
	for key, facts := range f {
		out[key] = rewrite(cloneFacts(facts))
	}
	return out
}

func mapPayloadFacts(p map[string][]OwnershipFact, rewrite func([]OwnershipFact) []OwnershipFact) map[string][]OwnershipFact {
	if len(p) == 0 {
		return nil
	}
	out := make(map[string][]OwnershipFact, len(p))
	for label, facts := range p {
		out[label] = rewrite(cloneFacts(facts))
	}
	return out
}

func sortedFailureKeys(f failureEvidence) []failureKey {
	keys := slices.Collect(maps.Keys(f))
	slices.SortFunc(keys, func(a, b failureKey) int {
		if a.layer != b.layer {
			return a.layer - b.layer
		}
		if a.label < b.label {
			return -1
		}
		if a.label > b.label {
			return 1
		}
		return 0
	})
	return keys
}

// failurePayloadType is the payload contract of a declared failure label.
// Builtin failures and row variables carry no handle (builtins.go).
func (c *checker) failurePayloadType(label string) (TypeID, bool) {
	if c.errors[label] == nil || slices.Contains(builtinErrors(), label) {
		return invalidTypeID, false
	}
	id := c.canonicalRef(typeRef(label))
	return id, id != invalidTypeID
}

// unknownPayload is ⊤ payload evidence for label: every handle path of its
// payload has an unknown owner. It is nil for a handle-free payload, which
// needs no evidence.
func (c *checker) unknownPayload(label string) []OwnershipFact {
	id, ok := c.failurePayloadType(label)
	if !ok {
		return nil
	}
	var out []OwnershipFact
	for _, path := range c.ownershipPathsID(id, "") {
		out = append(out, OwnershipFact{Path: path, Status: "unknown", Origin: unknownPayloadOrigin, potentialOwner: true})
	}
	return normalizeFacts(out)
}

// failureLayerRows is the failure row of each failure-carrying layer of a
// value contract: the layers of a recipe chain, or a Fiber's child followed
// by its result's layers.
func (c *checker) failureLayerRows(id TypeID) [][]string {
	var rows [][]string
	for range 256 {
		node := c.node(id)
		if node == nil {
			return rows
		}
		switch node.Kind {
		case "recipe":
			rows = append(rows, c.rowLabels(node.FailureRow))
			id = node.Result
		case "fiber":
			// A Fiber's evidence is numbered like its joined recipe.
			if len(node.Args) != 1 {
				return append(rows, c.rowLabels(node.FailureRow))
			}
			rows = append(rows, c.rowLabels(node.FailureRow))
			id = node.Args[0]
		case "providerRecipe":
			return append(rows, c.rowLabels(node.FailureRow))
		default:
			return rows
		}
	}
	return rows
}

// callFailureRows is the failure row of each layer produced by invoking a
// callable: an effect callee's own row first, then its result's layers.
func (c *checker) callFailureRows(result TypeID, effect bool, callRow RowID) [][]string {
	rows := c.failureLayerRows(result)
	if effect {
		rows = append([][]string{c.rowLabels(callRow)}, rows...)
	}
	return rows
}

// completePayloads keeps the evidence of the labels a row raises and makes
// every handle-carrying label without evidence unknown.
func (c *checker) completePayloads(labels []string, payloads map[string][]OwnershipFact) map[string][]OwnershipFact {
	var out map[string][]OwnershipFact
	for _, label := range labels {
		facts, ok := payloads[label]
		if !ok {
			facts = c.unknownPayload(label)
			if facts == nil {
				continue
			}
		}
		if out == nil {
			out = map[string][]OwnershipFact{}
		}
		out[label] = cloneFacts(facts)
	}
	return out
}

// completeFailures makes an occurrence's payload evidence complete for its
// own contract: entries for labels its rows no longer raise are dropped, and
// a handle-carrying label without evidence is unknown (fail closed, §4.1).
// It is idempotent.
func (c *checker) completeFailures(e checkedExpression) checkedExpression {
	if len(e.failures) == 0 && !c.raisesFailures(e.valueID()) {
		return e
	}
	e.failures = c.completeFailureRows(e.failures, c.failureLayerRows(e.valueID()))
	return e
}

// raisesFailures reports whether some layer of a contract has a failure row.
func (c *checker) raisesFailures(id TypeID) bool {
	return slices.ContainsFunc(c.failureLayerRows(id), func(labels []string) bool { return len(labels) > 0 })
}

// completeFailureRows is completeFailures for evidence of layers with the
// given failure rows.
func (c *checker) completeFailureRows(failures failureEvidence, rows [][]string) failureEvidence {
	var out failureEvidence
	for layer, labels := range rows {
		for label, facts := range c.completePayloads(labels, layerPayloads(failures, layer)) {
			if out == nil {
				out = failureEvidence{}
			}
			out[failureKey{layer, label}] = facts
		}
	}
	return out
}

// completeEvaluation is completeFailures for the failures an evaluation
// incurs.
func (c *checker) completeEvaluation(e ExpressionEvaluation) ExpressionEvaluation {
	e.payloads = c.completePayloads(c.rowLabels(e.failureRow), e.payloads)
	return e
}

// payloadOccurrence is the argument a recovery handler receives for label:
// the payload contract with the failing layer's evidence.
func (c *checker) payloadOccurrence(payload TypeID, facts []OwnershipFact) checkedExpression {
	return c.checkedDataID(payload, normalizeFacts(cloneFacts(facts)), nil)
}

// closeRegionFacts is the closing edge of a lexical region on payload
// evidence (design §5.4): a payload the region owns outlives it only as a
// handle whose owner has closed.
func (c *checker) closeRegionFacts(facts []OwnershipFact, region string, kind ownershipOwnerKind) []OwnershipFact {
	r := ownerRewrite{level: execOwner, region: region, regionOwner: closedOwner(kind, region)}
	return c.rewriteFacts(facts, r)
}

// withoutRegionUses discharges the obligations a closing region satisfied:
// each was checked open where its layer executed inside the region.
func withoutRegionUses(uses []OwnershipFact, region string) []OwnershipFact {
	var out []OwnershipFact
	for _, fact := range uses {
		if fact.ownerKind == ownershipOwnerLexical && fact.Region == region {
			continue
		}
		out = append(out, fact)
	}
	return normalizeFacts(out)
}

// bottomFailures is ⊥ payload evidence for a function's call layers: every
// failure it may raise, with no handle owner proven yet.
func (c *checker) bottomFailures(f *Function) failureEvidence {
	var out failureEvidence
	for layer, labels := range c.callFailureRows(f.returnID, f.Effect, f.failureID) {
		for _, label := range labels {
			if out == nil {
				out = failureEvidence{}
			}
			out[failureKey{layer, label}] = nil
		}
	}
	return out
}

// equalFailures compares two payload evidence maps entry by entry.
func equalFailures(a, b failureEvidence) bool {
	if len(a) != len(b) {
		return false
	}
	for key, facts := range a {
		other, ok := b[key]
		if !ok || !slices.Equal(facts, other) {
			return false
		}
	}
	return true
}

// closeRegionFailures applies the closing edge of a region to every failure
// payload of an occurrence, including those of the recipes it stores.
func (c *checker) closeRegionFailures(e checkedExpression, region string, kind ownershipOwnerKind) checkedExpression {
	return mapOccurrenceFacts(e, func(_ checkedExpression, slot occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact {
		if slot != failuresSlot {
			return facts
		}
		return c.closeRegionFacts(facts, region, kind)
	})
}

// storedRecipeEvidence is what the recipes a value stores in its fields hold
// and will produce. A closing edge refuses a value whose stored recipe would
// produce a handle the closing owner owns (design §5.4 escapes): the value
// itself carries only the handles those recipes hold.
func storedRecipeEvidence(e checkedExpression) []OwnershipFact {
	var out []OwnershipFact
	for _, name := range slices.Sorted(maps.Keys(e.fields)) {
		field := e.fields[name]
		if field.isEffect() {
			out = append(out, field.ownershipFacts()...)
			out = append(out, field.captureFacts()...)
		}
		out = append(out, storedRecipeEvidence(field)...)
	}
	return out
}

// declaredFailures widens a summary's payload evidence to its declared
// rows: a label the declaration admits but the checked body cannot raise at
// that layer has proven-empty evidence, not unknown evidence.
func (c *checker) declaredFailures(failures failureEvidence, actual, declared [][]string) failureEvidence {
	out := cloneFailures(failures)
	for layer, labels := range declared {
		for _, label := range labels {
			if layer < len(actual) && slices.Contains(actual[layer], label) {
				continue
			}
			if _, ok := out[failureKey{layer, label}]; ok {
				continue
			}
			if out == nil {
				out = failureEvidence{}
			}
			out[failureKey{layer, label}] = nil
		}
	}
	return out
}
