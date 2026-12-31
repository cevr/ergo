# The riff's proposals for Atlas, and what became of them

Every proposal the daily and weekly riffs filed for Atlas, Dec 10 to 19, with its status as of the mods git log on Dec 19. Built = commits on main that do what it asked; partly = some of its parts; not built = no commit found. The numbers behind each are in the area files. Session and message ids in the original proposals are left out here.

Sources: the riffs' proposals file (folded in whole), the daily and weekly riffs, and the mods git log (`git log --since=2026-10-01`).

## From the owner's conversation (Dec 10, design input)

| Input | Status | Where |
| --- | --- | --- |
| Waiting is push, not pull: a second look suspends the turn; waits take subscriptions; sleep-and-look becomes a monitor; wakes carry results; a child's "still waiting" never wakes a parent | built (mostly) | `986b4930`, `59f0ddf7`, `3c918eb9`, `cd225759`, `b4094e7c`, `772548b3`; fork `348db5ab18`. Subscriptions on output or silence: monitor only. See waiting.md |
| Keep caches hot by the runtime: one timer per session before the lifetime lapses, armed only while work is pending, nothing in the transcript, lifetime and prices on the provider's data, a stop rule from prices | built | `efa89695`, `e4f9984b`, `1a40bb7b`, `c22e45e5`, `2c664927`, `17339090`, `cf46e4ea`, `29e72a8d`. See cache-efficiency.md |
| Measure daily: 1 hour or 5 minutes for Anthropic subagents | built (measured daily) | the standing question in each daily riff |
| Tool discovery by search; only everyday tools in the prefix | built | `1361e292`, `05771f70`. See kernel.md |
| Cache lifetime as a lever on the subagent tool, default from role and measured bands | built (for implementors ≥ 80k) | the field is built (`e4f9984b`), and an Anthropic implementor grown to 80k tokens writes 1 hour at its next paid write (`1be0c748`); `>200k` verifiers and idle verification waits remain open |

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
| Dec 15 #3 | Implementor 1-hour default (or from 80k); soften `commitments` receipts; fold 3 zero-call tools | built | `1be0c748` (implementor ≥ 80k → 1h on next paid write); `6b002ef4`, `1870663c`, `6d5f9bce`, `1db7cf1a` (`commitments` 36.5% → 1.25%); `b2d70650` (folded 4 zero-call tools) |
| Dec 15 daily #2 | Refuse a first sleep ≥ 10 s then look, and `kill -0` watchers; header in the TUI title; fold `opencode_read_mcp_resource` | built (mostly) | first sleep-then-look `b4094e7c` (foreground sleep burn 143.05M → 13.40M); `metadata.title` on untimed cells `c017ce0e` (blank tool cells 38.3% → 0.5%); fold `b2d70650`. Background `kill -0` watchers: not built |
| Dec 15 daily #3 | Orchestrate scratch out of the temp folder; bounded retention while busy; freeze root prefix segments per warm window | partly | Mac unit and Ember folders live under state directories; workbox Ember lanes, retention under load, and prefix freeze: not built |
| Dec 16 daily #1 | Keep implementor `5m` caches warm during sibling verification rounds (`<=6` pings), extend grown `1h` TTL to `>200k` verifiers, and freeze live root prefix segments | partly (keep-warm built `3d9cdc34`, `f4ea1d6b`: ≤1 h expiry writes/h fell 53–93% per host after install; verifier 1 h and prefix freeze not found) | filed Dec 16 (38 <=1h Anthropic expiries = 5.15M write; 29 root/skills prefix breaks = 1.51M write) |
| Dec 16 daily #2 | Rolling retention cursor past kept trees + 1-tree bounded sweeps under load; >=60 s backoff on `retry-after 0 s` usage reads; move workbox Ember scratch out of temp folder | partly (usage-read backoff merged `b924baca`; retention cursor and workbox scratch not found) | filed Dec 16 (2,981 skipped passes, 1 tree removed in 887 passes, 8.66 GiB / 6.55–8.74 s stalls, 4,572 `retry-after 0 s` 429s) |
| Dec 16 daily #3 | Catch `IDLE`-padded bare sleeps (`sleep 90; echo waited`), `timeout`-wrapped `gh --watch`, and background PID-watchers in `second-look` | built (`1966ad5e`; Mac Dec 17: 11 sleep-then-look and 10 PID-watcher refusals) | filed Dec 16 (68 post-install foreground sleep turns = 10.70M + 106 background watcher turns = 18.77M) |
| Dec 17 daily #1 | Keep a resumed session on its warm login; file a login move as login even past the lifetime | built on main (`a4782223`, `705b975b`), awaiting `pair-1219a` install | filed Dec 17 (22 of 33 sub-hour 1 h-tagged expiries moved login, 5.32M writes) |
| Dec 17 daily #2 | Write at 1 h from the first write for sessions of 80k and up (implementor, verifier, orchestrator) | built on main (`a8374de3`, `284933d3`, `920f9638`), awaiting `pair-1219a` install | filed Dec 17 (priced: implementor >200k 183.8M→130.4M, verifier >200k 52.6M→36.1M) |
| Dec 17 daily #3 | Freeze `system[2] ¶22` and re-rendered earlier user text within a warm window | not built (¶22 drift gone Dec 18; `system[4] ¶1` and user text still drift) | filed Dec 17 (834k + 2.54M writes over 52 steps, all three hosts) |
| Dec 18 daily #1 | Login affinity on resume plus 1 h from the first write for ≥80k subagents (Dec 17 #1 and #2 together) | built on main (`a4782223`, `284933d3`), awaiting `pair-1219a` install | filed Dec 18 (6.47M sub-hour expiry writes across three hosts) |
| Dec 18 daily #2 | Refresh the box snapshot after every land; size boxes by purpose (lines 4/8, compiling rows 16/32) | partly (per-land snapshot refresh live across `g581..g588`; `10m` lane VM auto-suspend added; sizing still 8c/16G) | filed Dec 18 (32/52 rows missed the snapshot, about 200 s each; batch median CPU 17%, 1.8 GB) |
| Dec 18 daily #3 | Track every riff proposal to its land as a commitment the riff reads | not built | filed Dec 18 (0 of 3 Dec 17 proposals built in 24 h) |
| Dec 19 daily #1 | Quiet wakes respect Sabbath rest and the 1-hour cache TTL (pause synthetic wakes/compactions on Sabbath; tick staleness at 52 m only when digest changed) | built and installed (pair-1220b, Dec 20) | filed Dec 19 (112 Sabbath wakes + 27 Mac auto-compactions = 171 idle turns, 2.89M writes, 21 Mac breaks at 60.1–60.5 m) |
| Dec 19 daily #2 | Spread post-hold burst resumes across logins by counting just-admitted cold resumes against login load | built and installed (pair-1220b, Dec 20) | filed Dec 19 (4 simultaneous post-Sabbath resumes piled onto one login and rebalanced 4 s later; 654k login rewrites in 7 min) |
| Dec 19 daily #3 | Size boxes by purpose (`4c/8G/20G` default, `16c/32G` fixpoint/judge), match newest ancestor snapshot from `KEEP=6`, and warm `ergo-nb2` + CLI tools | not built | filed Dec 19 ($55.14 month spend vs $45.87 allowance; 52/53 Fri + 1/1 Sat row-workers missed `own_base` at 217–237 s; `ergo-nb2` cost 96 s) |
| Dec 20 daily #1 | One TTL for every breakpoint of a 1-hour request; ledger records the previous TTL | partly (ledger records per-breakpoint and previous TTL, `443c3cfe`, installed `pair-1220e`; post-install rows show uniform TTLs) | filed Dec 20 (1.47M writes after 13–45 min gaps under 1 h, system block only read) |
| Dec 20 daily #2 | 1 h TTL for every implementor with pending work, not only ≥80k | built (`0dcf377a`, installed `pair-1220e`) but does not fire in the field: 46 post-install 5-min expiries, 4.5M writes (Dec 21) | filed Dec 20 (1.08M rewrites after 5–60 min gaps on 5 min) |
| Dec 20 daily #3 | Page the owner when a planner or pool sign-in expires | built (`4f357ed0`, installed `pair-1220e`); both sign-ins still expired Dec 21 | filed Dec 20 (Ultra and Antigravity sign-ins lapsed; two riffs fell back) |
| Dec 21 daily #1 | The waiting implementor's hour fires in the field: ledger records pending work at turn end; a law replays a turn that ended with a kernel-started shell pending | built | `e21db9e9`, `b1931d5e`, `818b9be5`, `98a0fbdb`, installed Dec 21: 5-minute expiries on gaps under an hour went from 15 (1.70M writes) to 0 on all three hosts |
| Dec 21 daily #2 | Freeze the Ergo box root's sixth message | withdrawn | wrong finding: every one of those rewrites is the root's own fold (48 of 48 on Dec 22 follow a drop from about 340k to 50–125k prompt tokens); the ledger labels a fold `prefix` |
| Dec 21 daily #3 | Size boxes by purpose and fork each row's own base (Dec 19 #3 again) | not built | Dec 22: all 774 boxes still 8 vCPU / 16 GB; 9 of 9 rows missed their snapshot (260 s builds); trial checks 2.3 GB median, 8.0 GB p99, 15.1 GB max |
| Dec 22 daily #1 | An install leaves running sessions' tool text alone until their next compaction | not built | filed Dec 22 (one install: 58 requests, 9.27M writes); Dec 23: queued, not started; a second case found in the system prompt (Dec 23 #2) |
| Dec 22 daily #2 | A worker resumed after its cache expired starts from the derived checkpoint | not built | filed Dec 22 (35 cold resumes over 100k, 6.13M writes in 14.4 h); Dec 23: queued, not started; 32 more cold resumes, 4.28M |
| Dec 22 daily #3 | Heavy test runs take a slot, or go to a box, while load is above the core count | not built | filed Dec 22 (load 283–390 on 12 cores); Dec 23: queued, not started; 14 of 15 merge gates ran at load 15 to 150 |
| Dec 23 daily #1 | A restart does not wake a finished worker for its cancelled shell | not started (next unit; 8 such wakes, 0.83M written on Dec 24) | filed Dec 23 (22 wakes on an expired cache, 2.64M writes) |
| Dec 23 daily #2 | An install leaves running sessions' system prompt and tool text alone until they compact (widens Dec 22 #1) | built and installed (`c9343604`, pair-1223b); no prefix broken by the install that followed | filed Dec 23 (three prompt edits, 10 root requests, 2.26M writes) |
| Dec 23 daily #3 | A worker resumed cold starts from its derived checkpoint (Dec 22 #2 again) | built and installed (`67ab953e`, pair-1223b); 80k to 29k written per cold resume | filed Dec 23 (32 cold resumes, 4.28M writes) |
| Dec 24 daily #1 | Mark the cache where the last request ended as well as at the new end | built and installed (`cf5775aa1a`, pair-1224a); 0 misses since, one real case (119 letters) | filed Dec 24 (22 full rewrites, 4.27M written, all with 20 or more letters in between; no hit above 19) |
| Dec 24 daily #2 | Record every lane box with its hours and peak CPU and memory, then size it | partly (the after-landing boxes have lines but no samples; the lane boxes are gone) | filed Dec 24 (about $92 of runtime in a day, 156 boxes, no record) |
| Dec 24 daily #3 | The snapshot cost test takes the least of several CPU samples | built and installed (`2a3530f6`, pair-1225a) | filed Dec 24 (two of four red merge checks, once at load 5) |
| Dec 25 daily #1 | A cold worker folds from 60k tokens, not 100k | built and installed at 64k (`35bed0c3`, pair-1225a); 43 folds, 3.33M became 0.95M | filed Dec 25 (25 whole rewrites of 60k to 100k prompts, 1.96M written) |
| Dec 25 daily #2 | A start held on a stale usage reading makes the pool read it | not built (two rounds failed verification; split) | filed Dec 25 (held two days running at 102 and 101 minutes; two retries, no new reading) |
| Dec 25 daily #3 | A worker moved to another provider's model starts from its fold | built and installed (`4cf567c8`, pair-1225a); not yet met by real work | filed Dec 25 (26 moves, 2.09M written) |
| Dec 26 daily #1 | The rest holds alarms and job ends as it holds monitors | built and installed (`55ee0b3e`, pair-1227d); two order cases deferred on the owner's word | filed Dec 26 (4 idle roots started turns in the rest, 315k written) |
| Dec 26 daily #2 | A root resumed on an expired cache starts from its derived checkpoint | built and installed with its fork change (`42d2ecda`, fork `f816d1ff`, pair-1227d) | filed Dec 26 (38 whole root rewrites in 8 days, 3.67M; 7 since Dec 20, 0.77M) |
| Dec 26 daily #3 | A list of wakes says it covers this session only | built and installed (`d65056db`, pair-1227d) | filed Dec 26 (one riff started twice) |
| Dec 27 daily #1 | Round 3 of a unit starts with a ruling, and shows its rounds and tokens | not built | filed Dec 27 (188.5M tokens on two units in rounds 4 and 5) |
| Dec 27 daily #2 | A round that passes 250 requests tells its orchestrator once | not built | filed Dec 27 (one round of 733 requests, 91.3M, reverted) |
| Dec 27 daily #3 | A background shell with no new output for 30 minutes sends one notice | not built | filed Dec 27 (a loop of 2 h 49 min beside an idle verifier) |
| Dec 28 daily #1 | An install does not start turns in idle sessions | built, one part open | mods `82e2a6fa`, `c518cdf9`, `52a1e843`, installed Dec 29 with the fork's half: an idle root or a finished worker gets no turn. A worker whose wait was a background shell still wakes to start the wait again (Dec 29 #1) |
| Dec 28 daily #2 | A land starts its check at once, whatever the host's load | built | `82c7b40e`: the kernel's tests hold the clock; the load wait is gone from the land |
| Dec 28 daily #3 | A verifier's pass is recorded where the land reads it | built | `90735f44`, `bc309347`: a verifier's exact verdict is what the land reads, and a refused land names the missing record |
| Dec 29 daily #1 | A wait for a file is a monitor, not a background shell | built | `b149bf1b`, installed Dec 29: shells cut by two installs on the busiest host fell from 147 to 3 |
| Dec 29 daily #2 | A child's progress line does not wake its root | built | `c2b8c5d0`, `fe1f44f2`, installed Dec 29: empty root wakes 125 to 99; most of the rest are monitors |
| Dec 29 daily #3 | The pool renews an old Antigravity reading before it holds a start | partly | `2ee6ae45`, installed Dec 29: renews a hold for want of width; a hold for unread usage still begins no read (Dec 30 #2) |
| Dec 30 daily #1 | A restart does not wake a finished worker whose waits all survived it | not built | filed Dec 30 (71 workers idle over an hour woken by two installs, 1.22M written, 76.2M prompt tokens; 3 shells were cut) |
| Dec 30 daily #2 | Every hold for an old Antigravity reading starts the read | not built | filed Dec 30 (four fresh quotes in three minutes, each held one minute on, none beginning a read) |
| Dec 30 daily #3 | A root's compaction does not freeze its server | not built | filed Dec 30 (stalls of 26.8 s and 20.1 s, 54 s and 31 s after the longest session's compaction) |

## For Atlas

Atlas document: `docs/specs/atlas/units.md` (cut units from the "not built" and "partly" rows). The ones with the largest measured stake:
1. **Keep implementor caches warm across sibling verification, and extend 1-hour grown TTL to `>200k` verifiers**: 4.2M to 5.2M write tokens a day of <=1h expiries plus ~3.0M input-equivalent tokens on verifiers.
2. **Bounded retention with a rolling cursor under load, usage-read >=60 s backoff, and durable scratch on every host**: unblocks GC across 2,981 skipped / 887 head-of-line-blocked passes, cuts 8.66 GiB RSS / 5–8.7 s stalls, and stops 4,572/day usage-read 429s.
3. **Freeze the prefix per warm window**: root user parts, the skills list, the date line. 1.5M write tokens a day across all three hosts.
4. **Role-scoped standing context**: about 9.6k tokens a turn on more than 90% of turns.
5. **Close `IDLE`-padded bare sleeps, `timeout` wrappers, and background PID-watchers**: ~29M remaining polling prompt tokens a day.
