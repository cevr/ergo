# Testing practice

How we proved the mods. Run-based verification, and models with teeth, caught the failures that mattered. Unit tests and reviews did not.

Sources: `mods: AGENTS.md` (§Specs, §Checks), `mods: ARCHITECTURE.md` (§Tests), `mods: README.md` (§Checks), `mods: scripts/spec.ts`, the orchestrate worker protocol, the Dec 15 unit findings, and a count of the repository's files (Dec 15).

## 1. What we built

- **Stories.** Each mod's aggregate is a decider `{ initial, decide(state, command, now), evolve }`, and `decide` is pure. Stories test it as given events, when a command, then the events, the rejection or a view's state (`mods: decider/story.ts`). They cover the happy path, every rejection and every policy reaction.
- **Laws.** Each contract (`Context.Service`) has a `laws.ts`: the cases every implementation owes, run against the in-memory and the real implementation alike.
- **Plugin seam tests** run the composition root over in-memory layers with explicit state and failure controls. No module mocks, spies or `beforeEach`.
- **TLA+ with teeth.** A unit needs a spec when its state is changed by more than one actor in an order nobody controls (across processes, restarts, timers, retries, faults). Rules:
  - One invariant per promise, named for the promise.
  - Faults are actions. There is no timing guard in the model.
  - Each spec keeps mutant configurations, the design before its fix or without its guard, marked `\* expect: <Invariant>`. The check is green only while exactly those invariants break.
  - Checked exhaustively by `everystate`, under a 5 s budget for all specs in the gate. `--changed` checks only the affected specs.
- **Conformance.** A kept scenario that records the real system's events turns them into a trace and asserts the trace is a behaviour of the spec (`mods: tests/spec-trace.ts` `conformTo`).
- **Simulations with seeds.** Pure models have property tests over generated histories: the dock caret over 300 seeds, Leaf review histories per seed sized to a CPU budget, subagent reports over generated tasks, prompts, interrupts, shells and a restart (fork `c625269188`). There is also a simulated TUI with golden frames (`mods: sim-tui/`).
- **Scenarios against a real server.** `opencode-drive` runs a real OpenCode with a scripted model and drives it end to end, writing frames, requests and media. Kept scenarios are acceptance tests (`mods: tests/*.test.ts`).
- **The gate.** `bun run gate` runs, in order: lint and the import fence (oxlint `no-restricted-imports` per context), the Effect debt ratchet, the typecheck, the tests outside `tests/`, then the repository laws. Only the gate blocks a push.
- **Merge check and owed acceptance**: see orchestration.md. Acceptance files are tiered `land` or `deep` by a marker in their own text. A file that asserts a time, rate or CPU bound must be marked one at a time. Passes are kept in a host ledger keyed by the file's inputs; a red that passes on one retry under load is named a flake.
- **Verifier probes.** The verifier writes its own probes against the built pair: failure injection at every SQL statement, 200k-key stores with a 5-minute soak, a stub provider that drops a stream. It files only what a run proves.

## 2. Counts (measured, Dec 15, file count of the mods repository)

- 27 TLA+ specs with 86 configurations (designs and mutants), beside the mods they model.
- 883 unit and seam test files under `mods/` and `cmd/`; 213 simulation test files.
- 77 scenarios; 162 files in `tests/` (acceptance and fixtures).

## 3. What we measured

- **The verifier found what the tests missed.** `pair-1215b` r1 found two real failures in units whose own laws were green: a poisoned history-read connection, and a worth read blocking the loop for about 400 ms at 200k keys. Round 2 proved both fixed with 304 injected failures and a 5-minute soak (findings files, measured).
- **Spec teeth caught design faults before code:** keep-warm's mutants. With no cancel, a ping goes inside a turn. With a volatile schedule, a restart loses it. With the send before its window is written, a stop pings twice. Each is a kept, failing configuration (`mods: mods/cache/KeepWarm*.cfg`).
- **Timing assertions fail on load.** A green TLA+ land was failed at 5,001 ms against a 5,000 ms limit (riff Dec 11). Atlas R0.4 has the margin rule. Here, timing waits in scenarios were replaced by law checks (`970c2142`), and time-bounded files are run one at a time on a quiet host.
- **A green per-unit receipt** over a dock change turned five end-to-end tests red after the land (Atlas spec.md R0.3, measured Nov 29). That led to reach by `@reads` and package dependents, not imports alone.

## 4. What failed, and why

- **Tests by import alone missed readers.** Tests that read a surface without importing it (a TUI scenario reading a plugin's output) did not run. The fix: `// @reads <glob>` and `// @reads all` declarations, and package-dependents, in the merge check.
- **Scenario fixtures that sleep** went red under load. Rewritten to await each step's event (`cc0b37fb`).
- **The scripted provider** modelled only the refusal already known. Atlas has this as R0.5: feed each incident's exact shape back into it. The verifier's stub could not send a real 429, so that path ran only in a seam test (`pair-1215b` r2, Left).
- **A base with stale installs**: the verifier had to run `bun install --frozen-lockfile` before building, because the base's install was stale (r2). A lane's install must follow its lock file.

## 5. Still open

- The fork's core suite has 3 to 4 reds that are also red at the base on the Mac (r1 and r2). They are not the units' failures, but they are owed.
- The verifier's 429 stub (above).

## 6. For Atlas

Atlas documents: `docs/specs/atlas/machines.md` (14 Ergo machines, 203 laws, witnesses and mutants) and `docs/specs/atlas/spec.md` §0.1 (R0.3 to R0.5).

- **Atlas already has** model checking with mutants (`ergo test`, `ERGO_FALLBACK=off`), every model red first, affected-by-default verification, measured margins and incident-fed scripted providers. This is the same practice in Ergo.
- **Adds:**
  1. *Conformance of real traces* to each machine: a kept scenario's events checked against the model. machines.md checks the models but does not say that real runs are replayed against them.
  2. *Owed acceptance by name*, with a pass ledger keyed by input, and a time-boxed land run.
  3. *A one-at-a-time tier* for any test that asserts a time, rate or CPU bound, enforced by a test that reads the test files.
  4. *Verifier probes are artifacts*: failure injection at every statement of a storage path, plus large-store soaks, kept beside the findings so the next unit can rerun them.
  5. *The domain fence as lint*: pure domain files may import only their own concept and contracts, checked by a rule that was broken once on purpose to prove it fails.
- **Do not copy:** `OPENCODE_DEV` fork linking, the per-file process groups and leak checks for real OpenCode servers, and the Effect debt ratchet. These exist for a TypeScript plugin repository over a forked host.

## 7. Added Dec 16

### 7.1 The merge check missed what a change could break
- **What happened** (measured; unit `merge-gate-runs-what-a-change-can-break`, mods `da1b99ed`): main stayed red for about 11 hours behind three green lands. The merge check ran a test marked `@reads all` only when that test's own package changed. Its package rule followed one workspace link, where the broken test was two away. And `bun test --changed` never sees a plugin loaded by path. A replay of one of those lands' own check picked 789 tests, and the red test (`cmd/prime/prime-dock-held.sim.test.tsx`) was not among them.
- **The fix only widens:** the old rule is kept whole. Every `@reads all` test runs on every change, plus every test whose load reach (imports, exports, files named in code, plugin folders loaded by path) holds a changed path. The new set contains the old one by construction. `gate --deep` after a land saves its failed files, and `--merge` names the base's red tests in its set.
- **The cost** (estimated from the selector over three Dec 16 lands): 806 → 979, 475 → 838 and 550 → 855 tests, up to about 1.8 times per check. The 315 `@reads all` tests drive most of it; narrowing them is proposed, not built.
- **What followed the same day** (measured): the wider runs, under load, surfaced three test races, each in a different land, and each was fixed at its cause in the test:
  1. A test waited a fixed 5 ms of real time for the pool's reading consumer to take a published reading (`1e3f4473`). Now it waits until the pool asks for the next reading.
  2. A test's reads raced a real 300 ms timer against a spawned command (`31de6f61`). Now the reads run on a test clock, and only the hanging command times out.
  3. A test started a file write without waiting for it, so the code under test could read a home with no login file (`4977ff59`).
- **Rule:** a wait in a test waits on the event, never on a time. A merge check's selection only ever widens, and a red at main after a green check is a selection bug to fix before anything else lands. (measured)

## Dec 31: wall-time scenario failures and 84-minute red merge retries

- **What we measured:** three consecutive merge-check attempts on a joined branch failed overnight at 84 minutes (`5,057 s`) each, blocking all lands for 24 hours. In the third run `owed` ran `3,223 s` green before `scenarios` (`1,006 s`) failed on one wall-time check (`-1,619 ms`); earlier, an iOS simulator on the same machine turned four merge checks red on wall-time laws, and a lagging load average misjudged when the machine had settled.
- **For Atlas:** scenario laws judge virtual or causal order rather than wall-clock deadlines; and a retried merge gate runs the branch's previously failing line first and fails fast before the long acceptance sweep.
