------------------------------ MODULE TaskJoins ------------------------------
(*
 * NATIVERT-PER-TASK-CONTEXT-HOST-DOES-NOT-FAULT-UNDER-WORKERS-IN-A-WHOLE-
 * PACKAGE-RUN: the list of joins in flight (compiler/nativert/
 * ergo_task_fiber.c, task_joins) under the M:N scheduler's workers.
 *
 * Three actors on three workers, interleaved:
 *
 *   Joiner   ergo_task_join: push its entry (the fiber it joins) on the
 *            list, wait for that fiber's end, unlink the entry, give the
 *            fiber's slot back to the pool (sched.c, free_fiber).
 *   Stopper  task_stop_tree on another worker: walk the list and, for the
 *            joiner's entry, read the joined fiber's slot (its state, then
 *            ergo_fiber_stop).
 *   Spawner  a spawn on any worker takes a slot the pool holds again: the
 *            joined fiber's slot after its release, as a new fiber (gen).
 *
 * The list is a plain singly linked list: a push, an unlink and a walk
 * each read and write it in more than one step, so two of them at once
 * on two workers lose an entry or follow a stale link.
 *
 * Each Bug constant brings back one half of the protocol before the fix
 * (536f66166b's "one worker: a plain list"); each TaskJoinsBug*.cfg sets
 * one and the checker must find the violation:
 *   BugNoLock            no task_joins_mu: the stopper walks the list
 *                        while the joiner pushes or unlinks
 *                        (ListAccessIsExclusive).
 *   BugFreeBeforeUnlink  ergo_join frees the slot before the joiner
 *                        unlinks its entry: the stopper reads a slot a
 *                        spawn reuses (StopperReadsOnlyItsEntrysSlot).
 * The fix (TaskJoins.cfg): every push, unlink and walk under
 * task_joins_mu; ergo_join_wait, then the unlink under the lock, then
 * ergo_join_release.
 *
 * Check: bunx everystate@0.4.6 -json -config TaskJoins.cfg TaskJoins.tla
 *)
EXTENDS Naturals

CONSTANTS
  MaxGen,              \* the slot's generations: each reuse is one
  BugNoLock, BugFreeBeforeUnlink

VARIABLES
  lock,      \* who holds task_joins_mu: "none", "J" or "S"
  listed,    \* the joiner's entry is on the list
  entryGen,  \* the slot generation the entry names (its joined fiber)
  slot,      \* the slot's state: "live", "ended", "released"
  gen,       \* the slot's generation now
  jpc,       \* the joiner's program counter
  spc,       \* the stopper's program counter
  seenGen    \* the generation the stopper took from the entry

vars == <<lock, listed, entryGen, slot, gen, jpc, spc, seenGen>>

JStates == {"start", "push", "wait", "freed", "unlock_wait", "unlink", "unlinked", "done"}
SStates == {"start", "walk", "read", "unlock", "done"}

TypeOK ==
  /\ lock \in {"none", "J", "S"}
  /\ listed \in BOOLEAN
  /\ entryGen \in 0..MaxGen
  /\ slot \in {"live", "ended", "released"}
  /\ gen \in 0..MaxGen
  /\ jpc \in JStates
  /\ spc \in SStates
  /\ seenGen \in 0..MaxGen

Init ==
  /\ lock = "none"
  /\ listed = FALSE
  /\ entryGen = 0
  /\ slot = "live"
  /\ gen = 0
  /\ jpc = "start"
  /\ spc = "start"
  /\ seenGen = 0

\* Taking task_joins_mu: with BugNoLock there is no lock to wait for.
CanTake == BugNoLock \/ lock = "none"
Take(p) == lock' = IF BugNoLock THEN lock ELSE p
Give == lock' = IF BugNoLock THEN lock ELSE "none"

\* ---- the joiner ----
JTake ==
  /\ jpc = "start" /\ CanTake
  /\ Take("J") /\ jpc' = "push"
  /\ UNCHANGED <<listed, entryGen, slot, gen, spc, seenGen>>

JPush ==
  /\ jpc = "push"
  /\ listed' = TRUE /\ entryGen' = gen
  /\ Give /\ jpc' = "wait"
  /\ UNCHANGED <<slot, gen, spc, seenGen>>

\* ergo_join_wait: the joined fiber ended; with BugFreeBeforeUnlink
\* ergo_join gives its slot back here, before the unlink.
JSeeEnd ==
  /\ jpc = "wait" /\ slot = "ended"
  /\ IF BugFreeBeforeUnlink
       THEN slot' = "released" /\ jpc' = "freed"
       ELSE UNCHANGED slot /\ jpc' = "unlock_wait"
  /\ UNCHANGED <<lock, listed, entryGen, gen, spc, seenGen>>

JFreedToUnlink ==
  /\ jpc = "freed"
  /\ jpc' = "unlock_wait"
  /\ UNCHANGED <<lock, listed, entryGen, slot, gen, spc, seenGen>>

JTakeUnlink ==
  /\ jpc = "unlock_wait" /\ CanTake
  /\ Take("J") /\ jpc' = "unlink"
  /\ UNCHANGED <<listed, entryGen, slot, gen, spc, seenGen>>

JUnlink ==
  /\ jpc = "unlink"
  /\ listed' = FALSE
  /\ Give /\ jpc' = "unlinked"
  /\ UNCHANGED <<entryGen, slot, gen, spc, seenGen>>

\* ergo_join_release: the slot back to the pool, after the unlink.
JRelease ==
  /\ jpc = "unlinked"
  /\ slot' = IF BugFreeBeforeUnlink THEN slot ELSE "released"
  /\ jpc' = "done"
  /\ UNCHANGED <<lock, listed, entryGen, gen, spc, seenGen>>

\* ---- the joined fiber ends ----
FiberEnds ==
  /\ slot = "live" /\ gen = 0
  /\ slot' = "ended"
  /\ UNCHANGED <<lock, listed, entryGen, gen, jpc, spc, seenGen>>

\* ---- a spawn reuses the released slot ----
Reuse ==
  /\ slot = "released" /\ gen < MaxGen
  /\ slot' = "live" /\ gen' = gen + 1
  /\ UNCHANGED <<lock, listed, entryGen, jpc, spc, seenGen>>

\* ---- the stopper ----
STake ==
  /\ spc = "start" /\ CanTake
  /\ Take("S") /\ spc' = "walk"
  /\ UNCHANGED <<listed, entryGen, slot, gen, jpc, seenGen>>

SWalk ==
  /\ spc = "walk"
  /\ IF listed
       THEN seenGen' = entryGen /\ spc' = "read"
       ELSE UNCHANGED seenGen /\ spc' = "unlock"
  /\ UNCHANGED <<lock, listed, entryGen, slot, gen, jpc>>

\* task_stop_tree reads the joined fiber's state and stops it.
SRead ==
  /\ spc = "read"
  /\ spc' = "unlock"
  /\ UNCHANGED <<lock, listed, entryGen, slot, gen, jpc, seenGen>>

SGive ==
  /\ spc = "unlock"
  /\ Give /\ spc' = "done"
  /\ UNCHANGED <<listed, entryGen, slot, gen, jpc, seenGen>>

Next ==
  \/ JTake \/ JPush \/ JSeeEnd \/ JFreedToUnlink \/ JTakeUnlink \/ JUnlink \/ JRelease
  \/ FiberEnds \/ Reuse
  \/ STake \/ SWalk \/ SRead \/ SGive

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

\* A push or unlink (the joiner) and a walk (the stopper) never touch the
\* list at once.
ListAccessIsExclusive ==
  ~(jpc \in {"push", "unlink"} /\ spc \in {"walk", "read"})

\* When the stopper reads the joined fiber's slot, it is the fiber its
\* entry named, not released and not reused by a spawn since.
StopperReadsOnlyItsEntrysSlot ==
  spc = "read" => (slot # "released" /\ gen = seenGen)

=================================================================================
