# The riff's proposals for Atlas, and what became of them

Every proposal the daily and weekly riffs filed for Atlas, Dec 10 to 15, with its status as of the mods git log on Dec 15. Built = commits on main that do what it asked; partly = some of its parts; not built = no commit found. The numbers behind each are in the area files. Session and message ids in the original proposals are left out here.

Sources: the riffs' proposals file (folded in whole), the daily and weekly riffs, and the mods git log (`git log --since=2026-10-01`).

## From the owner's conversation (Dec 10, design input)

| Input | Status | Where |
| --- | --- | --- |
| Waiting is push, not pull: a second look suspends the turn; waits take subscriptions; sleep-and-look becomes a monitor; wakes carry results; a child's "still waiting" never wakes a parent | built (mostly) | `986b4930`, `59f0ddf7`, `3c918eb9`, `cd225759`, `b4094e7c`, `772548b3`; fork `348db5ab18`. Subscriptions on output or silence: monitor only. See waiting.md |
| Keep caches hot by the runtime: one timer per session before the lifetime lapses, armed only while work is pending, nothing in the transcript, lifetime and prices on the provider's data, a stop rule from prices | built | `efa89695`, `e4f9984b`, `1a40bb7b`, `c22e45e5`, `2c664927`, `17339090`, `cf46e4ea`, `29e72a8d`. See cache-efficiency.md |
| Measure daily: 1 hour or 5 minutes for Anthropic subagents | built (measured daily) | the standing question in each daily riff |
| Tool discovery by search; only everyday tools in the prefix | built | `1361e292`, `05771f70`. See kernel.md |
| Cache lifetime as a lever on the subagent tool, default from role and measured bands | partly | the field is built (`e4f9984b`); a default from the measured bands is not (the role default is still 5 minutes) |

## Daily and weekly proposals

| Date | Proposal | Status | Evidence of status |
| --- | --- | --- | --- |
| Dec 10 #1 | Login affinity inside the lifetime, or derived compaction before a move; end 5-minute expiry ping-pong; freeze the date line; ledger for Go and Antigravity | partly | derived compaction before a move `b4f7c2a6`; sticky warm logins `3e46291b`; keep-warm (above); ledger `e3336a8e`. Date-line freeze: not found |
| Dec 10 #2 | Anti-polling in the runtime; a green receipt before `ready` | partly | second look and refuse-before-sleep built; receipt freshness not enforced |
| Dec 10 #3 | Lazy-load rare tool schemas; drop bookkeeping rejections | built | `1361e292`, `05771f70`, `dd3ebf9e`, `c08f68c5` |
| Dec 11 #1 | Keep-warm counts tool, handle and lane waits; 1 hour for implementor lanes over 200k; freeze the date; ledger for Go and Antigravity | partly | waits `c22e45e5`; ledger `e3336a8e`; 1-hour default and date freeze not built |
| Dec 11 #2 | Close the `sleep` and `.log`-read loopholes; refuse `git worktree add`; lift the 20-entry cap | partly | sleep shapes `3c918eb9`, `f775c9a5`, `cd225759`, `b4094e7c`; log re-reads, worktree refusal in mods, and the cap: not found |
| Dec 11 #3 | Fold 133 unused tools; normalise ceremony strings; budgets instead of wall-clock gates | built (mostly) | `1361e292`, `dd3ebf9e`, `46556d6b`; `970c2142` replaced timing waits with laws |
| Dec 12 #1 | Keep-warm aware of leaf waits and the Sabbath; freeze dynamic system lines; ledger for Go and Antigravity | partly | `c22e45e5`, `2c664927`, `e3336a8e`; system-line freeze not built |
| Dec 12 #2 | Hydrate shell handles with one list call after a restart; reap child shells at a subagent's end; block sleep-then-look | built | `beefd604`; fork `b721c8bfdc`, `6e194b2d`; `3c918eb9` |
| Dec 12 #3 | Fold 151 unused tools; relax `commitments` and `ask_orchestrator` rejections | built | `1361e292`, `05771f70`, `dd3ebf9e` |
| Dec 13 #1 | Reap child shells and end keep-warm at a subagent's finish; hold warm logins inside the lifetime; log Go and Antigravity | built | `6e194b2d`, `5857f451`, `3e46291b`, `e3336a8e` |
| Dec 13 #2 | Catch split-call and bare sleeps; refuse long JS timers in cells | built | `f775c9a5`, `565a324f` |
| Dec 13 #3 | Default `reason_class`; ignore the base's untracked files on lane removal; fold the last 25 unused tools | built | `c08f68c5`, `cf380895`, `5ca6baaf`, `05771f70` |
| Weekly Dec 13 #1 | Exclude leaked synced skills; no global skills or memory on leaf subagents; manual skills off the list; merge skill families | not built | no commit in mods or dotfiles |
| Weekly Dec 13 #2 | Derive omitted cell headers; worktree and compaction-headroom checks in code; memory merge on save and a weekly archive | partly | derived headers `ec4ab887` (timed cells only); the rest: not found |
| Weekly Dec 13 #3 | Land the fork question-form and shell-notice folding fixes; clear holds on a force-stop; Pi frame pacing; upstream wake resync | partly | notice folding: fork `9c873e6ffb`, `a899d410ab`, mods `e1c12c66`, `f2c5a2b3`; form fixes in the fork `f0ccbfd1fc`, `04857daed6`; force-stop holds, frame pacing, resync: not built |
| Dec 14 #1 | Keep waiting subagents warm across background wakes and restarts; warm logins below 85% stay eligible | built | `17339090`, `2366f040`; mid-lifetime Anthropic moves fell to 1 on Dec 15 |
| Dec 14 #2 | Refuse repeat sleeps before they run; cap noisy refreshes; accept wait option objects | built | `cd225759`, `17aa25fb` |
| Dec 14 #3 | Silent-peer skip across queued launches; an empty `queue({})` reads; synthesise cell headers; index the parts table by time | partly | `fcb4b0d8`, `ec4ab887`; launch timeouts 17 → 1 (riff Dec 15); the index: not built |
| Dec 15 #1 (and daily #1) | Keep-warm pings on the cached lifetime, no 429 retry storms; pause idle compaction while work is kept warm; Go sticky for its 30 minutes | built (landed Dec 15, verified `pair-1215b` r2) | `cf46e4ea`, `29e72a8d`, `4fdffb83`, `97ba2c5a` |
| Dec 15 #2 | Unwrap `sh -c`, add `gh` as a look | built (landed Dec 15) | `b4094e7c` |
| Dec 15 #3 | Implementor 1-hour default (or from 80k); soften `commitments` receipts; fold 3 zero-call tools | not built | no commit found |
| Dec 15 daily #2 | Refuse a first sleep ≥ 10 s then look, and `kill -0` watchers; header in the TUI title; fold `opencode_read_mcp_resource` | partly | first sleep-then-look `b4094e7c`; `kill -0` watchers kept as polls but not refused; the title and the fold: not built |
| Dec 15 daily #3 | Orchestrate scratch out of the temp folder; bounded retention while busy; freeze root prefix segments per warm window | partly | unit folders live under a state directory (seen Dec 15); retention and prefix freeze: not built |

## For Atlas

Atlas document: `docs/specs/atlas/units.md` (cut units from the "not built" and "partly" rows). The ones with the largest measured stake:
1. **Freeze the prefix per warm window**: root user parts, the skills list, the date line. 1.2M to 1.5M write tokens a day.
2. **Implementor 1-hour lifetime from 80k tokens**: about 16.8M input-equivalent tokens a day, priced.
3. **Role-scoped standing context**: about 9.6k tokens a turn on more than 90% of turns.
4. **Refuse PID-watchers and repeated log reads** as polls: 75M to 140M prompt tokens a day.
5. **Bounded retention under load**, and durable scratch (the Dec 15 outage).
