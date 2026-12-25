implementor RECLAIM r1: ready ~/.cache/baton/wf10/units/RECLAIM/round-1-request.md
Digest: Ergo std gains fs.Owns.ReadOwnership (FIEMAP shared extents, darwin Unmeasured) with reflink clones in fstest.Memory (FS-OWN); cevr/reclaim (local, unpushed) gains the reclaim domain with 8 laws and a linux `survey` / `apply --plan ID --dry-run` binary that surveyed this host read-only to a plan id (175.8 GB candidates, nothing deleted).
Head: 4fb9eceaa29d5161d270706396710b077d8f5740
Checks: ergo test ./internal/sketch/std/fs ./internal/sketch/std/fstest (exit 0); ergo test -j 4 ./... in /workspaces/.work/reclaim-repo at b07e898b364f29c02fa04df466b3cab0c27f2f20 (exit 0); go test ./runtime/v1 -run 'TestBodyTableIsCurrent|TestFSReadOwnershipSeesClones' (exit 0); go test ./internal/sketch/stdlib -run 'TestStdExternCallersHoldAuthority|TestStdGoShareOnlyFalls' (exit 0); gofmt -l (exit 0, empty); ergo fmt --check (exit 0); reclaim survey --json --processes 8 on this host (exit 0)
Left: push of cevr/reclaim refused for me: external action, owner's call via the orchestrator; apply --yes/--force (round 2 by design)

## What changed

Ergo lane `/workspaces/.work/ergo/reclaim`, branch `reclaim` (pushed to the owner checkout refs/heads/reclaim), one commit on base 65d5d7d16:
- 4fb9eceaa feat(std/fs,runtime/v1): fs.Owns.ReadOwnership (FIEMAP shared extents) and reflink clones in fstest.Memory (FS-OWN)
  - std/fs: OwnMethod, Ownership, Exclusive, operation type Owns with law OwnershipAgreesWithEntry, Host.ReadOwnership.
  - std/fstest Memory: Reflink, ReadOwnership, UsedBytes; laws ReflinkFreesExclusive, ReflinkBreaksOnWrite.
  - runtime/v1: fs_own.go, fs_own_linux.go (FIEMAP), fs_own_other.go (Unmeasured), TestFSReadOwnershipSeesClones.
  - Regenerated derived files; share/caller/unsafe ledgers updated; 11 unjudged fs-own-* mutant rows.

Tool repo `/workspaces/.work/reclaim-repo` (clone of cevr/reclaim, local commits, NOT pushed):
- 3fa6960 feat: reclaim domain, laws L1-L3 and L6, linux survey and dry-run apply with plan ids
- b07e898 fix: measure trees with a folder-stack walk, not a ScanBuffer of every entry (survey OOM at 4 GiB on the workbox)
- Domain: Path, Guard (never-touch beats every flag), Candidate/Tier, Policy (owner Q3/Q7 as values), Rule catalog, Survey, PlanID (digest of items + observed state), Approve/ApprovePlan, Remover/Apply; memory home; dry and disk removers; cmd/reclaim. Agent-first (owner Q2): no prompt; `apply` without `--dry-run` exits 2 naming the flag.
- Laws (all pass): PathsAreAbsoluteAndClean, GuardRefusesAncestorsAndInsides, SurveyChangesNothing (L1), SurveyListsOnlyAllowed (L3), PlanIDTracksState, ApproveNamesOnlySurveyed, ApplyRemovesOnlyApproved (L2), DryChangesNothing (L6).

## Acceptance

Red at base (ergo built from 65d5d7d16 at /tmp/opencode/reclaim-scratch/ergo-base):
- `ergo-base test -j 4 ./...` in the tool repo: exit 1, `memory/home.ergo:45:4: error S104: fstest.Memory has no field or method Reflink`.
- `ergo-base test ./internal/sketch/std/fs ./internal/sketch/std/fstest` in the lane: exit 1, `S108: extern go ...runtime/v1.FSOwnership: runtime/v1 has no exported type FSOwnership`.

Green at head (lane ergo at 4fb9eceaa):
- `ergo test -j 4 ./...` in the tool repo: exit 0 (all packages PASS, 8 laws).
- `ergo test ./internal/sketch/std/fs ./internal/sketch/std/fstest`: exit 0.
- `reclaim survey --json --processes 8` on this host under a 6 GiB bound: exit 0, plan p6cff2a4db9c49d0d, 18,637 lines, 175.8 GB own bytes (tmp 134 GB, scratch 25 GB, cache 14 GB), 8 processes, 0 problems, refusals for ~/.cache/baton and trees holding .git/.env/credentials. Nothing deleted. ~29 min under load average ~20; RSS 4-19 MB on most trees, ~1 GB peak in /tmp/node-compile-cache (one folder with 7,026,780 files).

## Departs from
- Departs from: worker protocol (state, request, notes in the unit dir): they live in the run dir and are not committed (permitted departure a).
- Departs from: plain check commands: heavy checks ran inside `systemd-run --user --scope -p MemoryMax=… -p MemorySwapMax=0 -- nice -n 19`, GOMAXPROCS=4 (permitted departure b).

## Owed (not run, BACKEND CRUNCH)
- Mutant rows unjudged: 11 fs-own-* in internal/sketch/stdlib/testdata/mutants.json; 10 in the tool repo testdata/mutants.json.
- No agreement run, no floor/instruction measurement, no darwin run (darwin path returns Unmeasured by construction, untested on a Mac).
- `reclaim apply --plan ID --dry-run` on the host not run: it re-surveys (~29 min) and /tmp changes constantly, so the plan would come back stale; apply is covered by laws on memory.

## Follow-ups
- std fs.Tally: a summing walk with no per-entry rows, so callers need not hand-roll Measure.
- std: batched ReadDirEntries (cursor of N children); a 7M-entry folder now costs ~1 GB.
- Survey speed: ~29 min for this host; a parallel walk is worth measuring.
- Round 2: apply --yes/--force with disk.Remover bound, stale-item skip report, L5 receipt as the volume's delta, process stop (Q7), MCP projection.
- Base reds (not this unit): residue TestUnsafeBodiesListed, TestTestsCompareNoWallClock, TestWireConstructTokens; check TestSealingIsTheVisibilityRule (workflow.Store).
- Host: /tmp/node-compile-cache holds 44.8 GB in 7M files (owner's look).
