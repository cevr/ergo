package sketchtest

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
)

// Literal programs (types.md, Text forms; DTF1): a seeded module of two
// packages whose values reach every row of the literal text table. The
// evaluator's properties (eval TestLiteralRoundTrips) and the IR lowering's
// (lower TestLiteralIRAgreesWithEval) read the same programs.
//
// The module is m: package kinds declares types another package prints
// qualified, and package app declares the rest and the values. Each value
// is drawn as a tree and written as source with spelling choices a literal
// never makes (a record's fields and a Map's entries in a shuffled order, a
// float in exponent form, a duration in nanoseconds), so a text that only
// echoed the source would fail the round trip.
//
// Each value of data is printed through kinds' generic functions too
// (DTF2): Show[T printable], Twice (a chain of two generic functions, the
// witness passed on), Pairs (two type parameters) and ShowSteps (a
// generic record of a type parameter). A type parameter's part is written
// as app, which binds it, writes its type; the rest as kinds does.

// LiteralModule is one seed's module.
type LiteralModule struct {
	Seed   uint64
	Values []LiteralValue
	// Rows are the rows of the text table its values reach.
	Rows map[string]bool
	r    *rand.Rand
}

// LiteralValue is one generated value: its type and two spellings of
// values of that type, A and B. B is A spelled another way half the time,
// so equal values are common. Marker is set when the type holds a value
// that is not data (a function, an operation value): no round trip, and no
// ==. Kinds names kinds' function that prints the value from kinds, or "".
type LiteralValue struct {
	Type   string
	A, B   string
	Marker bool
	Shows  bool // A holds a value that is not data: its text holds a marker
	Basic  bool
	Kinds  string
	// Generic is set when the value is also printed through kinds'
	// generic functions (PrintBody): a type with no marker and no where.
	Generic bool
	// Const is set when A is a constant whose type is its own default
	// (int, float64, string, bool, duration): PrintBody prints literal(A)
	// too, which the lowering folds at build (DTF3).
	Const bool
}

// LiteralKinds is package kinds: types app prints qualified, and a
// function per type that prints a value from kinds itself.
const LiteralKinds = `type KRec { A int, B string }

type KUnion = KOne{N int} | KNone{}

type KID int

type KBox[T] { V T }

func ShowRec(v KRec) string { literal(v) }

func ShowUnion(v KUnion) string { literal(v) }

func ShowID(v KID) string { literal(v) }

func ShowBox(v KBox[int]) string { literal(v) }

func Show[T printable](v T) string { literal(v) }

func Twice[T printable](v T) string { Show(v) }

func ShowAll[T printable](v T) string { "\(Show([]T{v})) \(ShowSteps([]Step[[]T]{Step[[]T]{From: []T{v}, To: []T{v}}}))" }

func Keyed[K printable comparable](a K, b K) string { literal(Map[K, int]{a: 1, b: 2}) }

func Pairs[K printable, V printable](k K, v V) string { "\(literal(k)) -> \(literal(v))" }

type Step[S] { From S, To S }

func ShowSteps[S printable](steps []Step[S]) string { literal(steps) }
`

// literalDecls are package app's declarations.
const literalDecls = `import m/kinds

type Point { X int, Y int }

type Rec { name string, At Point, Tag kinds.KID }

type Empty {}

type Shape = Dot{At Point} | Line{From Point, To Point} | Blank{}

type Level = Low{} | Mid{} | High{}

type Tree = Leaf{} | Node{Kids []Tree}

type Celsius float64

type IDs []int

type Pair (int, string)

type Bag Map[string, int]

type Port int where 1 <= it && it <= 65535

type Box[T] { V T }

type Hook { Name string, Run func(n int) int }

type Store {
	Get() string,
}

type Mem {} implements Store

func Get(_ Mem) string {
	"m"
}

type Holder { S Store }
`

// GenerateLiteral is the module of seed: n values.
func GenerateLiteral(seed uint64, n int) *LiteralModule {
	m := &LiteralModule{Seed: seed, Rows: map[string]bool{}, r: rand.New(rand.NewPCG(seed, 0xd7f1))}
	for range n {
		t := m.typ(0)
		a := m.value(t, 0)
		b := a
		if m.r.IntN(2) == 0 {
			b = m.value(t, 0)
		}
		v := LiteralValue{Type: t.spell, A: m.write(a), B: m.write(b), Marker: t.marker(), Shows: a.marker(), Basic: t.kind == "basic" || t.under != nil && t.under.kind == "basic"}
		v.Generic = !v.Marker && !t.refined
		switch t.spell {
		case "int", "float64", "string", "bool", "duration":
			v.Const = true
			m.Rows["a constant"] = true
		}
		if v.Generic {
			m.Rows["through a type parameter"] = true
			if v.Basic {
				m.Rows["a Map keyed by a type parameter"] = true
			}
		}
		switch t.spell {
		case "kinds.KRec":
			v.Kinds = "ShowRec"
		case "kinds.KUnion":
			v.Kinds = "ShowUnion"
		case "kinds.KID":
			v.Kinds = "ShowID"
		case "kinds.KBox[int]":
			v.Kinds = "ShowBox"
		}
		if v.Kinds != "" {
			m.Rows["asked by its own package"] = true
		}
		m.Values = append(m.Values, v)
	}
	return m
}

// Files is the module: ergo.mod, kinds and app with body as main's body.
func (m *LiteralModule) Files(body string) map[string]string {
	return map[string]string{
		"ergo.mod":         "module m\n",
		"kinds/kinds.ergo": LiteralKinds,
		"app/main.ergo":    literalDecls + "\nfunc main() needs Console {\n" + body + "}\n",
	}
}

// PrintBody is main's body that prints, per value, literal(A), then
// "\(A)": for a type that is not basic, the literal again, then
// "<\(A) \(i) \(A)>" with i the value's index; for a basic
// type, its plain text, quoted by literal so a string's newline stays on
// its line. Then, for a kinds type, kinds' text. Then, for a Const value,
// literal(A) of the constant itself. Then, for a Generic
// value, kinds.Show(A), kinds.Twice(A), kinds.Pairs(A, 1) and
// kinds.ShowSteps of one Step from A to A, then kinds.ShowAll(A), Show of
// []T{A} inside a generic function, and ShowSteps of a Step of []T,
// and for a basic type
// kinds.Keyed(A, B), a Map keyed by a type parameter.
func (m *LiteralModule) PrintBody() string {
	var b strings.Builder
	for i, v := range m.Values {
		fmt.Fprintf(&b, "\tlet v%d %s = %s\n\tConsole.Println(literal(v%d))\n", i, v.Type, v.A, i)
		if v.Basic {
			fmt.Fprintf(&b, "\tConsole.Println(literal(\"\\(v%d)\"))\n", i)
		} else {
			fmt.Fprintf(&b, "\tConsole.Println(\"\\(v%d)\")\n", i)
			fmt.Fprintf(&b, "\tConsole.Println(\"<\\(v%d) \\(%d) \\(v%d)>\")\n", i, i, i)
		}
		if v.Kinds != "" {
			fmt.Fprintf(&b, "\tConsole.Println(kinds.%s(v%d))\n", v.Kinds, i)
		}
		if v.Const {
			fmt.Fprintf(&b, "\tConsole.Println(literal(%s))\n", v.A)
		}
		if v.Generic {
			fmt.Fprintf(&b, "\tConsole.Println(kinds.Show(v%d))\n\tConsole.Println(kinds.Twice(v%d))\n\tConsole.Println(kinds.Pairs(v%d, 1))\n", i, i, i)
			fmt.Fprintf(&b, "\tConsole.Println(kinds.ShowSteps([]kinds.Step[%s]{kinds.Step[%s]{From: v%d, To: v%d}}))\n", v.Type, v.Type, i, i)
			fmt.Fprintf(&b, "\tConsole.Println(kinds.ShowAll(v%d))\n", i)
			if v.Basic {
				fmt.Fprintf(&b, "\tlet k%d %s = %s\n\tConsole.Println(kinds.Keyed(v%d, k%d))\n", i, v.Type, v.B, i, i)
			}
		}
	}
	return b.String()
}

// PrintLines is the number of lines PrintBody's main prints for value i.
func (v LiteralValue) PrintLines() int {
	n := 2
	if !v.Basic {
		n++
	}
	if v.Kinds != "" {
		n++
	}
	if v.Const {
		n++
	}
	if v.Generic {
		n += 5
		if v.Basic {
			n++
		}
	}
	return n
}

// LiteralProgram is one module that prints what each module of ms prints
// (PrintBody), each in a function of its own after a line "seed N", so
// one build runs every seed. The modules share kinds and app's
// declarations; only main's body differs.
func LiteralProgram(ms []*LiteralModule) map[string]string {
	var b strings.Builder
	var calls strings.Builder
	for _, m := range ms {
		fmt.Fprintf(&b, "\nfunc seed%d() needs Console {\n%s}\n", m.Seed, m.PrintBody())
		fmt.Fprintf(&calls, "\tConsole.Println(\"seed %d\")\n\tseed%d()\n", m.Seed, m.Seed)
	}
	return map[string]string{
		"ergo.mod":         "module m\n",
		"kinds/kinds.ergo": LiteralKinds,
		"app/main.ergo":    literalDecls + b.String() + "\nfunc main() needs Console {\n" + calls.String() + "}\n",
	}
}

// LawBody is main's body that checks the laws on texts, the evaluator's
// literal of each value (PrintBody's first line): per value with no
// marker, `w == A` for w the text read back (LiteralRoundTrips), then
// `(A == B) == (literal(A) == literal(B))` (LiteralIsCanonical). Every
// line it prints is true.
func (m *LiteralModule) LawBody(texts []string) string {
	var b strings.Builder
	for i, v := range m.Values {
		if v.Marker {
			continue
		}
		fmt.Fprintf(&b, "\tlet a%d %s = %s\n\tlet w%d %s = %s\n\tConsole.Println(\"\\(w%d == a%d)\")\n", i, v.Type, v.A, i, v.Type, texts[i], i, i)
		fmt.Fprintf(&b, "\tlet b%d %s = %s\n\tConsole.Println(\"\\((a%d == b%d) == (literal(a%d) == literal(b%d)))\")\n", i, v.Type, v.B, i, i, i, i)
	}
	return b.String()
}

// ltype is a generated type: its spelling in app and its shape.
type ltype struct {
	spell    string
	kind     string // basic, record, union, slice, array, tuple, map, conv, option, func, op
	basic    string // a basic type's name
	fields   []lfield
	variants []*ltype // a union's variant records
	elem     *ltype   // slice, array, option, map value
	key      *ltype   // map key
	elems    []*ltype // tuple
	n        int      // array length
	under    *ltype   // conv: the type it is defined over
	refined  bool
	tree     bool // Tree's Node: kids are Trees
}

type lfield struct {
	name string
	t    *ltype
}

func (t *ltype) marker() bool {
	if t.tree {
		return false // a Node holds Trees, which hold no marker
	}
	switch t.kind {
	case "func", "op":
		return true
	}
	for _, f := range t.fields {
		if f.t.marker() {
			return true
		}
	}
	for _, v := range t.variants {
		if v.marker() {
			return true
		}
	}
	for _, e := range t.elems {
		if e.marker() {
			return true
		}
	}
	for _, x := range []*ltype{t.elem, t.key, t.under} {
		if x != nil && x.marker() {
			return true
		}
	}
	return false
}

var literalBasics = []string{"bool", "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64", "string", "duration", "byte", "rune"}

func basicT(name string) *ltype { return &ltype{spell: name, kind: "basic", basic: name} }

func record(spell string, fs ...lfield) *ltype {
	return &ltype{spell: spell, kind: "record", fields: fs}
}

var (
	pointT = record("Point", lfield{"X", basicT("int")}, lfield{"Y", basicT("int")})
	kidT   = &ltype{spell: "kinds.KID", kind: "conv", under: basicT("int")}
	krecT  = record("kinds.KRec", lfield{"A", basicT("int")}, lfield{"B", basicT("string")})
)

// typ draws a type; depth bounds nesting.
func (m *LiteralModule) typ(depth int) *ltype {
	r := m.r
	if depth >= 3 || r.IntN(4) == 0 {
		return basicT(literalBasics[r.IntN(len(literalBasics))])
	}
	switch r.IntN(20) {
	case 0:
		return pointT
	case 19:
		return &ltype{spell: "Level", kind: "union", variants: []*ltype{record("Low"), record("Mid"), record("High")}}
	case 1:
		return record("Rec", lfield{"name", basicT("string")}, lfield{"At", pointT}, lfield{"Tag", kidT})
	case 2:
		return record("Empty")
	case 3:
		return &ltype{spell: "Shape", kind: "union", variants: []*ltype{
			record("Dot", lfield{"At", pointT}),
			record("Line", lfield{"From", pointT}, lfield{"To", pointT}),
			record("Blank"),
		}}
	case 4:
		node := record("Node")
		tree := &ltype{spell: "Tree", kind: "union", variants: []*ltype{record("Leaf"), node}}
		node.fields = []lfield{{"Kids", &ltype{spell: "[]Tree", kind: "slice", elem: tree}}}
		node.tree = true
		return tree
	case 5:
		switch r.IntN(5) {
		case 0:
			return &ltype{spell: "Celsius", kind: "conv", under: basicT("float64")}
		case 1:
			return &ltype{spell: "IDs", kind: "conv", under: &ltype{spell: "[]int", kind: "slice", elem: basicT("int")}}
		case 2:
			return &ltype{spell: "Pair", kind: "conv", under: &ltype{spell: "(int, string)", kind: "tuple", elems: []*ltype{basicT("int"), basicT("string")}}}
		case 3:
			return &ltype{spell: "Bag", kind: "conv", under: &ltype{spell: "Map[string, int]", kind: "map", key: basicT("string"), elem: basicT("int")}}
		}
		return &ltype{spell: "Port", kind: "conv", under: basicT("int"), refined: true}
	case 6:
		e := m.typ(depth + 1)
		return record("Box["+e.spell+"]", lfield{"V", e})
	case 7:
		return krecT
	case 8:
		return &ltype{spell: "kinds.KUnion", kind: "union", variants: []*ltype{record("kinds.KOne", lfield{"N", basicT("int")}), record("kinds.KNone")}}
	case 9:
		return kidT
	case 10:
		if r.IntN(2) == 0 {
			return record("kinds.KBox[int]", lfield{"V", basicT("int")})
		}
		e := m.typ(depth + 1)
		return record("kinds.KBox["+e.spell+"]", lfield{"V", e})
	case 11:
		e := m.typ(depth + 1)
		return &ltype{spell: "Option[" + e.spell + "]", kind: "union", variants: []*ltype{record("Some["+e.spell+"]", lfield{"Value", e}), record("None")}}
	case 12, 13:
		e := m.typ(depth + 1)
		return &ltype{spell: "[]" + e.spell, kind: "slice", elem: e}
	case 14:
		e := m.typ(depth + 1)
		n := 1 + r.IntN(3)
		return &ltype{spell: "[" + strconv.Itoa(n) + "]" + e.spell, kind: "array", elem: e, n: n}
	case 15:
		a, b := m.typ(depth+1), m.typ(depth+1)
		return &ltype{spell: "(" + a.spell + ", " + b.spell + ")", kind: "tuple", elems: []*ltype{a, b}}
	case 16, 17:
		var k *ltype
		switch r.IntN(5) {
		case 0:
			k = basicT("string")
		case 1:
			k = basicT("int")
		case 2:
			k = kidT
		case 3:
			k = pointT
		default:
			k = basicT("bool")
		}
		e := m.typ(depth + 1)
		return &ltype{spell: "Map[" + k.spell + ", " + e.spell + "]", kind: "map", key: k, elem: e}
	}
	if r.IntN(2) == 0 {
		return record("Hook", lfield{"Name", basicT("string")}, lfield{"Run", &ltype{spell: "func(n int) int", kind: "func"}})
	}
	return record("Holder", lfield{"S", &ltype{spell: "Store", kind: "op"}})
}

// lvalue is a generated value: its type and parts. A basic value is its
// canonical constant text; a record's fields, a union's variant (one
// record), a slice's, an array's or a tuple's elements, a Map's keys and
// values, in their order.
type lvalue struct {
	t    *ltype
	text string
	kids []*lvalue
	vals []*lvalue // a Map's values
}

var (
	literalInts    = []int64{0, 1, 2, -3, 7, 127, -128, 1000, 255}
	literalFloats  = []float64{0, 2, 21.5, 0.1, -2.5, 1e21, 1.5e-7, 123456789, 0.5}
	literalStrings = []string{"", "a", "b", "a\nb", "\\(c)", "\"q\"", "é", "\t", "\x00"}
	literalDurs    = []int64{0, 1500e6, 90e9, 3600e9, 1e3, 7, -2e9, 60e9}
)

// marker reports a part of v that is not data.
func (v *lvalue) marker() bool {
	if v.t.kind == "func" || v.t.kind == "op" {
		return true
	}
	if v.t.kind == "record" {
		for _, f := range v.t.fields {
			if f.t.kind == "func" || f.t.kind == "op" {
				return true
			}
		}
	}
	for _, k := range append(append([]*lvalue{}, v.kids...), v.vals...) {
		if k.marker() {
			return true
		}
	}
	return false
}

// value draws a value of t.
func (m *LiteralModule) value(t *ltype, depth int) *lvalue {
	r := m.r
	v := &lvalue{t: t}
	switch t.kind {
	case "basic":
		m.Rows[basicRow(t.basic)] = true
		v.text = m.basicValue(t.basic)
	case "record":
		if len(t.fields) == 0 {
			m.Rows["a record with no fields"] = true
		} else {
			m.Rows["a record"] = true
		}
		if strings.Contains(t.spell, "[") {
			m.Rows["a generic instance"] = true
		}
		if strings.HasPrefix(t.spell, "kinds.") {
			m.Rows["a type of another package"] = true
		}
		for _, f := range t.fields {
			if t.tree {
				// A Node's kids: fewer, shallower, so the tree ends.
				kids := &lvalue{t: f.t}
				for range r.IntN(3 - min(depth, 2)) {
					kids.kids = append(kids.kids, m.value(f.t.elem, depth+1))
				}
				v.kids = append(v.kids, kids)
				m.Rows["a recursive type"] = true
				continue
			}
			v.kids = append(v.kids, m.value(f.t, depth+1))
		}
	case "union":
		m.Rows["a union"] = true
		table := true
		for _, vt := range t.variants {
			table = table && len(vt.fields) == 0
		}
		if table {
			m.Rows["a union whose variants have no fields"] = true
		}
		i := r.IntN(len(t.variants))
		if depth >= 3 {
			i = 0 // a Tree's Leaf
		}
		v.kids = []*lvalue{m.value(t.variants[i], depth+1)}
	case "slice", "array":
		n := t.n
		if t.kind == "slice" {
			n = r.IntN(3)
			m.Rows["a slice"] = true
		} else {
			m.Rows["an array"] = true
		}
		for range n {
			v.kids = append(v.kids, m.value(t.elem, depth+1))
		}
	case "tuple":
		m.Rows["a tuple"] = true
		for _, e := range t.elems {
			v.kids = append(v.kids, m.value(e, depth+1))
		}
	case "map":
		if t.key.kind == "basic" && t.key.basic != "bool" {
			m.Rows["a Map with a basic key"] = true
		} else {
			m.Rows["a Map with a key sorted by its text"] = true
		}
		seen := map[string]bool{}
		for range r.IntN(4) {
			k := m.value(t.key, depth+1)
			key := m.canon(k)
			if seen[key] {
				continue
			}
			seen[key] = true
			v.kids = append(v.kids, k)
			v.vals = append(v.vals, m.value(t.elem, depth+1))
		}
	case "conv":
		switch {
		case t.refined:
			m.Rows["a refined type"] = true
			v.text = strconv.Itoa(1 + r.IntN(65535))
			return v
		case t.under.kind == "basic":
			m.Rows["a type defined over a basic type"] = true
		default:
			m.Rows["a type defined over "+t.under.kind] = true
		}
		v.kids = []*lvalue{m.value(t.under, depth+1)}
	case "func":
		m.Rows["a function: <func>"] = true
	case "op":
		m.Rows["an operation value: <T>"] = true
	}
	return v
}

func basicRow(name string) string {
	switch name {
	case "bool", "string", "duration":
		return name
	case "float32", "float64":
		return "a float"
	}
	return "an integer"
}

// basicValue draws a basic value's canonical constant text.
func (m *LiteralModule) basicValue(name string) string {
	r := m.r
	switch name {
	case "bool":
		return strconv.FormatBool(r.IntN(2) == 0)
	case "string":
		return strconv.Quote(literalStrings[r.IntN(len(literalStrings))])
	case "duration":
		if r.IntN(10) == 0 {
			return "-9223372036854775807ns - 1ns"
		}
		return strconv.FormatInt(literalDurs[r.IntN(len(literalDurs))], 10) + "ns"
	case "float32", "float64":
		f := literalFloats[r.IntN(len(literalFloats))]
		return strconv.FormatFloat(f, 'g', -1, 64)
	}
	n := literalInts[r.IntN(len(literalInts))]
	switch name {
	case "int8":
		n = max(min(n, 127), -128)
	case "uint", "uint8", "uint16", "uint32", "uint64", "byte":
		n = max(n, 0)
		if name == "uint8" || name == "byte" {
			n = min(n, 255)
		}
	}
	if name == "int64" && r.IntN(8) == 0 {
		return "-9223372036854775807 - 1"
	}
	return strconv.FormatInt(n, 10)
}

// canon is v written with no spelling choice: Map keys are equal exactly
// when their canon is.
func (m *LiteralModule) canon(v *lvalue) string { return m.spell(v, false) }

// write is v as source with the spelling choices drawn.
func (m *LiteralModule) write(v *lvalue) string { return m.spell(v, true) }

func (m *LiteralModule) spell(v *lvalue, vary bool) string {
	r := m.r
	t := v.t
	list := func(xs []*lvalue) []string {
		out := make([]string, len(xs))
		for i, x := range xs {
			out[i] = m.spell(x, vary)
		}
		return out
	}
	switch t.kind {
	case "basic":
		if !vary {
			return v.text
		}
		switch t.basic {
		case "float32", "float64":
			if f, err := strconv.ParseFloat(v.text, 64); err == nil && r.IntN(2) == 0 {
				return strconv.FormatFloat(f, 'e', -1, 64)
			}
		case "duration":
			if n, err := strconv.ParseInt(strings.TrimSuffix(v.text, "ns"), 10, 64); err == nil && n%1e6 == 0 && n != 0 && r.IntN(2) == 0 {
				return strconv.FormatInt(n/1e6, 10) + "ms"
			}
		}
		return v.text
	case "record":
		if len(t.fields) == 0 {
			return t.spell
		}
		parts := make([]string, len(t.fields))
		for i, f := range t.fields {
			switch f.t.kind {
			case "func":
				parts[i] = f.name + ": func(n int) int { n }"
			case "op":
				parts[i] = f.name + ": Mem"
			default:
				if t.tree {
					parts[i] = f.name + ": []Tree{" + strings.Join(list(v.kids[i].kids), ", ") + "}"
					continue
				}
				parts[i] = f.name + ": " + m.spell(v.kids[i], vary)
			}
		}
		if vary {
			r.Shuffle(len(parts), func(i, j int) { parts[i], parts[j] = parts[j], parts[i] })
		}
		return t.spell + "{" + strings.Join(parts, ", ") + "}"
	case "union":
		return m.spell(v.kids[0], vary)
	case "slice", "array":
		return t.spell + "{" + strings.Join(list(v.kids), ", ") + "}"
	case "tuple":
		return "(" + strings.Join(list(v.kids), ", ") + ")"
	case "map":
		parts := make([]string, len(v.kids))
		for i := range v.kids {
			parts[i] = m.spell(v.kids[i], vary) + ": " + m.spell(v.vals[i], vary)
		}
		if vary {
			r.Shuffle(len(parts), func(i, j int) { parts[i], parts[j] = parts[j], parts[i] })
		} else {
			slices.Sort(parts)
		}
		return t.spell + "{" + strings.Join(parts, ", ") + "}"
	case "conv":
		if t.refined {
			return t.spell + "(" + v.text + ")"
		}
		return t.spell + "(" + m.spell(v.kids[0], vary) + ")"
	}
	panic("sketchtest: a literal value of kind " + t.kind)
}

// LiteralRows are the rows of the text table GenerateLiteral reaches
// (types.md, Text forms): a property over many seeds reaches each.
var LiteralRows = []string{
	"bool", "an integer", "a float", "string", "duration",
	"a record", "a record with no fields", "a generic instance", "a union",
	"a tuple", "a slice", "an array", "a Map with a basic key", "a Map with a key sorted by its text",
	"a type defined over a basic type", "a type defined over slice", "a type defined over tuple", "a type defined over map", "a refined type",
	"a function: <func>", "an operation value: <T>", "a type of another package", "asked by its own package", "a recursive type",
	"a union whose variants have no fields", "a constant", "a Map keyed by a type parameter",
	"through a type parameter",
}
