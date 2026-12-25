ready: research page for unit STORAGE-TOOL, round 1 (planner). Nothing was built, scanned or deleted.

# STORAGE-TOOL: a storage survey and reclaim tool in Ergo

Owner words: `owner.md` beside this page (2026-11-21; q292: own repository under cevr).

Labels on claims: **measured** (I ran the read or the grep named), **from source** (file:line or URL), **inferred**, **guess**.
Read at: Ergo `main` efb40d220 (main checkout, read-only); the original at commit `061964d` (shallow clone in `/tmp/opencode/storage-tool/src`, 532 KiB, removed at hand-back).

Departs from: the planner protocol's `spec.md` with a red acceptance check. The orchestrator asked for this research page instead; no build was allowed, so each proposed unit's acceptance check is written and its "red now" is by source reading, not by a run.

North stars this design serves: guarantees (the three laws are the product), composability (providers per platform through one contract), consistency (std's one-package pattern, API first). It costs: simplicity (four new std operations). Performance is planned, not claimed.

## 1. The original, from source

| Fact | Evidence |
| --- | --- |
| TypeScript on Node >= 20.11, React 18, drawn by `@zenbu-labs/pixel` (an Electron-based graphics runtime). Platforms: darwin and linux, arm64 and x64. Version 0.1.0. | from source: `package.json` (engines, dependencies, os, cpu); `README.md` Requirements |
| Licence MIT, "Copyright (c) 2026 the fix-storage authors". | from source: `LICENSE:1-3` |
| Size: 4,869 lines in `src/`, `test/`, `bin/` and `install.sh`. | measured: `wc -l` |
| **Scan engine is `du`.** It lists each root with `readdir`, counts loose files with `lstat` (`blocks * 512`), and starts one `du -skx <folder>` process per subfolder, 6 at a time. | from source: `src/core/scan.ts:95`, `:151`, `:189-190`, `:203-225`, `:236-249` |
| On macOS a watchdog runs `ps -o cputime=` every 5 s per `du` and kills a `du` that used no CPU (a privacy prompt). | from source: `scan.ts:85`, `:103-122` |
| Drill-down walks again: the culprit finder runs a second `du -kx -d 12` over the folder; a folder listing runs `du` per subfolder, 4 at a time. | from source: `src/core/browse.ts:118`, `:85` |
| "System data" is what the file system reports as used less what the scan measured. | from source: `scan.ts:253-258` |
| Shared blocks are counted once per file: "shared data can make their sum larger than filesystem usage". It has no clone or reflink accounting. | from source: `README.md` (Keys section, last paragraph); no `FIEMAP`/`clone` in `src/` (measured: grep) |
| **Scan targets (macOS):** 37 fixed roots in 9 categories (apps, developer, photos, movies, documents, music, system, caches, trash): `/Applications`, `~/Library`, tool folders (`~/.cargo`, `~/go`, `~/.bun`, ...), `~/Library/Caches`, `~/.cache`, `~/.npm`, DerivedData, `~/.Trash`. | from source: `src/core/categories.ts:112-166` |
| **Scan targets (Linux):** each mounted file system is one "drive", read from `/proc/self/mountinfo` and `lsblk -J`; a bind mount or a set of btrfs subvolumes is measured once. | from source: `src/core/drives.ts:78-81`, `:166`; `README.md` "Linux, drives and dual boot" |
| **Labels:** `junk`, `unused`, `system`, `yours`, from the name, the place and the last use (`mdls kMDItemLastUsedDate` in batches of 40 on macOS; atime vs mtime on Linux). Rules are an ordered list of string and regex tests. | from source: `src/core/classify.ts:12`, `:92-117`, `:125-196`; `browse.ts:206-253` |
| **Removal:** caches and Trash items are deleted for good (`fsp.rm(recursive, force)`); everything else moves to the Trash (`/usr/bin/trash` or Finder on macOS; the freedesktop.org trash on Linux). Only the `caches` and `trash` categories can be cleared whole. | from source: `browse.ts:404-454`; `src/core/clean.ts:9`, `:73-101`; `src/core/trash.ts:67-131`; `categories.ts:169` |
| **Safety model:** (1) a refusal function: a fixed protected set (roots, mount points, `/`, home, Keychains, Mail, `~/.ssh`, `~/.gnupg`, browser profiles), managed prefixes (`/System`, `/private`, `/usr`, `/etc`, `/var`, ...), other drives, and anything outside the scanned roots; (2) a bulk clear re-checks that each path is strictly inside the category's own roots; (3) a second keypress within 4 s; (4) `--dry-run` pretends; `--demo` reads nothing; (5) a look-only drive (Windows, another Linux, boot) removes nothing. | from source: `browse.ts:317-399`; `clean.ts:67-78`; `src/ui/store.ts:548`, `:662-673`; `clean.ts:80-82`; `layout.ts:25-29` |
| Dry run is **not** the default; the default run deletes after two keypresses. | from source: `src/main.tsx:8`; `README.md` Usage |
| Tests: 8 tests in one file, on disk-usage accounting and dry run. None tests the refusal function or a deletion. | measured: `grep` of `test/disk-usage.test.ts` |
| The safety rules are conventions in code, not checked properties: `deleteForGood(path, category)` takes any path; only its callers apply `cannotRemove`. | from source: `browse.ts:451-454`, `store.ts:520`, `:571` |

What we take: the label idea (what a thing is, why, and the command that shrinks it), the refusal list, the look-only idea, trash for user data. What we do not take: the `du` subprocess engine, the pixel interface, the fixed consumer-desktop categories, deletion as the default mode.

## 2. What we do by hand today

### The Mac skill (`~/.claude/skills/reclaim/`, 1,508 lines of TypeScript and prose; measured: `wc -l`)

- Four steps: survey (read-only), ask, remove, report. `df` is the only measure of freed space. (from source: `SKILL.md` §1-4)
- Three tiers: A regenerable (ask per category), B costly to get back (per item), C user data (per item, never pre-selected, goes to the Trash). (from source: `SKILL.md` §2)
- A never-touch list: source code, `.git`, uncommitted or unpushed work, anything `[busy]`, anything `held:`, Photos, Mail, Messages, Keychains, `~/.ssh`, credential and `.env` files, `work`'s `.registry`, `.trusted`, `.lock`. (from source: `SKILL.md` §1, §2)
- Clone-aware sizes: on APFS each file's private bytes and clone family (`ATTR_CMNEXT_PRIVATESIZE`, `ATTR_CMNEXT_CLONEID`, `ATTR_CMNEXT_CLONE_REFCNT`) through `getattrlistbulk`; a folder frees its private bytes plus each clone family wholly inside it. Recorded agreement with `df`: 1.563 GiB estimated, 1.562 GiB freed, 4.0 GiB by `du`. (from source: `scripts/clone-size.ts:1-12`, `:89-141`; the 0.1% figure is the skill's own, not re-measured here)
- Removal by the owning tool's command where one exists (`bun pm cache rm`, `go clean -cache`, `xcrun simctl delete unavailable`, `work rm`), by exact path otherwise. About 20 cache rules, each with a busy pattern matched against the process list. (from source: `scripts/survey.ts:129-146`, `:84`)
- Held items: `work gc` is not offered (a data-loss finding) and the work trash is kept until 2026-12-06. (from source: `SKILL.md` §1; `survey.ts:267-271`)
- On btrfs, `du` overcounts reflinks; `btrfs filesystem du -s` gives the exclusive part. A loop-mounted image needs `fstrim` before the host disk sees the space. (from source: `SKILL.md` §1, §3)

### The workbox, from the run ledger (`plan.md`, line numbers given; peer sessions are not named)

| What was done by hand | Ledger |
| --- | --- |
| Old Trash items removed (4,062 items, `df` +43G); each peer session cleaned its own items; `fstrim /workspaces` after each | 901, 902, 904 |
| 7 copy-on-write workspaces removed and 36 GiB trimmed, but `/` unchanged and `/workspaces` +1G: the clones shared their blocks | 902 |
| An item held until **its own** user confirmed | 907, 909 |
| Go build cache on the Mac trimmed by LRU to a cap; a job refused under 15 GiB free | 947, 1093, 4199, 4201 |
| Skill survey, 18 -> 64 GiB free: `/tmp` tool caches, package caches, old CLI versions, logs, Trash; transcripts kept by owner choice | 1660, 1663, 2095 |
| Stale scratch under `/tmp/opencode` removed by exact-path scripts (42G, 39G, 22G) at 97-100% full | 1905, 1956, 3019 |
| Module-cache entries idle 3-4 h removed; the cache grew 19G in a day | 1956, 2094 |
| A test leak: 68 GB of `/tmp` cache folders older than 4 h | 2438 |
| Idle lane Go caches trimmed (104 at once), then an hourly timer (idle 60 min) | 3303 |
| 59 idle workspaces and 72 idle Go caches removed (407 GB), 93% -> 77% | 3650 |
| Gates failed on ENOSPC three times | 2218, 2260, 2307 |

Failures of the hand process, each of which a law below must exclude:

| Failure | Ledger | Law that excludes it |
| --- | --- | --- |
| A script with an empty variable copied `/` into `/tmp` (disk 100%) | 1908 | L3: a path is absolute, non-empty and not a protected root, by type |
| The hourly trim deleted a cache a running merge was using | 3639 | L4: a busy candidate is never removed |
| `gc -idle -archive` removed a copy with fresh edits | 2762 | L2: removal only of what a survey listed, with the identity it had then |
| A trash-purge bug deleted almost every btrfs subvolume under `/workspaces` | common.md, "INCIDENT 2026-11-19 22:01Z" | L2 and L3: bases and registry files are protected; a removal names one surveyed entry |
| `du` promised space a clone did not free | 902 | L5: the survey's figure is the bytes no other file shares; the receipt's figure is the volume's delta |

Standing owner rules the tool must carry: no trash on the workbox for removed workspaces (common.md, "NO TRASH ON THE WORKBOX"); no `work gc` before 2026-11-23 and the work trash held to 2026-12-06 (common.md, "DISK"); scratch is removed at hand-back by exact path (common.md, "SCRATCH IS REMOVED AT HAND-BACK").

### `work`'s storage actions (from source: `modules/work/README.md`; `modules/work/system/trees.ergo`)

`work` already measures a workspace's usage through its `Cloner` contract: `btrfs filesystem du -s --raw` through `exec` on btrfs (`trees.ergo:168-183`), `du -sk` for a plain copy (`:200-212`), and `Unsupported` on APFS ("APFS does not report the blocks a tree shares", `clonefile/clonefile.ergo:70-72`). The skill's `clone-size.ts` shows APFS does report them per file. So `work` is a second caller for the private-bytes unit below.

## 3. Design

### Name and place

Proposed name `reclaim` (binary `reclaim`, repository `cevr/reclaim`): it says what the tool does and it is the name the owner already uses for the task. The name and the visibility are owner question 1. The repository builds against a pinned Ergo release; its `ergo.mod` names the module `github.com/cevr/reclaim`.

### Layout (Go layout, files named by concept, laws beside what they are about)

```
ergo.mod
reclaim/                 the domain; imports no provider
  path.ergo              Path: absolute, clean, non-empty (construction authority); Protected(Path) and its laws
  candidate.ergo         Candidate, Tier (Regenerable | Costly | UserData), How (ByCommand | ByPath | ToTrash | Held)
  size.ergo              Size { Own, Apparent, Method }; Method = Private | Exclusive | Blocks
  tree.ergo              operation type Tree (reads sizes) + laws
  volumes.ergo           operation type Volumes (space, mounts) + laws
  holders.ergo           operation type Holders (who uses a path) + laws
  catalog.ergo           Rule, the rules as data; Classify(entry) Verdict
  survey.ergo            Survey(roots) Surveyed       needs Tree | Volumes | Holders
  approval.ergo          Approve(Surveyed, picks) Approved   (the only constructor of Approved)
  remover.ergo           operation type Remover + laws; Apply(Approved) Receipt  needs Remover | Volumes | Tree | Holders
  api.ergo               Api: survey, show, approve, apply  (API FIRST)
  reclaimcli/            generated by `ergo gen cli ./reclaim.Api`
memory/                  a disk in memory: nodes with blocks, clone families, mounts, processes; counts every read and write
dry/                     Remover that records and changes nothing
darwin/                  Tree by getattrlistbulk; Volumes by statfs; trash by the system command
linux/                   Tree by getdents64 + statx; private bytes by FIEMAP or btrfs; Volumes by mountinfo + statfs; fstrim hint
tools/                   Holders by the process table; removal commands of owning tools (go, bun, npm, work, docker) through exec.Runner
cmd/reclaim/main.ergo    the only place that picks providers; binds dry.Remover unless --apply
```

This is `modules/work`'s shape (domain with contracts and laws, `memory` as the tests' provider and the laws' reference, providers named after their dependency, a generated CLI of the Api; from source: `modules/work/README.md` package table).

### Laws

Each law runs on `memory` (in process) and is a member law where it speaks of one operation type, so every provider must pass it.

| Law | Statement | How Ergo holds it |
| --- | --- | --- |
| **L1 Survey never deletes** | For every disk `d` and roots `r`: the disk after `Survey(r)` equals `d`, and the memory provider's write count is 0. | First by the row: `Survey` needs `Tree | Volumes | Holders`, and none of those has a writing operation, so a survey that reaches `Remover` or `fs.Writes` does not check. Then the law, for providers. |
| **L2 Remove only surveyed and approved** | For every disk, survey `s`, picks `p` and any writes `w` between survey and apply: after `Apply(Approve(s, p))`, every path outside the picked candidates of `s` is unchanged, and a picked candidate whose identity changed since `s` fails `Stale` and is unchanged. | `Remover.Remove` takes an `Approved`, which has an unexported field: only `Approve` builds one, from a `Surveyed` and ids that are in it (construction authority, S114). The frame part is a model-based property over generated disks and write sequences. |
| **L3 Never-touch list** | For every path `p`: if `Protected(p)`, or `p` is an ancestor of a protected path, or `p` is inside a protected folder, then no `Surveyed` holds `p` as a candidate, `Approve` fails `Refused`, and every `Remover` fails `Refused` (member law `RemoverRefusesProtected`). | `Protected` is one pure function in the domain; three places call it, so one mutant in a caller is caught by the others' laws. `Path` cannot be empty or relative. |
| **L4 Busy and held are not removed** | A candidate with a holder, or `How = Held`, is listed with the reason and has no removal; `Apply` re-reads holders and fails `Busy`. | `How` is a closed union; `Apply` matches it exhaustively, and `Held` has no removing branch. |
| **L5 Freed is the volume's delta** | On `memory` with clone families: `Surveyed.Own(c)` equals `Space` before less `Space` after removing `c`. A `Receipt` reports the delta, never the survey's figure. | Law against the memory disk's block model (the same model as `work`'s memory `Cloner`: trees of blocks, volumes, mounts). |
| **L6 Dry changes nothing** | `dry.Remover` passes L2 and L3 and leaves every disk equal. | Dry run is a provider, not a flag inside the remover: `main` binds it by default, and the row of `main` shows which one is bound. |

The never-touch list (domain data, one place): `/`, the home folder, every mount point and volume root, anything on another volume than the surveyed one, `.git` folders, a checkout with uncommitted or unpushed work, `~/.ssh`, `~/.gnupg`, keychains and keyrings, credential and `.env` files, browser profiles, Photos, Mail and Messages stores, system-managed prefixes (`/System`, `/usr`, `/etc`, `/var`, `/boot`, ...), `work`'s `.registry`, `.trusted`, `.lock` files and `.work` folder, a `work` base, and every path listed in a keep file (owner question 5). Sources: the original's `protectedPaths` and `LINUX_MANAGED` (`browse.ts:317-380`), the skill's "Leave alone" list (`SKILL.md` §2), the ledger failures above.

Workspaces are never removed by path: a workspace candidate's `How` is `ByCommand(work rm <name>)`, so `work`'s own checks (held work, descendants; from source: `modules/work/work/remove.ergo:11-134`) stay in force.

### Api and transports

`reclaim.Api` has four operations: `survey` (writes a `Surveyed` with a digest), `show` (a table or JSON of one survey), `approve` (ids of one survey -> an `Approved` token), `apply` (an `Approved` -> a `Receipt`). The CLI and an MCP server are projections (API FIRST, common.md). An agent calls `survey`, asks the owner, then calls `apply` with the survey's digest and the approved ids. There is no flag that approves `UserData` in bulk.

### Providers

| | darwin | linux |
| --- | --- | --- |
| Entries and sizes | `getattrlistbulk`: one call returns many entries with type, allocated size, private size, clone id and clone count (from source: https://keith.github.io/xcode-man-pages/getattrlistbulk.2.html; `clone-size.ts:89-141`) | `getdents64` for names and types (`d_type`; from source: https://man7.org/linux/man-pages/man2/getdents.2.html) plus one `statx` per entry for blocks and times |
| Bytes removal frees | private bytes + clone families wholly inside | `FS_IOC_FIEMAP` extents not flagged shared, or `btrfs filesystem du` exclusive bytes (from source: `trees.ergo:168-183`; the same two methods are what https://raw.githubusercontent.com/dundee/gdu/master/README.md describes under "Reflinks and shared extents") |
| Space | `statfs` of `/System/Volumes/Data` | `statfs` per mount; mounts from `/proc/self/mountinfo` |
| User data | the Trash (system `trash` command) | owner question 2 (recommended: no trash; per-item approval, then permanent) |
| After removal | nothing | a loop-mounted volume needs `fstrim`; the tool prints the command (it needs sudo) and does not run it |

### Prior art (short)

- gdu (Go): parallel scan; `--exclusive-size` by FIEMAP on Linux and `ATTR_CMNEXT_PRIVATESIZE` on macOS; a constant-memory analyzer when only top-level totals are asked; `--no-delete`. (from source: gdu README, URL above)
- dua (Rust): "parallel by default"; `dua clean` lists disposable folders, largest first, and deletes nothing by itself; APFS clone deduplication is opt-in because it slows the walk. (from source: https://raw.githubusercontent.com/Byron/dua-cli/main/README.md)
- Erlang/OTP (Elixir's host): `file:list_dir` returns names unsorted, `read_link_info` returns one `file_info` record with size, type, times, links and inode; `del_dir_r` deletes a tree. No batch entry read. (from source: https://www.erlang.org/doc/apps/kernel/file.html)
- Go: `os.ReadDir` reads with an 8,192-byte buffer and sorts by name; `filepath.WalkDir` calls `os.ReadDir` per directory; darwin reads with `readdir_r`. (from source: go1.27.4 `os/dir_unix.go:29`, `os/dir.go:114-122`, `path/filepath/path.go:310-319`, `os/dir_darwin.go:57`)
- Gleam, ReScript and MoonBit: not read for this page; their file APIs wrap the host's (guess). No claim rests on them.

None of these states its safety rules as checked laws; that is the part with no prior art found (inferred from the sources above, which describe deletion guards as behaviour and flags).

## 4. Gaps in Ergo's std

State of `fs` on main (measured: grep of `internal/sketch/std/fs/fs.ergo` and `runtime/v1/host.go` at efb40d220):

- `fs.Info` is `{ Name, Size, Dir, Perm }` (`fs.ergo:35`): no allocated bytes, no times, no link count, no identity, no link kind.
- `Files.ReadDir` returns sorted names only (`fs.ergo:93`); its body calls `os.ReadDir` and copies each name (`host.go:342-352`). A walk then pays one path-based `Stat` per name.
- `Stat` follows links (`fs.ergo:376`); `Remove` removes one file or empty directory (`fs.ergo:419`).
- No `Lstat`, `Walk` or `RemoveAll` on main (grep count 0). They exist, unlanded, on branch `wf10/cap-fs2` (lane UG; from source: `std/CAP-FS2/state.md`; `git show wf10/cap-proc1:internal/sketch/std/fs/trees.ergo`). The ledger records its walk at 3.88x the instructions and 113x the allocated bytes of the hand Go control, with a follow-up unit CAP-FS-FLOOR owed (`plan.md:5146`).
- No volume space, no mount list, no shared-extent or private-size read (grep count 0 for `Statfs`, `statfs`, `FIEMAP` in `internal/sketch/std/fs`; inferred for the rest of std from the package list).
- `Rename` across volumes is the untyped `Failed`; only `Link` has `CrossDevice` (`fs.ergo:414`, `:442`). Trash by rename needs the typed failure.

The tool repository must not carry Go (`import go`) to fill these: NO GO IN OUR TESTS OR LAWS says a gap is added to Ergo. So each gap is a unit in the Ergo repository (section 6).

## 5. Measurement plan ("lower than the floor")

Nothing is measured yet. Order: measure first, then levers (owner.md, point 4).

**Sides, on one tree, each printing the same totals before any count is taken (the agreement check `scripts/checkfloor` uses):**

1. The original's engine: a 20-line Node harness that imports its built `core/scan.js` and calls the exported `startScan(layout, ...)` (`scan.ts:150`) with a `Layout` whose one root is the fixture. This is its real cost: Node plus one `du` process per subfolder. (inferred that the harness works: `Layout` is a plain interface, `layout.ts:9-22`)
2. `du -skx` alone (GNU coreutils 9.4 on the workbox; measured: `du --version`), as the C reference.
3. Hand Go, plain: `filepath.WalkDir` + `d.Info()`, summing blocks.
4. Hand Go, optimized (the control): own `getdents64` loop with one reused buffer per worker, `statx` relative to the directory descriptor with only the needed mask, no string per entry, hard links counted once by (device, inode) only when the link count is over 1; on darwin `getattrlistbulk`. Same guarantees as the Ergo side: typed failures for denied folders, a cancellation check per directory.
5. The floor: the least work the kernel interface allows, written by hand and counted: per directory one open, the `getdents64` calls its size needs and one close; per entry one `statx` on Linux and zero calls on darwin.
6. Ergo: `fs.Walk` + `Lstat` as CAP-FS2 has them, then each unit of section 6.

**Tree:** a seeded generator writes the fixture into the measuring lane's own scratch folder (never a real folder): shapes wide (one directory, 100,000 files), deep (depth 200), package-tree-like (many small directories), with hard links, a link cycle, and reflink clones (`cp --reflink` on btrfs, `clonefile` on APFS). Two sizes (20,000 and 200,000 entries) so each figure is a slope per entry. The fixture is removed when the receipt is written.

**What is counted (no wall-clock claim):**

- Counted work per entry: syscalls by kind (`strace -c -f` on Linux; on the Mac the providers' own exposed counters, since tracing needs rights we do not have: guess), directories opened, read calls, stat calls, name bytes copied.
- User instructions per entry (`perf stat -e instructions:u`, children included, so the original's `du` processes count), allocations and bytes per entry, peak resident set: the `scripts/opcount` receipt with `-control` (from source: `scripts/opcount/main.go:1-30`).
- `instructions:u` leaves out kernel work; the syscall counts stand for it. The receipt says so.
- A wall-clock figure, if anyone wants one, is a separate labelled measurement with the cache state named (cold or warm), not part of the receipt.

**Expected, before measuring (guess):** side 1 costs most by far (process starts and a second walk on drill-down); side 4 and Ergo after FS-SCAN meet at the floor on Linux; darwin's floor is far lower than a `readdir` + `lstat` walk because of the bulk call.

**Levers below the floor.** The same walk lowered to the same code cannot beat hand Go (common.md, TENTH OF GO). Below the floor means doing less work than a person would write, each lever licensed by a law:

| Lever | Why it is less work | Licence |
| --- | --- | --- |
| Catalog-directed survey | Size only candidate roots and stop at "whole" units (a dependency folder needs one total, no entry records, no tree in memory) | Law: the directed survey's candidates equal the full walk's candidates on every generated disk |
| Rules compiled at build | The closed rule set becomes one match on name and extension, not an ordered list of regex tests per item (`classify.ts:92-117`) | Exhaustive `match` over a closed union; agreement property with the list form kept as reference |
| Owned buffers, names as views | No string and no entry object per file; the borrow rule proves no name outlives its buffer, which hand Go can only promise | The ownership check; law `ScanAgreesWithReadDir` |
| Survey cache | A second survey skips a directory whose identity and change time are unchanged; on btrfs a subvolume whose generation is unchanged is skipped whole (guess: needs a probe); on macOS a file-event cursor could do the same (guess) | Model-based law: a cached survey equals a fresh one after any sequence of writes on `memory` |
| No walk at all | Ask the owning tool or the file system: btrfs exclusive bytes per subvolume; a tool's own clean command needs no size | L5 still measures the result by the volume's delta |
| Parallel walk | Lowers elapsed time only, not counted work; kept behind a measurement with the host's load named | Property: parallel totals equal sequential totals; counted work does not rise |

## 6. Proposed units, in tiebreak order

Build order differs from rank: U7 (receipts) runs before U4-U6 and U8, and U1 can start as soon as the repository exists.

| # | Unit | Outcome in plain words | Depends on | Acceptance check (red now: by source reading, not run) | Touches |
| --- | --- | --- | --- | --- | --- |
| U1 | RECLAIM-DOMAIN (tool repo; guarantees) | The domain package, the `memory` disk and `dry` remover exist, and laws L1-L6 pass. No host is read. | Repository created (owner Q1); a pinned Ergo release | `ergo test ./...` in the repo: six laws, plus one seeded model property (generated disk, survey, writes, approve, apply; a failing seed prints the disk and the replay command). Mutants: survey calls a write; `Approve` accepts an id outside the survey; `Protected` skips ancestors; `Apply` skips the identity re-check; receipt reports the survey's sum. Red: no repository. | API-FIRST (the Api construct); nothing in Ergo |
| U2 | FS-ENTRY (Ergo std; guarantees, consistency) | A program can read, for one path without following a link: kind (file, directory, link, other, as a closed union), allocated bytes, modified and accessed times, link count, and an opaque identity it can compare. | CAP-FS2 landed (`Lstat`) | Member law on `Files`: `EntryAgreesWithLstat` (kind and size agree with `Lstat`); host agreement property over the test host and `fstest.Memory`; receipt vs `os.Lstat`. Red: `fs.ergo:35` has four fields. | Own unit, owner UG, after CAP-FS2; overlaps CAP-FILE (identity; CAP-FILE says `Info` gains no field, so this is a new record) |
| U3 | FS-RENAME-CROSSDEVICE (Ergo std; guarantees) | `Rename` across volumes fails the typed `CrossDevice`, as `Link` does. | none | Law on `Writes` in the memory provider with two volumes; one row on the host. Red: `fs.ergo:414` row has no `CrossDevice`. | Own unit, owner UG, after CAP-FS2; every `Writes` provider's `Rename` row |
| U4 | FS-SPACE (Ergo std; composability) | A program can ask a volume's total, used and available bytes and list the mounts, through an operation type with a memory provider. | none | Laws: used + available <= total; a write of `n` blocks on `memory` lowers available by `n`. Receipt vs `syscall.Statfs`. Red: grep count 0. | Own unit, owner UG; `modules/work` (`system.FileSystemOf`, `trees.ergo:118`) as second caller |
| U5 | FS-SCAN (Ergo std; composability, then performance) | A program reads a directory's entries with their FS-ENTRY data in one batched operation into a buffer it owns, with no string per entry; `fs.Walk` is rewritten on it. | U2; U7's first receipt | Law `ScanAgreesWithReadDir`: the set of names equals `ReadDir`'s and each entry equals FS-ENTRY's, on every provider. Receipt: `benchmarks/fstree/walk` at or under the optimized hand Go control in instructions and allocations per file. Red: the ledger's 3.88x / 113x (`plan.md:5146`). | Its own unit and lane, owner UG. Relation to CAP-FS-FLOOR (which stays the fstree floor for the derived `Walk`/`RemoveAll`): FS-SCAN does not depend on it; CAP-FS-FLOOR may depend on FS-SCAN if its floor cannot be reached over `ReadDir` + `Lstat` alone, and the two share the `benchmarks/fstree/walk` receipt. Unsafe inventory (dirent parsing in a listed `runtime/v1` body, with its invariant and test) |
| U6 | FS-OWN (Ergo std; composability) | A program can ask how many bytes removing a tree would free: private bytes plus clone families wholly inside, by FIEMAP on Linux and the private-size attribute on APFS. | U5 | Law on `memory` with clone families: own bytes equal the space delta after removal (L5's std half). Host property on a scratch reflink fixture; one named darwin test through the Mac queue. Red: grep count 0. | Own unit, owner UG; `modules/work` (`clonefile.Usage` is `Unsupported` today, `clonefile.ergo:70`; `SharedUsage` runs `btrfs` through `exec`) |
| U7 | WALK-RECEIPT (measurement; performance) | The six sides of section 5 are measured on one generated tree, and the receipt names the floor and each side's ratio to it. | CAP-FS2 landed for side 6; a Mac slot for the darwin half | The receipt file exists, every side printed equal totals, and each ratio has its counted work. Red: no receipt. | `scripts/opcount`; `benchmarks/fstree` (UG); one heavy slot |
| U8 | TREESIZE example (Ergo repo; simplicity) | A small example, `examples/treesize`, sizes a tree with FS-SCAN and FS-OWN: the worked example of the fast walk in the Ergo repository. Decision asked by q292: yes, because the std units need a caller inside the repository and the tool lives outside. | U5, U6 | `ergo test` of the example: totals equal the memory model's; it runs under `scripts/examples`. Red: no folder. | examples wave; the Ergo skill's worked sources |
| U9 | RECLAIM-HOSTS (tool repo; performance, no ceremony) | The darwin and linux providers, the catalog ported from the skill's survey rules, holders, the owning tools' commands. `reclaim survey` on the Mac and on the workbox lists what the skill's survey lists. | U1, U2, U4, U5, U6 in a pinned release | Every provider passes the member laws on its test host; an agreement run against the skill's `survey.ts --json` on a generated home fixture (same candidates, same tiers; own bytes within the skill's stated 0.1% on an APFS clone fixture). Red: no providers. | dotfiles `reclaim` skill (reference until parity) |
| U10 | RECLAIM-API (tool repo; no ceremony) | `reclaim survey | show | approve | apply`, dry by default, JSON output, an MCP projection; `apply` needs a survey digest and ids. | U1; API-FIRST's construct or its interim rule | A scripted session against `memory`: apply without `--apply` changes nothing; apply with a stale digest fails `Stale`; a `UserData` id without a per-item approval fails `Refused`. Red: no command. | API-FIRST |
| U11 | LEVERS (one unit per lever of section 5) | Each lever lands with its law and a receipt that shows less counted work than U7's floor. | U7, U9 | Per lever: its agreement law plus the receipt. A lever with no gain is recorded as a loss and not merged. | FORK / IR lanes only if a lever needs an IR fact |
| U12 | SKILL-HANDOVER (dotfiles; no ceremony) | The `reclaim` skill calls the tool for survey and removal and keeps only the asking and reporting prose; its TypeScript survey is deleted when U9's agreement run passes. | U9, U10 | The skill's steps run with the tool on the Mac; the agreement run is green. | dotfiles session (its repository, not this run's) |

## 7. Risks: what to attack hardest

1. **L2's frame under races.** A path replaced by a link between survey and apply. The remover must resolve below a directory descriptor and never follow a link (CAP-FS2 fixed exactly this class in its test host: `plan.md:5196`). Attack with a generated interleaving of writes between `Approve` and `Apply`.
2. **Ancestors in L3.** Removing a parent removes a protected child. The original checks only exact paths and prefixes of managed folders (`browse.ts:388-392`); a candidate above `~/.ssh` would pass there.
3. **Own-bytes truth.** FIEMAP's shared flag covers snapshots on btrfs, so a file in a snapshotted subvolume reads as zero (from source: gdu README); APFS reports a compressed file's private size as 0 (same source). The survey must show the method per line and L5 must be tested with snapshots in the model.
4. **Busy detection is best effort on a host** (a process list match). L4 is a law on `memory`; on a host it is a check, and the report must say "checked", not "proved".
5. **Shared host.** Other sessions own scratch the tool can see. Without the keep-file protocol (Q5) the tool can only refuse by age, which is the rule that failed at `plan.md:3639`.
6. **The floor on Linux has one stat per entry.** A unit that claims "under the floor" by skipping stats must show the totals still agree.

## 8. Open questions for the owner

1. **Repository name and visibility.** Recommendation: `cevr/reclaim`, public, binary `reclaim`, MIT, with a NOTICE that credits the MIT project whose rule lists we adapt (its licence asks for the notice if we copy a substantial part). Creating and first-pushing the repository is an external action.
2. **Trash or permanent delete for user data.** Recommendation: the system Trash on the Mac (the skill's rule); on the workbox no trash at all, per the 2026-11-19 rule, so a `UserData` item is removed for good only after its own per-item approval.
3. **Who may approve.** Recommendation: `Regenerable` categories may be approved per category, and by a `--yes-regenerable` flag for scheduled runs; `Costly` and `UserData` always per item, and never by a flag.
4. **Interface.** The original is a pixel TUI. Recommendation: version 1 has the table, JSON and MCP only; a TUI comes later on std's `ui` and `term`, as its own unit.
5. **Keep files on a shared host.** Recommendation: any session lists paths it still needs in `~/.config/reclaim/keep.d/<session>`; the tool treats them as held and names the holder. This replaces the hand-written keep lists of the ledger (`plan.md:1662`).
6. **Scheduled runs.** The hourly Go-cache trim and the weekly transcript cull are scripts today. Recommendation: move them to `reclaim apply --yes-regenerable --only <category>` only after U9's agreement run, and only with L4's busy check in force.

Lane ruling (orchestrator, q1, 2026-11-21): U2-U6 are each their own unit with their own lane and acceptance check, owner UG, ordered after CAP-FS2. None is content of CAP-FS-FLOOR, which stays the fstree floor. U2, U3, U4 and U6 neither depend on CAP-FS-FLOOR nor are depended on by it; U5's relation is in its row. The orchestrator creates the lanes when UG reaches them.
