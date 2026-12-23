# The kernel: one code-cell tool over many tools

Agents call one `kernel` tool that runs code. Every other tool is a function inside the cell (`await tools.<name>(input)`). This is Prime Agent's REPL idea, and it is now the only way agents work: on Dec 15, 40,899 kernel calls against 38 direct calls (riff Dec 15, measured).

Sources: `mods: README.md` §The code kernel, the mods git log (Dec 1 to 15), the daily riffs, and the proposals file the riffs feed.

## 1. What we built

- **One tool, persistent bindings.** `kernel({ code, description?, reset? })`. Top-level bindings persist from call to call and survive a worker's idle stop, a crash or a server restart. Functions, classes and imports are kept as source and run again first. Other values are structured clones (16 MiB per binding, 256 MiB in all). What cannot be kept (closures, promises, `#private` members) is named in the answer. The output is what the cell printed, then its last value, cut to 8,000 characters (head and tail).
- **A catalog in the description.** The tool's description lists every other tool on one line each: `tools.<name>(input: …): <first sentence>`. `tools.docs(name)` gives the full description and input schema. `tools.docs.search(query)` ranks tools with BM25 (an exact name first). Both are built-ins, so they never change the tool definitions. Tools unused in a day are *folded*: named by their namespace only and reached through the docs search (`1361e292`: `browse_*`, `fal_*`, `lab_*`; `05771f70`: 25 more).
- **Direct tools beside it.** The memory tools are offered directly, outside the kernel. With the kernel alone, a small model saved 0 of 21 facts in the memory eval; offered directly, it saved 49 of 66 (`mods: notes/memory-eval.md`, measured).
- **Frozen per session.** The description is frozen at the session's first request, so an MCP server connecting or a plugin reloading never rewrites the cached prefix. A change in the tool set is announced once, as a message waiting for the next step (see cache-efficiency.md).
- **Two clocks.** Compute is bounded at `timeoutMs` (30 s, paused while tool calls run); past it the worker is killed and the bindings kept. Waiting is bounded at `waitMs` (2 min); past it the cell is *cut* and its running calls become handles (see waiting.md).
- **Calls drawn, not code.** Each cell records the calls it made (`metadata.operations`: tool, scalar inputs, state, output head). The TUI draws a cell as those calls under one header, never as its code. An optional `description` is the header; without one, the header is derived from what the cell ran (`ec4ab887`).
- **`attach(...paths)`** shows images to the model; only paths cross the worker's pipe.
- **Engines.** Bun first. Luau was tried as a second engine (Dec 8 to 10, with a kernel eval of a model working through each). Then psychoscript, a confined JS-like bytecode VM: a live trial on the implementor role from Dec 11 (6,477 cells at 98.84% pass in the first day, riff Dec 12; 21,844 cells at 98.65% by Dec 13, riff weekly), then every agent's new session from Dec 13 (`3f2bbdea`). Luau and the outside-worker seam were retired the same day (`c32fc900`). On psychoscript a cell answers at its top level, and its unawaited work runs on as a *continuation*: it survives a restart or is reported lost by name, can be cancelled by its handle, and wakes the session when it ends (`a0ec2d93` … `24a3adf4`).
- **Role slots and cut lists** are in the Atlas kernel spec already (see For Atlas).

## 2. Rules and proofs

- The kernel model: `mods: mods/kernel/session.ts` (aggregate `KernelSession`), `answer.ts` (view), `laws.ts`.
- TLA+: `mods: mods/kernel/CellContinuation.tla` (8 mutant configs), `ChildLifecycle.tla` (conform and mutant configs), `SharedStore.tla`, `TimerRest.tla`.
- Worker contract: `mods: mods/kernel/WORKER-CONTRACT.md`; engine switch laws with a mutant per law (`0a77a8a8`).
- A stored Luau session reopens on psychoscript, told once, its rows untouched (`8fd8cf5a`).
- Catalog fold: each folded tool is still named (`e205a078`).

## 3. What we measured

- **Catalog cost:** a Mac orchestrator's catalog was 57,289 characters for 155 tools, 106 of them unused (36,770 characters). After the first fold, fresh roots carry 20,030 characters with 53 inline tools, and workers 6,226 characters with 12 tools (riff weekly Dec 13, measured). 151 of 180 catalogued tools had 0 calls in a day (riff Dec 12).
- **Usage on Dec 15:** 40,899 kernel calls, 2.38% errors, 27 `SyntaxError`. Inner `shell` 55,480 calls (0.47% errors). Agents still did by hand in the shell what tools exist for: 3,843 `grep`/`rg`/`find` calls against 6 `tools.grep`, and 2,082 `cat`/`head`/`tail`/`sed -n` reads (measured).
- **Headers:** 59.9% of tool-calling cells omitted `description` over a week (133,458 of 222,821), despite the rule in the tool's text (riff weekly Dec 13). After the derived header, 38.3% of cells still drew no header on Dec 15, because `ec4ab887` wired the header only to timed cells.
- **Docs reads:** 86 of 672 `tools.docs` calls were redundant re-reads (Dec 15).

## 4. What failed, and why

- **"Give a description" in prose was ignored** 60% of the time. Deriving the header from the calls is the fix that works.
- **The kernel alone hid the memory tools.** Models did not discover save-worthy tools behind a catalog line: 4 saves in 105 production sessions until the memory tools were offered directly (`mods: README.md`). Rule: a tool the model should reach for unprompted stays a direct tool.
- **Luau** was retired after three days of building. Its eval showed the model slipping on Luau idioms (`3c2739dc` names them), and psychoscript is JS-like, which models already write. Inferred from the commits; no eval numbers were found in a report.
- **Long JS timers in cells** slept until the 30 s compute cut (16 kills on Dec 13) until `IdleTimer` refused them.
- **Strict ceremony checks around tools** (header length, lane purpose length, receipt paths) failed 25% to 48% of calls on some tools and cost retry turns (see orchestration.md). Relaxed for `ask_orchestrator` and `commitments` (`dd3ebf9e`, `c08f68c5`).
- **The README is behind:** `mods: README.md` still describes the Bun worker as the only engine. The git log is the source for psychoscript.

## 5. Still open

- **Resolved on Dec 15–16:** `b2d70650` folded the four zero-call tools (`sessions_read`, `sessions_search`, `webfetch`, `opencode_read_mcp_resource`) into one set line, and `c017ce0e` put derived titles into `metadata.title` on untimed cells too, cutting blank undescribed tool-cell headers from 38.3% to 0.5% after install (3,560 of 3,572 titled across 39,692 kernel calls / 1.87% errors on Dec 16).
- Three direct outer tools (`memory_search`, `memory_forget`, `sessions_retention`) had 0 direct outer calls across 41,069 turns on Dec 16 because sessions invoke them inside `kernel` (only `memory_save` had direct outer calls: 10).
- A code reader (AST ranges) instead of hand-rolled `grep`/`sed` (3,461 `grep`/`rg`/`find` and 338 `cat`/`head`/`tail`/`sed -n` shell calls on Dec 16). Atlas has it as `ATLAS-CONTEXT-ECONOMY`; the mods have none.

## 6. For Atlas

Atlas documents: `docs/specs/atlas/kernel/spec.md` (r3), `docs/specs/atlas/kernel-probe.md` and `docs/specs/atlas/units.md` §0 `KERNEL-ENGINE-PROBE`.

- **Atlas already has** the cut, the two clocks, `DELIVERS`, the 2 s burst letter, role slots and the lost-binding notice, all written from this mod. Its probe compares psychoscript, Luau and an ergoscript spike.
- **Confirms:** the production choice is psychoscript. We ran it for every agent from Dec 13 and retired Luau. That is field evidence for the probe's candidate (a).
- **Adds:**
  1. *Continuations.* A cell that answers at its top level while unawaited work runs on is the shape that removed most "cell held the turn" waits. It is not in kernel/spec.md r3, which cuts at the bound instead. Add it as a handle kind owned by the kernel, with the CellContinuation invariants: rearm once, no revive of an ended one, lost by name on restore.
  2. *Catalog policy:* everyday tools inline (about 25 to 30), the rest folded by namespace behind a ranked docs search, refrozen only when the kernel's own words change. Set the inline list from measured use, not by hand.
  3. *Direct tools for unprompted acts* (memory saves). The eval numbers above are the reason.
  4. *Derived headers*: draw a cell from its recorded calls; never require the model to name it.
  5. *Tolerant inputs*: ignore unused fields and truncate long headers instead of refusing.
- **Do not copy:** the Bun worker built on the OpenCode binary (`BUN_BE_BUN=1`), the `execute.before`/`execute.after` routing that made `codeOnly: false` lose hooked tools, and the plugin-storage key per session. All three exist because the kernel is a plugin.

## 7. Added Dec 16

### 7.1 Bindings were saved on the server loop at every cell's end
- **What happened.** At every cell's end, the kernel saved all of the session's bindings into the server's key-value store, whether or not any had changed. The host parsed the whole frame, encoded it and wrote it to SQLite on the server's event loop. A worker's start read and parsed it all again on the loop.
- **Evidence** (measured; verifier `pair-1216c` round 2, real scratch servers, 100 bindings per session, 5 small cells):

  | Build | Server CPU, 1 MiB | Server CPU, 100 MiB | Server memory at 100 MiB |
  | --- | --- | --- | --- |
  | old | 0.48 s | 2.42 s | 2.2 → 2.7 GB |
  | new | 0.53 s | 0.43 s | about 620 MB |

  On the old build each small cell at 100 MiB wrote 139,816,944 bytes (about 140 MB), with 358 to 411 ms of snapshot time. On the new build a small cell writes 0 bytes, and a one-binding change writes 53. The bytes that cross between the server and the worker are 47,047 to 47,051 at 1 MiB and 47,055 to 47,059 at 100 MiB.
- **Cause** (measured): the save ran on the server loop and grew with the bindings' size, not with what changed. The Dec 15 crash's 14.6 s snapshot save (sessions-server-health.md §3) is the same path.
- **The fix** (unit `kernel-snapshot-writes-are-bounded`, mods `ee862b70` and `d355f39d`; TLA+ `mods/kernel/KeptBindings.tla`, 4 of 4 configurations green): each kernel worker keeps its session's bindings in its own SQLite file, writes only the rows that changed, and restores them itself. The server sends only the file's path and never opens the file.
- **A trap in the law** (measured, round 2): round 1 judged the loop's widest gap. Under host load (load 46 to 96) the gap was 5 to 250 ms at the head, while the host's own CPU stayed at 12 to 18 ms and the frames stayed at 2,765 and 2,775 bytes. The gap came from the busy machine, not from the server. The law now judges bytes crossed and host CPU only, and passed 10 of 10 under load.
- **Rule for Atlas:** a kernel's state lives with the kernel's worker, written by delta. The server never handles data that grows with a session's bindings. Judge such a law by bytes crossed and host CPU time, never by wall-clock gaps on a loaded host. (measured, then adopted)


## A cell outlives its turn (mods spec, 2026-12-23; specified, not built; mods head 3d99b72a, mods/kernel/CELL-OUTLIVES-TURN.md and CellOutlivesTurn.tla)

Why: in mods a tools call still running at the waiting bound cut the cell and ran on as a handle; the code after it never ran, a 9 s call cost three turns, quick bookkeeping calls became stored handles on a busy server (7,817 stored, one open), and a registry walk over them stalled a server start for 26 s. Two needs were joined: the turn must not block, and code must be able to wait. Also found in the old design by probing: a restart could run a line twice; a worker crash or an interrupt lost running work unsaid.


1. The unit that outlives a turn is the cell. A call is never tracked by itself.
2. The turn's bound and the cell's life are two clocks. Only the first belongs to the turn.
3. An await never throws because time passed. It gives the result or the call's own failure.
4. Wake once per ended cell, with what the session has not seen, its last value or its failure.
5. One compute limit per cell for its whole life; waiting is free.
6. Many cells, one set of bindings, one thread; a cap on how many run. A cell keeps a name a newer one declares again.
7. Write the line ahead, durably, before it runs. Everything said about a crash rests on that.
8. Resume only from where the cell stands. If it moved on, or its engine cannot save it, name the unrun lines; never replay.
9. Host calls live outside the worker, so that a result survives it and can be told.
10. A row exists while its cell does. History belongs in the transcript, not in the registry.

On an engine that cannot save a running cell (Bun): a reload or crash loses it; it is told once with its unrun lines. Code that never awaits can only be stopped by ending the worker, which loses the other running cells: each is told. Two cells that declare the same top-level name need a scope per cell.
