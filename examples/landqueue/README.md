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
  (AfterBlocked). Two more break the order of stacked groups: a head
  lands before the heads its batch was built on (SuccessorFirst), and a
  head stays in its batch when one of those is dropped (KeepsSuccessor).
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
- Package `daemon` is one pass: `Pass` runs intake under trial.lock
  (each outcome recorded as `queue.Decide` says; a head left for later
  writes nothing), one batch of the InTrial heads on the hub's main
  (BATCH qN STARTED, `batch.Verify`, its UNIT lines appended to
  results.txt, GREEN and RED as `EndBatch`, HELD as `PlaceHold`), then
  `land.Land` of the Verified heads. Every fact goes through
  `queue.Decide` and `queue.ApplyAll` and is written under the store's
  lock. Law OnePassLosesNoHeadAndRecordsWhatItDecided holds it over the
  memory providers.
- `cmd/landqueue` is the binary and the only place that chooses the
  providers: the store's journal and flock locks, git and the lanework
  script on the host, `git.Remote`, `runner.LineCheck` over the
  `-check` lines, and `runner.SlotRunner` (systemd-run in a load slot)
  or, under `-unscoped`, `runner.Plain` for a caller already under a
  kernel bound. `LANDQUEUE_NOW` (a Unix second) fixes the clock.

  ```
  landqueue status [-store DIR]
  landqueue pass -hub DIR -remote R -store DIR -lanes DIR -lanework SCRIPT \
    -units DIR -heads FILE [-trial DIR] [-build LINE] [-check LINE]... [-unscoped]
  landqueue intake -hub DIR -store DIR (-trial DIR | -lanes DIR) \
    [-check LINE]... [--check-trial] [--baseline-reds FILE] [--list FILE] \
    [-unscoped] [ID=HASH ...]
  ```

  `status` prints the store's heads per state, land.hold and the next
  group. `pass` runs one pass and prints its lines. The heads file holds
  `BRANCH COMMIT [PATH...]` per line; a head's unit is its branch, with
  `DIR/BRANCH/done.cmd` and `accept.lines` under `-units`. Batch and
  landing name a workspace's folder by its name, so `-lanes` is the
  working folder the lanework script makes workspaces in. The case
  `cases/one-pass` runs a pass on a scratch hub its `setup.sh` makes.
  `intake` runs only intake over the heads it is given (as `ID=HASH`
  arguments or a `--list` file of `ID HASH` lines), with the trial merge
  check and a file of baseline red lines as flags, records what a pass
  would record for them, and prints one line per head (`IN ID HASH` or
  `REFUSED ID HASH: CAUSE`), exiting 0 only when every head is in; law
  IntakeCommandTakesHeadsAndRunsNoBatchOrLanding holds it over the memory
  providers. The thresholds, the loop, two batches at once and the stop
  file come later.
