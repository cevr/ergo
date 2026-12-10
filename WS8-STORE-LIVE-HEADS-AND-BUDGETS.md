Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WS8-STORE-LIVE-HEADS-AND-BUDGETS (branch ember/ws8-store-live-heads-and-budgets, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Pure-Ergo `compiler/evict` (`heads.ergo`, `manifests.ergo`, `evict.ergo`) tracks workspace/branch live-head manifests (`heads/workspaces/<id>.json` holding live artefact/proof digests, repo key, and workspace root), marks unreferenced `Proof`, `Verdict`, and `Download` entries unreachable instead of unconditionally `Live = true`, enforces a 2 GiB per-repository budget before evicting under-budget repositories under the 10 GiB machine cap, and provides `ShrinkIdle` so an idle cache trims stale/dead workspaces without a build, held by laws `StoreEvictsUnreachableFirst`, `RemovedWorkspaceFreesItsExclusiveEntries`, and `RepoOverBudgetEvictedBeforeRepoUnderBudget`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/evict/manifests.ergo ] || { echo 'missing compiler/evict/manifests.ergo'; exit 1; }; } && { git grep -F 'StoreEvictsUnreachableFirst' -- compiler/evict/ >/dev/null || { echo 'missing StoreEvictsUnreachableFirst in compiler/evict/'; exit 1; }; } && { git grep -F 'RepoOverBudgetEvictedBeforeRepoUnderBudget' -- compiler/evict/ >/dev/null || { echo 'missing RepoOverBudgetEvictedBeforeRepoUnderBudget in compiler/evict/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ws8-evict.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])(StoreEvictsUnreachableFirst|RemovedWorkspaceFreesItsExclusiveEntries|RepoOverBudgetEvictedBeforeRepoUnderBudget)\$" ./evict' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?StoreEvictsUnreachableFirst([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?RemovedWorkspaceFreesItsExclusiveEntries([[:space:]]|$)/{b=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?RepoOverBudgetEvictedBeforeRepoUnderBudget([[:space:]]|$)/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'StoreEvictsUnreachableFirst\|RepoOverBudgetEvictedBeforeRepoUnderBudget' -- compiler/evict/` -> nothing (`compiler/evict/heads.ergo` reads only tool executable records under `heads/*.json` and marks `Proof`/`Verdict`/`Download` entries permanently live).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/evict/heads.ergo:1-168, compiler/evict/evict.ergo:1-260, compiler/evict/memory.ergo:1-150, and docs/specs/workspace.md:90-120 (WS-8). 2. Create `compiler/evict/manifests.ergo`: define `WorkspaceManifest{Workspace string, Repo string, Root string, UpdatedAt int64, Reach []string}` stored at `<root>/heads/workspaces/<id>.json`; a manifest is live only when `d.Look(m.Root)` exists (or `held(d, manifestPath)` is true) — a removed workspace directory marks its manifest dead and eligible for cleanup (`ShrinkIdle`). 3. Update `compiler/evict/heads.ergo` and `compiler/evict/evict.ergo` (preserving existing `LoadHeads` and `Evict` signatures or adding `EvictWithManifests` / `ShrinkIdle` so existing callers and laws stay green): when workspace manifests are present, an entry (`Object`, `Native`, `Proof`, `Verdict`, `Download`) is `Live` iff at least one live `Head` or live `WorkspaceManifest` reaches its digest; entries not reached by any live head are evicted first (oldest mtime first), then entries belonging to repositories exceeding the 2 GiB per-repository budget (`DefaultRepoBudget = 2 * 1024 * 1024 * 1024`, configurable in policy), and only then live entries by LRU until total counted bytes (accounting for shared inodes once!) are `<= capBytes` (`DefaultCapBytes = 10 * 1024 * 1024 * 1024`). 4. Prove laws `StoreEvictsUnreachableFirst`, `RemovedWorkspaceFreesItsExclusiveEntries`, and `RepoOverBudgetEvictedBeforeRepoUnderBudget` over `memory.ergo`'s `Disk` provider. 5. Add mutant rows `evict-ws8-live-before-unreachable`, `evict-ws8-removed-workspace-kept-live`, and `evict-ws8-ignores-repo-budget` in `compiler/evict/testdata/mutants.json`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
compiler/evict/heads.ergo:1-168; compiler/evict/evict.ergo:1-280; compiler/evict/memory.ergo:1-150; docs/specs/workspace.md:90-120.

## From the root
Shares files with: EVICT-LEDGER-ROWS-REANCHOR-OFF-GO-KILLERS (Ember batch 21: compiler/evict/testdata/mutants.json:1-240, merge=ergo-rows); MODFETCH-NATIVE-GET (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); NB12-NATIVE-STORE-AND-CLONE-OUT (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); CACHE-EXPLAIN-COST (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); V-RIFF-EVAL-REPLAYS-STORED-CASES (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); RIFF-GEN-HUB-DECODE-OUTCOME-LINEAR (compiler/ergo.cases:1+ (checked law records, merge=ergo-lines)); GEN-RPC-IN. Keep to your ranges; move and reformat nothing.

## Writable
compiler/evict/evict.ergo, compiler/evict/heads.ergo, compiler/evict/manifests.ergo, compiler/evict/disk.ergo, compiler/evict/memory.ergo, compiler/evict/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./evict && ../bin/ergo fmt --check ./evict'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./evict'`
3. `go run ./scripts/mutants -check-apply compiler/evict`
4. `m=$(mktemp /tmp/gf-ws8-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^evict-ws8-' compiler/evict 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:107, 118 (WS-8 one store with 10 GiB cap evicting what no live head reaches first) and state.md:3887 (STORE-IDLE-CACHE-SHRINKS).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
