# Orchestration

One root orchestrator per repository plans units, and role subagents implement and verify them in their own lanes. A unit lands only after a verifier has run the built result. This file covers the roles, the record of work, and the load limits we learned.

Sources: `mods: README.md` (§Orchestrate, §Commitments, §Queue, §Background questions, §The update, §Checks), the orchestrate skill's worker protocol (`protocol.md`, `references/run-rules.md`, `references/trail.md`), the Dec 15 unit folders (requests and findings of `pair-1215b`, `fork-history-decoded-once`, `keep-warm-holds-cache-lifetime`, `pool-worth-read-is-bounded`, `second-look-unwraps-shell-quotes`), the daily riffs, and the mods git log.

## 1. What we built

- **Roles.** `orchestrator` is the only primary agent and the default for a new session; build and plan are hidden. Its rules sit in its prompt (`mods: mods/orchestrate/orchestrator.md`), so a root never loads a skill for them. The role agents are `implementor`, `verifier` and `worker`. The planner role was retired on Nov 28: the orchestrator writes each unit's goal and Done line itself. Every role runs on the newest Claude Opus; a verifier only on Opus.
- **Units and acceptance laws.** An implementor shows the unit's acceptance law red at the base, builds until it is green, and runs only the checks its change reaches. It writes `round-N-request.md` with a stat block (verdict, digest, head, checks with exit codes, items left with why) and runs a checker on it until the checker exits 0. A verifier never reviews code. It builds the head in a clean checkout, runs it on the real surface, and files only what a run proves (`round-N-findings.md`: `pass`, `issues` or `blocked`).
- **Lanes.** `orchestrate({ action: "lane", unit, purpose })` makes or answers the unit's copy-on-write workspace on its branch, marks the branch as that lane's, and keeps the purpose (80 characters at most) as the branch description. `orchestrate land` lands the named or ready units. A land refuses a lane moved to another branch, or one stopped mid-rebase.
- **The merge check.** `gate --merge <base>` lints and typechecks the changed packages and their dependents. It runs only the tests the change reaches: by import, by `// @reads <glob>`, and by package dependents. The acceptance tests (real OpenCode) run within a 60 s budget, cheapest first, and the rest are *owed* by name to a later deep run (`accept:owed`). A host ledger keys each pass by what the file loads, so an unchanged file is not run again within 24 h.
- **The verified pair.** A fork commit and a mods commit are verified *together* on a batch; the verifier runs the built pair. The accepted batch's one machine line `Heads: dotfiles=<sha> fork=<sha>` is published as one annotated git tag (`refs/fleet/verified`), forward only, pushed with a lease. Each host installs exactly that pair (see update-install.md).
- **Commitments.** What a run owes is one SQLite record per repository per host: one commitment per promised outcome. Reasons are data (a class and a pointer the plugin checks). A commitment lands only when the land event's commit is on the default branch. Standings (unowned, orphaned, overdue, due, held) are computed at each read, never stored. Workers file `follow_up` instead of prose Follow-ups.
- **The queue** is the session's live plan: items with a state (`needs-you`, `running`, `waiting`, `scheduled`, `next`, `done`), links `after` and `on: { accepted: …, changes: … }`, and the subagent session doing each item. It is the record of work in flight that a replacement root reads.
- **Questions climb one level.** A subagent asks its orchestrator (`ask_orchestrator`), and only a root asks the owner (`ask_user_async`). Every question carries the assumption the asker continues on, so nobody blocks. The letter nudges the parent to answer from the documents (AGENTS.md, principles, the run's ledger) first. The answering tool is `answer_subagent`.
- **Decision trail.** A long run appends one TSV row per decision (time, phase, decision, why, evidence pointer, result) and never edits a row. It is the first thing a replacement root reads.
- **After a compaction** a worker re-reads its brief and `state.md` and goes on; the protocol says a compaction does not end a step.
- **Swarms of cheap-model workers** (the daily riff runs on a Gemini plan model; workers start in the background in batches): each worker gets a whole brief as a file, a slot, and a hand-back ref; the root checks one or two of the worker's numbers before filing. The run hit the 20-entry wake and job caps 29 times on the Linux box in one day (riff Dec 11), so the cap must scale with the swarm.

## 2. Rules and proofs

- Land steps and lock: TLA+ `mods: mods/orchestrate/LandSteps.tla`, `AcceptLock.tla`; ledger journal: `LedgerJournal.tla`; a root's turn: `RootTurn.tla`.
- Pool admission for starts: `mods: mods/pool/LaunchRound.tla`, `PoolLaw.tla` (see pool.md).
- Primary agent: `mods: tests/primaries.test.ts` across a restart; `tests/orchestrator-tab.test.ts`.
- Acceptance tiers: `mods: scripts/accept.test.ts` fails a file that asserts a time bound without the one-at-a-time marker.
- Verified target: `mods: mods/orchestrate/git/fleet.ts` (forward only: each head must descend from the current target's).

## 3. What we measured

- **Run-based verification finds what unit tests miss.** `pair-1215b` r1 (Dec 15) built the pair and probed it, and found two failures the units' own tests had passed. First, after one failed history read on a connection, every later read on that connection died, for every session. Second, a usage-revision read scanned every key, blocking the server loop 80 to 114 ms at 50k keys and about 400 ms at 200k. Round 2 passed after the fixes, with 304 injected failures: 296 clean, and the 8 reds equally red with the cache off (measured, findings files).
- **Ceremony errors**: `commitments` failed 25 of 40 calls (Dec 10), 66 of 165 (Dec 12), 76 of 206 (Dec 13) and 73 of 200 (Dec 15). `ask_orchestrator` rejected 25 of 156 for headers over 30 characters (Dec 11). `orchestrate` errors went from 53.1% to 0% after receipt paths were fixed (`46556d6b`). `work` errors went from 56.3% to 0% (Dec 13 → 14). All measured, riffs.
- **The planner's removal** cost nothing in outcomes: 86 files changed, +592 −2299, and every unit since ran without it (Atlas spec.md R0.6, measured Nov 29).
- **Red hand-backs**: one lane reached land red with no gate receipt (riff Dec 10).
- **Load (measured, riff Dec 15):** the Mac's 1-minute load reached 147 to 204 on 12 cores during swarms (Dec 13 to 15).
  - Dec 15, 05:56Z: the Mac rebooted with 26 GiB of swap and a full disk. The log showed memory retention skipped while 4 sessions ran, a 14.6 s snapshot save and a 48.5 s event-loop stall first.
  - The outage lasted 7 h 26 min. It expired 7 warm caches (1.32M write tokens) and wiped the swarm scratch kept under the OS temp folder.

## 4. What failed, and why

- **Scratch in the temp folder.** Unit folders, land scripts and swarm bases under `$TMPDIR` were lost on the reboot. Durable state belongs under a state directory with pruning (proposed Dec 15; the unit folders now live under a state directory).
- **A message before a worker's first prompt replaces that prompt.** It happened to this hand-off's own worker on Dec 15: a follow-up sent right after the start arrived as the only message, and the brief never reached the worker (measured, this worker's own session). Rule: deliver a start's prompt before any steer, or queue steers behind it.
- **An install restart cuts what runs.** The restart cuts running turns and subagents (resumed by the server's note, up to ten times a turn) and does not keep running shell commands (`mods: README.md` §The update). Workers started from the command line (`opencode run`) were lost (per the brief; no incident record found in the sources).
- **Strict schemas without defaults** turned harmless omissions (a missing `reason_class`, an extra field, a 31-character header) into retry turns. The fixes default what is unambiguous and name the exact fix otherwise (`dd3ebf9e`, `c08f68c5`).
- **Lanes off their branch**: a lane reused for another unit's branch landed the wrong work until lanes were marked on the branch (`branch.<b>.orchestrate-lane`).
- **A worktree instead of a copy-on-write workspace** was made 3 times on the Linux box (riff Dec 11). 0 times on Dec 15. No mods guard commit was found; the rule stands in AGENTS.md.

## 5. Still open

- `commitments` errors stay near 36% (receipt envelope paths, `decide` versus `defer` classes).
- A green gate receipt is not yet enforced by the runtime before an implementor hands back `ready` (proposed Dec 10). The request checker covers the stat block, not the receipt's freshness.
- Bounded retention while sessions are busy (proposed Dec 15).

## 6. For Atlas

Atlas documents: `docs/specs/atlas/units.md` §15 `ATLAS-ONE-MACHINE` and §16, `docs/specs/atlas/spec.md` §0.1 (R0.1 to R0.8) and `docs/specs/atlas/machines.md` (M8 bounds).

- **Atlas already has** one unit machine (implement, verify by running, land), no planner, affected-by-default verification with sound reach (R0.3), measured margins (R0.4), run-based verification fed by incidents (R0.5), and commitments in `modules/orchestrate`.
- **Adds:**
  1. *Verify the pair, publish one target.* A unit that spans the runtime and its plugins (in Atlas: the binary and its modules) is verified as one built pair. The fleet installs only a target published as one forward-only record with both heads. This is not in units.md.
  2. *The hand-back stat block, machine-checked* (verdict, head, checks with exit codes, left with why) before `ready` counts.
  3. *Lanes marked on their branch*: a land refuses a lane that moved, and a lane is one unit's for life.
  4. *Owed acceptance*: a time-boxed land run, plus a ledger of passes keyed by input, plus named owed files for the deep run. R0.3 covers the cache; owed-by-name is the missing half.
  5. *Questions climb one level*, each with an assumption, and are answered from documents first. spec.md §7 has async-only questions but not the one-level climb or `answer_subagent`.
  6. *A start's prompt is delivered before any steer* (a law for M1 or M4: `FirstPromptBeforeSteer`).
  7. *Load limits as admission*: swarm size bounded by host memory and swap, not by a count alone. Durable scratch, never the temp folder. Retention that still runs while sessions are busy.
  8. *A decision trail* per run (append-only TSV with evidence pointers).
- **Do not copy:** the run tables read through a status script, the rift and workrift naming rules for Mac versus workbox folders, and the `(lane: <path>)` note parsed out of a subagent's description. These exist because OpenCode has no unit object. In Atlas a unit and its lane are records.
