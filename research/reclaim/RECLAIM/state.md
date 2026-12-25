# RECLAIM state (round 1)

- Ergo lane: /workspaces/.work/ergo/reclaim, branch reclaim, base main 65d5d7d16
  - 4fb9eceaa feat(std/fs,runtime/v1): fs.Owns.ReadOwnership (FIEMAP) + fstest.Memory reflink clones (FS-OWN). Pushed to the owner checkout refs/heads/reclaim.
- Tool repo: /workspaces/.work/reclaim-repo (clone of cevr/reclaim; local commits only, NEVER pushed: the push is the owner's call)
- Scratch: /tmp/opencode/reclaim-scratch removed at hand-back (survey JSON summarized above; rebuild with `go build ./cmd/ergo` in the lane, then `ergo build ./cmd/reclaim` in the tool repo).
- Round 1 request written; request.ts exited 0.

## Findings
- std at 65d5d7d16 already had the fast walk (FS-SCAN), FS-ENTRY, FS-MOUNTS, host.Processes. Missing: FS-OWN (built here).
- A module outside this repository checks, tests and builds with an ergo built from the lane (`ergo test ./...` in the tool repo, `ergo build ./cmd/reclaim`). So (b) lives in cevr/reclaim. It needs the lane's std (fs.Owns): the tool builds only against an ergo that has FS-OWN landed.
- First host survey (ScanBuffer per tree) was OOM-killed at its 4 GiB bound after 12 min (0 bytes written; 191 s system time): ScanBuffer holds every entry. Root fix in the tool: reclaim.Measure, a walk that keeps only the folder stack. Follow-up for std: a ScanBuffer mode or fs.Tally that sums without per-entry rows.

- Tool repo b07e898: reclaim.Measure (folder-stack walk). Host survey with it (6G bound) COMPLETED in ~29 min, RSS ~4-19 MB across ~/.npm and ~/.bun, ~1 GB at its peak in /tmp/node-compile-cache, a single folder holding 7,026,780 files (ReadDirEntries returns a whole folder at once). Memory is now bounded by the widest folder, not by the tree.
- Host survey result (read-only, nothing deleted): plan p6cff2a4db9c49d0d, 18,637 lines, 175.8 GB own bytes across trees; tmp 134 GB (8513), scratch 25 GB (10051), cache 14 GB (59), playwright 1 GB; 8 processes (top: opencode-prime serve 1.48 GB RSS); 0 problems; refused includes ~/.cache/baton (never-touch), trees holding .git/.env/.envrc/credentials/.lock. Top: /tmp/node-compile-cache 44.8 GB exclusive.

## Decisions
- q1 (orchestrator): FS-OWN built here, as its own commit before the survey commits.
- q2 (orchestrator) + owner answers 2026-11-28T23:30Z: Q3 unattended per regenerable category; Q7 stop a process after per-item approval; Q2 AGENT-FIRST: no prompt ever, survey returns a plan id (digest of items + observed state), apply takes the plan id (+ --yes/--force next round), changed items skipped/Stale, never-touch beats every flag. Policy is a domain value (reclaim.Policy) so each answer is configuration.
- Round 1 binary: `survey` and `apply --plan ID --dry-run`; apply without --dry-run is refused (exit 2 naming the flag). disk.Remover (the removing remover) exists with its law but no binary binds it.

## Done
- FS-OWN (std + runtime + memory provider + laws + 11 unjudged mutant rows).
- reclaim domain: Path, Guard (never-touch), Candidate/Tier/How, Policy, Rule catalog, Survey (storage + processes), PlanID, Approve/ApprovePlan, Remover/Apply; memory home; dry and disk removers; cmd/reclaim.
- Laws (all pass): PathsAreAbsoluteAndClean, GuardRefusesAncestorsAndInsides, SurveyChangesNothing (L1), SurveyListsOnlyAllowed (L3), PlanIDTracksState, ApproveNamesOnlySurveyed (L2 approval), ApplyRemovesOnlyApproved (L2 apply), DryChangesNothing (L6).

## Round 2 (done; request round-2-request.md)
- Lane: 68bad7c2c merge main 0a366cee2; b2305b88e std fs.Pages.ReadDirPage + fs.TallyTree (pushed to owner checkout refs/heads/reclaim).
- Tool: 90fbe3f (rewritten history, config file; pushed by the orchestrator), bb6da58 apply/receipt/stop/MCP (local; orchestrator pushes at hand-back).
- Host config written: ~/.config/reclaim/config (never-touch trees, names, scratch, holds, processes stop; no unattended rule yet).
- Acceptance: scripts/fixture.ts on a btrfs loop volume: head PASS, base 90fbe3f FAIL(11). 1M-file folder: 56 MiB peak RSS (base 729 MiB).
- Scratch /tmp/opencode/rc (lane ergo, binaries, probe) removed at hand-back.

## Next (round 2, as planned)
- apply --yes/--force with disk.Remover bound; ByCommand runner; process stop (Q7) behind its law; receipt as the volume's delta (L5); MCP projection.

## Round 3 (done)
- Built ergo from main 486899a1e (has the lane's std) and reclaim from bb6da58 into /tmp/opencode/reclaim/reclaim.
- Ran the survey: plan p88b6daa14bf924d4 (19,573 items, 0 problems, 24 min, peak RSS 84 MiB). Ran `apply --yes --dry-run`, exit 0: it would remove npm, gopls and shaders, 286,179,328 bytes in all.
- Report: unattended-dry-run.md. It has 3 findings: a symlinked go-build root is skipped silently, the name "credentials" refuses the bun cache, and a dry run's receipt totals read 0.

## Round 4 (done; request round-4-request.md)
- Tool: 4384a75 (links, cache lines, secret files, trims, measured receipt), ddf08a5 (law fixes from the mutant judge, fixture). Local; the orchestrator pushes.
- Lane: 2b0dbf9d2 std TallyOptions.StopFiles, b920503b0 runner lines and mutant rows. Fast-forwarded to main 486899a1e and pushed to the owner checkout's refs/heads/reclaim.
- Tool needs an ergo from the lane head (/tmp/opencode/reclaim/ergo4). Binary at /tmp/opencode/reclaim/reclaim4.
- Decisions:
  - Whole regenerable caches are emptied (Contents), keeping the folder: a link's target must stay for Go's MkdirAll.
  - Trims are items with the age in the id, taken by id only (decided by principle-never-block-on-the-human: no flag, an agent picks by id).
  - Secret names are file-only inside Regenerable trees.

## Follow-ups
- std: a batched ReadDirEntries (a cursor of N children) so a 7M-entry folder costs O(N), not ~1 GB; and the survey of this host takes ~29 min under load: a parallel walk is worth measuring.
- /tmp/node-compile-cache holds 44.8 GB in 7M files on this host (worth the owner's look; nothing was deleted).
- std: ScanBuffer keeps an entry per file; a summing walk (no rows) belongs in std (fs.Tally) so callers don't hand-roll Measure.
- residue TestUnsafeBodiesListed, TestTestsCompareNoWallClock, TestWireConstructTokens and check TestSealingIsTheVisibilityRule (workflow.Store) are red at base 65d5d7d16 (not this unit).
