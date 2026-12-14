Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OFF-GO-COMPILER-CHECK-EXPR-CALL-TYPES-ROWS-P3 (branch ember/off-go-compiler-check-expr-call-types-rows-p3, base 85ac003ed5747b4a4660c208db6563ebdb6ea482 = origin main 540, landed 2026-12-14T19:05Z)

## Why
record-positional-values-unsure and expr-derived-provider-operation-field-own-func-arg in call.ergo move off TestCompilerExprAgreesWithChecker. Replace Go-only killer `internal/selfhostcheck:TestCompilerExprAgreesWithChecker` on 2 rows of `compiler/check/expr/call.ergo` in `compiler/check/expr/testdata/mutants.json`: `record-positional-values-unsure` (a positional record literal `Some{if c { a } else { b }}` under an `Option[T]` expectation propagates field types into positional element expressions) and `expr-derived-provider-operation-field-own-func-arg` (a derived provider literal whose operation field is a function taking `own` parameters records the operation field's expected signature and own-argument typing).

Class: R4 Go killers outside std (compiler/check/expr/call.ergo), part 3 of 4: positional record values and derived provider own-arg rows get Ergo killers

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ r=$(git ls-files '*testdata/mutants.json' | xargs jq -r --arg n '^(record-positional-values-unsure|expr-derived-provider-operation-field-own-func-arg)$' '(if type=="array" then . else (.mutants // []) end)[] | select(((.name // "") | test($n)) and ((.killers // []) | length > 0) and all(.killers[]; test("^(internal|cmd|scripts|runtime|hosts)/") and (test(":law:") | not))) | .name'); [ -z "$r" ] || { echo "rows of compiler/check/expr still killed only by Go tests:"; echo "$r"; exit 1; }; } && { jq -e --arg n 'record-positional-values-unsure' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "missing Ergo-killed row record-positional-values-unsure in compiler/check/expr/testdata/mutants.json"; exit 1; }; jq -e --arg n 'expr-derived-provider-operation-field-own-func-arg' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "missing Ergo-killed row expr-derived-provider-operation-field-own-func-arg in compiler/check/expr/testdata/mutants.json"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-offgo.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh ./check/expr' > "$d/log" 2>&1; awk '/^ok /{ok=1} /^(FAIL|panic)/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; [ $rc -eq 0 ] || { grep -a -v '^ok ' "$d/log" | cut -c1-200 | sed -n '1,20p'; echo "compiler/check/expr does not pass ergo test"; }; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 540 (85ac003ed5) up to its first build step: exit 1, last line "expr-derived-provider-operation-field-own-func-arg". The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/check/expr/testdata/mutants.json lists record-positional-values-unsure and expr-derived-provider-operation-field-own-func-arg with killer internal/selfhostcheck:TestCompilerExprAgreesWithChecker only. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/check/expr/call_test.ergo, compiler/check/expr/call.ergo around both rows' `from`/`to` lines, and compiler/check/expr/testdata/mutants.json.
2. Create `compiler/check/expr/call_positional_own_test.ergo`: write a drawn law over positional generic record literals containing conditional/untyped expressions (`Some{if c { 1 } else { 2 }}` under `Opt[T]`, `record-positional-values-unsure`) and a drawn law over operation types with `own` parameters satisfied by provider records holding function fields (`expr-derived-provider-operation-field-own-func-arg`), asserting `Check(&s, pk)` diagnostics and `Entries` types match the typing model.
3. Re-point both rows in `compiler/check/expr/testdata/mutants.json` to the new Ergo laws and drop `internal/selfhostcheck:TestCompilerExprAgreesWithChecker`. Run `ergo fmt` and `-fresh` over the 2 rows.

## Read first
compiler/check/expr/call_test.ergo; compiler/check/expr/call.ergo; compiler/check/expr/testdata/mutants.json.; AGENTS.md "Tests".

## Ask
Decide alone.

## From the root
Known reds at this base (main 540), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix is accepted on the Linux host and lands with 541); (3) TestSelfHostedTestAgreesWithErgo of internal/selfhostcheck (the self-hosted test command omits the --skip-law line; its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exited 0 at main 539 (the Mac root's run of 18:1xZ); not rerun at 540. "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/check/expr/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 540: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/check/expr/call_positional_own_test.ergo, compiler/check/expr/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo fmt --check ./check/expr && ../bin/ergo lint ./check/expr'`
2. `go run ./scripts/mutants -check-apply compiler/check/expr`
3. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^(record-positional-values-unsure|expr-derived-provider-operation-field-own-func-arg)$' compiler/check/expr > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a moved row in compiler/check/expr survives its Ergo killers'; }; rm -f "$m"; [ $rc -eq 0 ]`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
