package lint

import (
	"fmt"
	"slices"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// identicalArms is the rule of the strict preset for a branch that does
// not change the contract (catalog CR26): two arms of one match or catch
// whose bodies do the same, by shapeOf. An arm that reads its own binding
// differs from every other arm, since the binding is its own object. Each
// group of such arms is reported once, at its second arm, naming every
// arm of the group by its patterns in sorted order: arms are disjoint, so
// their order is free, and a reorder keeps the finding (spec §[R2] 4).
var identicalArms = &Rule{
	Name:    "identical-arms",
	Code:    "L119",
	Doc:     "Two arms of one match or catch with the same body are one case written twice; list both patterns in one arm.",
	Instead: "list their patterns in one arm",
	Default: Warning,
	Check:   checkIdenticalArms,
}

// arm is one arm of a match or catch: where it starts, its patterns and
// its body.
type arm struct {
	at       syntax.Pos
	colon    syntax.Pos
	patterns []syntax.Expr
	body     []syntax.Stmt
}

func checkIdenticalArms(p *Pass) {
	for _, n := range p.fileIndex().switches {
		var arms []arm
		switch x := n.(type) {
		case *syntax.SwitchStmt:
			arms = clauseArms(x.Clauses)
		case *syntax.TypeSwitchStmt:
			arms = clauseArms(x.Clauses)
		case *syntax.CatchExpr:
			for _, a := range x.Arms {
				arms = append(arms, arm{a.Case, a.Colon, writtenOr(a.Written, a.Types), a.Body})
			}
		default:
			continue
		}
		if len(arms) < 2 {
			continue
		}
		groups := map[string][]arm{}
		var order []string
		for _, a := range arms {
			shape := identicalArmsShape(shapeOf(p.Info, a.body...))
			if groups[shape] == nil {
				order = append(order, shape)
			}
			groups[shape] = append(groups[shape], a)
		}
		for _, shape := range order {
			g := groups[shape]
			if len(g) < 2 {
				continue
			}
			var names []string
			for _, a := range g {
				names = append(names, patternsText(p.File, a.patterns))
			}
			slices.Sort(names)
			list := names[0]
			for _, n := range names[1:] {
				list += " and " + n
			}
			p.Report(g[1].at, g[1].colon+1, fmt.Sprintf("the arms for %s do the same", list))
		}
	}
}

func clauseArms(clauses []*syntax.CaseClause) []arm {
	var out []arm
	for _, c := range clauses {
		out = append(out, arm{c.Case, c.Colon, writtenOr(c.Written, c.List), c.Body})
	}
	return out
}

func writtenOr(written, list []syntax.Expr) []syntax.Expr {
	if written != nil {
		return written
	}
	return list
}

// patternsText is the source text of patterns, comma-separated, for a
// message; "_" for a default arm.
func patternsText(f *syntax.File, patterns []syntax.Expr) string {
	if len(patterns) == 0 {
		return "_"
	}
	text := ""
	for i, e := range patterns {
		if i > 0 {
			text += ", "
		}
		text += f.Src[e.Pos():e.End()]
	}
	return text
}

// identicalArmsShape normalises a shapeOf string so redundant parentheses
// and reordered plain keyed fields of a composite literal do not hide
// identical arms.
func identicalArmsShape(shape string) string {
	var b strings.Builder
	b.Grow(len(shape))
	i := 0
	for i < len(shape) {
		if shape[i] == '(' {
			norm, next, ok := identicalArmsNormNode(shape, i)
			if !ok {
				return shape
			}
			b.WriteString(norm)
			i = next
			continue
		}
		b.WriteByte(shape[i])
		i++
	}
	return b.String()
}

func identicalArmsNormNode(s string, start int) (string, int, bool) {
	if start >= len(s) || s[start] != '(' {
		return "", 0, false
	}
	j := start + 1
	for j < len(s) && s[j] != ' ' && s[j] != ')' {
		j++
	}
	if j >= len(s) || j == start+1 {
		return "", 0, false
	}
	head := s[start+1 : j]
	if head == "ParenExpr" && s[j] == ' ' && j+1 < len(s) && s[j+1] == '(' {
		child, next, ok := identicalArmsNormNode(s, j+1)
		if !ok || next >= len(s) || s[next] != ')' {
			return "", 0, false
		}
		return child, next + 1, true
	}
	if head == "CompositeLit" {
		return identicalArmsNormCompositeLit(s, j)
	}
	var b strings.Builder
	b.WriteByte('(')
	b.WriteString(head)
	k := j
	for k < len(s) {
		switch s[k] {
		case '"':
			end, ok := identicalArmsScanString(s, k)
			if !ok {
				return "", 0, false
			}
			b.WriteString(s[k:end])
			k = end
		case '(':
			norm, next, ok := identicalArmsNormNode(s, k)
			if !ok {
				return "", 0, false
			}
			b.WriteString(norm)
			k = next
		case ')':
			b.WriteByte(')')
			return b.String(), k + 1, true
		default:
			b.WriteByte(s[k])
			k++
		}
	}
	return "", 0, false
}

func identicalArmsNormCompositeLit(s string, j int) (string, int, bool) {
	var children []string
	k := j
	for k < len(s) && s[k] == ' ' {
		k++
		if k >= len(s) {
			return "", 0, false
		}
		if s[k] == '(' {
			child, next, ok := identicalArmsNormNode(s, k)
			if !ok {
				return "", 0, false
			}
			children = append(children, child)
			k = next
		} else {
			end := k
			for end < len(s) && s[end] != ' ' && s[end] != ')' {
				if s[end] == '"' {
					qEnd, ok := identicalArmsScanString(s, end)
					if !ok {
						return "", 0, false
					}
					end = qEnd
					continue
				}
				end++
			}
			children = append(children, s[k:end])
			k = end
		}
	}
	if k >= len(s) || s[k] != ')' {
		return "", 0, false
	}
	for idx := 0; idx < len(children); {
		if !identicalArmsIsPlainKV(children[idx]) {
			idx++
			continue
		}
		end := idx + 1
		for end < len(children) && identicalArmsIsPlainKV(children[end]) {
			end++
		}
		if end-idx > 1 {
			slices.Sort(children[idx:end])
		}
		idx = end
	}
	var b strings.Builder
	b.WriteString("(CompositeLit")
	for _, c := range children {
		b.WriteByte(' ')
		b.WriteString(c)
	}
	b.WriteByte(')')
	return b.String(), k + 1, true
}

func identicalArmsIsPlainKV(s string) bool {
	const prefix = "(KeyValueExpr "
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	p := len(prefix)
	if p >= len(s) || s[p] != '(' {
		return false
	}
	depth := 0
	for p < len(s) {
		switch s[p] {
		case '"':
			end, ok := identicalArmsScanString(s, p)
			if !ok {
				return false
			}
			p = end
			continue
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				p++
				goto afterKey
			}
		}
		p++
	}
	return false
afterKey:
	if p >= len(s) || s[p] != ' ' {
		return false
	}
	val := s[p+1:]
	return strings.HasPrefix(val, "(lit ") ||
		strings.HasPrefix(val, "(def ") ||
		strings.HasPrefix(val, "(local ") ||
		strings.HasPrefix(val, "(obj ") ||
		strings.HasPrefix(val, "(name ")
}

func identicalArmsScanString(s string, start int) (int, bool) {
	i := start + 1
	for i < len(s) {
		if s[i] == '\\' {
			i += 2
			continue
		}
		if s[i] == '"' {
			return i + 1, true
		}
		i++
	}
	return 0, false
}
