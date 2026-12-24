package rpcgen_test

// The drawn contracts and the probe runner that this package's property
// tests share (TestRpcLoopbackAgrees, TestMcpArgumentsRoundTrip,
// TestLlmCallRoundTrip).

import (
	"bytes"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/proclimit"
)

// needsBuild marks a test that builds or runs a Go program: the fast tier
// (-short) skips it, the full tier runs it, as lower's needsBuild does.
func needsBuild(t testing.TB) {
	t.Helper()
	if testing.Short() {
		t.Skip("full tier: builds Go")
	}
}

// hasLine reports a line of out that is want, or want and " (…)".
func hasLine(out, want string) bool {
	for _, l := range strings.Split(out, "\n") {
		if l == want || strings.HasPrefix(l, want+" (") {
			return true
		}
	}
	return false
}

func sources(files map[string]string) string {
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, "--- %s\n%s", n, files[n])
	}
	return b.String()
}

func writeFile(t testing.TB, path, src string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
}

type outcome struct {
	stdout, stderr string
	code           int
}

// runOnce runs the program to its end under the memory bound.
func runOnce(t *testing.T, exe string, args ...string) outcome {
	t.Helper()
	n, err := proclimit.Limit(os.Environ(), proclimit.DefaultLimit)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = proclimit.Run(cmd, n)
	code := 0
	if err != nil {
		ee, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatalf("run %s: %v\n%s", exe, err, stderr.String())
		}
		code = ee.ExitCode()
	}
	return outcome{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// The generated program.

// ty is a type of a generated contract.
type ty struct {
	kind string // string int int64 bool float64 named slice map option record union
	// name is a defined type's, a record's or a union's name, in its
	// contract's package.
	name   string
	elem   *ty // a defined type's basic, a slice's, a Map's or an Option's element
	fields []field
	// variants are a union's records (a choice's have no fields).
	variants []*ty
}

// The unions every contract declares (AF2): Mode, a choice (variants with
// no fields: a choice flag), and Shape, a union one of whose variants
// holds Mode (a nested union: a JSON argument).
var (
	modeType  = &ty{kind: "union", name: "Mode", variants: []*ty{{kind: "record", name: "Fast"}, {kind: "record", name: "Slow"}, {kind: "record", name: "RunOnce"}}}
	shapeType = &ty{kind: "union", name: "Shape", variants: []*ty{{kind: "record", name: "Dot"}, {kind: "record", name: "Box", fields: []field{{"Side", &ty{kind: "int"}}, {"Mode", modeType}}}}}
	floatType = &ty{kind: "float64"}
	mapType   = &ty{kind: "map", elem: &ty{kind: "int"}}
)

type field struct {
	name string
	t    *ty
}

// src is the type in source; q qualifies a contract's own type ("c0.").
func (t *ty) src(q string) string {
	switch t.kind {
	case "named", "record", "union":
		return q + t.name
	case "slice":
		return "[]" + t.elem.src(q)
	case "map":
		return "Map[string, " + t.elem.src(q) + "]"
	case "option":
		return "Option[" + t.elem.src(q) + "]"
	case "jsonopt":
		return "json.Optional[" + t.elem.src(q) + "]"
	}
	return t.kind
}

// scalar reports a type with a text form: a basic or a type defined over
// one.
func (t *ty) scalar() bool {
	switch t.kind {
	case "string", "int", "int64", "bool", "named":
		return true
	}
	return false
}

type op struct {
	name   string
	params []field
	result *ty // nil: unit
	fails  []*ty
	// fail is the failure the provider answers, an index of fails, or -1
	// for its value; answer is the value or failure, in the contract's
	// source and in the probe's.
	fail         int
	answer, want string
	args         []string // the Request's fields, in the probe's source
}

type contract struct {
	i       int
	records []*ty
	fails   []*ty
	ops     []*op
}

func (c *contract) pkg() string { return fmt.Sprintf("c%d", c.i) }

type program struct {
	seed      uint64
	r         *rand.Rand
	contracts []*contract
	named     []*ty
	// optional lets a field be a json.Optional of a string, an int or a
	// slice of a plain string, int or bool (TestMcpArgumentsRoundTrip,
	// TestLlmCallRoundTrip).
	optional bool
}

var fieldNames = []string{"Name", "Count", "IsOn", "RetryAfterMs", "Tags", "Weights", "Extra", "Note", "UserID"}

// paramNames avoid the names ergo gen rpc's code uses for its locals.
var paramNames = []string{"key", "count", "label", "opts", "items", "flag", "userID"}

func newProgram(seed uint64) *program { return newProgramOf(seed, false) }

// newProgramOf is newProgram, with json.Optional fields when optional.
func newProgramOf(seed uint64, optional bool) *program {
	p := &program{seed: seed, r: rand.New(rand.NewPCG(seed, 0xc11)), optional: optional}
	for _, n := range [][2]string{{"Name", "string"}, {"Count", "int"}, {"Big", "int64"}, {"On", "bool"}} {
		p.named = append(p.named, &ty{kind: "named", name: n[0], elem: &ty{kind: n[1]}})
	}
	n := 1 + p.r.IntN(3)
	for i := 0; i < n; i++ {
		p.contracts = append(p.contracts, p.contract(i))
	}
	return p
}

func (p *program) basic() *ty {
	return &ty{kind: []string{"string", "int", "int64", "bool"}[p.r.IntN(4)]}
}

// scalarType is a basic or a type defined over one.
func (p *program) scalarType() *ty {
	if p.r.IntN(3) == 0 {
		return p.named[p.r.IntN(len(p.named))]
	}
	return p.basic()
}

// leaf is a field's type: a scalar, a slice or an Option of a basic, a
// record declared before (records lists them), or (AF2) a choice, a
// float, a Map or a nested union, which a record holding one takes as JSON.
func (p *program) leaf(records []*ty) *ty {
	switch k := p.r.IntN(12); {
	case k == 8:
		return modeType
	case k == 9:
		return floatType
	case k == 10:
		return mapType
	case k == 11:
		return shapeType
	case k == 0:
		return &ty{kind: "slice", elem: &ty{kind: []string{"string", "int", "bool"}[p.r.IntN(3)]}}
	case k == 1:
		return &ty{kind: "option", elem: &ty{kind: []string{"string", "int"}[p.r.IntN(2)]}}
	case k == 2 && len(records) > 0:
		return records[p.r.IntN(len(records))]
	case k == 3 && p.optional:
		if p.r.IntN(3) == 0 {
			return &ty{kind: "jsonopt", elem: &ty{kind: "slice", elem: &ty{kind: []string{"string", "int", "bool"}[p.r.IntN(3)]}}}
		}
		return &ty{kind: "jsonopt", elem: &ty{kind: []string{"string", "int"}[p.r.IntN(2)]}}
	}
	return p.scalarType()
}

func (p *program) fieldsOf(n int, records []*ty) []field {
	names := append([]string{}, fieldNames...)
	p.r.Shuffle(len(names), func(i, j int) { names[i], names[j] = names[j], names[i] })
	var fs []field
	for i := 0; i < n; i++ {
		fs = append(fs, field{name: names[i], t: p.leaf(records)})
	}
	return fs
}

func (p *program) contract(i int) *contract {
	c := &contract{i: i}
	if i == 0 {
		// The fixed shape every seed has: a bool flag, a nested record
		// and a positional int.
		leaf := &ty{kind: "record", name: "Leaf", fields: []field{{"On", &ty{kind: "bool"}}, {"Note", &ty{kind: "string"}}}}
		if p.optional {
			// A key that can be absent, every seed (ArgumentsFitTheSchema).
			leaf.fields = append(leaf.fields, field{"Extra", &ty{kind: "jsonopt", elem: &ty{kind: "string"}}})
		}
		deep := &ty{kind: "record", name: "Deep", fields: []field{{"Leaf", leaf}, {"Count", &ty{kind: "int"}}}}
		if p.optional {
			// An optional slice present-but-empty, every seed: reading it
			// as absent is a fault a draw hits only rarely.
			deep.fields = append(deep.fields, field{"Tags", &ty{kind: "jsonopt", elem: &ty{kind: "slice", elem: &ty{kind: "string"}}}})
		}
		mixedSub := &ty{kind: "record", name: "MixedSub", fields: []field{{"Tag", &ty{kind: "string"}}, {"Weights", mapType}}}
		mixed := &ty{kind: "record", name: "MixedIn", fields: []field{{"Label", &ty{kind: "string"}}, {"Counts", mapType}, {"Sub", mixedSub}}}
		if p.optional {
			mixed.fields = append(mixed.fields, field{"Flag", &ty{kind: "jsonopt", elem: &ty{kind: "bool"}}})
			mixed.fields = append(mixed.fields, field{"Tags", &ty{kind: "jsonopt", elem: &ty{kind: "slice", elem: &ty{kind: "string"}}}})
		}
		c.records = append(c.records, leaf, deep, mixedSub, mixed)
	}
	for k := 1 + p.r.IntN(3); k > 0; k-- {
		c.records = append(c.records, &ty{kind: "record", name: fmt.Sprintf("Rec%d", len(c.records)), fields: p.fieldsOf(p.r.IntN(4), c.records)})
	}
	for k := 0; k < 3; k++ {
		fs := p.fieldsOf(p.r.IntN(3), nil)
		for j := range fs {
			fs[j].t = p.basic()
		}
		c.fails = append(c.fails, &ty{kind: "record", name: fmt.Sprintf("Bad%d", k), fields: fs})
	}
	if i == 0 {
		c.ops = append(c.ops, &op{name: "Fixed", params: []field{{"label", &ty{kind: "string"}}, {"opts", c.records[1]}, {"count", &ty{kind: "int"}}}, result: &ty{kind: "int"}})
		// An operation whose provider always fails: Run's failure rule.
		c.ops = append(c.ops, &op{name: "Refuse", params: []field{{"key", &ty{kind: "string"}}}, fails: []*ty{c.fails[0]}})
		// The forms AF2 adds, every seed: a choice flag (-mode), and JSON
		// arguments for a nested union, a float and a Map.
		c.ops = append(c.ops, &op{name: "Pick", params: []field{{"mode", modeType}, {"shape", shapeType}, {"weight", floatType}, {"tags", mapType}}, result: &ty{kind: "int"}})
		// A last []string parameter: the remaining positional words, after
		// "--", so a word that starts with "-" and the empty list both
		// round-trip and Agrees carries them.
		c.ops = append(c.ops, &op{name: "Words", params: []field{{"key", &ty{kind: "string"}}, {"items", &ty{kind: "slice", elem: &ty{kind: "string"}}}}, result: &ty{kind: "int"}})
		if p.optional {
			// An operation whose only parameter is a record: its fields are
			// the tool's arguments.
			c.ops = append(c.ops, &op{name: "Flat", params: []field{{"opts", c.records[1]}}, result: &ty{kind: "int"}})
		}
		c.ops = append(c.ops, &op{name: "Mixed", params: []field{{"input", c.records[3]}}, result: &ty{kind: "int"}})
	}
	for k := 1 + p.r.IntN(3); k > 0; k-- {
		o := &op{name: fmt.Sprintf("C%dOp%d", i, len(c.ops))}
		names := append([]string{}, paramNames...)
		p.r.Shuffle(len(names), func(a, b int) { names[a], names[b] = names[b], names[a] })
		for j := p.r.IntN(4); j > 0; j-- {
			var t *ty
			switch k := p.r.IntN(6); {
			case k < 3:
				t = c.records[p.r.IntN(len(c.records))]
			case k == 3:
				t = []*ty{modeType, shapeType, floatType, mapType}[p.r.IntN(4)]
			default:
				t = p.scalarType()
			}
			o.params = append(o.params, field{name: names[j], t: t})
		}
		if p.r.IntN(4) > 0 {
			o.result = p.leaf(c.records)
		}
		perm := p.r.Perm(3)
		for _, f := range perm[:p.r.IntN(4)] {
			o.fails = append(o.fails, c.fails[f])
		}
		c.ops = append(c.ops, o)
	}
	q := c.pkg() + "."
	for _, o := range c.ops {
		o.fail = -1
		if o.name == "Refuse" || len(o.fails) > 0 && p.r.IntN(2) == 0 {
			o.fail = p.r.IntN(len(o.fails))
		}
		switch {
		case o.fail >= 0:
			o.answer, o.want = p.pair(o.fails[o.fail], q)
		case o.result != nil:
			o.answer, o.want = p.pair(o.result, q)
		}
		for _, prm := range o.params {
			o.args = append(o.args, fieldName(prm.name)+": "+p.lit(prm.t, q, 0))
		}
	}
	return c
}

func fieldName(param string) string { return strings.ToUpper(param[:1]) + param[1:] }

// pair is one value of t in the contract's source and in the probe's: a
// draw with a fixed seed of its own, so both texts are one value.
func (p *program) pair(t *ty, q string) (string, string) {
	s := p.r.Uint64()
	in := (&program{r: rand.New(rand.NewPCG(s, 1))}).lit(t, "", 0)
	out := (&program{r: rand.New(rand.NewPCG(s, 1))}).lit(t, q, 0)
	return in, out
}

// stringPool holds texts a command line could misread: a flag, "--", an
// "=", a help request, an empty text.
var stringPool = []string{"", "a", "key-1", "-x", "--", "-h", "--help", "a=b", "=", `q"uote`, "tab\there", "line\nbreak", "é", "日本"}

// lit is a value of t in source; q qualifies the contract's types.
func (p *program) lit(t *ty, q string, depth int) string {
	switch t.kind {
	case "int", "int64":
		return []string{"0", "1", "-1", "-42", "9007199254740993", "-9223372036854775807", strconv.Itoa(p.r.IntN(1000000) - 500000)}[p.r.IntN(7)]
	case "string":
		return strconv.Quote(stringPool[p.r.IntN(len(stringPool))])
	case "bool":
		return []string{"true", "false"}[p.r.IntN(2)]
	case "float64":
		return []string{"0.0", "1.5", "-0.25", "1000000.0", "3.0e-7"}[p.r.IntN(5)]
	case "map":
		var es []string
		for k := 0; k < p.r.IntN(3); k++ {
			es = append(es, fmt.Sprintf("%q: %s", fmt.Sprintf("k%d", k), p.lit(t.elem, q, depth+1)))
		}
		return t.src(q) + "{" + strings.Join(es, ", ") + "}"
	case "union":
		return p.lit(t.variants[p.r.IntN(len(t.variants))], q, depth)
	case "named":
		return p.lit(t.elem, q, depth)
	case "slice":
		var es []string
		for k := p.r.IntN(3); k > 0; k-- {
			es = append(es, p.lit(t.elem, q, depth+1))
		}
		return t.src(q) + "{" + strings.Join(es, ", ") + "}"
	case "option":
		if p.r.IntN(2) == 0 {
			return "None"
		}
		return "Some[" + t.elem.src(q) + "]{Value: " + p.lit(t.elem, q, depth+1) + "}"
	case "jsonopt":
		if p.r.IntN(2) == 0 {
			return "json.Absent"
		}
		return "json.Present[" + t.elem.src(q) + "]{Value: " + p.lit(t.elem, q, depth+1) + "}"
	case "record":
		if len(t.fields) == 0 {
			return q + t.name
		}
		var fs []string
		for _, f := range t.fields {
			fs = append(fs, f.name+": "+p.lit(f.t, q, depth+1))
		}
		return q + t.name + "{" + strings.Join(fs, ", ") + "}"
	}
	panic(t.kind)
}

func declFields(fs []field) string {
	var parts []string
	for _, f := range fs {
		parts = append(parts, f.name+" "+f.t.src(""))
	}
	return strings.Join(parts, ", ")
}

// files are the module's sources, by path: each contract's package (its
// types, its operation type Svc and the provider Ref). The caller adds its
// generated packages and its probe.
func (p *program) files() map[string]string {
	out := map[string]string{"ergo.mod": "module loop\n"}
	for _, c := range p.contracts {
		out[c.pkg()+"/contract.ergo"] = p.contractSource(c)
	}
	return out
}

func sig(o *op, first string) string {
	params := []string{}
	if first != "" {
		params = append(params, first)
	}
	for _, prm := range o.params {
		params = append(params, prm.name+" "+prm.t.src(""))
	}
	s := o.name + "(" + strings.Join(params, ", ") + ")"
	if o.result != nil {
		s += " " + o.result.src("")
	}
	if len(o.fails) > 0 {
		var fs []string
		for _, f := range o.fails {
			fs = append(fs, f.src(""))
		}
		s += " fails " + strings.Join(fs, " | ")
	}
	return s
}

func (p *program) contractSource(c *contract) string {
	var b strings.Builder
	fmt.Fprintf(&b, "// Package %s is a generated contract (seed %d) and a provider that\n// answers each operation with a fixed value or failure.\n\n", c.pkg(), p.seed)
	for _, n := range p.named {
		fmt.Fprintf(&b, "type %s %s\n", n.name, n.elem.kind)
	}
	for _, u := range []*ty{modeType, shapeType} {
		var vs []string
		for _, v := range u.variants {
			vs = append(vs, v.name+"{"+declFields(v.fields)+"}")
		}
		fmt.Fprintf(&b, "type %s = %s\n", u.name, strings.Join(vs, " | "))
	}
	for _, r := range c.records {
		fmt.Fprintf(&b, "type %s { %s }\n", r.name, declFields(r.fields))
	}
	for _, f := range c.fails {
		fmt.Fprintf(&b, "type %s { %s }\n", f.name, declFields(f.fields))
	}
	b.WriteString("\ntype Svc {\n")
	for _, o := range c.ops {
		fmt.Fprintf(&b, "\t%s,\n", sig(o, ""))
	}
	b.WriteString("}\n\ntype Ref {} implements Svc\n")
	for _, o := range c.ops {
		fmt.Fprintf(&b, "\nfunc %s {\n", sig(o, "r Ref"))
		switch {
		case o.fail >= 0:
			fmt.Fprintf(&b, "\treturn %s\n", o.answer)
		case o.result != nil:
			fmt.Fprintf(&b, "\t%s\n", o.answer)
		}
		b.WriteString("}\n")
	}
	out := b.String()
	if strings.Contains(out, "json.") {
		head, rest, _ := strings.Cut(out, "\n\n")
		out = head + "\n\nimport json\n\n" + rest
	}
	return out
}
