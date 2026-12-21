package check_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
)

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
