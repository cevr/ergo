------------------------------- MODULE LandQueue -------------------------------
(*
 * The batch merge queue of examples/landqueue (design:
 * tmp/orchestrate/wf10/research/LANDQUEUE-1213/design.md), as the units
 * behind the spec unit build it. Every action is one atomic step of the
 * daemon under the store's lock (the store's writes are serialised by
 * construction: SingleWriterLock checks the workspace locks that a step
 * holds across several steps: lq-trial's and land-N's).
 *
 * Actors: Intake (classify a pushed head, ask git whether it is already in
 * the trial: Yes, No or Unknown), TrialMerge (merge it in lq-trial under
 * trial.lock on a clean tree), up to two Batches (claim trial heads, run,
 * green or red with base reds subtracted, or abort), one Landing (claim the
 * Verified non-held heads under land.lock on a clean land-N, refuse before
 * the claim, fail after it and hold, or commit main), the operator's Hold
 * and ClearHold, StopAll and Restart (the store is persisted; what runs is
 * lost), and two independent watchers (the after-landing table over
 * (tabled..main] and the agreement run on the newest main).
 *
 * A batch may start while others run or wait to land: its heads are then
 * built on the heads in flight (builtOn). They land after those, and when one
 * of those is dropped (held, red, or its run lost at a restart) they go back
 * to the trial and lose their verdict: it was of a tree that no longer
 * stands. models/mergequeue proves the same order and cancel rule with the
 * trees, the base reds and the bisection; here a red head is simply refused.
 *
 * Each Bug constant brings back one error of the sh queue; each
 * LandQueueBug*.cfg sets one and the checker must find the violation:
 *   BugMembership       git's exit 128 read as "no": a hold's audit certifies
 *                       a held head absent from the trial (state.md:5546).
 *   BugHoldDone         intake records HOLD and EMPTY heads as done, and the
 *                       feeder batches them (state.md:5526).
 *   BugUnverifiedLand   the landing takes the trial's heads, not only the
 *                       Verified ones (main 510..516).
 *   BugAfterBlocked     the watchers wait while a landing runs (mq.sh:36,
 *                       mains 511..513 got no table).
 *   BugSuccessorFirst   a landing takes a Verified head whose batch was built
 *                       on a head that has not landed.
 *   BugKeepsSuccessor   a head stays batched or Verified when a head it is
 *                       built on is dropped.
 *
 * Check: bunx everystate@0.4.6 -json -config LandQueue.cfg LandQueue.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  Heads,              \* the heads pushed in a behaviour
  Batches,            \* the batch slots (two)
  MaxMain,            \* landings in a behaviour: Mains = 0..MaxMain
  BugMembership, BugHoldDone, BugUnverifiedLand, BugAfterBlocked,
  BugSuccessorFirst, BugKeepsSuccessor

VARIABLES
  hs,          \* [Heads -> head state]
  onHold,      \* [Heads -> BOOLEAN]: the root's hold list
  inTrial,     \* the heads whose commits the lq-trial tree holds
  pending,     \* the heads intake recorded as done, for a batch to take
  claim,       \* [Batches -> SUBSET Heads]: a running batch's heads ({}: free)
  verdict,     \* [Heads -> "none" | "green" | "red"]: the last batch verdict
  everGreen,   \* the heads a batch found green (history)
  builtOn,     \* [Heads -> SUBSET Heads]: the heads in flight, not landed, when its batch started
  landSet,     \* the heads the running landing claimed ({}: no landing)
  landing,     \* a landing runs
  failedClaims,\* landings that ended after their claim without landing (groups spent)
  qhold,       \* land.hold
  nextGroup,   \* the next landing's group number
  main,        \* main's landing count: 0..MaxMain
  tabled,      \* lastTabledMain: the table covered (0..tabled]
  tableRun,    \* the main a table runs up to (0: none)
  agreed,      \* the newest main whose agreement run finished
  agreeRun,    \* the main an agreement run runs on (0: none)
  trialLock,   \* who holds trial.lock: "none" | "intake" | "rebuild"
  landLock,    \* who holds land.lock: "none" | "landing"
  trialClean,  \* lq-trial's tree is clean
  landClean,   \* land-N's tree is clean
  startedDirty,\* some trial merge or landing started on a dirty tree (history)
  stopped      \* the daemon is stopped

vars == <<hs, onHold, inTrial, pending, claim, verdict, everGreen, builtOn, landSet, landing, failedClaims, qhold,
          nextGroup, main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
          startedDirty, stopped>>

States == {"pushed", "held", "intrial", "inbatch", "verified", "landed", "refused"}
Answers == {"yes", "no", "unknown"}
\* git merge-base --is-ancestor: the truth, or no answer at all (exit 128).
Asked(truth) == {truth, "unknown"}
Claimed == UNION {claim[b] : b \in Batches}
ActiveBatches == {b \in Batches : claim[b] # {}}

TypeOK ==
  /\ hs \in [Heads -> States] /\ onHold \in [Heads -> BOOLEAN]
  /\ inTrial \subseteq Heads /\ pending \subseteq Heads /\ claim \in [Batches -> SUBSET Heads]
  /\ verdict \in [Heads -> {"none", "green", "red"}] /\ everGreen \subseteq Heads
  /\ builtOn \in [Heads -> SUBSET Heads]
  /\ landSet \subseteq Heads /\ landing \in BOOLEAN /\ failedClaims \in Nat /\ qhold \in BOOLEAN
  /\ nextGroup \in Nat /\ main \in 0..MaxMain /\ tabled \in 0..MaxMain /\ tableRun \in 0..MaxMain
  /\ agreed \in 0..MaxMain /\ agreeRun \in 0..MaxMain
  /\ trialLock \in {"none", "intake", "rebuild"} /\ landLock \in {"none", "landing"}
  /\ trialClean \in BOOLEAN /\ landClean \in BOOLEAN /\ startedDirty \in BOOLEAN /\ stopped \in BOOLEAN

Init ==
  /\ hs = [h \in Heads |-> "pushed"] /\ onHold = [h \in Heads |-> FALSE]
  /\ inTrial = {} /\ pending = {} /\ claim = [b \in Batches |-> {}]
  /\ verdict = [h \in Heads |-> "none"] /\ everGreen = {}
  /\ builtOn = [h \in Heads |-> {}]
  /\ landSet = {} /\ landing = FALSE /\ failedClaims = 0 /\ qhold = FALSE
  /\ nextGroup = 1 /\ main = 0 /\ tabled = 0 /\ tableRun = 0 /\ agreed = 0 /\ agreeRun = 0
  /\ trialLock = "none" /\ landLock = "none" /\ trialClean = TRUE /\ landClean = TRUE
  /\ startedDirty = FALSE /\ stopped = FALSE

Running == ~stopped

\* The heads whose tree other heads may be built on.
InFlight == {h \in Heads : hs[h] \in {"inbatch", "verified"}}
\* The heads that go back to the trial when the heads gone leave it.
Fallen(gone) == IF BugKeepsSuccessor THEN {} ELSE {h \in InFlight \ gone : builtOn[h] \cap gone # {}}

\* ---------------------------------------------------------------- Intake --
\* Intake classifies a pushed head: on the hold list (HOLD), an empty diff
\* (EMPTY), or IN, which asks git whether the head is already in the trial.
\* HOLD and EMPTY never reach pending (BugHoldDone: they do, as done).
IntakeHold(h) ==
  /\ Running /\ hs[h] = "pushed" /\ onHold[h]
  /\ hs' = [hs EXCEPT ![h] = "held"]
  /\ pending' = IF BugHoldDone THEN pending \cup {h} ELSE pending
  /\ UNCHANGED <<builtOn, onHold, inTrial, claim, verdict, everGreen, landSet, landing, failedClaims, qhold, nextGroup,
                 main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

IntakeEmpty(h) ==
  /\ Running /\ hs[h] = "pushed" /\ ~onHold[h]
  /\ hs' = [hs EXCEPT ![h] = "refused"]
  /\ pending' = IF BugHoldDone THEN pending \cup {h} ELSE pending
  /\ UNCHANGED <<builtOn, onHold, inTrial, claim, verdict, everGreen, landSet, landing, failedClaims, qhold, nextGroup,
                 main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

\* An IN head takes trial.lock to merge (TrialMerge ends the step pair).
\* The lock busy or git's answer unknown: the head stays pushed, for a retry.
TrialBegin(h) ==
  /\ Running /\ hs[h] = "pushed" /\ ~onHold[h] /\ trialLock = "none"
  /\ \E a \in Asked(IF h \in inTrial THEN "yes" ELSE "no") :
       /\ a # "unknown" \/ BugMembership
       /\ trialLock' = "intake"
       /\ startedDirty' = (startedDirty \/ ~trialClean)
       /\ trialClean' = FALSE
       /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims,
                      qhold, nextGroup, main, tabled, tableRun, agreed, agreeRun, landLock, landClean, stopped>>

\* The merge commits in lq-trial (clean or derived-only), the tree is clean
\* again, the lock is free, and the head is recorded InTrial and pending.
TrialMerge(h) ==
  /\ Running /\ trialLock = "intake" /\ hs[h] = "pushed" /\ ~onHold[h]
  /\ hs' = [hs EXCEPT ![h] = "intrial"]
  /\ inTrial' = inTrial \cup {h} /\ pending' = pending \cup {h}
  /\ trialLock' = "none" /\ trialClean' = TRUE
  /\ UNCHANGED <<builtOn, onHold, claim, verdict, everGreen, landSet, landing, failedClaims, qhold, nextGroup, main,
                 tabled, tableRun, agreed, agreeRun, landLock, landClean, startedDirty, stopped>>

\* ------------------------------------------------------------------ Hold --
\* The root holds a head. The audit asks git whether its commit is in the
\* trial; Yes or Unknown rebuilds lq-trial without it (under trial.lock, so
\* only when the lock is free); only a known No certifies it absent.
\* BugMembership: Unknown is read as No, and nothing is rebuilt. The heads
\* built on it fall back to the trial.
Hold(h) ==
  /\ Running /\ ~onHold[h] /\ hs[h] \in {"pushed", "intrial", "inbatch", "verified"} /\ trialLock = "none"
  /\ h \notin landSet
  /\ \E a \in Asked(IF h \in inTrial THEN "yes" ELSE "no") :
       /\ onHold' = [onHold EXCEPT ![h] = TRUE]
       /\ hs' = [g \in Heads |-> IF g = h THEN (IF hs[h] = "pushed" THEN "pushed" ELSE "held")
                                 ELSE IF g \in Fallen({h}) THEN "intrial" ELSE hs[g]]
       /\ pending' = (pending \ {h}) \cup Fallen({h})
       /\ claim' = [b \in Batches |-> claim[b] \ ({h} \cup Fallen({h}))]
       /\ verdict' = [g \in Heads |-> IF g \in Fallen({h}) THEN "none" ELSE verdict[g]]
       /\ everGreen' = everGreen \ Fallen({h})
       /\ builtOn' = [g \in Heads |-> IF g \in {h} \cup Fallen({h}) THEN {} ELSE builtOn[g]]
       /\ inTrial' = IF a = "yes" \/ (a = "unknown" /\ ~BugMembership) THEN inTrial \ {h} ELSE inTrial
       /\ UNCHANGED <<landSet, landing, failedClaims, qhold, nextGroup, main, tabled, tableRun,
                      agreed, agreeRun, trialLock, landLock, trialClean, landClean, startedDirty, stopped>>

ReleaseHold(h) ==
  /\ Running /\ onHold[h]
  /\ onHold' = [onHold EXCEPT ![h] = FALSE]
  /\ hs' = [hs EXCEPT ![h] = IF @ = "held" THEN "pushed" ELSE @]
  /\ UNCHANGED <<builtOn, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold, nextGroup,
                 main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

\* --------------------------------------------------------------- Batches --
\* A free slot takes the pending heads (every pending head is InTrial;
\* BugHoldDone: it takes whatever pending holds, held and refused heads too).
\* Its heads are built on the heads in flight.
BatchStart(b) ==
  LET take == IF BugHoldDone THEN pending ELSE {h \in pending : hs[h] = "intrial"}
  IN /\ Running /\ claim[b] = {} /\ take # {}
     /\ claim' = [claim EXCEPT ![b] = take]
     /\ hs' = [h \in Heads |-> IF h \in take /\ hs[h] = "intrial" THEN "inbatch" ELSE hs[h]]
     /\ pending' = pending \ take
     /\ builtOn' = [h \in Heads |-> IF h \in take THEN InFlight \ take ELSE builtOn[h]]
     /\ UNCHANGED <<onHold, inTrial, verdict, everGreen, landSet, landing, failedClaims, qhold, nextGroup, main,
                    tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                    startedDirty, stopped>>

\* A batch ends. Each head's steps end pass, known at the base (every named
\* failure also fails at the base), new at the head, or unnamed red; a head
\* is green exactly when every step is pass or known at the base. The heads
\* built on a red one fall back to the trial.
StepEnds == {"pass", "known", "new", "unnamed"}
Green(e) == e \in {"pass", "known"}
BatchFinish(b) ==
  /\ Running /\ claim[b] # {}
  /\ \E ends \in [claim[b] -> StepEnds] :
       LET green == {h \in claim[b] : Green(ends[h]) /\ hs[h] = "inbatch"}
           red == {h \in claim[b] : ~Green(ends[h]) /\ hs[h] = "inbatch"}
           fallen == Fallen(red)
       IN /\ hs' = [h \in Heads |-> IF h \in red THEN "refused" ELSE IF h \in fallen THEN "intrial"
                                    ELSE IF h \in green THEN "verified" ELSE hs[h]]
          /\ verdict' = [h \in Heads |-> IF h \in red THEN "red" ELSE IF h \in fallen THEN "none"
                                         ELSE IF h \in green THEN "green" ELSE verdict[h]]
          /\ everGreen' = (everGreen \cup green) \ fallen
          /\ inTrial' = inTrial \ red
          /\ pending' = pending \cup fallen
          /\ claim' = [c \in Batches |-> IF c = b THEN {} ELSE claim[c] \ fallen]
          /\ builtOn' = [h \in Heads |-> IF h \in red \cup fallen THEN {} ELSE builtOn[h]]
          /\ UNCHANGED <<onHold, landSet, landing, failedClaims, qhold, nextGroup, main, tabled,
                         tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                         startedDirty, stopped>>

\* --------------------------------------------------------------- Landing --
\* The lander is free and the queue not held: under land.lock, on a clean
\* land-N, it claims the Verified non-held heads (BugUnverifiedLand: the
\* trial's heads too) whose predecessors have all landed (BugSuccessorFirst:
\* whatever they stand on) and spends a group number.
PredecessorsLanded(h) == BugSuccessorFirst \/ \A g \in builtOn[h] : hs[g] = "landed"
Landable == IF BugUnverifiedLand THEN {h \in Heads : hs[h] \in {"intrial", "verified"} /\ ~onHold[h] /\ PredecessorsLanded(h)}
            ELSE {h \in Heads : hs[h] = "verified" /\ ~onHold[h] /\ PredecessorsLanded(h)}
LandStart ==
  /\ Running /\ ~landing /\ ~qhold /\ landLock = "none" /\ landClean /\ main < MaxMain
  /\ Landable # {}
  /\ nextGroup <= MaxMain /\ landSet' = Landable /\ landing' = TRUE /\ landLock' = "landing"
  /\ landClean' = FALSE /\ nextGroup' = nextGroup + 1
  /\ startedDirty' = (startedDirty \/ ~landClean)
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, failedClaims, qhold, main, tabled, tableRun,
                 agreed, agreeRun, trialLock, trialClean, stopped>>

\* A pre-claim guard refuses the landing (lock busy, land-N dirty,
\* origin/main != hub/main, nothing verified): no group spent, no hold.
LandPreRefuse ==
  /\ Running /\ ~landing /\ ~qhold
  /\ (landLock # "none" \/ ~landClean \/ Landable = {})
  /\ UNCHANGED vars

\* The landing fails after its claim: land.hold, the heads stay Verified.
LandRefuseHold ==
  /\ Running /\ landing
  /\ qhold' = TRUE /\ landing' = FALSE /\ failedClaims' = failedClaims + 1 /\ landSet' = {} /\ landLock' = "none"
  /\ landClean' = TRUE
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, nextGroup, main, tabled, tableRun,
                 agreed, agreeRun, trialLock, trialClean, startedDirty, stopped>>

LandCommit ==
  /\ Running /\ landing
  /\ hs' = [h \in Heads |-> IF h \in landSet THEN "landed" ELSE hs[h]]
  /\ main' = main + 1
  /\ pending' = pending \ landSet
  /\ claim' = [b \in Batches |-> claim[b] \ landSet]
  /\ landing' = FALSE /\ landSet' = {} /\ landLock' = "none" /\ landClean' = TRUE
  /\ UNCHANGED <<builtOn, onHold, inTrial, verdict, everGreen, qhold, nextGroup, failedClaims, tabled, tableRun, agreed, agreeRun,
                 trialLock, trialClean, startedDirty, stopped>>

SetHold ==
  /\ Running /\ ~qhold /\ ~landing /\ qhold' = TRUE
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims,
                 nextGroup, main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

ClearHold ==
  /\ Running /\ qhold /\ qhold' = FALSE
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims,
                 nextGroup, main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

\* -------------------------------------------------------------- Watchers --
\* Each watcher is one slot; neither waits on a landing, the hold or the
\* other (BugAfterBlocked: both wait while a landing runs). A run commits
\* its cursor only when it finishes; a stop aborts it and commits nothing.
WatcherMayRun == Running /\ (~BugAfterBlocked \/ ~landing)
TableStart ==
  /\ WatcherMayRun /\ tableRun = 0 /\ tabled < main /\ tableRun' = main
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold,
                 nextGroup, main, tabled, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>
TableFinish ==
  /\ Running /\ tableRun # 0 /\ tabled' = tableRun /\ tableRun' = 0
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold,
                 nextGroup, main, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>
AgreeStart ==
  /\ WatcherMayRun /\ agreeRun = 0 /\ agreed < main /\ agreeRun' = main
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold,
                 nextGroup, main, tabled, tableRun, agreed, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>
AgreeFinish ==
  /\ Running /\ agreeRun # 0 /\ agreed' = agreeRun /\ agreeRun' = 0
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold,
                 nextGroup, main, tabled, tableRun, trialLock, landLock, trialClean, landClean,
                 startedDirty, stopped>>

\* ---------------------------------------------------------- Stop/Restart --
\* A stop kills every run: batches, the landing, the watchers, a trial merge.
\* The store survives. Restart replays it: InBatch heads go back to InTrial
\* and pending, the Verified heads built on them too, a landing that had not committed releases its heads (they
\* stay Verified; its group, past its claim, is spent), the hold is kept, the workspaces are cleaned.
StopAll ==
  /\ Running /\ stopped' = TRUE
  /\ UNCHANGED <<builtOn, hs, onHold, inTrial, pending, claim, verdict, everGreen, landSet, landing, failedClaims, qhold,
                 nextGroup, main, tabled, tableRun, agreed, agreeRun, trialLock, landLock, trialClean, landClean,
                 startedDirty>>

Restart ==
  LET lost == {h \in Heads : hs[h] = "inbatch"}
      fallen == Fallen(lost)
  IN
  /\ stopped /\ stopped' = FALSE
  /\ hs' = [h \in Heads |-> IF h \in lost \cup fallen THEN "intrial" ELSE hs[h]]
  /\ pending' = pending \cup (lost \cap Claimed) \cup fallen
  /\ claim' = [b \in Batches |-> {}]
  /\ verdict' = [h \in Heads |-> IF h \in fallen THEN "none" ELSE verdict[h]]
  /\ everGreen' = everGreen \ fallen
  /\ builtOn' = [h \in Heads |-> IF h \in lost \cup fallen THEN {} ELSE builtOn[h]]
  /\ landing' = FALSE /\ landSet' = {} /\ landLock' = "none" /\ landClean' = TRUE
  /\ tableRun' = 0 /\ agreeRun' = 0 /\ trialLock' = "none" /\ trialClean' = TRUE
  /\ UNCHANGED <<onHold, inTrial, qhold, nextGroup, main, tabled, agreed, startedDirty>>
  /\ failedClaims' = failedClaims + (IF landing THEN 1 ELSE 0)

Next ==
  \/ \E h \in Heads : IntakeHold(h) \/ IntakeEmpty(h) \/ TrialBegin(h) \/ TrialMerge(h) \/ Hold(h) \/ ReleaseHold(h)
  \/ \E b \in Batches : BatchStart(b) \/ BatchFinish(b)
  \/ LandStart \/ LandPreRefuse \/ LandRefuseHold \/ LandCommit \/ SetHold \/ ClearHold
  \/ TableStart \/ TableFinish \/ AgreeStart \/ AgreeFinish
  \/ StopAll \/ Restart

Spec == Init /\ [][Next]_vars

\* ------------------------------------------------------------ Invariants --
\* Law 3: a landed head went through a green batch; a red verdict never lands.
NoHeadLandsUnverified == \A h \in Heads : hs[h] = "landed" => h \in everGreen
RedBatchNeverLands == \A h \in Heads : hs[h] = "landed" => verdict[h] = "green"
\* Law 2: a batch holds only InBatch heads; held and refused heads never enter one.
HeldOrRefusedNeverBatched == \A b \in Batches : \A h \in claim[b] : hs[h] = "inbatch"
\* Law 8: the hold stops only the next landing: while it is set no landing
\* runs, and batches, intake and the watchers keep their actions.
HoldStopsOnlyNextLanding ==
  /\ qhold => ~landing
  /\ (qhold /\ Running /\ ActiveBatches # Batches /\ \E h \in pending : hs[h] = "intrial") => ENABLED (\E b \in Batches : BatchStart(b))
\* Law 8: restart loses no accepted head: every head intake took is in the
\* trial, a batch, pending, verified, landed, held or refused, never lost.
RestartLosesNoAcceptedHead ==
  /\ \A h \in Heads : hs[h] = "intrial" => h \in pending
  /\ \A h \in Heads : hs[h] = "inbatch" => h \in Claimed
\* Law 1: an unknown answer never leaves a held head in the trial's tree.
UnknownMembershipNeverAdvances == \A h \in Heads : hs[h] = "held" => h \notin inTrial
\* Law 4/5: one holder per workspace lock; a landing and a trial merge never share one.
SingleWriterLock == (trialLock = "none" \/ landLock = "none" \/ trialLock # landLock) /\ (landing <=> landLock = "landing")
\* Law 5: no trial merge or landing started on a dirty tree.
CleanLanePrecondition == ~startedDirty
\* Law 7: each watcher may start whenever its main is behind and the daemon
\* runs, whatever the landing, the hold and the other watcher do; a cursor
\* never passes main and moves only at a run's end.
WatchersIndependentAndAtomic ==
  /\ (Running /\ tableRun = 0 /\ tabled < main) => ENABLED TableStart
  /\ (Running /\ agreeRun = 0 /\ agreed < main) => ENABLED AgreeStart
  /\ tabled <= main /\ agreed <= main /\ (tableRun # 0 => tabled < tableRun) /\ (agreeRun # 0 => agreed < agreeRun)
\* Law 9: the group number counts the landings that passed their claim.
PreClaimKeepsGroup == nextGroup = 1 + main + failedClaims + (IF landing THEN 1 ELSE 0)
\* A head lands after every head its batch was built on.
SuccessorLandsAfterPredecessor == \A h \in Heads : hs[h] = "landed" => \A g \in builtOn[h] : hs[g] = "landed"
\* A head in a batch or Verified stands on no head that was dropped.
NoHeadStandsOnADroppedOne ==
  \A h \in Heads : hs[h] \in {"inbatch", "verified"} => \A g \in builtOn[h] : hs[g] \in {"inbatch", "verified", "landed"}
=============================================================================
