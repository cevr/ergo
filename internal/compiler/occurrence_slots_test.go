package compiler

import (
	"reflect"
	"slices"
	"testing"
)

// TestEvidenceSchemaIsClassified walks every type reachable from
// checkedExpression through evidence and row slots. Each struct field must be
// classified in occurrenceSlots, and each classified name must still exist,
// so a new slot cannot be forgotten by joinOccurrence or mapOccurrenceFacts.
func TestEvidenceSchemaIsClassified(t *testing.T) {
	seen := map[reflect.Type]bool{}
	classified := map[string]bool{}
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Array:
			walk(typ.Elem())
			return
		case reflect.Map:
			walk(typ.Key())
			walk(typ.Elem())
			return
		case reflect.Struct:
		default:
			return
		}
		if seen[typ] {
			return
		}
		seen[typ] = true
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			name := typ.Name() + "." + field.Name
			class, ok := occurrenceSlots[name]
			if !ok {
				t.Errorf("%s is reachable from checkedExpression but has no slot class", name)
				continue
			}
			classified[name] = true
			if class != occurrenceMetadata {
				walk(field.Type)
			}
		}
	}
	walk(reflect.TypeOf(checkedExpression{}))
	for name := range occurrenceSlots {
		if !classified[name] {
			t.Errorf("slot %s is classified but not reachable", name)
		}
	}
}

func lawFact(path, region string, kind ownershipOwnerKind) OwnershipFact {
	return OwnershipFact{Path: path, Status: "owned", Region: region, Origin: "law", ownerKind: kind}
}

func lawOccurrence(ownership, captures, child []OwnershipFact, fields map[string]checkedExpression) checkedExpression {
	return checkedExpression{value: CheckedValue{ownership: ownership, captures: captures}, child: child, fields: fields}
}

// lawTree is a two-level occurrence with every fact slot populated.
func lawTree() checkedExpression {
	leaf := lawOccurrence([]OwnershipFact{lawFact("", "scope:1", ownershipOwnerLexical)}, []OwnershipFact{lawFact("", "scope:2", ownershipOwnerLexical)}, []OwnershipFact{lawFact("", "child:3", ownershipOwnerChild)}, nil)
	middle := lawOccurrence([]OwnershipFact{lawFact("inner", "scope:4", ownershipOwnerLexical)}, nil, nil, map[string]checkedExpression{"inner": leaf})
	return lawOccurrence([]OwnershipFact{lawFact("outer.inner", "scope:5", ownershipOwnerLexical)}, []OwnershipFact{lawFact("", "scope:6", ownershipOwnerLexical)}, []OwnershipFact{lawFact("", "child:7", ownershipOwnerChild)}, map[string]checkedExpression{"outer": middle})
}

func lawCollect(e checkedExpression) []OwnershipFact {
	facts := slices.Concat(e.ownershipFacts(), e.captureFacts(), e.child)
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range e.fields {
			if !yield(name) {
				return
			}
		}
	}) {
		facts = append(facts, lawCollect(e.fields[name])...)
	}
	return facts
}

func TestOccurrenceWalkerIsIdentityUnderIdentity(t *testing.T) {
	tree := lawTree()
	mapped := mapOccurrenceFacts(tree, func(_ checkedExpression, _ occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact { return facts })
	if !reflect.DeepEqual(lawCollect(mapped), lawCollect(tree)) {
		t.Fatalf("identity rewrite changed evidence:\n%v\n%v", lawCollect(mapped), lawCollect(tree))
	}
}

func TestOccurrenceWalkerVisitsEverySlotAtEveryDepth(t *testing.T) {
	tree := lawTree()
	visits := map[occurrenceFactSlot]int{}
	mapped := mapOccurrenceFacts(tree, func(_ checkedExpression, slot occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact {
		visits[slot]++
		out := cloneFacts(facts)
		for i := range out {
			out[i].Origin = "rewritten"
		}
		return out
	})
	for _, fact := range lawCollect(mapped) {
		if fact.Origin != "rewritten" {
			t.Fatalf("slot fact escaped the walker: %+v", fact)
		}
	}
	// Three occurrences; child is visited only where present (root, leaf).
	if visits[ownershipSlot] != 3 || visits[capturesSlot] != 3 || visits[childSlot] != 2 {
		t.Fatalf("walker visits %v", visits)
	}
	if lawCollect(tree)[0].Origin != "law" {
		t.Fatal("walker mutated its input")
	}
}

func TestJoinOccurrenceKeepsEverySlotOfBothAlternatives(t *testing.T) {
	c := newChecker(&Program{}, &Result{})
	left := lawTree()
	right := mapOccurrenceFacts(lawTree(), func(_ checkedExpression, _ occurrenceFactSlot, facts []OwnershipFact) []OwnershipFact {
		out := cloneFacts(facts)
		for i := range out {
			out[i].Region += "-right"
		}
		return out
	})
	joined := c.joinOccurrence(left, right, Span{})
	if len(c.result.Diagnostics) != 0 {
		t.Fatal(c.result.Diagnostics)
	}
	// Owner sets are exact (design §3.2): same-path alternatives with
	// distinct owners join to the union, so every owner of both sides stays
	// in its slot.
	all := lawCollect(joined)
	for _, fact := range lawCollect(left) {
		for _, region := range []string{fact.Region, fact.Region + "-right"} {
			if !slices.ContainsFunc(all, func(got OwnershipFact) bool {
				return got.Path == fact.Path && got.ownerKind == fact.ownerKind && got.Region == region
			}) {
				t.Errorf("join of %+v lost the owner %s", fact, region)
			}
		}
	}
	if len(all) != 2*len(lawCollect(left)) {
		t.Errorf("join is not the union of both alternatives: %v", all)
	}
	// Join is idempotent on evidence and symmetric on fact sets.
	if self := c.joinOccurrence(left, left, Span{}); !reflect.DeepEqual(lawCollect(self), lawCollect(left)) {
		t.Fatalf("join is not idempotent:\n%v\n%v", lawCollect(self), lawCollect(left))
	}
	swapped := c.joinOccurrence(right, left, Span{})
	if !reflect.DeepEqual(lawCollect(swapped), lawCollect(joined)) {
		t.Fatalf("join is not symmetric:\n%v\n%v", lawCollect(swapped), lawCollect(joined))
	}
}

// A field table on one side only is joined to path facts alone: the joined
// path facts still describe both alternatives.
func TestJoinOccurrenceWithOneFieldTableFallsBackToPaths(t *testing.T) {
	c := newChecker(&Program{}, &Result{})
	left := lawTree()
	right := lawOccurrence([]OwnershipFact{lawFact("outer", "scope:9", ownershipOwnerLexical)}, nil, nil, nil)
	joined := c.joinOccurrence(left, right, Span{})
	if len(c.result.Diagnostics) != 0 || joined.fields != nil {
		t.Fatalf("one-sided field join: %v %v", c.result.Diagnostics, joined.fields)
	}
	if !slices.ContainsFunc(joined.ownershipFacts(), func(f OwnershipFact) bool { return f.Region == "scope:9" }) {
		t.Fatal("path facts of the right alternative were dropped")
	}
}
