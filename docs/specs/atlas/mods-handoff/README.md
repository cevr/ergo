# Mods hand-off to Atlas

What the OpenCode mods and our fork built and learned from November 4 to December 16, 2026, written for Atlas to incorporate. The goal, in the owner's words: "make sure to deliver all the findings that we get with our opencode mod and all the things that we've done to atlas so that it can incorporate it. that includes ui. it includes cache efficiency, it includes orchestration work, all that."

Each area file has six parts, and the files updated on Dec 16 add a seventh, **7. Added Dec 16**, with that day's findings:
1. What we built.
2. The rule and the test or model that proves it.
3. What we measured.
4. What failed or was reverted.
5. What is still open.
6. **For Atlas**: the Atlas document it bears on, and what it confirms, contradicts or adds.

Numbers are measured, with their source named, unless labelled inferred or priced. Paths outside this folder are written as `mods: <path>` (the mods repository), `fork: …` or commit hashes, and Atlas paths as repository paths.

## The ten findings that matter most (ranked by measured effect)

1. **Polling is the largest waste, and only the runtime stops it.** In one week, 18,002 turns that broke the no-polling rule burned 5.22B prompt tokens (14.3% of the fleet's). Refusals in the runtime (a second look ends the turn; sleep-then-look refused before it sleeps, including the first sleep ≥ 10 s) took daily foreground sleep-polls from 720M–778M tokens (Dec 10–11) and 143M (Dec 15) down to 13.4M on Dec 16 (-90.6% in one day), and status checks from 111M down to 28.3M. → [waiting.md](waiting.md)
2. **The standing prefix is paid on every turn.** Folding unused tools behind a docs search cut a Mac orchestrator's catalog from 57,289 to 20,030 characters (151 of 180 tools had 0 calls in a day). Leaf subagents still pay about 12.5k tokens a turn of standing context, and 52 of 66 global skills were never loaded in 227k turns. → [kernel.md](kernel.md), [memory-skills-riff.md](memory-skills-riff.md)
3. **Plain 5-minute caching is the worst lifetime policy in every band.** Priced over the real gaps of one day: 507.5M input-equivalent tokens for 5 minutes, 430.0M for 5 minutes plus keep-warm, 420.0M for 1 hour. Use 1 hour above 80k tokens and 5 minutes plus keep-warm below. → [cache-efficiency.md](cache-efficiency.md)
4. **A runtime keep-warm ping removes most expiries.** 5-minute expiries inside an hour cost 13.3M write tokens a day (Dec 10). After the ping learned the right waits and the right lifetime, they fell 72% within one day of an install (9.51M to 2.65M). → [cache-efficiency.md](cache-efficiency.md)
5. **A cache belongs to one login, so placement must keep it.** Mid-lifetime login moves cost 11.7M write tokens a day (Dec 10). Sticky warm logins and derived checkpoints cut Anthropic moves to 1–6 a day (93k write on Dec 15; 376k on Dec 16 when two logins hit 100% weekly Fable), and holding OpenCode Go for its 30-minute TTL (`97ba2c5a`) cut Go 5–30m login moves from 17 to 0 on Dec 16, lifting Go Flash cache efficiency from 97.03% to 98.12%. → [pool.md](pool.md), [cache-efficiency.md](cache-efficiency.md)
6. **Anything that edits a live prefix costs a full rewrite.** Root prompts edited mid-run, skill-list updates and the date line cost 1.2M to 1.5M write tokens a day. Everything we froze per session (tool catalog, reply style, memory digest) stopped breaking. → [cache-efficiency.md](cache-efficiency.md)
7. **Host memory is a hard limit, and skipping retention under load breaks it.** On Dec 15 the Mac rebooted with 26 GiB of swap after retention was skipped "while sessions run" and a 48.5 s stall. The outage lasted 7 h 26 min, expired 7 warm caches and lost scratch kept in the temp folder. → [sessions-server-health.md](sessions-server-health.md), [orchestration.md](orchestration.md)
8. **Verifying the built pair finds what unit tests miss.** A verifier running the fork and mods together found a poisoned history-read connection and a 400 ms event-loop block at 200k keys, in units whose own laws were green. After the fixes: a 5,000-message history read went from 20.74 to 0.79 ms, and the worst block at 200k keys to 18 ms. → [orchestration.md](orchestration.md), [testing.md](testing.md)
9. **Strict ceremony without defaults burns turns.** `commitments` failed 36% to 48% of calls for days until derivable fields and paste-ready refusal hints (`6b002ef4`, `1870663c`, `6d5f9bce`) took it to 1.25% on Dec 16 (0% after install), matching `orchestrate` (53% → 0%) and `work` (56% → 0%). → [orchestration.md](orchestration.md)
10. **A tool the model must reach for unprompted has to be offered directly.** With memory tools only inside the kernel's catalog, a model saved 0 of 21 facts; offered directly, 49 of 66. → [kernel.md](kernel.md), [memory-skills-riff.md](memory-skills-riff.md)

## Areas

| File | What it covers | Status in the mods |
| --- | --- | --- |
| [cache-efficiency.md](cache-efficiency.md) | Lifetimes, keep-warm, login affinity, prefix stability, idle and derived compaction, history decoded once, the ledger and audit | built; fleet at 98.29% (Dec 15); prefix freeze and 1-hour implementors open |
| [waiting.md](waiting.md) | Handles, wakes, monitors, jobs, the second look, refusals before sleep, idle timers, turn-end delivery | built; PID-watchers and log re-reads open |
| [kernel.md](kernel.md) | One code-cell tool, catalog and docs search, frozen descriptions, two clocks, continuations, the engine path Bun → Luau → psychoscript | built; psychoscript for every agent since Dec 13 |
| [orchestration.md](orchestration.md) | Roles, units and acceptance laws, lanes, merge check, the verified pair, commitments, queue, questions, decision trail, load limits | built; receipt enforcement and retention under load open |
| [pool.md](pool.md) | Logins, pace line, Worth and forecast, holds and latches, per-provider lifetimes, usage wording | built; Google weights and force added Dec 16; the Ultra route's pool open |
| [ui-tui.md](ui-tui.md) | Changes since Atlas ui.md: unit rows with stages, notice folding, derived headers, clock and corner readings, Leaf review, render cost, the Rust TUI probe, the transcript's words | built; frame pacing and force-stop holds open |
| [sessions-server-health.md](sessions-server-health.md) | Per-Step reads, lifecycle cache, retention, the stall watchdog, the Dec 15 crash, RSS against footprint | partly; retention under load open |
| [memory-skills-riff.md](memory-skills-riff.md) | Memory notes and digest, skills, principles, the daily and weekly riff, prior art | built; role-scoped skills open |
| [update-install.md](update-install.md) | The verified target, build ahead, handoff, health check, rollback, what a restart cuts | built |
| [testing.md](testing.md) | Stories, laws, TLA+ with mutants, conformance, seeded simulations, real-server scenarios, the gate, owed acceptance, verifier probes | built |
| [proposals.md](proposals.md) | Every riff proposal (Dec 10 to 15) marked built, partly or not built | reference |

## What Atlas should build first

In order. Each item names the area file that specifies it.

1. **The per-request ledger and the efficiency metric** (cache-efficiency.md §1 and §6.5). Atlas's own `ATLAS-CONTEXT-ECONOMY` says measure first, and every later choice here was settled by this ledger.
2. **Prefix discipline as a law**, with a frozen per-session tool catalog, skills list and memory block, and a lazy catalog behind a docs search (cache-efficiency.md §6.1, kernel.md §6.2). This is the cheapest large win.
3. **Provider lifetimes, the keep-warm timer and login affinity** in the pool, ported with the KeepWarm invariants and their mutants (cache-efficiency.md §6.2 to §6.4, pool.md §6.1).
4. **The second-look law and refuse-by-intent guards** at the tool runner (waiting.md §6). Atlas has the handles; it lacks the refusals that made agents use them.
5. **Admission by host memory, retention under load, durable scratch** (sessions-server-health.md §6, orchestration.md §6.7), before running swarms on Atlas.
6. **The verified-target record** for installs (update-install.md §6.1), and the pair verified by run (orchestration.md §6.1).

## Added Dec 16 (second delivery)

- ui-tui.md §7: the Rust TUI probe (Prime does not fit the native client); the transcript shows the work, never "cell" or "handle".
- update-install.md §7: command-line workers die with the server's restart; a red land leaves main merged into the lane.
- kernel.md §7 and sessions-server-health.md §7: kernel bindings saved on the server loop (about 140 MB per cell at 100 MiB), fixed by a per-worker file of changed rows; resident size against footprint; a server still at a full core (open, a unit is on it).
- pool.md §7: held starts open on time under stalls; the `force` flag; a spent window's hold read back as unreadable; the Google plan's weights and three models.
- orchestration.md §7: every way out a refusal names must run; workers that end a turn to wait on nothing.
- testing.md §7: the merge check's selection, and three test races fixed at their cause.

## Not found in the sources

- Numbers from the Luau kernel eval (kernel.md §4).
- The Rust TUI probe's own report: its results survive only in the orchestrator's work record (ui-tui.md §7.1).
- A log of each of the three Dec 16 workers that ended a turn with nothing running (orchestration.md §7.3).
