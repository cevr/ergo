package eval

import (
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
	"github.com/cevr/ergo/internal/stage0/testplan"
)

// The run of a top-level law's pin and over clauses (types.md, Laws 16
// and 17), the Go route's twin of compiler/eval's: a pin is a case whose
// values the clause gives, run before the stored and drawn cases; an over
// law runs every row of its table, in order, and draws nothing. Their
// lines are compiler/eval/verdict.ergo's (verdict.go).

// lawclausesPinCount is how many pin cases law runs: its pin clause's, 0
// for a member law (whose pin the checker refuses).
func lawclausesPinCount(law *check.Law) int {
	if law == nil || law.Owner != nil || law.Machine != nil || law.Decl == nil {
		return 0
	}
	return len(law.Decl.Pins)
}

// lawclausesPinsText is ", 1 pin" or ", k pins" after an ok line's case
// count, "" for a law with no pin (verdictPinsText).
func lawclausesPinsText(k int) string {
	switch k {
	case 0:
		return ""
	case 1:
		return ", 1 pin"
	}
	return ", " + strconv.Itoa(k) + " pins"
}

// lawclausesRowsText is an over law's evidence: "vectors: all N rows", or
// "vectors: 1 row" (verdictRowsText). It never reads "proved": the law
// decides the rows of its table and no other value.
func lawclausesRowsText(rows int) string {
	if rows == 1 {
		return "vectors: 1 row"
	}
	return "vectors: all " + strconv.Itoa(rows) + " rows"
}

// lawclausesPinValues is the values of the pin case cs, evaluated in a
// frame of the law fr runs (the checker typed them in the package's
// scope, with the law's facts). A value that stops (a defect) is the
// case's outcome, and stopped is true: the body does not run.
func (in *interp) lawclausesPinValues(fr *frame, cs *syntax.TupleExpr, res Result) (vals []Value, out Result, stopped bool) {
	cf := in.newFrame(fr.pkg, fr.decl)
	cf.env = fr.env
	cf.info, cf.tab = fr.info, fr.tab
	_, ab := in.rootTask(cf, res.Name, func() *abrupt {
		for _, x := range cs.Elts {
			v, ab := in.expr(cf, x)
			if ab != nil {
				return ab
			}
			vals = append(vals, v)
		}
		return nil
	})
	if ab != nil {
		return nil, in.abruptResult(res, ab), true
	}
	return vals, res, false
}

// lawclausesOver runs the over law whose declaration is d (law_runnerOver):
// every row of its table, in the table's order, each a case of its own,
// none drawn and none shrunk; the case count is the row count, whatever
// the run's case limit. The first row that does not hold is the verdict,
// "row i of N of TABLE" with its value; a run whose rows all hold is
// "vectors: all N rows, SOURCE".
func (in *interp) lawclausesOver(fr *frame, d *syntax.LawDecl, body *syntax.BlockStmt, params []*check.Var, out Result) Result {
	out.form, out.Evidence = formVectors, "vectors"
	out.overTable = d.Table.Name
	if d.Source != nil {
		out.overSource = d.Source.Value
		if s, err := strconv.Unquote(d.Source.Value); err == nil {
			out.overSource = s
		}
	}
	if len(params) != 1 {
		ice("the over law %s has %d parameters", d.Name.Name, len(params))
	}
	pre := preflight{in: in, seen: map[syntax.Node]bool{}}
	if why := pre.body(fr, fr.decl, body, nil, map[*check.Var]check.Conversion{}); why != "" {
		out.Status, out.Reason = Skipped, why
		return out
	}
	var table Value
	_, ab := in.rootTask(fr, out.Name, func() *abrupt {
		var ab *abrupt
		table, ab = in.expr(fr, d.Table)
		return ab
	})
	if ab != nil {
		return in.abruptResult(out, ab)
	}
	rows := table.(sliceV).elems()
	out.TotalCases = len(rows)
	in.casesBudget(len(rows))
	for i, row := range rows {
		mustCharge(in, fr, 1)
		cf := in.newFrame(fr.pkg, fr.decl)
		cf.env = fr.env
		cf.info, cf.tab = fr.info, fr.tab
		cf.bind(params[0], row)
		in.resetCaseEv()
		result := in.runBodyFrame(cf, body, true, out)
		in.resetCaseEv()
		out.Cases = i + 1
		if result.Status == Passed {
			continue
		}
		out.Status, out.Reason, out.Site, out.escaped, out.Message = result.Status, result.Reason, result.Site, result.escaped, result.Message
		if result.Schedule != 0 {
			out.Schedule = result.Schedule
		}
		out.Case = i + 1
		out.Arguments = []Argument{{Name: params[0].Name, Value: in.argument(cf, params[0].Type, row)}}
		return out
	}
	out.Status, out.Case = Passed, 0
	return out
}

// lawclausesPaste is the line "pin (v1, v2)," that pins a refuted drawn
// case of a law of n parameters whose arguments are args, when each
// argument's text is an Ergo literal of its value (law_runnerPaste); ""
// when one is not.
func lawclausesPaste(args []Argument, n int) string {
	if len(args) == 0 || len(args) != n {
		return ""
	}
	parts := make([]string, len(args))
	for i, a := range args {
		if !a.lit {
			return ""
		}
		parts[i] = a.Value
	}
	return "pin (" + strings.Join(parts, ", ") + "),"
}

// lawclausesLiteral is whether the argument text of v at type t is an
// exact Ergo literal of it (law_runnerLiteral): a bool, an integer, a
// string, a finite float other than -0, and a tuple, slice, Map, record,
// union variant or defined type built of such values. A function, an
// operation type, a type parameter, a duration, a complex number, a
// refined type, a value built by a constructor, a pointer, an array and a
// record with a field the package pkg cannot set have none.
func lawclausesLiteral(pkg *check.Package, t check.Type, v Value, depth int) bool {
	if depth > 64 {
		return false
	}
	switch t := t.(type) {
	case *check.Basic:
		switch t.Kind {
		case check.Duration, check.Complex64, check.Complex128:
			return false
		}
		switch x := v.(type) {
		case float64:
			return !math.IsNaN(x) && !math.IsInf(x, 0) && !(x == 0 && math.Signbit(x))
		case float32:
			f := float64(x)
			return !math.IsNaN(f) && !math.IsInf(f, 0) && !(f == 0 && math.Signbit(f))
		}
		return true
	case *check.Named:
		if _, ops := t.Underlying().(*check.Interface); ops {
			return false
		}
		if check.RefinementOf(t) != nil || testplan.ByConstructor(t) {
			return false
		}
		switch u := t.Underlying().(type) {
		case *check.Struct:
			r, ok := v.(*record)
			if !ok || len(r.fields) != len(u.Fields) {
				return false
			}
			own := t.Obj.Pkg == pkg
			for i, f := range u.Fields {
				if !own && !lawclausesExported(f.Name) {
					return false
				}
				if !lawclausesLiteral(pkg, f.Type, r.fields[i], depth+1) {
					return false
				}
			}
			return true
		case *check.Union:
			r, ok := v.(*record)
			return ok && r.t != nil && lawclausesLiteral(pkg, r.t, v, depth+1)
		default:
			return lawclausesLiteral(pkg, u, v, depth+1)
		}
	case *check.Tuple:
		xs, ok := v.(tuple)
		if !ok || len(xs.elems) != len(t.Types) {
			return false
		}
		for i, e := range xs.elems {
			if !lawclausesLiteral(pkg, t.Types[i], e, depth+1) {
				return false
			}
		}
		return true
	case *check.Slice:
		s, ok := v.(sliceV)
		if !ok || s.array {
			return false
		}
		for _, e := range s.elems() {
			if !lawclausesLiteral(pkg, t.Elem, e, depth+1) {
				return false
			}
		}
		return true
	case *check.Map:
		m, ok := v.(mapV)
		if !ok {
			return false
		}
		for _, c := range keyOrder(m.b.m) {
			if !lawclausesLiteral(pkg, t.Key, m.b.key(c), depth+1) || !lawclausesLiteral(pkg, t.Elem, m.b.m[c], depth+1) {
				return false
			}
		}
		return true
	case *check.Union:
		r, ok := v.(*record)
		return ok && r.t != nil && lawclausesLiteral(pkg, r.t, v, depth+1)
	}
	return false
}

// lawclausesExported is whether a field name is exported (its first
// letter is upper case).
func lawclausesExported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return unicode.IsUpper(r)
}
