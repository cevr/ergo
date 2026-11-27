// Package testplan holds checked, target-independent case decisions shared by
// check-time evaluation and the native test emitter. It contains no Go text.
package testplan

import (
	"math/big"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/runtime/testgen"
)

const (
	TypeCap = 256
	CaseCap = 4096
	Cases   = 100
	Depth   = testgen.Depth
)

// Value is a member of a finite domain. Scalar holds a bool or a decimal
// integer string; Children are tuple slots, record fields, or one union member.
type Value struct {
	Type     check.Type
	Scalar   any
	Children []Value
}

// Domain lists t's values in source field/variant order, last field fastest.
// Recursive, unbounded and constructor-backed types are not finite domains.
func Domain(t check.Type) ([]Value, bool) { return domain(t, map[*check.Named]bool{}) }

func domain(t check.Type, seen map[*check.Named]bool) ([]Value, bool) {
	product := func(ts []check.Type) ([]Value, bool) {
		out := []Value{{Type: t}}
		for _, ft := range ts {
			vs, ok := domain(ft, seen)
			if !ok || len(vs) == 0 || len(out) > TypeCap/len(vs) {
				return nil, false
			}
			var next []Value
			for _, prefix := range out {
				for _, v := range vs {
					children := append(append([]Value(nil), prefix.Children...), v)
					next = append(next, Value{Type: t, Children: children})
				}
			}
			out = next
		}
		return out, true
	}
	switch u := t.(type) {
	case *check.Basic:
		if u.Kind == check.Bool {
			return []Value{{Type: t, Scalar: false}, {Type: t, Scalar: true}}, true
		}
	case *check.Tuple:
		return product(u.Types)
	case *check.Named:
		if Constructor(u) != nil {
			return nil, false
		}
		if ref := check.RefinementOf(u); ref != nil {
			if ref.Len || ref.Count().Cmp(big.NewInt(TypeCap)) > 0 {
				return nil, false
			}
			var out []Value
			for _, s := range ref.Spans {
				for n := new(big.Int).Set(s.Lo); n.Cmp(s.Hi) <= 0; n.Add(n, big.NewInt(1)) {
					out = append(out, Value{Type: t, Scalar: n.String()})
				}
			}
			return out, true
		}
		if seen[u] {
			return nil, false
		}
		seen[u] = true
		defer delete(seen, u)
		switch under := u.Underlying().(type) {
		case *check.Struct:
			ts := make([]check.Type, len(under.Fields))
			for i, f := range under.Fields {
				ts[i] = f.Type
			}
			return product(ts)
		case *check.Union:
			var out []Value
			for _, variant := range under.Variants {
				vs, ok := domain(variant, seen)
				if !ok || len(out)+len(vs) > TypeCap {
					return nil, false
				}
				for _, v := range vs {
					out = append(out, Value{Type: t, Children: []Value{v}})
				}
			}
			return out, len(out) > 0
		case *check.Basic:
			vs, ok := domain(under, seen)
			for i := range vs {
				vs[i] = Value{Type: t, Children: []Value{vs[i]}}
			}
			return vs, ok
		}
	}
	return nil, false
}

// Input is one generated value, in draw order. Param -1 is the owner provider;
// Provider is nil for an ordinary parameter. Constructors are called anew in
// each case; they never make a finite proof over their output type.
type Input struct {
	Name      string
	Type      check.Type
	Param     int
	Provider  *check.LawProvider
	Where     *check.Refinement
	ClaimCtor *check.LawProvider
	Callback  *check.Signature
}

type Plan struct {
	Inputs []Input
	Lists  [][]Value
	Count  int
	Listed bool
	Reason string
	// Ties are, for each input, the earlier inputs whose value a generated
	// case may repeat in its place (the tie rule: check.Law.Ties, mapped to
	// inputs, providers left out). Nil when no input has one. Both
	// generators read it, the test build's and the evaluator's, through
	// testgen.Stream.Tie.
	Ties [][]int
	// Native names a provider whose operations call Go (LawProvider.Native):
	// only the test binary's law case builds it, so the plan runs natively
	// and the check-time evaluator reports it native.
	Native string
}

// withTies sets p.Ties from the parameters' ties; the parameter i is the
// input i+offset.
func (p Plan) withTies(ties [][]int, offset int) Plan {
	if ties == nil {
		return p
	}
	out := make([][]int, len(p.Inputs))
	some := false
	for i, earlier := range ties {
		at := i + offset
		if at >= len(p.Inputs) || p.Inputs[at].Provider != nil {
			continue
		}
		for _, j := range earlier {
			if p.Inputs[j+offset].Provider == nil {
				out[at] = append(out[at], j+offset)
				some = true
			}
		}
	}
	if some {
		p.Ties = out
	}
	return p
}

// Tie is the value of input i in a generated case: an earlier value it
// repeats, when the stream draws a tie (testgen.Stream.Tie), else gen's.
// vals holds the case's earlier values, by input.
func Tie[V any](p Plan, r *testgen.Stream, i int, vals []V, gen func() V) V {
	if i < len(p.Ties) && len(p.Ties[i]) > 0 {
		if k := r.Tie(len(p.Ties[i])); k >= 0 {
			return vals[p.Ties[i][k]]
		}
	}
	return gen()
}

func makePlan(inputs []Input) Plan {
	p := Plan{Inputs: inputs, Count: 1, Listed: true}
	for _, in := range inputs {
		if in.ClaimCtor != nil {
			p.Listed = false
		}
		if in.Provider != nil {
			if in.Provider.Unrun != "" {
				p.Reason = in.Provider.Unrun
			}
			if in.Provider.Native && p.Native == "" {
				p.Native = in.Provider.Type.Obj.Name
			}
			if in.Provider.Ctor != nil {
				p.Listed = false
			}
		}
		vs, ok := Domain(in.Type)
		// A where is a generator restriction, not proof over the unfiltered
		// type. Until a finite filtered domain is planned, sample it.
		if in.Where != nil {
			ok = false
		}
		if !ok || len(vs) == 0 || p.Count > CaseCap/len(vs) {
			p.Listed = false
		}
		if p.Listed {
			p.Count *= len(vs)
			p.Lists = append(p.Lists, vs)
		}
	}
	if !p.Listed {
		p.Count, p.Lists = Cases, nil
	}
	return p
}

func Test(t *check.Test) Plan {
	var ins []Input
	for i, v := range t.Params {
		ins = append(ins, Input{Name: v.Name, Type: v.Type, Param: i})
	}
	return makePlan(ins).withTies(t.Ties, 0)
}

// Context is the plan of a law run under a named context (types.md, Laws
// 10): the context binds the owner, so only the law's parameters are
// drawn, at types (the context's instance of them), by the one rule ergo
// test follows: one case for none, every value when all can be listed,
// Cases cases otherwise.
func Context(params []*check.Var, types []check.Type, supplied ...int) Plan {
	var ins []Input
	for i, v := range params {
		if len(supplied) != 0 && supplied[0] == i {
			continue
		}
		ins = append(ins, Input{Name: v.Name, Type: types[i], Param: i})
	}
	return makePlan(ins)
}

func Law(l *check.Law, bd []check.LawProvider) Plan {
	if len(bd) != len(l.Slots) {
		return Plan{Reason: "no binding of the law runs in this package"}
	}
	if l.Claimed() {
		p := bd[0]
		if p.Unrun != "" {
			return Plan{Reason: p.Unrun}
		}
		ins := make([]Input, len(l.Params))
		for i, v := range l.Params {
			ins[i] = Input{Name: v.Name, Type: p.Params[i], Param: i}
			if p.ClaimCtor != nil && p.Params[i] == p.At {
				ins[i].ClaimCtor = &p
			}
			if sig, ok := p.Params[i].(*check.Signature); ok && check.ClaimCallback(sig) {
				ins[i].Callback = sig
				if p.ClaimCtor != nil && sig.Results[0] == p.At {
					ins[i].ClaimCtor = &p
				}
			}
			if i < len(l.Where) {
				ins[i].Where = l.Where[i]
			}
		}
		out := makePlan(ins).withTies(l.Ties, 0)
		if p.Native {
			out.Native = p.ClaimantTitle(l.Pkg)
		}
		return out
	}
	if l.FactPlan != nil && (l.FactPlan.Kind == check.FactLawRecord || len(l.FactPlan.ArgBuild) > 0) {
		listed := l.FactPlan.Kind == check.FactLawRecord &&
			len(l.FactPlan.ArgBuild) == 1 &&
			len(l.FactPlan.ArgBuild[0].Ctors) == 1 &&
			len(l.FactPlan.ArgBuild[0].Ctors[0].Sig.Params) == 0 &&
			len(l.FactPlan.Boundaries) == 0
		if listed && l.Unrun == "" {
			return Plan{Count: 1, Listed: true}
		}
		p := Plan{Count: Cases, Listed: false}
		if l.Unrun != "" {
			p.Reason = l.Unrun
		}
		return p
	}
	bound := map[int]*check.LawProvider{}
	var ins []Input
	for k, slot := range l.Slots {
		if slot.Param < 0 {
			ins = append(ins, Input{Name: "provider", Type: bd[k].Type, Param: -1, Provider: &bd[k]})
		} else {
			bound[slot.Param] = &bd[k]
		}
	}
	for i, v := range l.Params {
		t := v.Type
		if GenericOwner(l) != nil {
			t = bd[0].Params[i]
		}
		if b := bound[i]; b != nil {
			t = b.Type
		}
		in := Input{Name: v.Name, Type: t, Param: i, Provider: bound[i]}
		if i < len(l.Where) {
			in.Where = l.Where[i]
		}
		ins = append(ins, in)
	}
	p := makePlan(ins).withTies(l.Ties, len(ins)-len(l.Params))
	if l.Unrun != "" {
		p.Reason = l.Unrun
	}
	return p
}

// CallbackVariants choose among two independently generated results.
// The value and its provenance are chosen before a callback executes.
const CallbackVariants = 4

func CallbackSecond(k int, x int64) bool {
	switch k {
	case 1:
		return true
	case 2:
		return x%2 != 0
	case 3:
		return x < 0
	}
	return false
}

func GenericOwner(l *check.Law) *check.Named {
	if !l.Claimed() && len(l.Slots) > 0 && l.Slots[0].Param < 0 && len(l.Slots[0].Type.TParams) > 0 {
		return l.Slots[0].Type
	}
	return nil
}

func Constructor(n *check.Named) *check.Func {
	if n.Obj == nil || n.Orig != nil {
		return nil
	}
	return n.Obj.Constructor()
}

// At returns the listed case k (zero based), the last input fastest.
func (p Plan) At(k int) []Value {
	out := make([]Value, len(p.Lists))
	for i := len(out) - 1; i >= 0; i-- {
		out[i] = p.Lists[i][k%len(p.Lists[i])]
		k /= len(p.Lists[i])
	}
	return out
}

// SmallVariants is the checked value-rank decision at the depth boundary,
// with builder the builders of the package whose test build generates
// (check.Package.Builder; eval and the Go build ask the same package, so
// they pick the same variants).
func SmallVariants(builder func(*check.Named) *check.Builder, variants []check.Type) []check.Type {
	ranks, least := check.NewValueRanks(), -1
	var small []check.Type
	for _, v := range variants {
		switch k := ranks.Rank(v, builder); {
		case k < 0:
		case least < 0 || k < least:
			least, small = k, []check.Type{v}
		case k == least:
			small = append(small, v)
		}
	}
	return small
}
