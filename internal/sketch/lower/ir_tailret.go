package lower

// The tail-return pass (REUSE TAIL-RET), a pass over a built body before
// its unread locals are marked (ir_end.go irUseLocals): a call whose value
// a def binds to a local that the next statement returns is returned
// directly (nothing can read the local after: the frame ends):
//
//	v := f(x)
//	return v      ⇒   return f(x)
//
// A let of the call is a def of the call's temporary and a def of the
// let's local from it; a def from a local of the same Go type that the
// next statement returns folds as well, so `let v = f(x); v` comes to
// `return f(x)` too:
//
//	t := f(x)
//	v := t
//	return v      ⇒   return f(x)
//
// The call runs at the same point, once, and the frame returns its value,
// so the body does the same work; it is the IR twin of the text path's
// tailCall (body.go). Go's inliner charges each local: a body of one Go
// call written with one can cost more than a large caller inlines (std
// atomic's Bool.Swap costs 25 with it and 20 without; POLL-ENTRY). Only a
// call ("call", "pcall", "mcall") or a local of the def's own Go type is
// returned this way: its value already has the local's type. A function
// literal's body is a body of its own.
//
// -X lower.tailReturn=off turns it off: the reference, the IR without the
// pass.

// tailReturn, "off", turns the pass off: set with
// -ldflags=-X=ergo.local/prototype/internal/sketch/lower.tailReturn=off.
var tailReturn string

// SetTailReturn sets the tail-return pass on or off for the lowerings that
// follow and returns what restores the setting before it: the reference of
// TestIRTailReturnAgrees (internal/experimental/irspike).
func SetTailReturn(on bool) (restore func()) {
	saved := tailReturn
	tailReturn = "off"
	if on {
		tailReturn = ""
	}
	return func() { tailReturn = saved }
}

// tailReturns rewrites body's def-then-return pairs, in every statement
// list of it and of its function literals, and reports how many. types
// are the locals' Go types by index.
func tailReturns(body []*irStmt, types map[int]string) ([]*irStmt, int) {
	if tailReturn == "off" {
		return body, 0
	}
	n := 0
	var list func(ss []*irStmt) []*irStmt
	list = func(ss []*irStmt) []*irStmt {
		for _, s := range ss {
			s.Then, s.Else, s.Body = list(s.Then), list(s.Else), list(s.Body)
			for _, c := range s.Cases {
				c.Body = list(c.Body)
			}
			irLiterals(s, func(e *irExpr) { e.Body = list(e.Body) })
		}
		var out []*irStmt
		for _, s := range ss {
			out = append(out, s)
			// A folded return may pair with the def before it in turn.
			for len(out) >= 2 && tailPair(out[len(out)-2], out[len(out)-1], types) {
				def, ret := out[len(out)-2], out[len(out)-1]
				out = append(out[:len(out)-2], &irStmt{K: "ret", Pos: ret.Pos, X: def.X})
				n++
			}
		}
		return out
	}
	return list(body), n
}

// tailPair reports a def of a call's value, or of a local of the def's own
// Go type, and a return of the local it binds, and nothing else.
func tailPair(def, ret *irStmt, types map[int]string) bool {
	if def.K != "def" || def.Val != nil || def.Key != nil || def.X == nil {
		return false
	}
	switch def.X.K {
	case "call", "pcall", "mcall":
	case "local":
		if t := types[def.Local]; t == "" || types[def.X.I] != t {
			return false
		}
	default:
		return false
	}
	return ret.K == "ret" && ret.Y == nil && ret.Label == "" && ret.X != nil &&
		ret.X.K == "local" && ret.X.I == def.Local && ret.X.X == nil
}
