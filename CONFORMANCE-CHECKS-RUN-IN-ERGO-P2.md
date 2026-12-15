Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CONFORMANCE-CHECKS-RUN-IN-ERGO-P2 (branch ember/conformance-checks-run-in-ergo-p2, base 932d26d131ffffa568bfac5583c5987593896644 = origin wf10-keep/trial at 15:48Z 12-15 (main 554 and the accepted heads; git fetch origin wf10-keep/trial))

## Why
scripts/conformance/mapping.go:1-550 validates `conformance/effect-cases.json` against the pinned Effect commit, closed schema (`HasExactKeys`), unique `effect.<id>` case IDs, status/behavior/limit constraints, and tracked Go (`func Test...` with `t.Run("<id>", ...)`) or Ergo (`law ...` / `test ...` in a `.ergo` file under an `ergo.mod` module) evidence declarations, returning claims sorted ascending by `caseID`. After the unit: `compiler/conformance/mapping.ergo` exports `EvidenceKind`, `EvidenceClaim`, and `ValidateMapping` over `fs.Files`, and proves `law ConformanceMappingValidationLaw(seed uint64)` killing `conf-mapping-claims-sort-reversed`, `conf-mapping-duplicate-case-id-allowed`, `conf-mapping-extra-case-keys-allowed`, and `conformance-ergo-evidence-missing-refused`.

Class: R4 Go-out, scripts/conformance -> compiler/conformance: effect conformance mapping validator (scripts/conformance/mapping.go:1-550)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/conformance/mapping.ergo ] || { echo 'missing compiler/conformance/mapping.ergo'; exit 1; }; } && { git grep -q -E '^[[:space:]]*(law|test) ConformanceMappingValidationLaw[ ([{]' -- compiler/conformance/mapping.ergo || { echo 'missing law ConformanceMappingValidationLaw in compiler/conformance/mapping.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-cfp2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(ConformanceMappingValidationLaw)$" ./conformance' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*ConformanceMappingValidationLaw([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/conformance: ConformanceMappingValidationLaw'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at 1e8ea898da: compiler/conformance/mapping.ergo does not exist; scripts/conformance/mapping.go:1-550 holds the only implementation. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/conformance/mapping.go:1-550` and `scripts/conformance/mapping_test.go`. 2. Create `compiler/conformance/mapping.ergo` (no `import go`): validate `conformance/effect-cases.json` against `pinnedCommit`, closed schema keys, unique `effect.[a-z0-9.-]+` case IDs, status/behavior/limit rules, and tracked file set (`tracked Map[string, bool]`); verify Ergo evidence declarations (`^\s*(test|law)\s+([A-Za-z0-9_]+)` or `compiler/syntax` top-level `test`/`law` declarations in `.ergo` files under a module with `ergo.mod`) and Go evidence (`func TestName(` + subtest `"<caseID>"` scan in `*_test.go`), returning `[]EvidenceClaim` sorted ascending by `(evidenceKey, caseID)`. 3. Write `law ConformanceMappingValidationLaw(seed uint64)` over `fstest.Memory` testing valid Ergo/Go claims, duplicate case IDs, extra undocumented keys, undeclared Ergo law names, and ascending claim order. 4. Add the 4 rows (`conf-mapping-claims-sort-reversed`, `conf-mapping-duplicate-case-id-allowed`, `conf-mapping-extra-case-keys-allowed`, `conformance-ergo-evidence-missing-refused`) in `compiler/conformance/testdata/mutants.json`.

## Read first
scripts/conformance/mapping.go:1-550; scripts/conformance/testdata/mutants.json; compiler/conformance/pyjson.ergo.

## Ask
Decide alone. Only edit compiler/conformance/mapping.ergo and compiler/conformance/testdata/mutants.json.

## From the root
Known reds at this base (the trial tip 932d26d131), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix runs); (5) TestWarmEnvClassifiesTheScripts of internal/stage0front (its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/conformance/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. THE TWIN RULE (rules.md, 2026-12-15): a twin names the command that calls it and the Go that dies: P4 adds compiler/cmd/conformance; K CONFORMANCE-CHECKS-RUN-IN-ERGO switches the gate step and deletes scripts/conformance. You add no .go file and delete none. This unit was planned by SWARM-GOLEFT on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/conformance/mapping.ergo, compiler/conformance/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./conformance && ../bin/ergo fmt --check ./conformance'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./conformance'`
3. `go run ./scripts/mutants -check-apply compiler/conformance`
4. `m=$(mktemp /tmp/w1214d-mut1.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^conf-mapping-(claims-sort-reversed|duplicate-case-id-allowed)$' compiler/conformance > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a conformance mapping mutant (batch 1) survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `m=$(mktemp /tmp/w1214d-mut2.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^(conf-mapping-extra-case-keys-allowed|conformance-ergo-evidence-missing-refused)$' compiler/conformance > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a conformance mapping mutant (batch 2) survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
6. `go run ./scripts/residue`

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
