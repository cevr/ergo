----------------------------- MODULE TimerDisarm -----------------------------
(*
 * NATIVERT-AN-ALARM-ON-THE-HOSTS-CLOCK-FIRES-AT-ITS-DEADLINE-WHILE-EVERY-
 * TASK-WAITS: a timer that holds no fiber (sched.c, ergo_timer_arm) taken
 * back before it fires (ergo_timer_disarm), from the worker that armed it
 * and from any other.
 *
 * Actors, interleaved:
 *
 *   Owner     the thread of the worker that armed the timers: it alone
 *             reads and writes the timer heap. Its loop pops a due timer
 *             and claims it (fire_timers), takes the disarms other workers
 *             queued (drain_inbox), or runs a fiber that disarms.
 *   Caller c  one that holds a reference of its own to a timer and disarms
 *             it (std/task's Cancel, a settle): on the owner's thread, or
 *             on another worker. Two callers may disarm one timer at once.
 *   End       the scheduler's end, every worker's thread joined.
 *
 * The state word decides: "armed" goes to "fired" (the owner's claim) or
 * to "disarming" (one caller's), once. The timer's own reference is
 * released by its one fire call.
 *
 * What a caller may rely on. On the owner's thread fire(op, false) has run
 * when the disarm returns true. On another worker it runs later, on the
 * owner's thread: a true answer says only that fire(op, true) never runs.
 *
 * Each Bug constant is one way to get it wrong; each TimerDisarmBug*.cfg
 * sets one and the checker must find the violation:
 *   BugRemoteFrees   a disarm on another worker calls fire itself, which
 *                    releases the timer while the owner holds it popped.
 *   BugRemoteHeap    a disarm on another worker edits the owner's heap.
 *   BugNoClaim       the owner fires what it popped without the claim.
 *   BugEndSkipsQueue the scheduler's end forgets a queued disarm whose
 *                    timer the owner had popped.
 *   BugEndFires      the scheduler's end fires the timers left in the heap.
 *
 * Check: bunx everystate@0.4.6 -json -config TimerDisarm.cfg TimerDisarm.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  NT,          \* timers
  NC,          \* callers
  BugRemoteFrees,
  BugRemoteHeap,
  BugNoClaim,
  BugEndSkipsQueue,
  BugEndFires

T == 1..NT
C == 1..NC

VARIABLES
  st,        \* st[t]: "armed", "fired" or "disarming"
  heap,      \* the timers in the owner's heap
  queue,     \* the disarms other workers queued to the owner
  chain,     \* the queued disarms the owner took and has not ended
  opc,       \* the owner's thread: "loop", "popped", "drain" or "ended"
  cur,       \* the timer the owner popped (0 none)
  cpc,       \* cpc[c][t]: "hold", "claimed" (won, not queued), "won" or "lost"
  refs,      \* refs[t]: the references to t
  hits,      \* hits[t]: the calls fire(t, true), each of which may stop a task
  backs,     \* backs[t]: the calls fire(t, false)
  touched,   \* a step read or wrote a timer no reference holds
  strayHeap, \* a thread that is not the owner edited the heap
  endHits    \* the calls fire(_, true) at the scheduler's end

vars == <<st, heap, queue, chain, opc, cur, cpc, refs, hits, backs, touched, strayHeap, endHits>>

Init ==
  /\ st = [t \in T |-> "armed"]
  /\ heap = T
  /\ queue = {}
  /\ chain = {}
  /\ opc = "loop"
  /\ cur = 0
  /\ cpc = [c \in C |-> [t \in T |-> "hold"]]
  /\ refs = [t \in T |-> 1 + NC]
  /\ hits = [t \in T |-> 0]
  /\ backs = [t \in T |-> 0]
  /\ touched = FALSE
  /\ strayHeap = FALSE
  /\ endHits = 0

Less(n) == IF n = 0 THEN 0 ELSE n - 1
Touch(t) == touched' = (touched \/ refs[t] = 0)

(* fire_timers takes a due timer off the heap; any may be due. *)
Pop(t) ==
  /\ opc = "loop" /\ t \in heap
  /\ heap' = heap \ {t}
  /\ cur' = t
  /\ opc' = "popped"
  /\ Touch(t)
  /\ UNCHANGED <<st, queue, chain, cpc, refs, hits, backs, strayHeap, endHits>>

(* It claims it and fires, or leaves it to the disarm queued for it. *)
Claim ==
  /\ opc = "popped"
  /\ Touch(cur)
  /\ IF st[cur] = "armed" \/ BugNoClaim
     THEN /\ st' = [st EXCEPT ![cur] = "fired"]
          /\ hits' = [hits EXCEPT ![cur] = @ + 1]
          /\ refs' = [refs EXCEPT ![cur] = Less(@)]
     ELSE UNCHANGED <<st, hits, refs>>
  /\ cur' = 0
  /\ opc' = "loop"
  /\ UNCHANGED <<heap, queue, chain, cpc, backs, strayHeap, endHits>>

(* A disarm by a fiber on the owner's thread: one step of the loop. *)
OwnDisarm(c, t) ==
  /\ opc = "loop" /\ cpc[c][t] = "hold"
  /\ Touch(t)
  /\ IF st[t] = "armed"
     THEN /\ st' = [st EXCEPT ![t] = "disarming"]
          /\ heap' = heap \ {t}
          /\ backs' = [backs EXCEPT ![t] = @ + 1]
          /\ refs' = [refs EXCEPT ![t] = Less(Less(@))]
          /\ cpc' = [cpc EXCEPT ![c][t] = "won"]
     ELSE /\ cpc' = [cpc EXCEPT ![c][t] = "lost"]
          /\ refs' = [refs EXCEPT ![t] = Less(@)]
          /\ UNCHANGED <<st, heap, backs>>
  /\ UNCHANGED <<queue, chain, opc, cur, hits, strayHeap, endHits>>

(* A disarm on another worker: the claim, then the queue. The caller
   drops its own reference once the disarm returned. *)
FarClaim(c, t) ==
  /\ opc # "ended" /\ cpc[c][t] = "hold"
  /\ Touch(t)
  /\ IF st[t] = "armed"
     THEN /\ st' = [st EXCEPT ![t] = "disarming"]
          /\ cpc' = [cpc EXCEPT ![c][t] = "claimed"]
          /\ UNCHANGED refs
     ELSE /\ cpc' = [cpc EXCEPT ![c][t] = "lost"]
          /\ refs' = [refs EXCEPT ![t] = Less(@)]
          /\ UNCHANGED st
  /\ UNCHANGED <<heap, queue, chain, opc, cur, hits, backs, strayHeap, endHits>>

FarQueue(c, t) ==
  /\ cpc[c][t] = "claimed"
  /\ Touch(t)
  /\ cpc' = [cpc EXCEPT ![c][t] = "won"]
  /\ IF BugRemoteFrees \/ BugRemoteHeap
     THEN /\ backs' = [backs EXCEPT ![t] = @ + 1]
          /\ refs' = [refs EXCEPT ![t] = Less(Less(@))]
          /\ heap' = IF BugRemoteHeap THEN heap \ {t} ELSE heap
          /\ strayHeap' = (strayHeap \/ BugRemoteHeap)
          /\ UNCHANGED queue
     ELSE /\ queue' = queue \union {t}
          /\ refs' = [refs EXCEPT ![t] = Less(@)]
          /\ UNCHANGED <<heap, backs, strayHeap>>
  /\ UNCHANGED <<st, chain, opc, cur, hits, endHits>>

(* drain_inbox takes the queue under the lock, then ends each one. *)
Drain ==
  /\ opc = "loop" /\ queue # {}
  /\ chain' = queue
  /\ queue' = {}
  /\ opc' = "drain"
  /\ UNCHANGED <<st, heap, cur, cpc, refs, hits, backs, touched, strayHeap, endHits>>

DrainOne(t) ==
  /\ opc = "drain" /\ t \in chain
  /\ Touch(t)
  /\ heap' = heap \ {t}
  /\ chain' = chain \ {t}
  /\ backs' = [backs EXCEPT ![t] = @ + 1]
  /\ refs' = [refs EXCEPT ![t] = Less(@)]
  /\ opc' = IF chain = {t} THEN "loop" ELSE "drain"
  /\ UNCHANGED <<st, queue, cur, cpc, hits, strayHeap, endHits>>

(* The scheduler's end: every thread is joined, so no disarm stands
   between its claim and the queue. It ends each queued disarm and each
   timer left in the heap, once, and fires none. *)
End ==
  /\ opc = "loop"
  /\ \A c \in C, t \in T : cpc[c][t] # "claimed"
  /\ LET left == heap \union (IF BugEndSkipsQueue THEN {} ELSE queue)
     IN /\ backs' = [t \in T |-> IF t \in left /\ ~BugEndFires THEN backs[t] + 1 ELSE backs[t]]
        /\ hits' = [t \in T |-> IF t \in left /\ BugEndFires THEN hits[t] + 1 ELSE hits[t]]
        /\ endHits' = IF BugEndFires THEN Cardinality(left) ELSE 0
        /\ refs' = [t \in T |-> IF t \in left THEN Less(refs[t]) ELSE refs[t]]
        /\ touched' = (touched \/ \E t \in left : refs[t] = 0)
        /\ st' = [t \in T |-> IF t \in left THEN "fired" ELSE st[t]]
  /\ heap' = {}
  /\ queue' = {}
  /\ opc' = "ended"
  /\ UNCHANGED <<chain, cur, cpc, strayHeap>>

(* A handle kept past the run: its disarm finds nothing armed. *)
LateDisarm(c, t) ==
  /\ opc = "ended" /\ cpc[c][t] = "hold"
  /\ Touch(t)
  /\ cpc' = [cpc EXCEPT ![c][t] = IF st[t] = "armed" THEN "won" ELSE "lost"]
  /\ refs' = [refs EXCEPT ![t] = Less(@)]
  /\ UNCHANGED <<st, heap, queue, chain, opc, cur, hits, backs, strayHeap, endHits>>

Next ==
  \/ \E t \in T : Pop(t) \/ DrainOne(t)
  \/ Claim \/ Drain \/ End
  \/ \E c \in C, t \in T : OwnDisarm(c, t) \/ FarClaim(c, t) \/ FarQueue(c, t) \/ LateDisarm(c, t)

Spec == Init /\ [][Next]_vars

TypeOK ==
  /\ st \in [T -> {"armed", "fired", "disarming"}]
  /\ heap \subseteq T /\ queue \subseteq T /\ chain \subseteq T
  /\ opc \in {"loop", "popped", "drain", "ended"}
  /\ cur \in 0..NT
  /\ refs \in [T -> 0..(1 + NC)]

(* fire runs at most once, and the end of the run leaves none owed: once
   for every armed timer. The one call releases the timer's reference. *)
FireRunsOnce == \A t \in T : hits[t] + backs[t] <= 1
EndOwesNoFire == opc = "ended" => \A t \in T : hits[t] + backs[t] = 1
EndLeavesNoArmedTimer == opc = "ended" => heap = {} /\ queue = {} /\ \A t \in T : st[t] # "armed"
EndStopsNoTask == endHits = 0
(* The weaker truth about a disarm that answered true (above). *)
DisarmedNeverFires == \A c \in C, t \in T : cpc[c][t] = "won" => hits[t] = 0
NoTouchAfterFree == ~touched
HeapIsTheOwners == ~strayHeap
=============================================================================
