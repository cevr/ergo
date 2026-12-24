# Prior art: pinpoint (multipletwigs/pinpoint)

Found by the owner, 2026-12-23. Read at ref 172a626 (28 commits, last 2026-12-22; pinpoint-go v0.1.0; MIT). Very young: ideas to take, not a dependency.

## What it is
Records a Node.js (22.15+) or Go (1.24+) process call by call: arguments, results, errors, timing, outbound HTTP. One trace per incoming request, and one per piece of work no request started (a timer tick, a job). Reads back in a compact text form written for an agent: list, show (call tree), call <n> (full in and out), find <text>, top (totals per function and who set them off), diff <trace> <trace>.

## How (read in the source, not run)
- Node: rewrites modules as they load (node:module registerHooks, packages/pinpoint/src/register.ts, transform.ts), context by AsyncLocalStorage, edges by diagnostics_channel. No Bun support stated anywhere.
- Go: go build -toolexec wraps the compiler and rewrites the AST per package (internal/toolexec, internal/astwrap), with a goroutine-local runtime (rt/gls_runtime.go). No source or go.mod edits.
- Effect 4.2: it follows the FIBER, so a trace nests as the code reads though Effect's loop is all that is on the stack; a generator suspended and resumed later starts a new trace under the generators it is inside; a sleeping loop gives one trace per round.

## Why it matters to us
1. The gap of Dec 23: the server's stall profiles named session.ts:71 and kv.ts:63 but "Effect's generators cut the stack at each resume", so no profile said which timer or event started each read; an implementor had to find the callers by reading. A per-fiber trace with "who set it off" answers that directly, and "one trace per timer tick" is the unit our laws count (reads per quiet minute, cost per token).
2. Ergo owns its compiler and runtime: a build flag that wraps every call (what -toolexec fakes for Go) and a task-local trace id are native there. Candidate: ergo run --trace, same read commands.
3. Atlas: the reading side is the part to copy: numbered calls, repeated calls folded (x N), full values only on demand (call <n>), diff of a failing and a passing run, and a kept block in AGENTS.md telling an agent to read the trace before the code. Atlas could record a turn or a tool call as a trace the same way.
4. OpenCode fork and mods run on Bun as a compiled binary: pinpoint as shipped does not load there (untried; its hook is Node's). What could be tried cheaply: a mods sim or plugin under Node with it, or the same idea as a small Effect tracer of our own (fiber-following is the hard part it has solved for 4.2).

## Not known
Overhead, trace size on a long-lived server, behaviour under Bun, whether it holds for Effect's streams at our volume. Traces hold whatever the app handled, secrets included.
