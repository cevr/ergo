package lint

import (
	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// The complexity metrics of the strict preset (q149), over one function
// declaration's body, function literals included. They count syntax, as
// the metrics are defined; no rule matches a name through them.

// cyclomatic is McCabe's number as ESLint's complexity rule counts it: 1,
// plus each if (an else-if is an if; a plain else adds nothing), each
// loop, each case of a match on literals, each catch arm and each && and
// ||. A match over a union (a TypeSwitchStmt: complete by the checker)
// is one dispatch: it adds 1, and its arms add only the most any one arm
// adds, as if each arm were a function of its own (LHP2: a machine's
// Step, a transition table and a VM's dispatch were 12 of the 22 misses
// of the 2026-11-17 read sample).
func cyclomatic(body *syntax.BlockStmt) float64 {
	return float64(1 + decisions(body))
}

// decisions counts cyclomatic's decisions in n.
func decisions(n syntax.Node) int {
	count := 0
	syntax.Inspect(n, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.TypeSwitchStmt:
			count++
			for _, g := range node.Subjects {
				count += decisions(g.X)
			}
			best := 0
			for _, c := range node.Clauses {
				arm := 0
				for _, s := range c.Body {
					arm += decisions(s)
				}
				best = max(best, arm)
			}
			count += best
			return false
		case *syntax.IfStmt, *syntax.ForStmt, *syntax.RangeStmt, *syntax.CaseClause, *syntax.CatchArm:
			count++
		case *syntax.BinaryExpr:
			if node.Op == syntax.LAND || node.Op == syntax.LOR {
				count++
			}
		}
		return true
	})
	return count
}

// cognitive is SonarSource's cognitive complexity (G. Ann Campbell, 2018)
// on Ergo's syntax: +1 plus the nesting level for each if, match, loop and
// catch; +1 for each else-if and each else; +1 for each run of like
// boolean operators (a && b && c is 1, a && b || c is 2). The bodies of
// if, else, match, loops, catch and function literals nest one level
// deeper. Ergo has no labels and no goto, so break and continue add
// nothing. A match over a union adds 1 plus its nesting, and of its arms
// only the most any one arm adds (as cyclomatic).
func cognitive(body *syntax.BlockStmt) float64 {
	total := 0
	var stmts func(list []syntax.Stmt, nesting int)
	var node func(n syntax.Node, nesting int)
	var ifChain func(s *syntax.IfStmt, nesting int, first bool)
	ifChain = func(s *syntax.IfStmt, nesting int, first bool) {
		if first {
			total += 1 + nesting
		} else {
			total++ // else if
		}
		node(s.Cond, nesting)
		stmts(s.Body.List, nesting+1)
		switch e := s.Else.(type) {
		case *syntax.IfStmt:
			ifChain(e, nesting, false)
		case *syntax.BlockStmt:
			total++ // else
			stmts(e.List, nesting+1)
		}
	}
	stmts = func(list []syntax.Stmt, nesting int) {
		for _, s := range list {
			node(s, nesting)
		}
	}
	node = func(n syntax.Node, nesting int) {
		syntax.Inspect(n, func(x syntax.Node) bool {
			switch x := x.(type) {
			case *syntax.IfStmt:
				ifChain(x, nesting, true)
				return false
			case *syntax.SwitchStmt:
				total += 1 + nesting
				node(x.Tag, nesting)
				for _, c := range x.Clauses {
					stmts(c.Body, nesting+1)
				}
				return false
			case *syntax.TypeSwitchStmt:
				// A match over a union is one dispatch: its arms add
				// only the most any one arm adds (cyclomatic, LHP2).
				total += 1 + nesting
				for _, g := range x.Subjects {
					node(g.X, nesting)
				}
				outer, best := total, 0
				for _, c := range x.Clauses {
					total = 0
					stmts(c.Body, nesting+1)
					best = max(best, total)
				}
				total = outer + best
				return false
			case *syntax.ForStmt:
				total += 1 + nesting
				if x.Cond != nil {
					node(x.Cond, nesting)
				}
				stmts(x.Body.List, nesting+1)
				return false
			case *syntax.RangeStmt:
				total += 1 + nesting
				node(x.X, nesting)
				stmts(x.Body.List, nesting+1)
				return false
			case *syntax.CatchExpr:
				total += 1 + nesting
				node(x.X, nesting)
				for _, a := range x.Arms {
					stmts(a.Body, nesting+1)
				}
				return false
			case *syntax.FuncLit:
				if x.Body != nil {
					stmts(x.Body.List, nesting+1)
				}
				return false
			case *syntax.BinaryExpr:
				if x.Op == syntax.LAND || x.Op == syntax.LOR {
					var opsBuf [8]syntax.Token
					var operandsBuf [8]syntax.Expr
					ops := opsBuf[:0]
					operands := operandsBuf[:0]
					booleanRun(x, &ops, &operands)
					total++
					for i := 1; i < len(ops); i++ {
						if ops[i] != ops[i-1] {
							total++
						}
					}
					for _, o := range operands {
						node(o, nesting)
					}
					return false
				}
			}
			return true
		})
	}
	stmts(body.List, 0)
	return float64(total)
}

// booleanRun lists the && and || operators of a boolean expression in
// source order, through parentheses, and the operands that are not one.
func booleanRun(e syntax.Expr, ops *[]syntax.Token, operands *[]syntax.Expr) {
	switch x := e.(type) {
	case *syntax.ParenExpr:
		booleanRun(x.X, ops, operands)
		return
	case *syntax.BinaryExpr:
		if x.Op == syntax.LAND || x.Op == syntax.LOR {
			booleanRun(x.X, ops, operands)
			*ops = append(*ops, x.Op)
			booleanRun(x.Y, ops, operands)
			return
		}
	}
	*operands = append(*operands, e)
}

// halstead is Halstead's difficulty, (n1 / 2) × (N2 / n2): n1 distinct
// operators, n2 distinct operands and N2 operands in all. Operands are
// identifiers and literals. An identifier that names a variable the
// function declares (a parameter, a let, a loop, case or catch binding, a
// function literal's parameter) is one operand per declaration; any other
// identifier, and a literal, one per text: renaming a local moves no
// count (TestFindingsSurviveTransforms). Operators are the
// operator tokens of unary, binary and assignment forms, and one operator
// each for if, loop, match, case, catch, try, return, break and continue,
// let, a call, an index, a selector, a composite literal and a function
// literal. 0 when the body has no operand.
var unaryOpNames = func() [128]string {
	var t [128]string
	for i := range t {
		t[i] = "unary " + syntax.Token(i).String()
	}
	return t
}()

func halstead(info *check.Info, fn *syntax.FuncDecl) float64 {
	body := fn.Body
	declared := declaredVars(info, fn)
	operators := map[string]bool{}
	operands := map[string]bool{}
	bindings := map[*check.Var]bool{}
	lits := map[string]bool{}
	total := 0
	op := func(name string) { operators[name] = true }
	syntax.Inspect(body, func(n syntax.Node) bool {
		switch n := n.(type) {
		case *syntax.Ident:
			if v := declared[n]; v != nil {
				bindings[v] = true
			} else {
				operands["id "+n.Name] = true
			}
			total++
		case *syntax.BasicLit:
			lits[n.Value] = true
			total++
		case *syntax.BinaryExpr:
			op(n.Op.String())
		case *syntax.UnaryExpr:
			if int(n.Op) < len(unaryOpNames) {
				op(unaryOpNames[n.Op])
			} else {
				op("unary " + n.Op.String())
			}
		case *syntax.AssignStmt:
			op(n.Tok.String())
		case *syntax.IfStmt:
			op("if")
		case *syntax.ForStmt, *syntax.RangeStmt:
			op("for")
		case *syntax.SwitchStmt, *syntax.TypeSwitchStmt:
			op("match")
		case *syntax.CaseClause, *syntax.CatchArm:
			op("case")
		case *syntax.CatchExpr:
			op("catch")
		case *syntax.TryExpr:
			op("try")
		case *syntax.ReturnStmt:
			op("return")
		case *syntax.BranchStmt:
			op(n.Tok.String())
		case *syntax.DeclStmt:
			op("let")
		case *syntax.CallExpr:
			op("()")
		case *syntax.IndexExpr:
			op("[]")
		case *syntax.SelectorExpr:
			op(".")
		case *syntax.CompositeLit:
			op("{}")
		case *syntax.FuncLit:
			op("func")
		}
		return true
	})
	distinct := len(operands) + len(bindings) + len(lits)
	if distinct == 0 {
		return 0
	}
	return float64(len(operators)) / 2 * float64(total) / float64(distinct)
}

// declaredVars maps each identifier of fn that declares or names a
// variable fn declares (its parameters and every binding in its body) to
// that variable: halstead's operands by declaration. A field, a
// package-level name and a type parameter are no such variable, nor is the
// blank _, which the checker defines as nothing.
func declaredVars(info *check.Info, fn *syntax.FuncDecl) map[*syntax.Ident]*check.Var {
	out := map[*syntax.Ident]*check.Var{}
	if info == nil {
		return out
	}
	own := map[*check.Var]bool{}
	syntax.Inspect(fn, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok {
			if v, ok := info.Defs[id].(*check.Var); ok {
				own[v] = true
				out[id] = v
			}
		}
		return true
	})
	syntax.Inspect(fn.Body, func(n syntax.Node) bool {
		if id, ok := n.(*syntax.Ident); ok {
			if v, ok := info.Uses[id].(*check.Var); ok && own[v] {
				out[id] = v
			}
		}
		return true
	})
	return out
}
