package check

import (
	"fmt"
	"strings"

	"github.com/cevr/ergo/internal/stage0/syntax"
)

// The checks of a top-level law's pin and over clauses (types.md, Laws 16
// and 17), the Go route's twin of compiler/check/expr's pins.ergo and
// overs.ergo: the same refusals, with the same texts, at the same words.
// A member law's pin and over, and every law's needs clause, stay
// refuseLawClauses' S108.

// lawclausesCheck checks the clauses of the top-level law law, inside its
// body check (its facts are the law's, so the evaluator reads them in the
// law's frame), after its parameters are typed. An over clause is checked
// first; a law with one takes no pin (the over check refuses it), so its
// pins are not typed.
func (c *checker) lawclausesCheck(law *Law) {
	d := law.Decl
	if law.Owner != nil || law.Machine != nil {
		return
	}
	if d.OverPos > 0 {
		c.lawclausesOver(law)
		return
	}
	if d.PinPos > 0 {
		c.lawclausesPins(law)
	}
}

// lawclausesScope runs check with a target of its own, named what, whose
// error and capability rows are empty (a pin case is pure, as a test's
// row is empty), in a frame that encloses the package directly: a pin's
// and a table's names are the package's, never the law's parameters.
func (c *checker) lawclausesScope(what string, check func()) {
	tg := &target{name: what, errors: newRow(), declUses: newRow(), resultKnown: true, isFunc: true}
	frame := newScope(c.pkg.Scope)
	frame.frame = true
	prev := c.fn
	c.fn = &funcCtx{t: tg, scope: frame}
	defer func() { c.fn = prev }()
	check()
}

// lawclausesPins types each pin case of law (pinsCheck): a sometimes law
// and a law with no parameter take no pin (S108 at the word); a case of
// another arity than the law's is S108 at the case and its values are
// typed with no expected type; each value of a case of the law's arity
// is typed as a call's argument of the parameter's type; a case whose
// text repeats an earlier case's is S108 at the later case.
func (c *checker) lawclausesPins(law *Law) {
	d := law.Decl
	name := law.Name
	if d.IsSometimes() {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "a sometimes law takes no pin: law %s holds when one case holds, and a pin is a case it must hold for", name)
		return
	}
	n := len(law.Params)
	if n == 0 {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "a law with no parameter takes no pin: law %s has no case to fix", name)
		return
	}
	var seen []string
	for i, cs := range d.Pins {
		m := len(cs.Elts)
		fits := m == n
		if !fits {
			c.errorf(cs, CodeType, "pin %d of law %s has %s; %s takes %d", i+1, name, lawclausesValues(m), name, n)
		}
		c.lawclausesScope(fmt.Sprintf("pin %d of law %s", i+1, name), func() {
			for j, v := range cs.Elts {
				if fits {
					pt := law.Params[j].Type
					op := c.valueExpr(v, pt)
					c.assign(&op, pt, "argument")
				} else {
					c.valueExpr(v, nil)
				}
			}
		})
		text := c.lawclausesCaseText(cs)
		earlier := -1
		for k, s := range seen {
			if s == text {
				earlier = k
				break
			}
		}
		if earlier >= 0 {
			c.errorf(cs, CodeType, "pin %d of law %s repeats pin %d", i+1, name, earlier+1)
		}
		seen = append(seen, text)
	}
}

// lawclausesValues is "1 value" or "n values".
func lawclausesValues(m int) string {
	if m == 1 {
		return "1 value"
	}
	return fmt.Sprintf("%d values", m)
}

// lawclausesCaseText is a case's tokens (syntax.TokenText) without a comma
// before its closing parenthesis: two cases are equal when their texts are
// (a comment or a line break does not tell them apart; 1 and 0x1 do).
func (c *checker) lawclausesCaseText(cs *syntax.TupleExpr) string {
	src := c.cur.syntax.Src
	if int(cs.End()) > len(src) || cs.Pos() < 0 {
		return ""
	}
	lines := strings.Split(strings.TrimSuffix(syntax.TokenText(src[cs.Pos():cs.End()]), "\n"), "\n")
	if k := len(lines); k >= 2 && lines[k-2] == "," {
		lines = append(lines[:k-2], lines[k-1])
	}
	return strings.Join(lines, "\n")
}

// lawclausesOver checks the over clause of law (oversCheck): a sometimes
// law, a rewrite law and a law of other than one parameter take none
// (S108 at the word), nor does a law with a pin (S108 at the pin); the
// table names a let of this package whose value is a non-empty slice
// literal typed as a slice of the parameter's type (S108 at the table's
// name, or the message a let's value of another type gets); the source is
// not empty (S108 at it).
func (c *checker) lawclausesOver(law *Law) {
	d := law.Decl
	name := law.Name
	word := func(format string, args ...any) {
		c.errorIn(d, d.OverPos, d.OverPos+4, CodeType, format, args...)
	}
	if d.IsSometimes() {
		word("a sometimes law takes no over clause: law %s holds when one case holds, and an over law holds for every row of its table", name)
		return
	}
	if d.Rewrite != nil || d.Equation != nil {
		word("a rewrite law takes no over clause: law %s holds for every value of its parameters, not for the rows of a table", name)
		return
	}
	if n := len(law.Params); n != 1 {
		word("an over law takes one parameter, the row: law %s takes %d", name, n)
		return
	}
	if d.PinPos > 0 {
		c.errorIn(d, d.PinPos, d.PinPos+3, CodeType, "an over law takes no pin: law %s runs every row of its table, so the case is a row", name)
	}
	if tb := d.Table; tb != nil {
		c.lawclausesScope("the table of law "+name, func() { c.lawclausesTable(law, tb) })
	}
	if src := d.Source; src != nil && len(src.Value) <= 2 {
		c.errorf(src, CodeType, "the source of law %s is empty: say where its rows come from", name)
	}
}

// lawclausesTable checks the table tb of law (oversTable).
func (c *checker) lawclausesTable(law *Law, tb *syntax.Ident) {
	tn, name := tb.Name, law.Name
	want := &Slice{Elem: law.Params[0].Type}
	obj, declared := c.pkg.Scope.names[tn]
	if !declared {
		c.valueExpr(tb, nil)
		return
	}
	v, _ := obj.(*Var)
	var pv *pkgVar
	if v != nil {
		pv = c.pkgVarOf(v)
	}
	if pv == nil {
		c.errorf(tb, CodeType, "the table %s of law %s is not a let of this package", tn, name)
		return
	}
	var lit *syntax.CompositeLit
	if pv.group == nil && len(pv.spec.Names) == 1 && pv.idx < len(pv.spec.Values) {
		lit, _ = pv.spec.Values[pv.idx].(*syntax.CompositeLit)
	}
	if lit == nil {
		c.errorf(tb, CodeType, "the table %s of law %s is not a slice literal: its rows are written in the let, []V{…}", tn, name)
		return
	}
	before := len(c.diags)
	op := c.valueExpr(tb, want)
	c.assign(&op, want, "the table of law "+name)
	if len(c.diags) == before && len(lit.Elts) == 0 {
		c.errorf(tb, CodeType, "the table %s of law %s has no row: an over law runs every row, and an empty table decides nothing", tn, name)
	}
}
