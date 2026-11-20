package lower

import (
	"sort"
	"testing"

	"ergo.local/prototype/internal/lawledger"
	"ergo.local/prototype/internal/sketch/check"
	"ergo.local/prototype/internal/sketch/eval"
	"ergo.local/prototype/internal/sketch/stdlib"
	"ergo.local/prototype/internal/sketch/syntax"
)

// stdNumfmtLaws is the statement of each law of std numfmt, by ledger key.
var stdNumfmtLaws = map[string]string{
	"numfmt BytesIsTheUnit":         `BytesIsTheUnit(n uint64) { let mut ok = true for base in []uint64{1000, 1024} { let text = if base == 1000 { Bytes(n) } else { IBytes(n) } let parts = strings.Split(text, " ") let v = strconv.ParseFloat(parts[0]) catch { case _: return false } let mut unit = uint64(1) let mut e = 0 for _ in 0..6 { if n >= 10 && n/unit >= base { unit = unit * base e = e + 1 } } let units = if base == 1000 { []string{"B", "kB", "MB", "GB", "TB", "PB", "EB"} } else { []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} } let exact = float64(n) / float64(unit) ok = ok && len(parts) == 2 && parts[1] == units[e] && math.Abs(v-exact) <= 0.05+exact*1e-12 && (n == 0 || v > 0) } ok }`,
	"numfmt IntRoundTrips":          `IntRoundTrips(n int64, k int) { let s = specOf(k) let back = Parse(s, Int(s, n)) catch { case _: return false } decimal.Equal(back, decimal.FromInt(n)) }`,
	"numfmt GroupingKeepsDigits":    `GroupingKeepsDigits(n int64, x float64, places int) { let p = (places%6 + 6) % 6 let g = Spec{Group: ",", Point: ".", Fraction: p, Plus: false} let plain = Spec{Group: "", Point: ".", Fraction: p, Plus: false} strings.ReplaceAll(Int(Grouped(), n), ",", "") == Int(Plain(), n) && strings.ReplaceAll(Float(g, x), ",", "") == Float(plain, x) && Float(plain, x) == strconv.FormatFloat(x, 'f', p) }`,
	"numfmt DecimalRoundTrips":      `DecimalRoundTrips(units int64, scale int, k int, places int) { let d = try decimal.New(units, (scale%7 + 7) % 7) let s = specOf(k) let back = Parse(s, Decimal(s, d)) catch { case _: return false } let p = (places%5 + 5) % 5 let f = Spec{Group: s.Group, Point: s.Point, Fraction: p, Plus: s.Plus} let fixed = Parse(f, Decimal(f, d)) catch { case _: return false } let want = if decimal.Scale(d) > p { rounded(d, p) } else { d } decimal.Equal(back, d) && decimal.Scale(back) == decimal.Scale(d) && decimal.Equal(fixed, want) && decimal.Scale(fixed) == p }`,
	"numfmt ParseRefusesMisgrouped": `ParseRefusesMisgrouped(n int64) { let a = strconv.FormatInt((n%1000+1000)%1000, 10) let mut ok = true for t in []string{a + ",23", a + "1234,567", a + ",12,345", a + ",,234", a + ".", "+", "-", ",123", a + ",123,"} { ok = ok && refused(t) } ok }`,
}

// TestStdNumfmtLaws runs the laws of std numfmt in process: the package
// is checked from its embedded source as std checks it, and the evaluator
// runs each law; lawledger.Run holds that this runner restates exactly
// the ledger's numfmt laws and that each passed.
//
// Mutants it kills (internal/sketch/stdlib/testdata/mutants.json):
// sq3-group-head, sq3-parse-any-group, sq3-decimal-no-pad,
// sq3-bytes-unit-early.
func TestStdNumfmtLaws(t *testing.T) {
	sources, ok := stdlib.Package("numfmt")
	if !ok {
		t.Fatal("no std package numfmt")
	}
	names := make([]string, 0, len(sources))
	for name := range sources {
		names = append(names, name)
	}
	sort.Strings(names)
	var files []*syntax.File
	for _, name := range names {
		f, err := syntax.Parse(sources[name])
		if err != nil {
			t.Fatal(err)
		}
		f.Name = name
		files = append(files, f)
	}
	pkg, diags := check.StdFixture("numfmt", files)
	if len(diags) > 0 {
		t.Fatalf("check: %v", diags)
	}
	rep, err := eval.Run(pkg, eval.DefaultBudget())
	if err != nil {
		t.Fatal(err)
	}
	results := map[string]eval.Result{}
	for _, r := range rep.Results {
		results[r.Name] = r
	}
	laws := map[string]lawledger.Law{}
	for key, statement := range stdNumfmtLaws {
		name := "law " + key[len("numfmt "):]
		laws[key] = lawledger.Law{Statement: statement, Check: func(t *testing.T) {
			r, ok := results[name]
			if !ok {
				t.Fatalf("the evaluator ran no %s", name)
			}
			if r.Status != eval.Passed {
				t.Errorf("%s: %s: %s", name, r.Status, r.Reason)
			}
		}}
	}
	lawledger.Run(t, laws)
}
