# Update and install

Each host updates itself to one verified target: a fork commit and a mods commit, built and proven together. The running service and its open TUIs move to the new build without anyone closing a session.

Sources: `mods: README.md` (§The update, §Your daily opencode), `mods: mods/update/PluginPlatform.tla`, the mods git log, and the daily riffs.

## 1. What we built

- **One verified target.** An accepted batch verdict names both heads in one machine line, `Heads: dotfiles=<40-hex> fork=<40-hex>`. Orchestrate publishes them as one annotated tag (`refs/fleet/verified`), forward only (each head must descend from the current target's), pushed with a lease on the tag it read. A batch it does not publish says why, in the root's context and the run log. Prose, short hashes and a checkout's HEAD never count.
- **The check.** At start, every ten minutes, and when asked, each host fetches the tag and compares it with its installed record. A host already on a proven build of the target does nothing.
- **Build ahead in a tree.** The update fetches the target's commits without moving the live checkout. It makes the build's plugin tree (a checkout of the target's mods commit beside the build, installed and sealed), then stages the fork build from that tree, recorded `staged`. The live checkout never moves, because the running service and its TUIs hot-reload a plugin whose files change. A moved checkout once ran new plugins on an old fork for the 7 minutes of a build (Nov 19, README). Each process binds its own build's tree for its life. Builds are named `<base>-prime.<fork 8>.<mods 8>.tree`.
- **The handoff.** Once staged, it runs at once, held only by the Sabbath rest. In order:
  1. Read the running service's logins.
  2. Refuse, before any write, what cannot install safely: no tree, or a config listing old plugin entries.
  3. Record the build, point the launcher at it, and link `current.plugins` to its tree.
  4. Restart the service.
  5. Run the health check: every configured plugin loaded, the pool answering, and a login for each provider the configured models use. A provider with a login before the restart and none after fails like a plugin.
- **Rollback.** A failure or a failed restart rolls back at once to the last good build, which is never overwritten. The run ends proven (exit 0), rolled back (exit 2) or given up (exit 1). A failed target is rejected on that host until another target comes.
- **What a restart does to work.** Running turns and subagents are cut, and the server resumes them with a note to continue without repeating completed work (up to ten times per turn). Running shell commands do not survive. TUIs reconnect by themselves. Sessions are never closed, reopened or nudged.
- **Plain-Bun commands** (the `cmd/` CLIs and daily) are declared with their packages and a probe, and run from the installed tree, never from a synced checkout.
- **The daily run** (`bun run daily`) builds the fork, merges upstream OpenCode, writes each host's config (agents, roles, kernel engine, subagent depth), and restarts. After each daily riff, the root queues one upstream merge as a unit.

## 2. Rules and proofs

- Plugin trees and builds: TLA+ `mods: mods/update/PluginPlatform.tla`; invariant I5 (each process holds exactly its build's plugin list), in `mods: mods/update/model.test.ts` `plugin trees`.
- Imports a host provides (`effect`, `@opencode/plugin`) and the platform floor: `mods: scripts/runtime-imports.test.ts`; the tree's probes: `tests/cli-tree.test.ts`, `tests/cli-tree-installed.test.ts`.
- Every TUI plugin is listed in the tree's config: `mods: scripts/daily-configure.test.ts`.
- The update badge on a real TUI: `mods: tests/update-badge.test.ts`.

## 3. What we measured

- **Upstream drift is large.** The fork merged 4,993 upstream commits on Dec 13 and 162 on Dec 14 (fork log, measured). That is why the verified pair, not "latest", is what installs.
- **Restarts cost caches.** Each install's restart breaks every warm session's cache. The ledger judges a session's first request after a restart as `restored`, naming the changed segment, so restart cost is measured, not guessed (see cache-efficiency.md). The Dec 15 install went fleet-wide at about 00:08Z, and its fixes showed in the same day's numbers (riff Dec 15).
- **Build size:** each build is about 200 MB; a proven handoff prunes the builds nothing needs (README).

## 4. What failed, and why

Each of these comes from the README's dated notes (measured at the time):
- **Plugins loaded twice** (Nov 20): a service started where a tree was made beside a running binary bound both plugin lists, and all 25 tree plugins failed with "Duplicate plugin ID". Rule: never make a tree beside a running binary.
- **Each new TUI restarted the service** (workbox, Nov 18), because a staged build's client replaced the shared service. Rule: the launcher moves only on the record's writes.
- **The Queue sidebar dropped out of every TUI** (Nov 20) when a plugin was missing from the tree's TUI list. Rule: the list is derived, never kept by hand.
- **Retired engines strand sessions.** After Luau's retirement, sessions stored on the Luau agent needed the agent kept defined, so they would still open (`aff31f76`, `9a77116c`). Rule: an install lists every agent an overlay ever defined.

## 5. Still open

- Workers started from the command line do not survive the restart: they die with `ECONNRESET` (update-install.md §7.1); the remedy so far is a rerun in the lane.
- Running shells die with the service (Atlas ui.md §4.2 has the same fault).

## 6. For Atlas

Atlas documents: `docs/specs/atlas/spec.md` §3 (cutover and restart) and `docs/specs/atlas/machines.md` M14 (cutover) and M13 (restart).

- **Atlas already has** a better restart: a live server-to-server cutover with handle and file-descriptor transfer, a single owner, safe rollback before commit, and at most one wake across the handover. That removes our two worst faults (cut turns, lost shells).
- **Adds:**
  1. *A verified-target record*: one forward-only, leased record naming every component's commit, published only from an accepted verdict. Hosts install only that. Atlas's cutover says how to swap a binary, not which binary is allowed.
  2. *Build ahead, stage, then hand off*, with the old build kept as the rollback target and a per-host rejected list.
  3. *A health check after cutover* that includes provider logins (a lost login is a failure; a login that never existed is a report, not a rollback, since a rollback cannot bring one back).
  4. *Upstream merge as a daily unit*, verified like any other.
  5. *Retired roles and engines stay readable*: stored sessions keep opening after a retirement (Atlas already does this for planner rows: `RetiredRolesStayReadable`).
- **Do not copy:** plugin trees, `current.plugins` links, the launcher record and adjacent config. All of them exist because OpenCode loads plugins from files at run time. Atlas is one binary plus modules.

## 7. Added Dec 16

### 7.1 Command-line workers die with the server
- **What happened** (measured; the orchestrator's work record of Dec 15): workers started from the command line (`opencode run`) died with `ECONNRESET` when the server restarted for an install. Unlike subagents, nothing resumed them.
- **Cause** (inferred): a command-line run is a client of the server. The restart drops its connection, and nothing records it as work to resume.
- **What we did:** rerun the worker in its lane after the restart.
- **Rule for Atlas:** every agent run, however it was started, is a session the server owns and resumes after a restart. A client's connection is never the only record that work is running. (proposed)

### 7.2 A red land leaves main merged into the lane
- **What happens** (measured, by reading the land script `land-one.sh`): a land checks that the lane is at the head it was given, merges main into the lane, then runs the merge check. When the check is red, nothing is pushed, but the merge commit stays on the lane. So the lane's head has moved, and the next land, given the old head, stops with "lane head moved".
- **Evidence:** on Dec 16, three lanes carry two or more "Merge origin/main" commits each (`spent-window-hold-names-its-window`, `google-plan-is-its-own-pool`, `tui-shows-work-not-plumbing`; mods git log).
- **Rule:** after a red land, the next land names the lane's new head. For Atlas: a land that fails either rolls its merge back or records the new head on the lane, so no one has to read it off the branch. (proposed)

## Dec 17: an install on a "one finding" verdict, and a 470-commit upstream merge
- **What happened:** the owner chose to install a pair whose verifier verdict was "issues" with one finding (a held subagent drawn as finished inside a digest). The install took six minutes across three hosts. The same morning the fork took 470 upstream commits in one merge: nothing of ours dropped, two upstream features broken by the merge and fixed (an automation wake that deadlocked inside our admission transaction; a goal review that missed input still in the inbox), one new upstream feature behind an off flag not ported onto our replaced shell tool.
- **Rule for Atlas** (proposed): every difference from upstream is a named seam with its own test, so a merge reports per seam "kept, upstream's taken, or conflict", and the cost of carrying a fork is counted per merge (here: one worker, about half an hour, then a verifier).

## Dec 23: what a restart costs beyond the restart

- **What we measured:** five installs in 24 hours. A restart cancels running shells, and each cancelled shell's notice wakes its session. 310 such notices in the day (restarts and deliberate stops together) were followed by 1,041 turns before the next input: an upper bound on waste, since many restarted work that was still needed.
- **What failed:** one worker woke 6.3 hours after its lane had merged and been deleted, and spent five turns finding that out.
- **Still open:** reap an ended worker's shells, and hold a cancelled notice for a session that was not waiting on it.

## Dec 24: one install, and a reboot that was not needed

- **What we measured:** one install restarted three stores in 2 minutes and broke no running session's prefix. Eight sessions still woke for a cancelled shell with an expired cache in the day (0.83M written, an upper bound).
- **What failed:** a host was read as frozen when the observer had lost its own network routes, and it was rebooted. Nothing in git was lost, but 18 jobs, 3 loops and every worker call were restarted by hand.
- **What failed:** the updater printed a cured health failure 74 times as if it were current.
- **For Atlas:** never act on "that host is frozen" without a second vantage point, and store a verdict with the condition that ends it.

## Dec 28: one install woke 84 idle sessions

- **What we measured:** one install on three hosts cancelled the background shells it found, and each cancelled shell started a turn in its session. 84 of those sessions had been idle for over an hour: 536 requests, 112.9M prompt tokens and 2.18M written before they went idle again. Some of that was work they picked up; 25 needed two requests or fewer (0.84M written). One had been idle for 30 hours and answered that its work was finished.
- **What held:** the merge with 1,150 upstream commits went in as one change, and four runs of the built pair found three faults before the install.
- **Still open** (since Dec 23): watch a living background command again after a restart, tell a lost one at the session's next turn, and start a turn only where the session's unit is still open.
- **For Atlas:** a restart is not an event for an idle session. What it lost is a fact to read later, unless open work waits on it.

## Dec 29: idle roots stay idle, waiting workers still wake

- **What we measured:** with the new rule installed, a restart woke 4 sessions on one host and 7 on another. On the third, two installs woke 69 and 57 workers with open work, nearly all idle for 3 to 12 hours: 614 requests, 132.6M prompt tokens and 1.95M of expired cache written again. 110 of the 147 background shells lost there were loops that slept until a queued run's exit file appeared.
- **What failed:** the first two built pairs of the change. One lost cause gave a session two turns, because the host's notice and the plugin's letter each started one.
- **Still open:** those waits should be durable monitors, which a restart does not cut.
- **For Atlas:** a wait is a record the server keeps, never a process. Then a restart loses no wait, and nobody is woken to start it again.
