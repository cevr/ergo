# Memory notes, skills, principles, and the riff

What standing context an agent gets (memory notes, skills, principles, AGENTS.md), what it costs per turn, and the practice we use to measure all of it: the daily and weekly riff.

Sources: `mods: README.md` (§Memory, §Skills, §The principles tool, §A run that saw an older skill), `mods: notes/memory.md` and `notes/memory-eval.md` (as cited in the README), the weekly riff of Dec 13, the daily riffs, the riff briefs (`daily.md`, `weekly.md`) and the prior-art list (`prior-art-found.md`).

## 1. What we built

- **Memory notes.**
  - A note is one line (400 characters at most, up to 8 tags), scoped `global` (about the user) or `project`, in one SQLite file per host.
  - `memory_save`: a note at least 60% the same as one in its bucket (Jaccard) updates that note instead of adding one. `memory_search`: FTS5 ranked. `memory_forget`.
  - A subagent searches but never saves (it cannot judge what is already known); it puts the fact in its answer.
- **The digest.**
  - At a session's first request, the best notes go last in the system prompt, under `# Memory`: at most 30 notes and 4,000 characters, ranked by `(1 + log2(1 + uses)) · ½^(days since updated / 60)`.
  - It is frozen for the session's life, compaction requests included, so the cached prefix holds.
  - `shown` never ranks, so notes cannot keep themselves in place by being shown.
- **Skills.** One line per skill in an `<available_skills>` list, loaded on demand. A skill marked `disable-model-invocation: true` costs 0 characters in the list. When the installed orchestrate skill is newer than the one a run saw, the root gets one note to reconcile, and a running worker hears it only at its next round boundary.
- **Principles.** The owner's principles are `principle-*` skills reached by one `principles` tool (list, search, get). They are kept out of the automatic list.
- **The daily riff.** Every day, a read-only retrospective of the fork and the harness, on every host.
  - Questions, in order: cache efficiency (main), token burn, tools, process (too rigid or too loose), health.
  - It runs as one subagent on a cheap plan model with the whole brief. The root checks one or two of its numbers and files it.
  - Every number is measured with its source or labelled; every finding has one real example. It stays light on loaded hosts and writes nothing on the Sabbath.
  - It ends with at most three ranked proposals. They are appended to the proposals file that feeds Atlas, and the root makes a lane for each at once.
  - A standing question is answered daily: 5 minutes, 5 minutes plus keep-warm, or 1 hour, priced per role and size band (see cache-efficiency.md).
- **The weekly riff** (Sundays): skills and standing context per item with its cost; the week's trend; prior art, a line each, with at most one thing to take and where it would go.

## 2. Rules and proofs

- Memory in real OpenCode on the scripted model: `mods: tests/memory.test.ts`. The digest keeps the compaction prefix: `tests/compaction-prefix.test.ts`.
- Retention of memory trees: `mods: mods/memory/RetentionProtection.tla`, `RetentionCache.tla`.
- The memory eval (`mods: memory-eval` package, `notes/memory-eval.md`): the kernel arm against direct tools.

## 3. What we measured

- **Direct tools make memory work.** With the kernel alone, a small model saved 0 of 21 facts in 7 episodes; offered directly, 49 of 66 and 9 of 15. Production saw 4 saves in 105 sessions before the change (`mods: README.md` §The code kernel, measured).
- **A summary request without the digest** read only the tools and system blocks from cache: about 6 to 26k tokens of a 130 to 330k prompt (ledger Nov 8, measured). Freezing the digest per session fixed it.
- **Standing context, week to Dec 13** (riff weekly, measured):
  - A fresh Mac orchestrator pays about 65.4k characters before history: automatic skills 34,221; kernel and catalog 20,030; memory tool text 1,653; AGENTS.md 5,189; `# Memory` 4,291. That is down from about 102.6k before the catalog fold.
  - Leaf subagents pay about 49.9k characters.
  - 52 of 66 global automatic skills were never loaded in 227,022 turns (27,581 characters every turn). Of those, 13 synced desktop skills (10,444 characters) named tools that do not exist in OpenCode.
  - 37 of 112 Mac memory notes and 23 of 62 workbox notes have 0 uses.
  - Principles: 67 calls in the week; 25 of 36 never read.
  - Rules used but broken: no-polling (18,002 turns); cell description (59.9% omitted); "read tools.docs first" (`commitments` 38% failed).
- **Skill updates break live prefixes:** four skill-list updates landing in live sessions on Dec 14 cost 224,033 write tokens (riff Dec 15).
- **Riff cost on loaded hosts:** the Dec 15 riff read each host in one pass (647 ms on the Mac, 11.1 s and 13.3 s on the others) at a Mac load of 147 on 12 cores (measured).

## 4. What failed, and why

- **Skills leaked from another harness.** A synced folder of desktop skills went into every OpenCode prompt, naming tools OpenCode does not have (riff weekly Dec 13). No exclusion commit was found.
- **Memory through the kernel only** (above): models do not go looking for a save tool.
- **Rules in prose** (AGENTS.md lines, tool text) were broken at scale wherever a cheaper path existed. The riff found each one by counting transcripts, not by reading the rules.
- **The riff's own proposals repeat** when not acted on: the date-line freeze was proposed on Dec 10, 11 and 12, and the 1-hour implementor lifetime on Dec 11 and 15. A proposal needs a lane the same day, which the brief now requires.

## 5. Still open (proposed, not built)

- Withhold `<available_skills>` and `# Memory` from leaf subagents, attaching the skills a brief needs; mark manual skills `disable-model-invocation`; merge near-duplicate skill families (about 9.6k tokens a turn on leaf subagents; weekly Dec 13).
- Return one merge candidate inline on `memory_save` at similarity 0.4 or more; archive notes idle 30 days with 0 uses each week (weekly Dec 13).

## 6. For Atlas

Atlas documents: `modules/atlas/cache/RULES.md` (the derived fact text) and `docs/specs/atlas/spec.md` §10; prior art: `docs/specs/atlas/prior-art.md`.

- **Confirms:** RULES.md's derived text is the Atlas form of our memory digest: scoped lines (session, thread, project, host), newest-cited first, within a budget, with a "N more" line. Our evidence for it: a digest frozen per session keeps the cache, and ranking by use with decay keeps it relevant.
- **Adds:**
  1. *Save is a direct tool for roots only*; subagents report facts in their answer.
  2. *A shown note never ranks itself up* (count uses and showings apart).
  3. *Standing context by role*: leaf subagents get only what their brief attaches; roots get the list. Measure the per-turn cost of every standing item weekly.
  4. *Skill-list changes never edit a live prefix*: a new or changed skill reaches new sessions, or arrives as a tail message.
  5. *The riff as a built-in job*: a daily read-only pass that computes efficiency, burn, tool errors and rigidity from the ledger, and files three ranked proposals as units. Atlas's `ATLAS-CONTEXT-ECONOMY` asks for exactly these measures.
- **Prior art to add to prior-art.md** (from the weekly riff and the prior-art list; each with what to take):
  - Pi's frame-cost pacing and dirty skip, for TUI render.
  - Tardigrade's journal compaction policy and act-recovery hooks.
  - Prime Agent's pull-inbox quotas with spillover, for child wakes.
  - fx's coalescing of steers sent during a retry wait.
  - omp's `x-should-retry` vetoes before pool retries.
  - T3 Code clearing unanswered steers after a stop.
  - sagent's compaction headroom (count tool schemas and the summary's reply room).
  - OptMem and the "components of agent memory" post, for memory.
  - The "memory bitter lesson" article: hand off with a cursor instead of compacting.
  - The unhobbling post: replace prose ceremony with checkable outcomes.
  - pstack's `/no-prose` ablation, for auditing rules.
- **Do not copy:** the per-host memory files with no sync (Atlas has multi-host state), and the CLI that edits the store beside the server.
