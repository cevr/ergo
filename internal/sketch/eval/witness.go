package eval

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// witness is the operations one type argument supplies to a generic call
// for a type parameter an operation type constrains (check.Witness), read
// in the caller's frame: a call of an operation on a value of that
// parameter (CallOp) runs the argument's function, as the lowering's
// per-instance copy calls it directly (CONSTRAINTS C4, C5: the prelude's
// Map table calls its provider's Hash and Equal this way).
type witness struct {
	ops map[string]witOp
}

// witOp is one operation of a witness: the function that implements it
// and, for a generic one, its type arguments.
type witOp struct {
	fn    *check.Func
	targs []rtype
}

// witnesses reads a generic call's witnesses in fr. An operation the
// argument does not supply by a package function is supplied by fr's own
// witness of that parameter; one the evaluator cannot resolve is a skip,
// never a guess.
func (fr *frame) witnesses(ws []check.Witness) (map[*check.TypeParam]*witness, string) {
	out := map[*check.TypeParam]*witness{}
	for _, w := range ws {
		wt := &witness{ops: map[string]witOp{}}
		for _, op := range w.Ops {
			switch {
			case op.Func != nil:
				o := witOp{fn: op.Func}
				if op.Inst != nil {
					if len(op.Inst.Witnesses) > 0 {
						return nil, "an operation whose implementing function is itself generic over an operation type"
					}
					for _, t := range op.Inst.TypeArgs {
						o.targs = append(o.targs, fr.rt(t))
					}
				}
				wt.ops[op.Name] = o
			default:
				tp, ok := w.Arg.(*check.TypeParam)
				if !ok || fr.env == nil || fr.env.wits[tp] == nil {
					return nil, "an operation-type value as a type argument"
				}
				o, ok := fr.env.wits[tp].ops[op.Name]
				if !ok {
					return nil, "an operation-type value as a type argument"
				}
				wt.ops[op.Name] = o
			}
		}
		out[w.Param] = wt
	}
	return out, ""
}

// witnessOp is the function that runs the operation name on recv, a value
// of a type parameter of fr's generic call, when fr's witness supplies it.
func (fr *frame) witnessOp(recv syntax.Expr, name string) (witOp, bool) {
	if fr.env == nil || fr.env.wits == nil {
		return witOp{}, false
	}
	tp, ok := fr.typeOf(recv).(*check.TypeParam)
	if !ok {
		return witOp{}, false
	}
	w := fr.env.wits[tp]
	if w == nil {
		return witOp{}, false
	}
	o, ok := w.ops[name]
	return o, ok
}
