package lower

// IR builder: a for-in over a Seq (FLIP F7, "for-in over a non-slice").
// The emitter adapts the Seq to Go's range over func (body.go, rangeStmt):
// a callback of the uniform shape that yields each element to Go's loop.
// The derivative attaches IR bodies after Go's rangefunc rewrite, so the
// IR writes no range over func: it calls the Seq with a function literal
// (IRG6's "func" and "vcall", flip-fnval) whose body is the loop's body:
//
//	_, _ = x(env, func(_ *Env, v T) (bool, error) {
//		<body>
//		<back-edge poll>
//		return true, nil
//	})
//
// Each element runs the body to its end, as the emitter's yield does when
// no break stops the loop. A body that leaves the loop otherwise (a break,
// a return, a failure) keeps the emitter's body: the callback would have to
// carry the exit back out through the Seq.

import (
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
)

// seqRange is the for-in s over a Seq, its loop lp.
func (b *irBuilder) seqRange(s *syntax.RangeStmt, lp *check.Loop) []*irStmt {
	if b.env < 0 {
		irNo("Seq loop without an environment")
	}
	if b.tries > 0 {
		irNo("Seq loop inside a try")
	}
	if bound(s.Key) {
		irNo("Seq loop with two bindings")
	}
	p := b.pos(s, s.Pos())
	var x *irExpr
	b.part(func() {
		var pre []*irStmt
		pre, x = b.value(s.X)
		if len(pre) > 0 {
			irNo("operation call in a range")
		}
	})
	elem := b.goType(lp.Elem, s)
	envType := "*" + b.l.env()
	envParam := b.temp("env", envType, p)
	v := -1
	if bound(s.Value) {
		id, ok := s.Value.(*syntax.Ident)
		if !ok {
			irNo("for-in pattern")
		}
		vv, ok := b.l.info.Defs[id].(*check.Var)
		if !ok {
			irNo("for-in binding without a variable")
		}
		b.part(func() { v = b.local(vv, id) })
		if v < 0 {
			b.reserve(vv)
		}
	}
	if v < 0 {
		v = b.temp("v", elem, p)
	}
	end := b.pos(s.Body, s.Body.Rbrace)
	// The body is the loop's (loopBody), with the back-edge poll at its
	// end and before each continue: a continue returns from the callback,
	// so it cannot jump to the poll as the emitter's goto does.
	list := func() []*irStmt {
		b.loops++
		switches := b.switches
		b.switches = 0
		defer func() { b.loops, b.switches = b.loops-1, switches }()
		return b.tail(s.Body.List, false)
	}()
	polls := b.fc.frame.polls
	next := func(at irPos) []*irStmt {
		var out []*irStmt
		if polls {
			out = append(out, b.poll(s))
		}
		return append(out, &irStmt{K: "ret", Pos: at, X: &irExpr{K: "const", Pos: at, T: "bool", V: "true"}})
	}
	body := seqBody(list, next)
	if !irListTerminates(body) {
		body = append(body, next(end)...)
	}
	lit := &irExpr{K: "func", Pos: p, T: "func(" + envType + ", " + elem + ") (bool, error)", Params: []int{envParam, v}, Body: body, End: &end}
	call := &irExpr{K: "vcall", Pos: p, X: x, Args: []*irExpr{{K: "local", Pos: p, I: b.env}, lit}}
	unit := b.temp("unit", irUnitType, p)
	err := b.temp("err", "error", p)
	return []*irStmt{{K: "def2", Pos: p, Local: unit, Val: &err, X: call}}
}

// seqBody is a Seq loop's body as its callback's: a continue of the loop
// is next (the poll, then true: the next element). A break of the loop, or
// a statement that leaves the function, refuses the IR body.
func seqBody(list []*irStmt, next func(irPos) []*irStmt) []*irStmt {
	var walk func(list []*irStmt, depth int) []*irStmt
	walk = func(list []*irStmt, depth int) []*irStmt {
		var out []*irStmt
		for _, s := range list {
			switch s.K {
			case "ret", "fail":
				irNo("Seq loop body that returns")
			case "break":
				if depth == 0 {
					irNo("Seq loop body that breaks")
				}
			case "continue":
				if depth == 0 {
					out = append(out, next(s.Pos)...)
					continue
				}
			}
			d := depth
			if s.K == "while" || s.K == "range" || s.K == "count" {
				d++
			}
			s.Then, s.Else, s.Body = walk(s.Then, d), walk(s.Else, d), walk(s.Body, d)
			for _, c := range s.Cases {
				c.Body = walk(c.Body, d)
			}
			out = append(out, s)
		}
		return out
	}
	return walk(list, 0)
}

// irUnitType is the Go type a function value with no value returns first.
const irUnitType = "struct{}"
