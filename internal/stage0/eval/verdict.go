package eval

import (
	"strconv"
	"strings"
)

// caseForm is how an obligation's cases are made, which decides how the
// native runner writes its verdict line.
type caseForm uint8

const (
	formNone    caseForm = iota // not run by a case plan (a machine law)
	formSingle                  // a test with no parameters: one run
	formListed                  // every value of a finite domain
	formDrawn                   // generated cases from the seed
	formVectors                 // every row of an over law's table, in order
)

// VerdictLine is r's verdict as the native test runner prints it, byte for
// byte (TESTSPEED FT1): "ok Name", "ok Name (100 cases)", "ok law L
// (proved: all 4 cases)", or a FAIL line with its case, its arguments
// (shrunk, and the drawn ones after "shrunk from:"), its report and, for a
// law, the line that replays it. source is the path ergo test names the
// program by, as the native runner's replay commands name it ("" when it
// names none: a test's replay is then left out, and a law's names file,
// the law's file).
//
// ok is false when the evaluator cannot write the native line: r is
// skipped, incomplete, not run or a defect with no report (a defect raised
// while the package initialized: the native run stops before any
// obligation and the runtime reports its reasons), its report is one the
// evaluator does not write (Message is empty), or it is a machine law.
// That obligation's verdict is the native runner's (tier 2).
func VerdictLine(r Result, source string) (line string, ok bool) {
	if r.Machine != nil || r.form == formNone {
		return "", false
	}
	switch r.Status {
	case Passed:
		switch r.Evidence {
		case "evaluated":
			return "ok " + r.Name, true
		case "proved":
			return "ok " + r.Name + " (" + provedText(r.Cases) + lawclausesPinsText(r.pins) + ")", true
		case "vectors":
			return "ok " + r.Name + " (" + lawclausesRowsText(r.Cases) + ", " + r.overSource + ")", true
		case "tested":
			if r.Reason != "" {
				return "ok " + r.Name + " (tested: " + r.Reason + lawclausesPinsText(r.pins) + ")", true
			}
			text := strconv.Itoa(r.Cases) + " cases" + lawclausesPinsText(r.pins)
			if r.ExtraStaleCases > 0 {
				text += ", " + strconv.Itoa(r.ExtraStaleCases) + " extra case(s): digest changed"
			}
			return "ok " + r.Name + " (" + text + ")", true
		}
		return "", false
	case Refuted, Defect:
		// A refutation and a body defect are FAIL verdicts the run goes on
		// past. A defect raised while the package initialized has no
		// report this run decides (Message is empty): the native runner
		// stops before any obligation and the runtime reports it.
	default:
		// A skip, an incomplete run, a not-run obligation or a machine law
		// is not a verdict this run decides.
		return "", false
	}
	if r.Message == "" {
		return "", false
	}
	law := strings.HasPrefix(r.Name, "law ")
	var b strings.Builder
	b.WriteString("FAIL " + r.Name)
	// An over law's refuting row, then a refuting pin, are named before
	// the plan's own forms (verdict.ergo FormatVerdictLine).
	switch {
	case r.form == formVectors:
		b.WriteString(" (row " + strconv.Itoa(r.Case) + " of " + strconv.Itoa(r.TotalCases) + " of " + r.overTable)
		writeArguments(&b, r.Arguments)
		b.WriteString(")")
	case r.pinIdx > 0:
		b.WriteString(" (pin " + strconv.Itoa(r.pinIdx) + " of " + strconv.Itoa(r.pins))
		writeArguments(&b, r.Arguments)
		b.WriteString(")")
		// A pin draws nothing: its case is single, its replay seedless.
		r.form = formSingle
	}
	switch r.form {
	case formSingle:
	case formListed:
		b.WriteString(" (case " + strconv.Itoa(r.Case) + " of " + strconv.Itoa(r.TotalCases) + ", every value")
		writeArguments(&b, r.Arguments)
		b.WriteString(")")
	case formDrawn:
		if r.StoredCaseHit {
			if r.StoredStale {
				b.WriteString(" (case 0, extra case, digest changed")
			} else {
				b.WriteString(" (case 0, stored case")
			}
			writeArguments(&b, r.Arguments)
			if r.Drawn != nil {
				b.WriteString("; shrunk from")
				writeArguments(&b, r.Drawn)
			}
			b.WriteString(")")
			break
		}
		b.WriteString(" (case " + strconv.Itoa(r.Case) + " of " + strconv.Itoa(r.TotalCases) + ", seed " + strconv.FormatUint(r.Seed, 10) + ", size " + strconv.Itoa(r.Case/4))
		writeArguments(&b, r.Arguments)
		if r.Drawn != nil {
			b.WriteString("; shrunk from")
			writeArguments(&b, r.Drawn)
		}
		if source != "" && !law {
			b.WriteString("; replay: ergo test " + source + " --seed " + strconv.FormatUint(r.Seed, 10))
		}
		b.WriteString(")")
	}
	b.WriteString(": " + r.Message)
	if r.paste != "" && r.pinIdx == 0 {
		b.WriteString("\n\t" + r.paste)
	}
	if law {
		file := source
		if file == "" {
			file = nativeSite(r.Site)
			file = file[:strings.Index(file, ":")]
		}
		b.WriteString("\n\treplay: ergo test " + file + " --law " + r.title)
		if r.form == formDrawn || r.Schedule != 0 {
			b.WriteString(" --seed " + strconv.FormatUint(r.Seed, 10))
		}
		if r.Schedule != 0 {
			// The case ran tasks: its schedule is the evaluator's; the
			// compiled program's schedules are searched apart.
			b.WriteString("\n\tsearch the compiled program's schedules: ergo test " + file + " --law " + r.title + " --explore dfs")
		}
	}
	return b.String(), true
}

// Summary is the native test run of a package whose results are rep's
// Results, in the order the native runner prints them (Report.Results is:
// the tests in source order, then each law run, a law's bindings and
// contexts in order): its standard output, line by line (each verdict
// line, then "PASS (n tests)" or "FAIL (k of n tests)"), the line its
// runtime writes to standard error ("error: k of n tests failed", "" on a
// pass) and its exit status (2 when a defect happened, 1 when a test
// failed, else 0), byte for byte (TESTSPEED FT1).
//
// ok is false unless the evaluator decides every result (VerdictLine): a
// package with a skipped, incomplete or undecided obligation (a
// package-init defect included), a machine law, or no obligation at all,
// is the native runner's whole. A run that --law or --run selects is
// results' selected obligations; --skip-law and the other filters are the
// native runner's.
func Summary(results []Result, source string) (stdout []string, stderr string, exit int, ok bool) {
	if len(results) == 0 {
		return nil, "", 0, false
	}
	failed, defected := 0, false
	for _, r := range results {
		line, decided := VerdictLine(r, source)
		if !decided {
			return nil, "", 0, false
		}
		stdout = append(stdout, line)
		if r.Status != Passed {
			failed++
		}
		defected = defected || r.Status == Defect
	}
	n := strconv.Itoa(len(results))
	if failed > 0 {
		k := strconv.Itoa(failed)
		// A run in which a defect happened exits 2, a failed test 1.
		exit := 1
		if defected {
			exit = 2
		}
		return append(stdout, "FAIL ("+k+" of "+n+" tests)"), "error: " + k + " of " + n + " tests failed", exit, true
	}
	return append(stdout, "PASS ("+n+" tests)"), "", 0, true
}

// writeArguments writes ": a = 1, b = 2", nothing for no arguments.
func writeArguments(b *strings.Builder, args []Argument) {
	for i, a := range args {
		if i == 0 {
			b.WriteString(": ")
		} else {
			b.WriteString(", ")
		}
		b.WriteString(a.Name + " = " + a.Value)
	}
}

// provedText is a listed run's evidence as the native runner writes it.
func provedText(cases int) string {
	if cases == 1 {
		return "proved: 1 case"
	}
	return "proved: all " + strconv.Itoa(cases) + " cases"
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
