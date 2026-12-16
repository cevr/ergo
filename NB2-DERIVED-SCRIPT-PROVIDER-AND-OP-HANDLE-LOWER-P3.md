Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-DERIVED-SCRIPT-PROVIDER-AND-OP-HANDLE-LOWER-P3 (branch ember/nb2-derived-script-provider-and-op-handle-lower-p3, base 473b5373179ee454d391d348b44fdd7e3ff809ec = origin wf10-keep/trial at 01:45Z 12-16)

## Why
`compiler/nb2/fromcheck/caps.ergo:1810-1838` refuses `testing.Script[S]` with `"derived provider: the field type Op of Script is no record of testing of two type parameters"` because `Op[A, F]` is an `extern go` runtime handle (`t` row `scriptop`) rather than an Ergo record. After -P2 (`interp` support) and this part: `compiler/nb2/fromcheck/handles.ergo` supports the 2-type-parameter `scriptop` handle (`Op[A, F]`, passing both `desc` words `A` and `F` to `ergo_script_new_op`), and `compiler/nb2/fromcheck/caps.ergo` (`derivedPlanAt`, `derivedLit`, `derivedProvide`, `derivedAdapter`) lowers `testing.Script[S]{}` (calling `newOp[A, F](scriptTypeName, opName)` per field) and its adapter (packing args into `NoArgs` / single arg / tuple, calling `ergo_script_call`, defecting `"<Script>: <Op> has no answer"` unless `TUnit` with empty failset, and `OCallClo`-invoking the returned closure `F`), proved by `law DerivedScriptProviderHoldsAndReleases(x int, k string)` across `interp` and `CheckRC` and mutants `fromcheck-derived-script-unanswered-not-checked` and `fromcheck-derived-script-unset-unit-defects`.

Class: R1 gap cause 2 (3 of 5): compiler/nb2/fromcheck lowers 2-param `scriptop` handle (`Op[A, F]`) and `testing.Script[S]` derived provider

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) DerivedScriptProviderHoldsAndReleases([^A-Za-z0-9_]|$)" -- compiler/nb2/fromcheck || { echo "missing law or test DerivedScriptProviderHoldsAndReleases in compiler/nb2/fromcheck"; exit 1; }; } && d=$(mktemp -d /tmp/w1214f-scrp3.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(DerivedScriptProviderHoldsAndReleases)$" ./nb2/fromcheck' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*DerivedScriptProviderHoldsAndReleases([[:space:]]|$)" "$d/log" || { echo "not ok in compiler/nb2/fromcheck: DerivedScriptProviderHoldsAndReleases"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: compiler/nb2/fromcheck/caps.ergo:1825 refuses Op[A, F] as no record of two type parameters; git grep 'DerivedScriptProviderHoldsAndReleases' -- compiler/nb2/fromcheck finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/stage0/lower/script.go:1-210 (`NoAnswerDefect` message `"<Script>: <Op> has no answer"` at `runtime/v1/script.go:340`, `newOp` literal initialization, void-infallible operation no-answer exemption), compiler/nb2/fromcheck/caps.ergo:1765-1980, and compiler/nb2/fromcheck/handles.ergo:1-360,720-775. 2. Extend `handles.ergo` for 2-type-parameter handle kind `scriptop` (`Elem = A`, `Value = F`; `descA`/`descF` and `A`/`F`/`[]A` substitutions in `c` rows). 3. Extend `caps.ergo` (`derivedPlanAt`, `derivedLit`, `derivedProvide`, `derivedAdapter`) when `field` resolves to a `scriptop` handle in `pb.handles`, and add `law DerivedScriptProviderHoldsAndReleases(x int, k string)` (supplying the `scriptop` extern rows inline in the test's `Rows(...)` string so `std/native.externs` is untouched until -P5!) exercising `Answer`, `Calls`, `Unread`, `Unanswered`, void no-answer recording, and `Hold`/`Release` on `interp` and `CheckRC`; add mutants `fromcheck-derived-script-unanswered-not-checked` and `fromcheck-derived-script-unset-unit-defects` in `compiler/nb2/fromcheck/testdata/mutants.json`. Run `ergo fmt`.

## Read first
internal/stage0/lower/script.go:1-210; runtime/v1/script.go:330-345; compiler/nb2/fromcheck/caps.ergo:1765-1980; compiler/nb2/fromcheck/handles.ergo:1-360, 720-775.

## Ask
Decide alone: internal field flag on `derivedPlan` distinguishing `scriptop` from record-backed wrapping/recording derived providers. Do not edit selflaws.ergo (owned by NB2-SCORE-P1) or program_copies_test.ergo.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/fromcheck/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Its P2 is in your base. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/fromcheck/handles.ergo, compiler/nb2/fromcheck/caps.ergo, compiler/nb2/fromcheck/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/fromcheck'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/fromcheck`
4. `m=$(mktemp /tmp/w1214f-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-derived-script-' compiler/nb2/fromcheck > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^fromcheck-derived-script- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts); row written by W1214F/units-roadmap.json

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
