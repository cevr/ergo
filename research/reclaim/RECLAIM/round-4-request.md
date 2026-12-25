implementor RECLAIM r4: ready ~/.cache/baton/wf10/units/RECLAIM/round-4-request.md
Digest: reclaim can now reach the Go caches safely. A rule root that is a symlink is judged and surveyed at its target, or refused naming both, never silently dropped. A `cache go-build PATH` config line opens exactly one recognized Go cache inside a never tree. Inside a cache, `credentials` protects only as a file, so bun's cache is listed. A live Go cache lists age trims (`…:trim-5d`) taken by id, never by --yes, so it can be cut without making every build cold. The receipt reports what each item held, measured from the item, and reads the volume once per apply, marking it Moved when other writers changed it. The dry run fills expected and byRule. Std gains TallyOptions.StopFiles.
Head: ddf08a57dd5332f6b77a39fc654771e467a81943
Checks: ergo test -j 4 ./... in cevr/reclaim at ddf08a5 (exit 0, 24 laws); ergo gen mcp --check ./reclaim.Reclaimer (exit 0); ergo fmt --check ./... (exit 0); bun mutate.ts --judge, 35 tool rows (each killed by a failing law; the 7 first-run survivors and compile kills fixed and judged again); bun scripts/fixture.ts <head reclaim> (exit 0, FIXTURE PASS); bun scripts/fixture.ts <bb6da58 reclaim> (exit 1, FIXTURE FAIL (20)); ergo test ./fs ./fstest in the lane std at b920503b0 (exit 0); stdmut.ts, 2 std rows (both killed by TallyAgreesWithWalk); go test ./internal/sketch/stdlib -run 'Ledger|Mutant' (exit 1: remaining misses are api, flag, json, math, mcp and xml laws of main, none fs)
Left: nothing of the done line

## Heads

- **cevr/reclaim** `/workspaces/.work/reclaim-repo`, main, local only (you push after your privacy grep; mine found 0 hits for `bite|vperf|subvolume|exedev|p6cff2a4` in `git log -p --all`):
  - 4384a75 feat: linked rule roots judged at their target, cache lines inside never trees, secret names as files in caches, Go cache trims by age, receipts measured from the items
  - ddf08a5 test: laws kill every mutant row; the fixture covers a linked root, a cache line, a bun package with lib/credentials, a Go cache trim and the per-volume receipt
- **Ergo lane** `/workspaces/.work/ergo/reclaim`, branch `reclaim`, fast-forwarded to main 486899a1e and pushed to the owner checkout's refs/heads/reclaim:
  - 2b0dbf9d2 feat(std/fs): TallyOptions.StopFiles
  - b920503b0 test(std/fs): runner lines for the fs/fstest laws; StopFiles mutant rows
- The tool needs an ergo with StopFiles: build it from the lane head (`/tmp/opencode/reclaim/ergo4` is one). The binary is `/tmp/opencode/reclaim/reclaim4`.

## For the orchestrator: config lines for this host

Both folders pass the Go-cache recognizer: each has Go's README and the 256 folders `00`–`ff`. Measured: `trim.txt` shows each was trimmed by Go about 16 h before.

```
cache go-build /workspaces/.offload/.cache/go-build
cache go-build /workspaces/.cache/ergo-gocache
```

- **Warning:** the config still has `unattended go-build`. With these two lines, `apply --yes` would empty both caches whole (about 358 + 100 GiB), and every lane build would run cold.
  - If you want only age cuts, drop `unattended go-build`.
  - Then name trims by id: `reclaim apply --plan P --yes --items 'go-build:/workspaces/.cache/ergo-gocache:trim-5d'`.
- The first line is also what `~/.cache/go-build` resolves to. The survey lists that folder once, under the resolved path.

## The done line, item by item

1. **A rule root that is a symlink.**
   - `Survey` resolves each root through a new operation type `reclaim.Links` (the host provider is `links.Host`, Go's EvalSymlinks; the memory one is `HomeLinks`).
   - It judges both the link and the folder it leads to by the guard: never trees, protected names, kept paths.
   - It then either surveys the folder as that rule's root, or refuses it as `<link>: a link to <target>, which is refused: <why>`.
   - Law `LinkedRootIsDirect` (reclaim/survey.ergo): the go-build answer through `~/.cache/go-build -> /data/gocache` equals, field for field, the answer of a go-build rule rooted at `/data/gocache`. Under `never /data` both are refused, the link's refusal names the target, and neither lists anything.
   - The Whole regenerable caches are now emptied (`How = Contents`) and their folder kept. Removing a link's target folder would leave the link dangling, and Go's cache would no longer open: its `MkdirAll` fails on a dangling link.
2. **A cache inside a never tree.**
   - The line is `cache RULE PATH`, for go-build and npm, the rules with a recognizer (`Shape`).
   - At load, a line fails `BadConfig` if it is a never line or above one, holds a protected name, or names a rule with no shape.
   - At survey, a folder that does not look like the rule's cache, or that is a link, is a typed `NotACache` (report key `notCaches`) and lists nothing.
   - The guard opens exactly that folder and its inside, and only against config never trees. Built-in trees, keep.d paths and protected names still refuse.
   - Law `CacheLineOpensOnlyItsFolder` (reclaim/config.ergo):
     - the named Go cache is listed and `--force` takes it;
     - `/work`, `/work/other/data` and every `/work/<name>` outside the cache stay refused;
     - `/work/notgo` is a NotACache;
     - five bad lines fail to load.
   - `ConfiguredNeverBeatsForce` still holds unchanged. It now also checks that a path kept after the survey is not taken by Force.
   - **Why a typo is safe:**
     - It **cannot** open a never tree whole or above, a built-in tree (`~/.ssh`, `/etc`, …), a kept path or a protected name. The line is refused at load, or the guard still refuses.
     - It **cannot** remove anything that is not a folder with Go's README and all 256 entry folders, or npm's `index-v5` and `content-v2`.
     - The most a wrong path **can** do is name another real Go or npm cache, which is regenerable. Even that goes only through the usual consent: `--yes` only if the rule is unattended, else `--force` or by id.
     - Inside it, `.git`, `.lock` and secret files still refuse the whole cache.
3. **Protected names in a package cache.**
   - Rule: inside a Regenerable rule's tree (a tool's own store of downloaded and built files), the secret names `credentials`, `id_rsa`, `id_ed25519`, `.env` and `.envrc` protect only as a file or link. A folder of that name is walked: it is package code, and a real `credentials` file inside it still stops the tally.
   - `.git`, `.lock`, the `.env.*` prefix and config `name` lines protect as any kind, everywhere.
   - Outside caches (scratch, tmp, the Costly `cache` children) nothing changes.
   - It is built on a std addition, `fs.TallyOptions.StopFiles`. Its law: `TallyAgreesWithWalk` gains a `lib/credentials/` folder (no stop) and a file stop.
   - Law `CacheSecretsAreFiles` (reclaim/guard.ergo): a bun cache with `sdk@2.0.0@@@1/lib/credentials/index.js` is listed; an npm cache holding a `credentials` file is refused; a scratch folder holding `lib/credentials/` is still refused.
   - The fixture checks the same on real btrfs.
4. **The dry run's receipt.**
   - `Applied.Expected` and `ByRule` (now `{rule, items, expected, removed}`) count the items removed or, in a dry run, to be removed. `Removed` is 0 in a dry run.
   - Law `DryExpectsWhatApplyRemoves` (disk/disk.ergo): on an unchanged home, the dry `--force` run's total and per-rule expected equal the real apply's, and the real apply's measured `Removed` equals its `Expected`.
5. **The Go cache on a live host.**
   - For each Go-shaped go-build tree, the survey lists trims at 1, 5, 14 and 30 days: `go-build:<root>:trim-Nd`, with `How = Trim{Cutoff}`. Each gives the bytes (exclusive and allocated) and the count of the `-a`/`-d` entries whose time is before the survey minus N days. Go moves an entry's time forward on use, and its own trim removes entries past 5 days.
   - The Why carries how long ago Go last trimmed it (from `trim.txt`). The age is a word in the item id, so no flag is needed.
   - No consent flag takes a trim. The remover re-reads each folder and removes only the entries still older than the cutoff, so an entry Go used since the survey stays.
   - Law `GoTrimKeepsRecent` (disk/disk.ergo), on a fixture cache with entries of known ages:
     - the one-day trim lists exactly the 3 old entries, and no 5-day trim is listed;
     - Force does not take it;
     - applied by id, it removes the 2 old entries not touched since the survey, with their exact bytes;
     - it keeps the touched one, the new entry, a non-entry file, the README and the folder.
6. **Finding 4 (the receipt on a live host).**
   - `Removed{Own, Allocated, Files}` is measured from the item at its removal: the remover tallies it with extent maps just before removing.
   - The Gauge returns `Free{Volume, Bytes}`, keyed by the mount's source. `Apply` reads each volume once before the first removal and once after the last. The receipt's `volumes` holds `{volume, gained, removed, allocated, mark}`, where `mark` is `Accounted` or `Moved{by}`.
   - No item has a freed field any more.
   - Law `ReceiptMeasuresTheItems` (replaces ReceiptIsTheVolumeDelta):
     - on a quiet home, every item's own equals its expected, and its allocated and files equal the survey's;
     - the go-build reflinked pair holds less own than allocated;
     - the volume is `Accounted`;
     - under a remover that appends to another file after each removal (another writer), every item reads the same, and the volume's gain falls short by exactly the writer's bytes, marked `Moved{by: gained − removed}`.

## Red at base, green at head

| Check | Base bb6da58 | Head ddf08a5 |
| --- | --- | --- |
| `bun scripts/fixture.ts <binary>` | FIXTURE FAIL (20): the config's `cache` line is "an entry is a keyword and one value"; at the base the link and the bun cache are not reached | FIXTURE PASS (22 checks) |
| New laws | absent at the base: LinkedRootIsDirect, CacheLineOpensOnlyItsFolder, CacheSecretsAreFiles, DryExpectsWhatApplyRemoves, GoTrimKeepsRecent, ReceiptMeasuresTheItems | each kills its mutant rows (testdata/mutants.json: reclaim-link-*, reclaim-cache-line-*, reclaim-cache-secrets-*, reclaim-dry-expects-nothing, reclaim-trim-*, reclaim-volume-never-moved, reclaim-item-bytes-not-measured, reclaim-contents-removes-root) |

On real btrfs (fixture):
- The volume gained 9,895,936 bytes, which equals the receipt's one reading, marked Accounted.
- go-build's own bytes were 1,052,672 of 17,829,888 allocated: the 8 MiB clone pair is counted once.
- The 5-day trim removed exactly the entry its mtime puts 10 days old.

## Mutants

- Tool: 35 rows, all judged with `bun /tmp/opencode/reclaim/mutate.ts <repo> --judge`. It applies each row, runs its anchor packages, and restores the file.
- The first run had 3 survivors from round 2's unjudged rows. Each was a real gap, now closed:
  - `reclaim-guard-no-ancestors`: the law now refuses `~/.local/share`;
  - `reclaim-items-without-yes`: the law now covers `--force --items` without --yes;
  - `reclaim-disk-skips-identity`: the replaced tree now keeps the same files, so only its identity differs.
- One survivor found in the second run, also closed: `reclaim-chosen-skips-guard`. A path kept since the survey is not taken by Force.
- Four rows died only by a compile error; their `to` text was rewritten so they compile, and they were judged again. The same was done for one std row.
- Std: 2 rows (`fs-tally-stopfiles-*`), both killed by TallyAgreesWithWalk.

## Departs from

- Departs from: "in the reclaim repo": item 3 needs a kind-aware stop in `fs.TallyTree`, a std change. It is in the lane, two commits on main 486899a1e. Without it, the tool would have to copy the tally.
- Departs from: plain check commands: heavy checks ran inside `systemd-run --user --scope -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19` with GOMAXPROCS=4.
- Departs from: "change nothing on the host": the fixture mounts its own btrfs loop image under a temp folder with `sudo -n mount`, and unmounts and removes it, as in round 2. Nothing else on the host was applied or changed.

## Follow-ups

- Base reds:
  - `TestStdLawLedger` misses runner lines for laws of main's api, flag, json, math, mcp and xml (none from this unit). I added the missing fs/fstest lines, which were this unit's debt from rounds 1 and 2.
  - The round-2 reds in check still stand.
- EachChild children that are links (such as a `~/.cache/<x>` link) are still passed over silently. Only rule roots are resolved.
- The MCP schema still marks every ApplyAsk field required (round 2's follow-up).
