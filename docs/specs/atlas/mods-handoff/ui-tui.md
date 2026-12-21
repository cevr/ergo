# UI and TUI

The Prime look: a dark terminal UI over OpenCode, made from Prime Agent's palette and agent rows, fx's rail composer and call trees, and our own dock. Atlas's `ui.md` already holds the rules as of late November. This file adds what changed since, and what the measurements say.

Sources: `mods: README.md` (§Prime, §Emphasis, §Background questions, §Queue, §Wakes), the mods and fork git logs (Dec 1 to 15), `mods: notes/perf-many-sessions.md`, the daily and weekly riffs, and the proposals file the riffs feed.

## 1. What we built (since Atlas ui.md)

- **The dock lists units, not agents.** Under the composer, there is one row per orchestrate unit the family's subagents work: the unit's name, a mark per stage (plan, implement, verify: `●` passed, `◆` current, `○` ahead, each in its own column), the stage's word, `×N` while N agents work it, the model, the age, and what its newest agent does:

  ```
  dock-routes  ●──◆──○  implement ×2  opus high  12m  running bun test
  ```

  A unit is `landed` once its lane landed, and `done` when its agents ended and it names no lane. Only units with a live agent show. Ctrl+O shows the finished ones. Units being worked come first, then those waiting on the owner or held. (`mods: mods/prime/units.ts`, `rows.ts`)
- **The dock's height is fixed** at its tallest tab (up to six rows, plus a line). Moving through tabs, the caret entering, or Ctrl+O never moves anything above the dock (`dockHeight`; `cmd/prime/prime-dock-still.sim.test.tsx`).
- **Nesting on a phone.** Subagents nest in the dock's list on narrow screens too, and a finished parent is kept while its descendants run (`45e9f642`, `67fb11a7`).
- **Notices fold.**
  - A shell's stop notice joins the call group above it (`e1c12c66`).
  - A stretch of work and its notices is one activity row (fork `9c873e6ffb`, `a899d410ab`).
  - A run of notices folds into one line that tallies them by kind (`f2c5a2b3`, `a72184a8`, `90424caf`).
  - The map line counts a run's notices (`a0b30719`).
- **Cell headers.** A kernel cell draws as the tool calls it made, under its `description`, else a header derived from what it ran (`Read 2 files · ran 2 commands`; `ec4ab887`).
- **Three detail levels.** Ctrl+O steps the transcript through three levels; the packed overview level was dropped (`c42926ac`, `030b3d5b`). A compaction's summary opens and closes with the host's own fold (`0989b0ee`, fork `de6dcc8c2d`).
- **The clock and corner readings.**
  - Each finished turn ends on a right-aligned faint row with its end time in the owner's zone, plus the host's time when the offset differs (`turn-time.ts`).
  - The model line reads `claude-opus-5-5 · 64k (32%)`.
  - While the service's version differs from the TUI's, a quiet `update available · restart to update` shows, with `upstream +N · merge blocked` when upstream OpenCode is ahead and the last merge stopped (`mods: mods/prime/update.ts`).
- **Held rows count down.** A latched or held subagent row says how long is left (`f30f8c04`). A question to the orchestrator marks its asker blocked (`2b638769`).
- **Leaf review hand-offs.**
  - `leaf_review_plan` and `leaf_review_changes` hand a plan or a diff to the owner in Leaf. His verdict reaches the session once, across a restart (`52dd1515`).
  - Reply paths, commits and pull requests open in Leaf, and a Leaf link opens beside the pane in Rex (`a1b04add`, `c45cb8cb`).
  - Leaf verdicts, mail and queue answers steer a running session again after a regression (`c566c76d`, Dec 15).
- **Sideshow** is where prototypes and choices go for the owner to see (dotfiles AGENTS.md, Visual progress). The mods only read its sessions (`ea7e4fc4`).
- **The queue left the dock.** The Queue tab that Atlas ui.md §1.8 describes is gone: the dock shows nothing of the queue, and the sidebar section is not installed (`mods: README.md` §Queue). The queue is read by agents and over RPC only.

## 2. Rules and proofs

- Every dock rule has a simulated-TUI test at fixed sizes (`cmd/prime/*.sim.test.tsx`, goldens in `mods: sim-tui/golden/`) and a scenario on real OpenCode (`mods: scenarios/prime-*.ts`, `tests/prime-*.test.ts`). Atlas ui.md names most of them.
- The dock caret: a pure model with a 300-seed property test (`mods: mods/prime/dock.test.ts`).
- Leaf review life cycle: TLA+ `mods: mods/leaf/LeafReview.tla`, with histories per seed and a restart-before-verdict journey.

## 3. What we measured

- **The TUI freezes from its own JS.** With 171 sessions in a tree, the TUI's main thread sat at 80 to 88% of a core, and the server at 13%. 62 to 93% of the TUI's time was in `drainMicrotasks` and 23 to 25% in Solid store proxies. Drawing and layout took 0.1 to 0.9%. Our subagent rows cost 3.1 to 5.1 ms per streamed token with 170 unloaded children, 44 ms with 100 messages each, and 92 ms with three consumers. (`mods: notes/perf-many-sessions.md`, measured on the workbox, Nov 6). Fix: a family's rows re-read only the child an event names (`2e6ee4bd`, Dec 14).
- **Blank headers:** 59.9% of cells had no description over a week. After `ec4ab887`, 38.3% were still blank on Dec 15 because only timed cells got it; `c017ce0e` (Dec 15) attached `metadata.title` to untimed tool cells as well, cutting blank undescribed tool cells to 0.5% after install on Dec 16 (3,560 of 3,572 titled; narrow composer short forms `86328d5a` and dock-only scroll indicator `6c94ff0f` also landed).
- **Focus key-to-paint:** 3.7 to 5.5 ms; the "slow" feel was a content shift (Atlas ui.md §2.14, measured).
- **Leaf use:** `leaf_review_plan` was called once in the week to Dec 13 and `leaf_review_changes` never, so both were folded out of the catalog on Dec 13 (`05771f70`).

## 4. What failed or was reverted, and why

- **Subagent questions as their own rows** were reverted to call rows and host notices (`665fb4b2`, Dec 12). Nine `fix(questions)` commits in one week went into holding a blocked ask across cuts and stops (`bac73223` … `9ef746d4`). Rule: a question's hold lives on the asker's call, not in the UI.
- **Things the owner rejected**, recorded in the README and Atlas ui.md: a popup panel for the dock, a fill highlight on focus, a Queue section in the sidebar, and stale "waiting" rows. Atlas ui.md §2 lists the fixes.
- **Plugin seams fell short.** Each new look needed a fork hook: 13 are listed as upstream issues in Atlas ui.md §3.1, and more came since (`session.message.notice`, an activity-row layout, the compaction fold). Prime's typecheck fails on a fork without the slot. Every upstream merge (4,993 commits on Dec 13 alone, fork log) risks those hooks.
- **The Rust TUI probe**: the fork carries upstream's Rust client (`packages/cli-rs`), and our only commits there are parity fixtures and regenerated event lists (`300abf5f49`, `082309ce68`). A probe was run on Dec 15; its result is in §7.1 (corrected Dec 16: the first delivery said no probe report was found).

## 5. Still open

- Pi's frame pacing and dirty-skip, and upstream's stream discard and resync on wake, are not ported (proposed weekly Dec 13).
- Clear unanswered question and steer holds on a force-stopped run (proposed weekly Dec 13).
- The fork's question-form fixes for own-answer rows exist (`f0ccbfd1fc`, `04857daed6`, Dec 2), but the run's queue still listed them open on Dec 13. Their install state is not checked here.
- Landing summaries (Atlas ui.md §4.7): not built.

## 6. For Atlas

Atlas document: `docs/specs/atlas/ui.md` (and spec.md §8, M12 `tui.ergo`).

- **Confirms:** ui.md §1 and §2 still hold. "The UI keeps no truth of its own" is the rule every later fix followed.
- **Contradicts:** ui.md §1.8 (the Queue tab) and §1.5's tab list including Queue. The queue left the dock; drop them or mark them optional.
- **Adds:**
  1. *Unit rows with stage marks* in place of agent rows, as in §1 above. This also makes ui.md §4.7's land summary natural: the row turns `landed` and carries the stat line.
  2. *Notice folding*: one activity row per stretch of work, notices joined to the call they end, runs tallied by kind.
  3. *A fixed dock height*.
  4. *Derived cell headers* as the default, never a model obligation.
  5. *Plan and diff review in an external reader* (Leaf), with the verdict delivered once across restarts.
  6. *Render cost bounded by the event*: a row re-derives only for the child an event names, and the TUI's reactive store must not run per streamed token over the whole family.
- **Do not copy:** the fork slots and hooks (`session.composer.queued`, `session.message.compaction` and the rest), the opentui inline Markdown hook used for chips, and the per-plugin TUI load order. Atlas owns its renderer.

## 7. Added Dec 16

### 7.1 The Rust TUI probe: Prime does not fit the native client
- **What happened.** We built the native client (`opencode-native`, the fork's Rust TUI) and tried to load our TUI plugin (Prime) into it.
- **Evidence** (measured; the orchestrator's work record of Dec 15, which carries the probe's result; the probe's own report was not kept):
  - `opencode-native` builds in 4 m 18 s.
  - Prime fails at setup with `context.ui.layout is not a function`.
  - With a shim for that call, only the dock, the composer's lines, the home footer and the keys show.
  - The native client has no message or part slots and sends no hover events.
  - Carrying all of Prime over was estimated at 5,000 to 9,000 lines (an estimate, not a count).
- **Cause** (inferred): the native client offers a much smaller plugin surface than the TypeScript TUI. Everything Prime draws inside the transcript (unit rows, cell headers, notices) hangs on message and part slots it does not have.
- **Rule for Atlas:** a UI that plugins extend needs slots for the transcript itself (per message and per part) and hover and pointer events from day one. A client that only offers chrome slots (dock, composer, footer) forces a rewrite of everything that draws work. (proposed)

### 7.2 The transcript shows the work, never "cell" or "handle"
- **The owner's rule** (Dec 16): the transcript shows what the agent did. It never shows the kernel's plumbing words, "cell" or "handle".
- **What replaced them** (measured; unit `tui-shows-work-not-plumbing`, mods `29be1d35`, law `cmd/prime/prime-work-not-plumbing.sim.test.tsx`, red at the base, 3 pass at the head):
  - A row reads "Ran code const x = 1" or "code calling read", not "a cell".
  - An open kernel call with no tool call reads "code · <first line>".
  - While a kernel call runs, the loader names the call in flight ("Running bun run build", "Writing code") instead of "Executing".
  - A letter about settled background work reads as that work ("shell bun test finished") and counts "1 shell finished" or "N calls ended", never "N handles".
  - The answer's "[still running, each a handle …]" line and "→ h_1" are no longer drawn.
  - The timing notice reads "Code ran over the hour's bound".
  - What the model reads is unchanged. Only the drawing changed.
- **Still open:** a finished kernel call with no tool call counts as "1 tool" on the collapsed line. That line is drawn by the fork, so it needs a fork change (measured, same unit).
- **Rule for Atlas:** the transcript's words name the work (the command, the file, the tool). The kernel's own nouns (cell, handle, continuation) stay in what the model reads and in the logs, never in what the owner sees. Atlas ui.md should state this as a rule on every row and notice. (proposed)
