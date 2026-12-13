Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-UI-EXPLORE-SWARM-AND-IDLE-ROWS-RESTORED-AND-KILLED-FAST (branch ember/std-ui-explore-swarm-and-idle-rows-restored-and-killed-fast, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`ux-swarm-can-leave-none` in `std/ui/testdata/mutants.json` is restored to its semantic break (`if out.Len() == 0 { return out }`, not an out-of-bounds `offers[offers.Len()]` panic), and both `ux-swarm-can-leave-none` and `ux-idle-end-reported-as-cut` are killed fresh in under 120s by direct deterministic killers in `std/ui`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! jq -e '.mutants[] | select(.name=="ux-swarm-can-leave-none") | .to | contains("offers.Len()")' std/ui/testdata/mutants.json >/dev/null || { echo 'ux-swarm-can-leave-none still uses offers[offers.Len()] panic'; exit 1; }; } && m=$(mktemp /tmp/ui-ux-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^(ux-swarm-can-leave-none|ux-idle-end-reported-as-cut)$' std/ui 2>&1 | tee "$m"; ! grep -q -E '^(survived|invalid|hung|unjudged)' "$m" && [ "$(grep -c '^killed ' "$m")" -eq 2 ]; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-l (9c43e05c0b): `{ ! jq -e '.mutants[] | select(.name=="ux-swarm-can-leave-none") | .to | contains("offers[offers.Len()]")' std/ui/testdata/mutants.json >/dev/null || { echo 'ux-swarm-can-leave-none still has OOB panic to-clause'; exit 1; }; }` -> exit 1, and `timeout 150s go run ./scripts/mutants -fresh -workers 1 -memory 8GiB -run '^ux-swarm-can-leave-none$' std/ui` -> exit 124 (hung past 150s indexing/running all of `std/ui`). READ `std/ui/testdata/mutants.json` and `git show 586bb9e6f6`: `586bb9e6f6` replaced `ux-swarm-can-leave-none`'s `to` (`if out.Len() == 0 { return out }`) with `let _ = offers[offers.Len()].Kind` (an artificial OOB crash violating Ruling 28 and Ruling 33), and `ux-idle-end-reported-as-cut` lacks a small direct killer.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/ui/explore.ergo` around `swarmOffers` / swarm subset selection and idle-end vs step-cut verdict reporting, plus `std/ui/testdata/mutants.json` around `ux-swarm-can-leave-none` and `ux-idle-end-reported-as-cut` (and `git show 586bb9e6f6` for the original `ux-swarm-can-leave-none` `to`). 2. Restore `ux-swarm-can-leave-none`'s `to` to the real semantic mutation (`if out.Len() == 0 { return out }` when the drawn bitmask selects 0 of a non-empty `offers` slice, skipping the fallback pick of 1 offer — formatted with `ergo fmt`, Ruling 28 & 33). 3. Write two fast deterministic laws/tests in `std/ui/explore.ergo`: `law SwarmNeverLeavesEmptyOffers` (or `test SwarmNeverLeavesEmptyOffers`, calling the swarm filter / tiny 2-offer machine across seeds including mask-0 so `out.Len() == 0` is hit immediately and refuted without a 1000-step UI sweep) catching `ux-swarm-can-leave-none`, and `test IdleEndIsNotReportedAsCut` (driving a small machine that finishes idle before the step budget and asserting the explorer reports idle completion rather than budget cut) catching `ux-idle-end-reported-as-cut`. Point both rows' `killers` directly at `std/ui:<Name>` (or `std/ui:law:<Name>`). Every mutant/test command carries `timeout 300s` (exit 124 = `hung: std/ui`). Run `../bin/ergo fmt` on `std/ui/explore.ergo`, commit, and run `go run ./scripts/residue` after the commit.

## Read first
std/ui/explore.ergo, std/ui/testdata/mutants.json

## From the root
Known reds at this base (main 518), not yours; say "same at the base" and go on: (1) go run ./scripts/residue exits 1 on LedgerEditsApplyOnce for two std/explore rows of internal/residue/testdata/ledger-drift.txt; (2) TestStdExternCallersHoldAuthority fails on fs.linkLawFolder and fs.linkLawCrossDevice; (3) the examples runner and TestRepoLayoutIsClean fail on "examples/limiter: unexpected limits/limitsrpc/testdata/mutants.json"; (4) TestStdGoShareOnlyFalls fails on json.allocsPerRun and slices.allocsPerRun. Each has its fix in the rolling tree or running on the Linux host. Also: "ergo lint A B" exits 2 for two paths at this base: lint one path at a time. A row whose only measure is a cost (allocations, instructions) keeps its Go killer (ruling 35): name it in the request, do not move it.

## Writable
std/ui/explore.ergo, std/ui/testdata/mutants.json, std/ergo.laws, std/native.laws. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo check --strict --fresh ./ui && ../bin/ergo lint ./ui && ../bin/ergo fmt --check ./ui && ../bin/ergo test --fresh -k "(SwarmNeverLeavesEmptyOffers|IdleEndIsNotReportedAsCut)" ./ui'`
2. `go run ./scripts/mutants -check-apply std/ui`
3. `m=$(mktemp /tmp/ui-ux-acc.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^(ux-swarm-can-leave-none|ux-idle-end-reported-as-cut)$' std/ui 2>&1 | tee "$m"; ! grep -q -E '^(survived|invalid|hung|unjudged)' "$m" && [ "$(grep -c '^killed ' "$m")" -eq 2 ]; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): `ux-swarm-can-leave-none` has no artificial OOB/panic `to` (Ruling 28); both `ux-swarm-can-leave-none` and `ux-idle-end-reported-as-cut` are killed (`2` of `2`) fresh within 300s; `ergo fmt --check` and post-commit `go run ./scripts/residue` exit 0.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
