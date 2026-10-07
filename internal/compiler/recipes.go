package compiler

import "strings"

// Typed recipe values carry two separate kinds of ownership evidence:
//
//   - result facts (the occurrence's ownership) describe what executing the
//     recipe returns. They stay deferred until that recipe itself runs; an
//     outer run, container or summary never materializes them.
//   - held facts (the occurrence's captures) describe managed handles the
//     recipe already references. A container holding a recipe holds those
//     handles, so they become the container's ownership at the field path.
//
// A recipe is an opaque holder: paths inside it are not addressable, so held
// facts are collapsed onto the recipe's own path.

// requireOpenHeldCaptures refuses executing (run, fork) a recipe whose held
// handles are not provably open where it executes. Execution uses those
// handles exactly as passing them would, so the predicate is the argument
// predicate: no closed owner and no unsafe potential owner. Result-held
// captures of an unexecuted timeout or Fiber stay pending until this point.
func (c *checker) requireOpenHeldCaptures(recipe checkedExpression, span Span) {
	if held := recipe.captureFacts(); hasOwnedClosed(held) || c.unsafePotentialOwner(held) {
		c.reportOwnership("recipe holds a value owned by a closed scope and cannot be executed", span, ownershipRoots(held, ""))
	}
}

// refuseClosedArgument refuses passing a value whose held handles are not
// provably open. The argument keeps its evidence: a recipe or value built
// from it still carries the closed owner, and reportOwnership reports that
// owner once.
func (c *checker) refuseClosedArgument(argument checkedExpression, span Span) checkedExpression {
	if passed := heldFacts(argument); c.unsafePotentialOwner(passed) || hasOwnedClosed(passed) {
		c.reportOwnership("value owned by a closing scope cannot be used", span, ownershipRoots(passed, ""))
	}
	return argument
}

// ownershipRoot is the closing owner behind an unsafe fact. kind is closed (a
// closed child or timeout owner), closing (the owner an escape check closes)
// or potential (incomplete evidence materialized in region).
type ownershipRoot struct{ kind, region string }

// reportedOwnershipRoot scopes a root. A region with a source offset
// ("scope:8930") names one owner of its module; any other region
// ("invocation", "*") is local to the function being checked.
type reportedOwnershipRoot struct {
	module   string
	function *Function
	root     ownershipRoot
}

// ownershipRoots names the roots of facts. closing is the region an escape
// check closes; a use check passes "" and is violated only by closed and
// potential owners.
func ownershipRoots(facts []OwnershipFact, closing string) []ownershipRoot {
	var roots []ownershipRoot
	for _, fact := range facts {
		switch {
		case fact.potentialOwner:
			roots = append(roots, ownershipRoot{"potential", fact.Region})
		case fact.Status == "owned" && closedOwnerKind(fact.ownerKind):
			roots = append(roots, ownershipRoot{"closed", fact.Region})
		case closing != "" && (fact.Status == "unknown" || fact.Status == "owned" && (fact.Region == "*" || fact.ownerKind == ownershipOwnerUnknown || fact.Region == closing)):
			roots = append(roots, ownershipRoot{"closing", closing})
		}
	}
	return roots
}

// reportOwnership emits one EF123 per root (design §7.1): a check whose roots
// were all reported already is silent. Evidence is never dropped after a
// report, so an independent fault still reports at its own check.
func (c *checker) reportOwnership(message string, span Span, roots []ownershipRoot) {
	c.reportOwnershipWith(message, span, roots, c.diagnostic)
}

func (c *checker) reportOwnershipWith(message string, span Span, roots []ownershipRoot, emit func(code, message string, span Span)) {
	keys := make([]reportedOwnershipRoot, 0, len(roots))
	for _, root := range roots {
		keys = append(keys, c.scopedOwnershipRoot(root))
	}
	fresh := len(keys) == 0
	for _, key := range keys {
		fresh = fresh || !c.ownershipRootReported(key)
	}
	if fresh {
		emit("EF123", message, span)
	}
	if c.suppressDiagnostics {
		return
	}
	if c.reportedOwnership == nil {
		c.reportedOwnership = map[reportedOwnershipRoot]bool{}
	}
	for _, key := range keys {
		c.reportedOwnership[key] = true
	}
}

func (c *checker) scopedOwnershipRoot(root ownershipRoot) reportedOwnershipRoot {
	if sourceOffsetRegion(root.region) {
		return reportedOwnershipRoot{module: c.functionModule, root: root}
	}
	return reportedOwnershipRoot{module: c.functionModule, function: c.reportingFunction, root: root}
}

// sourceOffsetRegion reports whether region names one source construct
// ("scope:8930", "child:12", "provision:7").
func sourceOffsetRegion(region string) bool {
	_, offset, found := strings.Cut(region, ":")
	if !found || offset == "" {
		return false
	}
	for _, digit := range offset {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// ownershipRootReported treats a joined region "*" (an unknown choice among
// alternatives) as the same root as any reported owner of its kind in the
// same function or module: the join cannot name which alternative closed, so
// it adds no new owner.
func (c *checker) ownershipRootReported(key reportedOwnershipRoot) bool {
	if c.reportedOwnership[key] {
		return true
	}
	if key.root.region != "*" {
		joined := reportedOwnershipRoot{module: c.functionModule, function: c.reportingFunction, root: ownershipRoot{key.root.kind, "*"}}
		return c.reportedOwnership[joined]
	}
	for reported := range c.reportedOwnership {
		if reported.root.kind == key.root.kind && reported.module == key.module && (reported.function == nil || reported.function == key.function) {
			return true
		}
	}
	return false
}

// heldFacts is the evidence a value contributes to a container or a
// parameter-relative summary that stores it.
func heldFacts(value checkedExpression) []OwnershipFact {
	if node := value.node(); node == nil || node.Kind != "recipe" {
		return value.ownershipFacts()
	}
	return collapseRecipeFacts(value.captureFacts())
}

func collapseRecipeFacts(facts []OwnershipFact) []OwnershipFact {
	if len(facts) == 0 {
		return nil
	}
	out := make([]OwnershipFact, 0, len(facts))
	for _, fact := range facts {
		if isWildcardPath(fact.Path) && fact.remainder {
			// Uncertainty about some captured descendant is uncertainty about
			// the recipe as a whole.
			fact.potentialOwner = true
		}
		fact.Path = ""
		fact.remainder = false
		fact.remainderExclusions = ""
		out = append(out, fact)
	}
	return normalizeFacts(out)
}

// unresolvedRecipeResult is the result evidence of a recipe read from a data
// position or parameter without a retained occurrence. A handle-free success
// needs no evidence; a success that may contain a managed handle is potential
// ownership which no later check may treat as safe.
func (c *checker) unresolvedRecipeResult(id TypeID) []OwnershipFact {
	node := c.node(id)
	if node == nil || node.Kind != "recipe" {
		return nil
	}
	facts := c.unknownOwnershipID(node.Result)
	for i := range facts {
		facts[i].Status = "unknown"
		facts[i].Origin = recipeResultOrigin
		facts[i].potentialOwner = true
	}
	return normalizeFacts(facts)
}

const recipeResultOrigin = "recipe-result"

func hasUnresolvedRecipeResult(facts []OwnershipFact) bool {
	for _, fact := range facts {
		if fact.Origin == recipeResultOrigin && fact.potentialOwner {
			return true
		}
	}
	return false
}

// recipeOccurrence rebuilds a recipe read out of a container. The container's
// facts at the field path are the recipe's held handles. A retained
// constructor occurrence keeps its own deferred result facts; otherwise the
// result is unresolved.
func (c *checker) recipeOccurrence(value checkedExpression, retained bool, typeID TypeID, held []OwnershipFact) checkedExpression {
	result := c.unresolvedRecipeResult(typeID)
	if retained {
		result = value.ownershipFacts()
	}
	value.value = c.values.occurrence(typeID, result, collapseRecipeFacts(held))
	return value
}
