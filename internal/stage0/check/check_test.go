package check_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/fixtures"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// TestPreludeAndStdAreClean: the embedded prelude and the standard library
// are ordinary Ergo source checked by this checker, with no diagnostic.
func TestPreludeAndStdAreClean(t *testing.T) {
	if diags := check.PreludeDiagnostics(); len(diags) > 0 {
		t.Fatalf("prelude diagnostics: %v", diags)
	}
	pkg, err := check.Std.Import("timeout")
	if err != nil || pkg == nil {
		t.Fatalf("std timeout: %v", err)
	}
	if _, err := check.Std.Import("nosuch"); err == nil {
		t.Fatal("an unknown std package imported")
	}
}

// negativeSpans pins the code and the spanned text of each negative fixture
// (the unit-test mirror of the acceptance negatives, spec Work rules).
var negativeSpans = map[string][2]string{
	"argument-mismatch":                  {"S108", "\"x\""},
	"borrow-in-field":                    {"S108", "mut int64"},
	"capability-as-value":                {"S104", "Store"},
	"case-not-variant":                   {"S108", "C"},
	"catch-arm-not-in-row":               {"S108", "B"},
	"catch-not-total":                    {"S103", "catch"},
	"constant-overflow":                  {"S108", "300"},
	"constraint-unsatisfied":             {"S108", "same(xs, xs)"},
	"duplicate-function":                 {"S108", "helper"},
	"duplicate-context-entry":            {"S111", "Store"},
	"equality-mismatch":                  {"S108", "\"a\" == 1"},
	"error-method-on-error-type":         {"S108", "Error"},
	"error-as-value-exported":            {"S101", "v"},
	"error-row-non-struct":               {"S104", "Store"},
	"export-guard-machine-step":          {"S101", "try probe()"},
	"fallible-function-value":            {"S108", "boom"},
	"generic-row-parameter-instantiated": {"S101", "apply(fail)"},
	"interface-method-needs":             {"S108", "needs Other"},
	"interface-missing-method":           {"S108", "Mem"},
	"interface-wider-row":                {"S108", "Mem"},
	"keyed-literal-nondefaultable":       {"S108", "Box{Name: \"x\"}"},
	"literal-row-from-parameter-type":    {"S101", "try fail()"},
	"local-and-binding-one-frame":        {"S104", "Store"},
	"main-called":                        {"S113", "main()"},
	"main-parameter":                     {"S113", "(arg string)"},
	"main-value-result":                  {"S113", "string"},
	"missing-capability":                 {"S102", "Store.Get()"},
	"missing-return":                     {"S107", "}"},
	"parameter-kind-conflict":            {"S108", "E"},
	"partial-catch-rest":                 {"S101", "try fail() catch {"},
	"plus-on-bool":                       {"S108", "true + false"},
	"positional-literal-short":           {"S108", "P{1}"},
	"product-not-total":                  {"S103", "match"},
	"provider-method-needs":              {"S106", "Mem"},
	"provider-missing-method":            {"S106", "Mem"},
	"provider-wider-row":                 {"S106", "Mem"},
	"recursive-struct":                   {"S108", "Node"},
	"break-in-with-block":                {"S108", "break"},
	"return-mismatch":                    {"S108", "true"},
	"timeout-is-a-library-function":      {"S101", "timeout.After(1s) { \"ok\" }"},
	"try-infallible":                     {"S108", "try word()"},
	"type-argument-not-inferred":         {"S108", "zero()"},
	"type-switch-non-union":              {"S108", "Other"},
	"type-switch-not-total":              {"S103", "match"},
	"undeclared-error":                   {"S101", "try fail()"},
	"unhandled-argument":                 {"S105", "fail()"},
	"unhandled-condition":                {"S105", "check()"},
	"unhandled-define":                   {"S105", "fail()"},
	"union-variant-interface":            {"S108", "Store"},
	"unknown-field":                      {"S104", "Name"},
	"unknown-local":                      {"S104", "missing"},
	"unknown-selector":                   {"S104", "Total"},
	"unknown-type":                       {"S104", "Missing"},
	"unknown-context":                    {"S104", "Missing"},
	"unprovided-callee":                  {"S102", "read()"},
	"integer-literal-as-duration":        {"S108", "2"},
	"unused-expression":                  {"S110", "x"},
	"unused-local":                       {"S110", "x"},
	"unused-type-switch-binding":         {"S110", "v"},
	"needs-non-capability":               {"S104", "Order"},
	"var-mismatch":                       {"S108", "\"seven\""},
	"var-nondefaultable":                 {"S108", "c"},
	"context-constructor-is-37":          {"S109", "open"},
	"context-cycle":                      {"S108", "W"},
	"context-entry-non-capability":       {"S104", "Order"},
	"context-literal-outside-with":       {"S108", "context { Store: Mem }"},
	"aswritten-not-identity":             {"S108", "Twice"},
	"machine-expr-tuple-state":           {"S108", "(S, S)"},
	"machine-expr-computed-wrong-type":   {"S108", "id(stepT)"},
	"machine-expr-computed-fails":        {"S105", "ready()"},
}

// TestNegativeSpans: each negative fixture's one diagnostic has the pinned
// code and covers the pinned text, on its marked line.
func TestNegativeSpans(t *testing.T) {
	for name, want := range negativeSpans {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../../../conformance/check/reject", "negative", name+".ergo"))
			if err != nil {
				t.Fatal(err)
			}
			src := string(data)
			_, diags := check.CheckSource(src)
			if len(diags) != 1 {
				t.Fatalf("want one diagnostic, got %v", diags)
			}
			d := diags[0]
			got := src[d.Offset : d.Offset+d.Length]
			if d.Code != want[0] || got != want[1] {
				t.Fatalf("got %s covering %q, want %s covering %q", d.Code, got, want[0], want[1])
			}
			line := strings.Count(src[:d.Offset], "\n") + 1
			col := d.Offset - strings.LastIndexByte(src[:d.Offset], '\n')
			if d.Line != line || d.Column != col {
				t.Fatalf("position %d:%d, want %d:%d", d.Line, d.Column, line, col)
			}
		})
	}
}

// TestRegistry: the code table, docs/spec/diagnostics.md's code rows and
// rule headings, and the parser's code agree (spec D11).
func TestRegistry(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "spec", "diagnostics.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	row := regexp.MustCompile(`(?m)^\| (S\d{3})( \(designed\))? \|`)
	heading := regexp.MustCompile(`(?m)^### (S\d{3}): (.+)$`)
	docRows := map[string]string{}
	for _, m := range row.FindAllStringSubmatch(text, -1) {
		status := "implemented"
		if m[2] != "" {
			status = "designed"
		}
		docRows[m[1]] = status
	}
	anchors := map[string]string{}
	for _, m := range heading.FindAllStringSubmatch(text, -1) {
		anchors[m[1]] = strings.ToLower(m[1]) + "-" + strings.ReplaceAll(strings.ToLower(m[2]), " ", "-")
	}
	table := map[string]bool{}
	for _, c := range check.Codes {
		table[c.Code] = true
		if docRows[c.Code] != c.Status {
			t.Errorf("%s: table status %q, diagnostics.md %q", c.Code, c.Status, docRows[c.Code])
		}
		if anchors[c.Code] != c.Anchor {
			t.Errorf("%s: table anchor %q, diagnostics.md heading anchor %q", c.Code, c.Anchor, anchors[c.Code])
		}
	}
	for code := range docRows {
		if !table[code] {
			t.Errorf("diagnostics.md lists %s, which the code table lacks", code)
		}
	}
	if !check.Registered(syntax.CodeSyntax) {
		t.Errorf("the parser's code %s is not registered", syntax.CodeSyntax)
	}
}

// corpus returns every source the checker's tests and the fuzz seeds use:
// the fixture mirror, the acceptance rule fixtures copied into testdata/v1,
// the prototype's fixtures and the parser's corpus, as translated into the
// decided syntax (the frozen old .sketch copies no longer parse).
func corpus(t testing.TB) map[string]string {
	out := map[string]string{}
	for _, pattern := range []string{
		"../../../conformance/check/accept/check/fixtures/*/*.ergo",
		"../../../conformance/check/reject/negative/*.ergo",
		"../../../conformance/check/accept/check/v1/*.ergo",
		"../../../conformance/check/accept/stage0/*.ergo",
		"../../../conformance/check/probes/*.ergo",
		"../../../conformance/check/reject/*.ergo",
		"../../../conformance/check/syntax/corpus/*/*.ergo",
		"../../../conformance/check/syntax/corpus/*/*/*.ergo",
	} {
		files, _ := filepath.Glob(pattern)
		for _, f := range files {
			data, err := os.ReadFile(f)
			if err != nil {
				t.Fatal(err)
			}
			out[f] = string(data)
		}
	}
	return out
}

// TestDeterministic: checking one source twice gives the same diagnostics,
// in position order, each located and registered.
func TestDeterministic(t *testing.T) {
	sources := corpus(t)
	if len(sources) < 150 {
		t.Fatalf("corpus has %d sources", len(sources))
	}
	for name, src := range sources {
		_, a := check.CheckSource(src)
		_, b := check.CheckSource(src)
		if !reflect.DeepEqual(a, b) {
			t.Errorf("%s: two runs differ", name)
		}
		assertWellFormed(t, name, src, a)
	}
}

func assertWellFormed(t testing.TB, name, src string, diags []check.Diagnostic) {
	t.Helper()
	for i, d := range diags {
		if !check.Registered(d.Code) {
			t.Errorf("%s: unregistered code %s", name, d.Code)
		}
		if d.Offset < 0 || d.Length < 0 || d.Offset+d.Length > len(src) {
			t.Errorf("%s: span %d+%d outside the source", name, d.Offset, d.Length)
		}
		if d.Code != syntax.CodeSyntax && d.Line < 1 {
			t.Errorf("%s: unlocated diagnostic %v", name, d)
		}
		if i > 0 && diags[i-1].Offset > d.Offset {
			t.Errorf("%s: diagnostics out of order", name)
		}
	}
}

// FuzzCheck: no input panics the checker, its output is deterministic,
// located and registered, and an accepted program's Info is complete and
// final (spec Work rules; D-A4 invariants 1 and 2).
func FuzzCheck(f *testing.F) {
	for _, src := range corpus(f) {
		f.Add(src)
	}
	f.Add(contextShadowPrelude + `func f() int { let W = Tag{Text: "local"}; with W { 1 } }`)
	f.Add(contextShadowPrelude + `func f(W Tag) int { with ((W)) { 1 } }`)
	f.Add(valueContextHeader + "let W = Tag{Text: \"pkg\"}\nlet W = context { A: Quiet }\nfunc g() { with W { A.Use() } }\n")
	f.Add(valueContextHeader + "let W = context { A: Quiet }\nlet Tag{Text: W} = Tag{Text: \"pkg\"}\nfunc g() { with (W) { A.Use() } }\n")
	// The local-context and several-operand programs of
	// TestLocalContextRules (check-v1 E5, A2), from their one source.
	for _, r := range localRules() {
		f.Add(localPrelude + r.body)
	}
	// The top-level law programs of fixtures.LawTopCases (law-top A2), so
	// the declaration-order oracle meets a law and a test of one name.
	for _, c := range fixtures.LawTopCases {
		f.Add(c.Src)
	}
	f.Fuzz(func(t *testing.T, src string) {
		_, a := check.CheckSource(src)
		_, b := check.CheckSource(src)
		if !reflect.DeepEqual(a, b) {
			t.Fatalf("two runs differ")
		}
		assertWellFormed(t, "input", src, a)
		// Class H (round 16): the reference walk visits every body node and
		// resolves as typing does, and declaration order changes no verdict.
		if p := check.RefWalkProblems(src); len(p) > 0 {
			t.Fatalf("reference walk: %s", strings.Join(p, "; "))
		}
		if p := check.OrderProblems(src, 2); len(p) > 0 {
			t.Fatalf("declaration order: %s", p[0])
		}
		if gaps := check.InfoGaps(src); len(gaps) > 0 {
			t.Fatalf("Info of an accepted program:\n\t%s", strings.Join(gaps, "\n\t"))
		}
	})
}

// seedLawClauses names the seed TestLawClausesAreTypedByTheirLaw starts from.
const seedLawClauses = "ERGO_LAW_CLAUSES_SEED"

// TestLawClausesAreTypedByTheirLaw is the seeded property of types.md,
// Laws 16 and 17, on the Go checker; compiler/check/expr's laws
// PinIsTypedByItsLaw and OverIsTypedByItsLaw are the same rules on the
// Ergo checker, and the drawn headers are theirs. A pin case of m values
// of a law of n parameters is S108 at the case when m != n; a value of the
// wrong type gets, at the value, the message a call of a function of those
// parameters gives; a pin's names are the package's (the law's parameter
// is S104); a repeated case is S108 at the later one; a sometimes law and
// a law with no parameter take no pin. An over law takes one parameter, no
// pin, and a table that is a non-empty slice literal let of the
// parameter's type, with a non-empty source; each fault is one diagnostic
// with the Ergo checker's text at its word. A Go test because the Go
// checker is the subject: no Ergo program can call it. Mutants it alone
// catches (testdata/mutants.json): stage0-pin-arity-admitted,
// stage0-over-pin-admitted, stage0-decoder-drops-the-pins,
// stage0-decoder-drops-the-table.
func TestLawClausesAreTypedByTheirLaw(t *testing.T) {
	base := uint64(1)
	if v := os.Getenv(seedLawClauses); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			t.Fatalf("%s=%q: %v", seedLawClauses, v, err)
		}
		base = n
	}
	for seed := base; seed < base+300; seed++ {
		r := rand.New(rand.NewPCG(seed, 0x1a3c))
		var src, want, got string
		if r.IntN(2) == 0 {
			src, want = lawClausesPinCase(r)
		} else {
			src, want = lawClausesOverCase(r)
		}
		got = lawClausesDiags(src)
		if got != want {
			t.Fatalf("seed %d:\n--- source\n%s--- got\n%s\n--- want (the Ergo checker's rule)\n%s\nreplay: %s=%d go test -count=1 -run '^TestLawClausesAreTypedByTheirLaw$' ./internal/stage0/check", seed, src, got, want, seedLawClauses, seed)
		}
	}
}

const lawClausesHead = "type Pt { X int }\n\nlet seven = 7\n\nlet origin = Pt{X: 0}\n\n"

// lawClausesDiags is the Go checker's diagnostics of src, one per line,
// "OFFSET CODE MESSAGE".
func lawClausesDiags(src string) string {
	_, ds := check.CheckSource(src)
	var out []string
	for _, d := range ds {
		out = append(out, fmt.Sprintf("%d %s %s", d.Offset, d.Code, d.Message))
	}
	return strings.Join(out, "\n")
}

// lawClausesPinCase is a drawn pinned law (PinIsTypedByItsLaw's header,
// with a repeated case, a sometimes law and a law with no parameter
// beside it) and the diagnostics the rule gives it.
func lawClausesPinCase(r *rand.Rand) (string, string) {
	switch r.IntN(6) {
	case 0:
		src := lawClausesHead + "law L sometimes(p0 int) {\n\tp0 == p0\n} pin {\n\t(1),\n}\n"
		return src, fmt.Sprintf("%d S108 a sometimes law takes no pin: law L holds when one case holds, and a pin is a case it must hold for", strings.Index(src, "pin {"))
	case 1:
		src := lawClausesHead + "law L() {\n\ttrue\n} pin {\n\t(1),\n}\n"
		return src, fmt.Sprintf("%d S108 a law with no parameter takes no pin: law L has no case to fix", strings.Index(src, "pin {"))
	case 2:
		k := r.IntN(3) + 2
		var cases []string
		dup := r.IntN(k - 1)
		for i := 0; i < k-1; i++ {
			cases = append(cases, fmt.Sprintf("(%d)", 10+i))
		}
		cases = append(cases, fmt.Sprintf("( %d )", 10+dup))
		src := lawClausesHead + "law L(p0 int) {\n\tp0 == p0\n} pin {\n\t" + strings.Join(cases, ",\n\t") + ",\n}\n"
		return src, fmt.Sprintf("%d S108 pin %d of law L repeats pin %d", strings.LastIndex(src, "( "), k, dup+1)
	}
	n := r.IntN(4) + 1
	m := r.IntN(5) + 1
	w := r.IntN(m + 1)
	named, param := r.IntN(2) == 0, r.IntN(2) == 0
	var ps, vs []string
	for i := 0; i < n; i++ {
		typ := "int"
		if i%2 == 1 {
			typ = "Pt"
		}
		ps = append(ps, fmt.Sprintf("p%d %s", i, typ))
	}
	for i := 0; i < m; i++ {
		var v string
		switch {
		case i == w:
			v = "\"s\""
		case i == 0 && param && m == n && w == m:
			v = "p0"
		case i%2 == 0 && named:
			v = "seven"
		case i%2 == 0:
			v = strconv.Itoa(i + 1)
		case named:
			v = "origin"
		default:
			v = fmt.Sprintf("Pt{X: %d}", i)
		}
		vs = append(vs, v)
	}
	args := strings.Join(vs, ", ")
	src := lawClausesHead + "law L(" + strings.Join(ps, ", ") + ") {\n\tp0 == p0\n} pin {\n\t(" + args + "),\n}\n"
	caseAt := strings.LastIndex(src, "("+args+")")
	if m != n {
		values := "1 value"
		if m != 1 {
			values = fmt.Sprintf("%d values", m)
		}
		return src, fmt.Sprintf("%d S108 pin 1 of law L has %s; L takes %d", caseAt, values, n)
	}
	if w < m {
		call := lawClausesDiags(lawClausesHead + "func g(" + strings.Join(ps, ", ") + ") bool { true }\n\nfunc use() bool { g(" + args + ") }\n")
		return src, fmt.Sprintf("%d %s", caseAt+1+strings.Index(args, "\"s\""), call[strings.Index(call, " ")+1:])
	}
	if param {
		return src, fmt.Sprintf("%d S104 unknown name p0", caseAt+1)
	}
	return src, ""
}

// lawClausesOverCase is a drawn over law (OverIsTypedByItsLaw's faults)
// and the diagnostics the rule gives it.
func lawClausesOverCase(r *rand.Rand) (string, string) {
	fault := r.IntN(12)
	m := r.IntN(5) + 1
	two := r.IntN(2) == 0
	var rows []string
	for i := 0; i < m; i++ {
		rows = append(rows, fmt.Sprintf("Pt{X: %d}", i))
	}
	table := "let rows = []Pt{" + strings.Join(rows, ", ") + "}\n\n"
	switch fault {
	case 5:
		table = "let rows = []Pt{}\n\n"
	case 6:
		table = "let rows = []int{1}\n\n"
	case 7:
		table = "let base = []Pt{" + strings.Join(rows, ", ") + "}\n\nlet rows = base\n\n"
	case 8:
		table = "func rows() []Pt { []Pt{} }\n\n"
	}
	name, params, tname, source := "L", "v Pt", "rows", "\"RFC 1\""
	body := "{\n\tv.X == v.X\n}"
	switch fault {
	case 1:
		name = "L sometimes"
	case 2:
		// A rewrite whose left side calls a declared function: the Go
		// checker refuses { v } == { v } as no rewrite as well.
		table += "func same(v Pt) Pt { v }\n\n"
		body = "{ same(v) } == { v }"
	case 3:
		params = ""
		body = "{\n\ttrue\n}"
		if two {
			params = "v Pt, w int"
			body = "{\n\tv.X == w\n}"
		}
	case 4:
		body = "{\n\tv.X == v.X\n} pin {\n\t(origin),\n}"
	case 9:
		tname = "v"
	case 10:
		source = "\"\""
	case 11:
		source = "\"RFC \\(seven)\""
	}
	src := lawClausesHead + table + "law " + name + "(" + params + ") over " + tname + " source " + source + " " + body + "\n"
	over := strings.Index(src, " over ") + 1
	at := over + 5
	lit := strings.Index(src, " source ") + 8
	switch fault {
	case 1:
		return src, fmt.Sprintf("%d S108 a sometimes law takes no over clause: law L holds when one case holds, and an over law holds for every row of its table", over)
	case 2:
		return src, fmt.Sprintf("%d S108 a rewrite law takes no over clause: law L holds for every value of its parameters, not for the rows of a table", over)
	case 3:
		k := 0
		if two {
			k = 2
		}
		return src, fmt.Sprintf("%d S108 an over law takes one parameter, the row: law L takes %d", over, k)
	case 4:
		return src, fmt.Sprintf("%d S108 an over law takes no pin: law L runs every row of its table, so the case is a row", strings.LastIndex(src, " pin {")+1)
	case 5:
		return src, fmt.Sprintf("%d S108 the table rows of law L has no row: an over law runs every row, and an empty table decides nothing", at)
	case 6:
		return src, fmt.Sprintf("%d S108 cannot use []int as []Pt in the table of law L", at)
	case 7:
		return src, fmt.Sprintf("%d S108 the table rows of law L is not a slice literal: its rows are written in the let, []V{…}", at)
	case 8:
		return src, fmt.Sprintf("%d S108 the table rows of law L is not a let of this package", at)
	case 9:
		return src, fmt.Sprintf("%d S104 unknown name v", at)
	case 10:
		return src, fmt.Sprintf("%d S108 the source of law L is empty: say where its rows come from", lit)
	case 11:
		// An interpolated source is the parser's: the file does not parse.
		_, ds := check.CheckSource(src)
		if len(ds) == 1 && ds[0].Code == "S001" {
			return src, lawClausesDiags(src)
		}
		return src, "a parse error (S001)"
	}
	return src, ""
}
