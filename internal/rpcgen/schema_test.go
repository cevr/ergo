package rpcgen_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/llmgen"
	"github.com/cevr/ergo/internal/rpcgen"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0front"
)

// schemaFixture is a contract-free package of wire types: a record with a
// json.Optional field, a union of a field-less and a field-holding
// variant, a slice and an integer.
const schemaFixture = `import json

type Size = Small{} | Large{Inches int}

type Box {
	Label string,
	Note json.Optional[string],
	Count int,
	Size Size,
	Tags []string,
}
`

// schemaProbe holds, over the generated schema, what the generated law
// cannot see: JSON no Box encodes to does not fit.
const schemaProbe = `import json
import jsonschema
import loop/shapes/shapesschema

func value(text string) json.Value {
	json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, text) catch {
	case _:
		json.Null
	}
}

func quoted(s string) string { json.Encode(json.Codec[string]{MaxBytes: 0, MaxDepth: 0}, s) }

func box(label string, count string, size string) json.Value {
	value("{\"label\":" + quoted(label) + ",\"count\":" + count + ",\"size\":" + size + ",\"tags\":[]}")
}

// OnlyBoxesFit: a box with no note fits; one whose size's tag no variant
// has, whose count has a fraction, or that lacks its label does not.
law OnlyBoxesFit(label string, n int) {
	let s = shapesschema.Box()
	jsonschema.Conforms(s, box(label, "\(n)", "{\"_tag\":\"Large\",\"inches\":\(n)}")) && !jsonschema.Conforms(s, box(label, "\(n)", "{\"_tag\":\"Medium\"}")) && !jsonschema.Conforms(s, box(label, "\(n).5", "{\"_tag\":\"Small\"}")) && !jsonschema.Conforms(s, value("{\"count\":1,\"size\":{\"_tag\":\"Small\"},\"tags\":[]}"))
}
`

// TestGenSchemaFits is ergo gen schema's property (wf10 JS0), checked in
// process: for schemaFixture's Box, the generated package checks and its
// law BoxValuesFitTheSchema holds over the Boxes check time draws (the
// codec's JSON of each fits, so a json.Optional key written as required is
// refuted by a Box with no note), and the probe's OnlyBoxesFit holds (a
// union variant written without its "_tag" const lets a tag no variant
// has fit). Mutants: schema-optional-required and schema-union-untagged
// (internal/rpcgen's ledger).
func TestGenSchemaFits(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module loop\n")
	writeFile(t, filepath.Join(dir, "shapes", "shapes.ergo"), schemaFixture)
	a, err := stage0front.CheckDir(filepath.Join(dir, "shapes"))
	if err != nil || a.Root().Package == nil {
		t.Fatalf("the fixture does not check: %v %v", err, a.Diagnostics)
	}
	out, err := rpcgen.GenerateSchema(a.Root().Package, "loop/shapes", "Box")
	if err != nil {
		t.Fatal(err)
	}
	var generated strings.Builder
	for name, src := range out.Files {
		writeFile(t, filepath.Join(dir, "shapes", out.Dir, name), src)
		generated.WriteString(src)
	}
	writeFile(t, filepath.Join(dir, "probe", "probe.ergo"), schemaProbe)
	for _, c := range []struct{ pkg, law string }{
		{filepath.Join("shapes", out.Dir), "law BoxValuesFitTheSchema"},
		{"probe", "law OnlyBoxesFit"},
	} {
		a, err := stage0front.CheckDir(filepath.Join(dir, c.pkg))
		if err != nil || len(a.Diagnostics) > 0 {
			t.Fatalf("%s does not check: %v %v\n%s", c.pkg, err, a.Diagnostics, generated.String())
		}
		rep, err := a.Evaluate(eval.DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range rep.Results {
			if r.Name == c.law {
				found = true
				if r.Status != eval.Passed {
					t.Errorf("%s: %s is %s: %s\n%s", c.pkg, c.law, r.Status, r.Reason, generated.String())
				}
			}
		}
		if !found {
			t.Errorf("%s: no %s among %+v", c.pkg, c.law, rep.Results)
		}
	}
}

// TestGenSchemaRefusesNoWireForm: ergo gen schema names the type it cannot
// write a schema for (an operation type) rather than writing a schema that
// admits other values.
func TestGenSchemaRefusesNoWireForm(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module loop\n")
	writeFile(t, filepath.Join(dir, "shapes", "shapes.ergo"), "type Svc { Get() int }\n")
	a, err := stage0front.CheckDir(filepath.Join(dir, "shapes"))
	if err != nil || a.Root().Package == nil {
		t.Fatalf("the fixture does not check: %v %v", err, a.Diagnostics)
	}
	for name, want := range map[string]string{"Svc": "operation type", "Missing": "declares no type"} {
		if _, err := rpcgen.GenerateSchema(a.Root().Package, "loop/shapes", name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want an error naming %q, got %v", name, want, err)
		}
	}
}

func TestSchemaExprCoversAllShapes(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{`{}`, `jsonschema.Any()`},
		{`{"type":"null"}`, `jsonschema.Null()`},
		{`{"type":"boolean"}`, `jsonschema.Bool()`},
		{`{"type":"string"}`, `jsonschema.String()`},
		{`{"type":"integer"}`, `jsonschema.Integer()`},
		{`{"type":"number"}`, `jsonschema.Number()`},
		{`{"const":"Card"}`, `jsonschema.ConstString("Card")`},
		{`{"type":"array","items":{"type":"string"}}`, `jsonschema.Array(jsonschema.String())`},
		{`{"type":"array","items":{"type":"integer"},"minItems":3,"maxItems":3}`, `jsonschema.FixedArray(jsonschema.Integer(), 3)`},
		{`{"type":"array","prefixItems":[{"type":"string"},{"type":"boolean"}]}`, `jsonschema.Tuple([]jsonschema.Schema{jsonschema.String(), jsonschema.Bool()})`},
		{`{"type":"object"}`, `jsonschema.ObjectAny()`},
		{`{"type":"object","additionalProperties":{"type":"number"}}`, `jsonschema.Record(jsonschema.Number())`},
		{`{"type":"object","properties":{"a":{"type":"string"},"b":{"type":"integer"}},"required":["a"]}`, `jsonschema.Object([]jsonschema.Prop{jsonschema.Prop{Key: "a", Schema: jsonschema.String()}, jsonschema.Prop{Key: "b", Schema: jsonschema.Integer()}}, []string{"a"})`},
		{`{"anyOf":[{"type":"string"},{"type":"null"}]}`, `jsonschema.AnyOf(jsonschema.String(), []jsonschema.Schema{jsonschema.Null()})`},
	}
	for _, tc := range cases {
		got, err := rpcgen.SchemaExpr(tc.in)
		if err != nil {
			t.Errorf("SchemaExpr(%s): unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("SchemaExpr(%s) = %s, want %s", tc.in, got, tc.want)
		}
	}
	for _, bad := range []string{`not-json`, `[]`, `{"anyOf":[]}`, `{"type":"unknown"}`, `{"extra":1}`} {
		if got, err := rpcgen.SchemaExpr(bad); err == nil {
			t.Errorf("SchemaExpr(%s) = %s, want error", bad, got)
		}
	}
}
//
// Also check SchemaExpr preserves "description" via jsonschema.Parse while
// keeping a plain property named "description" as jsonschema.Object.
func TestSchemaExprDescriptionRouting(t *testing.T) {
	got, err := rpcgen.SchemaExpr(`{"type":"string","description":"Hello"}`)
	if err != nil {
		t.Fatalf("SchemaExpr with description: %v", err)
	}
	if !strings.Contains(got, "jsonschema.Parse(") {
		t.Errorf("SchemaExpr with description = %s, want jsonschema.Parse", got)
	}
	propGot, err := rpcgen.SchemaExpr(`{"type":"object","properties":{"description":{"type":"string"}},"required":["description"]}`)
	if err != nil {
		t.Fatalf("SchemaExpr with property named description: %v", err)
	}
	if !strings.HasPrefix(propGot, "jsonschema.Object(") {
		t.Errorf("SchemaExpr with property named description = %s, want jsonschema.Object", propGot)
	}
}

// TestGenSchemaCarriesDescriptions checks that doc comments on declared types
// (record, union, separate variant, refined type, by-name wire-pair),
// record fields (including ..Base fields, json.Optional[T] fields, inline
// variant fields, and $ref fields) become JSON Schema "description" members,
// that a field doc overrides its type doc without duplicating "description",
// that recursive types carry their type doc only on "$defs" (never bare "$ref"),
// that inline variants do not inherit the enclosing union's doc, that
// undocumented types/fields emit no "description", and that SchemaExpr preserves
// descriptions in both ergo gen schema and ergo gen llm. Mutants:
// gen-schema-desc-field-loses-to-type, gen-schema-desc-on-bare-ref and
// gen-schema-desc-expr-rejects (internal/rpcgen's ledger).
func TestGenSchemaCarriesDescriptions(t *testing.T) {
	const src = `import json

/// Port is a TCP port.
type Port int where 1 <= it && it <= 65535

// Code is a wire code.
type Code string

func Wire(c Code) string { string(c) }

func ParseCode(s string) Code { Code(s) }

// Tag names a remote target.
type Tag {
	// Key is the tag key.
	Key string,
}

// Target is where work runs.
type Target = Tag | Local{
	// Dir is the local working directory.
	Dir string,
}

type Base {
	// CreatedAt is when it was made.
	CreatedAt string,
	BasePlain string,
}

type PlainBox {
	X int,
}

// Card is a card.
type Card {
	// Title is the title.
	Title string,
}

// Node is one item
// of a tree.
// ergo-lint-disable-next-line dummy-rule
type Node {
	..Base,
	/// Label is the display text.
	Label string,
	// Port overrides the port.
	Port        Port,
	DefaultPort Port,
	Code        Code,
	Target      Target,
	Note        json.Optional[Port],
	// OptOverride overrides optional port.
	OptOverride json.Optional[Port],
	// Parent is the parent node.
	Parent json.Optional[Node],
	Kids   []Node,
	Plain  PlainBox,
}

type Api {
	Put(n Node) int,
	GetCard(c Card) int,
	GetPlain(b PlainBox) int,
}
`

	const probe = `import json
import jsonschema
import loop/shapes/shapesapi
import loop/shapes/shapesllm
import loop/shapes/shapesschema

func member(v json.Value, key string) json.Value {
	match v {
	case json.Object as o:
		for m in o.Members {
			if m.Key == key {
				return m.Value
			}
		}
		json.Null
	case _:
		json.Null
	}
}

func countKey(v json.Value, key string) int {
	match v {
	case json.Object as o:
		let mut n = 0
		for m in o.Members {
			if m.Key == key {
				n = n + 1
			}
		}
		n
	case _:
		0
	}
}

func hasAnyDescription(v json.Value) bool {
	match v {
	case json.Object as o:
		for m in o.Members {
			if m.Key == "description" || hasAnyDescription(m.Value) {
				return true
			}
		}
		false
	case json.Array as a:
		for item in a.Items {
			if hasAnyDescription(item) {
				return true
			}
		}
		false
	case _:
		false
	}
}

func descOf(v json.Value) string {
	match member(v, "description") {
	case json.Str as s:
		s.Value
	case _:
		""
	}
}

func propOf(v json.Value, key string) json.Value { member(member(v, "properties"), key) }
func defOf(v json.Value, key string) json.Value  { member(member(v, "$defs"), key) }
func itemsOf(v json.Value) json.Value            { member(v, "items") }

func anyOfAt(v json.Value, idx int) json.Value {
	match member(v, "anyOf") {
	case json.Array as a:
		if idx >= 0 && idx < a.Items.Len() {
			return a.Items[idx]
		}
		json.Null
	case _:
		json.Null
	}
}

law DescriptionsMatchSpec() {
	let s = shapesapi.Schema(shapesapi.PutOp)
	let nodeDef = defOf(s, "loop/shapes.Node")
	let portProp = propOf(nodeDef, "port")
	let optOvProp = propOf(nodeDef, "optOverride")
	let targetProp = propOf(nodeDef, "target")
	let parentProp = propOf(nodeDef, "parent")
	let kidsItems = itemsOf(propOf(nodeDef, "kids"))
	let plainProp = propOf(nodeDef, "plain")
	let plainRoot = shapesapi.Schema(shapesapi.GetPlainOp)
	let cardRoot = shapesapi.Schema(shapesapi.GetCardOp)
	let specs = shapesllm.Specs()
	descOf(s) == "" &&
		descOf(nodeDef) == "Node is one item of a tree." &&
		descOf(propOf(nodeDef, "createdAt")) == "CreatedAt is when it was made." &&
		descOf(propOf(nodeDef, "basePlain")) == "" &&
		descOf(propOf(nodeDef, "label")) == "Label is the display text." &&
		descOf(portProp) == "Port overrides the port." &&
		countKey(portProp, "description") == 1 &&
		descOf(propOf(nodeDef, "defaultPort")) == "Port is a TCP port." &&
		descOf(propOf(nodeDef, "code")) == "Code is a wire code." &&
		descOf(propOf(nodeDef, "note")) == "Port is a TCP port." &&
		descOf(optOvProp) == "OptOverride overrides optional port." &&
		countKey(optOvProp, "description") == 1 &&
		descOf(targetProp) == "Target is where work runs." &&
		descOf(anyOfAt(targetProp, 0)) == "Tag names a remote target." &&
		descOf(propOf(anyOfAt(targetProp, 0), "key")) == "Key is the tag key." &&
		descOf(anyOfAt(targetProp, 1)) == "" &&
		descOf(propOf(anyOfAt(targetProp, 1), "dir")) == "Dir is the local working directory." &&
		descOf(parentProp) == "Parent is the parent node." &&
		countKey(parentProp, "description") == 1 &&
		descOf(kidsItems) == "" &&
		!hasAnyDescription(plainProp) &&
		!hasAnyDescription(plainRoot) &&
		descOf(cardRoot) == "Card is a card." &&
		descOf(propOf(cardRoot, "title")) == "Title is the title." &&
		jsonschema.Value(shapesschema.Node()) == s &&
		specs.Len() == 3 &&
		jsonschema.Value(jsonschema.SchemaOf(specs[0].Input)) == s &&
		jsonschema.Value(jsonschema.SchemaOf(specs[1].Input)) == cardRoot
}
`

	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module loop\n")
	writeFile(t, filepath.Join(dir, "shapes", "shapes.ergo"), src)
	a, err := stage0front.CheckDir(filepath.Join(dir, "shapes"))
	if err != nil || a.Root().Package == nil || len(a.Diagnostics) > 0 {
		t.Fatalf("the fixture does not check: %v %v", err, a.Diagnostics)
	}
	hub, err := rpcgen.GenerateAPI(a.Root().Package, "loop/shapes", "Api")
	if err != nil {
		t.Fatal(err)
	}
	nodeSch, err := rpcgen.GenerateSchema(a.Root().Package, "loop/shapes", "Node")
	if err != nil {
		t.Fatal(err)
	}
	llmOut, err := llmgen.Generate(a.Root().Package, "loop/shapes", "Api", "loop/shapes/"+hub.Dir)
	if err != nil {
		t.Fatal(err)
	}
	var generated strings.Builder
	for _, out := range []rpcgen.Files{hub, nodeSch, llmOut} {
		for name, text := range out.Files {
			writeFile(t, filepath.Join(dir, "shapes", out.Dir, name), text)
			generated.WriteString(text)
		}
	}
	writeFile(t, filepath.Join(dir, "probe", "probe.ergo"), probe)
	for _, c := range []struct{ pkg, law string }{
		{filepath.Join("shapes", nodeSch.Dir), "law NodeValuesFitTheSchema"},
		{"probe", "law DescriptionsMatchSpec"},
	} {
		pa, err := stage0front.CheckDir(filepath.Join(dir, c.pkg))
		if err != nil || len(pa.Diagnostics) > 0 {
			t.Fatalf("%s does not check: %v %v\n%s", c.pkg, err, pa.Diagnostics, generated.String())
		}
		rep, err := pa.Evaluate(eval.DefaultBudget())
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, r := range rep.Results {
			if r.Name == c.law {
				found = true
				if r.Status != eval.Passed {
					t.Errorf("%s: %s is %s: %s\n%s", c.pkg, c.law, r.Status, r.Reason, generated.String())
				}
			}
		}
		if !found {
			t.Errorf("%s: no %s among %+v", c.pkg, c.law, rep.Results)
		}
	}
}
