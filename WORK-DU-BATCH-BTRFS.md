Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WORK-DU-BATCH-BTRFS (branch ember/work-du-batch-btrfs, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
`modules/work` adds batched `UsageMany(roots []string) Map[string, work.Usage]` on `work.Cloner` (implemented in `modules/work/btrfs` via chunked multi-path `btrfs filesystem du -s --raw` of 64 existing roots per call, skipping missing roots cleanly and parsing paths with spaces, and delegating cleanly in `memory`, `reflink`, `clonefile`, and `copy`) and wires `work.Tool.Du` to call `UsageMany`, proved by law `BatchDuMatchesSingleDu`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'BatchDuMatchesSingleDu' -- modules/work/ >/dev/null || { echo 'missing law BatchDuMatchesSingleDu in modules/work/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-wdu.XXXXXX) && { sh -c 'cd modules/work && ../../bin/ergo test --fresh -k "(^|[.])BatchDuMatchesSingleDu\$" ./btrfs' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?BatchDuMatchesSingleDu([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: READ modules/work/system/trees.ergo:355-410 at 838e044cd658a111277519302921092f33144d8d: `parseBtrfsDu` parses only `lines[1]` for a single path, spawning one `btrfs filesystem du` subprocess per workspace (`435` sequential calls on `/workspaces/ergo`), and `BatchDuMatchesSingleDu` does not exist.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/work/system/trees.ergo:355-410`, `modules/work/btrfs/btrfs.ergo`, `modules/work/btrfs/tests.ergo`, `modules/work/work/cloner.ergo`, `modules/work/work/api.ergo`, and the four sibling cloners (`memory`, `clonefile`, `reflink`, `copy`). 2. Add `BtrfsUsageMany(t Trees, who string, roots []string, batchSize int) Map[string, work.Usage]` in `modules/work/system/trees.ergo` parsing multi-row `btrfs filesystem du -s --raw` output (chunked at `batchSize = 64` existing roots, recording missing paths without failing the batch, and cutting the 3 numeric columns `Total`, `Exclusive`, `Set shared` from the left so workspace paths containing spaces parse accurately). 3. Add `UsageMany(roots []string)` on `work.Cloner` (`btrfs` calls `BtrfsUsageMany`; `memory`, `clonefile`, `reflink`, `copy` loop over `Usage`), and call `UsageMany` in `work.Tool.Du`. 4. Co-locate law `BatchDuMatchesSingleDu` in `modules/work/btrfs` over seeded sets of 1..150 roots (including missing roots and roots with spaces), asserting map equality against per-root `Usage` AND counting `exec.Runner` invocations `<= ceil(existingRoots / 64)` (work counter, never wall-clock!). 5. Format with `bin/ergo fmt`, add `btrfs-du-batch-*` rows to `modules/work/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
modules/work/system/trees.ergo:355-410; modules/work/btrfs/btrfs.ergo:1-120; modules/work/btrfs/tests.ergo:1-120; modules/work/work/cloner.ergo:1-90; modules/work/work/api.ergo:1-160.

## From the root
FOR THE EXE BOX (bite-cristian, Linux, btrfs), one unattended turn. Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command (the box is shared).

## Writable
modules/work/system/trees.ergo, modules/work/btrfs/btrfs.ergo, modules/work/btrfs/tests.ergo, modules/work/work/cloner.ergo, modules/work/work/api.ergo, modules/work/memory/cloner.ergo, modules/work/clonefile/clonefile.ergo, modules/work/reflink/reflink.ergo, modules/work/copy/copy.ergo, modules/work/testdata/mutants.json, modules/work/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/work && ../../bin/ergo lint ./system && ../../bin/ergo lint ./btrfs && ../../bin/ergo lint ./work && ../../bin/ergo fmt --check ./system ./btrfs ./work ./memory ./clonefile ./reflink ./copy'`
2. `sh -c 'cd modules/work && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/mutants -check-apply modules/work`
4. `m=$(mktemp /tmp/eb-wdum.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^btrfs-du-batch-' modules/work 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules work`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 15-16 (`ergo work` copy-on-write lane management for 30+ parallel swarm lanes) and AGENTS.md line 30 (work-counter complexity law).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
