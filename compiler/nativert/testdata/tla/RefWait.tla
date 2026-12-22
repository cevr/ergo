------------------------------- MODULE RefWait -------------------------------
(* sync.Ref's hold on the compiled tier (compiler/nativert/ergo_ref.c): one
 * Ref that several tasks use, on one worker as a built program runs them. A
 * task holds the Ref while its Update's or Modify's function runs, and that
 * function may give way at any step (its quantum, a wait of its own), so
 * another task finds the Ref held.
 *
 *   Try     the hold's word 0 (free) becomes 1 (held) by one swap.
 *   Slow    the word was not free. Under r->lock: free by now, take it;
 *           else the word becomes 2 (held, with a line) and the task joins
 *           the line's end, one step with the lock held.
 *   Wait    under r->lock: granted, the task holds the Ref; else it parks,
 *           unless a wake left its permit (then it looks again).
 *   Enter   a poisoned Ref is released and the use is the poison defect;
 *           else the Ref is poisoned until the function returns.
 *   Run     the function returns (the value is stored, the poison cleared),
 *           or defects (the poison stays), or uses the Ref again itself (it
 *           then waits for its own hold).
 *   Release the word 1 becomes 0 by one swap; a word 2 is
 *   Pass    under r->lock: the line's first task is granted the Ref, which
 *           never becomes free in between, and is woken.
 *   Stop    a task is stopped, once, at any point. An Update or a Modify is
 *           masked and is not woken; a Get is woken and looks again. Neither
 *           leaves the line: Go's Lock is not interruptible.
 *   Report  every task that has not ended is parked and none has a permit:
 *           the scheduler's all-asleep report, Go's deadlock.
 *
 * Each Bug constant brings back one fault; checked with it TRUE
 * (RefWaitBug<Name>.cfg) the checker must find a violation:
 *   BugBlocksWorker     a waiter blocks its worker's thread in the lock (the
 *                       code before this model): no task runs again, the
 *                       holder neither, and no report comes (deadlock).
 *   BugReleaseWakesNone a release grants the Ref and wakes no one
 *                       (DeadlockIsTrue).
 *   BugStopCutsWaiter   a stopped waiter leaves the line and ends without
 *                       its operation (StopCutsNothing).
 *   BugDefectKeepsHold  a function that defects leaves the Ref held
 *                       (DeadlockIsTrue).
 *   BugSelfNoReport     tasks that all wait for ever get no report (deadlock).
 *
 * Check: bunx everystate@0.4.6 -json -config RefWait.cfg RefWait.tla
 *)
EXTENDS Naturals, Sequences, FiniteSets

CONSTANTS BugBlocksWorker, BugReleaseWakesNone, BugStopCutsWaiter, BugDefectKeepsHold, BugSelfNoReport

Tasks == 1..3

VARIABLES
  writers,  \* the tasks whose use is an Update or a Modify; the others Get
  selfs,    \* the writers whose function uses the Ref again
  fails,    \* the writers whose function defects
  pc,       \* each task's program counter
  inner,    \* the task is in the second use, inside its own function
  result,   \* "none", "ok", "defect", "poison" or "cut"
  hold,     \* the word: 0 free, 1 held, 2 held with a line
  line,     \* the waiting tasks, oldest first
  granted,  \* the task's waiting record: a release gave it the Ref
  permit,   \* the task's wake permit
  stopping, \* the task was stopped
  poisoned, \* the Ref's poison bit
  stored,   \* writes stored
  arrived,  \* the tasks in the order their first use took the Ref or its line
  served,   \* the tasks in the order they held it
  blocked,  \* a waiter blocks the one worker's thread
  verdict   \* "none", or "deadlock" once the report is out

vars == <<writers, selfs, fails, pc, inner, result, hold, line, granted, permit, stopping,
          poisoned, stored, arrived, served, blocked, verdict>>
plan == <<writers, selfs, fails>>

Init ==
  /\ writers \in SUBSET Tasks
  /\ selfs \in SUBSET writers
  /\ fails \in SUBSET (writers \ selfs)
  /\ pc = [t \in Tasks |-> "try"]
  /\ inner = [t \in Tasks |-> FALSE]
  /\ result = [t \in Tasks |-> "none"]
  /\ hold = 0
  /\ line = <<>>
  /\ granted = [t \in Tasks |-> FALSE]
  /\ permit = [t \in Tasks |-> FALSE]
  /\ stopping = [t \in Tasks |-> FALSE]
  /\ poisoned = FALSE
  /\ stored = 0
  /\ arrived = <<>>
  /\ served = <<>>
  /\ blocked = FALSE
  /\ verdict = "none"

\* The worker's thread runs tasks: nothing blocks it and no report ended the run.
Runs == verdict = "none" /\ ~blocked

To(t, to) == pc' = [pc EXCEPT ![t] = to]

Take(t) ==
  /\ hold' = 1
  /\ arrived' = Append(arrived, t)
  /\ served' = Append(served, t)
  /\ To(t, "enter")

Try(t) ==
  /\ Runs /\ pc[t] = "try"
  /\ IF hold = 0
       THEN Take(t)
       ELSE To(t, "slow") /\ UNCHANGED <<hold, arrived, served>>
  /\ UNCHANGED <<plan, inner, result, line, granted, permit, stopping, poisoned, stored, blocked, verdict>>

Slow(t) ==
  /\ Runs /\ pc[t] = "slow"
  /\ IF hold = 0
       THEN Take(t) /\ UNCHANGED <<line, blocked>>
       ELSE /\ hold' = 2
            /\ line' = Append(line, t)
            /\ arrived' = Append(arrived, t)
            /\ blocked' = BugBlocksWorker
            /\ To(t, "wait")
            /\ UNCHANGED served
  /\ UNCHANGED <<plan, inner, result, granted, permit, stopping, poisoned, stored, verdict>>

Wait(t) ==
  /\ Runs /\ pc[t] = "wait"
  /\ IF granted[t]
       THEN /\ served' = Append(served, t)
            /\ granted' = [granted EXCEPT ![t] = FALSE]
            /\ To(t, "enter")
            /\ UNCHANGED <<permit, line, hold, result>>
       ELSE IF BugStopCutsWaiter /\ stopping[t]
       THEN /\ line' = SelectSeq(line, LAMBDA u : u # t)
            /\ hold' = IF line' = <<>> THEN 1 ELSE 2
            /\ result' = [result EXCEPT ![t] = "cut"]
            /\ To(t, "done")
            /\ UNCHANGED <<served, permit, granted>>
       ELSE /\ IF permit[t] THEN UNCHANGED pc ELSE To(t, "parked")
            /\ permit' = [permit EXCEPT ![t] = FALSE]
            /\ UNCHANGED <<served, line, hold, result, granted>>
  /\ UNCHANGED <<plan, inner, stopping, poisoned, stored, arrived, blocked, verdict>>

Woken(t) ==
  /\ Runs /\ pc[t] = "parked" /\ permit[t]
  /\ permit' = [permit EXCEPT ![t] = FALSE]
  /\ To(t, "wait")
  /\ UNCHANGED <<plan, inner, result, hold, line, granted, stopping, poisoned, stored, arrived, served, blocked, verdict>>

Enter(t) ==
  /\ Runs /\ pc[t] = "enter"
  /\ IF poisoned
       THEN /\ result' = [result EXCEPT ![t] = "poison"]
            /\ To(t, "release")
            /\ UNCHANGED poisoned
       ELSE /\ poisoned' = (t \in writers)
            /\ To(t, "run")
            /\ UNCHANGED result
  /\ UNCHANGED <<plan, inner, hold, line, granted, permit, stopping, stored, arrived, served, blocked, verdict>>

Run(t) ==
  /\ Runs /\ pc[t] = "run"
  /\ IF t \in selfs
       THEN /\ inner' = [inner EXCEPT ![t] = TRUE]
            /\ To(t, "try")
            /\ UNCHANGED <<result, poisoned, stored>>
       ELSE IF t \in fails
       THEN /\ result' = [result EXCEPT ![t] = "defect"]
            /\ To(t, IF BugDefectKeepsHold THEN "done" ELSE "release")
            /\ UNCHANGED <<inner, poisoned, stored>>
       ELSE /\ result' = [result EXCEPT ![t] = "ok"]
            /\ poisoned' = FALSE
            /\ stored' = IF t \in writers THEN stored + 1 ELSE stored
            /\ To(t, "release")
            /\ UNCHANGED inner
  /\ UNCHANGED <<plan, hold, line, granted, permit, stopping, arrived, served, blocked, verdict>>

Release(t) ==
  /\ Runs /\ pc[t] = "release"
  /\ IF hold = 1
       THEN hold' = 0 /\ To(t, "done")
       ELSE To(t, "pass") /\ UNCHANGED hold
  /\ UNCHANGED <<plan, inner, result, line, granted, permit, stopping, poisoned, stored, arrived, served, blocked, verdict>>

Pass(t) ==
  /\ Runs /\ pc[t] = "pass"
  /\ line' = Tail(line)
  /\ hold' = IF line' = <<>> THEN 1 ELSE 2
  /\ granted' = [granted EXCEPT ![Head(line)] = TRUE]
  /\ permit' = IF BugReleaseWakesNone THEN permit ELSE [permit EXCEPT ![Head(line)] = TRUE]
  /\ To(t, "done")
  /\ UNCHANGED <<plan, inner, result, stopping, poisoned, stored, arrived, served, blocked, verdict>>

Stop(t) ==
  /\ Runs /\ ~stopping[t] /\ pc[t] # "done"
  /\ stopping' = [stopping EXCEPT ![t] = TRUE]
  /\ permit' = IF t \in writers /\ ~BugStopCutsWaiter THEN permit ELSE [permit EXCEPT ![t] = TRUE]
  /\ UNCHANGED <<plan, pc, inner, result, hold, line, granted, poisoned, stored, arrived, served, blocked, verdict>>

AllDone == \A t \in Tasks : pc[t] = "done"

Report ==
  /\ Runs /\ ~AllDone /\ ~BugSelfNoReport
  /\ \A t \in Tasks : pc[t] = "done" \/ (pc[t] = "parked" /\ ~permit[t])
  /\ verdict' = "deadlock"
  /\ UNCHANGED <<plan, pc, inner, result, hold, line, granted, permit, stopping, poisoned, stored, arrived, served, blocked>>

\* The run is over: every task ended, or the report did it.
Over == (AllDone \/ verdict = "deadlock") /\ UNCHANGED vars

Next ==
  \/ \E t \in Tasks :
       Try(t) \/ Slow(t) \/ Wait(t) \/ Woken(t) \/ Enter(t) \/ Run(t) \/ Release(t) \/ Pass(t) \/ Stop(t)
  \/ Report
  \/ Over

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

Holders == {t \in Tasks : pc[t] \in {"enter", "run", "release", "pass"} \/ inner[t]}

\* One task holds the Ref at a time, and none when the word says free.
OneHolder == Cardinality(Holders) <= 1 /\ (hold = 0 => Holders = {})

\* The word says there is a line exactly when there is one.
WordNamesTheLine == (hold = 2) <=> (line # <<>>)

\* The Ref is held in arrival order.
ServedInOrder == Len(served) <= Len(arrived) /\ \A i \in 1..Len(served) : served[i] = arrived[i]

\* Every write that returned is stored, once.
EveryWriteKept == stored = Cardinality({t \in writers : result[t] = "ok"})

\* A task ends with its operation run (or its defect), stopped or not.
StopCutsNothing == \A t \in Tasks : pc[t] = "done" => result[t] \in {"ok", "defect", "poison"}

\* The report comes only when a task waits for its own hold.
DeadlockIsTrue == verdict = "deadlock" => \E t \in Tasks : inner[t]

=================================================================================
