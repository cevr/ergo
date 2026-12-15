Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0 (branch ember/ergo-test-std-verdicts-agree-with-stage0, base 9b8f5d90849807c0edafc86a91139855f37efb62 = origin wf10-keep/trial at 9b8f5d9084 (20:55Z 12-15))

## Why
Two UNSOUND differences were found by hand (machines.Next, the evaluator's own gap printed as FAIL) and one false FAIL of the nb2 runner (archive). Nothing in the tree compares the two commands' verdict lines. After the unit `scripts/examples/test-agree.sh` builds compiler/cmd/ergo with bin/ergo, runs both commands over each package of std (and over the examples of scripts/examples/native-green.txt), and prints `ok PKG` when every obligation both decide has the same verdict, `DIFF PKG NAME: stage0 <v>, selfhost <v>` otherwise, and `refused PKG NAME` for what the self-hosted command refuses; it exits 1 on any DIFF. NEAREST EXISTING: scripts/examples/native-green.sh (compares runs of built programs, not test verdicts), compiler/nb2/nb2laws.sh (nb2's laws against the interpreter), scripts/stdlaws (Go); why not there: none runs compiler/cmd/ergo's test command.

Class: R3 test runner, the measure of its soundness: no package of std gets a verdict from the self-hosted ergo test that differs from stage 0's

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f scripts/examples/test-agree.sh || { echo 'missing scripts/examples/test-agree.sh'; exit 1; }; } && sh -n scripts/examples/test-agree.sh && sh scripts/examples/test-agree.sh --self-test && t=$(mktemp /tmp/j-agree.XXXXXX) && { sh scripts/examples/test-agree.sh > "$t" 2>&1; rc=$?; grep -E '^(DIFF|test-agree)' "$t" | cut -c1-200; ! grep -q '^DIFF ' "$t" && [ $rc -eq 0 ]; ok=$?; rm -f "$t"; [ $ok -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: RAN at bd51a4b560: `ergo test --std . ./machines` of the self-hosted CLI prints `FAIL law NextTakesItsState ... the law is false (evaluated)`; bin/ergo passes std/machines. `ls scripts/examples/test-agree.sh`: no such file. Red after EVAL-MACHINES-NEXT-MATCHES-THE-PRELUDE-DECISION and EVAL-OWN-GAP-IS-UNDECIDED-NOT-A-FAILED-TEST for the two known DIFF causes; every further DIFF the script prints is reported with its package and name and becomes a unit, not a row of an allow list. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/examples/native-green.sh whole: its --self-test, its hang rule (a stopped run is a FAIL that says so) and its mutant rows are the model. 2. Write test-agree.sh in POSIX sh: build the CLI once to a mktemp folder; for each package run `bin/ergo test --fresh PKG` and the built CLI's `test PKG` with ERGO_STD=std, each inside the memory scope the gate uses; parse `ok NAME`, `ok law NAME`, `FAIL NAME`, `FAIL law NAME` and the `refused:` lines; compare by name. No count is pinned. 3. --self-test feeds the comparison two stub outputs and checks these mutants: a FAIL on one side read as equal; a name missing on one side read as equal; a refused line read as a pass; two stopped runs read as equal. 4. Add the script to scripts/land/reach.tsv as native-green.sh is listed. 5. Run it; the request lists every DIFF and every refused package by cause.

## Read first
scripts/examples/native-green.sh; scripts/examples/native-green.txt; scripts/land/reach.tsv; compiler/nb2/nb2laws.sh; compiler/cmd/ergo/test_cmd.ergo:440-475 (the lines the self-hosted command prints).

## Ask
Decide alone: the names of unexported helpers, the fixture text of the test, the ledger row ids. Ask the root before: changing a refusal's or a diagnostic's wording that another unit's Done greps, exporting a name this brief does not list, or writing outside writable_paths. Stop and report if a file does not fit the lines named in read.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. A ROADMAP ROW (batch 60), cut by the root on 12-15 from the planner's row with every parent accepted. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
scripts/examples/test-agree.sh, scripts/land/reach.tsv. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -n scripts/examples/test-agree.sh`
2. `sh scripts/examples/test-agree.sh --self-test`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future"; "for now, our goal is get off to native backend, and we can fix the fallout after we're done"), milestone R3 (M1): every ergo command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O; LANG-COMPLETE-1209/planner.md sections 2, 3.4, 4 and 6.1; the riff's rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it; name the mutant each new test catches).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
