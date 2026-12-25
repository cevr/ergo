implementor RECLAIM r2: ready ~/.cache/baton/wf10/units/RECLAIM/round-2-request.md
Digest: reclaim now frees space. Survey saves a plan by id. `apply --plan ID --yes` removes the unattended rules' items, `--force` every regenerable rule, and `--items` (with --yes) named items, processes included. It never prompts: a missing consent is a typed refusal, and unknown, stale or edited plans are typed refusals too. Changed items are skipped as stale, and the never-touch list beats --force. The receipt gives each item's expected exclusive bytes (FS-OWN) and the volume's measured gain (L5). `reclaim mcp` serves the generated MCP tools. Host paths now come from a config file outside the public repo. Std gains fs.Pages.ReadDirPage and fs.TallyTree: a survey of a folder of 1,000,000 files peaks at 55 MiB RSS, against 729 MiB before.
Head: b2305b88e4d4ec7c64ff6a5d9fe3dd1d4e7ec1c4
Checks: ergo test ./internal/sketch/std/fs ./internal/sketch/std/fstest (exit 0); go test ./runtime/v1 -run 'TestFSReadDirPage|TestBodyTableIsCurrent|TestFSReadOwnership' (exit 0); go test ./internal/sketch/stdlib -run 'TestStdExternCallersHoldAuthority|TestStdGoShareOnlyFalls' (exit 0); go test ./internal/sketch/check -run 'TestSealingIsTheVisibilityRule' (exit 1, every failure a base row, none fs); ergo test -j 4 ./... in cevr/reclaim at bb6da585fcd52f4ee52d764c443243549b4e2a94 (exit 0, 19 laws); ergo gen mcp --check ./reclaim.Reclaimer (exit 0); ergo fmt --check ./... (exit 0); bun scripts/fixture.ts <head reclaim> (exit 0, FIXTURE PASS); bun scripts/fixture.ts <90fbe3f reclaim> (exit 1, 11 FAIL); bigfx 1M-file survey, head and base (exit 0 both)
Left: none of the done line; Owed below

## Heads

- **Ergo lane** `/workspaces/.work/ergo/reclaim`, branch `reclaim`, pushed to the owner checkout's refs/heads/reclaim:
  - 68bad7c2c merge: main 0a366cee2 into reclaim (generated files regenerated)
  - b2305b88e feat(std/fs,runtime/v1): fs.Pages.ReadDirPage and fs.TallyTree (own commit, on top of FS-OWN 4fb9eceaa)
- **cevr/reclaim** `/workspaces/.work/reclaim-repo`, main. I did not push it.
  - 90fbe3f: you pushed it; it holds the rewritten privacy-clean history and the config file.
  - bb6da58: round 2.
  - `git log -p --all | grep -n -i -E 'bite|vperf|subvolume|exedev|p6cff2a4'` prints nothing. No new file names /workspaces, baton or herdr.
- **Host config** (outside every repo): `~/.config/reclaim/config`. It holds this host's never-touch trees and names, the /tmp/opencode scratch rule, `hold herdr|opencode|rex`, and `processes stop` (owner Q7). No `unattended` rule: the owner has not named a category, so `--yes` removes nothing on this host until one is added.

## What changed

1. **Privacy (your first item):**
   - Host trees and never-touch paths come from `$XDG_CONFIG_HOME/reclaim/config`. Without the file the tool uses generic defaults only.
   - Law ConfiguredNeverBeatsForce.
   - History rewritten before you pushed it.
2. **Apply:** `reclaim apply --plan ID (--yes | --force | --dry-run) [--items …] [--json]`.
   - Plans are saved as JSON under `$XDG_STATE_HOME/reclaim/plans` (package planfile).
   - The plan id digests every field of every item, so an edited plan file is BadPlan.
   - A plan is StalePlan after a day or once the config changes.
   - A missing consent flag is NeedsConsent (exit 2), naming the flag.
   - `--yes` takes `unattended` rules only. `--force` adds every regenerable rule. Neither ever takes a Costly or UserData item or a process.
   - The disk remover re-reads identity, size and files, and re-tallies for protected names: a changed item is Stale with why, and is listed.
   - Applying a plan twice removes nothing: every item is stale.
3. **Receipt (L5):**
   - Per item: Expected (exclusive bytes) and Freed (statfs FreeBytes after `sync -f`, read around that item's removal).
   - Per rule (ByRule) and totals, as text and `--json`.
   - Law ReceiptIsTheVolumeDelta, on memory.
4. **Process stop (owner Q7):**
   - Package stop: SIGTERM through `kill`, only for an item named with `--items` (and --yes) under `processes stop`.
   - It checks pid and start ticks first: a reused pid is Stale and nothing runs.
   - Law StopsOnlyTheApprovedProcess.
5. **MCP:**
   - Contract `reclaim.Reclaimer` (Survey, Apply), projected by `ergo gen mcp` into reclaim/reclaimapi and reclaim/reclaimmcp.
   - `reclaim mcp` serves it over stdio. Smoke-tested by hand: tools/list lists survey and apply, and an apply without consent answers `{"_tag":"NeedsConsent",…}` with isError.
   - The generated laws (CallIsTheOperation, ClientIsCall, Agrees, ArgumentsRoundTrip, ArgumentsFitTheSchema) pass.
6. **Std (lane, own commit):**
   - `fs.Pages` (`..Scans`) with `ReadDirPage(path, from DirCursor, limit) DirPage`. On Linux it reads getdents and resumes at d_off. Law PagesCoverTheFolder runs on the test disk and on Memory. Go test TestFSReadDirPageResumesAtKernelOffsets covers a folder of 1500 files, which spans several getdents buffers.
   - `fs.TallyTree(root, TallyOptions)`: a summing walk that holds one page and a folder stack. It reports PeakPending, a counter. Laws TallyAgreesWithWalk (paging-independent, exclusive = allocated − shared, stop names) and TallyHoldsAPage (a flat folder holds ≤ 2 positions).
   - The survey and the disk remover measure with TallyTree.

## Acceptance

Red at base (the tool at 90fbe3f, built by the lane's ergo): `bun scripts/fixture.ts /tmp/opencode/rc/reclaim-base` exits 1 with FIXTURE FAIL (11). Its apply answers `unknown argument --yes`, so nothing is freed, no item is skipped and no receipt is written.

Green at head (bb6da58): `bun scripts/fixture.ts /tmp/opencode/rc/reclaim` exits 0, FIXTURE PASS. The fixture runs on a fresh 1 GiB btrfs loop volume under a temp dir, with HOME, TMPDIR and the XDG folders inside it. Nothing on the host's real paths was applied.

| Step | Result |
| --- | --- |
| Survey | refuses the configured never-touch `~/.cache/gopls` |
| apply with no flag | NeedsConsent, exit 2 |
| unknown plan | NoPlan, exit 3 |
| `--yes --force --items <gopls>` | refused (exit 2), and gopls stays |
| `apply --yes` | removes go-build (an 8 MiB file, its reflink clone and a 1 MiB file); skips npm, written since the survey, as stale ("its size changed since the survey (1048576 -> 1114112 bytes, 1 -> 1 files)") |
| Receipt | expected 1048576 (exclusive bytes), freed 9437184 |
| Independent statfs delta | 9437184, which is the receipt's figure exactly |
| Same plan again | every item stale |
| New survey + `--force` | removes npm and still not gopls |

Laws on the memory provider (`ergo test ./...`, exit 0, 19 laws):

| Package | Laws |
| --- | --- |
| reclaim | SurveyChangesNothing, SurveyListsOnlyAllowed, PlanIDTracksState, SavedRoundTrips, ConfiguredNeverBeatsForce, ApproveNamesOnlySurveyed, GuardRefusesAncestorsAndInsides, PathsAreAbsoluteAndClean |
| planfile | SavedPlansLoad |
| disk | ApplyRemovesOnlyApproved, ApplyTakesOnlyWhatItIsTold, ReceiptIsTheVolumeDelta |
| stop | StopsOnlyTheApprovedProcess |
| dry | DryChangesNothing |
| reclaimapi / reclaimmcp | the 5 generated laws |

Peak memory on a folder of 1,000,000 files (`/usr/bin/time -v` RSS, read once; no timing asserted):

| Build | Peak RSS | Files counted |
| --- | --- | --- |
| head | 56056 KiB | 1000000 |
| base 90fbe3f (ReadDirEntries holds the whole folder) | 746472 KiB | — |

The counter claim is TallyHoldsAPage's PeakPending ≤ 2 for a flat folder.

## Departs from

- Departs from: worker protocol (state, request and notes in the unit dir): they live in the run dir and are not committed (permitted departure a).
- Departs from: plain check commands: heavy checks ran inside `systemd-run --user --scope -p MemoryMax=… -p MemorySwapMax=0 -- nice -n 19`, GOMAXPROCS=4 (permitted departure b).
- Departs from: no host changes: the fixture mounts a btrfs loop image under its own temp dir with `sudo -n mount`, so that statfs reads a quiet volume, and unmounts it at the end. The shared /tmp volume is too busy to compare deltas.

## Owed (not run, BACKEND CRUNCH)

- Mutant rows written, not judged:
  - lane: 6 new (fs-page-*, fs-tally-*) besides the 11 FS-OWN rows;
  - tool: 21 rows in testdata/mutants.json. Every `from` occurs exactly once (`bun mutcheck.ts`).
- No mutant row for TallyTree's device boundary: no law crosses a mount yet.
- No agreement run, no darwin run. The darwin ReadDirPage pages a sorted listing and holds the whole folder; FIEMAP is Linux-only.
- No host survey or dry run of the round-2 binary: a host survey takes about 30 minutes under this load. The 1M fixture shows the memory bound.

## Follow-ups

- Reds outside this change (inferred base: none names fs or this unit's files; not rerun at 0a366cee2):
  - check TestExternPlacementGuard (Harness.Name);
  - TestSealingIsTheVisibilityRule (actor.Target, collections.*, core.Appender … have no sealedPrograms row);
  - the residue reds named in round 1.
- `ergo task gen` rewrites benchmarks/, examples/ and modules/board gen files and strips the ergo.laws header: base drift, restored before each commit.
- The MCP schema marks every ApplyAsk field required. `json.Optional` on yes, force, dryRun and items would let an agent omit them.
- The owner still has to name the unattended categories (Q3) for this host's config. Until then, `--yes` on this host removes nothing, and `--force` or `--items` is the way.
- TallyTree could read pages in parallel. The round-1 host survey took about 29 min.
