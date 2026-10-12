package compiler

import (
	"os"
	"strings"
	"testing"
)

func readLawsExample(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile("../../examples/laws/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func lawDiagnosticCodes(r *Result) []string {
	codes := []string{}
	for _, d := range r.Diagnostics {
		codes = append(codes, d.Code+": "+d.Message)
	}
	return codes
}

func requireLawDiagnostic(t *testing.T, source, code, fragment string) {
	t.Helper()
	r := Compile(source)
	for _, d := range r.Diagnostics {
		if d.Code == code && strings.Contains(d.Message, fragment) {
			return
		}
	}
	t.Fatalf("expected %s containing %q, got %v", code, fragment, lawDiagnosticCodes(r))
}

func TestLawsElaborateIntoCheckedFunctions(t *testing.T) {
	r := Compile(readLawsExample(t, "order.ef"))
	if !r.Checked {
		t.Fatalf("order.ef: %v", lawDiagnosticCodes(r))
	}
	got := []string{}
	for _, instance := range r.Program.LawInstances {
		got = append(got, instance.ID()+"="+instance.Status)
		if instance.Function == nil || instance.Function.Return != "bool" {
			t.Fatalf("%s did not elaborate into a bool function", instance.ID())
		}
	}
	want := "Order.reflexive@User=run Order.antisymmetric@User=run Order.transitive@User=run Order.reflexive@Trio=run Order.antisymmetric@Trio=run Order.transitive@Trio=trusted"
	if strings.Join(got, " ") != want {
		t.Fatalf("law instances:\n got %s\nwant %s", strings.Join(got, " "), want)
	}
	codec := Compile(readLawsExample(t, "codec.ef"))
	if !codec.Checked {
		t.Fatalf("codec.ef: %v", lawDiagnosticCodes(codec))
	}
	for _, instance := range codec.Program.LawInstances {
		if !instance.Function.Effect {
			t.Fatalf("%s should be an effect law", instance.ID())
		}
	}
}

const lawEvidencePrelude = `
record User {
    name: string
    age: i64
}
record Trio {
    first: User
    second: User
    third: User
}
contract Order<T> {
    compare: fn(T, T) -> i64
    law reflexive(a: T) {
        compare(a, a) == 0
    }
}
fn compareUsers(a: User, b: User) -> i64 {
    if a.age < b.age { -1 } else { if a.age > b.age { 1 } else { 0 } }
}
fn reversed(a: User, b: User) -> i64 {
    compareUsers(b, a)
}
evidence SortedBy<S> by Order.compare
fn search(xs: SortedBy<Trio, compareUsers>, x: User) -> bool {
    compareUsers(x, xs.second) == 0
}
`

const lawSatisfied = "User satisfies Order<User> cases 10 {\n    compare = compareUsers\n}\n"

func TestLawEvidenceAcceptsMintedFlow(t *testing.T) {
	source := lawEvidencePrelude + lawSatisfied + `
fn sortTrio(t: Trio) -> SortedBy<Trio, compareUsers> {
    mint SortedBy<Trio, compareUsers>(t)
}
fn again(xs: SortedBy<Trio, compareUsers>) -> SortedBy<Trio, compareUsers> {
    xs
}
fn pick(flag: bool, t: Trio) -> SortedBy<Trio, compareUsers> {
    let sorted = sortTrio(t)
    if flag { sorted } else { again(sorted) }
}
effect fn main() -> bool {
    let u = User { name: "a", age: 1 }
    let xs = pick(true, Trio { first: u, second: u, third: u })
    let plain: bool = search(xs, u)
    plain
}
`
	r := Compile(strings.Replace(source, "let plain: bool = search(xs, u)\n    plain", "search(xs, u)", 1))
	if !r.Checked {
		t.Fatalf("minted evidence flow refused: %v", lawDiagnosticCodes(r))
	}
}

func TestLawEvidenceRefusals(t *testing.T) {
	trio := "Trio { first: u, second: u, third: u }"
	cases := []struct {
		name, body, code, fragment string
	}{
		{"plain carrier", "effect fn main() -> bool {\n let u = User { name: \"a\", age: 1 }\n search(" + trio + ", u)\n}\n", "EF184", "the carrier Trio with no evidence"},
		{"unbound declaration", "fn bad(t: Trio) -> SortedBy<Trio, reversed> {\n mint SortedBy<Trio, reversed>(t)\n}\n", "EF181", "reversed is not bound to Order.compare"},
		{"mismatched index", "fn bad(t: Trio) -> SortedBy<Trio, reversed> {\n mint SortedBy<Trio, reversed>(t)\n}\neffect fn main() -> bool {\n let u = User { name: \"a\", age: 1 }\n search(bad(" + trio + "), u)\n}\n", "EF184", "the argument is SortedBy<Trio, reversed>"},
		{"callable parameter", "fn bad(t: Trio, f: fn(User, User) -> i64) -> SortedBy<Trio, f> {\n mint SortedBy<Trio, f>(t)\n}\n", "EF181", "f is not a function declaration"},
		{"unminted result", "fn bad(t: Trio) -> SortedBy<Trio, compareUsers> {\n t\n}\n", "EF183", "its result is the carrier Trio with no evidence"},
		{"wrong carrier", "fn bad(u: User, t: Trio) -> Trio {\n let x = mint SortedBy<Trio, compareUsers>(u)\n t\n}\n", "EF182", "wraps User, not its carrier Trio"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			requireLawDiagnostic(t, lawEvidencePrelude+lawSatisfied+tc.body, tc.code, tc.fragment)
		})
	}
	t.Run("closure index", func(t *testing.T) {
		r := Compile(lawEvidencePrelude + lawSatisfied + "fn bad(t: Trio) -> SortedBy<Trio, (compareUsers)> {\n t\n}\n")
		if r.Checked || len(r.Diagnostics) == 0 || !strings.Contains(r.Diagnostics[0].Message, "evidence index must name a declaration") {
			t.Fatalf("closure index admitted: %v", lawDiagnosticCodes(r))
		}
	})
	t.Run("unresolved law blocks minting", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> cases 10 {\n compare = compareUsers\n unresolved reflexive: \"needs a fixture\"\n}\nfn bad(t: Trio) -> SortedBy<Trio, compareUsers> {\n mint SortedBy<Trio, compareUsers>(t)\n}\n"
		requireLawDiagnostic(t, source, "EF181", "unresolved (needs a fixture)")
	})
	t.Run("missing budget is unresolved", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> {\n compare = compareUsers\n}\nfn bad(t: Trio) -> SortedBy<Trio, compareUsers> {\n mint SortedBy<Trio, compareUsers>(t)\n}\n"
		requireLawDiagnostic(t, source, "EF181", "no case budget")
	})
}

func TestLawGeneratorRefusals(t *testing.T) {
	source := `
contract Endo<T> {
    apply: fn(T) -> T
    law idempotent(f: fn(T) -> T, x: T) {
        apply(apply(x)) == apply(x)
    }
}
fn twice(x: i64) -> i64 { x * 2 }
Twice satisfies Endo<i64> cases 10 {
    apply = twice
}
`
	requireLawDiagnostic(t, source, "EF171", "a function value cannot be generated")
	trusted := strings.Replace(source, "apply = twice\n", "apply = twice\n    trusted idempotent: \"not idempotent, recorded for the spike\"\n", 1)
	if r := Compile(trusted); !r.Checked {
		t.Fatalf("a trusted law needs no generator: %v", lawDiagnosticCodes(r))
	}
}

func TestLawDeclarationRefusals(t *testing.T) {
	base := lawEvidencePrelude
	requireLawDiagnostic(t, base+"User satisfies Order<User> cases 10 {\n}\n", "EF002", "without binding entry compare")
	requireLawDiagnostic(t, base+"User satisfies Order<User> cases 10 {\n compare = compareUsers\n trusted missing: \"x\"\n}\n", "EF002", "Order has no law missing")
	requireLawDiagnostic(t, base+"User satisfies Order<User> cases 10 {\n compare = compareUsers\n trusted reflexive: \"\"\n}\n", "EF002", "needs a justifier")
	requireLawDiagnostic(t, base+"User satisfies Missing<User> cases 10 {\n compare = compareUsers\n}\n", "EF002", "unknown contract Missing")
	// A law body is an ordinary checked body: a type error in it is reported.
	requireLawDiagnostic(t, strings.Replace(base, "compare(a, a) == 0", "compare(a, a) == \"zero\"", 1)+lawSatisfied, "EF106", "operator requires matching")
}

func TestCompareLawReceiptsReportsDisagreement(t *testing.T) {
	law := LawReceipt{ID: "Order.transitive@User", Status: "refuted", Seed: 1, Cases: 6, Digest: "dc03e2e2", Counterexample: "a = 1", Failure: "returned false"}
	left := LawReceipts{Source: "s", Target: "go", RootSeed: "0", Laws: []LawReceipt{law}}
	right := LawReceipts{Source: "s", Target: "js", RootSeed: "0", Laws: []LawReceipt{law}}
	if got := CompareLawReceipts(left, right); len(got) != 0 {
		t.Fatalf("identical receipts disagree: %v", got)
	}
	right.Laws = []LawReceipt{law}
	right.Laws[0].Counterexample = "a = 2"
	right.Laws[0].Digest = "00000000"
	got := CompareLawReceipts(left, right)
	if len(got) != 2 || !strings.Contains(got[0], "digest differs") || !strings.Contains(got[1], "counterexample differs") {
		t.Fatalf("synthetic disagreement not reported: %v", got)
	}
	right.Laws = nil
	if got := CompareLawReceipts(left, right); len(got) != 1 || !strings.Contains(got[0], "missing on js") {
		t.Fatalf("missing law not reported: %v", got)
	}
}

// stripLaws removes the law and evidence constructs from order.ef, giving
// the program a reader would write with carriers only.
func stripLaws(t *testing.T, source string) string {
	t.Helper()
	cut := func(text, start, end string) string {
		i := strings.Index(text, start)
		if i < 0 {
			t.Fatalf("missing %q", start)
		}
		j := strings.Index(text[i:], end)
		if j < 0 {
			t.Fatalf("missing end of %q", start)
		}
		return text[:i] + text[i+j+len(end):]
	}
	out := cut(source, "contract Order<T> {", "\n}\n")
	out = cut(out, "User satisfies Order<User>", "\n}\n")
	out = cut(out, "Trio satisfies Order<Trio>", "\n}\n")
	out = strings.Replace(out, "evidence SortedBy<S> by Order.compare\n", "", 1)
	out = strings.Replace(out, "mint SortedBy<Trio, compareUsers>(sorted)", "sorted", 1)
	out = strings.ReplaceAll(out, "SortedBy<Trio, compareUsers>", "Trio")
	if strings.Contains(out, "law ") || strings.Contains(out, "SortedBy") {
		t.Fatal("strip left law syntax behind")
	}
	return out
}

func withoutRevision(text string) string {
	lines := strings.Split(text, "\n")
	out := lines[:0]
	for _, line := range lines {
		if !strings.Contains(line, "Source revision") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// Laws and evidence erase: the Go build, the JavaScript entry, the
// JavaScript library and its declarations are byte-identical with and
// without them, apart from the source-revision header.
func TestLawsEraseFromBuildOutput(t *testing.T) {
	source := readLawsExample(t, "order.ef")
	with, without := Compile(source), Compile(stripLaws(t, source))
	if !with.Checked || !without.Checked {
		t.Fatalf("with %v / without %v", lawDiagnosticCodes(with), lawDiagnosticCodes(without))
	}
	goWith, err := with.GoApplication(GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	goWithout, err := without.GoApplication(GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	if withoutRevision(string(goWith.Main)) != withoutRevision(string(goWithout.Main)) {
		t.Fatal("Go build output differs with laws")
	}
	if strings.Contains(string(goWith.Main), "law__") {
		t.Fatal("Go build output names a law")
	}
	for _, surface := range []jsSurface{jsEntry, jsLibrary} {
		jsWith, declWith, err := with.emitJS(surface)
		if err != nil {
			t.Fatal(err)
		}
		jsWithout, declWithout, err := without.emitJS(surface)
		if err != nil {
			t.Fatal(err)
		}
		if withoutRevision(jsWith) != withoutRevision(jsWithout) || withoutRevision(declWith) != withoutRevision(declWithout) {
			t.Fatalf("JavaScript surface %d differs with laws", surface)
		}
		if strings.Contains(jsWith+declWith, "law__") {
			t.Fatalf("JavaScript surface %d names a law", surface)
		}
	}
	// The test surfaces do carry the laws.
	tests, err := with.EmitGoTests()
	if err != nil || !strings.Contains(tests, "efFunction_law__Order__User__transitive") {
		t.Fatalf("Go test harness lacks laws: %v", err)
	}
}
