----------------------------- MODULE DeadlinePop -----------------------------
(* std/timeout's PopBefore and PopWithin on the compiled tier:
 * ergo_deadline_pop (compiler/nativert/ergo_timeline.c) over the queue's
 * taker (ergo_queue.c, ergo_queue_pop_or) and a waiter in the deadline's
 * timeline heap (ergo_timeline.c), one parked taker raced by a Push, an
 * End, the deadline's fire (a Manual's Advance) and a stop, each on any
 * worker.
 *
 * Each critical section is one step: the queue's lock (q->lock) and the
 * timeline's (l->lock) are held across it, the taker taking the
 * timeline's lock inside the queue's (never the other order: Advance and
 * the settle wake under the timeline's lock alone, Push and End under
 * the queue's alone).
 *
 *   Taker   push:   under l->lock, an armed deadline not yet due puts its
 *                   waiter in the heap; a due one is marked fired; an
 *                   unarmed one has no waiter.
 *           enlist: under q->lock, Go's order: a value, then Closed, then
 *                   the fire (read under l->lock), then a stop; else it
 *                   joins the takers and parks.
 *           check:  woken (a release, the fire or a stop), under q->lock:
 *                   a value or Closed that a Push or End decided; else the
 *                   fire, then the stop, each unlinking the taker itself.
 *           leave:  under l->lock, the waiter leaves the heap if it is
 *                   still there, and a fire Advance took is counted
 *                   settled (Advance waits for it).
 *   Pusher  under q->lock hands its value to a listed taker (releasing
 *           it), else puts it in the ring (fails on an ended queue).
 *   Ender   under q->lock ends the queue and releases a listed taker Closed.
 *   Firer   Advance: under l->lock the time reaches the fire; a waiter in
 *           the heap leaves it, marked taken by Advance, and Advance
 *           waits until every waiter it took has settled.
 *   Stopper the taker's task is stopped (and woken).
 * Each actor may also do nothing.
 *
 * Each Bug constant brings back one fault; checked with it TRUE (a copy
 * of DeadlinePop.cfg with the one constant flipped) the checker must find
 * a violation:
 *   BugFireNoRelease   the fire does not release a parked taker (the
 *                      entry before this change): Advance waits for a
 *                      taker that never leaves (deadlock).
 *   BugStopStaysLinked a stopped taker stays on the takers' list: a later
 *                      Push hands it a value (StoppedTakesNothing,
 *                      ReleasedOnce).
 *   BugLeaveKeepsWaiter the queue side wins and leaves its waiter in the
 *                      heap (HeapHoldsOnlyAWaitingTaker).
 *
 * Check: bunx everystate@0.4.6 -json -config DeadlinePop.cfg DeadlinePop.tla
 *)
EXTENDS Naturals

CONSTANTS BugFireNoRelease, BugStopStaysLinked, BugLeaveKeepsWaiter

VARIABLES
  armed,    \* the deadline is armed
  tpc,      \* the taker's program counter
  result,   \* what the taker gave: "none", "value", "closed", "expired", "stopped"
  listed,   \* the taker is on the queue's takers list
  qstate,   \* the taker's queue record: "idle", "waiting", "taken", "closed"
  heap,     \* the taker's waiter is in the timeline heap
  tstate,   \* the waiter: "none", "waiting", "advance" (Advance took it), "due"
  timeFired, \* the time reached the deadline's fire
  target,   \* the waiters Advance took
  settled,  \* the waiters that counted themselves settled
  releases, \* the times the taker's wait was ended
  qlen,     \* values in the ring
  pushed,   \* values a Push put in (ring or taker)
  got,      \* values the taker received
  ended,    \* End ran
  stopping, \* the taker's task is stopped
  ppc, epc, fpc, spc \* the pusher's, ender's, firer's and stopper's

vars == <<armed, tpc, result, listed, qstate, heap, tstate, timeFired, target, settled,
          releases, qlen, pushed, got, ended, stopping, ppc, epc, fpc, spc>>

Init ==
  /\ armed \in BOOLEAN
  /\ tpc = "push" /\ result = "none" /\ listed = FALSE /\ qstate = "idle"
  /\ heap = FALSE /\ tstate = "none" /\ timeFired = FALSE
  /\ target = 0 /\ settled = 0 /\ releases = 0
  /\ qlen = 0 /\ pushed = 0 /\ got = 0 /\ ended = FALSE /\ stopping = FALSE
  /\ ppc = "start" /\ epc = "start" /\ fpc = "start" /\ spc = "start"

Fired == tstate \in {"advance", "due"}

\* The fire as the taker reads it in its check (BugFireNoRelease: not at all).
SeesFire == Fired /\ ~BugFireNoRelease

Finish(r) == /\ result' = r /\ tpc' = "leave"

\* ---- the taker ----
TPush ==
  /\ tpc = "push"
  /\ IF ~armed THEN UNCHANGED <<heap, tstate>>
     ELSE IF timeFired THEN /\ tstate' = "due" /\ UNCHANGED heap
     ELSE /\ heap' = TRUE /\ tstate' = "waiting"
  /\ tpc' = "enlist"
  /\ UNCHANGED <<armed, result, listed, qstate, timeFired, target, settled, releases,
                 qlen, pushed, got, ended, stopping, ppc, epc, fpc, spc>>

TEnlist ==
  /\ tpc = "enlist"
  /\ IF qlen > 0 THEN
       /\ qlen' = qlen - 1 /\ got' = got + 1 /\ releases' = releases + 1
       /\ Finish("value") /\ UNCHANGED <<listed, qstate>>
     ELSE IF ended THEN
       /\ releases' = releases + 1 /\ Finish("closed") /\ UNCHANGED <<qlen, got, listed, qstate>>
     ELSE IF Fired THEN
       /\ releases' = releases + 1 /\ Finish("expired") /\ UNCHANGED <<qlen, got, listed, qstate>>
     ELSE IF stopping THEN
       /\ releases' = releases + 1 /\ Finish("stopped") /\ UNCHANGED <<qlen, got, listed, qstate>>
     ELSE
       /\ listed' = TRUE /\ qstate' = "waiting" /\ tpc' = "park"
       /\ UNCHANGED <<qlen, got, releases, result>>
  /\ UNCHANGED <<armed, heap, tstate, timeFired, target, settled, pushed, ended, stopping,
                 ppc, epc, fpc, spc>>

\* Something that wakes a parked taker: a release, the fire, a stop.
Woken == qstate # "waiting" \/ Fired \/ stopping

\* A wake that finds none of them parks again (a stutter, not a step).
TCheck ==
  /\ tpc = "park" /\ (qstate # "waiting" \/ SeesFire \/ stopping)
  /\ IF qstate = "taken" THEN Finish("value") /\ UNCHANGED <<listed, releases, qstate>>
     ELSE IF qstate = "closed" THEN Finish("closed") /\ UNCHANGED <<listed, releases, qstate>>
     ELSE IF SeesFire THEN
       /\ listed' = FALSE /\ qstate' = "idle" /\ releases' = releases + 1 /\ Finish("expired")
     ELSE IF stopping THEN
       /\ listed' = (listed /\ BugStopStaysLinked)
       /\ qstate' = IF BugStopStaysLinked THEN qstate ELSE "idle"
       /\ releases' = releases + 1 /\ Finish("stopped")
     ELSE FALSE
  /\ UNCHANGED <<armed, heap, tstate, timeFired, target, settled, qlen, pushed, got, ended,
                 stopping, ppc, epc, fpc, spc>>

TLeave ==
  /\ tpc = "leave"
  /\ heap' = (heap /\ BugLeaveKeepsWaiter)
  /\ settled' = IF tstate = "advance" THEN settled + 1 ELSE settled
  /\ tpc' = "done"
  /\ UNCHANGED <<armed, result, listed, qstate, tstate, timeFired, target, releases, qlen,
                 pushed, got, ended, stopping, ppc, epc, fpc, spc>>

\* ---- the other sides ----
PPush ==
  /\ ppc = "start" /\ ppc' = "done"
  /\ IF ended THEN UNCHANGED <<listed, qstate, got, releases, qlen, pushed>>
     ELSE IF listed THEN
       /\ listed' = FALSE /\ qstate' = "taken" /\ got' = got + 1
       /\ releases' = releases + 1 /\ pushed' = pushed + 1 /\ UNCHANGED qlen
     ELSE /\ qlen' = qlen + 1 /\ pushed' = pushed + 1 /\ UNCHANGED <<listed, qstate, got, releases>>
  /\ UNCHANGED <<armed, tpc, result, heap, tstate, timeFired, target, settled, ended, stopping,
                 epc, fpc, spc>>

EEnd ==
  /\ epc = "start" /\ epc' = "done" /\ ended' = TRUE
  /\ IF listed THEN /\ listed' = FALSE /\ qstate' = "closed" /\ releases' = releases + 1
     ELSE UNCHANGED <<listed, qstate, releases>>
  /\ UNCHANGED <<armed, tpc, result, heap, tstate, timeFired, target, settled, qlen, pushed,
                 got, stopping, ppc, fpc, spc>>

FFire ==
  /\ fpc = "start" /\ fpc' = "settle" /\ timeFired' = TRUE
  /\ IF heap /\ armed THEN /\ heap' = FALSE /\ tstate' = "advance" /\ target' = target + 1
     ELSE UNCHANGED <<heap, tstate, target>>
  /\ UNCHANGED <<armed, tpc, result, listed, qstate, settled, releases, qlen, pushed, got,
                 ended, stopping, ppc, epc, spc>>

FSettle ==
  /\ fpc = "settle" /\ settled >= target /\ fpc' = "done"
  /\ UNCHANGED <<armed, tpc, result, listed, qstate, heap, tstate, timeFired, target, settled,
                 releases, qlen, pushed, got, ended, stopping, ppc, epc, spc>>

SStop ==
  /\ spc = "start" /\ spc' = "done" /\ stopping' = TRUE
  /\ UNCHANGED <<armed, tpc, result, listed, qstate, heap, tstate, timeFired, target, settled,
                 releases, qlen, pushed, got, ended, ppc, epc, fpc>>

\* An actor that does nothing.
Skip ==
  /\ \/ ppc = "start" /\ ppc' = "done" /\ UNCHANGED <<epc, fpc, spc>>
     \/ epc = "start" /\ epc' = "done" /\ UNCHANGED <<ppc, fpc, spc>>
     \/ fpc = "start" /\ fpc' = "done" /\ UNCHANGED <<ppc, epc, spc>>
     \/ spc = "start" /\ spc' = "done" /\ UNCHANGED <<ppc, epc, fpc>>
  /\ UNCHANGED <<armed, tpc, result, listed, qstate, heap, tstate, timeFired, target, settled,
                 releases, qlen, pushed, got, ended, stopping>>

\* The run is over: every side acted, and the taker gave its answer or
\* waits with nothing left that could wake it (Go's deadlock, not this
\* protocol's).
Over ==
  /\ ppc = "done" /\ epc = "done" /\ fpc = "done" /\ spc = "done"
  /\ (tpc = "done" \/ (tpc = "park" /\ ~Woken))
  /\ UNCHANGED vars

Next ==
  \/ TPush \/ TEnlist \/ TCheck \/ TLeave
  \/ PPush \/ EEnd \/ FFire \/ FSettle \/ SStop \/ Skip \/ Over

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

\* A taker is released exactly once: at most once on the way, once when done.
ReleasedOnce == releases <= 1 /\ (tpc = "done" => releases = 1)

\* A value handed to a taker is never also left in the queue.
ValueNotLeftInQueue == pushed = qlen + got

\* A stopped taker takes nothing.
StoppedTakesNothing == result = "stopped" => got = 0

\* After the fire no taker stays linked: once Advance settled the waiter
\* it took, the taker is on neither list; a taker that is done is on
\* neither.
AfterFireNoTakerLinked ==
  /\ (fpc = "done" /\ target > 0) => (~listed /\ ~heap)
  /\ tpc = "done" => (~listed /\ ~heap)

\* The heap holds the waiter only while its taker waits.
HeapHoldsOnlyAWaitingTaker == heap => tpc \in {"enlist", "park", "leave"}

=================================================================================
