------------------------------ MODULE TaskStopTree ------------------------------
(*
 * NB2-NATIVERT-A-STOP-OF-A-TASK-REACHES-THE-TASKS-IT-STARTED: the start
 * tree of compiler/nativert/ergo_task_fiber.c (TaskNode, task_node_link,
 * task_node_start, task_node_end, task_stop_tree_locked) under the M:N
 * scheduler's workers, after runtime/rt/task.go (init :96 :106,
 * interrupt :285, finish).
 *
 * Four actors on their own workers, interleaved:
 *
 *   T  the task that is stopped. It starts C: links C's node under its
 *      own (task_node_link), then spawns C's fiber. T may be masked when
 *      it starts C (an exit action or a Ref's Update: tMasked).
 *   C  T's child: its first step names its fiber in its node and takes a
 *      stop owed to it (task_node_start); while not stopped it takes body
 *      steps, may start G as T started it, and ends (task_node_end:
 *      unlink, hand G up to T, stopping G if T's stop was taken).
 *   G  C's child, started unmasked: first step, body steps, end.
 *   S  the stopper on another worker: Task.Stop of T (task_stop_tree):
 *      sets T's stop and walks the nodes below T.
 *
 * Every section the C code runs under task_joins_mu (a link, a first
 * step, an end, the whole walk) is one step here: the lock makes each
 * atomic against the others, and nothing else touches a node. A body
 * step is an interruption point: a fiber whose stop is set unwinds there
 * and takes no further body step.
 *
 * Each Bug constant brings back one mutant of the ledger
 * (compiler/nativert/testdata/mutants.json); each TaskStopTreeBug*.cfg
 * sets one and the checker must find the violation:
 *   BugNoKidsWalk      nativert-stop-walks-only-joins: the walk does not
 *                      go below T (NoBodyStepAfterStop).
 *   BugNoOwedAtLink    nativert-child-of-a-stopped-starter-is-not-born-
 *                      stopped: a child linked after T's stop is owed
 *                      nothing (NoBodyStepAfterStop).
 *   BugShieldIgnored   nativert-shielded-child-is-stopped: a child
 *                      started masked is not shielded
 *                      (ShieldedChildIsNeverStoppedByTheWalk).
 *   BugNoHandUp        nativert-ended-task-drops-its-children: an ending
 *                      task drops its children from the tree
 *                      (OrphanGoesUpToItsStartersStarter).
 *   BugLinkAfterSpawn  the node linked after the fiber was spawned (no
 *                      C row: a race no deterministic law draws): the
 *                      child runs before the walk can see it
 *                      (NoBodyStepAfterStop), or ends before its link
 *                      (NoNodeReadAfterItsEnd).
 *
 * Check: bunx everystate@0.4.6 -json -config TaskStopTree.cfg TaskStopTree.tla
 *)
EXTENDS Naturals

CONSTANTS
  MaxSteps,
  BugNoKidsWalk, BugNoOwedAtLink, BugShieldIgnored, BugNoHandUp, BugLinkAfterSpawn

VARIABLES
  tMasked,   \* T is masked when it starts C (a choice at the start)
  tStop,     \* T's stop was taken (S's walk ran)
  c,         \* C's node and fiber: a record
  g,         \* G's node and fiber
  gUp,       \* the node G is linked under: "C", "T" or "none"
  sDone,     \* S has stopped T
  bad,       \* a body below T stepped after T's stop while reachable
  freedRead  \* a link or walk touched a node after its end

vars == <<tMasked, tStop, c, g, gUp, sDone, bad, freedRead>>

\* linked: in the tree; spawned: its fiber exists; started: its first
\* step ran (node.fiber set); ended: task_node_end ran (record freed);
\* fiber: node.fiber; owed, shield: the node's words; stop: the fiber's
\* stop; masked: the starter was masked at the start (the shield it is
\* owed); steps: body steps taken.
Node == [linked: BOOLEAN, spawned: BOOLEAN, started: BOOLEAN, ended: BOOLEAN,
         owed: BOOLEAN, shield: BOOLEAN, stop: BOOLEAN, masked: BOOLEAN,
         steps: 0..MaxSteps]

Fresh == [linked |-> FALSE, spawned |-> FALSE, started |-> FALSE, ended |-> FALSE,
          owed |-> FALSE, shield |-> FALSE, stop |-> FALSE, masked |-> FALSE,
          steps |-> 0]

TypeOK ==
  /\ tMasked \in BOOLEAN /\ tStop \in BOOLEAN /\ sDone \in BOOLEAN
  /\ c \in Node /\ g \in Node /\ gUp \in {"C", "T", "none"}
  /\ bad \in BOOLEAN /\ freedRead \in BOOLEAN

Init ==
  /\ tMasked \in BOOLEAN
  /\ tStop = FALSE /\ sDone = FALSE
  /\ c = Fresh /\ g = Fresh /\ gUp = "none"
  /\ bad = FALSE /\ freedRead = FALSE

\* The walk reaches n (task_stop_node_locked): a started node's fiber is
\* stopped, one not started yet is owed the stop.
Reach(n) == IF n.started THEN [n EXCEPT !.stop = TRUE] ELSE [n EXCEPT !.owed = TRUE]

\* A node in the tree whose record is live.
Live(n) == n.linked /\ ~n.ended

\* ---- T starts C ----
\* task_node_link: before the spawn (after it, with BugLinkAfterSpawn).
TLink ==
  /\ ~c.linked
  /\ BugLinkAfterSpawn = c.spawned
  /\ LET sh == tMasked /\ ~BugShieldIgnored IN
     c' = [c EXCEPT !.linked = ~c.ended, !.shield = sh, !.masked = tMasked,
                    !.owed = c.owed \/ (~sh /\ tStop /\ ~BugNoOwedAtLink)]
  /\ freedRead' = (freedRead \/ c.ended)
  /\ UNCHANGED <<tMasked, tStop, g, gUp, sDone, bad>>

TSpawn ==
  /\ ~c.spawned
  /\ BugLinkAfterSpawn # c.linked
  /\ c' = [c EXCEPT !.spawned = TRUE]
  /\ UNCHANGED <<tMasked, tStop, g, gUp, sDone, bad, freedRead>>

\* ---- a child's first step, body steps (start(X) for C or G) ----
CStart ==
  /\ c.spawned /\ ~c.started
  /\ c' = [c EXCEPT !.started = TRUE, !.stop = c.stop \/ c.owed]
  /\ UNCHANGED <<tMasked, tStop, g, gUp, sDone, bad, freedRead>>

\* C is reachable from T's walk unless shielded.
CReach == ~c.masked
GReach == (gUp = "T" /\ ~g.masked) \/ (gUp = "C" /\ CReach)

CStep ==
  /\ c.started /\ ~c.ended /\ ~c.stop /\ c.steps < MaxSteps
  /\ c' = [c EXCEPT !.steps = c.steps + 1]
  /\ bad' = (bad \/ (tStop /\ CReach))
  /\ UNCHANGED <<tMasked, tStop, g, gUp, sDone, freedRead>>

\* C starts G (unmasked): link then spawn, as T starts C.
CLinkG ==
  /\ c.started /\ ~c.ended /\ ~c.stop /\ ~g.linked /\ ~g.spawned
  /\ g' = [g EXCEPT !.linked = TRUE, !.owed = (c.stop /\ ~BugNoOwedAtLink)]
  /\ gUp' = "C"
  /\ UNCHANGED <<tMasked, tStop, c, sDone, bad, freedRead>>

CSpawnG ==
  /\ c.started /\ ~c.ended /\ g.linked /\ ~g.spawned
  /\ g' = [g EXCEPT !.spawned = TRUE]
  /\ UNCHANGED <<tMasked, tStop, c, gUp, sDone, bad, freedRead>>

GStart ==
  /\ g.spawned /\ ~g.started
  /\ g' = [g EXCEPT !.started = TRUE, !.stop = g.stop \/ g.owed]
  /\ UNCHANGED <<tMasked, tStop, c, gUp, sDone, bad, freedRead>>

GStep ==
  /\ g.started /\ ~g.ended /\ ~g.stop /\ g.steps < MaxSteps
  /\ g' = [g EXCEPT !.steps = g.steps + 1]
  /\ bad' = (bad \/ (tStop /\ GReach))
  /\ UNCHANGED <<tMasked, tStop, c, gUp, sDone, freedRead>>

\* task_node_end of C: unlink, hand G up to T (stopped when T's stop
\* was taken and G is not shielded), the record freed. C ends only
\* after G was spawned or never linked (a spawn finishes in one turn).
CEnd ==
  /\ c.started /\ ~c.ended /\ (g.spawned \/ ~g.linked)
  /\ c' = [c EXCEPT !.ended = TRUE, !.linked = FALSE]
  /\ IF Live(g) /\ gUp = "C"
       THEN /\ gUp' = IF BugNoHandUp THEN "none" ELSE "T"
            /\ g' = IF ~BugNoHandUp /\ tStop THEN Reach(g) ELSE g
       ELSE UNCHANGED <<g, gUp>>
  /\ UNCHANGED <<tMasked, tStop, sDone, bad, freedRead>>

GEnd ==
  /\ g.started /\ ~g.ended
  /\ g' = [g EXCEPT !.ended = TRUE, !.linked = FALSE]
  /\ gUp' = "none"
  /\ UNCHANGED <<tMasked, tStop, c, sDone, bad, freedRead>>

\* ---- S stops T: the whole walk under the lock ----
SStop ==
  /\ ~sDone
  /\ sDone' = TRUE /\ tStop' = TRUE
  /\ LET walkC == ~BugNoKidsWalk /\ Live(c) /\ ~c.shield
          walkG == ~BugNoKidsWalk /\ Live(g) /\ ~g.shield
                   /\ (gUp = "T" \/ (gUp = "C" /\ walkC))
     IN /\ c' = IF walkC THEN Reach(c) ELSE c
        /\ g' = IF walkG THEN Reach(g) ELSE g
  /\ UNCHANGED <<tMasked, gUp, bad, freedRead>>

Next ==
  \/ TLink \/ TSpawn \/ CStart \/ CStep \/ CLinkG \/ CSpawnG \/ CEnd
  \/ GStart \/ GStep \/ GEnd \/ SStop

Spec == Init /\ [][Next]_vars

---------------------------------------------------------------------------------
\* Safety.

\* No task below T that T's stop can reach takes a body step after the
\* stop was taken (an owed stop is taken at its first step; a child
\* linked after the stop is owed it at its link: born stopped).
NoBodyStepAfterStop == ~bad

\* A child started while T was masked is never stopped or owed a stop
\* by the walk from T, nor is a task below it while it is there.
ShieldedChildIsNeverStoppedByTheWalk ==
  /\ c.masked => (~c.stop /\ ~c.owed)
  /\ (c.masked /\ gUp = "C") => (~g.stop /\ ~g.owed)

\* G, still running when C ended, is linked under T: not lost; and once
\* T's stop was taken it is stopped or owed it.
OrphanGoesUpToItsStartersStarter ==
  /\ (c.ended /\ Live(g)) => gUp = "T"
  /\ (c.ended /\ Live(g) /\ tStop) => (g.stop \/ g.owed)

\* No link or walk touches a node whose task ended (its record freed):
\* the walk reads only linked nodes, and an end unlinks before the free.
NoNodeReadAfterItsEnd == ~freedRead

=================================================================================
