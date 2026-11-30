//go:build ergoexplore

package v1

import "math/rand"

// ChildrenAction is an action of models/children: Kind is the variant of
// its Act (Start, Emit, Take, Reenter, SelfEnd, StopNext, EndNode, Open),
// P and C its nodes, 0 to 2 for N0 to N2.
type ChildrenAction struct {
	Kind string
	P, C int
}

const (
	scopeNodes = 3
	scopeCap   = 1
	scopeEpoch = 4
)

type childrenTrans struct {
	w  childrenWorld
	id [scopeNodes]int
}

func newChildrenTrans() *childrenTrans {
	t := &childrenTrans{id: [scopeNodes]int{0, -1, -1}}
	t.w, _, _, _ = stepChildrenModel(childrenWorld{}, childrenAct{kind: actStartRoot})
	return t
}

func (t *childrenTrans) act(a ChildrenAction) (childrenAct, bool) {
	p := t.id[a.P]
	switch a.Kind {
	case "Start":
		if t.id[a.C] >= 0 || a.C == 0 || p < 0 {
			return childrenAct{}, false
		}
		return childrenAct{kind: actStartChild, actor: len(t.w.alive), parent: p, epoch: t.w.epoch[p]}, true
	case "Emit":
		c := t.id[a.C]
		if c >= 0 && t.w.owner[c] >= 0 && len(t.w.inbox[t.w.owner[c]]) >= scopeCap {
			return childrenAct{}, false
		}
		return childrenAct{kind: actEmit, actor: c}, true
	case "Take":
		if p >= 0 && len(t.w.inbox[p]) > 0 && t.w.inbox[p][0].epoch != t.w.epoch[p] {
			return childrenAct{kind: actDropStale, actor: p, epoch: t.w.inbox[p][0].epoch}, true
		}
		return childrenAct{kind: actTake, actor: p}, true
	case "Reenter":
		return childrenAct{kind: actReenter, actor: p}, true
	case "SelfEnd":
		return childrenAct{kind: actSelfEnd, actor: p}, true
	case "StopNext":
		c := -1
		if p >= 0 {
			for _, k := range t.w.kids[p] {
				if t.w.alive[k] {
					c = k
				}
			}
		}
		return childrenAct{kind: actStopNext, actor: c}, true
	case "EndNode":
		return childrenAct{kind: actEndNode, actor: p}, true
	case "Open":
		if p >= 0 && t.w.epoch[p] >= scopeEpoch {
			return childrenAct{}, false
		}
		e := uint64(0)
		if p >= 0 {
			e = t.w.epoch[p] + 1
		}
		return childrenAct{kind: actOpen, actor: p, epoch: e}, true
	}
	return childrenAct{}, false
}

func (t *childrenTrans) step(a ChildrenAction) bool {
	act, ok := t.act(a)
	if !ok {
		return false
	}
	next, ok, _, _ := stepChildrenModel(t.w, act)
	if !ok {
		return false
	}
	t.w = next
	if a.Kind == "Start" {
		t.id[a.C] = act.actor
	}
	return true
}

// ChildrenGoRejects is the index of the first action of acts that
// stepChildrenModel does not take, or -1.
func ChildrenGoRejects(acts []ChildrenAction) int {
	t := newChildrenTrans()
	for i, a := range acts {
		if !t.step(a) {
			return i
		}
	}
	return -1
}

// DrawChildrenActions draws up to n actions of models/children; while
// none was refused each is, three times in four, one stepChildrenModel
// takes, so runs reach deep states, and the run ends after the first
// refused one.
func DrawChildrenActions(r *rand.Rand, n int) []ChildrenAction {
	kinds := []string{"Start", "Emit", "Take", "Reenter", "SelfEnd", "StopNext", "EndNode", "Open"}
	t := newChildrenTrans()
	var out []ChildrenAction
	for range n {
		var all, taken []ChildrenAction
		for _, k := range kinds {
			for p := range scopeNodes {
				for c := range scopeNodes {
					if k != "Start" && c > 0 {
						break
					}
					a := ChildrenAction{Kind: k, P: p, C: c}
					if k == "Emit" {
						a = ChildrenAction{Kind: k, C: p}
					}
					all = append(all, a)
					probe := *t
					probe.w = t.w.clone()
					if probe.step(a) {
						taken = append(taken, a)
					}
				}
			}
		}
		pick := all[r.Intn(len(all))]
		if len(taken) > 0 && r.Intn(4) > 0 {
			pick = taken[r.Intn(len(taken))]
		}
		out = append(out, pick)
		if !t.step(pick) {
			return out
		}
	}
	return out
}
