package compiler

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

// Executing a recipe moves its result evidence to the owner which executes
// it. A success that is data is described by the occurrence's ownership,
// plus any captures that survive execution (a produced provider). A factory's
// success is another recipe: its ownership already describes the next layer
// and stays deferred, so only the captures (the handles the produced recipe
// will hold) belong to this execution. run, fork and timeout share this split.
func (c *checker) bindRecipeResult(recipe checkedExpression, bind func([]OwnershipFact) []OwnershipFact) (ownership, captures []OwnershipFact) {
	ownership = recipe.ownershipFacts()
	if !c.recipeType(recipe.resultID()) {
		ownership = bind(ownership)
	}
	return ownership, bind(recipe.captureFacts())
}

// requireOpenHeldCaptures refuses executing (run, fork) a recipe whose held
// handles are not provably open where it executes. Execution uses those
// handles exactly as passing them would, so the predicate is the argument
// predicate: no closed owner and no unsafe potential owner. Result-held
// captures of an unexecuted timeout or Fiber stay pending until this point.
func (c *checker) requireOpenHeldCaptures(recipe checkedExpression, span Span) {
	if held := recipe.captureFacts(); hasOwnedClosed(held) || c.unsafePotentialOwner(held) {
		c.diagnostic("EF123", "recipe holds a value owned by a closed scope and cannot be executed", span)
	}
}

// refuseClosedArgument refuses passing a value whose held handles are not
// provably open. A refused argument's facts are dropped once reported, so the
// recipe or value built from it does not report the same handle again.
func (c *checker) refuseClosedArgument(argument checkedExpression, span Span) checkedExpression {
	if passed := heldFacts(argument); c.unsafePotentialOwner(passed) || hasOwnedClosed(passed) {
		c.diagnostic("EF123", "value owned by a closing scope cannot be used", span)
		argument.setOwnership(nil)
		argument.setCaptures(nil)
	}
	return argument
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
