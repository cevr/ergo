package compiler

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const codecDomainSource = `import Json "effra/json"

record User {
    id: i64
    name: string
    admin: bool
}

record Person {
    id: i64
    name: string
    admin: bool
}

record Note {
    text: string
    marker: void
}

enum Event {
    Created { user: User }
    Renamed { user: User, note: Note }
    Closed
}

fn userJson() -> Json.Codec<User> {
    Json.codec<User>(maxBodyBytes: 4096, maxDepth: 2)
}

fn personJson() -> Json.Codec<Person> {
    Json.codec<Person>(maxBodyBytes: 4096, maxDepth: 2)
}

fn eventJson() -> Json.Codec<Event> {
    Json.codec<Event>(maxBodyBytes: 65536, maxDepth: 3)
}

fn eventArchive() -> Json.Codec<Event> {
    Json.codec<Event>(maxBodyBytes: 65536, maxDepth: 3)
}

effect fn roundTrip(text: string) -> string raises { JsonDecodeFailure, JsonEncodeFailure } {
    let codec = eventJson()
    let event = run codec.decode(text)
    run codec.encode(event)
}

effect fn main() -> string raises { JsonDecodeFailure, JsonEncodeFailure } {
    let user = run userJson().decode("{\"id\":\"7\",\"name\":\"Ada\",\"admin\":true}")
    run userJson().encode(user)
}
`

func codecPlanJSON(t *testing.T, r *Result) string {
	t.Helper()
	encoded, err := json.Marshal(struct {
		Codecs []CodecInspection
		Plans  []*CodecPlan
	}{r.Codecs, r.CodecPlans})
	if err != nil {
		t.Fatal(err)
	}
	return string(encoded)
}

// A request is an ordinary bundled generic call. It evaluates to the opaque
// Json.Codec<T>, whose two directions are ordinary checked effect functions
// synthesized once per plan; an ordinary function names the witness.
func TestCodecRequestFulfilsOpaqueBundledWitness(t *testing.T) {
	for _, target := range []string{"go", "js"} {
		r := CompileFor(codecDomainSource, target)
		if !r.Checked {
			t.Fatalf("%s: %+v", target, r.Diagnostics)
		}
		if len(r.Codecs) != 4 {
			t.Fatalf("%s: want one inspection per request: %+v", target, r.Codecs)
		}
		user := r.Codecs[0]
		if user.Function != symbolIdentity(t, r, "userJson") || user.Derivation != "effra/json.codec" || user.Profile != "effra/json-structural-1" || user.Domain != "User" || user.Wire != "string" || user.DomainType == "" || user.Plan == "" {
			t.Fatalf("%s: user request: %+v", target, user)
		}
		if !slices.Equal(user.Decode.Failures, []string{"JsonDecodeFailure"}) || !slices.Equal(user.Encode.Failures, []string{"JsonEncodeFailure"}) || len(user.Decode.Requirements) != 0 || len(user.Encode.Requirements) != 0 {
			t.Fatalf("%s: direction rows must be independent and service-free: %+v", target, user)
		}
		witness := r.Find("userJson")
		if witness == nil || witness.Contract.Callable == nil || witness.Contract.Callable.Kind != "pure" || witness.Contract.Callable.Result.Declaration != "template:effra/json:module:Codec" || len(witness.Contract.Callable.Result.Args) != 1 || witness.Contract.Callable.Result.Args[0].Name != "User" {
			t.Fatalf("%s: the witness is an ordinary function returning Json.Codec<User>: %+v", target, witness)
		}
		decode := r.Find("effra/json.codec<User>(maxBodyBytes: 4096, maxDepth: 2).decode")
		if decode == nil || decode.Contract.Callable == nil || decode.Contract.Callable.Kind != "effect" || decode.Identity != user.Decode.Function {
			t.Fatalf("%s: decode is not an ordinary checked effect function: %+v", target, decode)
		}
		if callable := decode.Contract.Callable; len(callable.Parameters) != 1 || callable.Parameters[0].Type != "string" || !slices.Equal(callable.Failures, []string{"JsonDecodeFailure"}) || len(callable.Requirements) != 0 {
			t.Fatalf("%s: decode contract: %+v", target, callable)
		}
		// Identical (type, bounds) requests share one plan and one pair of
		// direction functions. A structurally identical but distinct
		// nominal type has its own canonical domain and plan.
		person, event, archive := r.Codecs[1], r.Codecs[2], r.Codecs[3]
		if event.Plan != archive.Plan || event.Decode.Function != archive.Decode.Function || event.DomainType != archive.DomainType || len(r.CodecPlans) != 3 {
			t.Fatalf("%s: plan sharing: %+v", target, r.Codecs)
		}
		if person.Plan == user.Plan || person.DomainType == user.DomainType || person.Decode.Function == user.Decode.Function || person.Domain != "Person" {
			t.Fatalf("%s: canonical provenance: %+v %+v", target, user, person)
		}
	}
}

func TestCodecRequestRefusals(t *testing.T) {
	header := "import Json \"effra/json\"\nimport Data \"effra/data\"\n"
	request := func(typ, arguments string) string {
		return "fn c() -> Json.Codec<" + typ + "> {\n    Json.codec<" + typ + ">(" + arguments + ")\n}\n"
	}
	bounded := func(typ string) string { return request(typ, "maxBodyBytes: 64, maxDepth: 4") }
	directions := "effect fn dec(input: string) -> string raises { JsonDecodeFailure } { input }\neffect fn enc(value: string) -> string raises { JsonEncodeFailure } { value }\n"
	// Host handles (File, Latch) and callables such as Handler exist only
	// through checked constructors, so a decoder may never construct one: the
	// plan refuses them at any depth. Json.Codec itself is opaque.
	cases := []struct {
		name, source, code, message string
	}{
		{"callable field", "record Job { run: effect fn() -> void }\n" + bounded("Job"), "EF138", "Json.codec cannot derive effra/json-structural-1 for Job: effect fn() -> void at Job.run is a function or effect recipe"},
		{"nested host field", "record Inner { latch: Latch }\nrecord Outer { inner: Inner }\n" + bounded("Outer"), "EF138", "Latch at Outer.inner.latch"},
		{"host file", bounded("File"), "EF138", "File at File is a host or runtime type and cannot cross a codec boundary"},
		{"host handler", "record Route { handle: Handler }\n" + bounded("Route"), "EF138", "Handler at Route.handle is a function or effect recipe and cannot cross a codec boundary"},
		{"codec of a codec", bounded("Json.Codec<string>"), "EF138", "Json.Codec<string> at Json.Codec<string> is generic data"},
		{"bytes", bounded("bytes"), "EF138", "bytes at bytes is not representable"},
		{"generic application", "record Maybe { value: Data.Option<string> }\n" + bounded("Maybe"), "EF138", "Data.Option<string> at Maybe.value is generic data"},
		{"recursive layout", "enum List { Nil, Cons { tail: List } }\n" + bounded("List"), "EF119", "recursive data layout is unsupported"},
		{"empty enum", "enum Never { }\n" + bounded("Never"), "EF138", "has no variants"},
		{"nesting beyond maxDepth", "record A { b: B }\nrecord B { c: C }\nrecord C { text: string }\n" + request("A", "maxBodyBytes: 64, maxDepth: 2"), "EF138", "plan nesting 3 exceeds maxDepth 2"},
		{"zero maxDepth", request("string", "maxBodyBytes: 64, maxDepth: 0"), "EF138", "Json.codec bound maxDepth must be between 1 and 512"},
		{"maxDepth above ceiling", request("string", "maxBodyBytes: 64, maxDepth: 513"), "EF138", "Json.codec bound maxDepth must be between 1 and 512"},
		{"zero maxBodyBytes", request("string", "maxBodyBytes: 0, maxDepth: 1"), "EF138", "Json.codec bound maxBodyBytes must be between 1 and 1073741824"},
		{"unknown bound", request("string", "maxBodyBytes: 64, maxDepth: 1, maxItems: 4"), "EF138", "Json.codec bound maxItems is unknown"},
		{"repeated bound", request("string", "maxBodyBytes: 64, maxDepth: 4, maxDepth: 5"), "EF138", "Json.codec bound maxDepth is repeated"},
		{"missing maxBodyBytes", request("string", "maxDepth: 4"), "EF138", "Json.codec requires the explicit bound maxBodyBytes; codec bounds have no default"},
		{"missing maxDepth", request("string", "maxBodyBytes: 64"), "EF138", "Json.codec requires the explicit bound maxDepth; codec bounds have no default"},
		{"no bounds", request("string", ""), "EF138", "Json.codec requires the explicit bound maxBodyBytes"},
		{"positional bounds", request("string", "64, 4"), "EF138", "Json.codec bounds are named arguments"},
		{"computed bound", "fn size() -> i64 { 64 }\n" + request("string", "maxBodyBytes: size(), maxDepth: 1"), "EF138", "Json.codec bound maxBodyBytes must be an integer literal"},
		{"missing type argument", "fn c() -> string {\n    let codec = Json.codec(maxBodyBytes: 64, maxDepth: 1)\n    \"x\"\n}\n", "EF138", "Json.codec requires exactly one explicit type argument"},
		{"two type arguments", "fn c() -> string {\n    let codec = Json.codec<string, bool>(maxBodyBytes: 64, maxDepth: 1)\n    \"x\"\n}\n", "EF138", "Json.codec requires exactly one explicit type argument"},
		{"derivation as value", "fn c() -> string {\n    let make = Json.codec\n    \"x\"\n}\n", "EF138", "Json.codec is a codec derivation, not a value"},
		{"failure declaration", "error Bad { text: string }\n" + bounded("Bad"), "EF102", "unknown or unsupported value type Bad"},
		{"unknown type", bounded("Missing"), "EF102", "unknown or unsupported value type Missing"},
		{"generic without arguments", "record Box<T: type> { value: T }\nfn c() -> string {\n    let codec = Json.codec<Box>(maxBodyBytes: 64, maxDepth: 1)\n    \"x\"\n}\n", "EF127", "generic type Box requires complete application arguments"},
		{"local generic application", "record Box<T: type> { value: T }\n" + bounded("Box<string>"), "EF138", "Box<string> at Box<string> is generic data"},
		{"unknown derivation member", "fn c() -> string {\n    let codec = Json.schema<string>(maxBodyBytes: 64, maxDepth: 1)\n    \"x\"\n}\n", "EF126", "unknown bundled declaration effra/json/schema"},
		{"opaque construction", directions + "fn c() -> Json.Codec<string> {\n    Json.Codec<string> { decode: dec, encode: enc }\n}\n", "EF127", "effra/json.Codec is opaque; request one with effra/json.codec<T>(maxBodyBytes: N, maxDepth: M)"},
		{"opaque inferred construction", directions + "fn c() -> Json.Codec<string> {\n    Json.Codec { decode: dec, encode: enc }\n}\n", "EF127", "effra/json.Codec is opaque"},
		{"opaque positional construction", directions + "fn c() -> Json.Codec<string> {\n    Json.Codec<string>(dec, enc)\n}\n", "EF127", "effra/json.Codec is opaque"},
		{"failure name collides", "error JsonDecodeFailure\n" + bounded("string"), "EF101", "duplicate declaration JsonDecodeFailure"},
		{"undeclared decode failure", bounded("string") + "effect fn main() -> string {\n    run c().decode(\"\\\"x\\\"\")\n}\n", "EF107", "undeclared failures: JsonDecodeFailure"},
		{"undeclared encode failure", bounded("string") + "effect fn main() -> string raises { JsonDecodeFailure } {\n    run c().encode(\"x\")\n}\n", "EF107", "undeclared failures: JsonEncodeFailure"},
		{"unknown direction", bounded("string") + "effect fn main() -> string {\n    run c().parse(\"x\")\n}\n", "EF114", "parse"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := Compile(header + tc.source)
			if r.Checked {
				t.Fatalf("source was admitted")
			}
			found := false
			for _, d := range r.Diagnostics {
				found = found || d.Code == tc.code && strings.Contains(d.Message, tc.message)
			}
			if !found {
				t.Fatalf("want %s %q: %+v", tc.code, tc.message, r.Diagnostics)
			}
			if _, _, err := r.Emit(false); err == nil {
				t.Fatal("refused source emitted")
			}
		})
	}
	if r := Compile("effect fn main() -> void raises { JsonDecodeFailure } { void }"); r.Checked || !hasCode(r, "EF102") {
		t.Fatalf("codec failures must require the effra/json import: %+v", r.Diagnostics)
	}
}

// The retired `derive` declaration form is a parse error that names the
// ordinary-function spelling. `derive` is not reserved: it remains an
// ordinary identifier everywhere else.
func TestRemovedDeriveDeclarationNamesTheFunctionForm(t *testing.T) {
	r := Compile("import Json \"effra/json\"\nrecord User { name: string }\nderive userJson = Json.codec<User>(maxBodyBytes: 64, maxDepth: 1)\n")
	if r.Checked || len(r.Diagnostics) != 1 {
		t.Fatalf("derive declaration admitted: %+v", r.Diagnostics)
	}
	if d := r.Diagnostics[0]; d.Code != "EF002" || d.Message != removedDeriveDeclaration || d.Span.Line != 3 || d.Span.Column != 1 || d.Span.Length != len("derive") {
		t.Fatalf("derive diagnostic: %+v", d)
	}
	if !strings.Contains(removedDeriveDeclaration, "fn userJson() -> Json.Codec<User> { Json.codec<User>(maxBodyBytes: 4096, maxDepth: 2) }") {
		t.Fatalf("the diagnostic must spell the function form: %s", removedDeriveDeclaration)
	}
	if r := Compile("effect fn main() -> string {\n    let derive = \"x\"\n    derive\n}\n"); !r.Checked {
		t.Fatalf("derive must remain an identifier: %+v", r.Diagnostics)
	}
}

// A request formats as an ordinary generic call, and the formatter's output
// is a fixed point that checks unchanged.
func TestCodecRequestsFormat(t *testing.T) {
	source := "import Json \"effra/json\"\nrecord User { name: string }\nfn userJson() -> Json.Codec< User > { Json.codec< User >( maxBodyBytes:4096,maxDepth : 4 ) }\n"
	want := "import Json \"effra/json\"\nrecord User {\n    name: string\n}\nfn userJson() -> Json.Codec<User> {\n    Json.codec<User>(maxBodyBytes: 4096, maxDepth: 4)\n}\n"
	assertFormat(t, source, want)
	if r := Compile(want); !r.Checked || len(r.Codecs) != 1 || r.CodecPlans[0].Bounds != (CodecPlanBounds{MaxBodyBytes: 4096, MaxDepth: 4}) {
		t.Fatalf("formatted request: %+v %+v", r.Diagnostics, r.CodecPlans)
	}
}
