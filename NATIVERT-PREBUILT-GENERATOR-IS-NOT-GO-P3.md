Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NATIVERT-PREBUILT-GENERATOR-IS-NOT-GO-P3 (branch ember/nativert-prebuilt-generator-is-not-go-p3, base 8f98ffff61d30738dcb9831c9f7f81d0c6f377f3 = the trial tip (origin wf10-keep/trial): main 562 and the heads accepted since)

## Why
Re-point `scripts/land/land.sh:1328-1367`, `scripts/land/dry.sh:470-478,669-685` (cases 7 and 13), and the 2 affected rows in `scripts/land/testdata/mutants.json:342,463` from `go run ./scripts/nativert-prebuilt` (`-check`) to `sh compiler/nativert/prebuilt.sh` (`--check`).

Class: R4 tool twin (prebuilt runtime generator), part 3 of 4: re-point scripts/land/land.sh and dry.sh to compiler/nativert/prebuilt.sh

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q -F 'scripts/nativert-prebuilt' -- scripts/land || { echo 'scripts/land still names scripts/nativert-prebuilt'; exit 1; }; } && sh scripts/land/dry.sh
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: scripts/land/land.sh:1333,1365-1366 and scripts/land/dry.sh:470-477,669-682 still invoke scripts/nativert-prebuilt. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/land/land.sh:1325-1372, scripts/land/dry.sh:465-485,665-690, and scripts/land/testdata/mutants.json:335-355,455-475.
2. In `scripts/land/land.sh`, replace `echo scripts/nativert-prebuilt/main.go` in `prebuilt_inputs` with `echo compiler/nativert/prebuilt.sh` and replace `tool go run ./scripts/nativert-prebuilt` / `-check` with `tool sh compiler/nativert/prebuilt.sh` / `--check`.
3. Update `scripts/land/dry.sh` cases 7 and 13 to match the new command lines and re-anchor the 2 affected rows in `scripts/land/testdata/mutants.json`.

## Read first
scripts/land/land.sh:1325-1372; scripts/land/dry.sh:465-485,665-690; scripts/land/testdata/mutants.json:335-355,455-475.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: scripts/land/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. Free now: every parent row is accepted in your base. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
scripts/land/land.sh, scripts/land/dry.sh, scripts/land/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -n scripts/land/land.sh`
2. `sh -n scripts/land/dry.sh`
3. `sh scripts/land/dry.sh`
4. `go run ./scripts/mutants -check-apply scripts/land`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts); row written by W1214G/units-roadmap.json

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
