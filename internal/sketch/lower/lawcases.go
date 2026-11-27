package lower

import (
	"strconv"
	"strings"

	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/syntax"
	"ergo.local/prototype/internal/sketch/testplan"
)

// Listed laws (MU6b; types.md, Laws 10). One rule decides how every law
// with a body runs, a top-level law, a member law of an operation type and
// a law in a machine alike: when the values of its run can all be listed
// (enumValues: bool, records and unions of such, a type defined over one,
// tuples, at most enumCap values a type, and at most enumCases cases in
// all), the run takes every value once and a run that holds is reported
// proved. A member law's run lists its provider's values as well as its
// parameters, since the law is quantified over both. A run with a value
// that cannot be listed takes 100 generated cases and is reported tested,
// never proved (NORTH_STAR pillar 4). A law with no parameters, at top
// level or in a machine, has one case, so it is proved by its one run.
// A property test (a test with parameters) follows the same rule over its
// parameters (listedTest; mu6c, owner q39); a test with no parameters is
// an example and runs once.
//
// Prior art: SmallCheck and Lean's `decide` check a proposition over
// every value of a small finite type; QuickCheck and Hypothesis generate
// cases when the type is large, and report only that the cases passed.

// enumCap bounds the values of one listed type, and enumCases the cases of
// a listed run.
const (
	enumCap   = testplan.TypeCap
	enumCases = testplan.CaseCap
)

// enumValues is every value of t as a Go expression, when t can be listed
// with at most enumCap values: bool, a record of such fields, a union of
// such variants, a type defined over one, and a tuple of such.
func (l *lowerer) enumValues(t check.Type, site syntax.Node, seen map[*check.Named]bool) ([]string, bool) {
	vs, ok := testplan.Domain(t)
	out := make([]string, len(vs))
	for i, v := range vs {
		out[i] = l.planValue(v, site)
	}
	return out, ok
}

// planValue is the native adapter of the shared finite value tree.
func (l *lowerer) planValue(v testplan.Value, site syntax.Node) string {
	tc := &typeCtx{l: l, site: site}
	if b, ok := v.Scalar.(bool); ok {
		return strconv.FormatBool(b)
	}
	if n, ok := v.Scalar.(string); ok {
		return tc.goType(v.Type) + "(" + n + ")"
	}
	var names []string
	switch u := v.Type.(type) {
	case *check.Tuple:
		for i := range u.Types {
			names = append(names, tupleField(i))
		}
	case *check.Named:
		switch under := u.Underlying().(type) {
		case *check.Union:
			child := l.planValue(v.Children[0], site)
			if fu := l.flatUnionOf(u); fu != nil {
				// A flat union's variant goes in by its tag
				// (flatunion.go; OPT6 through 16d).
				for k, variant := range under.Variants {
					if variant == v.Children[0].Type {
						return fu.flatValue(tc, tc.goType(u), k, child)
					}
				}
			}
			return child
		case *check.Basic:
			return tc.goType(u) + "(" + l.planValue(v.Children[0], site) + ")"
		case *check.Struct:
			td := l.typeDecl(u.Obj, site)
			for _, f := range under.Fields {
				names = append(names, td.fieldName[f.Name])
			}
		}
	}
	parts := make([]string, len(v.Children))
	for i, child := range v.Children {
		parts[i] = names[i] + ": " + l.planValue(child, site)
	}
	return tc.goType(v.Type) + "{" + strings.Join(parts, ", ") + "}"
}

// enumRun lists every value of each type of a run, in order, when each
// can be listed and their cases number at most enumCases.
func (l *lowerer) enumRun(types []check.Type, site syntax.Node) ([][]string, int, bool) {
	n := 1
	var all [][]string
	for _, t := range types {
		vs, ok := l.enumValues(t, site, map[*check.Named]bool{})
		if !ok || n*len(vs) > enumCases {
			return nil, 0, false
		}
		n *= len(vs)
		all = append(all, vs)
	}
	return all, n, true
}

// tieExpr is the Go expression of a generated case's input i (the tie
// rule; testplan.Plan.Ties): gen, or, when the stream r draws a tie, the
// earlier input's value it repeats, whose variable drawn holds. The
// evaluator applies the same rule through testplan.Tie, from the same
// stream.
func (l *lowerer) tieExpr(p testplan.Plan, i int, drawn []string, t check.Type, r, gen string, site syntax.Node) string {
	if i >= len(p.Ties) || len(p.Ties[i]) == 0 {
		return gen
	}
	var cases strings.Builder
	for k, j := range p.Ties[i] {
		cases.WriteString("case " + strconv.Itoa(k) + ": return " + drawn[j] + "; ")
	}
	return "func() " + (&typeCtx{l: l, site: site}).goType(t) + " { switch " + r + ".stream.Tie(" + strconv.Itoa(len(p.Ties[i])) + ") { " + cases.String() + "}; return " + gen + " }()"
}

// provedText is the report of a listed run that holds.
func provedText(cases int) string {
	if cases == 1 {
		return "proved: 1 case"
	}
	return "proved: all " + strconv.Itoa(cases) + " cases"
}

// listedValue is one value of a listed run: its name in the report and
// its type.
type listedValue struct {
	name string
	t    check.Type
}

// listedRuns writes the run of a law over every value (Listed laws), for
// the binding bd of its slots (check.Law.Slots: the owner's provider, and
// each parameter of an operation type), and reports whether it did: false
// when a value of the run cannot be listed, or a provider is built by its
// constructor, and the law's run takes generated cases (lawRuns).
func (l *lowerer) listedRuns(b *strings.Builder, law *check.Law, label string, bd []check.LawProvider, scope *namer, env, failed string) bool {
	plan := testplan.Law(law, bd)
	if !plan.Listed || plan.Reason != "" {
		return false
	}
	owner := -1
	bound := map[int]int{} // a parameter's index -> its slot's index
	for k, s := range law.Slots {
		if s.Param < 0 {
			owner = k
		} else {
			bound[s.Param] = k
		}
	}
	// A law of a generic operation type takes its values at the
	// provider's instance, and its provider after the environment, as
	// lawRuns calls it (batch-14 integration: one rule for generic laws).
	generic := lawGenericOwner(law) != nil
	var vals []listedValue
	for _, v := range plan.Inputs {
		vals = append(vals, listedValue{v.Name, v.Type})
	}
	site := l.lawSiteNode(law)
	at := strconv.Quote(l.siteText(site))
	return l.listedRun(b, label, site, vals, law, scope, env, failed, l.replayLine(law, `""`), func(inner *namer, vs []string) string {
		e, held, err := inner.alloc("e"), inner.alloc("held"), inner.alloc("err")
		fc := newFuncCtx(l, inner, false)
		fc.site = site
		bind := ""
		// provide converts the listed value v to its slot's operation
		// type; a borrow provider's value is bound by its address, so
		// it is held in a variable first (types.md, Laws 10).
		provide := func(p check.LawProvider, v string) string {
			if !p.Ptr {
				return fc.lawProvider(p, v, site)
			}
			a := inner.alloc("provider")
			bind += a + " := " + v + "; "
			return fc.convert(p.Conv, "&"+a, site)
		}
		args := []string{"&" + e}
		callee := l.lawFunc(law)
		if law.Claimed() {
			callee = l.claimLawCallee(law, bd[owner])
		} else if owner >= 0 {
			pv := provide(bd[owner], vs[0])
			if generic {
				args = append(args, pv)
				args = append(args, fc.lawWitnessArgs(bd[owner], site)...)
				callee = l.lawCallee(law, lawGenericOwner(law), bd[owner].Slot.TArgs) // mono.go
			} else {
				bind += e + "." + l.envField(law.Slots[owner].Type) + " = " + pv + "; "
			}
			vs = vs[1:]
		}
		for i := range law.Params {
			if k, ok := bound[i]; ok {
				args = append(args, provide(bd[k], vs[i]))
				continue
			}
			args = append(args, vs[i])
		}
		if law.Sometimes {
			return e + " := *" + env + "; " + bind + "return " + callee + "(" + strings.Join(args, ", ") + ")"
		}
		return e + " := *" + env + "; " + bind + held + ", " + err + " := " + callee + "(" + strings.Join(args, ", ") + "); if " + err + " != nil { return " + err + " }; if !" + held + " { " + l.helper("Refuted") + "(" + at + ") }; return nil"
	})
}

// listedTest writes the run of a property test over every value of its
// parameters, by the rule of laws (Listed laws; runtime.md, Tests 3), and
// reports whether it did: false for an example test, which has no
// parameters and runs once, and when a parameter cannot be listed, and
// the property takes generated cases (testRunner).
func (l *lowerer) listedTest(b *strings.Builder, t *check.Test, scope *namer, env, failed string) bool {
	plan := testplan.Test(t)
	if len(t.Params) == 0 || !plan.Listed {
		return false
	}
	vals := make([]listedValue, len(plan.Inputs))
	for i, v := range plan.Inputs {
		vals[i] = listedValue{v.Name, v.Type}
	}
	return l.listedRun(b, t.Name, t.Decl, vals, nil, scope, env, failed, "", func(_ *namer, bound []string) string {
		return "return " + l.testFunc(t) + "(" + strings.Join(append([]string{env}, bound...), ", ") + ")"
	})
}

// listedRun writes a run over every combination of the values vals, in
// order, the last one fastest, when each can be listed and the cases
// number at most enumCases, and reports whether it did. call is the body
// of a case's function, given the case's namer and the bound values. The
// run prints `ok label (proved: …)` when every case holds, and stops at
// its first case that fails, then prints replay, the command that reruns
// it, when replay is not empty. A law's run adds its receipt entry
// ($Record): proved, or refuted with its case (L10).
func (l *lowerer) listedRun(b *strings.Builder, label string, site syntax.Node, vals []listedValue, lawObj *check.Law, scope *namer, env, failed, replay string, call func(inner *namer, bound []string) string) bool {
	law := lawObj != nil
	existential := law && lawObj.Sometimes
	types := make([]check.Type, len(vals))
	for i, v := range vals {
		types[i] = v.t
	}
	lists, cases, ok := l.enumRun(types, site)
	if !ok {
		return false
	}
	fmtPkg, run, conv := l.helper("fmt"), l.helper("Case"), l.helper("strconv")
	at := strconv.Quote(l.siteText(site))
	inner := newNamer(scope)
	// k counts the cases, for the report of a refuted one; a run with no
	// values has one case and no count.
	ok1, k := inner.alloc("ok"), inner.alloc("k")
	if len(vals) > 0 {
		b.WriteString("\t{\n\t\t" + ok1 + ", " + k + " := true, 0\n")
	} else {
		b.WriteString("\t{\n\t\t" + ok1 + " := true\n")
	}
	rec := ""
	hasSometimes := false
	found, witness := "", ""
	if law {
		rec = inner.alloc("rec")
		b.WriteString("\t\t" + rec + " := &" + l.helper("Rand") + "{}\n")
		hasSometimes = l.emitSometimesBegin(b, "\t\t", lawObj)
		if existential {
			found, witness = inner.alloc("found"), inner.alloc("witness")
			b.WriteString("\t\t" + found + ", " + witness + " := false, \"\"\n")
		}
	}
	shown := []string{strconv.Quote("case "), conv + ".Itoa(" + k + ")", strconv.Quote(" of " + strconv.Itoa(cases) + ", every value")}
	ind := "\t\t"
	var bound []string
	for i, v := range vals {
		base := v.name
		if base == "_" {
			base = "arg"
		}
		list, a := inner.alloc(base+"s"), inner.alloc(base)
		b.WriteString(ind + list + " := []" + (&typeCtx{l: l, site: site}).goType(v.t) + "{" + strings.Join(lists[i], ", ") + "}\n")
		b.WriteString(ind + "for _, " + a + " := range " + list + " {\n")
		ind += "\t"
		bound = append(bound, a)
		sep := ", "
		if i == 0 {
			sep = ": "
		}
		shown = append(shown, strconv.Quote(sep+v.name+" = "), l.litExpr(v.t, a, site))
	}
	body := call(inner, bound)
	cond := ok1
	if existential {
		cond = ok1 + " && !" + found
	}
	// The first refuted case (or first witness for an existential law) ends the run.
	b.WriteString(ind + "if " + cond + " {\n")
	describe := "nil"
	if len(vals) > 0 {
		b.WriteString(ind + "\t" + k + "++\n")
		describe = "func() string { return " + strings.Join(shown, " + ") + " }"
	}
	cex := strconv.Quote("()")
	if len(vals) > 0 {
		cex = describe + "()"
	}
	if existential {
		b.WriteString(ind + "\t" + ok1 + ", " + found + " = " + l.helper("CaseExist") + "(" + taskOf(env) + ", " + strconv.Quote(label) + ", " + at + ", " + describe + ", func() (bool, error) { " + body + " })\n")
		b.WriteString(ind + "\t" + l.helper("ApplyEvidence") + "(" + rec + ", " + l.helper("LastEvidence") + ")\n")
		b.WriteString(ind + "\tif " + found + " {\n" + ind + "\t\t" + witness + " = " + cex + "\n" + ind + "\t} else if !" + ok1 + " {\n" + ind + "\t\t" + rec + ".failure = " + cex + "\n" + ind + "\t}\n")
	} else {
		b.WriteString(ind + "\t" + ok1 + " = " + run + "(" + taskOf(env) + ", " + strconv.Quote(label) + ", " + at + ", " + describe + ", func() error { " + body + " })\n")
		if law {
			b.WriteString(ind + "\t" + l.helper("ApplyEvidence") + "(" + rec + ", " + l.helper("LastEvidence") + ")\n")
			b.WriteString(ind + "\tif !" + ok1 + " {\n" + ind + "\t\t" + rec + ".failure = " + cex + "\n" + ind + "\t}\n")
		}
	}
	b.WriteString(ind + "}\n")
	for range vals {
		ind = ind[:len(ind)-1]
		b.WriteString(ind + "}\n")
	}
	if law {
		n := "1"
		if len(vals) > 0 {
			n = k
		}
		b.WriteString("\t\t" + rec + ".cases = " + n + "\n")
		if existential {
			noWitness := "no witness found across " + strconv.Itoa(cases) + " cases"
			b.WriteString("\t\tif " + ok1 + " && !" + found + " {\n")
			b.WriteString("\t\t\t" + ok1 + " = false\n")
			b.WriteString("\t\t\t" + rec + ".failure = " + strconv.Quote(noWitness) + "\n")
			b.WriteString("\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("FAIL "+label+": "+noWitness) + ")\n")
			b.WriteString("\t\t}\n")
		}
		if hasSometimes {
			b.WriteString("\t\tif " + ok1 + " {\n\t\t\t" + ok1 + " = " + l.helper("SometimesCheck") + "(" + strconv.Quote(label) + ", " + rec + ".cases, " + rec + ")\n\t\t} else {\n\t\t\t_, _, _ = " + l.rt() + ".LawSometimesEnd()\n\t\t}\n")
		}
		if existential {
			b.WriteString("\t\tif " + ok1 + " {\n\t\t\t" + rec + ".proved = true\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+label+" (proved: witness found at ") + " + " + witness + " + \")\")\n")
		} else {
			b.WriteString("\t\tif " + ok1 + " {\n\t\t\t" + l.helper("FinishListedLaw") + "(" + strconv.Quote(label) + ", " + strconv.Itoa(cases) + ", " + rec + ")\n")
		}
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
		if replay != "" {
			b.WriteString("\t\t\t" + replay + "\n")
		}
		b.WriteString("\t\t}\n")
		b.WriteString("\t\t" + l.helper("Record") + "(" + strconv.Quote(label) + ", " + rec + ", \"\")\n")
	} else {
		b.WriteString("\t\tif " + ok1 + " {\n\t\t\t" + fmtPkg + ".Println(" + strconv.Quote("ok "+label+" ("+provedText(cases)+")") + ")\n")
		b.WriteString("\t\t} else {\n\t\t\t" + failed + "++\n")
		if replay != "" {
			b.WriteString("\t\t\t" + replay + "\n")
		}
		b.WriteString("\t\t}\n")
	}
	b.WriteString("\t}\n")
	return true
}
