Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO-P2 (branch ember/wayfinder-snapshot-check-runs-without-go-p2, base 932d26d131ffffa568bfac5583c5987593896644 = origin wf10-keep/trial at 15:48Z 12-15 (main 554 and the accepted heads; git fetch origin wf10-keep/trial))

## Why
cmd/wayfinder/model.go:76-181 and :519-644 (`WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO` in go-left.txt:10) validate `ergo-wayfinder-snapshot/1` JSON documents against exact top-level and issue keys, ascending issue numbers, `open`|`closed` state, lowercase `stateReason`, sorted unique `labels`/`assignees`/`blockedBy`/`mapReferences`, GitHub issue URLs, ISO-8601 UTC timestamps, and 64-hex-char SHA-256 digests, and render `Document` back to canonical JSON. After the unit: `compiler/wayfinder/snapshot.ergo` exports `ForeignRef`, `Issue`, `Document`, `WayfinderError`, `SchemaErrors`, `ParseSnapshot`, and `RenderDocument`, and proves `law WayfinderSnapshotSchemaLaw(seed uint64)` killing `wayfinder-snapshot-extra-key-accepted` and `wayfinder-snapshot-bad-sha-accepted`.

Class: R4 Go-out, cmd/wayfinder -> compiler/wayfinder: snapshot schema validator, decoder, and canonical document renderer (cmd/wayfinder/model.go:76-181,519-644)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/wayfinder/snapshot.ergo ] || { echo 'missing compiler/wayfinder/snapshot.ergo'; exit 1; }; } && { git grep -q -E '^[[:space:]]*(law|test) WayfinderSnapshotSchemaLaw[ ([{]' -- compiler/wayfinder/snapshot.ergo || { echo 'missing law WayfinderSnapshotSchemaLaw in compiler/wayfinder/snapshot.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214d-wfp2.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(WayfinderSnapshotSchemaLaw)$" ./wayfinder' > "$d/log" 2>&1; rc=0; grep -Eq '^ok (law |test )?([A-Za-z0-9_]+[.])*WayfinderSnapshotSchemaLaw([[:space:]]|$)' "$d/log" || { echo 'not ok in compiler/wayfinder: WayfinderSnapshotSchemaLaw'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at 1e8ea898da: compiler/wayfinder/snapshot.ergo does not exist; cmd/wayfinder/model.go:519-644 holds the only implementation. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `cmd/wayfinder/model.go:20-181` and `:519-644`, plus `compiler/wayfinder/canonical.ergo` (from P1). 2. Create `compiler/wayfinder/snapshot.ergo` (no `import go`, typed `type WayfinderError { Message string }` failure, `option.Option[string]` / `option.Option[int]` for nullable fields): define `ForeignRef`, `Issue`, `Document`; implement `RenderDocument(doc Document) string` using `RenderCanonicalJSON(..., true) + "\n"` (`model.go:152-181`), `SchemaErrors(val JsonValue) []string` (`model.go:548-619`, exact diagnostic messages using `PyList`), and `ParseSnapshot(text string) Document fails WayfinderError` (parsing JSON into `JsonValue`, checking `SchemaErrors`, decoding `Document`, and checking `RenderDocument(doc) == text` for canonical formatting). 3. Write `law WayfinderSnapshotSchemaLaw(seed uint64)` round-tripping drawn valid `Document` values (`ParseSnapshot(RenderDocument(doc)) == doc`) and verifying `SchemaErrors` flags extra/missing keys, unsorted `labels`/`blockedBy`, non-ascending issue numbers, bad `updatedAt`, and non-64-hex `bodySha256`. 4. Add `wayfinder-snapshot-extra-key-accepted` and `wayfinder-snapshot-bad-sha-accepted` in `compiler/wayfinder/testdata/mutants.json`.

## Read first
cmd/wayfinder/model.go:20-181,519-644; compiler/wayfinder/canonical.ergo.

## Ask
Decide alone. Only edit compiler/wayfinder/snapshot.ergo and compiler/wayfinder/testdata/mutants.json.

## From the root
Known reds at this base (the trial tip 932d26d131), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix runs); (5) TestWarmEnvClassifiesTheScripts of internal/stage0front (its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/wayfinder/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. THE TWIN RULE (rules.md, 2026-12-15): a twin names the command that calls it and the Go that dies: P3 and P4 follow (P4 adds compiler/cmd/wayfinder); K WAYFINDER-SNAPSHOT-CHECK-RUNS-WITHOUT-GO switches the gate step and deletes cmd/wayfinder. You add no .go file and delete none. This unit was planned by SWARM-GOLEFT on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/wayfinder/snapshot.ergo, compiler/wayfinder/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./wayfinder && ../bin/ergo fmt --check ./wayfinder'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./wayfinder'`
3. `go run ./scripts/mutants -check-apply compiler/wayfinder`
4. `m=$(mktemp /tmp/w1214d-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^wayfinder-snapshot-(extra-key|bad-sha)-accepted$' compiler/wayfinder > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a wayfinder snapshot mutant survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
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
