package lower

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/stage0/check"
	"github.com/cevr/ergo/internal/stage0/syntax"
)

// The cell writer property (wiretext.go). std json's Text enters every
// value position after setComma(false) and ends every run in setComma, so
// json reaches only part of the cell writer lowering. Each generated
// program declares its own cell writer: Tape, sealed in the program,
// whose one provider tape keeps the last key (mark) and the text, and
// whose laws are true by construction: RawJoins, MarkLast (mark is
// idempotent) and EchoMark (a mark then echo writes the mark). The
// provider's event bodies are drawn: an event ends in an idempotent mark
// or in a constant raw that is not idempotent, and drops its argument or
// writes it. Record types hold the drawn fields: scalars, Option, json's
// Optional and Nullable, lists and the records before them, so a codec
// function is entered in several states (keys) and runs end before arms.
// tapeProgram adds own, a type the program's tape writes itself
// (WireWrite, types.md Codecs 10; wirewrite.go), and own0, a record of an
// own and a list of them; main encodes it on Tape, and some values on
// json's Text too, which writes own by its structure. The program is
// lowered three ways: the default lowering with every law admitted (the
// engine under test; the laws are true), the reference (rewriteLowering
// "reference") and the Writer path (wireLowering "writer"). All three
// must print the same.

// tapeEvents are the drawn event bodies: each Writer event's name, its
// parameter and the bodies it may take ({} is the parameter's name, $ a
// tail drawn from tapeTails).
var tapeEvents = []struct {
	name, param string
	bodies      []string
}{
	{"Null", "", []string{`t.raw("n")$`}},
	{"Number", "s string", []string{`t.raw(s)$`}},
	{"Bool", "b bool", []string{`t.raw("b")$`, `t.raw("\(b)")$`}},
	{"Int", "n int64", []string{`t.raw("\(n)")$`, `t.raw("i")$`}},
	{"Uint", "n uint64", []string{`t.raw("\(n)")$`}},
	{"Float", "f float64", []string{`t.raw("f")$`}},
	{"String", "s string", []string{`if empty(s) { t.raw("e") } else { t.raw(s) }`, `t.raw(s)$`}},
	{"StringBytes", "b []byte", []string{`t.raw("y")$`}},
	{"BeginList", "n int", []string{`t.raw("[")$`, `t.echo(); t.raw("[")$`}},
	{"EndList", "", []string{`t.raw("]")$`}},
	// BeginObject ends in a constant raw, never idempotent, so a record
	// whose first field is optional ends a run before an arm.
	{"BeginObject", "n int", []string{`t.echo(); t.raw("{")`}},
	{"Tag", "name string", []string{`t.raw(name)$`, `t.raw("#")$`}},
	// Key ends in mark(k): the state a field's codec call starts in is
	// its key's, so one record type entered at two keys asks for two
	// entry states.
	{"Key", "k string", []string{`t.raw(k); t.mark(k)`}},
	{"EndObject", "", []string{`t.raw("}")$`}},
}

var tapeTails = []string{"", `; t.mark("")`}

// tapeSource is the Tape cell writer with drawn event bodies.
func tapeSource(rng *rand.Rand) string {
	var b strings.Builder
	b.WriteString(`import json

type Tape {
	..Writer,
	mut Written() string,
	mut raw(text string),
	mut mark(k string),
	mut echo(),

	law RawJoins(a string, b string) { raw(a); raw(b) } == { raw(a + b) },
	law MarkLast(a string, b string) { mark(a); mark(b) } == { mark(b) },
	law EchoMark(a string) { mark(a); echo() } == { mark(a); raw(a + "") },
}

type tape { last string, out string } implements Tape

func NewTape() Tape { tape{last: "", out: ""} }
func raw(t mut tape, s string) { t.out = t.out + s }
func mark(t mut tape, k string) { t.last = k }
func echo(t mut tape) { t.out = t.out + t.last }
func Written(t mut tape) string { t.out }
func empty(s string) bool { s == "" }
`)
	for _, e := range tapeEvents {
		body := e.bodies[rng.Intn(len(e.bodies))]
		body = strings.ReplaceAll(body, "$", tapeTails[rng.Intn(len(tapeTails))])
		params := "t mut tape"
		if e.param != "" {
			params += ", " + e.param
		}
		fmt.Fprintf(&b, "func %s(%s) { %s }\n", e.name, params, body)
	}
	return b.String()
}

// tapeField is a drawn field type: its Ergo type and a drawer of values.
type tapeField struct {
	typ   string
	value func(rng *rand.Rand, depth int) string
}

// tapeRecords draws record types r0, r1, ...; each field's type is a
// scalar, a wrapper, a list of leaf0 or an earlier record. Four fixed
// records come first: pair0 holds one record at two keys, lead0 starts
// with an optional field (an arm right after BeginObject's run), list0
// holds a list of records, null0 a Nullable[uint64].
func tapeRecords(rng *rand.Rand) (src string, kinds []tapeField) {
	str := func(rng *rand.Rand) string { return strconv.Quote([]string{"", "s", "q1", "key"}[rng.Intn(4)]) }
	scalars := []tapeField{
		{"int", func(rng *rand.Rand, _ int) string { return strconv.Itoa(rng.Intn(9)) }},
		{"bool", func(rng *rand.Rand, _ int) string { return []string{"true", "false"}[rng.Intn(2)] }},
		{"string", func(rng *rand.Rand, _ int) string { return str(rng) }},
		{"Option[int]", func(rng *rand.Rand, _ int) string {
			if rng.Intn(2) == 0 {
				return "None"
			}
			return "Some{Value: " + strconv.Itoa(rng.Intn(9)) + "}"
		}},
		{"json.Optional[int]", func(rng *rand.Rand, _ int) string {
			if rng.Intn(2) == 0 {
				return "json.Absent"
			}
			return "json.Present{Value: " + strconv.Itoa(rng.Intn(9)) + "}"
		}},
		{"json.Nullable[bool]", func(rng *rand.Rand, _ int) string {
			if rng.Intn(2) == 0 {
				return "json.Null"
			}
			return "json.NonNull{Value: true}"
		}},
		{"[]int", func(rng *rand.Rand, _ int) string {
			var xs []string
			for range rng.Intn(3) {
				xs = append(xs, strconv.Itoa(rng.Intn(9)))
			}
			return "[]int{" + strings.Join(xs, ", ") + "}"
		}},
	}
	var b strings.Builder
	record := func(name string, fields []tapeField) tapeField {
		b.WriteString("type " + name + " {")
		for i, f := range fields {
			if i > 0 {
				b.WriteString(",")
			}
			fmt.Fprintf(&b, " F%d %s", i, f.typ)
		}
		b.WriteString(" }\n")
		return tapeField{name, func(rng *rand.Rand, depth int) string {
			var parts []string
			for i, f := range fields {
				parts = append(parts, fmt.Sprintf("F%d: %s", i, f.value(rng, depth+1)))
			}
			return name + "{" + strings.Join(parts, ", ") + "}"
		}}
	}
	leaf := record("leaf0", []tapeField{scalars[0]})
	// A list of records: each element's codec call is in a loop, whose
	// state is unknown at its second element.
	leaves := tapeField{"[]leaf0", func(rng *rand.Rand, depth int) string {
		var xs []string
		for range rng.Intn(3) {
			xs = append(xs, leaf.value(rng, depth+1))
		}
		return "[]leaf0{" + strings.Join(xs, ", ") + "}"
	}}
	// Uint's body never unfolds, so a NonNull arm entered in a key's state
	// is a run the laws leave as it is, after its carried call.
	nullUint := tapeField{"json.Nullable[uint64]", func(rng *rand.Rand, _ int) string {
		if rng.Intn(3) == 0 {
			return "json.Null"
		}
		return "json.NonNull{Value: " + strconv.Itoa(rng.Intn(9)) + "}"
	}}
	kinds = append(kinds, record("pair0", []tapeField{leaf, leaf}), record("lead0", []tapeField{scalars[4], scalars[1]}), record("list0", []tapeField{leaves}), record("null0", []tapeField{nullUint}))
	known := append([]tapeField{leaf, leaves}, kinds...)
	for i := range 4 {
		var fields []tapeField
		for range 1 + rng.Intn(4) {
			if rng.Intn(3) == 0 {
				fields = append(fields, known[rng.Intn(len(known))])
			} else {
				fields = append(fields, scalars[rng.Intn(len(scalars))])
			}
		}
		r := record("r"+strconv.Itoa(i), fields)
		known = append(known, r)
		kinds = append(kinds, r)
	}
	return b.String(), kinds
}

// tapeProgram is the program of seed: the Tape, the records and a main
// that prints the text of drawn values, one Tape each.
func tapeProgram(seed int64) string {
	rng := rand.New(rand.NewSource(seed))
	src := tapeSource(rng)
	records, kinds := tapeRecords(rng)
	own := func(rng *rand.Rand) string { return "own{V: " + strconv.Itoa(rng.Intn(9)) + "}" }
	own0 := tapeField{"own0", func(rng *rand.Rand, _ int) string {
		var xs []string
		for range rng.Intn(3) {
			xs = append(xs, own(rng))
		}
		return "own0{F0: " + own(rng) + ", F1: []own{" + strings.Join(xs, ", ") + "}, F2: " + []string{"true", "false"}[rng.Intn(2)] + "}"
	}}
	kinds = append(kinds, own0)
	records += "type own { V int }\nfunc WireWrite(o own, t mut tape) { t.raw(\"<own \\(o.V)>\") }\ntype own0 { F0 own, F1 []own, F2 bool }\n"
	var b strings.Builder
	b.WriteString(src + "\n" + records + "\nfunc main() needs Console {\n")
	for i := range 12 {
		k := kinds[i%len(kinds)]
		fmt.Fprintf(&b, "\tlet t%d = NewTape()\n\tencode(%s, t%d)\n\tConsole.Println(\"%d \\(t%d.Written())\")\n", i, k.value(rng, 0), i, i, i)
	}
	// own0 on its Tape, and on json's Text, which writes own by its
	// structure.
	fmt.Fprintf(&b, "\tlet o = NewTape()\n\tencode(%s, o)\n\tConsole.Println(\"o \\(o.Written())\")\n", own0.value(rng, 0))
	for i := range 2 {
		fmt.Fprintf(&b, "\tlet j%d = json.NewText()\n\tencode(%s, j%d)\n\tConsole.Println(\"j%d \\(j%d.Written())\")\n", i, own0.value(rng, 0), i, i, i)
	}
	b.WriteString("}\n")
	return b.String()
}

// TestStdEvidenceAdmitsOnlyProvedCurrent: for every law of std json's
// provider, the std ledger's evidence admits the law exactly when its
// entry under the host's build is proved and its digest current; the entry made tested, or its
// digest changed, is refused (owner q115: only proved laws change code).
// The texts cannot show it: a tested law that is true writes the same
// text. Mutants wt-admit-tested, wt-admit-stale.
func TestStdEvidenceAdmitsOnlyProvedCurrent(t *testing.T) {
	const src = "import json\n\ntype X { A int }\n\nfunc main() needs Console {\n\tlet t = json.NewText()\n\tencode(X{A: 1}, t)\n\tConsole.Println(t.Written())\n}\n"
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatal(err)
	}
	pkg, diags := check.Check("main", []*syntax.File{file}, nil)
	if len(diags) > 0 {
		t.Fatal(diags)
	}
	var jsonPkg *check.Package
	for _, ty := range pkg.Info.Types {
		if n, ok := ty.(*check.Named); ok && n.Obj.Pkg != nil && n.Obj.Pkg.Path == "json" && n.Obj.Name == "Text" {
			jsonPkg = n.Obj.Pkg
		}
	}
	if jsonPkg == nil {
		t.Fatal("no json.Text in the checked program")
	}
	e := newShippedEvidence(jsonPkg)
	admitted, listed := 0, 0
	var build string
	for prov, rules := range newRewriter(jsonPkg, nil).rules {
		for _, r := range rules {
			law, provName := LedgerNames(nil).law(r.law), LedgerNames(nil).provider(prov)
			_, _, build = e.ledger.digest(ledgerKey(law, provName, "", ""), r.law, prov, "")
			key := ledgerKey(law, provName, "", build)
			entry, found := e.entries[key]
			if found {
				listed++
			}
			got, why := e.Admit(r.law, prov, RewriteInstance{})
			if want := found && entry.Verdict == "proved"; got != want {
				t.Fatalf("%s (%+v): admitted %v, want %v (%s)", key, entry, got, want, why)
			}
			if !got {
				continue
			}
			admitted++
			for _, bad := range []LedgerEntry{{Verdict: "tested", Digest: entry.Digest}, {Verdict: "proved", Digest: "h1:stale"}} {
				e.entries[key] = bad
				if ok, _ := e.Admit(r.law, prov, RewriteInstance{}); ok {
					t.Fatalf("%s: admitted with the entry %+v", key, bad)
				}
			}
			e.entries[key] = entry
		}
	}
	if listed == 0 {
		t.Skipf("the shipped ledger holds no law of json's provider under %s, the build this host makes: its entries are made on linux/amd64 (scripts/stdlaws)", build)
	}
	if admitted == 0 {
		t.Fatal("the std ledger admits no law of json's provider")
	}
}

// TestJSONCommaTestsCounted is the counted guard of two carries of
// cellEvents, whose output stays the same when they are dropped, so only
// the work shows them (batch-18 verify, "Test strength"): each case's
// encode runs one comma test (std json's text.sep), at its first value;
// every later comma is known where it is written. The case jobdraft holds
// a writer-free one-line block (an optional field's count) before its
// last key, where oneLineBlock keeps the state known; the case nest holds
// a record at a key, which cellEntryCall calls by its entry variant. The
// count is a counter the lowered sep writes to stderr (one line per call),
// not a time. Measured at 0142c37cb (pcount, instructions per encode of
// the LR3 receipts, 7 interleaved runs): without oneLineBlock JobDraft
// costs about 9 more (803-804 against 812-813); without cellEntryCall
// Value costs about 25 more (median 1899 against 1926), and Draft and View
// differ by less than their noise.
// Mutants wt-one-line-block, wt-entry-call.
//
// It builds Go because the count is of the lowered program's comma tests
// at run time; the reference interpreter runs Ergo, not the lowered Go.
func TestJSONCommaTestsCounted(t *testing.T) {
	needsBuild(t)
	defaultLoweringOnly(t)
	if !wireDirect() {
		t.Skip("the Writer path (wireLowering=writer) has no cell writer to count")
	}
	cases := []struct{ name, src, want string }{
		{"jobdraft", "type JobDraft { Name string, Priority json.Optional[int] }\n\nfunc main() needs Console {\n\tConsole.Println(json.Encode(json.Codec[JobDraft]{MaxBytes: 0, MaxDepth: 4}, JobDraft{Name: \"nightly\", Priority: json.Present{Value: 4}}))\n}\n", `{"name":"nightly","priority":4}`},
		{"nest", "type Leaf { A int }\ntype Nest { Name string, Inner Leaf }\n\nfunc main() needs Console {\n\tConsole.Println(json.Encode(json.Codec[Nest]{MaxBytes: 0, MaxDepth: 4}, Nest{Name: \"n\", Inner: Leaf{A: 1}}))\n}\n", `{"name":"n","inner":{"a":1}}`},
	}
	const sep = "func (t *text) sep() {\n"
	var progs []*lowered
	for _, c := range cases {
		o := lowerSource(c.name, "import json\n\n"+c.src, true)
		if o.err != nil || len(o.diags) > 0 || o.panicked != nil || len(o.refused) > 0 {
			t.Fatalf("%s does not lower: %v %v %v %v", c.name, o.err, o.diags, o.panicked, o.refused)
		}
		main := o.mainGo()
		if strings.Count(main, sep) != 1 {
			t.Fatalf("%s: the lowered Go has no one %q to count\n%s", c.name, sep, main)
		}
		for i, f := range o.files {
			if f.Path == "main.go" {
				o.files[i].Data = []byte(strings.Replace(main, sep, sep+"\tprintln(\"comma test\")\n", 1))
			}
		}
		progs = append(progs, o)
	}
	exes := buildAll(t, progs, true)
	if exes == nil {
		t.Fatal("no build")
	}
	for i, c := range cases {
		out, stderr, code := runExe(t, exes[c.name])
		if code != 0 || strings.TrimSpace(out) != c.want {
			t.Fatalf("%s prints %q (exit %d, %s), want %q", c.name, out, code, firstLines(stderr, 8), c.want)
		}
		if n := strings.Count(stderr, "comma test\n"); n != 1 {
			t.Errorf("%s: %d comma tests per encode, want 1 (the first value's); the others are known\nsource:\n%s\nGo:\n%s", c.name, n, c.src, progs[i].mainGo())
		}
	}
}

// TestCellWriterAgrees: a program's own cell writer encodes what the
// reference and the Writer path encode (wiretext.go). Mutants:
// lr3-w5 (a run's last call taken as idempotent), lr3-w7 (a codec
// function's entry variant used for another state) and wt-unused-arg (a
// dropped non-constant event argument left its Go variable unused).
// ERGO_CELL_WRITER_SEED replays a seed.
//
// It builds Go because the property compares the printed text of three
// lowerings of one program; the reference interpreter runs Ergo, not the
// lowered Go whose rewritten runs are under test.
func TestCellWriterAgrees(t *testing.T) {
	needsBuild(t)
	seed := int64(1)
	if s := os.Getenv("ERGO_CELL_WRITER_SEED"); s != "" {
		v, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		seed = v
	}
	src := tapeProgram(seed)
	replay := fmt.Sprintf("replay: ERGO_CELL_WRITER_SEED=%d go test -run TestCellWriterAgrees ./internal/stage0/lower", seed)
	file, err := syntax.Parse(src)
	if err != nil {
		t.Fatalf("seed %d: %v\n%s\n%s", seed, err, src, replay)
	}
	pkg, diags := check.Check("main", []*syntax.File{file}, nil)
	if len(diags) > 0 {
		t.Fatalf("seed %d: %v\n%s\n%s", seed, diags, src, replay)
	}
	u := Unit{Package: pkg, Files: []*syntax.File{file}, Sources: []Source{{Path: testSourcePath, Text: src}}, Rewrite: admitAll{}}
	savedRewrite, savedWire := rewriteLowering, wireLowering
	defer func() { rewriteLowering, wireLowering = savedRewrite, savedWire }()
	var progs []*lowered
	for _, mode := range []struct{ name, rewrite, encode string }{{"fast", savedRewrite, savedWire}, {"reference", "reference", savedWire}, {"writer", savedRewrite, "writer"}} {
		rewriteLowering, wireLowering = mode.rewrite, mode.encode
		files, err := Lower(u)
		if err != nil {
			t.Fatalf("seed %d: %s lowering: %v\n%s\n%s", seed, mode.name, err, src, replay)
		}
		progs = append(progs, &lowered{name: mode.name, src: src, file: file, pkg: pkg, files: files})
	}
	rewriteLowering, wireLowering = savedRewrite, savedWire
	exes := buildAll(t, progs, true)
	if exes == nil {
		t.Fatalf("seed %d: no build\n%s", seed, replay)
	}
	want, _, code := runExe(t, exes["reference"])
	if code != 0 {
		t.Fatalf("seed %d: the reference exits %d\n%s\n%s", seed, code, src, replay)
	}
	for _, name := range []string{"fast", "writer"} {
		got, stderr, code := runExe(t, exes[name])
		if got != want || code != 0 {
			t.Fatalf("seed %d: %s prints\n%s(exit %d, %s)\nthe reference\n%s\nsource:\n%s\n%s", seed, name, got, code, firstLines(stderr, 8), want, src, replay)
		}
	}
}
