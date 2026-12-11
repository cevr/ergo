# OFF-GO-DELETE-STDLIB-STD (branch ember/off-go-delete-stdlib-std, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestEachModuleChecks, TestCallsToEachFunctionCheck, TestContextPackagesSurface, TestEachExternHasItsGoBody, TestStdTypesBindRuntimeTypes, TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes, TestStdHostProvidersHaveAuthority, TestStdHostHandOuts, TestStdHostHandOutChains, TestProgramPackagesHaveNoHostProvider of internal/stage0/stdlib/std_test.go (the file's other declarations are used by other Go tests and stay) kills 1 ledger rows of Ergo packages (std/io) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-STD-IO. This unit deletes the Go it replaced, so no Go twin stays behind. These rows name it beside an Ergo killer; drop only that killer: `types-rule-admits-made`, `types-rule-union-unbound`.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-STD-IO (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestEachModuleChecks` (internal/stage0/stdlib/std_test.go): TestEachModuleChecks checks each v1 package with the checker that checks user code, so no std declaration is a compiler branch.
- `TestCallsToEachFunctionCheck` (internal/stage0/stdlib/std_test.go): TestCallsToEachFunctionCheck checks a program that imports each v1 package and calls each function and each operation it declares; and, as a control, that the signatures carry their rows: a Push whose failure is not handled is refused.
- `TestContextPackagesSurface` (internal/stage0/stdlib/std_test.go): TestContextPackagesSurface: trace exports the two declarations of G1, Current and Span, whose value type span is unexported (the rest of trace is its wide events, OBS-1; log's logging API is stdlib.md log); trace's and log's values bind through with by the context-binding protocol and their reads check in a program with no capability.
- `TestEachExternHasItsGoBody` (internal/stage0/stdlib/std_test.go): TestEachExternHasItsGoBody ties each extern declaration of the v1 packages, and each operation of a type such an extern returns, to the Go body that implements it, read from the embedded runtime source as the lowering reads it (v1.BodyOf). The body's parameters after its hidden ones stand for the Ergo parameters, one each, with a Go function for a function parameter; its results are the Ergo results and error when the Ergo signature has an error row; and a function whose result holds a Task takes the caller's frame, the hidden destination (Tasks rule 8).
- `TestStdTypesBindRuntimeTypes` (internal/stage0/stdlib/std_test.go): TestStdTypesBindRuntimeTypes: a record type declared in a v1 package, which is not an operations type, is the exported runtime/v1 struct type of the same name with the same fields, and an error type's Go text is its Ergo name (docs/spec/stdlib.md, Types). So the lowering binds queue.Closed to v1.Closed, the value Push and Pop return, and a catch of queue.Closed matches it; it never generates a fresh error type for it.
- `TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes` (internal/stage0/stdlib/std_test.go): TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes is the smallest fixture of the record rule of TestStdTypesBindRuntimeTypes: Built, which no extern returns, is the program's declaration, and so is Either, a union; Made, which an extern returns and which names no Go type, still fails, since a Go body makes the value that a catch or match waits for.
- `TestStdHostProvidersHaveAuthority` (internal/stage0/stdlib/std_test.go): TestStdHostProvidersHaveAuthority is host-authority H1's structural guard (stdlib.md, Host packages): a std defined type T, whatever its underlying type, is a host provider when a function whose first parameter is T reaches the host, that is, it is a std extern whose Go body is not a pure runtime/v1 body, or its body names such a function of its package (at any depth). Every host provider has construction authority, so no other package builds one, and each exported function of every std package whose signature mentions T or a record T needs (check.Authorities), at any depth (check.Mentions), lists Ambient in its written row or takes a parameter of one of them; no exported let or named context mentions one (fu-ambient-ctor r5; TestStdHostHandOuts). Whether another package builds T is one checker fact, check.Buildable (fu-constructible): a basic type, a slice and a Map always (a literal, an empty literal or the zero value holds no element that needs authority); a union when some variant is (a variant value is a value of the union, and a union has no zero value, types.md Unions 3); a record when it has no unexported field and each field is, so an exported []Cap field of authority records lets another package build it from an empty slice. An open operation type is built (another package implements it); a sealed one when a type of its package that implements it is (fu-hostguard2). Program packages have their own guard, TestProgramPackagesHaveNoHostProvider. So a later host package (io, clock) follows the rule, or this test names it. The set found today is pinned, and a fixture table with one provider per kind checks the walk and the rule.
- `TestStdHostHandOuts` (internal/stage0/stdlib/std_test.go): TestStdHostHandOuts is fu-ambient-ctor's guard: a host provider that holds Cap by value, `type Host { C Cap }` with `type Cap { root string }`, is built by any package that gets a Cap. So the guard asks every exported function, let and named context of the provider's package that mentions Host or Cap, at any depth of its type, to list Ambient or take a Host or a Cap (fu-ambient-ctor r5). For each generated shape and each mode, the violations are the model's: a mode that is not guarded is reported when the shape's base is Host, or Cap and the form needs Cap.
- `TestStdHostHandOutChains` (internal/stage0/stdlib/std_test.go): TestStdHostHandOutChains is fu-ambient-ctor r2's guard (batch-10 verifier M1): a parameter is authority only when another package cannot obtain its value without authority, through any chain of the package's exported functions. Each case is a chain of records with authority T1..Tk (k = 1..3): Make1() T1, Make<i>(_ P) T<i> for a parameter P over T<i-1>, and Wrap(_ P) Host, where Host has an unexported field and NewHost needs Ambient. P is T<i-1> itself, a record with an exported field of it, or a union whose other variant holds a record that is never handed out. Each Make may need Ambient, and hands out its T<i> as its result, as its failure, to a function its caller supplies (fu-ambient-ctor r3: a failure is a hand-out too), or to an operation of its needs row (r4: the caller binds that capability). The functions are declared from Wrap down to Make1, so one pass over them in source order does not reach Wrap. The model until r4: Wrap is reported exactly when no link needs Ambient. The r5 rule asks no chain question: Wrap mentions Host and its parameter is not a Host, so it is reported in every chain, and no Make<i> is (T<i> is neither Host nor a record Host needs). The chains stay as a check that no link's form changes that.
- `TestProgramPackagesHaveNoHostProvider` (internal/stage0/stdlib/std_test.go): TestProgramPackagesHaveNoHostProvider is the host guard over program packages (fu-hostguard2). A program package binds no Go that reaches the host: an extern of runtime/v1 is S108 and one outside the pure allowlist is S109 (check, externTargetRefusal). So a program package the checker accepts has no host provider of its own, by the same walk as std's; it reaches the host only through a std provider it is given or holds, and that provider's construction authority is std's (a program record holding fs.Host is not Buildable outside fs). Each row is a program package: either the checker refuses it with the named code, or it checks clean and the walk finds no host provider.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestEachModuleChecks|TestCallsToEachFunctionCheck|TestContextPackagesSurface|TestEachExternHasItsGoBody|TestStdTypesBindRuntimeTypes|TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes|TestStdHostProvidersHaveAuthority|TestStdHostHandOuts|TestStdHostHandOutChains|TestProgramPackagesHaveNoHostProvider)\(' -- 'internal/stage0/stdlib/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestEachModuleChecks|TestCallsToEachFunctionCheck|TestContextPackagesSurface|TestEachExternHasItsGoBody|TestStdTypesBindRuntimeTypes|TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes|TestStdHostProvidersHaveAuthority|TestStdHostHandOuts|TestStdHostHandOutChains|TestProgramPackagesHaveNoHostProvider' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
E=json.loads(sys.argv[1]);dl=set(E['del']);bad=[]
def nk(k):
  p,_,t=k.partition(':');return p+':'+t.split('/')[0]
def ergo(k):
  p=k.split(':')[0];return ':law:' in k or (p!='examples' and not p.startswith(('internal/','cmd/','scripts/','runtime')))
for L,n,m,*x in E['rows']:
  try:
    d=json.load(open(L))
  except Exception:
    d=[]
  rs=[r for r in (d['mutants'] if isinstance(d,dict) else d) if r['name']==n]
  if m=='gone':
    bad+=[L+': '+n+' still here'] if rs else [];continue
  if len(rs)!=1:
    bad.append(L+': no row '+n);continue
  if m=='gap':
    r=rs[0];bad+=[L+': '+n+' is not the go-tree gap row'] if r.get('killers') or r.get('gap')!='go-tree: '+x[0]+'; goes with the Go' or any(nk(k) in dl for k in r.get('anchor',{}).get('tests',[])) else [];continue
  ks=rs[0].get('killers',[])+rs[0].get('anchor',{}).get('tests',[])
  if any(nk(k) in dl for k in ks) or (m=='ergo' and not (rs[0].get('killers') and all(ergo(k) for k in ks))):
    bad.append(L+': '+n+' still names a Go killer')
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/stage0/stdlib:TestEachModuleChecks","internal/stage0/stdlib:TestCallsToEachFunctionCheck","internal/stage0/stdlib:TestContextPackagesSurface","internal/stage0/stdlib:TestEachExternHasItsGoBody","internal/stage0/stdlib:TestStdTypesBindRuntimeTypes","internal/stage0/stdlib:TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes","internal/stage0/stdlib:TestStdHostProvidersHaveAuthority","internal/stage0/stdlib:TestStdHostHandOuts","internal/stage0/stdlib:TestStdHostHandOutChains","internal/stage0/stdlib:TestProgramPackagesHaveNoHostProvider"],"rows":[["std/io/testdata/mutants.json","auth-io-host-unsealed","nodel"],["internal/stage0/stdlib/testdata/mutants.json","types-rule-admits-made","gap","internal/stage0/stdlib/std_test.go"],["internal/stage0/stdlib/testdata/mutants.json","types-rule-union-unbound","gap","internal/stage0/stdlib/std_test.go"]]}' && go vet ./internal/stage0/stdlib; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestEachModuleChecks, TestCallsToEachFunctionCheck, TestContextPackagesSurface, TestEachExternHasItsGoBody, TestStdTypesBindRuntimeTypes, TestRuntimeTypeRuleAdmitsOnlyWhatNoExternMakes, TestStdHostProvidersHaveAuthority, TestStdHostHandOuts, TestStdHostHandOutChains, TestProgramPackagesHaveNoHostProvider and every declaration of internal/stage0/stdlib/std_test.go that only they use; keep what other tests use (isExportedName, hostProviderTypes, hostAuthorityViolations, hostAuthorityViolationsIn, rowHasAmbient). Drop the deleted tests from the killers and anchors of the rows that still name them.
2c. Go-tree rows: these rows' mutants sit in Go code that only the deleted tests kill. Per the ruling below each row STAYS: set its killers to [], drop the deleted tests from its anchor.tests, and set "gap" to exactly the text given: `types-rule-admits-made` (internal/stage0/stdlib/testdata/mutants.json; gap `go-tree: internal/stage0/stdlib/std_test.go; goes with the Go`), `types-rule-union-unbound` (internal/stage0/stdlib/testdata/mutants.json; gap `go-tree: internal/stage0/stdlib/std_test.go; goes with the Go`). List them in your report.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none
- docs/spec/stdlib.md: lines 101, 212, 2757, 3235: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- internal/stage0/stdlib/handout_packages_test.go: line 25: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- runtime/v1/timetext.go: line 14: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- scripts/land/land.sh: line 834: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/code/fs.ergo: line 29: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/config/config.ergo: line 134: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/fs/mapped/mapped.ergo: line 49: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/prelude.ergo: line 21: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)
- std/time/clock.ergo: line 157: reword only the sentence that names a deleted test (name the Ergo law or test that now holds it)

## Writable
internal/stage0/stdlib/std_test.go, std/io/testdata/mutants.json, internal/stage0/stdlib/testdata/mutants.json, docs/spec/stdlib.md, internal/stage0/stdlib/handout_packages_test.go, runtime/v1/timetext.go, scripts/land/land.sh, std/code/fs.ergo, std/config/config.ergo, std/fs/mapped/mapped.ergo, std/prelude.ergo, std/time/clock.ergo. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/stage0/stdlib && go test -count=1 -run '^$' ./internal/stage0/stdlib`
2. `go run ./scripts/mutants -check-apply std/io`, `go run ./scripts/mutants -check-apply internal/stage0/stdlib`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-stdlib-std (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-STDLIB-STD, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
