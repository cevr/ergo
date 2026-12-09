Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EVAL-METHOD-VALUE-CALL (branch ember/eval-method-value-call, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
In `compiler/eval`, binding a method or operation value (`let f = x.Method`, passed as a `func` argument or stored in a variable) and calling `f(...)` evaluates the method with `x` bound as receiver across plain records, generic records, defined non-record types, and operation-type (interface) values without faulting with `runtime error: attempt to call non-function value`, proved by law `BoundMethodValueAgreesWithDirectCall`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'BoundMethodValueAgreesWithDirectCall' -- compiler/eval/ >/dev/null || { echo 'missing law BoundMethodValueAgreesWithDirectCall in compiler/eval/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-evalmv.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])BoundMethodValueAgreesWithDirectCall\$" ./eval' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?BoundMethodValueAgreesWithDirectCall([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: READ compiler/eval/compile_expr.ergo:1358-1374 and compiler/eval/vm.ergo:1028-1046,1514-1565 at 838e044cd658a111277519302921092f33144d8d (confirming state.md:3404): `compileSelectorExprNode` only emits `OpMakeMethodVal` when `UnderlyingKind(prog.Types, recvT) == KindRecord` and `prog.FnByKey` contains the unparameterized `pkg:TypeName.selName`; for operation-type values, generic receivers, defined basic/slice/union receivers, or unresolved `recvT`, it falls through to `OpGetField` (mode 1), pushing a non-`TagFunc` value so `execCallVal` faults with `runtime error: attempt to call non-function value`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/eval/compile_expr.ergo:1350-1375` (`compileSelectorExprNode`) and `:1570-1820` (how direct selector calls `x.Method(args)` resolve methods across records, generic instances, defined types, and interfaces), plus `compiler/eval/vm.ergo:1028-1046` (`OpMakeMethodVal`) and `:1514-1620` (`execCallVal` handling `cl.IsMethodVal`). 2. In `compileSelectorExprNode`, when `se.X` is not a package namespace and `selName` is not a struct field of `recvT` (or `wantType` has `KindFunc`), emit `OpMakeMethodVal` (recognizing methods on defined basic/slice/union types, generic records via base type name, and operation types `KindInterface`) instead of falling through to `OpGetField(1)` when `OpGetField(1)` is not a map/dynamic field access, and ensure `execCallVal` in `vm.ergo` dispatches `cl.IsMethodVal` using the runtime `recv.Type` (matching direct method dispatch in `compileCallExprBody`). 3. Add law `BoundMethodValueAgreesWithDirectCall` in `compiler/eval/method_val_test.ergo` generating programs that bind `let f = x.M` and pass `x.M` to higher-order `apply(x.M, arg)` across record, generic record, defined `int`, and operation-type receivers, asserting exact agreement with `x.M(arg)`. 4. Format with `bin/ergo fmt`, add `eval-method-val-*` mutant rows to `compiler/eval/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
compiler/eval/compile_expr.ergo:1345-1380,1570-1820; compiler/eval/vm.ergo:1025-1050,1514-1620.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. compiler/eval is in the linked closure: the scripts/linked step applies. Two evaluator heads landed in main 501 (hot paths copy no tree and no VM; the walk copies no builder and no type store): their tests TestEvalHotPathsCopyNoTreeAndNoVM and TestEvalWalkCopiesNoBuilderAndNoTypeStore stay green; your change adds no per-call copy of the tree, the VM or the type store.

## Writable
compiler/eval/compile_expr.ergo, compiler/eval/vm.ergo, compiler/eval/method_val_test.ergo, compiler/eval/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval'`
3. `go run ./scripts/mutants -check-apply compiler/eval`
4. `m=$(mktemp /tmp/eb-evalm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^eval-method-val-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves NORTH_STAR.md line 73 (Consistency & Composability: wrapping or naming `x.Method` as a first-class function value behaves identically to calling `x.Method(...)` directly).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
