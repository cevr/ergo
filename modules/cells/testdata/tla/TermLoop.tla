------------------------------- MODULE TermLoop -------------------------------
(*
 * The event loop of the pure-Ergo terminal host (modules/cells/host over
 * modules/cells/session, std/term's Poller and compiler/nativert's
 * ergo_term_poll / ergo_term_wake; design:
 * tmp/orchestrate/wf10/roadmap/W1214D/NATIVE-HOSTS/design.md, section d.3),
 * as the units behind the spec unit build it. Every action is one atomic
 * step of one actor.
 *
 * Actors: the peer terminal (stdin chunks: KeyQ, and the arrow ESC [ A split
 * across two read() calls), the kernel (SIGWINCH through signalfd4: a new
 * PTY size and a pending bit), background fibers (a ui.Load completion is
 * posted, then eventfd2 is written: Wake()), the owner (Stop() of the UI
 * fiber) and a supervised child (a defect), and the UI fiber itself: open
 * the ScreenSession, loop (close, apply a completion, apply a resize,
 * decode a key, or park in ppoll), and close the session masked.
 *
 * The 25 ms lone-ESC deadline (no Kitty keyboard mode) is the abstract
 * action PollWakeByEscDeadline: the model has no clock, and no law waits
 * wall time.
 *
 * Each Bug constant brings back one error the host must not make; each
 * TermLoopBug*.cfg sets one and the checker must find the violation:
 *   BugLostWake        the loop drains eventfd and parks in one step, without
 *                      re-checking the posted completions after the drain.
 *   BugStaleWinch      the loop reads the PTY size before it clears the
 *                      SIGWINCH pending bit, so a second resize between the
 *                      two is lost.
 *   BugUnrestoredExit  a child's defect ends the UI fiber without running
 *                      ScreenSession.Close.
 *   BugSplitEsc        a lone ESC at the end of the buffer is read as Escape
 *                      at once, so an arrow split across two reads becomes
 *                      Escape and "[A".
 *
 * Check: bunx everystate@0.4.6 -json -config TermLoop.cfg TermLoop.tla
 *)
EXTENDS Naturals, Sequences

CONSTANTS
  Sizes,             \* abstract terminal geometries
  MaxEvents,         \* bound on posted completions, resizes and keys sent
  BugLostWake, BugStaleWinch, BugUnrestoredExit, BugSplitEsc

Phases == {"Init", "Open", "Resizing", "Parking", "Polling", "Closing", "Exited"}
Modes == {"Kitty", "Paste", "Mouse", "CursorHidden", "Alt"}
Bytes == {"Esc", "BracketA", "KeyQ"}
Keys == {"Escape", "ArrowUp", "KeyQ", "Other"}
\* The order ScreenSession.Open pushes the modes (after raw termios).
FullModes == <<"Kitty", "Paste", "Mouse", "CursorHidden", "Alt">>
LegacyModes == <<"Paste", "Mouse", "CursorHidden", "Alt">>
MinSize == CHOOSE s \in Sizes : \A t \in Sizes : s <= t

VARIABLES
  phase,         \* the UI fiber's place in its loop
  rawDepth,      \* raw termios entries not yet restored
  modes,         \* the screen modes pushed and not popped, in push order
  teardowns,     \* times the session's teardown ran (Close is idempotent)
  inBuf,         \* unread stdin bytes (runtime in.buf)
  escArmed,      \* the lone-ESC deadline is armed
  deadlineFired, \* the lone-ESC deadline fired at least once
  emitted,       \* keys decoded and handed to the UI driver
  keysSent,      \* keys the peer started to send (bound)
  ttySize,       \* the kernel's PTY size
  winchPending,  \* signalfd4 has an unread SIGWINCH
  resizes,       \* resizes the kernel made (bound)
  readSize,      \* the size read by a resize in progress
  gridSize,      \* the size cells/host.Host last applied
  posted,        \* async completions posted (ui.Load, actor replies)
  wakeFD,        \* the eventfd2 counter is above zero
  applied,       \* completions the loop applied
  stopReq,       \* Stop() of the UI fiber was asked
  masked,        \* the teardown runs masked (runtime.md I2)
  childDefected  \* a supervised child ended with a defect

vars == <<phase, rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
          emitted, keysSent, ttySize, winchPending, resizes, readSize,
          gridSize, posted, wakeFD, applied, stopReq, masked, childDefected>>

Range(s) == {s[i] : i \in 1..Len(s)}
Live == phase \notin {"Init", "Exited"}
Ending == stopReq \/ childDefected
Last(s) == s[Len(s)]
\* The buffer ends in an ESC that may start a sequence.
TrailingEsc == inBuf # <<>> /\ Last(inBuf) = "Esc"

TypeOK ==
  /\ phase \in Phases
  /\ rawDepth \in 0..2
  /\ modes \in Seq(Modes) /\ Len(modes) <= 5
  /\ teardowns \in 0..1
  /\ inBuf \in Seq(Bytes) /\ Len(inBuf) <= 2 * MaxEvents
  /\ escArmed \in BOOLEAN /\ deadlineFired \in BOOLEAN
  /\ emitted \in Seq(Keys) /\ Len(emitted) <= 2 * MaxEvents
  /\ keysSent \in 0..MaxEvents
  /\ ttySize \in Sizes /\ gridSize \in Sizes /\ readSize \in Sizes
  /\ winchPending \in BOOLEAN
  /\ resizes \in 0..MaxEvents
  /\ posted \in 0..MaxEvents /\ applied \in 0..MaxEvents /\ applied <= posted
  /\ wakeFD \in BOOLEAN
  /\ stopReq \in BOOLEAN /\ masked \in BOOLEAN /\ childDefected \in BOOLEAN

Init ==
  /\ phase = "Init"
  /\ rawDepth = 0 /\ modes = <<>> /\ teardowns = 0
  /\ inBuf = <<>> /\ escArmed = FALSE /\ deadlineFired = FALSE
  /\ emitted = <<>> /\ keysSent = 0
  /\ ttySize = MinSize /\ winchPending = FALSE /\ resizes = 0
  /\ readSize = MinSize /\ gridSize = MinSize
  /\ posted = 0 /\ wakeFD = FALSE /\ applied = 0
  /\ stopReq = FALSE /\ masked = FALSE /\ childDefected = FALSE

\* ---- The UI fiber ----

OpenSession ==
  /\ phase = "Init"
  /\ phase' = "Open"
  /\ rawDepth' = 1
  /\ modes' \in {FullModes, LegacyModes}   \* a peer with or without Kitty keys
  /\ UNCHANGED <<teardowns, inBuf, escArmed, deadlineFired, emitted, keysSent,
                 ttySize, winchPending, resizes, readSize, gridSize, posted,
                 wakeFD, applied, stopReq, masked, childDefected>>

\* A stop or a child's defect: the loop begins the masked teardown.
BeginClose ==
  /\ phase = "Open" /\ Ending /\ ~masked
  /\ IF BugUnrestoredExit /\ childDefected
       THEN /\ phase' = "Exited" /\ UNCHANGED masked
       ELSE /\ phase' = "Closing" /\ masked' = TRUE
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, winchPending, resizes, readSize,
                 gridSize, posted, wakeFD, applied, stopReq, childDefected>>

ApplyCompletion ==
  /\ phase = "Open" /\ ~Ending /\ posted > applied
  /\ applied' = applied + 1
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, inBuf, escArmed,
                 deadlineFired, emitted, keysSent, ttySize, winchPending,
                 resizes, readSize, gridSize, posted, wakeFD, stopReq, masked,
                 childDefected>>

\* First half of a resize: clear the pending bit, then read the size (right),
\* or read the size, then clear the bit (BugStaleWinch).
WinchStart ==
  /\ phase = "Open" /\ ~Ending /\ posted = applied /\ winchPending
  /\ phase' = "Resizing"
  /\ IF BugStaleWinch
       THEN /\ readSize' = ttySize /\ UNCHANGED winchPending
       ELSE /\ winchPending' = FALSE /\ UNCHANGED readSize
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, resizes, gridSize, posted, wakeFD,
                 applied, stopReq, masked, childDefected>>

WinchApply ==
  /\ phase = "Resizing"
  /\ phase' = "Open"
  /\ IF BugStaleWinch
       THEN /\ winchPending' = FALSE /\ gridSize' = readSize
       ELSE /\ gridSize' = ttySize /\ UNCHANGED winchPending
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, resizes, readSize, posted, wakeFD,
                 applied, stopReq, masked, childDefected>>

Emit(k, n) ==
  /\ emitted' = Append(emitted, k)
  /\ inBuf' = SubSeq(inBuf, n + 1, Len(inBuf))
  /\ escArmed' = FALSE

\* Decode one whole key from the front of the buffer.
Decode ==
  /\ phase = "Open" /\ ~Ending /\ posted = applied /\ ~winchPending
  /\ inBuf # <<>>
  /\ \/ /\ inBuf[1] = "KeyQ" /\ Emit("KeyQ", 1)
     \/ /\ inBuf[1] = "BracketA" /\ Emit("Other", 1)
     \/ /\ inBuf[1] = "Esc" /\ Len(inBuf) >= 2 /\ inBuf[2] = "BracketA"
        /\ Emit("ArrowUp", 2)
     \/ /\ BugSplitEsc /\ inBuf = <<"Esc">> /\ Emit("Escape", 1)
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, deadlineFired, keysSent,
                 ttySize, winchPending, resizes, readSize, gridSize, posted,
                 wakeFD, applied, stopReq, masked, childDefected>>

\* Nothing whole to do: go to park. A lone ESC with no Kitty keys arms the
\* 25 ms deadline; with Kitty keys a lone ESC byte only starts a sequence.
GoPark ==
  /\ phase = "Open" /\ ~Ending /\ posted = applied /\ ~winchPending
  /\ (inBuf = <<>> \/ (inBuf = <<"Esc">> /\ ~BugSplitEsc))
  /\ phase' = "Parking"
  /\ escArmed' = (inBuf = <<"Esc">> /\ "Kitty" \notin Range(modes))
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, deadlineFired, emitted,
                 keysSent, ttySize, winchPending, resizes, readSize, gridSize,
                 posted, wakeFD, applied, stopReq, masked, childDefected>>

\* Drain eventfd. Right: a drained wake sends the loop back to re-check the
\* posted completions; it parks only on an empty eventfd. BugLostWake: drain
\* and park in one step.
Park ==
  /\ phase = "Parking"
  /\ IF BugLostWake
       THEN /\ phase' = "Polling" /\ wakeFD' = FALSE
       ELSE IF wakeFD
         THEN /\ phase' = "Open" /\ wakeFD' = FALSE
         ELSE /\ phase' = "Polling" /\ UNCHANGED wakeFD
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, winchPending, resizes, readSize,
                 gridSize, posted, applied, stopReq, masked, childDefected>>

Wake ==
  /\ phase' = "Open"
  /\ UNCHANGED <<rawDepth, modes, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, winchPending, resizes, readSize,
                 gridSize, posted, wakeFD, applied, stopReq, masked,
                 childDefected>>

PollWakeByInput == phase = "Polling" /\ inBuf \notin {<<>>, <<"Esc">>} /\ Wake
PollWakeByWinch == phase = "Polling" /\ winchPending /\ Wake
PollWakeByEventFD == phase = "Polling" /\ wakeFD /\ Wake
PollInterruptByStop == phase = "Polling" /\ Ending /\ Wake

\* The armed deadline passes with the buffer still a lone ESC: Escape.
PollWakeByEscDeadline ==
  /\ phase = "Polling" /\ escArmed /\ inBuf = <<"Esc">>
  /\ phase' = "Open"
  /\ Emit("Escape", 1)
  /\ deadlineFired' = TRUE
  /\ UNCHANGED <<rawDepth, modes, teardowns, keysSent, ttySize, winchPending,
                 resizes, readSize, gridSize, posted, wakeFD, applied, stopReq,
                 masked, childDefected>>

\* Masked teardown: pop the modes last-pushed first, then restore termios.
CloseStep ==
  /\ phase = "Closing" /\ modes # <<>>
  /\ modes' = SubSeq(modes, 1, Len(modes) - 1)
  /\ UNCHANGED <<phase, rawDepth, teardowns, inBuf, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, winchPending, resizes, readSize,
                 gridSize, posted, wakeFD, applied, stopReq, masked,
                 childDefected>>

FinishClose ==
  /\ phase = "Closing" /\ modes = <<>>
  /\ phase' = "Exited" /\ rawDepth' = rawDepth - 1
  /\ teardowns' = teardowns + 1
  /\ UNCHANGED <<modes, inBuf, escArmed, deadlineFired, emitted, keysSent,
                 ttySize, winchPending, resizes, readSize, gridSize, posted,
                 wakeFD, applied, stopReq, masked, childDefected>>

\* ---- The environment ----

\* The peer starts a key only after the last one is whole: an ESC that starts
\* an arrow (its "[A" comes in a second read()), or q. A lone ESC that no
\* "[A" follows is the Escape key.
StdinArriveEsc ==
  /\ Live /\ keysSent < MaxEvents /\ ~TrailingEsc
  /\ inBuf' = Append(inBuf, "Esc") /\ keysSent' = keysSent + 1
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, escArmed, deadlineFired,
                 emitted, ttySize, winchPending, resizes, readSize, gridSize,
                 posted, wakeFD, applied, stopReq, masked, childDefected>>

StdinArriveKeyQ ==
  /\ Live /\ keysSent < MaxEvents /\ ~TrailingEsc
  /\ inBuf' = Append(inBuf, "KeyQ") /\ keysSent' = keysSent + 1
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, escArmed, deadlineFired,
                 emitted, ttySize, winchPending, resizes, readSize, gridSize,
                 posted, wakeFD, applied, stopReq, masked, childDefected>>

StdinArriveBracketA ==
  /\ Live /\ TrailingEsc
  /\ inBuf' = Append(inBuf, "BracketA")
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, escArmed, deadlineFired,
                 emitted, keysSent, ttySize, winchPending, resizes, readSize,
                 gridSize, posted, wakeFD, applied, stopReq, masked,
                 childDefected>>

AsyncPostAndWake ==
  /\ Live /\ posted < MaxEvents
  /\ posted' = posted + 1 /\ wakeFD' = TRUE
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, inBuf, escArmed,
                 deadlineFired, emitted, keysSent, ttySize, winchPending,
                 resizes, readSize, gridSize, applied, stopReq, masked,
                 childDefected>>

KernelResize(s) ==
  /\ Live /\ resizes < MaxEvents /\ s # ttySize
  /\ ttySize' = s /\ winchPending' = TRUE /\ resizes' = resizes + 1
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, inBuf, escArmed,
                 deadlineFired, emitted, keysSent, readSize, gridSize, posted,
                 wakeFD, applied, stopReq, masked, childDefected>>

RequestStop ==
  /\ phase # "Exited" /\ ~stopReq
  /\ stopReq' = TRUE
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, inBuf, escArmed,
                 deadlineFired, emitted, keysSent, ttySize, winchPending,
                 resizes, readSize, gridSize, posted, wakeFD, applied, masked,
                 childDefected>>

TriggerChildDefect ==
  /\ Live /\ ~childDefected
  /\ childDefected' = TRUE
  /\ UNCHANGED <<phase, rawDepth, modes, teardowns, inBuf, escArmed,
                 deadlineFired, emitted, keysSent, ttySize, winchPending,
                 resizes, readSize, gridSize, posted, wakeFD, applied, stopReq,
                 masked>>

Next ==
  \/ OpenSession \/ BeginClose \/ ApplyCompletion \/ WinchStart \/ WinchApply
  \/ Decode \/ GoPark \/ Park
  \/ PollWakeByInput \/ PollWakeByWinch \/ PollWakeByEventFD
  \/ PollInterruptByStop \/ PollWakeByEscDeadline
  \/ CloseStep \/ FinishClose
  \/ StdinArriveEsc \/ StdinArriveKeyQ \/ StdinArriveBracketA
  \/ AsyncPostAndWake \/ \E s \in Sizes : KernelResize(s)
  \/ RequestStop \/ TriggerChildDefect

Spec == Init /\ [][Next]_vars

\* ---- Invariants ----

\* An exited session left raw termios and every screen mode, by one teardown.
EveryExitedSessionRestoresAllModesOnce ==
  phase = "Exited" => (rawDepth = 0 /\ modes = <<>> /\ teardowns = 1)

\* The loop never parks in ppoll with an unapplied completion and an empty
\* eventfd.
NoLostAsyncWake ==
  ~(phase = "Polling" /\ posted > applied /\ ~wakeFD)

\* The loop never parks with no SIGWINCH pending and a stale grid.
SettledGridMatchesLatestWinch ==
  (phase = "Polling" /\ ~winchPending) => gridSize = ttySize

\* Escape is decoded only after the lone-ESC deadline fired, so an arrow split
\* across two reads with no deadline between them is ArrowUp, never Escape.
SplitArrowNeverEmitsSpuriousEscape ==
  ("Escape" \in Range(emitted)) => deadlineFired

\* A stop cannot cut the teardown: it runs masked.
CloseRunsMasked ==
  phase = "Closing" => masked

=============================================================================
