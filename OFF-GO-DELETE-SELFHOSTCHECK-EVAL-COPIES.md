# OFF-GO-DELETE-SELFHOSTCHECK-EVAL-COPIES (branch ember/off-go-delete-selfhostcheck-eval-copies, base bd51a4b56048e4c6c5e384191411713e5f3e8f47 = origin wf10-keep/base506)

## Why
The Go tests TestEvalHotPathsCopyNoTreeAndNoVM, TestEvalWalkCopiesNoBuilderAndNoTypeStore, TestEvalVMCopiesNoTypePool of internal/selfhostcheck/eval_copies_test.go (the file's other declarations are used by other Go tests and stay) kills 8 ledger rows of Ergo packages (compiler/eval) and no Ergo law stood beside them. The re-point units it depends on move every such row onto Ergo killers: OFF-GO-REPOINT-COMPILER-EVAL. This unit deletes the Go it replaced, so no Go twin stays behind.

## Ruling of the Ergo root (verbatim; it governs the rows below)
RULE: such a row STAYS, with killers [] and a gap text that says its code is Go the roadmap's last milestone deletes ("go-tree: <file>; goes with the Go") ... It is not deleted alone, because that would hide that the code is no longer judged, and the Go test is not kept for it. Each head's report lists these rows, so planner K's deletion units take row and code out together. ONE EXCEPTION: when the mutant sits in the oracle, internal/stage0/lower or internal/stage0/check, the Go test stays (the unit leaves that test alone and says so) until the agreement run stops reading the Go route.

## Depends on
OFF-GO-REPOINT-COMPILER-EVAL (all merged into your base, or merge their heads origin ember/<id in lower case> first). Until then the Done stays red on their rows.

## What the Go tests hold (their doc comments)
- `TestEvalHotPathsCopyNoTreeAndNoVM` (internal/selfhostcheck/eval_copies_test.go): TestEvalHotPathsCopyNoTreeAndNoVM is the counting guard of the self-hosted evaluator's two hot paths (wf10 COMPILER-EVAL-HOT-PATHS-COPY-NO-TREE-AND-NO-VM): in the Go that compiler/cmd/evaldump lowers to, no compiler/eval function the compile walk reaches (from CompileExprNode and CompileStmtNode) or the VM loop reaches (from runVMLoop and execOneInsn) deep-copies a parsed file, a syntax tree, the VM, a Program or the CompileUnitCtx. A let of ctx.K.Parsed[i] copied the file's whole tree at every node compiled, and derefForRead(prog, *vm, popVMVal(vm)) the whole VM at every index and field read (the VM is copied because the next argument pops it): on examples/regex/pattern binddump took 56.7 s, and 4.5 s without them, its output byte-identical. The compile walk now reads its package's files through a Map entry (sharedOf), which a read shares (types.md, Bindings 1: a Map value has no write path). A function may copy only if evalCopiesOnce names it with the reason. It counts the copy calls in each function's body, through the clone functions they call; it never times. It builds Go because the copies are the lowering's (ergo build -go-text writes the Go it compiles); no in-process check of compiler/eval shows them.
- `TestEvalWalkCopiesNoBuilderAndNoTypeStore` (internal/selfhostcheck/eval_copies_test.go): TestEvalWalkCopiesNoBuilderAndNoTypeStore is the second counting guard of the compile walk (wf10 COMPILER-EVAL-WALK-COPIES-NO-BUILDER-AND-NO-TYPE-STORE): no compiler/eval function CompileExprNode or CompileStmtNode reaches deep-copies the per-function FnBuilder or a type store, at any depth of the clone functions it calls. Passing *fb to a by-value parameter beside the mut prog and ctx copied the builder (O(locals)) at each node, and let mut sMut = ctx.S copied the whole store at each type node; a callee now takes fb mut, and types.Resolve interns into ctx.TypeCtx.S in place. A function may copy only if evalWalkCopiesOnce names it with the reason. It counts the copy calls; it never times. It builds Go because the copies are the lowering's (ergo build -go-text writes the Go it compiles); no in-process check of compiler/eval shows them.
- `TestEvalVMCopiesNoTypePool` (internal/selfhostcheck/eval_copies_test.go): TestEvalVMCopiesNoTypePool is the counting guard of the VM loop's type pool (wf10 COMPILER-EVAL-VM-COPIES-NO-TYPE-POOL): no compiler/eval function execOneInsn reaches deep-copies the Program's TypePool or its ValArena, at any depth of the clone functions it calls. Passing prog.Types by value beside &prog.Arena made the value rule copy the whole pool at each such instruction (25.1% of binddump's samples on examples/regex/pattern), and the slices.Sort builtin's closure copied the pool and the arena into lets at each call; ZeroVal, EvalBinary, ConvertVal and the Map writers now take tp mut TypePool, and the closure reads prog in place. The law generator is held to the same count, with the Program added: GenerateVal, PlanAt, DecodeLicenceCase and BuildLicenceClasses took the Program by value beside &prog.Arena, which copied the whole Program at each generated argument, listed case and corpus line; they now take prog mut Program and reach the arena through it. A function may copy only if evalVMCopiesOnce or evalGenCopiesOnce names it with the reason. It counts the copy calls; it never times. It builds Go because the copies are the lowering's (ergo build -go-text writes the Go it compiles); no in-process check of compiler/eval shows them.

## Done (the law)
From the repository root, this line exits 0:
```
{ ! git grep -n -E '^func (TestEvalHotPathsCopyNoTreeAndNoVM|TestEvalWalkCopiesNoBuilderAndNoTypeStore|TestEvalVMCopiesNoTypePool)\(' -- 'internal/selfhostcheck/*_test.go' || { echo 'a deleted Go test is still declared'; exit 1; } && ! git grep -n -w -E 'TestEvalHotPathsCopyNoTreeAndNoVM|TestEvalWalkCopiesNoBuilderAndNoTypeStore|TestEvalVMCopiesNoTypePool' -- internal/lawledger/testdata/runners.txt internal/stage0/lower/table_programs_test.go scripts/gate/test-work.json || { echo 'a registry still names a deleted Go test'; exit 1; } && python3 -c "import json,sys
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
print('\n'.join(bad)) if bad else None;sys.exit(1 if bad else 0)" '{"del":["internal/selfhostcheck:TestEvalHotPathsCopyNoTreeAndNoVM","internal/selfhostcheck:TestEvalWalkCopiesNoBuilderAndNoTypeStore","internal/selfhostcheck:TestEvalVMCopiesNoTypePool"],"rows":[["compiler/eval/testdata/mutants.json","eval-compile-expr-copies-tree","nodel"],["compiler/eval/testdata/mutants.json","eval-get-index-passes-vm-by-value","nodel"],["compiler/eval/testdata/mutants.json","eval-walk-copies-fn-builder","nodel"],["compiler/eval/testdata/mutants.json","eval-type-node-copies-store","nodel"],["compiler/eval/testdata/mutants.json","eval-binary-passes-type-pool-by-value","nodel"],["compiler/eval/testdata/mutants.json","eval-sort-closure-copies-pool-and-arena","nodel"],["compiler/eval/testdata/mutants.json","law-runner-passes-program-by-value-to-generator","nodel"],["compiler/eval/testdata/mutants.json","generator-copies-type-pool-per-map","nodel"]]}' && go vet ./internal/selfhostcheck; }
```
Red at the base: RAN by the planner at bd51a4b560: exit 1, last line `a deleted Go test is still declared`. Run it at your base (with the dependencies merged) first and quote its exit code and last line.

## Method
1. Check that every row named in the Done names no deleted test (the re-point units did it); a row still killed only by this Go file is a dependency not merged: stop and say which.
2. Delete the tests TestEvalHotPathsCopyNoTreeAndNoVM, TestEvalWalkCopiesNoBuilderAndNoTypeStore, TestEvalVMCopiesNoTypePool and every declaration of internal/selfhostcheck/eval_copies_test.go that only they use; keep what other tests use (linedFuncs). Drop the deleted tests from the killers and anchors of the rows that still name them.
3. In each shared registry change only the lines below. gofmt; run the Done and the accept lines.

## Registry lines (shared files: change only these lines; reorder and reformat nothing)
- none


## Writable
internal/selfhostcheck/eval_copies_test.go, compiler/eval/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/selfhostcheck && go test -count=1 -run '^$' ./internal/selfhostcheck`
2. `go run ./scripts/mutants -check-apply compiler/eval`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; the derived files (std/ergo.laws, the std snapshot, internal/linked) regenerate at landing: do not regenerate them here.
- Conventional Commits. Commit in your workspace. Push only your head, to the branch the hand-back names; never main or any other ref, never force, never merge.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief; go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths. Tighten only: weaken no check, raise no limit, add no allow-list entry.

## Hand back (as your last message, plain text)
Push your head to origin as ember/off-go-delete-selfhostcheck-eval-copies (that ref only, no force; the root's monitor fetches heads from there; on a conflict merge origin wf10-keep/trial and go on) and report (OFF-GO-DELETE-SELFHOSTCHECK-EVAL-COPIES, head40), with the go-tree gap rows of your head listed (ledger, name, file) or "none". Then: the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each row's new killer and its fresh run; what you assumed; Left (exact) if anything is.

Finish the whole list; be economical.
