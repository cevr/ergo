Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OFF-GO-COMPILER-CHECK-EXPR-TYPER-INDEX-ASSIGN-ROW (branch ember/off-go-compiler-check-expr-typer-index-assign-row, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/check/expr kills expr-index-assign-value-provider-index-typed in Ergo. compiler/check/expr/testdata/mutants.json holds `expr-index-assign-value-provider-index-typed` (`compiler/check/expr/typer.ergo:2904`, decl exprType: from `t.writeElem = some(vt)` to `out = some(vt)`), killed only by Go's `internal/selfhostcheck:TestCompilerExprAgreesWithChecker`. Its rule (the row, verbatim): "A store into a Map with a provider is rewritten to m = m.Put(k, v) (mapprovider.go providerStore), so its index is no expression and has no type; only its value takes the element type (examples/triage/entry host.ergo out[e.Host] = n)." After the unit: `compiler/check/expr/typer_index_assign_test.ergo` (new) holds one law or seeded property in `package expr` that checks it in Ergo (for a drawn store `m[k] = v` into a Map with a provider, the index has no type and the value is typed at the element type; the mutant types the index), and the row names only Ergo killers and dies under `scripts/mutants -fresh`. `internal/selfhostcheck` stays until its folder's GO-DELETE unit.

Class: R4 Go-out, compiler/check/expr: 1 typer.ergo row (expr-index-assign-value-provider-index-typed) off Go; found by the Mac root's screen of 2026-12-14 (OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS's Done exits 1 at main 539 on this row, added by a708bb0b55 after that unit landed)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ jq -e --arg n 'expr-index-assign-value-provider-index-typed' '(if type=="array" then . else (.mutants // []) end) | any(.[]; .name == $n and ((.killers // []) | length > 0) and all(.killers[]; (test("^(internal|cmd|scripts|runtime|hosts)/") | not)))' compiler/check/expr/testdata/mutants.json >/dev/null || { echo "row expr-index-assign-value-provider-index-typed in compiler/check/expr/testdata/mutants.json is missing or still killed by Go"; exit 1; }; } && m=$(mktemp /tmp/w1214-row.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && go run ./scripts/mutants -fresh -workers 2 -run "^expr-index-assign-value-provider-index-typed\$" compiler/check/expr' > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo "the row expr-index-assign-value-provider-index-typed is not killed fresh"; }; rm -f "$m"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "row expr-index-assign-value-provider-index-typed in compiler/check/expr/testdata/mutants.json is missing or still killed by Go (the first clause, by the row read at main 539: its only killer is a Go test)". The planner read: READ by the root at main 539: the row's only killer is internal/selfhostcheck:TestCompilerExprAgreesWithChecker. The Mac root ran OFF-GO-COMPILER-CHECK-EXPR-TYPER-TYPES-ROWS's Done at main 539: exit 1, "rows of compiler/check/expr/typer.ergo (expression types) still killed only by Go tests: expr-index-assign-value-provider-index-typed". Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/check/expr/typer.ergo` around line 2904 (exprType, the store into a Map with a provider), the row in `compiler/check/expr/testdata/mutants.json`, `compiler/check/expr/value_refusals_test.ergo:1-60` (`typerDiags` and how a test of package expr types a program), and the Go killer `internal/selfhostcheck` TestCompilerExprAgreesWithChecker (read only: what it compares). 2. Apply the row's edit by hand in a scratch copy and run the package's existing Ergo laws and tests (`cd compiler && ../bin/ergo test --fresh ./check/expr`): if an existing law already fails on it, only re-point the row to that law and say which. 3. Otherwise write `compiler/check/expr/typer_index_assign_test.ergo`: one law or seeded property over drawn programs that store into a Map with a provider (the shape of examples/triage/entry host.ergo `out[e.Host] = n`), asserting what the typer records for the index and for the value; a failing seed prints the source and what was recorded. 4. Set the row's `killers` to the new Ergo killer only (drop the Go one). 5. `ergo fmt`, then every accept line and the Done.

## Read first
compiler/check/expr/typer.ergo:2864-2924; compiler/check/expr/value_refusals_test.ergo:1-60; compiler/check/expr/testdata/mutants.json (the row); internal/selfhostcheck (the killer, read only); examples/triage/entry/host.ergo; AGENTS.md "Tests".

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/check/expr/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/check/expr/typer_index_assign_test.ergo, compiler/check/expr/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo fmt --check ./check/expr && ../bin/ergo lint ./check/expr'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./check/expr'`
3. `go run ./scripts/mutants -check-apply compiler/check/expr`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214E brief (owner, 2026-12-14T16:55Z: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
