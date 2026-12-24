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
 *   Joiner    NATIVERT-TASK-FIBER-WORD-HOLDS-UNDER-A-JOIN-AND-AN-ALARM-ON-
 *             TWO-WORKERS: every alarm names one target task whose owner
 *             joins it (ergo_task_join): it clears the cell's fiber word
 *             under task_joins_mu, then the fiber ends, ergo_join_release
 *             frees it and the next spawn may take its slot. A fire (a
 *             settle's or a Cancel's) reads the word and stops the fiber
 *             it names under task_joins_mu (ergo_task_stop_unless_ended),
 *             so no join clears the word between the read and the stop.
 *             NATIVERT-AN-ALARM-ON-THE-HOSTS-CLOCK-FIRES-AT-ITS-DEADLINE-
 *             WHILE-EVERY-TASK-WAITS: the join lists itself with the cell
 *             it joins (task_joins) before it clears the word, and leaves
 *             the list under the lock after the fiber's end and before
 *             the release; a fire that finds the word clear stops the
 *             fiber a listed join of the cell waits for. So a fire
 *             reaches the target until its join is over.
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
 *   BugJoinClearsUnlocked  the join takes no task_joins_mu to clear the
 *                 word nor to leave the list: between a fire's read and
 *                 its stop the join clears the word, the fiber ends and
 *                 is freed and a spawn takes its slot, so the stop
 *                 reaches that fiber (StopReachesOnlyItsTarget).
 *   BugFireMissesAJoinedTask  the fire reads only the fiber word, which a
 *                 join clears as it starts: the alarm of a task somebody
 *                 waits for stops nothing (FireReachesUntilJoined).
 *   BugJoinClearsBeforeItLists  the word cleared in the lock hold before
 *                 the push: a fire between the two finds neither
 *                 (FireReachesUntilJoined).
 * The fix (TaskAlarms.cfg): every link, unlink and walk under
 * task_alarms_mu, the state decided there; the stop and the drop of the
 * list's reference after the release, once; the fiber word cleared, and
 * read and stopped, under task_joins_mu.
 *
 * Check: bunx everystate@0.4.6 -json -config TaskAlarms.cfg TaskAlarms.tla
 *)
EXTENDS Naturals, FiniteSets

CONSTANTS
  NW,          \* settling workers
  NA,          \* alarms, one owner each
  BugNoLock,
  BugJoinClearsUnlocked,
  BugFireMissesAJoinedTask,
  BugJoinClearsBeforeItLists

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
  chain,     \* chain[w]: the alarms settler w took off the list
  jlock,     \* who holds task_joins_mu across a fire's read and stop: 0 none, w a settler
  word,      \* the target cell's fiber word names its fiber (a join clears it)
  slot,      \* whose fiber is in the slot the word named: "target", or "other" once released and reused
  jpc,       \* the joiner's program counter
  fread,     \* fread[w]: the word settler w read
  cur,       \* cur[w]: the alarm settler w is stopping (0: none)
  hit,       \* the fibers a stop reached
  inJoins,   \* the target's join is on task_joins
  missed     \* a fire found no fiber while the target's join was not over

vars0 == <<lock, listed, state, everFired, stops, drops, cret, opc, mine, spc, chain>>
jvars == <<jlock, word, slot, jpc, fread, cur, hit, inJoins, missed>>
vars == <<lock, listed, state, everFired, stops, drops, cret, opc, mine, spc, chain, jlock, word, slot, jpc, fread, cur, hit, inJoins, missed>>

\* What a fire finds under task_joins_mu: the fiber the word names, or the
\* one a listed join of the cell waits for.
Found == word \/ (inJoins /\ ~BugFireMissesAJoinedTask)
Joined == jpc \in {"unlisted", "done"}

OStates == {"start", "link", "armed", "cancel", "after", "done"}
SStates == {"start", "collect", "fire", "stop", "done"}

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
  /\ jlock \in {0} \cup W
  /\ word \in BOOLEAN
  /\ slot \in {"target", "other"}
  /\ jpc \in {"start", "listed", "cleared", "waits", "unlisted", "done"}
  /\ fread \in [W -> BOOLEAN]
  /\ cur \in [W -> {0} \cup A]
  /\ hit \subseteq {"target", "other"}
  /\ inJoins \in BOOLEAN
  /\ missed \in BOOLEAN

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
  /\ jlock = 0
  /\ word = TRUE
  /\ slot = "target"
  /\ jpc = "start"
  /\ fread = [w \in W |-> FALSE]
  /\ cur = [w \in W |-> 0]
  /\ hit = {}
  /\ inJoins = FALSE
  /\ missed = FALSE

\* Taking task_alarms_mu: with BugNoLock there is no lock to wait for.
CanTake == BugNoLock \/ lock = 0
Take(p) == lock' = IF BugNoLock THEN lock ELSE p
Give == lock' = IF BugNoLock THEN lock ELSE 0

\* ---- owner a: arm, then Cancel ----
OTakeLink(a) ==
  /\ opc[a] = "start" /\ CanTake
  /\ Take(NW + a) /\ opc' = [opc EXCEPT ![a] = "link"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, mine, spc, chain>>
  /\ UNCHANGED jvars

\* ergo_task_alarm_arm: the state set before the link, the link under the lock.
OLink(a) ==
  /\ opc[a] = "link"
  /\ listed' = [listed EXCEPT ![a] = TRUE]
  /\ state' = [state EXCEPT ![a] = "armed"]
  /\ Give /\ opc' = [opc EXCEPT ![a] = "armed"]
  /\ UNCHANGED <<everFired, stops, drops, cret, mine, spc, chain>>
  /\ UNCHANGED jvars

OTakeCancel(a) ==
  /\ opc[a] = "armed" /\ CanTake
  /\ Take(NW + a) /\ opc' = [opc EXCEPT ![a] = "cancel"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, mine, spc, chain>>
  /\ UNCHANGED jvars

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
  /\ UNCHANGED jvars

\* After the release: the stop if this Cancel fired it, the list's drop.
OAfter(a) ==
  /\ opc[a] = "after" /\ jlock = 0
  /\ stops' = [stops EXCEPT ![a] = IF mine[a] /\ state[a] = "fired" THEN @ + 1 ELSE @]
  /\ hit' = IF mine[a] /\ state[a] = "fired" /\ Found THEN hit \cup {slot} ELSE hit
  /\ missed' = (missed \/ (mine[a] /\ state[a] = "fired" /\ ~Found /\ ~Joined))
  /\ UNCHANGED <<jlock, word, slot, jpc, fread, cur, inJoins>>
  /\ drops' = [drops EXCEPT ![a] = IF mine[a] THEN @ + 1 ELSE @]
  /\ opc' = [opc EXCEPT ![a] = "done"]
  /\ UNCHANGED <<lock, listed, state, everFired, cret, mine, spc, chain>>

\* ---- settler w ----
STake(w) ==
  /\ spc[w] = "start" /\ CanTake
  /\ Take(w) /\ spc' = [spc EXCEPT ![w] = "collect"]
  /\ UNCHANGED <<listed, state, everFired, stops, drops, cret, opc, mine, chain>>
  /\ UNCHANGED jvars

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
  /\ UNCHANGED jvars

\* After the release, one alarm of the chain at a time: task_joins_mu
\* taken, the target's fiber word read (ergo_task_stop_unless_ended)...
SFire(w) ==
  /\ spc[w] = "fire"
  /\ IF chain[w] = {}
       THEN /\ spc' = [spc EXCEPT ![w] = "done"]
            /\ UNCHANGED <<chain, jlock, fread, cur, missed>>
       ELSE \E a \in chain[w] :
              /\ jlock = 0 /\ jlock' = w
              /\ fread' = [fread EXCEPT ![w] = Found]
              /\ missed' = (missed \/ (~Found /\ ~Joined))
              /\ cur' = [cur EXCEPT ![w] = a]
              /\ chain' = [chain EXCEPT ![w] = @ \ {a}]
              /\ spc' = [spc EXCEPT ![w] = "stop"]
  /\ UNCHANGED <<lock, listed, state, everFired, cret, opc, mine, stops, drops, word, slot, jpc, hit, inJoins>>

\* ... then the stop of the fiber that word named, which reaches whatever
\* fiber is in that slot now, task_joins_mu given back, and the list's
\* drop.
SStop(w) ==
  /\ spc[w] = "stop"
  /\ stops' = [stops EXCEPT ![cur[w]] = @ + 1]
  /\ drops' = [drops EXCEPT ![cur[w]] = @ + 1]
  /\ hit' = IF fread[w] THEN hit \cup {slot} ELSE hit
  /\ jlock' = 0 /\ spc' = [spc EXCEPT ![w] = "fire"]
  /\ UNCHANGED <<lock, listed, state, everFired, cret, opc, mine, chain, word, slot, jpc, fread, cur, inJoins, missed>>

\* ---- the joiner: the target's owner, ergo_task_join ----
\* It lists itself, then clears the word, each in a hold of task_joins_mu;
\* BugJoinClearsBeforeItLists: the other order.
JList ==
  /\ jpc = (IF BugJoinClearsBeforeItLists THEN "cleared" ELSE "start") /\ jlock = 0
  /\ inJoins' = TRUE
  /\ jpc' = (IF BugJoinClearsBeforeItLists THEN "waits" ELSE "listed")
  /\ UNCHANGED <<vars0, jlock, word, slot, fread, cur, hit, missed>>

JClear ==
  /\ jpc = (IF BugJoinClearsBeforeItLists THEN "start" ELSE "listed")
  /\ (BugJoinClearsUnlocked \/ jlock = 0)
  /\ word' = FALSE
  /\ jpc' = (IF BugJoinClearsBeforeItLists THEN "cleared" ELSE "waits")
  /\ UNCHANGED <<vars0, jlock, slot, fread, cur, hit, inJoins, missed>>

\* The fiber ended (ergo_join_wait returned): the join leaves the list.
JUnlist ==
  /\ jpc = "waits" /\ (BugJoinClearsUnlocked \/ jlock = 0)
  /\ inJoins' = FALSE /\ jpc' = "unlisted"
  /\ UNCHANGED <<vars0, jlock, word, slot, fread, cur, hit, missed>>

\* ergo_join_release frees the fiber, and the next spawn takes its slot.
JRelease ==
  /\ jpc = "unlisted"
  /\ slot' = "other" /\ jpc' = "done"
  /\ UNCHANGED <<vars0, jlock, word, fread, cur, hit, inJoins, missed>>

Next ==
  \/ \E a \in A : OTakeLink(a) \/ OLink(a) \/ OTakeCancel(a) \/ OCancel(a) \/ OAfter(a)
  \/ \E w \in W : STake(w) \/ SCollect(w) \/ SFire(w) \/ SStop(w)
  \/ JList \/ JClear \/ JUnlist \/ JRelease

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

\* Every alarm names the one target: a stop reaches only its fiber, never
\* a fiber that took the slot after the target's join released it.
StopReachesOnlyItsTarget == hit \subseteq {"target"}

\* An invariant, not a liveness: a fire finds the target's fiber whenever
\* its join is not over, a join that waits included.
FireReachesUntilJoined == ~missed

=================================================================================
