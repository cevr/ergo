Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-WITH-CONTEXT-LITERAL-NEEDS-HEADER-CONVERTS-TO-VALUE (branch ember/nb2-with-context-literal-needs-header-converts-to-value, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
In `compiler/nb2/fromcheck/with.ergo:79-83`, `contextValue` refuses any `syntax.ContextLit` with a `needs` clause (`if dense.Unpack(cl.Fails) != option.None || dense.Unpack(cl.Needs) != option.None { return refuse("context: a context literal with a header") }`). Stage 0 (`internal/stage0/check/contextvalues.go:84-99`) rejects only a fallible context build (`!fails.Empty()`); a context literal with a `needs` header (`let v Context[Store] = context needs Clock { Store: FixedStore{At: Clock.Now()} }`, or `let w = context needs Clock { ... }; let v Context[Store] = w`) is valid whenever `Clock` is in scope at the conversion site, and `ctxBodyValue` (`compiler/nb2/fromcheck/with.ergo:50-75`) already runs `provideAll` with `fb.caps` holding the enclosing capabilities. After this unit: `contextValue` refuses only `dense.Unpack(cl.Fails) != option.None`, `law ContextLiteralWithNeedsHeaderConvertsToValue` passes on `interp.Run`, and mutant `fromcheck-ctx-lit-needs-header-refused` is killed.

Class: fromcheck CORE refusal (compiler/nb2/fromcheck/with.ergo:81): context: a context literal with a header

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) ContextLiteralWithNeedsHeaderConvertsToValue([([:space:]\{]|\$)" -- compiler/nb2/fromcheck || { echo "missing law or test ContextLiteralWithNeedsHeaderConvertsToValue in compiler/nb2/fromcheck"; exit 1; }; } && d=$(mktemp -d /tmp/swarmgap-u11.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(ContextLiteralWithNeedsHeaderConvertsToValue)\$" ./nb2/fromcheck' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*ContextLiteralWithNeedsHeaderConvertsToValue([[:space:]]|\$)" "$d/log" || { cat "$d/log" | cut -c1-220; echo "not ok in compiler/nb2/fromcheck: ContextLiteralWithNeedsHeaderConvertsToValue"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner ran nothing). READ at a9335ea3d1: `compiler/nb2/fromcheck/with.ergo:80-81` refuses `dense.Unpack(cl.Needs) != option.None` with `context: a context literal with a header`; `internal/stage0/check/contextvalues.go:88-96` refuses only `!fails.Empty()`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/fromcheck/with.ergo:45-85` and `compiler/nb2/fromcheck/with_test.ergo:1-125`. 2. In `contextValue` (`compiler/nb2/fromcheck/with.ergo:80`), change `if dense.Unpack(cl.Fails) != option.None || dense.Unpack(cl.Needs) != option.None` to `if dense.Unpack(cl.Fails) != option.None` (updating the message or keeping `"context: a context literal with a fails header"` only when `cl.Fails` is set). 3. In `compiler/nb2/fromcheck/with.ergo`, add `law ContextLiteralWithNeedsHeaderConvertsToValue(n int)` using an in-memory `fstest.NewMemory()` workspace with `/std/prelude.ergo` declaring `type Context[R] { install func() needs R }` (matching `ctxRunsTo` in `with_test.ergo:88-110`): bind `Clock` in an outer `with`, build `Context[Store]` both directly from `context needs Clock { Store: makeStore(base) }` (where `makeStore` needs `Clock`) and via `let w = context needs Clock { ... }; let v Context[Store] = w`, run `Program` + `interp.Run`, and assert the computed value equals the drawn `n` formula. 4. Add mutant `fromcheck-ctx-lit-needs-header-refused` in `compiler/nb2/fromcheck/testdata/mutants.json` restoring `|| dense.Unpack(cl.Needs) != option.None` in `contextValue`, killed by `compiler/nb2/fromcheck:law:ContextLiteralWithNeedsHeaderConvertsToValue`. 5. Run `ergo fmt` and every accept line.

## Read first
compiler/nb2/fromcheck/with.ergo:45-85; compiler/nb2/fromcheck/with_test.ergo:1-120; internal/stage0/check/contextvalues.go:80-105.

## Ask
Decide alone. Ask the root before writing outside writable_paths.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/fromcheck/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-GAP (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/fromcheck/with.ergo, compiler/nb2/fromcheck/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`
4. `m=$(mktemp /tmp/swarmgap-mut-u11.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-ctx-lit-needs-header-' compiler/nb2/fromcheck > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^fromcheck-ctx-lit-needs-header- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D SWARM-GAP brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
