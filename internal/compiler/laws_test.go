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
	want := "Order.reflexive@User=run Order.antisymmetric@User=run Order.transitive@User=run Order.total@User=run Order.reflexive@Trio=run Order.antisymmetric@Trio=run Order.transitive@Trio=trusted Order.total@Trio=run"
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
fn sortedTrio(t: Trio) -> bool {
    if compareUsers(t.first, t.second) <= 0 { compareUsers(t.second, t.third) <= 0 } else { false }
}
fn search(xs: SortedBy<Trio, compareUsers>, x: User) -> bool {
    compareUsers(x, xs.second) == 0
}
`

const lawSatisfied = "User satisfies Order<User> cases 10 {\n    compare = compareUsers\n}\nadmit SortedBy<Trio, compareUsers> by sortedTrio\n"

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
effect fn later(t: Trio) -> SortedBy<Trio, compareUsers> {
    sortTrio(t)
}
effect fn viaRun(t: Trio, u: User) -> bool {
    let xs = run later(t)
    let ys = scope {
        run later(t)
    }
    search(xs, u)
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
		{"callable parameter", "fn bad(t: Trio, f: fn(User, User) -> i64) -> Trio {\n mint SortedBy<Trio, f>(t)\n}\n", "EF181", "f here is the parameter f of bad"},
		{"callable parameter in a signature", "fn bad(t: Trio, f: fn(User, User) -> i64) -> SortedBy<Trio, f> {\n t\n}\n", "EF181", "in the signature of bad resolves to its parameter f"},
		{"parameter spelled like the declaration", "fn bad(t: Trio, compareUsers: fn(User, User) -> i64) -> Trio {\n mint SortedBy<Trio, compareUsers>(t)\n}\n", "EF181", "compareUsers here is the parameter compareUsers of bad"},
		{"local spelled like the declaration", "fn bad(t: Trio) -> Trio {\n let compareUsers = t\n mint SortedBy<Trio, compareUsers>(t)\n}\n", "EF181", "compareUsers here is the let compareUsers of bad"},
		{"function value", "fn apply(f: fn(Trio, User) -> bool, t: Trio, x: User) -> bool {\n f(t, x)\n}\nfn bad(t: Trio, x: User) -> bool {\n apply(search, t, x)\n}\n", "EF189", "search requires SortedBy<Trio, compareUsers> for xs, so it cannot be used as a function value"},
		{"function value through let", "fn bad(t: Trio, x: User) -> bool {\n let f = search\n f(t, x)\n}\n", "EF189", "cannot be used as a function value"},
		{"scope body", "effect fn bad(t: Trio, x: User) -> bool {\n scope {\n search(t, x)\n }\n}\n", "EF184", "the carrier Trio with no evidence"},
		{"pattern binder spelled like evidence", "enum Box {\n Value { xs: Trio }\n}\nfn bad(xs: SortedBy<Trio, compareUsers>, b: Box, x: User) -> bool {\n match b {\n Box.Value { xs } => search(xs, x)\n }\n}\n", "EF184", "the carrier Trio with no evidence"},
		{"law has no spelling outside its contract", "fn bad(u: User) -> bool {\n law__Order__User__reflexive(u)\n}\n", "EF102", "unknown function or service method"},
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
	t.Run("unadmitted evidence parameter", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> cases 10 {\n compare = compareUsers\n}\n"
		requireLawDiagnostic(t, source, "EF185", "search takes SortedBy<Trio, compareUsers> from its caller")
	})
	t.Run("admission through an unbound declaration", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> cases 10 {\n compare = compareUsers\n}\nadmit SortedBy<Trio, reversed> by sortedTrio\n"
		requireLawDiagnostic(t, source, "EF187", "reversed is not bound to Order.compare")
	})
	t.Run("admission check of the wrong shape", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> cases 10 {\n compare = compareUsers\n}\nadmit SortedBy<Trio, compareUsers> by compareUsers\n"
		requireLawDiagnostic(t, source, "EF187", "must be a pure function declaration taking one Trio")
	})
	t.Run("missing budget is an error", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> {\n compare = compareUsers\n}\n"
		requireLawDiagnostic(t, source, "EF175", "with laws to run and no case budget")
	})
	t.Run("entry bound to a declaration of another type", func(t *testing.T) {
		source := lawEvidencePrelude + "User satisfies Order<User> cases 10 {\n compare = sortedTrio\n}\n"
		requireLawDiagnostic(t, source, "EF177", "entry compare has type fn(User, User) -> i64, but sortedTrio has type fn(Trio) -> bool")
	})
	t.Run("generic carrier has no snapshot plan", func(t *testing.T) {
		source := lawEvidencePrelude + lawSatisfied + "record Holder<T: type> {\n value: T\n}\nfn heldSorted(h: Holder<Trio>) -> bool {\n sortedTrio(h.value)\n}\nadmit SortedBy<Holder<Trio>, compareUsers> by heldSorted\nfn firstAge(h: SortedBy<Holder<Trio>, compareUsers>) -> i64 {\n h.value.first.age\n}\n"
		requireLawDiagnostic(t, source, "EF188", "its parameter h: Holder<Trio> has no snapshot plan")
	})
	t.Run("a law body cannot mint", func(t *testing.T) {
		source := lawEvidencePrelude + lawSatisfied + "contract Minty<T> {\n pick: fn(T) -> T\n law mints(t: T, u: Trio) {\n let v = pick(t)\n mint SortedBy<Trio, compareUsers>(u).first.age >= 0\n }\n}\nfn same(t: Trio) -> Trio {\n t\n}\nTrio satisfies Minty<Trio> cases 5 {\n pick = same\n}\n"
		requireLawDiagnostic(t, source, "EF181", "a law body states an obligation")
	})
	t.Run("a law named in a law body", func(t *testing.T) {
		source := lawEvidencePrelude + lawSatisfied + "contract Minty<T> {\n pick: fn(T) -> T\n law mints(t: T) {\n let v = pick(t)\n true\n }\n law stores(t: T) {\n let f = mints\n true\n }\n}\nfn same(t: Trio) -> Trio {\n t\n}\nTrio satisfies Minty<Trio> cases 5 {\n pick = same\n}\n"
		requireLawDiagnostic(t, source, "EF178", "mints is the law Minty.mints, and a law is not a value")
	})
}

func TestLawGeneratorRefusals(t *testing.T) {
	source := `
contract Endo<T> {
    apply: fn(T) -> T
    same: fn(T, T) -> bool
    law idempotent(f: fn(T) -> T, x: T) {
        same(apply(apply(x)), apply(x))
    }
}
fn twice(x: i64) -> i64 { x * 2 }
fn sameI(a: i64, b: i64) -> bool { a == b }
Twice satisfies Endo<i64> cases 10 {
    apply = twice
    same = sameI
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
	if len(got) != 2 || !strings.Contains(got[0].String(), "digest differs") || !strings.Contains(got[1].String(), "counterexample differs") {
		t.Fatalf("synthetic disagreement not reported: %v", got)
	}
	// A disagreement is persisted as refuted in both receipts.
	passing := law
	passing.Status, passing.Counterexample, passing.Failure = "tested", "", ""
	left.Laws = []LawReceipt{passing}
	ledger := (*LawRefutations)(nil).ForInputs("s", "0")
	ledger.RecordDisagreements(got)
	ledger.Apply(&left)
	if left.Laws[0].Status != "refuted" || !strings.Contains(left.Laws[0].Failure, "cross-target disagreement (EF172)") {
		t.Fatalf("disagreement not recorded: %+v", left.Laws[0])
	}
	left.Laws = []LawReceipt{law}
	right.Laws = nil
	if got := CompareLawReceipts(left, right); len(got) != 1 || !strings.Contains(got[0].String(), "missing on js") {
		t.Fatalf("missing law not reported: %v", got)
	}
	// Target-bound providers of one logical law pair by that law.
	goRuntime := LawReceipt{ID: "Runtime.x@GoRuntime", Law: "Runtime.x", Provider: "GoRuntime", BoundTarget: "go", Status: "tested", Seed: 7, Cases: 50, Digest: "d"}
	jsRuntime := goRuntime
	jsRuntime.ID, jsRuntime.Provider, jsRuntime.BoundTarget = "Runtime.x@EffectRuntime", "EffectRuntime", "js"
	if got := CompareLawReceipts(LawReceipts{Source: "s", Target: "go", RootSeed: "0", Laws: []LawReceipt{goRuntime}}, LawReceipts{Source: "s", Target: "js", RootSeed: "0", Laws: []LawReceipt{jsRuntime}}); len(got) != 0 {
		t.Fatalf("target-bound providers did not pair: %v", got)
	}
}

// The refutation ledger's transitions (review 2, N1): a refutation stands
// for its inputs until a complete agreeing run on both targets replaces the
// ledger, or the inputs change.
func TestLawRefutationsAreSticky(t *testing.T) {
	passing := LawReceipt{ID: "Depth.finite@i64", Law: "Depth.finite", Provider: "i64", Status: "tested", Cases: 50, Digest: "e5"}
	receipts := func(target string) *LawReceipts {
		return &LawReceipts{Source: "s", Target: target, RootSeed: "0", Laws: []LawReceipt{passing}}
	}
	ledger := (*LawRefutations)(nil).ForInputs("s", "0")
	ledger.RecordDisagreements([]LawDisagreement{{Key: "Depth.finite@i64", Detail: `status differs (go "tested", js "refuted")`}})
	// A later single-target run passes the law; the ledger keeps it refuted
	// and reports the override.
	goRun := receipts("go")
	ledger.RecordRun(*goRun)
	if kept := ledger.Apply(goRun); len(kept) != 1 || goRun.Laws[0].Status != "refuted" {
		t.Fatalf("a single-target run cleared a cross-target refutation: kept %v, %+v", kept, goRun.Laws[0])
	}
	// The build verdict reads the ledger on its own, whatever the receipt.
	r := Compile(readLawsExample(t, "probes/deep.ef"))
	if !r.Checked {
		t.Fatalf("deep.ef: %v", lawDiagnosticCodes(r))
	}
	ledger.Source = r.UserSourceDigest()
	clean := &LawReceipts{Revision: r.Revision, Source: r.UserSourceDigest(), Target: "go", RootSeed: "0", Laws: []LawReceipt{passing}}
	if refusal, _ := r.LawBuildVerdict(clean, ledger); refusal == nil || !strings.HasPrefix(refusal.Error(), "EF172 a cross-target refutation stands") {
		t.Fatalf("a passing receipt overrode a standing refutation: %v", refusal)
	}
	if refusal, _ := r.LawBuildVerdict(nil, ledger); refusal == nil || !strings.HasPrefix(refusal.Error(), "EF172") {
		t.Fatalf("a missing receipt overrode a standing refutation: %v", refusal)
	}
	// New inputs: the old ledger does not apply.
	if fresh := ledger.ForInputs("t", "0"); len(fresh.Refutations) != 0 {
		t.Fatalf("a changed source digest inherited refutations: %+v", fresh)
	}
	if fresh := ledger.ForInputs(ledger.Source, "14"); len(fresh.Refutations) != 0 {
		t.Fatalf("another root seed inherited refutations: %+v", fresh)
	}
	if refusal, _ := r.LawBuildVerdict(clean, ledger.ForInputs("t", "0")); refusal != nil {
		t.Fatalf("an empty ledger refused a passing receipt: %v", refusal)
	}
	// A complete agreeing run replaces the ledger with what both agree on.
	agreed := (*LawRefutations)(nil).ForInputs(ledger.Source, "0")
	agreed.RecordRun(*receipts("go"))
	agreed.RecordRun(*receipts("js"))
	if len(agreed.Refutations) != 0 {
		t.Fatalf("an agreeing passing run left refutations: %+v", agreed)
	}
	// A single-target refutation holds on its own target only.
	own := (*LawRefutations)(nil).ForInputs("s", "0")
	refuted := receipts("js")
	refuted.Laws[0].Status, refuted.Laws[0].Counterexample = "refuted", "n = 1"
	own.RecordRun(*refuted)
	other := receipts("go")
	if kept := own.Apply(other); len(kept) != 0 {
		t.Fatalf("a js refutation was applied to go: %v", kept)
	}
	again := receipts("js")
	if kept := own.Apply(again); len(kept) != 1 || again.Laws[0].Counterexample != "n = 1" {
		t.Fatalf("a js refutation was not kept on js: %v %+v", kept, again.Laws[0])
	}
}

// A satisfaction bound to one target authorizes evidence on that target
// only (review 2, N2), and `target` is refused on a type (EF190).
func TestTargetBoundSatisfactionAuthorizesItsTargetOnly(t *testing.T) {
	sorted := readLawsExample(t, "sorted.ef")
	provider := strings.Replace(sorted, "User satisfies Order<User> cases 200 {", "GoOrder satisfies Order<User> cases 200 target go {", 1)
	if r := CompileFor(provider, "go"); !r.Checked {
		t.Fatalf("go-bound provider on go: %v", lawDiagnosticCodes(r))
	}
	js := CompileFor(provider, "js")
	found := false
	for _, d := range js.Diagnostics {
		found = found || d.Code == "EF181" && strings.Contains(d.Message, "compareUsers is bound to Order.compare only on go")
	}
	if js.Checked || !found {
		t.Fatalf("a go-bound provider minted on js: %v", js.Diagnostics)
	}
	typed := strings.Replace(sorted, "User satisfies Order<User> cases 200 {", "User satisfies Order<User> cases 200 target go {", 1)
	requireLawDiagnostic(t, typed, "EF190", "User is a type with one representation on both targets")
}

func TestLawBuildVerdictRestsEvidenceOnReceipts(t *testing.T) {
	r := Compile(readLawsExample(t, "sorted.ef"))
	if !r.Checked {
		t.Fatalf("sorted.ef: %v", lawDiagnosticCodes(r))
	}
	if refusal, _ := r.LawBuildVerdict(nil, nil); refusal == nil || !strings.HasPrefix(refusal.Error(), "EF174 evidence rests on laws with no current passing receipt") {
		t.Fatalf("a build that mints with no receipt was admitted: %v", refusal)
	}
	laws := []LawReceipt{}
	for _, instance := range r.Program.LawInstances {
		laws = append(laws, LawReceipt{ID: instance.ID(), Law: instance.LogicalID(), Provider: instance.Provider(), Status: "tested"})
	}
	current := &LawReceipts{Revision: r.Revision, Target: r.Target, RootSeed: CanonicalLawSeed, Laws: laws}
	if refusal, _ := r.LawBuildVerdict(current, nil); refusal != nil {
		t.Fatalf("a current passing receipt was refused: %v", refusal)
	}
	explored := *current
	explored.RootSeed = "14"
	if refusal, _ := r.LawBuildVerdict(&explored, nil); refusal == nil || !strings.Contains(refusal.Error(), "exploration seed 14") {
		t.Fatalf("an exploration receipt gated a build: %v", refusal)
	}
	partial := *current
	partial.Laws = laws[:1]
	if refusal, _ := r.LawBuildVerdict(&partial, nil); refusal == nil || !strings.Contains(refusal.Error(), "is absent") {
		t.Fatalf("a receipt missing a gating law was admitted: %v", refusal)
	}
	// Laws that gate no evidence only note a missing receipt.
	broken := Compile(readLawsExample(t, "codec.ef"))
	if refusal, notes := broken.LawBuildVerdict(nil, nil); refusal != nil || len(notes) != 1 || !strings.HasPrefix(notes[0], "EF173") {
		t.Fatalf("non-gating laws: refusal %v notes %v", refusal, notes)
	}
}

// The snapshot's default case refuses a node it has no plan for (review 2,
// N3); round 2 returned the host's value unchanged there.
func TestSnapshotRefusesUnplannedNodes(t *testing.T) {
	r := CompileFor(readLawsExample(t, "sorted.ef"), "js")
	if !r.Checked {
		t.Fatalf("sorted.ef: %v", lawDiagnosticCodes(r))
	}
	js, _ := r.jsEvidenceSupport()
	if strings.Contains(js, "default:return v") || !strings.Contains(js, `default:refuse("has no snapshot plan`) {
		t.Fatalf("the snapshot passes an unplanned node through:\n%s", js)
	}
}

func TestEffectExportBrandsTheSuccessValue(t *testing.T) {
	ref := &EvidenceRef{Name: "SortedBy", Index: "compareUsers"}
	got := brandResult("(arg_t: Trio) => Effect.Effect<Trio, never, never>", true, ref)
	if got != `(arg_t: Trio) => Effect.Effect<SortedBy<Trio, "compareUsers">, never, never>` {
		t.Fatalf("effect result branded as %s", got)
	}
	got = brandResult("(arg_t: Trio) => Trio", false, ref)
	if got != `(arg_t: Trio) => SortedBy<Trio, "compareUsers">` {
		t.Fatalf("pure result branded as %s", got)
	}
}

func cutBlock(t *testing.T, text, start, end string) string {
	t.Helper()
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

// stripLaws removes contracts and satisfactions, giving the program a
// reader would write without laws.
func stripLaws(t *testing.T, source string, satisfactions ...string) string {
	t.Helper()
	out := source
	for _, contract := range []string{"contract Order<T> {", "contract RoundTrip<T> {"} {
		if strings.Contains(out, contract) {
			out = cutBlock(t, out, contract, "\n}\n")
		}
	}
	for _, satisfaction := range satisfactions {
		out = cutBlock(t, out, satisfaction, "\n}\n")
	}
	if strings.Contains(out, "law ") || strings.Contains(out, "satisfies") {
		t.Fatal("strip left law syntax behind")
	}
	return out
}

// stripEvidence additionally removes evidence from order.ef: evidence types
// become carriers, the mint becomes its operand and the admission goes.
func stripEvidence(t *testing.T, source string) string {
	t.Helper()
	out := stripLaws(t, source, "User satisfies Order<User>", "Trio satisfies Order<Trio>")
	out = strings.Replace(out, "evidence SortedBy<S> by Order.compare\n", "", 1)
	out = strings.Replace(out, "admit SortedBy<Trio, compareUsers> by sortedTrio\n", "", 1)
	out = strings.Replace(out, "mint SortedBy<Trio, compareUsers>(sorted)", "sorted", 1)
	out = strings.ReplaceAll(out, "SortedBy<Trio, compareUsers>", "Trio")
	if strings.Contains(out, "SortedBy<") || strings.Contains(out, "mint ") || strings.Contains(out, "admit ") {
		t.Fatal("strip left evidence syntax behind")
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

func compileBoth(t *testing.T, with, without string) (*Result, *Result) {
	t.Helper()
	a, b := Compile(with), Compile(without)
	if !a.Checked || !b.Checked {
		t.Fatalf("with %v / without %v", lawDiagnosticCodes(a), lawDiagnosticCodes(b))
	}
	return a, b
}

func sameGoBuild(t *testing.T, with, without *Result) {
	t.Helper()
	goWith, err := with.GoApplication(GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	goWithout, err := without.GoApplication(GoGenerationBuild)
	if err != nil {
		t.Fatal(err)
	}
	if withoutRevision(string(goWith.Main)) != withoutRevision(string(goWithout.Main)) {
		t.Fatal("Go build output differs")
	}
	if strings.Contains(string(goWith.Main), "law__") {
		t.Fatal("Go build output names a law")
	}
}

// Laws erase: the Go build, the JavaScript entry, the JavaScript library
// and its declarations are byte-identical with and without them, apart from
// the source-revision header.
func TestLawsEraseFromBuildOutput(t *testing.T) {
	examples := map[string][]string{
		"order-broken.ef": {"User satisfies Order<User>"},
		"codec.ef":        {"accountJson satisfies RoundTrip<Account>", "halfJson satisfies RoundTrip<Profile>"},
	}
	for name, satisfactions := range examples {
		t.Run(name, func(t *testing.T) {
			source := readLawsExample(t, name)
			with, without := compileBoth(t, source, stripLaws(t, source, satisfactions...))
			sameGoBuild(t, with, without)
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
				if strings.Contains(jsWith+declWith, "__ef_law_") || strings.Contains(jsWith+declWith, "law ") {
					t.Fatalf("JavaScript surface %d names a law", surface)
				}
			}
			tests, err := with.EmitGoTests()
			if err != nil || !strings.Contains(tests, "efLaw_0(") {
				t.Fatalf("Go test harness lacks laws: %v", err)
			}
		})
	}
}

// Evidence erases inside the program: the Go build is identical, and the
// JavaScript differs only at exports whose signature carries evidence, which
// gain a boundary adapter (snapshot, admission check, deep freeze) and a
// branded result type. Every other line is identical.
func TestEvidenceErasesExceptAtTheHostBoundary(t *testing.T) {
	source := readLawsExample(t, "order.ef")
	with, without := compileBoth(t, source, stripEvidence(t, source))
	sameGoBuild(t, with, without)
	jsWith, declWith, err := with.emitJS(jsLibrary)
	if err != nil {
		t.Fatal(err)
	}
	jsWithout, declWithout, err := without.emitJS(jsLibrary)
	if err != nil {
		t.Fatal(err)
	}
	boundary := func(line string) bool {
		return strings.Contains(line, "__ef_export_") || strings.Contains(line, "__ef_snapshot") || strings.Contains(line, "__ef_deepFreeze") || strings.HasPrefix(line, "case ") || strings.HasPrefix(line, "switch(node.kind)") || strings.HasPrefix(line, "default:refuse(") || strings.Contains(line, "EfEvidence") || strings.HasPrefix(line, "export type SortedBy")
	}
	keep := func(text string, drop func(string) bool) string {
		out := []string{}
		for _, line := range strings.Split(withoutRevision(text), "\n") {
			if !drop(line) {
				out = append(out, line)
			}
		}
		return strings.Join(out, "\n")
	}
	exported := func(line string) bool {
		for _, name := range []string{"sortTrio", "search"} {
			if strings.Contains(line, "__ef_function_"+name+" as "+name) || strings.HasPrefix(line, "declare const __ef_function_"+name+":") {
				return true
			}
		}
		return false
	}
	if keep(jsWith, boundary) != keep(jsWithout, exported) {
		t.Fatal("JavaScript differs beyond the evidence boundary adapters")
	}
	if keep(declWith, boundary) != keep(declWithout, exported) {
		t.Fatal(".d.mts differs beyond the evidence boundary declarations")
	}
	if !strings.Contains(declWith, "declare const __ef_export_sortTrio: (arg_t: Trio) => SortedBy<Trio, \"compareUsers\">") || !strings.Contains(declWith, "declare const __ef_export_search: (arg_xs: Trio, arg_x: User) => boolean") {
		t.Fatalf("evidence projection:\n%s", declWith)
	}
}

// lawCallees lists, for every call in a block, the callee name expression's
// spelling and whether it resolved to a local binder.
func lawCallees(b *Block) []string {
	out := []string{}
	var expr func(*Expr)
	var block func(*Block)
	block = func(b *Block) {
		if b == nil {
			return
		}
		for _, s := range b.Statements {
			expr(s.Value)
			expr(s.Payload)
		}
	}
	expr = func(e *Expr) {
		if e == nil {
			return
		}
		if e.Kind == "call" && e.Left != nil && e.Left.Kind == "name" {
			where := "global"
			if e.Left.binding != nil {
				where = e.Left.binding.Kind
			}
			out = append(out, e.Left.Name+":"+where)
		}
		forEachExprChild(e, expr)
		block(e.Then)
		block(e.Else)
		for _, arm := range e.Arms {
			block(arm.Body)
		}
	}
	block(b)
	return out
}

// lawLabels lists the labelled constructions or calls of one kind in a
// block as head{label,...}.
func lawLabels(b *Block, kind string) string {
	out := []string{}
	var expr func(*Expr)
	var block func(*Block)
	block = func(b *Block) {
		if b == nil {
			return
		}
		for _, s := range b.Statements {
			expr(s.Value)
		}
	}
	expr = func(e *Expr) {
		if e == nil {
			return
		}
		if e.Kind == kind && len(e.Fields) > 0 && e.Left != nil {
			labels := []string{}
			for _, field := range e.Fields {
				labels = append(labels, field.Name)
			}
			out = append(out, e.Left.Name+"{"+strings.Join(labels, ",")+"}")
		}
		forEachExprChild(e, expr)
		block(e.Then)
		block(e.Else)
		for _, arm := range e.Arms {
			block(arm.Body)
		}
	}
	block(b)
	return strings.Join(out, " ")
}

// A law is checked once against its contract's typed entries, then
// specialized per satisfaction (review 4). An entry is a callable value of
// its declared type: positional, exact arity (EF106), whatever the
// provider's labels and defaults. Type parameters are abstract, the result
// is the built-in bool, and a specialization reports nothing when its check
// failed.
func TestLawCheckedOnceAgainstEntries(t *testing.T) {
	for _, probe := range []struct{ file, code, fragment string }{
		{"entry-labels.ef", "EF106", "callable values take positional arguments; remove label x"},
		{"entry-arity.ef", "EF106", "incorrect callback argument count"},
		{"result-bool.ef", "EF106", "body returns i64; expected bool"},
		{"type-constructor.ef", "EF002", "T is a contract type parameter in this law"},
		{"evidence-parameter.ef", "EF171", "quantifies s: Same<i64, nope>, which has no generator"},
	} {
		for _, target := range []string{"go", "js"} {
			r := CompileFor(readLawsExample(t, "probes/"+probe.file), target)
			found := false
			for _, d := range r.Diagnostics {
				found = found || d.Code == probe.code && strings.Contains(d.Message, probe.fragment)
			}
			if r.Checked || !found {
				t.Fatalf("%s on %s: want %s %q, got %v", probe.file, target, probe.code, probe.fragment, lawDiagnosticCodes(r))
			}
		}
	}
	// The specialization of a failed check reports nothing: one diagnostic,
	// in the contract's terms.
	if r := Compile(readLawsExample(t, "probes/entry-arity.ef")); len(r.Diagnostics) != 1 {
		t.Fatalf("entry-arity.ef: want only the law check's diagnostic, got %v", lawDiagnosticCodes(r))
	}
	// A positional, exact-arity call is accepted for any provider.
	if r := Compile(readLawsExample(t, "probes/entry-positional.ef")); !r.Checked {
		t.Fatalf("entry-positional.ef: %v", lawDiagnosticCodes(r))
	}
	// A law is checked even when nothing satisfies its contract.
	unsatisfied := "contract Eq<T> {\n same: fn(T, T) -> bool\n law reflexive(a: T) {\n same(a, 1)\n }\n}\neffect fn main() -> bool {\n true\n}\n"
	requireLawDiagnostic(t, unsatisfied, "EF106", "callback argument has incompatible type")
	// Equality on an abstract type is not assumed: a law takes it as an
	// entry, as a Haskell class law takes Eq.
	requireLawDiagnostic(t, "contract Eq<T> {\n same: fn(T, T) -> bool\n law reflexive(a: T) {\n a == a\n }\n}\n", "EF106", "operator requires matching primitive values")
	// A codec entry is the effra/json witness of its type: its operations
	// are effect callables, a bare use is refused, and a binding must derive
	// the entry's type with the witness's rows.
	codec := readLawsExample(t, "codec.ef")
	if r := Compile(codec); !r.Checked {
		t.Fatalf("codec.ef: %v", lawDiagnosticCodes(r))
	}
	bare := strings.Replace(codec, "let text = run codec.encode(value)", "let held = codec\n        let text = run codec.encode(value)", 1)
	requireLawDiagnostic(t, bare, "EF177", "codec is the contract entry RoundTrip.codec of type Json.Codec<T>")
	swapped := strings.Replace(codec, "accountJson satisfies RoundTrip<Account> cases 200 {\n    codec = accountJson", "accountJson satisfies RoundTrip<Account> cases 200 {\n    codec = halfJson", 1)
	if swapped == codec {
		t.Fatal("codec.ef changed shape; update the swapped-codec case")
	}
	requireLawDiagnostic(t, swapped, "EF177", "entry codec has type Json.Codec<Account>, but halfJson is a Json.Codec<Profile>")
	// A codec whose transformation raises more than the witness's row does
	// not satisfy Json.Codec<T>, and its law instance is not specialized: EF177
	// is the only diagnostic.
	rows := strings.Replace(codec, "fn readHalf(wire: ProfileWire) -> Profile {", "effect fn readHalf(wire: ProfileWire) -> Profile raises { Bad } {", 1)
	rows = strings.Replace(rows, "record ProfileWire {", "error Bad {\n    why: string\n}\n\nrecord ProfileWire {", 1)
	r := Compile(rows)
	if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "EF177" || !strings.Contains(r.Diagnostics[0].Message, "halfJson.decode raises {Bad, JsonDecodeFailure}") {
		t.Fatalf("codec with a wider row: %v", lawDiagnosticCodes(r))
	}
}

// requireOnly compiles source for both targets and requires exactly one
// diagnostic, with this code and fragment: a refusal is reported once.
func requireOnly(t *testing.T, name, source, code, fragment string) {
	t.Helper()
	for _, target := range []string{"go", "js"} {
		r := CompileFor(source, target)
		if len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != code || !strings.Contains(r.Diagnostics[0].Message, fragment) {
			t.Fatalf("%s on %s: want only %s %q, got %v", name, target, code, fragment, lawDiagnosticCodes(r))
		}
	}
}

// requireChecks compiles source for both targets and requires no diagnostic.
func requireChecks(t *testing.T, name, source string) {
	t.Helper()
	for _, target := range []string{"go", "js"} {
		if r := CompileFor(source, target); !r.Checked {
			t.Fatalf("%s on %s: %v", name, target, lawDiagnosticCodes(r))
		}
	}
}

// Review 5. The codec witness is known by the identity its qualified name
// resolves to through the imports (Major 1); every entry binding is resolved
// and typed, whatever the entry's kind (m1); and the law check's
// synthesized types are typed nodes no contract parameter substitutes (m2).
func TestLawWitnessIdentityAndEntryBindings(t *testing.T) {
	// Major 1 (b03): a user record spelled Codec is the user's type, an
	// ordinary value entry, and answers exactly as the same record spelled
	// Container does.
	spelled := readLawsExample(t, "probes/witness-spelling.ef")
	requireOnly(t, "b03", spelled, "EF177", "entry box has type Codec<i64>, but sameI has type fn(i64, i64) -> bool")
	requireOnly(t, "b03b", strings.ReplaceAll(spelled, "Codec", "Container"), "EF177", "entry box has type Container<i64>, but sameI has type fn(i64, i64) -> bool")
	// The witness imported under another alias is the same witness.
	codec := readLawsExample(t, "codec.ef")
	aliased := strings.ReplaceAll(strings.Replace(codec, `import Json "effra/json"`, `import J "effra/json"`, 1), " Json.", " J.")
	if aliased == codec || strings.Contains(aliased, " Json.") {
		t.Fatal("codec.ef changed shape; update the aliased case")
	}
	requireChecks(t, "aliased witness", aliased)
	// A qualified bundled type that is not a witness stays a value entry of
	// that type: the declaration decides, not the qualified form.
	bundled := strings.Replace(spelled, "record Codec<X: type> {\n    v: X\n}\n", "import Data \"effra/data\"\n", 1)
	bundled = strings.Replace(bundled, "box: Codec<T>", "box: Data.Option<T>", 1)
	requireOnly(t, "effra/data Option", bundled, "EF177", "entry box has type Option<i64>, but sameI has type fn(i64, i64) -> bool")
	// The witness type names only a contract entry's type.
	outside := codec + "\nfn held(c: Json.Codec<Account>) -> bool {\n    true\n}\n"
	requireLawDiagnostic(t, outside, "EF126", "effra/json.Codec is the witness type of effra/json.codec: it names only a contract entry's type")

	// m1 (b06): a value entry is typed even when no law uses it.
	value := readLawsExample(t, "probes/value-entry.ef")
	requireOnly(t, "b06", value, "EF177", "entry unit has type i64, but Name is a const of type string: a parameter default, not a value")
	requireOnly(t, "b06c", strings.Replace(value, "unit = Name", "unit = DoesNotExist", 1), "EF177", "entry unit has type i64, but DoesNotExist names no declaration")
	used := strings.Replace(value, `const Name: string = "x"`, "const Name: i64 = 1", 1)
	used = strings.Replace(used, "        same(a, a)", "        let s = same(unit, unit)\n        same(a, a)", 1)
	requireOnly(t, "b06d", used, "EF177", "entry unit has type i64, but Name is a const of type i64: a parameter default, not a value")
	for _, kind := range []struct{ binding, fragment string }{
		{"Unital", "Unital names no declaration"},
		{"main", "main has type effect fn() -> bool"},
		{"Plan", "Plan is a type, not a value"},
	} {
		source := strings.Replace(value, "unit = Name", "unit = "+kind.binding, 1) + "\nenum Plan {\n    Free\n}\n"
		requireOnly(t, "value entry bound to "+kind.binding, source, "EF177", kind.fragment)
	}
	// An unknown entry type is a contract defect, refused once by the law
	// check; an unknown type argument is a satisfaction defect, refused once
	// for the argument, not once per entry that uses it.
	requireOnly(t, "unknown entry type", strings.Replace(value, "    unit: T", "    unit: Foo<T>", 1), "EF102", "unknown or unsupported value type Foo<T@Unital>")
	requireOnly(t, "unknown type argument", strings.Replace(value, "Unital<i64>", "Unital<Foo>", 1), "EF102", "i64 satisfies Unital with type argument Foo, which names no known type")
	requireOnly(t, "witness arity", strings.Replace(codec, "codec: Json.Codec<T>", "codec: Json.Codec<T, T>", 1), "EF002", "expected the end of Json.Codec's one type argument, found ,")
	function := readLawsExample(t, "probes/value-entry-function.ef")
	requireChecks(t, "value entry at a function type", function)
	requireOnly(t, "value entry at another function type", strings.Replace(function, "Holds<fn(i64) -> i64>", "Holds<fn(i64) -> bool>", 1), "EF177", "entry unit has type fn(i64) -> bool, but inc has type fn(i64) -> i64")

	// m2 (c1-c3): the wire type is built from the derivation, outside the
	// substitution, so a contract parameter spelled string does not capture
	// it in either direction.
	compare := strings.Replace(codec, "        let text = run codec.encode(value)\n", "        let text = run codec.encode(value)\n        let isEmpty = text == \"\"\n", 1)
	if compare == codec {
		t.Fatal("codec.ef changed shape; update the wire cases")
	}
	requireChecks(t, "c1", compare)
	toString := func(source string) string {
		for _, r := range [][2]string{{"RoundTrip<T>", "RoundTrip<string>"}, {"Json.Codec<T>", "Json.Codec<string>"}, {"same: fn(T, T)", "same: fn(string, string)"}, {"(value: T)", "(value: string)"}} {
			source = strings.Replace(source, r[0], r[1], 1)
		}
		return source
	}
	requireChecks(t, "c2", toString(compare))
	decodeValue := strings.Replace(codec, "        let text = run codec.encode(value)\n", "        let text = run codec.encode(value)\n        let back = run codec.decode(value)\n", 1)
	requireOnly(t, "c3", toString(decodeValue), "EF106", "callback argument has incompatible type")
	requireOnly(t, "c4", decodeValue, "EF106", "callback argument has incompatible type")
}

// Law bodies are elaborated binding-aware (review 3, P1): a contract entry
// resolves through the law's enclosing entry scope to the declaration its
// satisfaction binds, so no parameter, local, pattern binder, label or named
// argument can capture it or be rewritten, whatever its spelling.
func TestLawEntriesResolveByBinding(t *testing.T) {
	for _, probe := range []struct{ file, want string }{
		{"capture-callable.ef", "sameI:global"},
		{"capture-local.ef", "sameI:global"},
		{"capture-parameter.ef", "sameI:global"},
		{"capture-binder.ef", "sameI:global"},
		{"capture-record-label.ef", "sameI:global"},
		{"capture-named-argument.ef", "pick:global sameI:global"},
		{"capture-nested.ef", "sameI:global sameI:global sameI:global"},
		{"capture-type-parameter.ef", "sameI:global"},
	} {
		for _, target := range []string{"go", "js"} {
			r := CompileFor(readLawsExample(t, "probes/"+probe.file), target)
			if !r.Checked {
				t.Fatalf("%s on %s: %v", probe.file, target, lawDiagnosticCodes(r))
			}
			law := r.Program.LawInstances[0].Function
			if got := strings.Join(lawCallees(law.Body), " "); got != probe.want {
				t.Fatalf("%s on %s: callees %q, want %q", probe.file, target, got, probe.want)
			}
			for _, call := range lawCallees(law.Body) {
				if name, _, _ := strings.Cut(call, ":"); r.Program.semantic.functions[name] == nil {
					t.Fatalf("%s on %s: %s resolved to no declaration", probe.file, target, name)
				}
			}
			// The law check resolves the same references to the entry's
			// parameter, a callable value of the entry's declared type.
			check := r.Program.LawChecks[0].Function
			want := strings.ReplaceAll(probe.want, "sameI:global", "Eq.same:parameter")
			if got := strings.Join(lawCallees(check.Body), " "); got != want {
				t.Fatalf("%s on %s: law check callees %q, want %q", probe.file, target, got, want)
			}
		}
	}
	// A record label and a named argument are not references: elaboration
	// keeps their spelling, so the label names Probe's field same and the
	// argument binds pick's parameter same (review 4, o4).
	label := Compile(readLawsExample(t, "probes/capture-record-label.ef"))
	if !label.Checked {
		t.Fatalf("capture-record-label.ef: %v", lawDiagnosticCodes(label))
	}
	if got := lawLabels(label.Program.LawInstances[0].Function.Body, "construct"); got != "Probe{same}" {
		t.Fatalf("capture-record-label.ef: construct labels %q, want Probe{same}", got)
	}
	named := Compile(readLawsExample(t, "probes/capture-named-argument.ef"))
	if !named.Checked {
		t.Fatalf("capture-named-argument.ef: %v", lawDiagnosticCodes(named))
	}
	if got := lawLabels(named.Program.LawInstances[0].Function.Body, "call"); got != "pick{same}" {
		t.Fatalf("capture-named-argument.ef: call labels %q, want pick{same}", got)
	}
	// The entry is a binder of the law's enclosing scope: a let cannot
	// redeclare it, and a law cannot call a law.
	requireLawDiagnostic(t, readLawsExample(t, "probes/capture-entry-let.ef"), "EF101", "same is the contract entry Eq.same, a binder of every law of its contract")
	requireLawDiagnostic(t, readLawsExample(t, "probes/capture-law-call.ef"), "EF178", "reflexive is the law Eq.reflexive, and a law is not a value")
	// An entry binds a declaration named on its own.
	requireLawDiagnostic(t, lawEvidencePrelude+"User satisfies Order<User> cases 10 {\n compare = compareUsers(a)\n}\n", "EF002", "entry compare binds a declaration, named on its own")
	// A type parameter is a whole type in a type position.
	requireLawDiagnostic(t, strings.Replace(lawEvidencePrelude, "law reflexive(a: T) {", "law reflexive(a: T.x) {", 1)+lawSatisfied, "EF002", "contract type parameter T names a whole type")
}

// EF190 decides by the subject's declaration kind, so a generic record or
// enum is a type too (review 3, p3).
func TestTargetIsRefusedOnGenericTypes(t *testing.T) {
	for _, decl := range []string{"record Box<T: type> { v: T }", "enum Box<T: type> { Empty; Full { v: T } }"} {
		source := decl + `
contract Eq<T> {
    same: fn(T, T) -> bool
    law reflexive(a: T) {
        same(a, a)
    }
}
fn sameBox(a: Box<i64>, b: Box<i64>) -> bool {
    true
}
Box satisfies Eq<Box<i64>> cases 5 target go {
    same = sameBox
    trusted reflexive: "a trusted law needs no generator"
}
effect fn main() -> bool {
    true
}
`
		for _, target := range []string{"go", "js"} {
			r := CompileFor(source, target)
			found := false
			for _, d := range r.Diagnostics {
				found = found || d.Code == "EF190" && strings.Contains(d.Message, "Box is a type with one representation on both targets")
			}
			if !found {
				t.Fatalf("%s on %s: no EF190: %v", decl, target, lawDiagnosticCodes(r))
			}
		}
	}
}

// Evidence rests on every satisfaction that binds its index, never on the
// first one declared (review 3, q1).
func TestEverySatisfactionOfAnIndexGatesEvidence(t *testing.T) {
	mint := "fn sortTrio(t: Trio) -> SortedBy<Trio, compareUsers> {\n mint SortedBy<Trio, compareUsers>(t)\n}\n"
	lawful := "User satisfies Order<User> cases 10 {\n compare = compareUsers\n}\n"
	open := "Twin satisfies Order<User> cases 10 {\n compare = compareUsers\n unresolved reflexive: \"needs a fixture\"\n}\n"
	for _, order := range [][2]string{{lawful, open}, {open, lawful}} {
		requireLawDiagnostic(t, lawEvidencePrelude+order[0]+order[1]+mint, "EF181", "Twin satisfies Order with law reflexive unresolved")
	}
	twin := strings.Replace(open, " unresolved reflexive: \"needs a fixture\"\n", "", 1)
	r := Compile(lawEvidencePrelude + lawful + twin + mint + "admit SortedBy<Trio, compareUsers> by sortedTrio\n")
	if !r.Checked {
		t.Fatalf("two lawful satisfactions: %v", lawDiagnosticCodes(r))
	}
	laws := []LawReceipt{}
	for _, instance := range r.Program.LawInstances {
		if instance.Provider() == "User" {
			laws = append(laws, LawReceipt{ID: instance.ID(), Law: instance.LogicalID(), Provider: instance.Provider(), Status: "tested"})
		}
	}
	current := &LawReceipts{Revision: r.Revision, Target: r.Target, RootSeed: CanonicalLawSeed, Laws: laws}
	if refusal, _ := r.LawBuildVerdict(current, nil); refusal == nil || !strings.Contains(refusal.Error(), "Order.reflexive@Twin is absent") {
		t.Fatalf("a mint rested on the first satisfaction only: %v", refusal)
	}
}

// A ledger that exists but cannot be read as one is an error, never an empty
// ledger (review 3, p1).
func TestLawRefutationsDecodeStrictly(t *testing.T) {
	valid := `{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[{"key":"Depth<i64>.finite@i64","target":"both","failure":"x"},{"key":"k","id":"Depth.finite@i64","target":"go","failure":"returned false"}]}`
	if ledger, err := DecodeLawRefutations([]byte(valid)); err != nil || len(ledger.Refutations) != 2 {
		t.Fatalf("a valid ledger was refused: %v", err)
	}
	for _, bad := range []string{
		`{`,
		``,
		`[]`,
		`{"schemaVersion":1}`,
		`{"schemaVersion":2,"source":"s","rootSeed":"0","refutations":[]}`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[],"extra":true}`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[{"key":"k","target":"wasm","failure":"x"}]}`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[{"key":"k","target":"go","failure":"x"}]}`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[{"target":"both","failure":"x"}]}`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[]} {}`,
		// Decoder.More misses a stray closing token (review 4, m4).
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[]} }`,
		`{"schemaVersion":1,"source":"s","rootSeed":"0","refutations":[]} ]`,
		`null`,
	} {
		if _, err := DecodeLawRefutations([]byte(bad)); err == nil {
			t.Fatalf("a malformed ledger decoded: %s", bad)
		}
	}
	if _, err := DecodeLawRefutations([]byte(valid + "\n")); err != nil {
		t.Fatalf("a ledger with a trailing newline was refused: %v", err)
	}
}

// A receipt that exists but cannot be read as one is an error, never a zero
// receipt read as stale (review 4, m3).
func TestLawReceiptsDecodeStrictly(t *testing.T) {
	law := `{"id":"Eq.reflexive@i64","law":"Eq<i64>.reflexive","provider":"i64","status":"tested","seed":1,"cases":20,"digest":"0a","shrinkEvaluations":0}`
	header := `"schemaVersion":2,"revision":"r","source":"s","target":"go","rootSeed":"0"`
	valid := `{` + header + `,"laws":[` + law + `]}`
	if receipts, err := DecodeLawReceiptFile([]byte(valid + "\n")); err != nil || len(receipts.Laws) != 1 {
		t.Fatalf("a valid receipt was refused: %v", err)
	}
	for _, bad := range []string{
		`null`,
		`{}`,
		`{`,
		``,
		`[]`,
		`{` + header + `}`,
		`{` + header + `,"laws":[],"extra":1}`,
		`{` + header + `,"laws":[]} }`,
		`{` + header + `,"laws":[]} ]`,
		strings.Replace(valid, `"schemaVersion":2`, `"schemaVersion":1`, 1),
		strings.Replace(valid, `"target":"go"`, `"target":"wasm"`, 1),
		strings.Replace(valid, `"revision":"r"`, `"revision":""`, 1),
		strings.Replace(valid, `"status":"tested"`, `"status":"passed"`, 1),
		strings.Replace(valid, `"provider":"i64"`, `"provider":""`, 1),
		strings.Replace(valid, `"status":"tested"`, `"status":"trusted"`, 1),
		strings.Replace(valid, `"digest":"0a"`, `"digest":""`, 1),
		strings.Replace(valid, `"shrinkEvaluations":0`, `"shrinkEvaluations":0,"extra":1`, 1),
	} {
		if _, err := DecodeLawReceiptFile([]byte(bad)); err == nil {
			t.Fatalf("a malformed receipt decoded: %s", bad)
		}
	}
}

// A receipt from ef test --live never gates a build (review 3, q2).
func TestLiveReceiptsNeverGate(t *testing.T) {
	r := Compile(readLawsExample(t, "sorted.ef"))
	if !r.Checked {
		t.Fatalf("sorted.ef: %v", lawDiagnosticCodes(r))
	}
	laws := []LawReceipt{}
	for _, instance := range r.Program.LawInstances {
		laws = append(laws, LawReceipt{ID: instance.ID(), Law: instance.LogicalID(), Provider: instance.Provider(), Status: "tested"})
	}
	live := &LawReceipts{Revision: r.Revision, Target: r.Target, RootSeed: CanonicalLawSeed, Live: true, Laws: laws}
	if refusal, _ := r.LawBuildVerdict(live, nil); refusal == nil || !strings.Contains(refusal.Error(), "ef test --live") {
		t.Fatalf("a live receipt gated a build: %v", refusal)
	}
}
