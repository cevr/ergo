Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LANDQUEUE-STORE-KEEPS-HEAD-RECORDS (branch ember/landqueue-store-keeps-head-records, base 9b8f5d90849807c0edafc86a91139855f37efb62 = origin wf10-keep/trial at 9b8f5d9084 (20:55Z 12-15))

## Why
OPUS because changing `queue.Snapshot` and fact application touches six files across `queue`, `store`, `intake`, and `daemon`. Today `queue.Snapshot` (examples/landqueue/queue/contracts.ergo:239) stores only `Heads Map[string, HeadState]`, so `daemon.Pass` (daemon/pass.ergo) can only batch heads present in the current pass's `heads` input list — an `InTrial` or `Verified` head from an earlier pass is stranded after a restart unless listed again. After the unit: `queue.HeadMeta { Unit string, Branch string, Paths []string }` is recorded in `Snapshot` when intake admits a head, persisted through `store/journal.ergo`, and read by `daemon.Pass` so a second `Pass` with `heads = []` batches and lands `InTrial` heads from the first pass, held by law `RestartPassBatchesStoredInTrialHeads`.

Class: 2

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E '^[[:space:]]*law RestartPassBatchesStoredInTrialHeads' -- examples/landqueue/daemon/pass.ergo || { echo 'missing law RestartPassBatchesStoredInTrialHeads in examples/landqueue/daemon/pass.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/w1214a-lq4.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/landqueue && ../../bin/ergo test --fresh ./... && cd ../.. && go run ./scripts/examples landqueue' > "$d/log" 2>&1; rc=$?; [ $rc -eq 0 ] || { grep -a -E '(FAIL|error)' "$d/log" | cut -c1-220 | sed -n '1,20p'; echo 'examples/landqueue RestartPassBatchesStoredInTrialHeads failed'; }; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: RE-READ at acbd03ccce67e069ebd9318b3a1d85e031322050: examples/landqueue/queue/contracts.ergo:247 type Snapshot holds Heads Map[string, HeadState] and no head record; the Done's law name is absent | as written by its planner: NOT RUN (planner A ran nothing). READ at 8d6f4c4a44: examples/landqueue/queue/contracts.ergo:239 `type Snapshot { Heads Map[string, HeadState], ... }` holds no unit/branch/paths metadata; git grep RestartPassBatchesStoredInTrialHeads -- examples/landqueue finds no line. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read queue/types.ergo, queue/contracts.ergo:237-280, queue/decide.ergo, store/journal.ergo, and daemon/pass.ergo. 2. Add `HeadRecord { Unit string, Branch string, Paths []string }` and `Records Map[string, HeadRecord]` to `Snapshot` (`Fresh()` initializes it empty; intake facts record `HeadRecord`; `journal.ergo`'s `json.Codec[Entry]` serializes it automatically). 3. Update `daemon.Pass` to build batch `Plan.Heads` and landing inputs from all `InTrial` / `Verified` commits in `Snapshot.Heads` using `Snapshot.Records` (merging any newly admitted heads from `heads`). 4. Add `law RestartPassBatchesStoredInTrialHeads` in `daemon/pass.ergo` (pass 1 admits heads while `land.hold` or batch limit holds them `InTrial`; pass 2 with `heads = []` and hold cleared batches and lands them) + mutant `lq-store-records-not-read-on-empty-intake`.

## Read first
examples/landqueue/queue/types.ergo; examples/landqueue/queue/contracts.ergo:235-290; examples/landqueue/queue/decide.ergo; examples/landqueue/store/journal.ergo; examples/landqueue/daemon/pass.ergo.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/landqueue/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. A ROADMAP ROW (batch 60), cut by the root on 12-15 from the planner's row with every parent accepted. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/landqueue/queue/types.ergo, examples/landqueue/queue/contracts.ergo, examples/landqueue/queue/decide.ergo, examples/landqueue/store/journal.ergo, examples/landqueue/daemon/pass.ergo, examples/landqueue/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/landqueue && ../../bin/ergo fmt --check ./... && ../../bin/ergo lint ./...'`
2. `go test -count=1 --run '^TestLayoutPresetOnExamples$' ./internal/stage0/lint`
3. `go run ./scripts/mutants -check-apply examples/landqueue/testdata/mutants.json`
4. `m=$(mktemp /tmp/w1214a-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^lq-store-records-' examples/landqueue/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^lq-store-records- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`
6. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/landqueue && ../../bin/ergo test -j 4 ./...'`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): W1214A brief Part B (owed hand-back findings, 2026-12-14); AGENTS.md Tests (name the mutant each new law or test catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
