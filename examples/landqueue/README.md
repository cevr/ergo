# landqueue

The batch merge queue as an Ergo program under its laws: intake into a
rolling trial, two-wide verification batches, a one-wide landing, a hold,
a stop and restart, and two post-landing watchers (the after-landing table
and the agreement run). It replaces the sh queue under /tmp/opencode
(design: tmp/orchestrate/wf10/research/LANDQUEUE-1213/design.md).

- `testdata/tla/LandQueue.tla` models the queue's concurrent steps;
  `LandQueue.cfg` checks it as designed
  (`bunx everystate@0.4.6 -json -config testdata/tla/LandQueue.cfg testdata/tla/LandQueue.tla`,
  status ok). Each `LandQueueBug*.cfg` brings back one error of the sh
  queue, and the checker finds it (exit 12): an unknown ancestry read as
  "no" (Membership), HOLD and EMPTY heads batched (HoldDone), trial heads
  landed unverified (UnverifiedLand), watchers waiting on a landing
  (AfterBlocked).
- Package `queue` holds the machines (a head, the queue, a watcher slot),
  the decisions that move them, the contracts it needs from the host
  (`Git` with three-valued `Membership`, `Lanes`, `BoundedRunner`,
  `Store`, `Lock`), and nine laws beside their declarations, each tied to
  a past error of the sh queue:

  1. UnknownMembershipNeverAdvancesOrClears
  2. HeldOrRefusedHeadNeverEntersBatchOrDone
  3. NoHeadLandsUnverifiedAndRedBatchNeverLands
  4. StoreLockSerializesAllStateAndVerdictWrites
  5. CleanLockedWorkspaceAtExpectedBaseBeforeWork
  6. BaseRedSubtractionRequiresNamedFailuresAllAtBase
  7. PostLandingTableAndAgreeNeverWaitOnLandingOrEachOther
  8. HoldBlocksOnlyNextLandingAndRestartConservesHeads
  9. PreClaimRefusalPreservesGroupNumberAndHold

  Its contracts also name the landing's two host effects: `Remote` (a
  remote's main and a compare-and-swap push, law
  PushMovesMainOnlyFromWhereItWas) and `MergeCheck` (the check of a
  candidate, law CheckPassesExactlyWhenNoLineFailed). `git.Remote` pushes
  with `--force-with-lease` from the old main, `runner.LineCheck` runs
  each check line under the bounded runner, and `memory` holds both in
  memory.
- Package `land` is the landing as one step of the machines: `Land`
  takes land.lock, runs the pre-claim guards (the hold, the lock, the
  remote's main against the hub's, a Verified head, a clean lq-land-N at
  main), claims, merges the Verified heads into a candidate, checks it,
  pushes it and moves the hub's main, and writes `queue.Decide`'s facts
  under the store's lock. Four laws over the memory providers hold it:
  LandingMovesMainOnlyToACheckedCandidateOfClaimedVerifiedHeads,
  PreClaimGuardOrHoldMovesNothing,
  FailureAfterClaimHoldsAndKeepsItsHeadsVerified and
  LandingWorksOnlyUnderLandLockInACleanLaneAtMain.
- `cmd/landqueue` is the binary: `landqueue status`.
