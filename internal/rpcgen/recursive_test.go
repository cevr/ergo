package rpcgen_test

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/cevr/ergo/internal/rpcgen"
	"github.com/cevr/ergo/internal/stage0/eval"
	"github.com/cevr/ergo/internal/stage0front"
)

// recSeedVariable replays one seed of TestGenSchemaRecursiveFits.
const recSeedVariable = "ERGO_REC_SEED"

// recOther is a second package's recursive type of the name the drawn
// package's first type has, so their "$defs" keys must differ.
const recOther = "import option\n\n// Node is a list of labels.\ntype Node { Label string, Next option.Option[Node] }\n"

// recWrap is one way a type reaches the next one of its cycle: its Ergo
// field type, a value of it holding inner (the next type's value), and an
// empty one, as the probe spells them (q is "shapes.").
type recWrap struct {
	typ          func(next string) string
	holds, empty func(q, next, inner string) string
	decl         func(i int, next string) string
}

var recWraps = []recWrap{
	{ // a slice
		typ:   func(n string) string { return "[]" + n },
		holds: func(q, n, v string) string { return "[]" + q + n + "{" + v + "}" },
		empty: func(q, n, _ string) string { return "[]" + q + n + "{}" },
	},
	{ // an Option
		typ:   func(n string) string { return "option.Option[" + n + "]" },
		holds: func(q, n, v string) string { return "option.Some[" + q + n + "]{Value: " + v + "}" },
		empty: func(string, string, string) string { return "option.None" },
	},
	{ // a Map
		typ:   func(n string) string { return "Map[string, " + n + "]" },
		holds: func(q, n, v string) string { return "Map[string, " + q + n + "]{\"k\": " + v + "}" },
		empty: func(q, n, _ string) string { return "Map[string, " + q + n + "]{}" },
	},
	{ // a union variant (decl adds the union)
		typ:   func(n string) string { return "Step" + n },
		holds: func(q, n, v string) string { return q + "More" + n + "{Next: " + v + "}" },
		empty: func(q, n, _ string) string { return q + "Stop" + n },
		decl: func(_ int, n string) string {
			return fmt.Sprintf("type Step%s = Stop%s{} | More%s{Next %s}\n\n", n, n, n, n)
		},
	},
}

// recShape draws a cycle of one or two record types (self or mutual
// recursion), each reaching the next by a drawn wrap, and Root, which
// holds the first type twice (the second use is a "$ref" to the first's
// entry), the other package's Node and a Rect twice (not recursive: written
// out both times). It returns the package's source and
// the Ergo text of a Root whose first type nests three deep, the innermost
// N being the sentinel 7777777.
func recShape(seed uint64) (src, value string) {
	r := rand.New(rand.NewPCG(seed, 0x7265635f736368))
	names := []string{"Node", "Odd"}[:1+r.IntN(2)]
	wraps := make([]recWrap, len(names))
	var b strings.Builder
	usesOption := false
	for i := range names {
		k := r.IntN(len(recWraps))
		wraps[i] = recWraps[k]
		usesOption = usesOption || k == 1
	}
	if usesOption {
		b.WriteString("import option\n")
	}
	b.WriteString("import loop/other\n\n")
	for i, name := range names {
		next := names[(i+1)%len(names)]
		if wraps[i].decl != nil {
			b.WriteString(wraps[i].decl(i, next))
		}
		fmt.Fprintf(&b, "type %s { N int, Kids %s }\n\n", name, wraps[i].typ(next))
	}
	b.WriteString("type Rect { X0 int, Y0 int }\n\ntype Root { Main Node, Again Node, Tail other.Node, First Rect, Second Rect }\n\n// Svc takes a Root.\ntype Svc { Put(root Root) int }\n")
	var at func(i, depth int, n string) string
	at = func(i, depth int, n string) string {
		next := names[(i+1)%len(names)]
		kids := wraps[i].empty("shapes.", next, "")
		if depth > 0 {
			kids = wraps[i].holds("shapes.", next, at((i+1)%len(names), depth-1, n))
			n = "1"
		}
		return "shapes." + names[i] + "{N: " + n + ", Kids: " + kids + "}"
	}
	value = "shapes.Root{Main: " + at(0, 2, "7777777") + ", Again: " + at(0, 0, "2") +
		", Tail: other.Node{Label: \"a\", Next: option.Some[other.Node]{Value: other.Node{Label: \"b\", Next: option.None}}}, First: shapes.Rect{X0: 1, Y0: 2}, Second: shapes.Rect{X0: 3, Y0: 4}}"
	return b.String(), value
}

// recProbe checks a drawn Root against the generated schema and the hub's
// Schema: its JSON fits both, and the JSON with the innermost N a string
// (three references deep) fits neither.
const recProbe = `import json
import jsonschema
import option
import strings
import loop/other
import loop/shapes
import loop/shapes/shapesapi
import loop/shapes/shapesschema

func value(text string) json.Value {
	json.Decode(json.Codec[json.Value]{MaxBytes: 0, MaxDepth: 0}, text) catch {
	case _:
		json.Null
	}
}

// OnlyRootsFit: a Root's JSON fits the schema and the hub's; with one
// field of the wrong kind deep in the recursion it fits neither.
law OnlyRootsFit() {
	let text = json.Encode(json.Codec[shapes.Root]{MaxBytes: 0, MaxDepth: 0}, %s)
	let bad = strings.ReplaceAll(text, "7777777", "\"x\"")
	let hub = jsonschema.Of(shapesapi.Schema(shapesapi.PutOp)) catch {
	case _:
		return false
	}
	let s = shapesschema.Root()
	strings.Contains(text, "7777777") && jsonschema.Conforms(s, value(text)) && !jsonschema.Conforms(s, value(bad)) && jsonschema.Conforms(hub, value(text)) && !jsonschema.Conforms(hub, value(bad))
}
`

// TestGenSchemaRecursiveFits is the property of a recursive type's schema
// (its "$defs" entry and the "$ref"s to it), checked in process: for a
// drawn cycle of types (self or mutual recursion through a slice, an
// Option, a Map or a union variant) and a second package's type of the
// same name, the hub and the schema package generate and check, the
// generated law RootValuesFitTheSchema holds, and the probe's OnlyRootsFit
// holds (a Root's JSON fits, the same JSON with a string three references
// deep does not, under both schemas). Mutants: schema-rec-defs-empty,
// schema-rec-defs-dropped, schema-rec-key-unqualified and
// schema-rec-seen-kept (internal/rpcgen's ledger). A failing seed prints the Ergo source, the schema and the
// replay: ERGO_REC_SEED=<seed> go test -run TestGenSchemaRecursiveFits
// ./internal/rpcgen.
func TestGenSchemaRecursiveFits(t *testing.T) {
	seeds := []uint64{1, 2, 3, 4}
	if s := os.Getenv(recSeedVariable); s != "" {
		n, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			t.Fatalf("%s=%q: %v", recSeedVariable, s, err)
		}
		seeds = []uint64{n}
	}
	for _, seed := range seeds {
		t.Run(fmt.Sprint(seed), func(t *testing.T) { recursiveFits(t, seed) })
	}
}

func recursiveFits(t *testing.T, seed uint64) {
	src, value := recShape(seed)
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "ergo.mod"), "module loop\n")
	writeFile(t, filepath.Join(dir, "other", "other.ergo"), recOther)
	writeFile(t, filepath.Join(dir, "shapes", "shapes.ergo"), src)
	replay := fmt.Sprintf("replay: %s=%d go test -run TestGenSchemaRecursiveFits ./internal/rpcgen\n--- shapes.ergo\n%s", recSeedVariable, seed, src)
	a, err := stage0front.CheckDir(filepath.Join(dir, "shapes"))
	if err != nil || a.Root().Package == nil || len(a.Diagnostics) > 0 {
		t.Fatalf("the drawn package does not check: %v %v\n%s", err, a.Diagnostics, replay)
	}
	schema, err := rpcgen.GenerateSchema(a.Root().Package, "loop/shapes", "Root")
	if err != nil {
		t.Fatalf("%v\n%s", err, replay)
	}
	hub, err := rpcgen.GenerateAPI(a.Root().Package, "loop/shapes", "Svc")
	if err != nil {
		t.Fatalf("%v\n%s", err, replay)
	}
	var generated strings.Builder
	for _, out := range []rpcgen.Files{schema, hub} {
		for name, text := range out.Files {
			writeFile(t, filepath.Join(dir, "shapes", out.Dir, name), text)
			generated.WriteString(text)
		}
	}
	writeFile(t, filepath.Join(dir, "probe", "probe.ergo"), fmt.Sprintf(recProbe, value))
	for _, c := range []struct{ pkg, law string }{
		{filepath.Join("shapes", hub.Dir), ""},
		{filepath.Join("shapes", schema.Dir), "law RootValuesFitTheSchema"},
		{"probe", "law OnlyRootsFit"},
	} {
		a, err := stage0front.CheckDir(filepath.Join(dir, c.pkg))
		if err != nil || len(a.Diagnostics) > 0 {
			t.Fatalf("%s does not check: %v %v\n%s\n--- generated\n%s", c.pkg, err, a.Diagnostics, replay, generated.String())
		}
		if c.law == "" {
			continue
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
					t.Errorf("%s: %s is %s: %s\n%s\n--- generated\n%s", c.pkg, c.law, r.Status, r.Reason, replay, generated.String())
				}
			}
		}
		if !found {
			t.Errorf("%s: no %s among %+v", c.pkg, c.law, rep.Results)
		}
	}
}
