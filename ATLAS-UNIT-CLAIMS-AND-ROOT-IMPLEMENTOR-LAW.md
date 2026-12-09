Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-UNIT-CLAIMS-AND-ROOT-IMPLEMENTOR-LAW (branch ember/atlas-unit-claims-and-root-implementor-law, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Answer Section s (unit 2/2, items 1 & 2 of 2026-12-08-unhobbling-post-bearing-on-atlas.md): (1) in modules/atlas/subagent/unit.ergo, separate who holds UnitImplementing (RoleRoot or RoleImplementor) from the landing guarantee MayLand (a head still lands ONLY after VerifyRunPassed in UnitVerifying), proved by law MayLandHoldsForRootAndChildHolderAlike; (2) in modules/atlas/unitrun/claims.ergo, define operation type PathClaims (Claim, ExpandIfUnclaimed, Release, HolderOf) with memory provider and member law TwoOpenUnitsNeverHoldOnePath.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
(t=$(mktemp /tmp/u10-done.XXXXXX) && (cd modules/atlas && ERGO_CACHE=/tmp/u10-cache ../../bin/ergo test --fresh ./subagent --filter '^MayLandHoldsForRootAndChildHolderAlike$' && ERGO_CACHE=/tmp/u10-cache ../../bin/ergo test --fresh ./unitrun --filter '^TwoOpenUnitsNeverHoldOnePath$') >"$t" 2>&1; r=$?; tail -n 10 "$t"; grep -E '^ok law .*MayLandHoldsForRootAndChildHolderAlike' "$t" && grep -E '^ok law .*TwoOpenUnitsNeverHoldOnePath' "$t"; rc=$?; rm -f "$t"; [ "$r" -eq 0 ] && [ "$rc" -eq 0 ])
```
Red at the base: READ modules/atlas/subagent/unit.ergo:35-44 (RoleOfPhase(UnitImplementing) unconditionally returns RoleImplementor, forcing child delegation for 2-string edits) and research/ATLAS/2026-12-08-unhobbling-post-bearing-on-atlas.md:38-58 (8 blocked hand-backs + 19 path-list extensions in 48 h; no PathClaims contract exists). RAN done_cmd at 838e044cd: exit 1 ('no test or law matches --filter "^MayLandHoldsForRootAndChildHolderAlike$" in ./subagent'). RAN accept_cmds at 838e044cd: segment 1 exit 0 ('ok law RetiredRolesRefused (proved: 1 case)'), segment 2 exit 0 ('ok law ATreeHeadSaysWhatTheFilesHold (100 cases)'), segment 3 exit 0 ('check-apply: 0 rows do not apply'), segment 4 exit 0 (residue silent).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In modules/atlas/subagent/unit.ergo, allow UnitWorld (or NewUnitWorldWithHolder) to record ImplementingHolder (RoleImplementor by default, or RoleRoot when chosen, rejecting RoleVerifier and retired roles), keep RoleOfPhase backwards-compatible for existing callers while adding HolderOfPhase(w UnitWorld), and prove law MayLandHoldsForRootAndChildHolderAlike (whether RoleRoot or RoleImplementor holds UnitImplementing, LandHead never succeeds without VerifyRunPassed in UnitVerifying). 2. Create modules/atlas/unitrun/claims.ergo defining operation type PathClaims { Claim(unit string, paths []string) fails PathConflict, Expand(unit string, path string) ExpandedClaim fails PathConflict, Release(unit string), Holder(path string) option.Option[string] } with member law TwoOpenUnitsNeverHoldOnePath (an unclaimed path expansion succeeds and records the expansion; a path held by another open unit fails with PathConflict naming the holder; after Release, another unit can claim it) and a MemoryClaims provider implementing PathClaims. 3. Run ../../bin/ergo fmt on both .ergo files and add formatted mutant rows in modules/atlas/testdata/mutants.json killed by the two new laws.

## Read first
modules/atlas/subagent/unit.ergo:1-185; modules/atlas/unitrun/workspace.ergo:1-90; tmp/orchestrate/wf10/research/ATLAS/2026-12-08-unhobbling-post-bearing-on-atlas.md.

## From the root
Another worker is adding a package under modules/atlas/cache on another branch; the module ledger (modules/atlas/testdata/mutants.json) and ergo.cases merge by rows and lines, so add yours and leave the others as they are.

## Writable
modules/atlas/subagent/unit.ergo, modules/atlas/unitrun/claims.ergo, modules/atlas/testdata/mutants.json, modules/atlas/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/atlas && ../../bin/ergo test --fresh ./subagent --filter "^RetiredRolesRefused$"'`
2. `sh -c 'cd modules/atlas && ../../bin/ergo test --fresh ./unitrun --filter "^ATreeHeadSaysWhatTheFilesHold$"'`
3. `go run ./scripts/mutants -check-apply modules/atlas`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Implements owner's 2026-12-08 unhobbling review ('there are sometimes where i feel like we force the main orchestrator to delegate to a subagent') without weakening MayLand ('verified before land'); member law on PathClaims is authority.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
