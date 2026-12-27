----------------------------- MODULE AllAsleep -----------------------------
(* The all-asleep decision of compiler/nativert/sched.c on N workers: Go's
 * "all goroutines are asleep" end, and the end of a run whose Main
 * returned over a waiting task, taken by one worker, with no lock.
 *
 * The scheduler keeps ONE atomic word (ErgoSched.busy) with two counts in
 * it: low, the fibers that are ready, running or in an operation's wait;
 * high, the armed sources of a later wake (a callback timer, an idle
 * timer, a signal watch, whose thread is no worker's: ergo_sched_hold).
 * A worker with nothing to run reads the word before it sleeps. 0 with a
 * fiber live is the verdict, and an exchange picks the one worker that
 * gives it. low and high are read in one step because they are one word;
 * every other step below is one atomic of the C, in the C's order.
 *
 *   wake   the state parked -> queued, THEN low+1, then the ready queue.
 *          The waker is counted meanwhile: a running fiber in low, a
 *          timer's fire and a signal's thread by their source in high.
 *   park   the state parked, THEN low-1, by the worker.
 *   op     low+1 while the fiber still runs, then a park: the wait stays
 *          counted until the fiber runs again and takes it back.
 *   call   a bound C call (ergo_c_enter): the fiber stays running, so
 *          counted, while its worker goes on with other fibers.
 *   exit   the live count first, THEN low-1.
 *   fire   the wakes first, THEN high-1; an idle timer fires at low = 0.
 *   watch  high+1 before the signal's thread may wake, high-1 after it no
 *          longer may (the table's lock). Main's return gives back each
 *          watch's count (ergo_sched_unheld): the run then ends, watched
 *          or not, as Go's does with main. Fiber 1 is Main.
 *
 * Each fiber takes at most Fuel steps that wait, wake or arm, which
 * bounds the run. A sleeping worker goes on when there is something for
 * it (models/sched holds that no such wake is lost).
 *
 * Each Bug constant brings back one fault; with it TRUE the checker must
 * find a violation:
 *   BugWakeCountsLate  the waker gives up its own count before the woken
 *                      fiber is counted (NoFalseVerdict).
 *   BugExitBusyFirst   an ended fiber leaves low before live: the last
 *                      one reads as a deadlock (NoFalseVerdict).
 *   BugNoArmedHalf     the word holds low only (NoFalseVerdict).
 *   BugNoExchange      each worker that reads 0 gives the verdict (Once).
 *   BugWatchNotHeld    a signal watch is not counted: its thread's wake
 *                      falls between the read and the verdict
 *                      (NoFalseVerdict).
 *   BugMainKeepsWatch  Main returns and its watch stays counted (NoHang).
 *   BugOneWorkerOnly   the verdict is left out, as with "n == 1" on more
 *                      workers (NoHang).
 *
 * Check: bunx everystate@0.4.6 -json -config AllAsleep.cfg AllAsleep.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS Workers, Fibers, Fuel,
  BugWakeCountsLate, BugExitBusyFirst, BugNoArmedHalf, BugNoExchange,
  BugWatchNotHeld, BugMainKeepsWatch, BugOneWorkerOnly

None == 0

VARIABLES
  fs,      \* each fiber: ready, run, call, back, opwait, park, waking, ended
  op,      \* the fiber is in an operation's wait and counted for it
  fuel,    \* the steps each fiber has left
  low, high, live,
  timer,   \* off, armed, idle
  watch,   \* the signal watch is on
  opc, otgt,   \* the signal thread: idle or waking otgt
  pc,      \* each worker: loop, run, wake, offpark, late, exit, fire, firewake, fired, passed, read, asleep
  cur,     \* the fiber it runs, or ran
  tgt,     \* the fiber it wakes
  claimed, \* the exchange's word
  calls    \* the verdicts given

vars == <<fs, op, fuel, low, high, live, timer, watch, opc, otgt, pc, cur, tgt, claimed, calls>>

Init ==
  /\ fs = [f \in Fibers |-> "ready"]
  /\ op = [f \in Fibers |-> FALSE]
  /\ fuel = [f \in Fibers |-> Fuel]
  /\ low = Cardinality(Fibers) /\ high = 0 /\ live = Cardinality(Fibers)
  /\ timer = "off" /\ watch = FALSE /\ opc = "idle" /\ otgt = None
  /\ pc = [w \in Workers |-> "loop"]
  /\ cur = [w \in Workers |-> None]
  /\ tgt = [w \in Workers |-> None]
  /\ claimed = FALSE /\ calls = 0

Go(w, p) == pc' = [pc EXCEPT ![w] = p]
Set(f, s) == fs' = [fs EXCEPT ![f] = s]
Burn(f) == fuel[f] > 0 /\ fuel' = [fuel EXCEPT ![f] = @ - 1]

\* ---- a worker takes a fiber; one back from an operation's wait takes its count back
Take(w) == \E f \in Fibers :
  /\ pc[w] = "loop" /\ fs[f] = "ready"
  /\ Set(f, "run") /\ cur' = [cur EXCEPT ![w] = f] /\ Go(w, "run")
  /\ low' = IF op[f] THEN low - 1 ELSE low
  /\ op' = [op EXCEPT ![f] = FALSE]
  /\ UNCHANGED <<fuel, high, live, timer, watch, opc, otgt, tgt, claimed, calls>>

\* ---- the running fiber's steps
Park(w) ==
  /\ pc[w] = "run" /\ Set(cur[w], "park") /\ Go(w, "offpark")
  /\ UNCHANGED <<op, fuel, low, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
OffPark(w) ==
  /\ pc[w] = "offpark" /\ low' = low - 1
  /\ Go(w, IF tgt[w] # None THEN "late" ELSE "loop")
  /\ UNCHANGED <<fs, op, fuel, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
Late(w) ==
  /\ pc[w] = "late" /\ low' = low + 1 /\ Set(tgt[w], "ready")
  /\ tgt' = [tgt EXCEPT ![w] = None] /\ Go(w, "loop")
  /\ UNCHANGED <<op, fuel, high, live, timer, watch, opc, otgt, cur, claimed, calls>>

StartWake(w) == \E g \in Fibers :
  /\ pc[w] = "run" /\ Burn(cur[w]) /\ fs[g] = "park"
  /\ tgt' = [tgt EXCEPT ![w] = g]
  /\ IF BugWakeCountsLate
       THEN fs' = [fs EXCEPT ![g] = "waking", ![cur[w]] = "park"] /\ Go(w, "offpark")
       ELSE Set(g, "waking") /\ Go(w, "wake")
  /\ UNCHANGED <<op, low, high, live, timer, watch, opc, otgt, cur, claimed, calls>>
EndWake(w) ==
  /\ pc[w] = "wake" /\ low' = low + 1 /\ Set(tgt[w], "ready")
  /\ tgt' = [tgt EXCEPT ![w] = None] /\ Go(w, "run")
  /\ UNCHANGED <<op, fuel, high, live, timer, watch, opc, otgt, cur, claimed, calls>>

Op(w) ==
  /\ pc[w] = "run" /\ Burn(cur[w])
  /\ low' = low + 1 /\ op' = [op EXCEPT ![cur[w]] = TRUE]
  /\ Set(cur[w], "opwait") /\ Go(w, "offpark")
  /\ UNCHANGED <<high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
\* The operation's completion, reaped on a worker's own round.
Reap(w) == \E f \in Fibers :
  /\ pc[w] = "loop" /\ fs[f] = "opwait"
  /\ low' = low + 1 /\ Set(f, "ready")
  /\ UNCHANGED <<op, fuel, high, live, timer, watch, opc, otgt, pc, cur, tgt, claimed, calls>>

\* A bound C call: the worker goes on; the fiber comes back to any worker.
Call(w) ==
  /\ pc[w] = "run" /\ Burn(cur[w]) /\ Set(cur[w], "call") /\ Go(w, "loop")
  /\ UNCHANGED <<op, low, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
Return(f) ==
  /\ fs[f] = "call" /\ Set(f, "ready")
  /\ UNCHANGED <<op, fuel, low, high, live, timer, watch, opc, otgt, pc, cur, tgt, claimed, calls>>

Arm(w, k) ==
  /\ pc[w] = "run" /\ Burn(cur[w]) /\ timer = "off" /\ timer' = k
  /\ high' = IF BugNoArmedHalf THEN high ELSE high + 1
  /\ UNCHANGED <<fs, op, low, live, watch, opc, otgt, pc, cur, tgt, claimed, calls>>
Disarm(w) ==
  /\ pc[w] = "run" /\ Burn(cur[w]) /\ timer \in {"armed", "idle"} /\ timer' = "off"
  /\ high' = IF BugNoArmedHalf THEN high ELSE high - 1
  /\ UNCHANGED <<fs, op, low, live, watch, opc, otgt, pc, cur, tgt, claimed, calls>>

\* Whether a watch is in the word: not once Main returned.
MainOver == fs[1] = "ended"
Counted == ~BugWatchNotHeld /\ (~MainOver \/ BugMainKeepsWatch)
Watch(w) ==
  /\ pc[w] = "run" /\ Burn(cur[w]) /\ ~watch /\ watch' = TRUE
  /\ high' = IF Counted THEN high + 1 ELSE high
  /\ UNCHANGED <<fs, op, low, live, timer, opc, otgt, pc, cur, tgt, claimed, calls>>
Unwatch(w) ==
  /\ pc[w] = "run" /\ watch /\ opc = "idle" /\ watch' = FALSE
  /\ high' = IF Counted THEN high - 1 ELSE high
  /\ UNCHANGED <<fs, op, fuel, low, live, timer, opc, otgt, pc, cur, tgt, claimed, calls>>

Exit(w) ==
  /\ pc[w] = "run" /\ Set(cur[w], "ended") /\ Go(w, "exit")
  /\ IF BugExitBusyFirst THEN low' = low - 1 /\ UNCHANGED live
                         ELSE live' = live - 1 /\ UNCHANGED low
  /\ high' = IF cur[w] = 1 /\ watch /\ ~BugWatchNotHeld /\ ~BugMainKeepsWatch THEN high - 1 ELSE high
  /\ UNCHANGED <<op, fuel, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
EndExit(w) ==
  /\ pc[w] = "exit" /\ Go(w, "loop")
  /\ IF BugExitBusyFirst THEN live' = live - 1 /\ UNCHANGED low
                         ELSE low' = low - 1 /\ UNCHANGED live
  /\ UNCHANGED <<fs, op, fuel, high, timer, watch, opc, otgt, cur, tgt, claimed, calls>>

\* ---- a timer's fire on a worker, waking one parked fiber or none
Fire(w) ==
  /\ pc[w] = "loop" /\ (timer = "armed" \/ (timer = "idle" /\ low = 0))
  /\ timer' = "firing" /\ Go(w, "fire")
  /\ UNCHANGED <<fs, op, fuel, low, high, live, watch, opc, otgt, cur, tgt, claimed, calls>>
FireWake(w) == \E g \in Fibers :
  /\ pc[w] = "fire" /\ fs[g] = "park" /\ Set(g, "waking")
  /\ tgt' = [tgt EXCEPT ![w] = g] /\ Go(w, "firewake")
  /\ UNCHANGED <<op, fuel, low, high, live, timer, watch, opc, otgt, cur, claimed, calls>>
FireWoke(w) ==
  /\ pc[w] = "firewake" /\ low' = low + 1 /\ Set(tgt[w], "ready")
  /\ tgt' = [tgt EXCEPT ![w] = None] /\ Go(w, "fired")
  /\ UNCHANGED <<op, fuel, high, live, timer, watch, opc, otgt, cur, claimed, calls>>
FireEnd(w) ==
  /\ pc[w] \in {"fire", "fired"} /\ timer' = "off" /\ Go(w, "loop")
  /\ high' = IF BugNoArmedHalf THEN high ELSE high - 1
  /\ UNCHANGED <<fs, op, fuel, low, live, watch, opc, otgt, cur, tgt, claimed, calls>>

\* ---- the signal's thread, no worker's. Its wake after Main returned, and
\* one still under way at the read or the verdict that ends the program with
\* Main's status, change nothing: Go ends with main, wherever its tasks are.
OutWake == \E g \in Fibers :
  /\ watch /\ ~MainOver /\ opc = "idle" /\ fs[g] = "park" /\ Set(g, "waking")
  /\ opc' = "waking" /\ otgt' = g
  /\ UNCHANGED <<op, fuel, low, high, live, timer, watch, pc, cur, tgt, claimed, calls>>
OutWoke ==
  /\ opc = "waking" /\ calls = 0 /\ ~(MainOver /\ \E w \in Workers : pc[w] = "read")
  /\ low' = low + 1 /\ Set(otgt, "ready")
  /\ opc' = "idle" /\ otgt' = None
  /\ UNCHANGED <<op, fuel, high, live, timer, watch, pc, cur, tgt, claimed, calls>>

\* ---- the end of a worker's search: the word, then the exchange or the sleep
NoReady == \A f \in Fibers : fs[f] # "ready"
\* fire_idle found no idle timer to fire: the step before the read.
Pass(w) ==
  /\ pc[w] = "loop" /\ NoReady /\ ~(timer = "idle" /\ low = 0) /\ Go(w, "passed")
  /\ UNCHANGED <<fs, op, fuel, low, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
Read(w) ==
  /\ pc[w] = "passed"
  /\ Go(w, IF ~BugOneWorkerOnly /\ low = 0 /\ high = 0 /\ live > 0 THEN "read" ELSE "asleep")
  /\ UNCHANGED <<fs, op, fuel, low, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>
Verdict(w) ==
  /\ pc[w] = "read" /\ claimed' = TRUE
  /\ calls' = IF ~claimed \/ BugNoExchange THEN calls + 1 ELSE calls
  /\ Go(w, "asleep")
  /\ UNCHANGED <<fs, op, fuel, low, high, live, timer, watch, opc, otgt, cur, tgt>>
Something == ~NoReady \/ timer = "armed" \/ (\E f \in Fibers : fs[f] = "opwait")
Rouse(w) ==
  /\ pc[w] = "asleep" /\ Something /\ Go(w, "loop")
  /\ UNCHANGED <<fs, op, fuel, low, high, live, timer, watch, opc, otgt, cur, tgt, claimed, calls>>

Quiet == ~Something /\ \A w \in Workers : pc[w] = "asleep"
Over == Quiet /\ UNCHANGED vars

Next ==
  \/ \E w \in Workers :
       \/ Take(w) \/ Park(w) \/ OffPark(w) \/ Late(w) \/ StartWake(w) \/ EndWake(w)
       \/ Op(w) \/ Reap(w) \/ Call(w) \/ Arm(w, "armed") \/ Arm(w, "idle") \/ Disarm(w)
       \/ Watch(w) \/ Unwatch(w) \/ Exit(w) \/ EndExit(w)
       \/ Fire(w) \/ FireWake(w) \/ FireWoke(w) \/ FireEnd(w)
       \/ Pass(w) \/ Read(w) \/ Verdict(w) \/ Rouse(w)
  \/ \E f \in Fibers : Return(f)
  \/ OutWake \/ OutWoke \/ Over

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Nothing can go on: each fiber waits or ended, one waits, no source of a
\* wake is armed or firing and no wake is on its way. Once Main returned a
\* signal no longer keeps the run (Go ends with main).
Dead ==
  /\ \A f \in Fibers : fs[f] \in {"park", "ended"} \/ (MainOver /\ otgt = f)
  /\ \E f \in Fibers : fs[f] # "ended"
  /\ timer = "off" /\ (MainOver \/ (~watch /\ opc = "idle"))

\* (a) The verdict is given only when nothing can go on.
NoFalseVerdict == calls > 0 => Dead
\* (b) One worker gives it.
Once == calls <= 1
\* (c) Workers that all sleep over a dead run have given it.
NoHang == (Quiet /\ Dead) => calls > 0
\* No idle timer is slept over: a run where only one waits fires it.
NoIdleSleptOver == ~(Quiet /\ timer = "idle" /\ low = 0)

=================================================================================
