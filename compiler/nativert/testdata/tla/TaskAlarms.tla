------------------------------ MODULE TaskAlarms ------------------------------
(*
 * NATIVERT-TASK-ALARMS-HOLD-UNDER-WORKERS: the run's list of armed
 * StopAfter alarms (compiler/nativert/ergo_tokens.c, task_alarms) under
 * the M:N scheduler's workers.
 *
 * Actors on several workers, interleaved:
 *
 *   Owner a   the task that armed alarm a: ergo_task_alarm_arm links it
 *             on the list; ergo_task_alarm_cancel reads its state and,
 *             when it is still armed, marks it canceled (not yet due) or
 *             fired (due) and unlinks it; after the release it stops the
 *             alarm's task if it fired and drops the list's reference.
 *   Settler w ergo_task_alarm_settle on worker w (a timeline's Advance, a
 *             task's end): under the lock it marks every due armed alarm
 *             fired and moves it from the list to a chain of its own;
 *             after the release it stops each one's task and drops the
 *             list's reference. An owner's Cancel may run between the two
 *             and sees the alarm fired.
 *
 * The list is a plain singly linked list: a link, an unlink and a walk
 * each read and write it in more than one step, so two of them at once
 * on two workers lose an alarm or follow a stale link.
 *
 * Each Bug constant brings back one half of the protocol before the fix
 * (the list as "one worker, plain words"); each TaskAlarmsBug*.cfg sets
 * one and the checker must find the violation:
 *   BugNoLock     no task_alarms_mu: a settle walks the list while an
 *                 owner links or unlinks (ListAccessIsExclusive).
 * The fix (TaskAlarms.cfg): every link, unlink and walk under
 * task_alarms_mu, the state decided there; the stop and the drop of the
 * list's reference after the release, once.
 *
 * Check: bunx everystate@0.4.6 -json -config TaskAlarms.cfg TaskAlarms.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  NW,          \* settling workers
  NA,          \* alarms, one owner each
  BugNoLock

W == 1..NW
A == 1..NA

VARIABLES
  lock,      \* who holds task_alarms_mu: 0 none, w a settler, NW + a an owner
  listed,    \* listed[a]: alarm a is on the list
  state,     \* state[a]: "unarmed", "armed", "fired" or "canceled"
  everFired, \* everFired[a]: alarm a was ever marked fired
  stops,     \* stops[a]: the stops alarm a's fire sent its task
  drops,     \* drops[a]: the drops of the list's reference to a
  cret,      \* cret[a]: what Cancel answered (2: not yet)
  opc,       \* opc[a]: owner a's program counter
  mine,      \* mine[a]: owner a's Cancel took a off the list
  spc,       \* spc[w]: settler w's program counter
  chain      \* chain[w]: the alarms settler w took off the list

vars == <<lock, listed, state, everFired, stops, drops, cret, opc, mine, spc, chain>>

OStates == {"start", "link", "armed", "cancel", "after", "done"}
SStates == {"start", "collect", "fire", "done"}

TypeOK ==
  /\ lock \in 0..(NW + NA)
  /\ listed \in [A -> BOOLEAN]
  /\ state \in [A -> {"unarmed", "armed", "fired", "canceled"}]
  /\ everFired \in [A -> BOOLEAN]
  /\ stops \in [A -> 0..3]
  /\ drops \in [A -> 0..3]
  /\ cret \in [A -> 0..2]
  /\ opc \in [A -> OStates]
  /\ mine \in [A -> BOOLEAN]
  /\ spc \in [W -> SStates]
  /\ chain \in [W -> SUBSET A]

Init ==
  /\ lock = 0
  /\ listed = [a \in A |-> FALSE]
  /\ state = [a \in A |-> "unarmed"]
  /\ everFired = [a \in A |-> FALSE]
  /\ stops = [a \in A |-> 0]
  /\ drops = [a \in A |-> 0]
  /\ cret = [a \in A |-> 2]
  /\ opc = [a \in A |-> "start"]
  /\ mine = [a \in A |-> FALSE]
  /\ spc = [w \in W |-> "start"]
  /\ chain = [w \in W |-> {}]

\* Taking task_alarms_mu: with BugNoLock there is no lock to wait for.
CanTake == BugNoLock \/ lock = 0
Take(p) == lock' = IF BugNoLock THEN lock ELSE p
Give == lock' = IF BugNoLock THEN lock ELSE 0

\* ---- owner a: arm, then Cancel ----
OTakeLink(a) ==
  /\ opc[a] = "start" /\ CanTake
  /\ Take(NW + a) /\ opc' = [opc EXCEPT ![a] = "link"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, mine, spc, chain>>

\* ergo_task_alarm_arm: the state set before the link, the link under the lock.
OLink(a) ==
  /\ opc[a] = "link"
  /\ listed' = [listed EXCEPT ![a] = TRUE]
  /\ state' = [state EXCEPT ![a] = "armed"]
  /\ Give /\ opc' = [opc EXCEPT ![a] = "armed"]
  /\ UNCHANGED <<everFired, stops, drops, cret, mine, spc, chain>>

OTakeCancel(a) ==
  /\ opc[a] = "armed" /\ CanTake
  /\ Take(NW + a) /\ opc' = [opc EXCEPT ![a] = "cancel"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, mine, spc, chain>>

\* ergo_task_alarm_cancel under the lock: due or not is the clock's choice.
OCancel(a) ==
  /\ opc[a] = "cancel"
  /\ IF state[a] = "armed"
       THEN \E due \in BOOLEAN :
              /\ state' = [state EXCEPT ![a] = IF due THEN "fired" ELSE "canceled"]
              /\ everFired' = [everFired EXCEPT ![a] = everFired[a] \/ due]
              /\ cret' = [cret EXCEPT ![a] = IF due THEN 0 ELSE 1]
              /\ listed' = [listed EXCEPT ![a] = FALSE]
              /\ mine' = [mine EXCEPT ![a] = TRUE]
       ELSE /\ cret' = [cret EXCEPT ![a] = 0]
            /\ UNCHANGED <<state, everFired, listed, mine>>
  /\ Give /\ opc' = [opc EXCEPT ![a] = "after"]
  /\ UNCHANGED <<stops, drops, spc, chain>>

\* After the release: the stop if this Cancel fired it, the list's drop.
OAfter(a) ==
  /\ opc[a] = "after"
  /\ stops' = [stops EXCEPT ![a] = IF mine[a] /\ state[a] = "fired" THEN @ + 1 ELSE @]
  /\ drops' = [drops EXCEPT ![a] = IF mine[a] THEN @ + 1 ELSE @]
  /\ opc' = [opc EXCEPT ![a] = "done"]
  /\ UNCHANGED <<lock, listed, state, everFired, cret, mine, spc, chain>>

\* ---- settler w ----
STake(w) ==
  /\ spc[w] = "start" /\ CanTake
  /\ Take(w) /\ spc' = [spc EXCEPT ![w] = "collect"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, opc, mine, chain>>

\* Under the lock: the due ones (the clock's choice) marked fired and
\* moved to this settle's chain.
SCollect(w) ==
  /\ spc[w] = "collect"
  /\ \E due \in SUBSET {a \in A : listed[a]} :
       /\ chain' = [chain EXCEPT ![w] = due]
       /\ listed' = [a \in A |-> listed[a] /\ a \notin due]
       /\ state' = [a \in A |-> IF a \in due THEN "fired" ELSE state[a]]
       /\ everFired' = [a \in A |-> everFired[a] \/ a \in due]
  /\ Give /\ spc' = [spc EXCEPT ![w] = "fire"]
  /\ UNCHANGED <<stops, drops, cret, opc, mine>>

\* After the release, one alarm of the chain at a time: its stop, the
\* list's drop.
SFire(w) ==
  /\ spc[w] = "fire"
  /\ IF chain[w] = {}
       THEN /\ spc' = [spc EXCEPT ![w] = "done"]
            /\ UNCHANGED <<chain, stops, drops>>
       ELSE \E a \in chain[w] :
              /\ stops' = [stops EXCEPT ![a] = @ + 1]
              /\ drops' = [drops EXCEPT ![a] = @ + 1]
              /\ chain' = [chain EXCEPT ![w] = @ \ {a}]
              /\ UNCHANGED spc
  /\ UNCHANGED <<lock, listed, state, everFired, cret, opc, mine>>

Next ==
  \/ \E a \in A : OTakeLink(a) \/ OLink(a) \/ OTakeCancel(a) \/ OCancel(a) \/ OAfter(a)
  \/ \E w \in W : STake(w) \/ SCollect(w) \/ SFire(w)

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

\* The actors that touch the list now: an owner linking or cancelling, a
\* settler collecting.
Touching ==
  {NW + a : a \in {b \in A : opc[b] \in {"link", "cancel"}}} \cup {w \in W : spc[w] = "collect"}

\* A link, an unlink and a walk never touch the list at once.
ListAccessIsExclusive == Cardinality(Touching) <= 1

\* Cancel answers true only for an alarm that never fired (Go's Stop).
CancelTrueOnlyIfNeverFired == \A a \in A : cret[a] = 1 => ~everFired[a]

\* The list's reference to an alarm is dropped at most once, and a fired
\* alarm stops its task at most once.
ListReferenceDroppedOnce == \A a \in A : drops[a] <= 1 /\ stops[a] <= 1

=================================================================================
