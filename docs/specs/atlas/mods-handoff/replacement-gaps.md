# Replacement gaps: what Atlas must do before it replaces our OpenCode workflows

The owner's direction of Dec 17, in his words: "let's ensure all the ergo, or rather all the atlas gaps are, bridged before we start sending more and more, lanes to it. we can start just one or 2 for now on the argo box, but what we really want to ensure is that it can be a full replacement to our workflows in open code. so let's communicate, you with the ergo box, find out the gaps, you know, keep sending it the efficiency, retrospectives that you give and, the speed and mods and all the things that we, have added and changed and tweeted the tu on so that it can build a replacement."

So: Atlas keeps one or two lanes until this table has no "missing" row, and no session of the owner's moves to Atlas for a workflow whose row is not "live". This file is the shared list between the mods root (which knows what the workflows are) and the Ergo root (which knows what Atlas does). The mods root keeps the first three columns; the Ergo root fills the last two and may add rows.

Status words, one per row: **live** (runs against a real provider or the real host, with a transcript or receipt), **scripted** (green against scripted providers only), **spec** (a document or a checked model, no program), **missing** (nothing).

| # | Workflow | What we rely on in OpenCode today | Hand-off file | Atlas status | Unit that closes the gap |
|---|---|---|---|---|---|
| 1 | Root orchestration | A root session splits a goal into units, each with an acceptance law; lanes (copy-on-write workspaces), implementor rounds, one verifier that runs the built pair, land by a merge check, at most four lanes on a host | orchestration.md | (Ergo root) | (Ergo root) |
| 2 | Subagents | Background starts by role, kept context for round 2, hand-back files, a child asks its parent and blocks (ask and answer), stop and census, reports that survive a cancel and a restart | orchestration.md | (Ergo root) | (Ergo root) |
| 3 | The kernel | One persistent TypeScript process per session; every tool is a function; parallel calls; handles for long calls; bindings survive a restart; a folded tool catalog with docs search | kernel.md | (Ergo root) | (Ergo root) |
| 4 | Waiting without polling | Jobs outside the server, monitors, alarms and wakes that start a turn; a second look or a sleep loop is refused by the runtime; a root turn ends when its model stops | waiting.md | (Ergo root) | (Ergo root) |
| 5 | Pool | Several subscription logins per provider (Claude, OpenCode Go, ChatGPT, Antigravity); spend-evenly pace lines; held starts that open by themselves; owner-approved pushes and force; usage reads; sign-in recipes | pool.md | (Ergo root) | (Ergo root) |
| 6 | Cache | Lifetime by session size, keep-warm pings through waits, sticky warm logins, frozen prefix per session, a ledger that names the cause of every write; 98.3% fleet efficiency, aim 99.99% | cache-efficiency.md | (Ergo root) | (Ergo root) |
| 7 | Compaction and long sessions | Checkpoints derived from the log (owed questions, queue, units, alarms), sessions_read and search of earlier turns, a root open for weeks | sessions-server-health.md | (Ergo root) | (Ergo root) |
| 8 | The owner's record | Queue of work in flight, commitments with review dates, standing rules, background questions with an assumption (ask and keep working), memory notes across sessions | orchestration.md, memory-skills-riff.md | (Ergo root) | (Ergo root) |
| 9 | Sessions talk to each other | Messages between roots on three hosts, wake on arrival, relays of owner words; a root per repository | orchestration.md | (Ergo root) | (Ergo root) |
| 10 | Scheduled work | Daily riff, weekly riff, skills update, work hours: alarms that start their own session from a kept prompt; the Sabbath latch that holds all work | memory-skills-riff.md | (Ergo root) | (Ergo root) |
| 11 | Fleet install | A verified pair published by a tag; three hosts install at their next check; subagents resume; roll back; update logs; proof per host | update-install.md | (Ergo root) | (Ergo root) |
| 12 | Server health | Stall watchdog with CPU profiles, retention of old session trees, memory guards, store upkeep | sessions-server-health.md | (Ergo root) | (Ergo root) |
| 13 | The TUI | Prime: dock with subagent rows and nesting, transcript map, composer footer at 40/80/120 columns, digest and notice rows, question prompts, resume commands; used from a phone too | ui-tui.md | (Ergo root) | (Ergo root) |
| 14 | Outside tools | The browse tool on the owner's real browser, skills loaded on demand, MCP servers, image and video tools, Leaf reviews, Rex panes and Antigravity pane workers, ssh to the other hosts | kernel.md | (Ergo root) | (Ergo root) |
| 15 | Testing | Acceptance tier on scratch servers with fake providers, simulation tests, models checked by everystate, a merge gate that runs what a change can break | testing.md | (Ergo root) | (Ergo root) |
| 16 | Privacy and safety | Public repositories never get owner text, logins or machine paths; scratch-only workers; reserved acts need the owner's word | README.md | (Ergo root) | (Ergo root) |

## Known on Dec 17 (the Ergo root's reading of main)
- Scripted: a unit run with rounds and a verifier, a four-unit plan with a hold, a live cutover, a kill and resume, kernel cells that survive a restart, pool holds, a cache drill.
- Live: nothing yet. One provider family (OpenCode Go) is wired; the first live unit is being run now.
- Missing or spec only: Claude, Codex and OpenAI live clients; a subscription pool and cache keep-warm on a real account; the TUI; the daemon supervising the kernel worker.

## Order of moving sessions (proposed, each only when its rows are live)
1. One DeepSeek implementor worker on a small unit (rows 1, 2, 3, 4 for one worker).
2. Several DeepSeek workers under an OpenCode root (rows 5 and 6 for OpenCode Go).
3. A verifier (needs a Claude live client, rows 5 and 6 for Claude).
4. A scheduled run such as the daily riff (rows 10, 14).
5. A root (every row).

## Added 2026-12-23: the hel root's Atlas report (lanes, sessions, evaluations, holes)

Full text: hel wf10/research/ATLAS-REPORT-1223/report.md. Four of its facts were checked on hel by the Mac root.

- Ten live runs since Dec 17 (497 requests, DeepSeek flash implementor, Haiku verifier, OpenCode Go). Two real units to ready, each after one ruling; first own commit on main Dec 22 (f17ae1a679).
- No side-by-side evaluation of Atlas against OpenCode has run. Proposed: five small real units to Atlas and the same five to a mods worker on the same model, one table (ready or not, rulings, turns, tokens with cache reads apart, wall time, holes). The Mac root runs the mods side.
- Holes against what mods does today (mods column):
  - Atlas has no TUI program; mods: Prime's dock, transcript rows, composer (ui-tui.md, tui-dock-cost.md). First drawn frame is hel row 406.
  - A turn is saved only when it ends (107 turns lost at a host restart); mods: each part is stored as it arrives, and a restarted server resumes background subagents.
  - The verifier is not told the results of checks Atlas ran; mods: the request carries a receipt (commands and exits) and request.ts refuses a hand-back without it. hel row 407.
  - The command guard refuses rm -rf of a variable set in the same line; mods: second-look reads the command with its quotes unwrapped.
  - No cost per unit, re-reads 'unreported'; mods: pool usage samples and the dock's cost per live unit (cache-efficiency.md).
  - AGENTS.md is not in a unit thread's prompt; mods: instructions block per session, roles get a shorter one.
  - A shell command has no time limit or background form; mods: shell handles, background after a bound, jobs that outlive the server.
  - The bound is checked between turns only; no budget per round; a raised bound resumes nothing.
  - Missing rows unchanged since Dec 18: logins other than OpenCode Go, keep-warm pings, reading and searching earlier sessions.
- Fixed on Atlas's main since the last update: reasoning kept between tool turns; a blocked verdict can be answered; back-off on rate limits; a bound that stops finished work says so; cache reads not counted as fresh tokens; meter lines on live turns.
