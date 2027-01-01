# Atlas UI

This is the spec of atlas's terminal UI. Atlas keeps the UI the owner uses today in OpenCode (owner, 2026-11-30: "As well as basically retroactively any kind of fixes and stuff that we've been given to open code, we want to give to Atlas because we want the UI to remain the same in Atlas. More or less. I think the three UI expert, I guess, prior R to and inspirations that I have is FX from Vercel, Prime Agent, and then this UI that we've kind of made up here in Open Code.").

Provenance: the OpenCode UI as built in the owner's dotfiles at `origin/main` `78c615a0`, folder `opencode/`; every path below is relative to that folder and names the file that decides the rule and the test that pins it. Labels: [m] measured (read from the source, README, commit or hand-back), [i] inferred, [g] guess.

How to port a rule: port the cases of the test it names first, then build until they pass. The root rule behind the dock rules is "the UI keeps no truth of its own": every row is re-derived from host state at each read.

## 1. Rules

### 1.1 Session view and prose
- When a model step makes tool calls, it shows them as one group: a header over a `├`/`└` tree, newest call last; answer text ends a group early. When a kernel cell runs, it shows the tool calls the cell made, never the cell's code. [m] `mods/prime/group.ts`, `tui/tools.tsx`; tests `tests/prime-runs.test.ts`, `cmd/prime/prime-runs.sim.test.tsx`
- When a step thinks, it shows the thought as the tree's first node (`├ thinking  <first line>`, faint); at All the whole thought hangs under it; a thought-only step shows a one-node group `Thought` (`Thinking` while streaming); Overview shows no thoughts. [m] README Prime; test `tests/prime-thoughts.test.ts`
- When the reader presses Ctrl+O, it cycles three detail levels: Overview, Details, All. Overview packs rows; Details and All keep one blank line around prose and stack a group tight. [m] `mods/prime/detail.ts`
- When the user's prompt is in the transcript, it shows behind a heavy `┃` rail, bold, with no band. Assistant prose shows in the theme's `markdown.text`, one step dimmer than body text. [m] `tui/transcript.tsx`; test `tests/prime.test.ts` (palette)
- When a turn draws, every row of it starts in one column (GUTTER = 1 in from the inset), the host's own rows (notices, `+ N commands`) included. [m] `tui/transcript.tsx`; test `tests/prime-indent.test.ts`
- When a worker finishes, it shows a notice group: `● General finished · <task>` over its result as a `└` body (5 lines below All, header only at Overview; a click opens it in place). When notices land together, they fold: `● 3 agents finished`. Failed shows `✗` in the error colour, cancelled `●` in the warning colour. [m] `mods/prime/notice.ts`, `tui/notice.tsx`
- When a compaction ends, it shows one line: `◇ Compacted automatically · 171k → 6k tokens · 12.0s`; while it runs, a spinner row `Automatic compaction · 57s` is the only wait row. [m] `mods/prime/compaction.ts`; test `tests/prime-compaction.test.ts`
- When a turn finishes, it shows one right-aligned faint row with its end time in the owner's zone (`9:12 PM ET`, plus the host's time when the offset differs, the date once older than today). [m] `mods/prime/turn-time.ts`; test `turn-time.test.ts`
- When the reader is scrolled up, it pins the prompt the top rows answer as a one-line sticky header. [m] `mods/prime/ask.ts`; tests `cmd/prime/prime-pin.sim.test.tsx`, `prime-pin-far.sim.test.tsx`
- When a run is working, it shows a loader under the transcript, `Executing · 13s`, timed from the run's first step; a waiting prompt never restarts the clock. [m] `mods/prime/pending.ts` `loader`; test `cmd/prime/prime-activity.sim.test.tsx`
- When a turn has a large cache miss (≥ 20k tokens or ≥ $0.10), it ends the turn on a row: `◌ cache miss · 48k tokens · $0.17 · expired during a 4s shell call`. Causes include `compacted before the pool moved it to another login` and `the pool moved it to another login mid-turn`. The sidebar shows `Cache 91% · missed $0.42 · expired`. [m] `mods/cache/line.ts`; test `mods/cache/line.test.ts`

### 1.2 Tables in replies (exact fit rule)
- When a table's workable width fits the width its box is laid out at, it shows a grid; otherwise it shows a list. [m] `mods/prime/tui/table.ts` `workableWidth`, `narrow`
- Workable width: for each column, its widest cell if that is narrower than its workable width, else its longest word clamped to [COLUMN_FLOOR = 10, COLUMN_CAP = 20]; plus 2×cellPaddingX per column; plus the vertical borders (cols−1, +2 with the outer border), or gap×(cols−1) without borders. When a cell holds a long sentence, the grid word-wraps it; a long sentence never makes a list. Owner: "table view should be a grid on this size screen right now it still looks like a list". [m] table.ts; hand-back table-grid-when-wide
- When a table shows as a list (owner: "each column in the row is actually a heading ... instead of a new line between an actual kind of hr between rows"), it shows per row each column's name as a bold heading line (the grid header's style) with its value word-wrapped below, no blank line between column blocks; an empty header draws no heading, an empty cell no value line. Between rows (not before the first or after the last) it draws a full-width rule exactly as Markdown draws `---` (conceal colour, else Markdown fg, else #888888). Cell styling and pills are kept; a copy across rows gives plain text, and the rule copies as nothing. [m] table.ts; hand-back table-list-headings
- When the width changes, it decides the form in the same layout round (the first frame at a new width already has the right form), and again when streaming refills the table. When a streamed table outgrows the pane, it flips grid → list once and never back. The hidden form is unselectable. [m] table.ts; tests `mods/prime/tui/table.test.ts` (10 cases, exact frames at 45/100/160/170), `cmd/prime/prime-table.sim.test.tsx`
- Example: the owner's own table needs 51 columns as a grid; at 45 it shows a list. [m] hand-back table-grid-when-wide

### 1.3 Emphasis (chips and labels)
- When a reply holds `[[Word]]` with a taught word, it shows a chip exactly as wide as its source (space, mark, space, text, space), so a closing pill never reflows. Taught words: Measured ●, Inferred ○, Guess ?, Done ✓, Failed ✗, Blocked ◆, Skipped ◌, solid Costs money $, Irreversible !. Detail may follow (`[[Done 12/12]]`). Anything else in `[[…]]` and anything in code shows as typed. [m] `mods/prime/emphasis.ts`; tests `mods/prime/emphasis.test.ts`, `mods/prime/tui/emphasis.test.ts`, `cmd/prime/prime-emphasis.sim.test.tsx`
- When a bold lead label opens a paragraph or list item (`Running`, `Waiting on you`, `Waiting`, `Dated`, `Scheduled`, `Held`, `Next`), it shows the subagent row's diamond and tone in front. [m] same
- Stored text, copies and exports keep the pills as typed. A root session gets the `<reply_style>` prompt section once, frozen per session byte for byte (cache-safe); a subagent gets none. [m] `mods/prime/reply-style.ts`; test `cmd/prime/prime-rules.sim.test.ts`

### 1.4 Composer and what sits above it
- The composer is fx's rail composer. When a prompt is sent while a turn runs, it does not show in the transcript: it waits in one list above the composer, oldest first (`◌ queued · …` for a steer, `◌ after the turn · …` for a queued prompt), and enters the transcript at its place when taken. When a prompt goes to an idle session, it never shows as a row. A click offers Move to queue / Delete or Send now / Delete. [m] `mods/prime/pending.ts`; tests `tests/prime-queued.test.ts`, `tests/prime-idle-send.test.ts`
- When a turn runs and a prompt waits, the hint line above the composer shows `Ctrl+Enter interrupt and send`. When a leader chord waits, it shows `Ctrl+X …` in place of the hint, so no row moves. [m] `pending.ts` `sendHint`, `pendingLeader`; test `cmd/prime/prime-leader.sim.test.tsx`
- When a session has a goal, it shows one state-coloured line right above the composer, never in the dock: `● goal · <objective> · N↻ · /goal pause · /goal cancel`; paused `‖ goal paused · …`; met, muted for 10 s. The objective truncates first. [m] `mods/prime/goal.ts`; test `tests/prime-goal.test.ts`
- When the service version differs from the TUI's, it shows a quiet `update available · restart to update` at the left of the model line; no toast. [m] `mods/prime/update.ts`; test `tests/update-badge.test.ts`
- When the service is not ready after a restart, it shows one starting line, only after a short delay, so a quick reconnect draws nothing. [m] `mods/prime/starting.ts`; test `starting.test.ts`

### 1.5 Dock (under the composer)
- When anything counts, it shows a count line: `◆ N subagents  ·  N shells  ·  1 job  ·  2 wakes · 1 monitor` (+ `N queued`). Jobs show only while one runs; wakes only while pending or a notice is unread. When every count is zero, the dock is not drawn at all: no row, no blank. [m] `mods/prime/chrome.ts` `dockShown`
- Rows and count are ONE answer: a child counts and has a row only while `worksNow` says it works (running, blocked, latched, or idle with a running shell or a working child, recursively). When a child finishes, its row leaves at the next read; no linger. Owner rule: stale rows must not stay. [m] `mods/subagents/works.ts`, `subagent-row.ts`; tests `mods/prime/tui/dock-law.test.ts`, `tests/dock-reconnect.test.ts`
- When a child waits on a shell that the host's shell registry no longer lists, it stops counting; a registry not yet answered says no shell is gone; an owner's answer is judged by the registry as it stood when the answer arrived. Nothing is hidden by age (a live 30 h shell stays). [m] `works.ts` `lostShell`/`lostWork`; test `cmd/prime/prime-dock-lost-shell.sim.test.tsx`
- A row shows `◆ <role> <model short>  <unit>  <update> · 12s`, and `· updated 26m ago` once 5 min stale. State is the diamond only: working pulses ◆/◇ (success), waiting ◈, blocked ◆, cancelled ◇ (warning), latched ◇ (info), idle/done muted, failed ◆ (error). When the width shrinks, it drops age, model version, update, then cuts. The update is the shell call's description, else the command in a few words, never the one-liner. [m] `mods/subagents/line.ts`, `shell.ts`; tests `line.test.ts`, `subagent-row.test.ts`
- A unit's track shows three stage marks — plan, implement, verify — where `◆` is the stage it is on, `●` the stages behind and `○` the ones ahead: `<unit> ◆──○──○ plan`, `<unit> ●──◆──○ implement`, `<unit> ●──●──◆ verify`. A finished worker with no lane is `<unit> ●──●──○ done`, and a unit whose first agent is an implementor never planned, so it shows plan done (`●──◆──○ implement`). Landing is not a state: a landed unit is `<unit> ●──●──● landed` and its row is hidden unless `ctrl+o` shows landed rows. [m] `modules/atlas/termstatus/dock.ergo`; laws `UnitTrackFollowsThreeMarks`, `LandedTrackHiddenUntilToggled`
- Atlas draws the dock with `atlas` (on a daemon it starts), or with `atlas --server URL` or `atlas tui --server URL` ([cli.md](cli.md)): `◆ N units`, then a row for each unit whose run is not ended, `<unit> <track> [waiting|held]  <model> <version>  <age>  <update>`, working rows first, then those waiting on an answer or held (mods-handoff/ui-tui.md §1), then `+N more` past six. Opened on a session (`atlas --continue`, `atlas --session ID`), every frame's first line is `session ID`, in the compact dock and when nothing counts too, whole or cut with `…` at the terminal's width as a row is; opened on none, the frame has no such line. The model is the machine `Dock` in `modules/atlas/termstatus/frame.ergo`; the compact dock of §1.6 opens on Down and closes on Escape. Not drawn yet: the other tabs, scrolling, the focus mark and hints, `×N`, the stale mark, colour, Ctrl+O. [m] law `TheDrawnDockIsTheModelsViewAtEveryWidth`; cases `examples/atlas/cases/tui-dock` and `examples/atlas/cases/bare-tui`
- The dock's news is one call of the daemon, `DockNewsAfter` (Api): given the last sequence number the dock has, the daemon answers what its ledger recorded after it, and waits for its next recorded event when there is nothing. The dock opens no store and polls nothing; a key ends the call and the dock asks again. A failed call is asked again once, at once; after a second failure in a row the frame stands until a key. The limit: the bell that wakes the call is in the daemon's process, so an event another process commits to the same file (`atlas --store PATH` with `unit-run`, `plan-run`, `work` or any other recording command) shows only at the daemon's next own event. [m] `modules/atlas/termstatus/news.ergo`; laws `TheDocksNewsIsWhatWasRecordedAfterSeqAndWaitsForNews`, `StoreRingsWhenItRecords`
- When there are more than 6 rows (`CAP`), it shows `+33 more · ↓ to see all` under them; when scrolled, `7–12 of 39 · 6 above, 27 below · ↓ to see all`. When the wheel is over the rows, it scrolls them a row a step, height fixed, never the transcript (and the reverse). The place holds while rows tick; a row leaving keeps the window full; hide-and-return resets to the top. [m] `mods/prime/rows.ts`; test `cmd/prime/prime-strip-scroll.sim.test.tsx`
- When ↓ is pressed on an empty prompt (cursor on the last line, no history to walk), the dock takes the keys, always starting on the Subagents tab. ←/→ move between tabs (Subagents, Shells, Queue, Jobs, Wakes, Monitors, as counted); ↓ moves onto and down the rows; ↑ goes back to the tab line, then to the prompt; Escape returns to the prompt from anywhere; a printable key types into the prompt. A click on a count opens that tab with the keys. When a tab empties, it leaves; with none left the prompt has the keys. No panel pops up. [m] `mods/prime/dock.ts` (pure caret model, 300-seed property test `dock.test.ts`), `tui/dock-nav.tsx`; tests `cmd/prime/prime-dock-nav.sim.test.tsx`, `prime-dock-click.sim.test.tsx`
- Row keys: subagent Enter opens, ctrl+d interrupts; shell Enter shows output, ctrl+d kills; Queue Enter answers (ctrl+o opens the linked session); Jobs (running first, then ended in the last 30 min) Enter shows the whole job, ctrl+d kills; Wakes/Monitors Enter shows the whole entry, ctrl+d cancels. [m] README Prime; tests `tests/prime-shells.test.ts`, `cmd/prime/prime-jobs.sim.test.tsx`
- When the dock takes the keys, nothing shifts (owner: "highlight ... so that there's no content shift ... instead of adding another row at the bottom"): its height and every cell's character, ground and colour stay the same; the only change is the focus mark. [m] test `cmd/prime/prime-dock-still.sim.test.tsx` (desktop, 3 rows, 8 rows, phone width)
- When something has focus, it shows an underline (owner: "maybe we can just do underlines") under the focused tab's label (not its ◆) or under the focused row's first words (the agent name), in their own colours, never a fill, never a column of its own. [m] `mods/prime/tui/words.tsx`; same test
- When the dock has the keys, it shows hints at the bottom, on a line the dock already draws: the line under the rows (`+4 more`, `5 of 10`) when there is one, else the right end of the tab line; cut at their end before any tab gives way. Words: `Down rows · ←/→ tabs · Esc back`; on a row `Enter open · Ctrl+D interrupt · ←/→ tabs · Esc back`. No Escape hint at rest. [m] `mods/prime/panel.ts` `footer`; test `mods/prime/panel.test.ts`
- Shared tab columns (Shells, Jobs, Wakes, Monitors): diamond, name, last action, state word, live time, last-heard age; when narrowing, it drops age, state word, then last action; name and time go last. [m] `panel.ts`, `tui/panel.tsx`; test `tests/prime-panel.test.ts` (160 and 80 cols)
- When the reader is inside a subagent, it shows the same dock in the same place, counting the whole family and marking the viewed row; its first line says `↑ back to parent · ←/→ other subagents` where the root says `↓ subagents`; ←/→ walk the running subagents only. [m] `mods/prime/subagent.ts`; test `cmd/prime/prime-subagent-view.sim.test.tsx`
- When the UI refetches or reconnects, it keeps the rows shown; it never paints every child as "checking". A fresh TUI shows the running child's row and the finished one's end in the transcript. [m] commits c6088ef7, b54f7e27; test `tests/dock-reconnect.test.ts`

### 1.6 Narrow and phone
- Compact = width < 60 or height < 30 (`COMPACT_WIDTH`, `COMPACT_HEIGHT`), size only, no setting. [m] `mods/prime/rows.ts` `compact`
- When compact, the dock shows its tab line alone. Owner rule: the mobile dock un-collapses on Down. ↓ from the tab line opens the tab's rows with the caret on the first (same 6-row cap, `k of n`, hints); they stay open across ←/→ and ↑ to the tab line; Escape or a typed key collapses them. [m] `dock.ts` `opened`; test `cmd/prime/prime-dock-narrow.sim.test.tsx` (52×44)
- When a table does not fit, it shows the list form (1.2). When a question is taller than the screen, the form scrolls by wheel and PageDown at 45×25. [m] test `tests/question-scroll.test.ts`

### 1.7 Questions
- When the session or any descendant has open questions, it shows one tray line above the composer: `? 3 open questions · Cache store, Old endpoint, Test runner · shift+← /answer`; one question shows its header and `assuming <assume>`. Parts drop from the right, the hotkey last but one. [m] `mods/questions/tray.ts`; test `tray.test.ts`
- When `/answer`, shift+← on an empty composer (with text, the key stays select-left) or a click opens the form, it shows one form holding every open question (own first, then subagents', naming who asked). Opening is idempotent; the form is built from the server's open questions at that moment; a question answered elsewhere never shows again; all closed → `Already answered`. The assumed choice comes first, marked `(assumed)`. [m] `form.ts`, `hotkey.ts`; tests `hotkey.test.ts`, `cmd/questions/questions-open.sim.test.tsx`, `questions-tap.sim.test.tsx`
- When a subagent's question is answered, the root's transcript shows `◈ implementor auth r1's question q31 answered · <question> → <answer>`. [m] README Background questions

### 1.8 Queue panel
- When the Queue tab is open, it shows the queue as a plain-text plan: `! … · needs you`, `● … · running`, `○ … · next`; items that wait on or follow from another nest under it with `on accepted ⇥ …`; each item once. ↑/↓ move, Enter answers in the form, ctrl+o opens a linked subagent. No sidebar section (the owner found it distracting). [m] `mods/queue/plan.ts`, `mods/prime/tui/queue.tsx`; tests `plan.test.ts`, `tests/queue-panel.test.ts`

### 1.9 Escape and steer
- When Escape is pressed on a busy session within 5 s of the newest prompt with the composer empty, it stops, reverts, and puts the prompt text back. Past 5 s or with a draft, it interrupts and keeps the prompt. Waiting prompts come back to the composer as one text, oldest first. A press is always answered (a toast after 5 s if the server has not stopped). A draft is never replaced. [m] `mods/escape/escape.ts` `decide`; tests `escape.test.ts`, `tests/escape-states.test.ts`, `tests/prime-escape.test.ts`
- Escape is layered: what holds the keys (dock, panel, dialog, autocomplete) owns it and only gives the keys back. [m] `cmd/escape/setup.ts`
- When a subagent's view opens, it opens on its prompt; a message there steers that subagent; Escape or ↑ goes to the parent and never interrupts it; Ctrl+Enter interrupts and sends. When Ctrl+Enter is pressed on a busy session, it interrupts and sends the draft plus every waiting prompt, each exactly once (fallback chord: leader then F). [m] `mods/escape/send.ts`; tests `send.test.ts`, `tests/escape-send.test.ts`, `tests/escape-subagent.test.ts`

### 1.10 Status and pool
- When the `/pool` pane is open, it shows live subagents and run units beside the pool's status, read every 2 s, keeping the last good reading on a failed read. The sidebar Pool section shows the session's login, week and 5h use and resets; alerts first, each toasted once for 10 s. [m] `mods/status/pane.ts`, `sidebar.ts`, `alert.ts`; tests `pane.test.ts`, `sidebar.test.ts`, `alert.test.ts`

### 1.11 Sessions and restarts
- When atlas is installed or restarted, it never closes, reopens or nudges the owner's sessions (owner: "Stop closing the sessions automatically."); TUIs reconnect by themselves and the server resumes background subagents; the only sign is the quiet update notice. [m] owner words; [i] rule from README Prime (update notice)

## 2. Fixes since 2026-11-20 (symptom -> cause -> rule)

[m] read from the commit subject, body or hand-back, unless marked [i].

1. [i symptom] The pinned ask missed its prompt once the prompt left the loaded window -> it read prompts from the transcript window only -> read the session's prompts apart from the window (bf79fd5e).
2. The same questions showed once per click, answered ones again -> each click made a host form under a slow server -> one open per session at a time, built from the questions open now (bf5f0531).
3. An answer closed twice across copies or servers -> no compare on write -> close by a write over the revision read (c40a924c); a submit whose questions closed elsewhere is a quiet per-question refusal (e51e6d5c).
4. Rows took their state from notice text -> notices carried display authority -> rows follow session state and live shells only (4e0bf349, 7f9b25ee).
5. An unresolved shell exit read as settled -> no distinction -> keep an uncertain exit until the host resolves it (07875d33, 91339a98).
6. The dock counted children it never saw work -> it counted assumed activity -> count only observed child activity (488ae0d2); rows read persisted host facts (875f32f7).
7. Children vanished after a TUI restart -> rendered children were not rehydrated -> hydrate from the host after a restart (d49d77ad); keep native Wake marks without a lifecycle owner (67561fa4).
8. Unconfirmed rows were unbounded -> no bound -> bound them, phases exhaustive (3934569f).
9. On reconnect hundreds of finished children filled the strip as "checking", and a click opened one -> the reader published every child as checking -> a refetch keeps the rows shown (c6088ef7).
10. [i symptom] Wake and question timestamps were unformatted -> raw values -> format them (02fbebce).
11. Rows read 57 h / 64 h "waiting" beside "1 subagent" -> rows and count used two sources; a shell lost in a restart kept the child live; a 30 s linger -> one answer from `worksNow`, no linger (a45025c2; LINGER_MS gone).
12. A popup panel for the dock -> a separate surface -> tabs inline under the composer; ↓ gives them the keys (c85f5a09, 7076ac19).
13. On a phone the dock could not show rows -> collapsed with no way in -> ↓ opens, Escape collapses (0ac2502c).
14. Focusing the dock moved content and felt slow -> a caret column and an extra hint row -> highlight in place, hints on an existing line (c6da1641). Key-to-paint measured 3.7-5.5 ms; the "slow" feel was the shift [i].
15. An 18-day-old "running" child -> the lifecycle answer was trusted without the shell registry -> check the registry, after a restart too (e99a40c4, f3c3b645, c00769c0).
16. Focus filled the whole row -> a fill highlight -> underline only (70d8bbcc).
17. Phone tables squeezed into an unreadable grid -> grid always -> list when the grid does not fit (c2cd188f), with headings and rules (15c8cc7a).
18. A wide pane's table became a list -> the fit used the unwrapped natural width (164 > 145) -> fit by workable width with wrapping (3dc3ffeb).
19. A deep test was red on the lost-shell law -> the law dropped the shell before the owner's first answer landed (scheduler timing) -> the law waits for the answer's revision; the dock was right (0d120b2f).
20. [i symptom] Answers were gone once sent -> not kept -> keep the owner's answers after sending (0ad3363d).
21. [i symptom] Cache rows blamed a pool move wrongly -> no compaction or mid-turn cause -> name both (7d54f04c).

## 3. The three inspirations

### 3.1 Our OpenCode UI
Section 1 is it. Code: dotfiles `opencode/mods/prime` (+ subagents, questions, queue, escape, cache, status) on the fork `cevr/opencode` branch `prime-look`. [m]
Fork hooks the look needed (each an upstream issue, anomalyco/opencode): `ui.composerTab` #59650; `rowGap` messageID/layout gutter #61697; `session.composer.queued` #63362; `session.transcript.end` #61729; composer `chrome: "rail"` #61731; notice row and `session.message.completion` #61732; `session.transcript.overlay` #62359; `session.message.compaction` #62360; Subagents panel counting a child waiting on its shell #62365; prose in `markdown.text` #61705; question taller than the terminal #56944; prompting a subagent from its view and `composer.subagentPicker` #42670; tab switch mutes unread glow #64014. [m] `opencode/AGENTS.md`. Atlas owns its renderer, so these are features to build, not hooks. [i]

### 3.2 Prime Agent
Prime Intellect's open-source coding agent: https://github.com/PrimeIntellect-ai/prime-agent (Rust, ratatui TUI crate `pa-tui`; TypeScript before Oct 2026). Rewrite post: https://www.primeintellect.ai/blog/prime-agent-rust. [m]
Traits taken [m] (source comments in `mods/prime`):
1. Its palette and theme (`themes/prime.json`; colours pinned in `tests/prime.test.ts`).
2. Its agents view: one row per session in shared columns (`panel.ts`).
3. Its hint-line key words (`Enter open · Ctrl+D interrupt`, `Ctrl+X`) (`panel.ts` `footer`, `pending.ts`).
4. Its tray token counts `850`, `64k`, `1.2M` (`chrome.ts`).
5. Its loader row `Executing · 13s` (`tui/chrome.tsx`).
6. Its diff bands ` 42 - ` full width in syntax colours (`diff.ts`, `tui/tools.tsx`).
7. Agent mail as a green envelope for a subagent's answer (`tui/tools.tsx`).
8. Its REPL code kernel and `attach(...)` for images; also its orchestration shape.

### 3.3 fx (Vercel)
`vercel-labs/fx`, https://github.com/vercel-labs/fx, home https://fx.sh: a "Unix like coding agent", one native Zig binary, Apache-2.0. [m]
Taken [m]:
1. The rail composer and the heavy `┃` user-turn rail.
2. Tool-call groups: a header over a `├`/`└` tree per step's run of calls.
Not yet ported, listed for atlas [m]:
3. Inline output into the terminal's scrollback, not a full-screen app; an alternate screen only for review, the full transcript and menus.
4. Program Status Protocol (OSC 7501): tells the terminal when it is busy or waiting.
5. An "Agents & processes" manager (Ctrl+X) with hints `↑↓ select enter inspect … ctrl-x close`; switch to a subagent to watch, message or answer it.
6. TUI tests driven through tmux at fixed sizes, with a resize matrix.

## 4. Open faults in the OpenCode UI, and the rule atlas builds instead

1. A fresh TUI after a service restart shows no dock while children wait on running shells. [m] Atlas rule: the dock is derived from the server's state at each read, so a fresh TUI shows what the server holds. [i]
2. A service stop+start ends background shells. [m] Atlas rule: shells are server-owned and handed over at a cutover (spec.md §3), so a restart keeps them. [i]
3. A table inside a list item or a quote keeps the grid (opentui lays out top-level blocks only). [m] Atlas rule: the fit rule applies at every depth.
4. The dock's hint line cuts its middle at 52 columns (`Ctrl+D int...pt`). [m] Atlas rule: drop whole hints from the right, never cut inside a word. [i]
5. A stale row stays until the owner's next answer if the TUI never sees the shell's exit. [m] Atlas rule: re-derive liveness from the shell registry on every read, not on the next owner answer. [i]
6. The palette's "Toggle subagent picker" still opens the host's old panel. [m] Atlas rule: one dock, no second panel; every command that shows subagents opens the dock's tab. [i]
7. Landing summaries were not built (owner: "it would summarize whenever a subagent would land ... a quick sort of stat summary"). [m] Atlas rule: each land notice carries a stat line: files, lines, tests, rounds, duration, tied to the goal.
