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
