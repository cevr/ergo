Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-NB2-CLOSURE-HAS-ERGO-TWIN-P2 (branch ember/hygiene-nb2-closure-has-ergo-twin-p2, base 932d26d131ffffa568bfac5583c5987593896644 = origin wf10-keep/trial at 15:48Z 12-15 (main 554 and the accepted heads; git fetch origin wf10-keep/trial))

## Why
scripts/nb2closure/main_test.go:19-105 (`leanDrift`) checks `ergo-nb2`'s build closure against `scripts/nb2closure/lean.allow` (`deny <pkg>` prefix/module exclusions, `std <pkg>` and `go <site>` allow lines, and stale allow lines). After the unit: `compiler/hygiene/nb2_lean.ergo` exports `Nb2LeanDrift(c Nb2Closure, allowText string) []string` and proves `law Nb2LeanDriftLaw(seed uint64)` killing `hygiene-nb2closure-lean-deny-ignored` and `hygiene-nb2closure-lean-deny-prefix-collision`.

Class: R4 Go-out, scripts/nb2closure -> compiler/hygiene: Ergo twin of lean.allow closure drift guard (scripts/nb2closure/main_test.go:19-105)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^[[:space:]]*(law|test) Nb2LeanDriftLaw[ ([{]' -- compiler/hygiene/nb2_lean.ergo || { echo 'missing law Nb2LeanDriftLaw in compiler/hygiene/nb2_lean.ergo'; exit 1; }; } && { git grep -q -E '^func Nb2LeanDrift\(' -- compiler/hygiene/nb2_lean.ergo || { echo 'missing func Nb2LeanDrift in compiler/hygiene/nb2_lean.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-nbc2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(Nb2LeanDriftLaw)$" ./hygiene' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*Nb2LeanDriftLaw([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/hygiene: Nb2LeanDriftLaw'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at 1e8ea898da: compiler/hygiene has no nb2_lean.ergo; scripts/nb2closure/main_test.go:47-105 holds the only implementation. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/nb2closure/main_test.go:19-120`, `scripts/nb2closure/testdata/mutants.json` (`nb2closure-lean-deny-ignored`, `nb2closure-lean-deny-matches-name-prefix`), and `compiler/hygiene/nb2_closure.ergo` (from P1). 2. Create `compiler/hygiene/nb2_lean.ergo` implementing `Nb2LeanDrift(c Nb2Closure, allowText string) []string` in deterministic sorted order with Go's exact diagnostic formats (`main_test.go:64,85,90`). 3. Write `law Nb2LeanDriftLaw(seed uint64)` over drawn `Nb2Closure` and `lean.allow` texts (including `deny compiler/ev` NOT matching `compiler/eval`, `deny compiler/eval` matching `compiler/eval` and `compiler/eval/sub`, `deny modules` matching `kind == "module"`, unallowed `std`/`go` edges, and stale allow lines). 4. Add `hygiene-nb2closure-lean-deny-ignored` and `hygiene-nb2closure-lean-deny-prefix-collision` in `compiler/hygiene/testdata/mutants.json`.

## Read first
scripts/nb2closure/main_test.go:19-120; scripts/nb2closure/testdata/mutants.json; compiler/hygiene/nb2_closure.ergo.

## Ask
Decide alone. Only edit compiler/hygiene/nb2_lean.ergo and compiler/hygiene/testdata/mutants.json.

## From the root
Known reds at this base (the trial tip 932d26d131), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix runs); (5) TestWarmEnvClassifiesTheScripts of internal/stage0front (its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/hygiene/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. THE TWIN RULE (rules.md, 2026-12-15): a twin names the command that calls it and the Go that dies: `ergo verify hygiene` calls it; K GO-DELETE-SELFHOSTCHECK-AND-CLOSURE deletes scripts/nb2closure. You add no .go file and delete none. This unit was planned by SWARM-GOLEFT on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/hygiene/nb2_lean.ergo, compiler/hygiene/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/w1214d-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-nb2closure-lean-' compiler/hygiene > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a nb2closure lean mutant survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D SWARM-GOLEFT brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
