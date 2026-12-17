package lint

import (
	"bytes"
	"fmt"
	"reflect"
	"slices"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// identicalArms is the rule of the strict preset for a branch that does
// not change the contract (catalog CR26): two arms of one match or catch
// whose bodies do the same, by identicalArmsShape. An arm that reads its
// own binding differs from every other arm, since the binding is its own
// object. Each group of such arms is reported once, at its second arm,
// naming every arm of the group by its patterns in sorted order: arms are
// disjoint, so their order is free, and a reorder keeps the finding
// (spec §[R2] 4).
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
			shape := identicalArmsShape(p.Info, a.body...)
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

// identicalArmsShape returns the canonical shape of stmts for identical-arms,
// stripping redundant parentheses and ordering contiguous plain keyed fields
// of composite literals.
func identicalArmsShape(info *check.Info, stmts ...syntax.Stmt) string {
	var b bytes.Buffer
	locals := map[check.Object]int{}
	for _, st := range stmts {
		identicalArmsWriteNode(&b, info, locals, st)
		b.WriteByte(';')
	}
	return b.String()
}

func identicalArmsUnparen(n syntax.Node) syntax.Node {
	for {
		p, ok := n.(*syntax.ParenExpr)
		if !ok {
			return n
		}
		n = p.X
	}
}

func identicalArmsIsPlainField(info *check.Info, e syntax.Expr) bool {
	kv, ok := identicalArmsUnparen(e).(*syntax.KeyValueExpr)
	if !ok {
		return false
	}
	switch v := identicalArmsUnparen(kv.Value).(type) {
	case *syntax.BasicLit:
		return true
	case *syntax.Ident:
		return info.Defs[v] == nil
	}
	return false
}

func identicalArmsWriteNode(b *bytes.Buffer, info *check.Info, locals map[check.Object]int, n syntax.Node) {
	n = identicalArmsUnparen(n)
	if n == nil || syntax.IsNil(n) {
		return
	}
	switch x := n.(type) {
	case *syntax.Ident:
		if o := info.Defs[x]; o != nil {
			if _, seen := locals[o]; !seen {
				locals[o] = len(locals)
			}
			fmt.Fprintf(b, "(def %d)", locals[o])
			return
		}
		if o := info.Uses[x]; o != nil {
			if i, local := locals[o]; local {
				fmt.Fprintf(b, "(local %d)", i)
			} else {
				fmt.Fprintf(b, "(obj %p)", o)
			}
			return
		}
		fmt.Fprintf(b, "(name %q)", x.Name)
		return
	case *syntax.BasicLit:
		if v, ok := info.Values[x]; ok && v != nil {
			fmt.Fprintf(b, "(lit %s)", v.ExactString())
		} else {
			fmt.Fprintf(b, "(lit %d %q)", x.Kind, x.Value)
		}
		return
	case *syntax.CompositeLit:
		b.WriteString("(CompositeLit")
		if x.Type != nil && !syntax.IsNil(x.Type) {
			b.WriteByte(' ')
			identicalArmsWriteNode(b, info, locals, x.Type)
		}
		if x.Base != nil && !syntax.IsNil(x.Base) {
			b.WriteByte(' ')
			identicalArmsWriteNode(b, info, locals, x.Base)
		}
		for idx := 0; idx < len(x.Elts); {
			if !identicalArmsIsPlainField(info, x.Elts[idx]) {
				b.WriteByte(' ')
				identicalArmsWriteNode(b, info, locals, x.Elts[idx])
				idx++
				continue
			}
			end := idx + 1
			for end < len(x.Elts) && identicalArmsIsPlainField(info, x.Elts[end]) {
				end++
			}
			parts := make([]string, 0, end-idx)
			for _, elt := range x.Elts[idx:end] {
				var sub bytes.Buffer
				identicalArmsWriteNode(&sub, info, locals, elt)
				parts = append(parts, sub.String())
			}
			if end-idx > 1 {
				slices.Sort(parts)
			}
			for _, part := range parts {
				b.WriteByte(' ')
				b.WriteString(part)
			}
			idx = end
		}
		b.WriteByte(')')
		return
	}
	v := reflect.ValueOf(n)
	if !v.IsValid() || v.IsNil() {
		return
	}
	rt := v.Type().Elem()
	b.WriteByte('(')
	b.WriteString(rt.Name())
	s := v.Elem()
	for i := range rt.NumField() {
		ft := rt.Field(i)
		if !ft.IsExported() {
			continue
		}
		fv := s.Field(i)
		if fv.Type() == reflect.TypeFor[syntax.Pos]() {
			continue
		}
		if fv.Type() == reflect.TypeFor[syntax.Token]() {
			fmt.Fprintf(b, " %s=%s", ft.Name, fv.Interface())
			continue
		}
		switch fv.Kind() {
		case reflect.Bool, reflect.String, reflect.Int:
			fmt.Fprintf(b, " %s=%v", ft.Name, fv.Interface())
		}
	}
	syntax.Inspect(n, func(c syntax.Node) bool {
		if c == n {
			return true
		}
		b.WriteByte(' ')
		identicalArmsWriteNode(b, info, locals, c)
		return false
	})
	b.WriteByte(')')
}
