----------------------------- MODULE ActorCloEnd -----------------------------
(*
 * NB2-NATIVERT-ACTOR-CLO-EXIT-READERS-ONEND-AND-CHANGES: an actor's end
 * (compiler/nativert/actor.c, finish and crash, with the spec's hooks
 * leave and ending) against the calls of the closure form
 * (actor_clo.c) that other workers make while it runs. The order is Go's
 * (runtime/v1/actor.go, finish and crash): the open entry's exit action,
 * the OnEnd actions, the queue's drop, the published end, the waiters.
 *
 * Five actors, interleaved:
 *
 *   Runner   commits, then ends by a cause: a Done, a Send's failed step,
 *            a Stop, a drained queue, or a crash. A crash of a supervised
 *            actor (Restarts > 0) leaves its entry (crash) and opens a
 *            fresh one, or its fresh fails and the actor ends.
 *   Adder    OnEnd, at any time, up to MaxActs times: an action is added,
 *            or the call is Stopped once the end has taken its actions.
 *            The first action itself calls OnEnd (it runs on the runner).
 *   Asker    one Ask, queued at any time before the queue is dropped
 *            (what the gate admits): answered Stopped by the drop.
 *   Waiter   a Stop, Drain or ExitOf: woken once the end is published.
 *   Reader   a Changes loop of Room states: opens at any time, reads its
 *            states, and ends once the actor ended and it holds none.
 *
 * Each Bug constant is a hook or a step in the wrong place; each
 * ActorCloEndBug*.cfg sets one and the checker must find the invariant it
 * breaks (the ledger row of the same mutant is beside it):
 *   BugEndAfterDrop    the hooks run after the drop loop: the Ask is
 *                      answered before them (NothingDroppedBeforeTheActions).
 *   BugEndAfterDead    the hooks run after ST_DEAD: a waiter is woken, or
 *                      reads the end, before them (NoActionAfterTheEnd).
 *   BugCrashNoLeave    crash() skips the entry's exit action: the entry a
 *                      restart leaves never runs it (EveryLeftEntryRanItsExit).
 *   BugLeaveTwice      no mark of the entry left: a crash whose fresh
 *                      fails runs it again in finish (ExitRunsOnce).
 *   BugTakenLate       the end marks its actions taken after they ran: an
 *                      OnEnd meanwhile is accepted and never runs
 *                      (AcceptedActionsRan).
 *   BugMissedUncounted a full reader's dropped states are not counted
 *                      (ReaderCountsEveryCommit).
 *   BugEndCutsHeld     a reader ends at the actor's end with states it
 *                      holds unread (EndedReaderReadAll).
 *
 * Check: bunx everystate@0.4.6 -json -config ActorCloEnd.cfg ActorCloEnd.tla
 *)
EXTENDS Naturals

CONSTANTS
  MaxCommits, MaxActs, Restarts, Room,
  BugEndAfterDrop, BugEndAfterDead, BugCrashNoLeave, BugLeaveTwice,
  BugTakenLate, BugMissedUncounted, BugEndCutsHeld

VARIABLES
  pc,        \* the runner
  cause,     \* how the last turn (or the Stop) ended it, "none" before
  exitKind,  \* the published exit, "none" before
  entry,     \* the incarnation's entry, 1..Restarts+1
  left,      \* the open entry's exit action ran (actor.c's F_LEFT)
  exits,     \* per entry, how often its exit action ran
  restarted, \* the restarts made
  accepted,  \* the OnEnd actions accepted
  asked,     \* the OnEnd calls made
  ran,       \* how many accepted actions ran (they run in order)
  goal,      \* the actions the end took
  taken,     \* OnEnd is Stopped
  nested,    \* the first action's own OnEnd: made
  ask,       \* the Ask: "none", "queued", "stopped" by a crash,
             \* "dropped" by the end's drop loop
  woken,     \* the waiter returned
  sawEnded,  \* some reader of Ended got true
  commits,   \* the version less one
  rpc,       \* the reader: "none", "open", "over"
  base, held, missed, read   \* its counts of states

rvars == <<rpc, base, held, missed, read>>
avars == <<accepted, asked, ran, goal, taken, nested>>
evars == <<entry, left, exits, restarted>>
vars == <<pc, cause, exitKind, evars, avars, ask, woken, sawEnded, commits, rvars>>

Causes == {"done", "failed", "stop", "drained", "crash"}
Entries == 1..(Restarts + 1)
Dead == exitKind # "none"

TypeOK ==
  /\ pc \in {"run", "crashleave", "crashdrop", "fresh", "leave", "take", "acts", "drop", "publish", "over"}
  /\ cause \in Causes \cup {"none"}
  /\ exitKind \in Causes \cup {"none"}
  /\ entry \in Entries /\ left \in BOOLEAN /\ restarted \in 0..Restarts
  /\ exits \in [Entries -> 0..2]
  /\ accepted \in 0..(MaxActs + 1) /\ asked \in 0..MaxActs
  /\ ran \in 0..(MaxActs + 1) /\ goal \in 0..(MaxActs + 1)
  /\ taken \in BOOLEAN /\ nested \in BOOLEAN
  /\ ask \in {"none", "queued", "stopped", "dropped"}
  /\ woken \in BOOLEAN /\ sawEnded \in BOOLEAN
  /\ commits \in 0..MaxCommits
  /\ rpc \in {"none", "open", "over"}
  /\ base \in 0..MaxCommits /\ held \in 0..Room
  /\ missed \in 0..(MaxCommits + 1) /\ read \in 0..(MaxCommits + 1)

Init ==
  /\ pc = "run" /\ cause = "none" /\ exitKind = "none"
  /\ entry = 1 /\ left = FALSE /\ exits = [e \in Entries |-> 0] /\ restarted = 0
  /\ accepted = 0 /\ asked = 0 /\ ran = 0 /\ goal = 0 /\ taken = FALSE /\ nested = FALSE
  /\ ask = "none" /\ woken = FALSE /\ sawEnded = FALSE
  /\ commits = 0
  /\ rpc = "none" /\ base = 0 /\ held = 0 /\ missed = 0 /\ read = 0

\* ---- the runner ----

\* A commit: the state, the version and each open reader in one step (the
\* environment's lock).
Shows ==
  /\ commits' = commits + 1
  /\ IF rpc # "open" THEN UNCHANGED rvars
     ELSE IF held = Room
       THEN held' = 1 /\ missed' = (IF BugMissedUncounted THEN missed ELSE missed + held) /\ UNCHANGED <<rpc, base, read>>
       ELSE held' = held + 1 /\ UNCHANGED <<rpc, base, missed, read>>

Commit ==
  /\ pc = "run" /\ commits < MaxCommits /\ Shows
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, woken, sawEnded>>

\* Where the end begins and goes, by the hooks' place.
First == IF BugEndAfterDrop THEN "drop" ELSE IF BugEndAfterDead THEN "drop" ELSE "leave"
AfterActs == IF BugEndAfterDrop THEN "publish" ELSE IF BugEndAfterDead THEN "over" ELSE "drop"
AfterDrop == IF BugEndAfterDrop THEN "leave" ELSE "publish"
AfterDead == IF BugEndAfterDead THEN "leave" ELSE "over"

End ==
  /\ pc = "run"
  /\ \E c \in Causes :
       /\ cause' = c
       /\ pc' = IF c = "crash" /\ restarted < Restarts THEN "crashleave" ELSE First
  /\ UNCHANGED <<exitKind, evars, avars, ask, woken, sawEnded, commits, rvars>>

\* The exit action of the open entry, unless it was left.
Leave ==
  IF left /\ ~BugLeaveTwice THEN UNCHANGED <<left, exits>>
  ELSE left' = TRUE /\ exits' = [exits EXCEPT ![entry] = @ + 1]

\* crash() of a supervised actor: leave, drop the queue, then fresh.
CrashLeave ==
  /\ pc = "crashleave" /\ pc' = "crashdrop"
  /\ IF BugCrashNoLeave THEN UNCHANGED <<left, exits>> ELSE Leave
  /\ UNCHANGED <<cause, exitKind, entry, restarted, avars, ask, woken, sawEnded, commits, rvars>>

DropAsk(how) == ask' = IF ask = "queued" THEN how ELSE ask

CrashDrop ==
  /\ pc = "crashdrop" /\ pc' = "fresh" /\ DropAsk("stopped")
  /\ UNCHANGED <<cause, exitKind, evars, avars, woken, sawEnded, commits, rvars>>

Fresh ==
  /\ pc = "fresh" /\ commits < MaxCommits /\ Shows
  /\ restarted' = restarted + 1 /\ entry' = entry + 1 /\ left' = FALSE
  /\ pc' = "run" /\ cause' = "none"
  /\ UNCHANGED <<exitKind, exits, avars, ask, woken, sawEnded>>

\* fresh fails, or a Stop came during the wait: the actor ends with the
\* entry already left.
FreshFails ==
  /\ pc = "fresh" /\ pc' = First
  /\ UNCHANGED <<cause, exitKind, evars, avars, ask, woken, sawEnded, commits, rvars>>

FinishLeave ==
  /\ pc = "leave" /\ pc' = "take" /\ Leave
  /\ UNCHANGED <<cause, exitKind, entry, restarted, avars, ask, woken, sawEnded, commits, rvars>>

Take ==
  /\ pc = "take" /\ pc' = "acts" /\ goal' = accepted /\ taken' = (IF BugTakenLate THEN FALSE ELSE TRUE)
  /\ UNCHANGED <<cause, exitKind, evars, accepted, asked, ran, nested, ask, woken, sawEnded, commits, rvars>>

\* One action; the first calls OnEnd itself.
Act ==
  /\ pc = "acts" /\ ran < goal
  /\ ran' = ran + 1
  /\ nested' = TRUE
  /\ accepted' = IF ~nested /\ ~taken THEN accepted + 1 ELSE accepted
  /\ UNCHANGED <<pc, cause, exitKind, evars, asked, goal, taken, ask, woken, sawEnded, commits, rvars>>

ActsDone ==
  /\ pc = "acts" /\ ran = goal /\ pc' = AfterActs /\ taken' = TRUE
  /\ UNCHANGED <<cause, exitKind, evars, accepted, asked, ran, goal, nested, ask, woken, sawEnded, commits, rvars>>

Drop ==
  /\ pc = "drop" /\ pc' = AfterDrop /\ DropAsk("dropped")
  /\ UNCHANGED <<cause, exitKind, evars, avars, woken, sawEnded, commits, rvars>>

Publish ==
  /\ pc = "publish" /\ pc' = AfterDead /\ exitKind' = cause
  /\ UNCHANGED <<cause, evars, avars, ask, woken, sawEnded, commits, rvars>>

\* ---- the others ----
OnEnd ==
  /\ asked < MaxActs /\ asked' = asked + 1
  /\ accepted' = IF taken THEN accepted ELSE accepted + 1
  /\ UNCHANGED <<pc, cause, exitKind, evars, ran, goal, taken, nested, ask, woken, sawEnded, commits, rvars>>

\* The gate closes before finish's first step.
Ask ==
  /\ ask = "none" /\ pc \in {"run", "crashleave", "crashdrop"} /\ ask' = "queued"
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, woken, sawEnded, commits, rvars>>

\* The runner answers it in a turn.
Answer ==
  /\ pc = "run" /\ ask = "queued" /\ ask' = "none"
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, woken, sawEnded, commits, rvars>>

Wake ==
  /\ Dead /\ ~woken /\ woken' = TRUE
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, sawEnded, commits, rvars>>

ReadEnded ==
  /\ Dead /\ ~sawEnded /\ sawEnded' = TRUE
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, woken, commits, rvars>>

\* changes_open: the state when it opens is held first.
Open ==
  /\ rpc = "none" /\ rpc' = "open" /\ base' = commits /\ held' = 1
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, woken, sawEnded, commits, missed, read>>

Next1 ==
  /\ rpc = "open" /\ held > 0 /\ held' = held - 1 /\ read' = read + 1
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, woken, sawEnded, commits, rpc, base, missed>>

NextEnds ==
  /\ rpc = "open" /\ Dead /\ (held = 0 \/ BugEndCutsHeld) /\ rpc' = "over"
  /\ UNCHANGED <<pc, cause, exitKind, evars, avars, ask, woken, sawEnded, commits, base, held, missed, read>>

Next ==
  \/ Commit \/ End \/ CrashLeave \/ CrashDrop \/ Fresh \/ FreshFails
  \/ FinishLeave \/ Take \/ Act \/ ActsDone \/ Drop \/ Publish
  \/ OnEnd \/ Ask \/ Answer \/ Wake \/ ReadEnded \/ Open \/ Next1 \/ NextEnds

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

ExitRunsOnce == \A e \in Entries : exits[e] <= 1

\* Each entry before the open one was left through its exit action.
EveryLeftEntryRanItsExit == \A e \in Entries : e < entry => exits[e] = 1

\* The hooks ran: the open entry's exit action and every action taken.
ActionsRan == exits[entry] >= 1 /\ taken /\ ran = goal

\* Nothing the end drops is answered before the actions ran.
NothingDroppedBeforeTheActions == ask = "dropped" => ActionsRan

\* No action runs once the end is published: Ended, a waiter and a reader
\* of the exit see it only after the last one.
NoActionAfterTheEnd == Dead \/ woken => ActionsRan

\* Every action OnEnd accepted ran, once.
AcceptedActionsRan == Dead => ran = accepted

EndedNeverGoesBack == sawEnded \/ woken => Dead

\* The exit is what the last turn (or the Stop) wrote.
ExitIsTheLastTurns == Dead => exitKind = cause

\* What a reader read, holds and was told it missed is the state it opened
\* with and every commit since.
ReaderCountsEveryCommit == rpc = "open" => read + held + missed = commits - base + 1

EndedReaderReadAll == rpc = "over" => read + missed = commits - base + 1

=================================================================================
