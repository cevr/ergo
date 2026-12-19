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
