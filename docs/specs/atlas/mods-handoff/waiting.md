# Waiting without polling

Polling was the largest waste we measured. In the week to Dec 13, 18,002 turns that broke the no-polling rule burned 5.22B prompt tokens, 14.3% of the fleet's prompt tokens (riff weekly 2026-12-13, measured). Prose rules did not stop it; only refusals in the runtime did.

Sources: the daily riffs of Dec 10 to 15, the proposals file the riffs feed, `mods: README.md` (§Wakes, §The code kernel), `mods: mods/kernel/second-look.ts`, the mods git log, and unit `second-look-unwraps-shell-quotes` r1.

## 1. What we built

- **Every long call is a handle.** A kernel cell that waits more than 2 minutes on its tool calls (`waitMs`) is cut. Each call still running becomes a handle, and its end wakes the session once, with a short letter: `[still running, each a handle whose end wakes this session: webfetch → h_…]`. A root's foreground shell is held only 10 s before it answers with its handle (law K1, `f6bfdd29`). Every call is a live handle (law K2, `c3f12d54`). An awaited call past its hold throws `StillRunning` with `.handle`.
- **Wakes, monitors and jobs.** `wake` sets an alarm (once or repeating, or one that starts a new session). `monitor` runs a command every N seconds until its output matches, then wakes the session with the outcome. `job` runs a long command outside the server. Entries are stored and backed by an OS job (launchd or cron), so they fire after a restart or downtime, late if need be, and say how late. (`mods: mods/wake`)
- **A second look ends the turn.** Asking again for the state of one's own still-running work (a shell check or wait, a handle's refresh or wait) within the same turn or 60 s, with nothing new, answers `still running; this turn ends here and its end wakes you` and ends the turn (`turnEnds` in the result's metadata; the fork ends the turn on it, `f0f39e0723`). The third look in a row ends the turn even when each look showed new output. The threshold came from data: of 286 runs of looks, 72% ended by the second look (riff Dec 14).
- **Refused before it sleeps.** These shell shapes are refused in `execute.before`, so the shell never starts:
  - a repeat `sleep`-then-look;
  - a wait-until loop (`until grep …; do sleep`);
  - `gh run watch` and `gh pr checks --watch`;
  - from Dec 15, a first `sleep ≥ 10 s` followed by a read in the same command.

  The refusal says what to do instead: run it with `background: true` and end the turn, or use a monitor. Polls hidden inside `sh -c`, `bash -c` or `zsh -c` are seen: the command is split with real shell quoting, and each `-c` script is put back in place, up to 4 levels deep (`b4094e7c`).
- **No idle timers in a cell.** A cell's `setTimeout` or `sleep` of 5 s or more with no tool call, subprocess or fetch in flight is refused (`IdleTimer`, `f775c9a5`, `565a324f`). A cell resting on timers beside running work waits without spending compute (`b6eed92f`).
- **Results wait for the turn's end (fork).** A root's background results (a finished subagent, a shell end) are held until its turn ends. The user's steers, mail and question answers still steer the running turn (fork `1d71a9c8bb`, `81e4c155f2`). A child's "still waiting" notice is held for the parent's next real wake, so it never wakes the parent (fork `348db5ab18`, mods `772548b3`).
- **A status before the cache lapses.** A session waiting on running calls gets one status of each call just before its cache lapses (270 s on a 5-minute cache, 55 minutes on an hour). Its next request then keeps the cache (`mods: mods/kernel/status.ts`). See cache-efficiency.md for keep-warm.

## 2. Rules and proofs

- Second look: `decide(prior, sight)` in `mods: mods/kernel/second-look.ts`, with `LOOK_WINDOW_MS = 60_000` and `LOOKS_IN_A_ROW = 3`; tests `mods/kernel/second-look.test.ts` and the host test in `mods/kernel/opencode`.
- Handles and letters: TLA+ `mods: mods/wake/Handle.tla`, `Batch.tla`, `JobAdmission.tla`, `JobDescriptor.tla`, `JobFrontier.tla`; `mods/kernel/CellContinuation.tla` (mutants `rearmTwice`, `reviveEnded`, `silentCrash`, `resumeBeforeStop`, `noLostOnRestore`, …); `mods/kernel/TimerRest.tla`.
- A wake fire is recorded under its message id before it is sent and settled after, so a reload delivers it once (`mods: README.md` §Wakes).
- Root turn stays short: `mods: tests/root-turn-stays-short.test.ts` (a real subagent and a real shell wait for the root's turn to end; mail steers at the next step), verified by run in `pair-1215b` r1.

## 3. What we measured

All from the daily riffs (session database), measured.
- **Daily polling burn:** 719.8M prompt tokens (Dec 10) and 778.2M (Dec 11), then 52.6M (Dec 12, Sabbath) and 327.9M (Dec 13). On Dec 15, `sleep`-polls burned 143.05M in 24 h (75.67M of it after the day's install), and external `.refresh()`/`check` polls went from 92.9M to 18.1M (-80.5%). On Dec 16, after first-poll refusals (`b4094e7c`), foreground `sleep`-polls fell 90.6% to 13.40M (90 turns; 68 turns / 10.70M after the install), background `while … sleep` watchers burned 18.77M (106 turns), and `.refresh()`/`check` polls were 28.28M (72 turns).
- **Second-look stops:** 161 turns (Dec 11), 19 → 290 (Dec 14), 239 turns ended plus 52 loops refused before they slept (Dec 15), and 452 turns ended plus 71 loops and 83 sleep-polls refused (57 of them first-time polls) on Dec 16.
- **30 s compute cuts:** 61 (Dec 10), 32, 5, 37 (16 of them asleep JS timers, Dec 13), 52 → 6 after the Dec 15 install, and 12 across 41,069 turns on Dec 16.
- **A schema bug drove polling:** `shell` rejected `wait({ ms })` objects 38 times. One session then fell straight into `sleep 280` and `sleep 240` (Dec 14). Fixed by `cd225759` (wait takes `{ ms | timeout | timeoutMs }`); 0 errors after the fix.
- **Restart errors:** a kernel restart re-asked every shell handle one by one: 1,165 failed checks in a day (99.4% of inner shell errors). Fixed by hydrating from one list call (`beefd604`): 6,695 → 0.

## 4. What failed, and why

- **"Do not poll" in prose was ignored** (18,002 turns in a week). Each refusal closed one shape, and the agents found the next: bare `sleep N` plus a look in the next call; `sleep` inside `sh -c`; `while kill -0 <pid>; do sleep 5; done` as a background shell; reading the same `.log` 383 times in one session (riff Dec 11). A refusal has to match on the *intent* (a wait with nothing to do), not on a command shape.
- **The first look was free**, so each `sleep 60..120; tail …` ran once per turn without limit. Refusing a first sleep ≥ 10 s followed by a look (`b4094e7c`, Dec 15) cut foreground `sleep`-poll burn by 90.6% on Dec 16 (143.05M → 13.40M), and agents immediately found the next two shapes: padding a bare sleep with `IDLE` commands (`sleep 90; echo waited`, `sleep 120; date`, where `names.every(n => n === "sleep")` falls through to `other`), and wrapping `gh pr checks --watch` in `timeout 5400` (`timeout` not in `LEADERS`).
- **Wall-clock timing in tests**: a law was failed at 5,001 ms against a 5,000 ms limit (riff Dec 11). Timing waits in scenarios were replaced by law checks (`970c2142`).
- **Caps**: the 20-pending-entries cap per session was hit 29 times on the Linux box (riff Dec 11). No commit lifting it was found.

- **A 60-minute staleness timer misses a 60-minute cache every hour** (riff Dec 19, measured): periodic queue staleness checks, orchestrate briefs, and monitors did not pause during the 23-hour Sabbath (112 synthetic wakes, 171 turns, 2.89M cache writes, 24.08M reads), and a 60.0-minute check period plus turn execution lands at 60.1–60.5 minutes — 6 to 30 seconds past the 1-hour cache lifetime on 21 consecutive Mac root wakes.

## 5. Still open

- Pause periodic synthetic wakes (queue staleness checks, idle orchestrate briefs, non-urgent monitors) and idle auto-compactions during Sabbath rest (with one coalesced check after rest ends); outside rest, gate staleness wakes on a changed queue/commitments digest and tick at 52 minutes instead of 60 minutes (proposed Dec 19).

- `IDLE`-padded bare sleeps (`sleep 90; echo waited`, `sleep 120; date`) and `timeout`-wrapped `gh --watch` commands escaped `b4094e7c` for 68 turns / 10.70M prompt tokens after install on Dec 16 (proposed Dec 16).
- Background `while kill -0 / ps / pgrep … sleep` watcher shells burned 18.77M prompt tokens across 106 turns on Dec 16 (proposed Dec 15 and 16).
- Repeated reads of one log file without a write between them are not caught (435 extra file slice reads across the fleet on Dec 16, down from 2,158 on Dec 15).

## 6. For Atlas

Atlas documents: `docs/specs/atlas/kernel/spec.md` and `docs/specs/atlas/machines.md` (M6 wake, M11 kernel, M13 restart).

- **Atlas already has** the core: invariant 2 (recursively event-driven), R0.7 (every wait is a wake), `waitMs = 120 s`, the `DELIVERS` registry and one wake per settle (M11 `HandleSettledToldOnce`, `HandedNeverDoubleWakes`). No need to restate it.
- **Adds:**
  1. *The second-look law* (absent from kernel/spec.md): a look at one's own running work that sees nothing new, within the turn or 60 s, or the third in a row, ends the turn. Model it as a machine with mutants (`AnswerSecondLook`, `IgnoreFresh`).
  2. *Refuse by intent at the tool runner.* spec.md §7 lists only "subagent foreground sleep exceeding idle threshold". The evidence says the guard must also refuse, for every role: a sleep-then-look (first use at ≥ 10 s), wait-until loops, watch commands, PID-polling shells, scripts nested in `-c`, and in-cell idle timers. Each refusal names the handle or monitor to use instead.
  3. *Turn-end delivery for roots*: background results join at the turn's end, while owner steers, mail and answers steer at the next step. A child's waiting notice never wakes a parent.
  4. *Bulk hydration after a restart*: one list call, never one check per handle.
  5. *Tolerant input schemas* for wait calls (`ms` as a number or an object). A rejected wait sends an agent straight back to sleeping.
- **Do not copy:** `TURN_ENDS` as text in a tool result plus a metadata flag the fork reads. That exists only because a plugin cannot end a turn. In Atlas the runner parks the turn directly.

## Added Dec 26: a quiet time that some wakes passed through

- **What we measured:** over a 24-hour rest, monitors were held and released together at its end. Two alarms and two job ends were not: each started a turn in an idle root session, 315k tokens written.
- **What failed:** the rule holds a wake when the session is idle. The likely reason (inferred, not proved) is that an alarm or a job end is claimed by a row that runs in the session itself, which makes it look busy.
- **For Atlas:** decide a hold from the clock and the kind of input, before anything runs in the session. Only a person's message passes.

## Added Dec 27: a stuck background run that nobody heard of

- **What we measured:** a verifier's test program looped at full speed for 2 h 49 min. Its session was idle, waiting for the program's end, and no notice went out; the orchestrator found it by looking.
- **For Atlas:** a background command with no new output for a set time sends its session one notice. It kills nothing.

## Dec 31: empty wake_cancel calls, surviving restart waits, and empty monitors

- **What we measured:** empty root wakes fell from 99 (19.4M prompt tokens) to 54 (11.5M); 20 of 32 on one host came from a single CI monitor firing on an empty watch list. One install woke 11 workers idle over an hour (0.25M written, 8.3M prompt) whose detached processes had survived.
- **What failed:** calling `wake_cancel` with an empty object silently cancelled all four standing recurring alarms on a root session for a second time.
- **For Atlas:** `wake_cancel` requires an explicit handle id (or an explicit `all: true` flag), never defaulting to all alarms of the session; a monitor whose command reports an empty watch list suspends or coalesces without waking its parent; and a restart wakes no finished worker whose awaited processes and monitors are all alive.

## Jan 1, 2027: third empty wake_cancel wipe, 243 tool-less root turns, and persistent-cell polling

- **What we measured:** tool-less root turns started by a notice rose 1.8x from 133 (29.26M prompt tokens) to 243 (53.51M), counted by one query on both days (some are wanted reports to the owner), across all three hosts (100, 78 and 65 wakes; 101 from `handles` notices alone, plus 21 more from one empty CI monitor a second day running). One install woke 15 workers idle over an hour (0.74M written, 3.03M prompt) whose awaited runs had survived.
- **What failed:** one root called `tools.wake_cancel({} as any)`, bypassing TypeScript's static type check and silently cancelling all 7 of its standing alarms and monitors — the third empty-`wake_cancel` wipe in three days. On another host, one root's cells made 2,823 `subagents({ action: "get" })` calls, up to 138 on one settled child (a loop left running is inferred).
- **For Atlas:** enforce `id` or explicit `all: true` at runtime inside `wake_cancel`, find which notices get past the turn batching that is already installed, auto-pause monitors after repeated identical empty outputs, and bound repeated status reads of an already-settled child from one persistent cell.
