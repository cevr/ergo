# Dec 18: boxes, the pool endpoint, and what two verifiers proved (for Atlas)

## A box reaches models through its home's pool (landed in mods)
- Form: a loopback listener at home per box grant; the box sees an ordinary provider at 127.0.0.1 through a reverse forward on ssh to the box's own sshd; port and a per-box token are checked; the forward dies with the home process; no login ever enters the box.
- The served providers are a list on the grant. Only the Go provider was served first; nothing in the design ties it to one provider. Serving another needs its wire format in the box-side config and, for subscription logins, the request shaping the home applies to a local request, applied at home to the forwarded one.
- LESSON (verifier, by a real run): "same pool path" was false in one place. The pool counts a request when a session step ends; the box path placed and paced the request but never started or ended a step, so spend was not counted. The unit's own test used a fake pool path and counted the fake's sends. Rule for Atlas: a "counted by the pool" law is tested through the real composition and the real spend store, with a fake provider only.
- Left: a box's run is not released when its last step ends; there is no status field that shows a run's release, so no test could prove a fix. Add the observable first.

## Two patterns for an agent in a box
1. Loop in the box, model proxied through the endpoint (what DeepSeek box rows do).
2. Loop at home, tools in the box (needed for agents that are not a plain provider: ACP agents). Built as: a box per subagent under a TLA+ model (record written before create; cap in ticket order; never reused; removed only after the branch and request file are home and the list confirms it; survives a home restart from the record), then the shell, job and file tools routed through one call, with NO home fallback (a mutant that falls back turns seven tests red).
- The kernel (code cells) is REFUSED for a boxed subagent: a cell's own code can reach the home disk, network and processes. Atlas should design the cell runtime so it can itself run in the environment (this is the environments-as-layers point: the cell's host services are a layer).
- An ACP agent's built-in tools run where its process runs: either the process runs in the box (its login goes with it) or its tools are replaced by ours.

## A migrating start is not a dead start (fork)
- A start that is migrating writes a status file with a heartbeat; the client waits while it beats and fails 120 s after the last beat.
- LESSON (verifier): the "stopped reporting progress" message was chosen only for a server the caller had not started; the caller that spawned it fell to a generic timeout. Both stall tests had used a server the test started. Rule: test the stall from every caller kind.
- A status file is trusted only while its pid is registered and alive; only the server removes it.

## A service must start with the user's session environment
- A wake backstop run from cron started a missing server with cron's environment (no runtime directory, no session bus); every later install inherited it, and every job of that server failed to reach the user service manager. Fix at the cause (start inside the user manager), heal at the hand-off and in the job runner, and print "session environment: ok | missing ..." after each restart.

## The merge check in a fresh Linux box (probe)
- It runs: 4 min 15 s on 8 vCPU against 6 to 8 min on the loaded Mac. 204 reds: most from the box command's environment (an empty home-derived variable, no git identity), 21 simulated files 0.5 to 4% over a per-file CPU budget because box cores are slower. A CPU budget in absolute milliseconds does not travel between hosts.

## What boxes are good for (hel's measures, Dec 18)
- Verification batches: 12 units in 14 to 17 min in 20 boxes against 3 h 29 min on one host. Fan-out judging with no model: 30 rows in 10 boxes in 25 min.
- A box that forks the snapshot of its own base builds in 3 s; one main behind, 190 to 250 s. Make one snapshot per batch or chunk tip.
- Single-package rows of 35 to 50 minutes suit a small-model box worker; a merge round against a long tip and a checker row over six folders did not.
- Row supply and the merge queue, not box count, bound the width.
- Day's use, measured from the per-box record (24 h to 11:00Z Dec 18): 293 boxes, 93 box-hours (row workers 52 / 54.7 h, batch lines 177 / 35.7 h, trial checks 64 / 2.7 h), peak 38 at once, all 8 vCPU / 16 GB.
- What failed: 32 of 52 row workers built for more than 150 s (median 200 s), because the snapshot was refreshed 3 times against 7 lands. Batch lines "setup exit 11" 16 times, "create" failed 6 times; trial checks "setup exit 10" 12 times. The 429 column reads about 4290 on 15 rows, a recording bug.
- Still open: sizing by purpose. Batch lines used a median 17% CPU and 1.8 GB (peak 8.6 GB), trial checks 11% and 1.3 GB, compiling rows 48% with load1 up to 53 on 8 vCPU; disk used was at most 6 GB against 16–90 GB given.

## Dec 19: box unit prices, ancestor snapshot misses, and the pair-1218e verifier catch
- **What we measured:** month-to-date VM spend reached $55.14 against a $45.87 prorated allowance ($9.27 overage). Unit rates from the billing endpoint: Linux costs $0.004/vCPU-h plus $0.00225/GiB-h ($0.068/h at 8c/16G, $0.034/h at 4c/8G) plus $0.00011/GiB-h disk above 1,024 GiB included ($28.78 compute + $2.75 disk across 1,513 Linux VMs, all 8c/16G); macOS costs $0.50/h ($23.61 for 47.22 h on `mac-ergo`, including ~27 idle Sabbath hours because macOS VMs are non-suspendable with `autoSuspend: 0`, stopped manually at 21:44Z). On the Ergo box, landing `g588` folded 16 heads in 35 minutes across 6 parallel check boxes (`nb2fixpoint` critical path 883 s; lines 2–6 took 23–96 s). Per-landing snapshot refresh now keeps up across every land (`g581..g588`, 5.8–10.4 min each, `KEEP=6`), yet `row-worker` still missed `own_base` 52/53 times on Friday (median 217 s rebuild) and 1/1 after the Sabbath (237 s) because the selector checked exact `$base` then fell back to newest `main` instead of the newest *ancestor* snapshot in `KEEP=6`. `bin/ergo-nb2` is still built per box (96 s in `land-g588-2`). Yesterday's `r429 ~ 4291` column was confirmed a `tr -dc 0-9` parse bug gluing `"429"` onto `1` (fixed Dec 19; real 429s = 0).
- **What failed:** the runtime verifier `pair-1218e` caught a multi-location box-plugin supervisor loop before install — another location's supervisor reaped a live child's box and recreated it 4 times in 82 s so every tool call failed `box-not-ready` (fixed in `fca79050`, now running `pair-1219a`). Platform failures seen on Dec 18: `instabox resize --disk` returned HTTP 502 (leaving a judge row on 16 GB until disk filled), `create` from an older ready snapshot failed `operation_conflict` while a different snapshot was saving, and 63-char/no-dot box names fail with HTTP 400 only at create.
- **Still open:** size VMs by category (`4c/8G/20G` at $0.034/h for `trial-check` [15–19% CPU, 1.8–2.8 GiB], `batch-line` [12% CPU, 1.6 GiB], `mods` merge checks, and model-waiting `row-*`/`w-*`; `16c/32G` for `nb2fixpoint` and judge-heavy `std/ui` rows; remove unowned suspended `ergo-linux`; require `maxRunMinutes` on non-suspendable macOS VMs), select the newest ancestor snapshot via `git merge-base --is-ancestor`, warm `bin/ergo-nb2` and CLI helpers in snapshot refresh, and record `lane-vm`, `land-check`, `first_cmd_s`, and in-box OpenCode Go token spend.

## Dec 22: trial checks failing at setup

- **What we measured (24 h to 11:00Z):** 765 trial checks (49.3 box-hours, ready in 57 s median, 108 s p90) and 9 row workers (12.4 box-hours, 260 s builds, all missed their base), all 8 vCPU / 16 GB. Trial checks used 15% CPU and 2.3 GB at the median, 8.0 GB at p99, 15.1 GB at most. 10 numbered landings against 8 the day before.
- **What failed:** 51 trial checks ended in "setup exit 4" against 1 the day before, 26 of them in the last two hours, spread over many heads. The record keeps no reason.
- **Still open:** record the failed setup step's last line; size checks per line rather than all at once, because the top 1% would not fit 8 GB.

## Dec 23: checks sized from a day's samples

- **What we measured:** 264 trial checks (23.5 box-hours, at most 7 at once), no row workers, since those moved to ten slots on the host. Ready in 78 s at the median and 175 s at p90 (57 and 108 the day before). Memory 4.36 GB median, 8.06 GB at most; CPU 22% median; all boxes 8 vCPU / 16 GB.
- **What failed:** 7 box faults against 51, four of them still "setup exit 4" with no reason kept. Workers waited 1 to 4 hours for a host slot, and restarts cancelled the shells that were waiting.
- **Still open:** 4 vCPU / 8 GB for check lines whose recorded peak stays under 6.5 GB; heads waiting and chunk time are not recorded.

## Dec 24: runs moved into one box per lane

- **What we measured:** merges into the Ergo repository rose from 98 to 243 in a day, and the box bill by $99.54 (runtime $91.98, storage $7.55). That is about 1,350 box-hours at $0.068 for 8 vCPU and 16 GB (inferred from the bill). At the end 156 lane boxes existed, 86 running. 521 check boxes took 34.7 box-hours, median 12% CPU and 2.2 GB memory (p90 6.5 GB), ready in 62 s median.
- **What failed:** the boxes were made with no idle pause and hit the plan's limit of 200 running: 193 ran, 108 of them idle, and 19 heads got no box. A loop that pauses a box under its lane's lock after 15 idle minutes fixed it: 210 pauses, and later 79 busy against 7 idle. A paused box woke in 10 s.
- **Still open:** no lane box is in the per-box record, so the largest cost has no size, CPU or memory figures.
- **For Atlas:** a pool of machines needs its idle rule, its limit and its cost record before the first machine is made.

## Dec 25: the lane boxes are gone, and the bill's rise halved

- **What we measured:** the bill rose $49.08 in the day, against $99.54 the day before. 446 recorded boxes, 73 at once at the peak. A new purpose, the checks after a landing, took 127.9 of the 153 recorded box-hours and keeps no CPU, memory or disk figures. Check lines used 14% median CPU and 2.8 GB median memory on 8 vCPU and 16 GB, but one reached 15.7 GB.
- **For Atlas:** give every purpose the same record from its first box, and size by the peak of each line, not by the median of all.

## Dec 29: the plan ended and every box stopped

- **What we measured:** the provider moved the account to its free plan and stopped all machines at once. 69 creations failed and five long runs were cut. On the shared host the same check lines took 1,092 to 1,217 s against 331 to 521 s in a box, and 494 to 565 s against 234 to 298 s.
- **What held:** each check line fell back to the shared host by itself, and cut runs resumed from their exit files.
- **For Atlas:** read the plan and its limits as a health figure, and tell the owner when they change, before the first refused creation.

## Jan 1, 2027: builder plan restored under a $5/day cap, exact Linux rate measured, and an idle drainer box

- **What we measured:** upgrading the account to the `builder` tier (1,000 max machines, unlimited snapshots, 1 TB disk included, 2,500 starts/day) under an owner cap of `$5/day` for January exposed the exact Linux compute rate in `instabox usage`: `$0.004/vCPU-hour + $0.00225/GiB-hour` (`$0.034/h` for 4 vCPU / 8 GiB, `$0.068/h` for 8 / 16, `$0.136/h` for 16 / 32). Before the upgrade, 9 `trial-check` creates failed in 21 s. After it, one `16 vCPU / 32 GiB` drainer box (`after-drain-1`, forked from a 3.8-day-old snapshot) ran 6.65 hours (`$0.90`, 106.1 vCPU-h, 212.2 GiB-h) and passed 3 batch gate lines.
- **What failed:** the drainer script exited twice immediately when its place lock was held and left the `$0.136/h` box running and idle (a `$3.26/day` burn rate, 65% of the daily budget), and long-lived drainer boxes write no row to `boxes.tsv` (leaving ready time, build time, CPU, peak memory and disk unrecorded).
- **For Atlas:** every machine purpose—short row or long-lived drainer—must register in the same per-box ledger at creation and carry an automatic idle-suspend hook tied to its queue lock.
