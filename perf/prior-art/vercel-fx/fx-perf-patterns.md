# What fx's performance work teaches us

Source: `vercel-labs/fx`, a Zig agent CLI, read at `e4ee33e33` (after v0.0.21). Licence: Apache-2.0. Nothing was built or run.

**How to read the marks**

- **confirmed**: the mechanism is in the code or in the commit named. The before and after numbers are fx's own; we measured none.
- **head only**: the mechanism is in the code at head. The commit that made it is outside the fetched history, which starts on 2026-09-19.
- **claimed only**: the changelog says it, and I found no code or commit that explains the number.
- **inferred** and **guess** mark my own reasoning.

Paths are relative to the fx repository unless a line says otherwise. Ledger ids (`fx-...`) point to `ledger.jsonl`. Programs are in `programs/`; none has been built or type-checked.

## In short

fx got its gains by removing repeated work, not by making a loop faster. Six causes explain nearly all of them:

1. **Work before the first frame** that could run after it.
2. **Reading a whole file** to show its newest part.
3. **Waiting on a timer** where an event exists.
4. **Doing work again for text that did not change**: layout, counting, copying.
5. **Keeping memory** that nobody will read again.
6. **Changing the start of a prompt**, so the provider's cache misses.

One finding of ours to act on first: `Survey` in reclaim measures its rule roots one after another (`reclaim/survey.ergo:163-203`), while only the Mac part uses `tasks.Transform` with `--jobs` (`reclaim/mac.ergo:120`). See section 3b.

## 1. The patterns

### 1.1 Reading less from disk

**`/resume` with 10,000 chats: 105.02 to 3.39 ms (0.0.21, Linux). Confirmed.** `fx-listing-1`

- Commits: `1718dd7fb` (`src/core/session_manager/recent.zig`, `catalog.zig`), `132e00195` (decode only the rows shown), `32624e4d2` (draw the page before the full listing).
- Before: the first page needed a pass over the whole session index.
- After: a derived file, `.index-recent`, holds the newest 256 rows for each scope. A reader takes at most 64 KiB of it (`recent.zig:40`) and folds in at most 128 KiB of newer index lines (`:43`). A writer refreshes it after 32 KiB of new lines (`:46`).
- Safety: the file carries the index's inode, the length it covers and a checksum of the last line. If any is wrong, fx does the full listing.
- Count that moved: index bytes read, from all to a fixed maximum.
- Measured by `benchmarks/resume_first_page.py`: Enter to first row on a pseudo-terminal, median, limit 5 ms (`:41`). The first run, which builds the file, is left out. `resume_first_page_stress.py` repeats it while other processes write, die and damage the store.

**Startup does not grow with saved sessions (0.0.21). Confirmed.** `fx-startup-1`

- `f8df30eb8` reads the last 256 KiB of the index (`catalog.zig:32`, `:718`). Before, it read all of it and did a stat for each session.
- Measured by `benchmarks/startup_saved_sessions.py`.

**Durable libfx sessions: 11 to 7 storage calls (0.0.15). Confirmed.** `fx-storage-1`

- `42c37607e` (`sdk/durable.js`): the agent keeps the folded state and its position, and reads only new slots. It reads the whole log when a slot was skipped or a checkpoint is short.
- `6030292fa` also skips three reads that always returned 404 for a new session, but only when this call itself created the run.
- The measure is a count of calls, so it has no noise.

**Session listing up to 560x, `fx sessions` 95 s to 0.17 s (0.0.12). Claimed only** for the number. `7df43110f` (0.0.14) later moved to one index, where listing opens no log and full diffs are built on demand.

**A cycle that never compacted opens from its newest 20 MiB (0.0.21). Confirmed.** `fx-tui-10`

- `295faf48d`: before, a 100 MB log took 565 MB and 6 s to open, and 1 GB took 4.9 GB and 247 s. No after number is in the commit.

### 1.2 Removing timers and waits

**Shell calls 3.1x to 4.8x faster with an MCP server (0.0.18). Confirmed.** `fx-shell-2`

- `0efd1a8f9` (`mcp_host/mcp_call_bridge.zig`): each command ended by waiting out a 100 ms accept poll. A stop byte on a pipe now wakes it. Median of 100 calls: 115 to 24 ms.
- `2289cc909` and `b782a7fe7` replace 10 ms sleeps with events.

**First words of a short reply: 24 to 10 ms (0.0.21). Confirmed.** `fx-tui-2`

- `c9e2f7186` removes a word-by-word pacer. All queued text shows in the next frame.
- Measured by `benchmarks/stream_latency.ts`: a fake gateway, a 30 ms delta interval, a 5 ms poll of the screen, and 20 runs with the binaries interleaved.

**First word 287.3 to 18.4 ms (0.0.18).** The mechanism is one text event per model chunk (`bb568a62d`), but I could not tie that commit to the number. **Claimed only.**

**A waiting shell uses under 1% of a core, down from about 3% (0.0.17). Confirmed.** `fx-cpu-1`

- `a3f88d7a6` (`command_runner.zig`): the process tree was read every 1 ms. The read backs off to 25 ms, and the child's exit still wakes the loop at once.

**A 600-step turn that waits on a question: about 100% to 9-16% CPU (0.0.20). Confirmed.** `fx-tui-6`

- `51b088caa`: the wait row painted about 17 times a second. It now paints when its text changes, and the loop sleeps until then.

**Exit: 1,003 to 23 ms (0.0.13). Mechanism confirmed; attribution inferred.** `fx-exit-1`

- `525b3804e` (`session/profile_usage_store.zig`): exit waited on another process's ledger lock, once for each record, and each write read the whole ledger again. Now exit does not wait, unpublished usage stays with the session, and the ledger is rewritten about once a day.
- That commit's first tag is v0.0.14, one release after the claim.

### 1.3 Doing slow work once, or later

**Shell with heavy startup files: 238.8 to 27.9 ms (0.0.13). Head only.** `fx-shell-1`

- `src/core/terminal/shell_snapshot.zig:1-18`: the login shell runs once per process. Its environment, aliases, functions and some options are captured and replayed into a clean shell.
- A changed startup file marks the snapshot dirty. If capture fails or passes its limits, the command gets a full startup.
- `benchmarks/shell_command_overhead.py` checks a count as well as a time: `rc_loads` (`:10`) must be 1.

**First screen 1.6x to 23x faster, by terminal (0.0.13). Head only.** `fx-tui-3`. See the TUI section.

**First prompt after launch: 2,016 to 39 ms with a 2 s catalog (0.0.21). Confirmed.** `fx-startup-2`

- `f1e943389` keeps the last model catalog on disk, keyed by a hash of address, team, account and kind of access. The fetch replaces it. A model missing from the copy still waits for the fetch.

**No MCP server starts at launch (0.0.21). Confirmed.** `fx-startup-3`

- `6ae9cb46d`: ten servers used to mean an owner, a stop helper and ten processes before the first key.
- `bfc86815b` keeps each server's tool names in a private file, keyed by its launch configuration, so the menu is ready without the server.

**ACP `initialize` about 180 ms sooner (0.0.19). Confirmed.** `52313c5ef` and `36e22edef` answer first and load after.

**A thread per chat starts with its first work (0.0.21). Confirmed.** `fx-threads-1`

- `3c07fc9e1`: 256 idle chats went from 273 threads and 103 MiB to 13 threads and 32 MiB on Linux.

### 1.4 Holding less memory

**100 file reads: 145 to 21 MiB (0.0.21, macOS). Mechanism confirmed; the split between the causes is inferred.** `fx-memory-1`

- `4dc487e37`: the turn's arena now takes pages straight from the OS (`orchestrator.zig:12442`), so they go back when the turn ends. A tool result that needed no cleaning is lent instead of copied. A callback's permission snapshot has its own short arena.
- Its test counts requested bytes, which catches a second copy with no timing.
- `7a8c27662` did the same for Linux and for tool images, after the release.

**600-step turn: 2.08 GB to 646 MB (0.0.20). Confirmed.** `fx-memory-2`

- `8f5289de8` (`src/ui/transcript/frozen_prefix.zig`): finished steps of the running turn join the frozen prefix, so they are not laid out again. Tests compare it with a full render.

**Paged ACP load of an 11 MiB chat: 841.2 to 101.5 MiB (0.0.20). Confirmed.** `fx-memory-3`

- `6156890a3`, `ab8e59a16` and `1153d48c9` read each page into one scratch arena that is cleared before the next page. Freeing pages one by one was not enough: about 5 MB stayed in malloc's lists.

**Saved images: 381.8 to 116.5 MiB, turns 939 to 288 ms (0.0.15). Confirmed.** `fx-memory-4`

- `6451bd764` stores an image once, in a file named by its digest. Memory and checkpoints carry a handle. `74f3c15c2` shares one copy.

**Long turns use 17x less memory (0.0.11). Head only.** `benchmarks/long-turn-memory.md` names the mechanism: separate arenas for the checkpoint rebuild and for each provider attempt.

### 1.5 Not repeating work for text that did not change

**3.9x less typing lag with six streaming commands (0.0.21, macOS). Confirmed; the share of each commit is not known.** `fx-tui-1`

- `4fb6c08bd`: past the retention limit, output is only counted. A running byte total replaces a rescan.
- `0b41d320f`: each frame borrows the cached transcript. Before, it cloned and compared it.
- `a5abe70e8`: all agents share one 32 ms budget for each loop pass.
- `fa1d623b6`: Ctrl+O pages are sized by what they cost to render.

**`@` search: 40 to 2 ms a key (0.0.20). Confirmed.** `fx-search-1`

- `9cef87348` (`src/core/workspace/file_index.zig:1252-1257`): a byte test rejects most accented and CJK paths before any Unicode decoding. A false answer is proof of no match, so results are the same.
- Measured by `benchmarks/file_index_bench.zig`.

**`/trace`: 2.9 s to under 100 ms (0.0.20). Confirmed.** `f54d778cb` runs git and ps in a job, not on the input loop. `fx-tui-8`

**Resume picker: 7.75 to 0.40 s (0.0.19). Claimed only** for the number. `0fb754d43` moved the open to a worker and shows sessions as soon as the index is read.

**Status and session commands (after 0.0.21, no headline). Confirmed.** `fx-status-1`

- `12db99c71` removes the second and third reads of the settings file and 42 mapping calls, with byte-identical output.

**A faster JSON parser (0.0.17). Confirmed.** `fx-json-1`

- `ad4dbbf33`: the field after the last match is tried first, since writers keep an order. Short keys compare as two machine words. Differential tests hold it to the library parser's results and errors.

### 1.6 Sending fewer tokens

**"41% fewer tokens" (0.0.16) means uncached input tokens, not all tokens. Confirmed.** `fx-tokens-1`

The gain is prompt-cache hits. Requests that broke the cached prefix fell from 80 to 10 over ten model families. One family used 3% more. The changes:

1. `5c440cf44` sets two cache markers for Anthropic models: after the system prompt and tools, and at the end of the stable context. `173f50792` does the same for GPT-5.6 and later.
2. `5596d8cc3` writes paths relative to the workspace, so all worktrees of a repository share one prefix.
3. `540176a0a` puts a named skill's text on that turn's message, not in the system prompt.
4. `61bd2b7dc` sends the runtime context once and appends changes.
5. `c42be5669` appends a folder's rules as a note when they arrive mid-session. A stamp (size, time, inode) stops a repeat. Models that cannot take the note keep the old behaviour.

Measured by `tests/evals/prompt-cache-ab.ts` (`72c2d52bd`): a recording proxy counts prefix breaks for two builds, and the run fails when the candidate breaks more.

**Tool definitions 48% smaller (0.0.17). Confirmed.** `df0ea6b94`: 19.7 to 9.1 KB, about 2,000 to 3,300 fewer tokens in every request. `tests/evals/tool-schema-ab.ts` checks that models still call the tools correctly. `fx-tokens-2`

**Cache reads 61.3% to 82.0% of later input (0.0.17). Confirmed.** `src/core/tooling/toolbox.zig`: the prompt holds a menu of tools (at most 32 KiB, `:751`), and the model asks for a schema when it needs one. `eca93d314` keeps the menu the same across compaction. `fx-tokens-3`

### 1.7 A smaller binary

**Linux binaries 36.6% (arm64) and 31.1% (x86_64) smaller (0.0.17). Confirmed.** `fx-size-1`

- `ed328a277`, `f8dd6c52c`, `e8e7992b8`, `a2b6a0a79`: profile-guided size optimisation. Code that the profile never runs is compiled for size and outlined; hot code keeps its speed (`scripts/pgso/`).

**libfx downloads about 60% smaller (0.0.16). Confirmed.** `f4dd9daaa` and `03f1a976a` install only your platform's addon.

### 1.8 Numbers with no evidence in the fetched history

| Release | Claim | Mark |
| --- | --- | --- |
| 0.0.16 | 50-59% less CPU over 1,000 tool steps | claimed only: no commit names it |
| 0.0.16 | macOS arm64 binary 2.8% smaller | claimed only |
| 0.0.15 | text sessions resume about 18% faster | claimed only |
| 0.0.13 | exit with MCP servers 20.6 to 7.4 ms | claimed only |
| 0.0.12 | `fx sessions` 95 to 0.17 s; `--resume last` 33 to 0.5 s | claimed only |
| 0.0.11 | `/resume` 60x, `@` 6-40x, gateway setup 48x (connections reused across turns), usage 100x, stuck MCP exit 40x | claimed only |
| 0.0.10 | turns 1.6x, model requests start 2.5x faster | claimed only |
| 0.0.8 | libfx start 40x, binary 7.49% smaller, 0.5 ms before terminal setup, host-tool round trips 3.10 and 1.56 ms | claimed only |
| 0.0.8 | 22 TUI actions within 15 ms at p95 | the test is at head: `tests/e2e/tui-performance.test.ts` |
| 0.0.17, 0.0.19 | libfx addons 10-13% and 29-32% smaller | the PGSO pipeline is at head; I did not trace the commits |

## 2. Their method

### What they do

1. **Rules come first.** `RULES.md` states five laws of responsiveness (R2.1-R2.5) and a cap on every store (R3.7). For example, startup makes no network call, starts no helper, does no blocking disk work before the first paint, and does not grow with saved sessions. Some rules name the CI job that holds them.
2. **A startup budget in CI.** `bench-startup` (`.github/workflows/pr.yml:3281`) uses hyperfine: 10 warmups, 100 runs, and a mean of at most 2 ms on Linux. A command over budget is measured once more before it fails (`d480f6f80`).
3. **Counts beside times.** The shell benchmark requires one startup-file load as well as a median of 60 ms or less. The memory test counts requested bytes. The cache eval counts prefix breaks.
4. **Paired runs for a comparison** (`scripts/pgso/README.md:410-424`):
   - The order alternates AB, BA.
   - Startup gets at least 1,000 samples, heavy cases at least 50.
   - It fails when p50 or p95 is more than 10% slower.
   - One retry is allowed, and the first result is kept.
   - Both binaries are copied and checked by hash, so the page cache treats them alike.
5. **They test the machine.** Runs of one build against itself showed 10-19% noise on a macOS runner, so that runner does not gate.
6. **Synthetic data, real terminal.** Fake gateways send text at a known pace; fixtures write 10,000 to 200,000 sessions; time runs from a key press to bytes on a pseudo-terminal.
7. **Binary size for each pull request.** The report names the symbols that grew: a warning at 16 KiB, a failure at 32 KiB. At head the script only warns (`ENFORCE_BUDGET = False`).
8. **Before and after in the commit and the changelog,** with platform, workload and size.

### Where it is weak

- Startup is timed on Linux only.
- Long-turn memory (under 512 MiB) runs only when someone starts it.
- The size limit does not block.
- Several headline numbers have no script, so nobody can repeat them. `7647d8f8c` once removed shell timings from the changelog.

### What to copy

**Into Ergo's bench declaration**

| Field | Why | Seen in |
| --- | --- | --- |
| `counts`: bytes read, opens, allocations, processes, wakeups, each with an exact limit | no noise, so one run gates; opcount already gives exact series | `rc_loads == 1` |
| `grows_with`: an input size and the counts that must stay flat over it | catches "cost grows with saved sessions", the most common fault in fx | R2.2, `startup_saved_sessions.py` |
| `pair`: base and candidate, alternating order, p50 and p95 | comparisons survive a busy machine | PGSO README |
| `self_check`: base against base first; a noisy host gives no verdict | a noisy host cannot pass or fail anything | their macOS runner |
| `first_run`: reported apart from the rest | building a cache must not hide in a median, or spoil it | `resume_first_page.py` |
| `peak` and `after`: memory at the peak and once work is done | fx's 145 MiB was memory kept after the turn | `4dc487e37` |

**Into a port's gate**

1. Gate exact counts on every run: opens, bytes read, processes, allocations before `main`.
2. Gate time only in pairs, retry once, and keep both results.
3. Run each listing or search at two input sizes, 10x apart, and check that the flat counts stay flat.
4. Record binary size with the symbols that grew, and make it block. fx's only warns.
5. Give every published number a command that repeats it.

## 3. What it means for us

### 3a. Ergo's std, compiler and lint

Ranked by expected gain. The gains for Ergo are **guesses** until a bench runs. "Lack" was checked against Ergo's std sources where the row says so.

| # | Default | Kind | fx evidence | Smallest program | Ledger |
| --- | --- | --- | --- | --- | --- |
| 1 | **Read a part of a file.** `fs.ReadTail`, `fs.ReadRange` and lines from the end. I found no range or tail read in std `fs` (`MapFile` exists) | std | `f8df30eb8`, `295faf48d` | `log-page` | `fx-startup-1` |
| 2 | **An index beside a log.** A std `journal` view that keeps a derived head file, checks it by inode, length and checksum, and rebuilds when it is wrong. The program names the fold; std keeps the file | std | `1718dd7fb`, `42c37607e` | `log-page` | `fx-listing-1`, `fx-storage-1` |
| 3 | **Bounded command output.** `exec.Result.Stdout` is one string with no limit. Default: keep a head and a tail, count the rest, spill the full text to a file on request | std | `4fb6c08bd`; 64 KiB results and 8 MiB stored text (`tool_result_limits.zig:11`, `result_store.zig:21`) | `capture-head` | `fx-output-1` |
| 4 | **No sleep loops.** Flag `Scheduler.Sleep` in a loop that only checks a condition, and offer the event: child exit, channel, file watch | lint | `0efd1a8f9`, `2289cc909`, `a3f88d7a6` | `poll-wait` | `fx-shell-2`, `fx-cpu-1` |
| 5 | **Memory that ends with a step.** A task scope or loop body whose garbage goes back to the OS at a known point; `arena` as the default for a scope that lets nothing escape | std, then compiler | `4dc487e37`, `1153d48c9` | `turn-memory` | `fx-memory-1`, `fx-memory-3` |
| 6 | **Lazy package values.** Build a package-level `let` on first use unless it is constant. I did not check what the compiler does today | compiler | R2.2, `app_bootstrap_runtime.zig:367-390` | `eager-table` | `fx-tui-3` |
| 7 | **No whole-list fold inside the loop that appends to the list** | lint | `4fb6c08bd`, `6b2fb5333` | `recount` | `fx-tui-1`, `fx-tui-5` |
| 8 | **Search without copying.** A case-blind find that allocates nothing and rejects on bytes first. Today the natural way is `ToLower` on every line | std, lint | `9cef87348` | `fold-find` | `fx-search-1` |
| 9 | **The last answer, then the fresh one.** A std cache for a network value: use the disk copy, fetch behind it, and key it by who asked | std | `f1e943389` | A program that prints the first name in a remote list and exits: it waits for the network on every run | `fx-startup-2` |
| 10 | **Read a file once per run.** Flag two reads of one constant path; std `config` loads once | lint | `12db99c71` | `read-again` | `fx-status-1` |
| 11 | **Run the program, not a shell.** Flag a login shell given a constant command | lint | `shell_snapshot.zig:1-18` | `shell-again` | `fx-shell-1` |
| 12 | **Smaller binaries from a profile.** Compile code the profile never runs for size, as an option of the native route | compiler | `ed328a277`, `f8dd6c52c` | Any port's `--version`: compare size and startup | `fx-size-1` |
| 13 | **JSON keys in the usual order.** Try the next field first; compare short keys as words | std | `ad4dbbf33` | Decode 100,000 records of 12 fields with `json.DecodeStream` | `fx-json-1` |
| 14 | **A task gets its thread or stack with its first work** | std, lint | `3c07fc9e1` | Open 256 idle actors and print resident memory | `fx-threads-1` |

Rows 1 to 4 are the pit of success: each is a choice the author cannot make today, or makes wrongly by writing the shortest code.

### 3b. Our ports

The first column says what I read. "Read" means the source; the rest is inferred from the brief.

| # | Port and command | Pattern | What to do |
| --- | --- | --- | --- |
| 1 | **reclaim** `survey` (443 s on a real home). Read: `survey.ergo:163-203`, `mac.ergo:120`, `measure.ergo:23` | shared worker pool; do not walk again what did not change | Rule roots are measured one after another; only the Mac part runs in parallel, with 4 jobs by default. Put every tree in one `tasks.Transform`. Then keep each tree's total between runs. A folder's time does not show a change deeper down, so the check needs file-system events or a stamp for each folder. An `apply` must still measure afresh. The gain is a guess: at most the job count from the first step, far more from the second |
| 2 | **reclaim** `survey`, first output | first paint before full work (`32624e4d2`) | Print each tree as it is measured, then the sorted list. Total time is the same; time to the first line is not |
| 3 | **manna** `find`. Read: the embed command loads `tokenizer.json` and the model, then answers a line at a time | load once, reuse (`shell_snapshot.zig`) | The command can already serve many lines, so keep it alive between finds, with an idle limit. Otherwise write the parsed tokenizer as a flat file that can be mapped, checked by the source's size, time and hash. Answer text-only matches before the model is ready |
| 4 | **okra** `skills` over GitHub. Read: `github/skills.ergo:115-150` | fewer round trips (`42c37607e`, `f1e943389`) | Discovery asks for the listing of every folder, one request after another. One recursive tree request gives the same names. Fall back to the walk when the answer says it was cut short |
| 5 | **okra** `skills` list. Read: `cli/skills.ergo:80-108` | read a head, not a file | It needs a name and a description. Read each skill file's first 4 KiB, and more only when the front matter is longer |
| 6 | **linear** `issue list`. Read: `MEASURE.md` (native route: 4.5 ms to start, 6.5 ms to list, against a scripted answer) | saved copy, then fresh | The process is already fast, so on a real network the request is what is left (inferred). Keep teams, states and labels on disk, keyed by workspace and account. Never show a saved issue list as the current one |
| 7 | **ytt**. Source not read | warm connection, streamed output | Print the transcript as it is decoded, and reuse one connection for all requests of a run. Inferred |
| 8 | **All ports**, `--version` and `--help` | startup counts | Gate opens, bytes read and allocations before `main` |

### 3c. Atlas's core and the OpenCode mods

The TUI is in section 3d.

**Atlas's core, by expected gain**

1. **Session store.** One append-only log per session, one index for all, and a derived page of the newest sessions. Listing never opens a log (`7df43110f`, `1718dd7fb`).
2. **Resume.** Load from the last compaction. When that range passes 20 MiB, start at a turn inside the last 20 MiB, and say so to both the model and the person (`295faf48d`).
3. **Tokens.** Treat the prompt as a log:
   - Order: system text and tools, stable context, conversation, this turn's context.
   - Never edit what was sent. A changed rule, a skill or a new directory is appended.
   - Write paths relative to the workspace.
   - Keep the tool list fixed, with a menu for the rest.
   - Test it: replay a session and compare each request's bytes with the one before. A break is a failure.
4. **Tool output.** The model gets at most 64 KiB, a 4 KiB preview stays in the transcript, the full text goes to a file with a handle, and a read returns 8 KiB by default.
5. **Memory for each turn.** Give a turn, a provider attempt, a checkpoint and a compaction their own scope, and return its pages when it ends (`4dc487e37`, `74b90ec45`).
6. **MCP.** Start no server at launch. Show tool names saved from the last run, keyed by the server's launch configuration, and start a server on its first call or, when its names are unknown, on the first prompt.
7. **Shell.** Capture the login environment once. Return on the child's exit event, not on a tick.
8. **Images.** One file per digest; the conversation holds the handle.

**OpenCode mods**

Our own notes on the many-sessions freeze measured the subagent rows running again for every streamed token, over a tree of 171 sessions and 18,487 messages. That is fx's fault 4, with the same cure.

1. **Subagent rows (`subagents`)**: keep running totals for each session, change only the session that got the event, and cap updates at one per frame (`4fb6c08bd`, `a5abe70e8`).
2. **`cache`, `prime`, `skills`, `memory`**: anything they add to the system prompt must be the same bytes on every turn. Put what changes on the turn's message. Count prefix breaks for a replayed session (`540176a0a`, `72c2d52bd`). I did not read these mods.
3. **`tool-names`, `kernel`**: a tool list that changes mid-session breaks the prefix. Announce a new tool in a message instead (`eca93d314`).
4. **`idle-compact`**: stream the summary's input and free it as it goes (`74b90ec45`).
5. **`log-view`, `status`, `stall`**: read tails, and wait for an event rather than an interval. I did not check whether they poll.

## 3d. The TUI: how fx's is built, and what ours should do

### How a frame happens

1. The loop polls the terminal and a wake pipe. `src/ui/loop_timeout.zig:3-6` picks the wait: 0 when work is due, 1 ms when focused and active, 8 ms when active, 250 ms when idle. A known wake time shortens it.
2. Before it sleeps, the loop arms the wake pipe and then checks its queues again (`src/main.zig:2624`). That closes the gap where a worker posts just before the sleep. A TLA+ model covers it (`tests/tla/loop_wake`).
3. Each pass has one order: read input, apply posted results, drain the agents for at most 32 ms, commit one frame.
4. Any number of reasons to paint collapse into one request (`src/ui/render_request.zig`).
5. The frame is built from the transcript's frozen prefix and its live tail. The build checks for input every 4,096 units of work. If a key is waiting, it stops before writing a byte (`build_checkpoint.zig:4`, `:37`).
6. The result is compared with a shadow copy of the terminal's cells, and only the difference is written, inside a synchronized update (`terminal_diff.zig:652`, `:781`).
7. If the terminal takes only part of the bytes, fx owes it exactly the rest, in order (`24e4a733e`).

### What Atlas's TUI should do, by expected gain

**T1. Bound the work between two keys.** `fx-tui-1`

- fx: `a5abe70e8`; `app_worker_runtime.zig:58`. One 32 ms budget for each pass is shared by all agents. Once it is spent, the agent on screen and one hidden agent still apply one event each. The hidden one rotates, so no queue starves.
- Atlas: do the same in the loop, with the budget as a parameter and a law: the time between two input reads is at most the budget plus one event.
- Measure: `typing_backlog.ts` types a key every 65 ms in tmux while six workers print bursts of 64 lines, polls the pane every 10 ms, and reports p50, p95, the maximum and the largest gap.

**T2. Make a key cost the same at 100 and at 100,000 lines.** `fx-tui-5`

- fx: `6b2fb5333` (after 0.0.21). At 100,000 lines a key took about 17 ms. The caches were skipped while a reply streamed, revisions changed on each chunk, and frames compared the whole flow several times.
- Atlas: keep finished blocks as immutable rows with a running row offset. Only the live tail has a revision. Counting is constant-time and finding a row is a binary search. Add `grows_with: lines` to the bench.

**T3. Freeze finished work inside a running turn.** `fx-memory-2`

- fx: `8f5289de8`. The unit that freezes is a finished step, not a finished turn. A content hash keys it, and tests compare it with a full render.
- Atlas: freeze each block when it finishes, and property-test that the frozen and the full render are equal at any width.

**T4. Paint first, then load.** `fx-tui-3`

- fx draws the header, the composer and the footer before these are ready: the credential (`app_bootstrap_runtime.zig:367-390`, a worker), revocations (`:510`), skills and other sources (`:525`), the model catalog and MCP (`app_render_runtime.zig:1789-1793`, hooks that run after the first frame). A resumed session still waits for its credential.
- The gain varies by terminal (1.6x to 23x) because fx asks the terminal questions at launch, such as its background colour, and some answer slowly or never. That cause is **inferred** from the benchmark, which can act as a terminal that ignores the colour query (`first_frame.py:64`).
- Atlas: paint with no file read except the settings, and never wait for a terminal's answer. Repaint if the colour turns out different.
- Measure: `first_frame.py` opens a new pseudo-terminal, answers the queries, stamps the first frame, and interleaves the binaries after warmups.

**T5. Open a list from a page, not from the store.** `fx-listing-1`, `fx-tui-4`

- fx: 105.02 to 3.39 ms at 10,000 chats. Before `32624e4d2`, the picker took 14 s at 200,000.
- Atlas: the worker hands over the first page and wakes the loop. The full list replaces it later and keeps the selected row. Search and a change of scope wait for the full list.

**T6. Open a session off the UI thread.** `fx-tui-9`

- fx: `0fb754d43`. A worker reads and decodes. The UI replays a few milliseconds a pass into a detached transcript, which is then installed in one step. Esc drops the open and its lock.
- Atlas: the same. The visible session must change only at the install.

**T7. Paint streamed text in the next frame.** `fx-tui-2`

- fx: `c9e2f7186` removed the pacer. While a reply continues, `a50ccb16c` batches the frames between.
- Atlas: no typing animation. The first chunk paints at once; later chunks share the frame clock. The owner of the look may want a pacer: it costs about 14 ms on a short reply.

**T8. Give keys the right to stop a frame.** `fx-tui-7`

- Atlas: build a frame as a value, check for input as it is built, and write only a finished one. Limit how many frames in a row a key may stop, or fast typing freezes the screen. fx allows 4 (`src/ui/render_request.zig:71`).

**T9. Cap what one command can hold.** `fx-output-1`

- fx: 1 MiB for each command (`transcript/runtime.zig:6694`). Beyond that it counts bytes and says how many were dropped.
- Atlas: keep a head and a tail, with the full text in the tool's file. Images stay on disk; the transcript keeps the handle and the size in cells.

**T10. Sleep when nothing changes.** `fx-tui-6`

- fx: `51b088caa`, from about 17 frames a second to none between changes.
- Atlas: every moving element states when it next changes. The loop sleeps until the earliest. Bench: frames painted in 10 idle seconds must equal the changes.

**T11. No child process or lock on the input path, at exit too.** `fx-tui-8`, `fx-exit-1`

- fx: `f54d778cb` and `525b3804e`. One deadline covers the whole exit (`src/main.zig:1605`).
- Atlas: restore the terminal first, then flush under one deadline. What did not flush stays in the session log for the next start.

### Scrollback and long transcripts

- The main screen prints into the terminal's own scrollback, so the terminal holds old text and fx does not redraw it.
- At head, the whole current session stays in memory (`transcript_window.zig:12-16`). Only cycles before the last compaction are read back from the log. `83372e87d` made that split: over 40 turns and 2,400 calls, stalls over 100 ms went from more than 120 to none.
- Ctrl+O shows a window of blocks, with pages sized by render cost (`fa1d623b6`).
- **Atlas can go further**: keep only layout facts for old blocks and read their text from the log when they are shown. The cost is a disk read for a jump far back.

### Our OpenCode TUI

Our notes put 62-93% of the main thread in promise continuations and 23-25% in store proxies, and at most 0.9% in native drawing during a freeze. So faster drawing will not help. In order:

1. Batch store writes: apply all queued events, then notify once (T1).
2. Compute rows from plain objects kept outside the store, with one total per session (T2, T3).
3. Unload messages of child sessions that no view shows. The notes infer that the TUI holds all of them (T9).
4. Bench it as `typing_backlog.ts` does, with eight busy children.

### How fx benches its TUI

| Question | Script | How |
| --- | --- | --- |
| Key to paint | `tests/e2e/tui-performance.test.ts` | 5 warmups, 50 samples, p50, p90, p95 limits of 8, 12 and 17 ms, taken from fx's own recording of input and output; also memory, threads and open files |
| Typing under load | `benchmarks/typing_backlog.ts` | see T1 |
| First words | `benchmarks/stream_latency.ts` | a fake gateway stamps the send; interleaved runs |
| First paint | `benchmarks/first_frame.py` | see T4 |
| Picker | `benchmarks/resume_first_page.py` | see T5 |
| Key in a resumed long session | `benchmarks/resume_key_latency.ts` | its own pseudo-terminal; at most 3 ms a key |

For Atlas: the recording is the best idea here. A frame log with times comes from the program itself, needs no screen polling, and can be replayed.

## 4. What not to copy

1. **Usage that is not yet published at exit** (`525b3804e`). It stays in the session and is published on the next resume. A session that is never resumed leaves the shared total too low (inferred). Atlas should publish leftovers at any next start.
2. **A replayed shell environment** (`shell_snapshot.zig`). It captures selected options and watches startup files. A startup file that depends on the time, the folder or a file it reads itself can be stale (inferred), and people must know `/shell reload`. fx also changes the approval epoch when it recaptures; anyone who copies the speed must copy that.
3. **Dropping output past 1 MiB from the screen** without a handle to the full text. A count is honest, but the text is gone from view.
4. **The memory kept for a whole session** (`transcript_window.zig:12-16`). It is fast to scroll, but it grows until `/new`.
5. **An allocator that asks the OS for every page** as a general default. It suits a big arena that lives for one turn. `12db99c71` removed 42 mapping calls that came from using it for small things.
6. **A saved model catalog without its safeguards.** The copy can be old. fx keys it by account and team and still waits for the fetch when a model is missing.
7. **The first page of a list as if it were the whole.** fx makes search and scope changes wait for the full listing. Without that, a search says "not found" for a chat that exists.
8. **Reopening only 20 MiB** without telling the model. fx puts a note in the history; without one, the model answers as if it had read everything.
9. **Warn-only limits.** The binary-size check does not fail and the memory benchmark runs by hand. That buys merge speed with later regressions.
10. **"41% fewer tokens" as a headline.** It counts uncached input only. Report total, cached and uncached input separately.
11. **Skipped checks on files.** `12db99c71` says it keeps every safety invariant while it drops calls such as a repeated `fchmod`. That is true only with its preconditions; copy the test with the shortcut.

fx's best habit is the reverse of these: every derived file can be deleted, is checked before use, and falls back to the slow, correct path.

## 5. What I could not confirm

- **Any number**, by running it: fx was not built or run.
- **Commits before 2026-09-19.** The clone is shallow, so releases 0.0.8 to 0.0.13 have no history here (table 1.8).
- **Three later claims with no commit found**: 50-59% less CPU, 18% faster text resume, and the picker's 0.40 s.
- **Shares.** Which commit gave how much of the 3.9x typing gain or of the 145 to 21 MiB.
- **Pull-request discussions.** Only the repository and public docs were allowed, so I did not read them.
- **In our code**: whether Ergo builds package values before `main`, whether `turn-memory` shows kept memory, and everything marked inferred in 3b and 3c.
