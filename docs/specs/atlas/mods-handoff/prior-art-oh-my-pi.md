# Prior art: oh-my-pi (source review for Atlas)

- **Upstream**: `github.com/can1357/oh-my-pi` reviewed at tag/ref `v19.8.6-12-g6d6f9c90a8` (read-only source inspection; no install, no provider runs) plus Can Bölük's benchmark post (`blog.can.ac/2026/02/12/the-harness-problem/`, 2026-02-12).
- **Epistemic labels**: Every claim below is tagged `[read-in-code]` (verified directly in upstream source), `[measured-by-them]` (reported in their blog/source comments), or `[guess]` (projection onto Atlas or unmeasured inference).
- **Atlas baseline assumed**: Native self-hosted Ergo harness; orchestrator root with many cheap-model workers in lanes/boxes; persistent TS code kernel where every tool is a function; provider pool with pacing; typed hand-backs checked by a validator; clickable TUI; strict prompt-cache discipline.

---

## 1. Hashline edits

### How it works
- **Current anchor format**: A file section header `[PATH#XXXX]` carries a single 4-uppercase-hex file-level hash—the low 16 bits of `xxh32` (seed 0) over the file with trailing spaces/tabs/CR stripped per line—while read output prefixes every line only with bare 1-based line numbers `N:line` `[read-in-code]`.
- **Patch DSL**: Wrapped in `*** Begin Patch` / `*** End Patch`, hunks use `PUT N.=M:` (inclusive replace), `PUT <N:` / `PUT >N:` / `PUT >$:` (gap insert), `PUT N*:` / `PUT >N*:` (tree-sitter/Markdown syntax-block ops), `CUT N.=M [@reg]` and `PUT ... @reg` (transactional clipboard registers), `REM`, and `MV DEST`, with `+`-prefixed payload rows `[read-in-code]`.
- **Session snapshot store**: Rust `EditStore` keeps up to 256 paths, 4 full-file versions/path (64 MiB cap; files >4 MiB unstored, >64 MiB untagged), 64 historical tags/path, and per-snapshot `seen_lines` provenance (carrying seen lines across edits up to `CARRY_MAX_EDITS = 1024`) `[read-in-code]`.
- **Stale-file handling (recovery before refusal)**: On tag mismatch, `try_recover` diffs the retained tagged snapshot against disk (`omp_diff::line_runs_str`), checks uniform offset + untouched neighbor context + AST `enclosing_context` match + `aimed_at_authored_lines` similarity + tree-sitter clean-parse non-regression (its `parses`-`cleanly` check); only if recovery fails does it refuse with `MismatchDetails` showing relocated `*` lines, the current tag, and cross-file tag origin hints (e.g., worktree vs main checkout) `[read-in-code]`.
- **Unseen-lines & no-op guards**: Edits targeting lines never displayed in `read`/`grep` fail with `Rejection::UnseenLines` (revealing up to 40 lines + context so the model can retry in one round), with a shift-rescue path when a follow-up edit already renumbered below an earlier edit; 3 identical no-ops trip `NOOP_HARD_LIMIT` `[read-in-code]`.
- **Token cost of anchors**: The Feb 2026 blog v1/v2 tagged *every* line (`1:a3|...`), costing ~3–4 extra tokens per read line `[guess]`; the current file-tag format pays ~3–4 tokens *per file read* (`[path#ABCD]`) and zero extra tokens per line over ordinary `N:` numbering `[read-in-code]` `[guess]`.
- **What their benchmark measured**: 16 models × 3 runs × 180 single-file mutation tasks on React (and a newer `typescript-edit-benchmark` verified after Prettier formatting, ignoring blank-line count on code), comparing `apply_patch`, `str_replace`, hashline v1, and hashline v2 `[measured-by-them]` `[read-in-code]`. Grok Code Fast 1 jumped 6.7% (`patch`) → 66.7% (`replace`) → 68.3% (v1) → 71.3% (v2); MiniMax M2.1 went 23.3% → 55% → 55% → 65%; Haiku 4.5 63.3% → 65% → 68.3% → 76.3%; Gemini 3 Flash 73.3% → 70% → 78.3% → 81.3%; Grok 4 Fast cut output tokens −61% (vs `replace` it scored 46.3% vs 46.7%); DeepSeek V3.2 *regressed* (80% `replace` → 71.7% hashline, +20% tokens) and GPT-5.2 Codex spent +26% tokens (81.7% → 81.3%) `[measured-by-them]`.

### Evidence
- `crates/edit/src/store.rs`, `crates/edit/src/modes/hashline/format.rs`, `crates/edit/src/modes/hashline/types.rs`, `crates/edit/src/modes/hashline/patcher.rs`, `crates/edit/src/modes/hashline/recovery.rs`, `crates/edit/src/modes/hashline/mismatch.rs`
- `crates/edit/src/modes/sloppy/mod.rs`, `packages/coding-agent/src/edit/settings.ts`, `packages/coding-agent/src/utils/edit-mode.ts`, `packages/coding-agent/src/edit/hashline-compact.md`
- `packages/coding-agent/src/tools/hashline-format.ts`, `packages/coding-agent/src/tools/read-format.ts`, `packages/coding-agent/src/tools/details/read.ts`
- `packages/typescript-edit-benchmark/src/verify.ts`

### README vs code
- The README headline cites the Feb 2026 10× jump (6.7% → 68.3%) without clarifying that 6.7% was `apply_patch` while `str_replace` was already 66.7%, and implies per-line hashes are the default edit mode `[read-in-code]` `[measured-by-them]`.
- In the actual code, **`edit.mode` defaults to `"sloppy"`** (`@@:open` / `@@:find` / `@@:rep` tolerant literal search-and-replace), not `"hashline"` `[read-in-code]`.
- Even when `edit.mode` is `"hashline"`, `resolveEditMode()` **silently downgrades back to `"replace"`** for `kimi`, `mimo`, `minimax`, `deepseek`, `stepfun`, `codex-spark`, `glm-flash 5.3.0`, and `qwen 3.8.0`—meaning half the cheap-model roster no longer gets hashline by default `[read-in-code]`.
- Hashline itself no longer uses per-line hashes (`1:a3|`); it uses a 4-hex file tag + line numbers + Rust diff-based stale recovery + unseen-line guards `[read-in-code]`.

### Cost to build in Atlas
- **Small** for file-tag `[path#XXXX]` + line-range `PUT`/`CUT` + stale-tag refusal + `seen_lines` tracking in Ergo (no tree-sitter needed for v1) `[guess]`.
- **Medium** if adding AST-checked stale-tag recovery (`try_recover`) and `N*` syntactic block ops (requires language parsers) `[guess]`.

### Fit with Atlas constraints
- High fit for cheap workers *only after* per-model verification: file-level `[path#XXXX]` eliminates the per-line read-token tax (protecting prompt budgets and cache size) while preventing blind edits to stale/unseen lines in parallel lanes `[guess]`.
- Because omp itself backed off hashline to `sloppy`/`replace` on several cheap models, Atlas should keep the edit format configurable per model family rather than hard-coding hashline globally `[read-in-code]` `[guess]`.

---

## 2. Stream rules (TTSR — Time-Traveling Stream Rules)

### How it works
- **Rule definitions**: Markdown files with YAML frontmatter declaring `condition` (regex), `astCondition` (ast-grep on `edit`/`write`), or `question` (post-hoc yes/no LLM judge, threshold `0.7`), plus `scope`, `globs`, `agents`, `interruptMode` (`always | prose-only | tool-only | never`), and `repeatMode` (`once | after-gap | always`) `[read-in-code]`.
- **Incremental stream matcher**: `TtsrManager` keeps per-stream `StreamBuffer` instances (`text`, `thinking`, `toolcall:<id>`). `LinearRegExp` conditions run via streaming automata; general regexes are statically classified (`analyzeCondition`) into `sliceSafe` / `lineLocal` / `monotonic` to scan only new line regions on deltas and defer cross-line lookarounds until finalization `[read-in-code]`.
- **Pacing & tool streams**: `toolcall_delta` checks are skipped unless a rule can interrupt that tool, and paced to every `250 ms` (`PARTIAL_TOOL_CHECK_INTERVAL_MS`) to avoid O(n²) argument re-parsing; `astCondition` runs once on finalized args in `beforeToolCall`; bridged kernel calls go through `beforeBridgedToolCall`/`afterBridgedToolCall` `[read-in-code]`.
- **Abort and retry mechanics**: On an interrupting match, `TtsrCoordinator.#handleMatches` aborts the active stream (`agent.abort`), awaits `agent.waitForIdle()`, and under default `contextMode: "discard"` splices out *only* the interrupted assistant message, its `toolResult`s, trailing agent-attributed hook context, and any empty aborted assistant message via `agent.replaceMessages`. It then appends a `customType: "ttsr-injection"` message (wire `role: "developer"`, XML `<system-interrupt>` with escaped matched excerpt) and schedules `agent.continue()` `[read-in-code]`.
- **Prompt-cache effect**: Because every message *before* the aborted assistant turn is untouched byte-for-byte, the entire prior conversation prefix remains a prompt-cache hit; only the newly appended `<system-interrupt>` developer message and the retried assistant reply miss cache (same prefix preservation holds under `contextMode: "keep"`) `[read-in-code]`.
- **Compaction survival & loop prevention**: Firing records a `TtsrInjectionEntry` (`type: "ttsr_injection"`) in the session journal; on rebuild, `session-context.ts` scans the full branch past compaction and calls `ttsrManager.restoreInjected`, setting `lastInjectedAt: 0`. Repeat loops are blocked by `repeatMode` (default `once`, or `after-gap` with default `repeatGap: 10`, or `always` with gap `1`) plus recording `retryTurn = messageCount + 1` so the retry turn itself is exempt, and `#emittedTriggerRules` dedupes delta+end firings `[read-in-code]`.

### Evidence
- `packages/coding-agent/src/export/ttsr.ts`, `packages/coding-agent/src/export/ttsr-settings.ts`, `packages/coding-agent/src/export/ttsr-scope.ts`
- `packages/coding-agent/src/session/ttsr-coordinator.ts`, `packages/coding-agent/src/session/ttsr-outputs.ts`, `packages/coding-agent/src/capability/rule.ts`
- `packages/coding-agent/src/prompts/system/ttsr-interrupt.md`, `packages/coding-agent/src/session/session-context.ts`, `packages/coding-agent/src/session/session-manager.ts`, `packages/coding-agent/src/sdk.ts`
- `packages/agent/src/compaction/branch-summarization.ts`, `packages/agent/src/compaction/messages.ts`

### README vs code
- **Major discrepancy on compaction survival**: The README claims *"Injections survive compaction, so the fix sticks."* In the code, `TtsrInjectionEntry` only persists rule *names* to `#injectionRecords` across compaction—the actual `<system-interrupt>` custom message is summarized/discarded on compaction like any normal message, and `branch-summarization.ts` explicitly drops `ttsr_injection` entries `[read-in-code]`. Under default `repeatMode: "once"`, surviving the record actually **prevents the rule from re-firing** after compaction if the model forgets it `[read-in-code]`.
- The code also has two extra matcher classes not highlighted in the README: `astCondition` (pre-tool-call ast-grep) and post-hoc `question` rules evaluated asynchronously by a `judge` model `[read-in-code]`.

### Cost to build in Atlas
- **Small** for regex stream-watcher + abort + drop-last-assistant + append developer reminder + retry + per-rule cooldown in Ergo (skipping AST and LLM-judge tiers) `[guess]`.

### Fit with Atlas constraints
- **Excellent fit** for cheap-model workers and prompt-cache discipline: dormant rules cost 0 system-prompt tokens until triggered, mid-stream abort saves wasted completion tokens on bad trajectories (e.g., sleep-polling loops, forbidden commands), and tail-append retry preserves the cached prefix `[read-in-code]` `[guess]`.
- Atlas should fix omp's compaction bug by either resetting `injected` state on compaction (so rules can re-fire if forgotten) or pinning active injected rule bodies into the post-compaction summary `[guess]`.

---

## 3. Typed subagent results

### How it works
- **Schema compilation**: Callers supply JSON Schema or JSON Type Definition (JTD), compiled and LRU-cached by `buildOutputValidator` (`output-schema-validator.ts`). The same validator runs inside the subagent's `yield` tool and in `executor.ts:finalizeSubprocessOutput` so in-tool acceptance and parent finalization stay in lockstep `[read-in-code]`.
- **Incremental & strict-mode schemas**: `YieldTool` supports both terminal yields (`{ data }` or `{ error }`) and incremental section yields (`type: ["findings"]`, closed by a terminal data-less `yield({ type: "result" })`). `withSectionVariants` wraps an object `data` schema in `anyOf` covering each top-level property and array element type so strict-mode constrained-decoding providers allow partial section yields; `yield-assembly.ts` accumulates array-typed properties into arrays even for single emissions and overwrites scalars `[read-in-code]`.
- **Workpool cache-stable schema**: Retained workpool workers get a fixed, batch-independent `WORK_POOL_YIELD_PARAMETERS` (`{ key, data?, error? }`) for their entire lifetime so switching batches never alters tool schemas or busts the worker's prompt cache `[read-in-code]`.
- **Validation failure handling**: `YieldTool.#submit` rejects undeclared root keys (so payload put beside `data` isn't silently dropped), strips strict-mode `null` optionals, attempts lossless `JSON.parse` recovery if the model double-encoded `data` as a string, and validates against the schema with detailed issue paths. After `MAX_EMPTY_RESULT_RETRIES = 3` empty submits, it aborts the child; on schema failure it throws retryable tool errors up to `MAX_SCHEMA_RETRIES = 3`—and on the 4th failure **under default (non-strict) mode it accepts anyway with `schemaOverridden: true`** so the parent gets best-effort data, whereas `outputSchemaMode === "strict"` fails the task with `schema_violation` (exit code 1) `[read-in-code]`.
- **Skipped-yield reminder ladder**: If a worker stops without calling `yield`, `yield-driver.ts` sends up to `MAX_YIELD_RETRIES = 3` synthetic reminders, pinning `toolChoice` to `yield` on the final attempt (`forcedFinalYield`), and stops after `MAX_YIELD_TOOL_ERRORS = 6` consecutive rejected yields; async background job arrivals supersede an earlier yield (`supersedesYield`) `[read-in-code]`.
- **`agent://` addressing**: `AgentProtocolHandler` resolves `agent://<id>` to `<artifacts>/<id>.md` (or live transcript progress if unpublished, with a superseded warning if the agent is running a newer turn), and `agent://<id>/<seg1>/<seg2>` parses the sidecar JSON (fallback `<id>.md`) and walks object keys / numeric array indices via `extractJsonPath` (returning string fields unescaped as prose, other values as pretty JSON). It also supports `agent://<pid>/<id>` cross-instance reads and `write agent://<id>` peer/IRC messaging `[read-in-code]`.

### Evidence
- `packages/coding-agent/src/tools/yield.ts`, `packages/coding-agent/src/tools/output-schema-validator.ts`, `packages/coding-agent/src/tools/jtd-to-json-schema.ts`
- `packages/coding-agent/src/task/yield-driver.ts`, `packages/coding-agent/src/task/yield-assembly.ts`, `packages/coding-agent/src/task/executor.ts`, `packages/coding-agent/src/task/structured-subagent.ts`
- `packages/coding-agent/src/internal-urls/agent-protocol.ts`

### README vs code
- The README implies subagent results are strictly schema-validated objects every time `[read-in-code]`. In code, **default mode has an escape hatch (`schemaOverridden`)** after 3 schema failures so weak models don't discard usable work, while strict rejection requires `outputSchemaMode === "strict"` `[read-in-code]`.
- Also unadvertised in the README: incremental section yields, lossless JSON-string decoding, the 3-step forced-`toolChoice` reminder ladder, and the fixed workpool yield schema designed specifically for prompt-cache stability `[read-in-code]`.

### Cost to build in Atlas
- **Small** — Atlas already has typed hand-backs + validator; adopting shared in-tool/post-mortem validation, lossless JSON-string recovery, the forced-`toolChoice` reminder ladder, and `agent://<id>/path` JSON extraction is straightforward glue `[guess]`.

### Fit with Atlas constraints
- **Direct fit** with Atlas's typed hand-back validator and cheap workers: the lossless string-JSON recovery, undeclared-root-field rejection, and 3-attempt forced-`toolChoice` ladder directly fix the most common weak-model structured-output failure modes `[read-in-code]` `[guess]`.
- `agent://<id>/<field>` lets the orchestrator root inspect a single field of a large worker hand-back without pulling the whole payload into root context `[read-in-code]` `[guess]`.

---

## 4. The advisor role

### How it works
- **Architecture & what it reads**: `SessionAdvisors` spawns one or more independent `Agent` instances (configured via `advisor.*` or `WATCHDOG.yml`) with their own system prompt (`prompts/advisor/system.md`), model role, and default read-only tools `read`, `grep`, `glob` (plus `recall` if memory is active) and `advise({ note, severity })`. On each eligible primary turn (or only at final yield under `advisor.reviewMode: "agent-end"`, or every Nth turn via `advisor.reviewInterval`), `AdvisorRuntime` snapshots `primary.agent.state.messages`, slices only new messages past its cursor (realigning via `fingerprintMessage` if history was pruned), redacts secrets, and feeds them to the advisor `[read-in-code]`.
- **Advisor-side prompt-cache optimization**: `renderAdvisorDeltaChunks` (`delta-split.ts`) emits **one separate user message per primary source message** rather than growing a single user message (keeping the `[in progress]` marker on the last chunk only) so the advisor's own provider prefix cache grows monotonically (`cache_read` observed growing turn-over-turn in their tests) `[read-in-code]` `[measured-by-them]`. Additionally, `evictStaleToolResults` blanks the advisor's *own* old `read`/`grep`/`glob` results using an exact single-pass margin optimizer `f(i) = saved(i) - rewrite(i)` so eviction never rewrites more prompt-cache bytes than it saves `[read-in-code]`.
- **When it may inject & anti-spam guards**: `AdviseTool` enforces `AdvisorEmissionGuard`: suppresses empty/filler noise (`"stop"`, `"done"`, etc.), deduplicates via NFKC/punctuation-folded keys (allowing escalation `nit → concern → blocker`), and caps non-blockers at `ADVISOR_DEFAULT_BUDGET_PER_UPDATE = 4` (`blocker` exempt). Non-blockers emitted while the primary is mid-turn are held and flushed at turn end. `resolveAdvisorDeliveryChannel` routes `nit` to the non-interrupting `YieldQueue` (`aside`), `concern`/`blocker` to interrupting `steer`, enforces an `advisor.immuneTurns = 3` post-interrupt cooldown (downgrading further `concern`s to `aside`; `blocker` exempt), and coalesces terminal-boundary notes into at most one continuation `[read-in-code]`.
- **How notes enter the doer's context without breaking its cache**: The primary agent's system prompt *never mentions advisors*. Notes are formatted as `<advisory severity="..." guidance="weigh, don't blindly obey">` and **appended at the tail** of the primary's message list as `role: "developer"` custom messages (never mutating earlier messages). Furthermore, `wrapSteeringForModel` (`session/messages.ts`) wraps *every* steering message position-independently rather than only the trailing one so buried steers keep identical wire bytes on subsequent turns `[read-in-code]`.
- **Cost per turn**: Under default `reviewMode: "turn"` + `reviewInterval: 1`, every primary tool round triggers 1 advisor turn plus up to 2–3 advisor investigative tool calls (prompt-guided) on the stronger advisor model `[read-in-code]`. Even with cached advisor prefix, running a frontier advisor every turn on a cheap worker multiplies per-turn spend substantially; `reviewMode: "agent-end"` or `reviewInterval: 3..5` bounds it `[guess]`.

### Evidence
- `packages/coding-agent/src/advisor/runtime.ts`, `packages/coding-agent/src/advisor/advise-tool.ts`, `packages/coding-agent/src/advisor/delta-split.ts`, `packages/coding-agent/src/advisor/emission-guard.ts`, `packages/coding-agent/src/advisor/tool-result-eviction.ts`, `packages/coding-agent/src/advisor/settings.ts`
- `packages/coding-agent/src/session/session-advisors.ts`, `packages/coding-agent/src/session/yield-queue.ts`, `packages/coding-agent/src/session/messages.ts`
- `packages/coding-agent/src/prompts/advisor/system.md`

### README vs code
- README accurately describes the core mechanism (separate context/model, `nit`/`concern`/`blocker`, inline notes) `[read-in-code]`.
- Code reveals critical subtleties the README omits: `advisor.enabled` defaults to `false`; `advisor.syncBacklog` defaults to `"off"` (async best-effort, not lockstep blocking unless configured); heavy machinery was required to stop advisor noise/spurious post-completion wakeups (`AdvisorEmissionGuard`, `immuneTurns`, terminal-boundary batching, classifier-refusal quarantine); and multi-message delta splitting + margin-optimal tool eviction exist specifically to keep the *advisor's* cache warm `[read-in-code]`.

### Cost to build in Atlas
- **Medium** for a basic `agent-end` / periodic reviewer agent that appends tail `<advisory>` blocks; **Large** to reproduce omp's full async mid-turn interruption, backlog sync, cooldowns, and advisor-side cache eviction `[guess]`.

### Fit with Atlas constraints
- **Mixed / selective fit**: Running a strong advisor *every turn* on dozens of parallel cheap workers explodes frontier-model cost and saturates the provider pool `[guess]`.
- However, **`agent-end` review** (reviewing a worker's diff/hand-back once before acceptance) or **escalated-on-stuck** review (invoking an advisor only when a cheap worker hits retries/loop guards) plus omp's **tail-append `<advisory>` + position-independent steer framing** and **`f(i) = saved - rewrite` cache-aware eviction math** fit Atlas cleanly `[read-in-code]` `[guess]`.

---

## 5. Internal URL schemes on read/write/grep (and `conflict://`)

### How it works
- **The resolver seam**: A process-global `InternalUrlRouter` holds stateless `ProtocolHandler`s; per-session state enters via `ResolveContext` / `WriteContext`. Every handler declares a `SchemeSpec` specifying `backing` (`file | virtual | remote | device`), `selectors` (`lines | none | opaque`), `immutable`, `linkable`, and optional `write` policy (`via: "file" | "handler"`, `payload`, `scope`, `tier()`, `edits` mirror hooks for remote `edit`). `register()` enforces spec/hook consistency at startup so tools (`read`, `write`, `edit`, `grep`) query the router's spec instead of branching on scheme names, and the system prompt auto-documents active schemes via `promptDoc()` `[read-in-code]`.
- **Tool & shell unification**: `read` uses `router.target()`—file-backed schemes that `locate()` a local path flow through the normal filesystem reader (paging, images, SQLite, archives), while virtual/remote/device schemes call `handler.resolve()`. `grep` constructs an `InternalUrlFilesystem` and passes `urlFilesystem.shellFilesystem()` directly into the native Rust grep engine so ripgrep walks internal URLs natively (and materializes `https://` URLs to temp files) `[read-in-code]`. The embedded Rust shell also mounts `InternalUrlFilesystem` over N-API so bash redirections, globs, and coreutils read/write `scheme://` paths `[read-in-code]`.
- **`conflict://` implementation**: Reading a file (or `<path>:conflicts`) registers only *displayed* git conflict marker blocks into session-scoped `ConflictHistory` with stable numeric IDs (preventing models from blindly resolving unseen conflicts). `read conflict://<N>[/ours|theirs|base]` renders the block or one side with original 1-based file line numbers; `write conflict://<N>` expands `@ours`/`@theirs`/`@base`/`@both` (or literal text), splices the range after re-validating markers on disk, **deliberately bypasses LSP writethrough** (other conflict markers would produce noise/corruption), confirms disk bytes changed via read-back, and reconciles remaining conflict IDs `[read-in-code]`.
- **Bulk `conflict://*`**: Accepts either a uniform token or per-ID lines (`<id>: @side`), strictly rejecting mixed literal/token blocks before stripping hashline prefixes so malformed bulk writes cannot silently corrupt all conflicts `[read-in-code]`.
- **Router edge cases**: `InternalUrlRouter` normalizes single-slash aliases (`local:/x` → `local://x`), peels trailing read selectors (`:raw`, `:10-20`, `:-30`) only when `spec.selectors === "lines"`, refuses hosts overriding built-in schemes (`isBuiltin`), and validates `remote` edit-mirror invariants at registration time `[read-in-code]`.

### Evidence
- `packages/coding-agent/src/internal-urls/types.ts`, `packages/coding-agent/src/internal-urls/router.ts`, `packages/coding-agent/src/internal-urls/url-filesystem.ts`
- `packages/coding-agent/src/internal-urls/conflict-protocol.ts`, `packages/coding-agent/src/tools/conflict-uri.ts`, `packages/coding-agent/src/tools/conflict-detect.ts`
- `packages/coding-agent/src/tools/grep.ts`

### README vs code
- README says *"Sixteen internal schemes"*; `InternalUrlRouter`'s constructor actually registers **21 built-in schemes**: `skill`, `rule`, `memory`, `agent`, `history`, `session`, `local`, `proc`, `cfg`, `ssh`, `security`, `vault`, `issue`, `pr`, `mr`, `git`, `mcp`, `omp`, `help`, `attachment`, `conflict` `[read-in-code]`.
- README does not highlight that `InternalUrlFilesystem` also wires these schemes into the embedded Rust shell and native `grep`, nor `conflict://`'s unseen-block guard and LSP-bypass splice `[read-in-code]`.

### Cost to build in Atlas
- **Small** for a clean `SchemeSpec` + `ProtocolHandler` router across Atlas's `read`/`write`/`grep` covering 3–5 high-value schemes (`agent://`, `conflict://`, `skill://`, `pr://`/`git://`) `[guess]`.
- **Large** if exposing virtual schemes inside an embedded shell VFS `[guess]`.

### Fit with Atlas constraints
- **High fit**: Shrinks tool-catalog schema tokens (crucial for prompt-cache compactness and cheap-model tool selection) while keeping a single predictable `read`/`write`/`grep` mental model `[read-in-code]` `[guess]`.
- `conflict://<N>` + `conflict://*` with seen-only registration and disk read-back confirmation is a direct win for automated conflict resolution in Atlas's merge/land queue, and `linkable` metadata maps neatly to Atlas's clickable TUI `[read-in-code]` `[guess]`.

---

## 6. In-process tools and their shell engine (Rust & FFI seam)

### How it works
- **Rust workspace**: `Cargo.toml` compiles **13 first-party Rust crates** plus **7 vendored forks** (`grep-searcher` with streaming `search_push`, `jaq-*` with cancellation polling, `napi` fixing test-realm leaks, `tree-sitter-go`, `candle-metal-kernels`) into one platform-tagged N-API `cdylib` (`omp-natives`) `[read-in-code]`.
- **Embedded shell & builtins**: `omp-shell` implements a bash 5.3 + zsh-dialect parser, IR, and bytecode VM with persistent sessions, per-op safepoint cancellation, PTY, process-tree tracking, and an `rtk`-adapted output minimizer; `omp-builtins` ships **99** `util.*` Cargo features (coreutils, findutils, `rg`/`grep`, `fd`, `sed`, `awk`, `perl`, `jq`, `ast-grep`, `tar`, `rsync`, `diff`, `ps`/`top`/`pgrep`/`pkill`/`lsof`) running against an explicit `host::Host` trait rather than process-global stdio/cwd `[read-in-code]`.
- **Other native crates**: `omp-xfs` (parallel gitignore-aware walker, dir cache, glob, search), `omp-edit` (all 5 edit modes + snapshot store), `omp-ast` (tree-sitter 50+ grammars + ast-grep + summarizer), `omp-iso` (APFS `clonefile`, btrfs/zfs/reflink, overlayfs/fuse-overlayfs, ProjFS, git-worktree/`rcopy` isolation), `omp-vcs` (`gitoxide` + `jj-lib`), `omp-vfs`, `omp-diff`, `omp-web`, `omp-voice`, `omp-predict` (ngram/SmolLM2/Apple ghost-text), and `omp-natives` (desktop AX/screenshots, PDF, SIXEL, syntect, BPE tiktoken, snapcompact PNG rasterizer, advisory file locks, profiler) `[read-in-code]`.
- **FFI seam**: `packages/natives/native/index.js` loads the single `.node` addon with graceful `missingNativeExport` shims. CPU/blocking Rust work runs on libuv's thread pool via `napi::AsyncTask` wrapped in `task::blocking` (`crates/natives/src/task.rs`), which pairs a cooperative `CancelToken::heartbeat()` (wired to JS `AbortSignal` + pausable `Deadline`) with explicit `catch_unwind` (`panic = "unwind"`) so Rust panics become rejected JS Promises instead of aborting the process under RFC 2945 C-unwind rules `[read-in-code]`.
- **Reverse FFI (Rust → JS)**: `crates/natives/src/shell/vfs.rs` and `commands.rs` hold **weak** `ThreadsafeFunction` callbacks into JS—so idle shells never pin the event loop—for async `omp-vfs` URL-scheme I/O (positional handles, structured errno, native-path redirects) and JS-implemented session CLI commands `[read-in-code]`.

### Evidence
- `Cargo.toml`, `crates/natives/src/lib.rs`, `crates/natives/src/task.rs`, `crates/natives/src/shell.rs`, `crates/natives/src/shell/vfs.rs`, `crates/natives/src/shell/commands.rs`
- `crates/shell/Cargo.toml`, `crates/shell/src/lib.rs`, `crates/shell/src/minimizer.rs`, `crates/builtins/Cargo.toml`, `crates/builtins/src/lib.rs`
- `crates/iso/src/lib.rs`, `crates/vcs/src/lib.rs`, `crates/predict/src/lib.rs`, `packages/natives/native/index.js`

### README vs code
- README prose says *"Six crates"* and *"58 command-line utilities"*, while the README's own bottom table says 8 crates and *"67 in-process command-line utilities"*; actual `Cargo.toml` has **13 first-party crates** (adding `omp-diff`, `omp-predict`, `omp-vcs`, `omp-vfs`, `omp-web`) and **99** `util.*` feature flags (including full in-process `awk`, `perl`, `tar`, `rsync`, `ast-grep`) `[read-in-code]`.

### Cost to build in Atlas
- **Large** to build an embedded POSIX shell VM + 90+ builtins; **Small–Medium** to keep only the high-ROI native pieces in Ergo (walk/grep/glob, edit engine, CoW workspace isolation via OS syscalls, output minimizer) and shell out for real bash `[guess]`.

### Fit with Atlas constraints
- Because Atlas is already **native self-hosted Ergo**, it avoids omp's entire N-API boundary tax (`ThreadsafeFunction`, JS/Rust marshaling, vendored `napi`) `[read-in-code]` `[guess]`.
- Do **not** clone an embedded bash+perl+awk VM right now (enormous maintenance surface for marginal gain over OS processes on macOS/Linux); **do** take their **`omp-iso` CoW lane isolation** (`clonefile`/reflink/overlayfs falling back to git worktree) and **`minimizer.rs` command-output compression** (with spill URL to raw output) `[read-in-code]` `[guess]`.

---

## 7. Their kernel with tool call-back (vs Atlas's persistent TS kernel)

### How it works
- **Dual persistent kernels**: `eval` runs either a persistent Bun JS process (`eval/js/process-entry.ts` + `worker-core.ts`, spawned with `raiseOomScore` so OOM kills the cell rather than the host; Bun `Worker` thread is fallback) communicating via structured IPC (`WorkerInbound`/`WorkerOutbound`), or a plain Python subprocess (`eval/py/runner.py`, with IPython-like `%pip`/`!cmd` rewrites) calling back over a `127.0.0.1` HTTP loopback (`POST /v1/tool`) `[read-in-code]`.
- **Unified host tool bridge**: Both kernels forward into the exact same `callSessionTool` (`eval/js/tool-bridge.ts`), which validates arguments, attaches returned images directly to the cell result, runs TTSR `beforeBridgedToolCall`/`afterBridgedToolCall`, and blocks loop-coupled tools (`checkpoint`, `rewind`, `yield`) via `isEvalBridgeToolCallable` `[read-in-code]`.
- **Orchestration & prelude helpers**: Beyond `await tool.<name>(args)`, the kernel injects first-class async host bridges: `sh` (tagged-template shell-quoted execution in embedded bash), `read`/`write`/`output` (with `local://` root mapping), `agent()` (structured subagent handles), `workpool()` (persistent worker pools), `completion()` (raw LLM calls), `judgment()`/`judgmentBatch()`, `wait(handles)`/`status()`/`cancel()`, and `budget()` `[read-in-code]`.
- **Kernel-defined subagent tools**: Cell code can export JS/Python functions conforming to `{ name, description, parameters, fn }`; `task/eval-tools.ts` queries the running kernel (`op: "describe"`) and exposes those live in-memory closures as custom tools to spawned subagents `[read-in-code]`.
- **Timeout suspension & unhandled rejections**: `withBridgeTimeoutPause` (`eval/bridge-timeout.ts`) emits synthetic `timeout-pause`/`timeout-resume` events whenever cell code awaits a host bridge call (e.g., `agent()`, `wait()`, `tool.task`) so the cell's compute timeout never fires during delegated I/O and aborts don't tear down worktree setup mid-phase. `worker-core.ts` traps floating unhandled promise rejections and folds them into the cell result (or reports late ones on the next cell) `[read-in-code]`.

### Evidence
- `packages/coding-agent/src/tools/eval.ts`, `packages/coding-agent/src/prompts/tools/eval.md`
- `packages/coding-agent/src/eval/kernel-base.ts`, `packages/coding-agent/src/eval/bridge-timeout.ts`, `packages/coding-agent/src/eval/tool-bridge-policy.ts`, `packages/coding-agent/src/eval/agent-bridge.ts`, `packages/coding-agent/src/eval/workpool-bridge.ts`
- `packages/coding-agent/src/eval/js/context-manager.ts`, `packages/coding-agent/src/eval/js/worker-core.ts`, `packages/coding-agent/src/eval/js/worker-protocol.ts`, `packages/coding-agent/src/eval/js/tool-bridge.ts`
- `packages/coding-agent/src/eval/py/tool-bridge.ts`, `packages/coding-agent/src/task/eval-tools.ts`

### README vs code
- README sells the loopback Python + Bun kernel calling `tool.read` and charting; the code goes much further—`eval` is actually omp's **programmatic orchestrator runtime** (`agent()`, `workpool()`, `wait()`, `completion()`, `budget()`, kernel-defined tools handed to children, bridge-timeout pausing, OOM isolation, and bridged TTSR enforcement) `[read-in-code]`.

### Cost to build in Atlas
- **Small** for the delta over Atlas's existing persistent TS kernel: bridge-timeout pausing, explicit non-bridgeable tool allowlist/denylist, unhandled-rejection folding, and `raiseOomScore` subprocess isolation `[guess]`.
- **Medium** for exposing kernel-defined closures as temporary custom tools to spawned workers `[guess]`.

### Fit with Atlas constraints
- **Very high fit**: Atlas already shares the core paradigm (persistent TS kernel where every tool is a function). Adopting omp's **bridge-timeout pause/resume** prevents false cell timeouts whenever the root kernel awaits worker pools; **explicitly excluding loop-coupled tools** (like hand-back/yield) prevents state corruption; and **kernel-defined custom tools for subagents** is a uniquely powerful primitive for an orchestrator root generating task-specific validators or data-access helpers for cheap workers `[read-in-code]` `[guess]`.

---

## 8. High-value ideas in the source that the README does not sell

The README hides a large amount of production-hardened machinery directly relevant to running **many cheap-model workers** under strict **prompt-cache** and **provider-pool** constraints:

### How they work (grouped by mechanism)
1. **Prompt-cache fanout leader election** (`PromptCacheFanout`): When a root spawns N sibling workers sharing the same model, static system prompt, and tools, the first worker's request leads and writes the prompt-cache head; siblings wait until the leader emits its *first output token*, then fire and hit the warm cache instead of paying N parallel cache writes. If the leader fails before output, `leave()` promotes the next waiting sibling `[read-in-code]`.
2. **Per-LLM-call (not per-subagent) provider semaphore**: `wrapStreamFnWithProviderConcurrency` acquires the provider concurrency slot *only* around the HTTP stream call (releasing on `stream.result()`), never across a subagent's lifetime—eliminating spawn-tree deadlocks when worker depth exceeds `maxConcurrency` `[read-in-code]`.
3. **Retained warm `WorkPool` workers**: Instead of cold-starting a subagent per item, `WorkPool` keeps warm workers alive across batches with a fixed `WORK_POOL_YIELD_PARAMETERS` schema so each worker reuses its cached prefix across tasks `[read-in-code]`.
4. **Prompt-cache prefix invariants**: (a) `SentToolDefinitions` keeps withdrawn tools declared byte-identically in `inactiveTools` (and pre-declares standby tools on turn 1) so tool/mode toggles don't bust Anthropic's prefix cache; (b) `wrapSteeringForModel` wraps *every* steering message position-independently; (c) `context-notes.ts` injects session notebooks at their journal position instead of index 0; (d) `pruning.ts` bounds warm-cache pruning by the provider's `cacheLookbackPositions` (e.g., Anthropic's 20-block lookback) so pruning never pushes cache lookup out of reach; (e) `cache-warmer.ts` runs a ski-rental loop refreshing at 90% of cache TTL only while refresh cost stays below miss-rewrite or preemptive-compaction buyout `[read-in-code]`.
5. **Cheap-worker recovery guardrails**: (a) `inline-edit-recovery.ts` lifts stray edit blocks emitted in plain assistant text (on clean `stop` turns with no tool calls) into synthetic `edit` tool calls; (b) `edit/auto-repair.ts` detects edits that break a file that previously parsed cleanly, localizes the minimal culprit hunks (≤150 lines), asks the `smol` model to fix syntax, and rejects reverts (comment reports `smol` fixed 99% of recorded parse regressions with one feedback retry, rejecting ~12% raw reverts `[measured-by-them]`); (c) `task/repair-args.ts` safely unescapes uniformly double-encoded JSON strings via a strict `JSON.parse` round-trip; (d) `tool-call-loop-redirect.ts` detects repeated identical or unresolved tool calls and injects a structured redirect `[read-in-code]`.
6. **Tree-sitter read summarizing & complete-read superseding**: `read-summary.ts` folds large code files via tree-sitter (per-session LRU keyed by content hash) to save input tokens while keeping line numbers; `read-supersede.ts` marks complete non-truncated reads so compaction can drop earlier partial range reads of the same file `[read-in-code]`.
7. **Tool-schema compression via CLI mounting & per-model catalog taxonomy**: `tools/tool-commands.ts` mounts rarely-used tools as shell commands with schema-derived `--help` instead of shipping their JSON schemas on every request; `packages/catalog/src/compat/rules/` compiles 19 KDL model-class files (`anthropic.kdl`, `gemini.kdl`, `deepseek.kdl`, `qwen.kdl`, etc.) driving per-model quirks like `shouldInlineToolDescriptors` (inline tool docs into system prompt on Gemini), `model-compaction-threshold.ts`, and `edit-mode.ts` `[read-in-code]`.
8. **Auth pool affinity, pacing & fallback chains**: `packages/ai/src/auth/affinity.ts` persists 30-day session-to-credential sticky pins (inherited by child sessions unless the child already owns a pin—preserving per-account prompt caches); `retry-fallback-chains.ts` handles ephemeral model hops without clobbering the session's default model/thinking level on resume; `anthropic-slow-mode.ts` tracks per-account rate-limit headers across root/subagents/advisors `[read-in-code]`.
9. **Shell output minimizer & `snapcompact`**: `crates/shell/src/minimizer.rs` applies command-specific filters (e.g., `git`, `gradle`) and attaches the raw output for spilling to a URL; `packages/snapcompact` renders evicted history as provider-tuned monospace PNG frames for vision models instead of LLM summarization `[read-in-code]`.

### Evidence
- `packages/coding-agent/src/task/prompt-cache-fanout.ts`, `packages/coding-agent/src/task/provider-concurrency.ts`, `packages/coding-agent/src/task/workpool.ts`, `packages/coding-agent/src/task/repair-args.ts`
- `packages/agent/src/sent-tool-definitions.ts`, `packages/agent/src/compaction/pruning.ts`, `packages/agent/src/speculative-execution.ts`
- `packages/coding-agent/src/session/cache-warmer.ts`, `packages/coding-agent/src/session/context-notes.ts`, `packages/coding-agent/src/session/inline-edit-recovery.ts`, `packages/coding-agent/src/session/tool-call-loop-redirect.ts`, `packages/coding-agent/src/session/retry-fallback-chains.ts`, `packages/coding-agent/src/session/anthropic-slow-mode.ts`, `packages/coding-agent/src/session/model-compaction-threshold.ts`
- `packages/coding-agent/src/edit/auto-repair.ts`, `packages/coding-agent/src/tools/read-summary.ts`, `packages/coding-agent/src/tools/read-supersede.ts`, `packages/coding-agent/src/tools/tool-commands.ts`
- `packages/catalog/src/compat/rules/README.md`, `packages/catalog/src/compat/behavior.ts`, `packages/coding-agent/src/config/inline-tool-descriptors-mode.ts`
- `packages/ai/src/auth/affinity.ts`, `packages/snapcompact/src/snapcompact.ts`, `crates/shell/src/minimizer.rs`

### README vs code
- README barely mentions `read` summarizing and `tools.commands` in one-liners, calls out *"prompts: adjusted relentlessly for each model"*, and does **not** sell `PromptCacheFanout`, per-call provider semaphores, `WorkPool` retained workers, `SentToolDefinitions`, cache-lookback-aware pruning, ski-rental `cache-warmer`, `inline-edit-recovery`, `auto-repair`, `repair-args`, or `tool-call-loop-redirect`—yet these are arguably the highest-ROI parts of the entire repo for a multi-worker harness `[read-in-code]`.
- Conversely, *"prompts: adjusted relentlessly for each model"* is mostly **compat metadata and schema/tool routing** (`compat/rules/*.kdl`, `inline-tool-descriptors-mode.ts`, `edit-mode.ts`, `model-compaction-threshold.ts`) rather than bespoke per-model system prompts (there is one shared `system-prompt.md` plus 3 user-selectable personalities) `[read-in-code]`.

### Cost to build in Atlas
- **Small** each: `PromptCacheFanout`, per-call provider semaphore, `SentToolDefinitions` + position-independent message framing, `repair-args` + `tool-call-loop-redirect`, `read-supersede`, `WorkPool` stable yield schema, auth sticky-affinity `[guess]`.
- **Medium** each: ski-rental `cache-warmer`, `omp-iso` CoW lane isolation, shell output minimizer, tree-sitter `read-summary`, `auto-repair` parse-regression fixer `[guess]`.
- **Large** (skip unless proved): `snapcompact` bitmap-frame compaction (vision-model dependent, fragile on code indentation per their own comment `[read-in-code]`) `[guess]`.

### Fit with Atlas constraints
- **Direct Bullseye**: Every item in #1–#5 and #8 directly reinforces Atlas's core architecture (many cheap workers + provider pool + prompt-cache discipline) at small engineering cost `[read-in-code]` `[guess]`.

---

## Ranked Adoption Table for Atlas

| Rank | Idea | Fit for Atlas | Cost | Evidence path | Verify by (experiment on our worker models) |
|---:|---|---|---|---|---|
| 1 | **Prompt-cache fanout leader election** (1st sibling writes head, others wait for 1st output token) + **per-LLM-call semaphore** | **Critical** — cuts N-way cache-write bills across parallel worker fan-outs and prevents spawn-tree deadlocks `[read-in-code]` `[guess]` | Small | `packages/coding-agent/src/task/prompt-cache-fanout.ts`, `packages/coding-agent/src/task/provider-concurrency.ts` | Fan out 8 identical workers on each pool provider with/without leader gate; assert `cache_creation_tokens` drops ~8× with <1.5s p50 latency overhead, and test depth-4 spawn tree with `maxConcurrency=2` completes without deadlock. |
| 2 | **Prompt-cache prefix discipline kit**: `SentToolDefinitions` (`inactiveTools`), position-independent steer framing, cache-lookback-aware pruning, sticky credential affinity | **Critical** — protects prefix cache across tool toggles, steers, compactions, and multi-account pools `[read-in-code]` `[guess]` | Small | `packages/agent/src/sent-tool-definitions.ts`, `packages/coding-agent/src/session/messages.ts`, `packages/agent/src/compaction/pruning.ts`, `packages/ai/src/auth/affinity.ts` | Replay 10-turn worker transcripts that toggle tools, receive mid-run steers, and prune old reads; assert `cache_read_input_tokens` stays monotonic and zero unexpected prefix invalidations occur. |
| 3 | **Hardened typed hand-back (`yield`) + `agent://<id>/path`**: shared in-tool/finalizer validator, lossless JSON-string decode, 3-step forced-`toolChoice` reminder ladder, workpool fixed schema | **High** — directly upgrades Atlas's hand-back validator and cuts root context bloat `[read-in-code]` `[guess]` | Small | `packages/coding-agent/src/tools/yield.ts`, `packages/coding-agent/src/task/yield-driver.ts`, `packages/coding-agent/src/internal-urls/agent-protocol.ts` | Run 100 structured hand-back tasks per cheap worker model measuring first-pass valid rate, recovery rate under JSON-string decode + forced-`toolChoice` ladder, and root input tokens saved by field extraction. |
| 4 | **Cheap-worker recovery guardrails**: loop-call redirect, double-encoded JSON arg repair, stray inline-edit recovery, parse-regression auto-repair | **High** — cheap models waste most budget on mechanical loops and syntax/JSON slips `[read-in-code]` `[measured-by-them]` `[guess]` | Small (Medium w/ parse repair) | `packages/coding-agent/src/session/tool-call-loop-redirect.ts`, `packages/coding-agent/src/task/repair-args.ts`, `packages/coding-agent/src/session/inline-edit-recovery.ts`, `packages/coding-agent/src/edit/auto-repair.ts` | Replay recorded failed worker trajectories; measure % of stuck/syntax-broken runs salvaged and net token cost vs full-turn retry. |
| 5 | **Kernel bridge upgrades**: bridge-timeout pause/resume, non-bridgeable tool denylist, unhandled-rejection folding, OOM-scored subprocess isolation | **High** — hardens Atlas's existing persistent TS kernel during long worker awaits `[read-in-code]` `[guess]` | Small | `packages/coding-agent/src/eval/bridge-timeout.ts`, `packages/coding-agent/src/eval/tool-bridge-policy.ts`, `packages/coding-agent/src/eval/js/worker-core.ts` | Run a cell with a 10s compute timeout awaiting a 30s mocked subagent + floating rejected promise + OOM stress; verify no false timeout, rejection surfaces as cell error, host survives OOM. |
| 6 | **Stream rules (TTSR)** (regex mid-stream abort + discard-turn + tail-append `developer` reminder; fix compaction reset) | **High** — zero standing prompt tax for worker guardrails while keeping prefix cache intact `[read-in-code]` `[guess]` | Small | `packages/coding-agent/src/export/ttsr.ts`, `packages/coding-agent/src/session/ttsr-coordinator.ts` | A/B standing system-prompt prohibitions vs dormant stream rules on 50 worker tasks with known bad habits (e.g. `sleep` polling); measure baseline token savings, compliance after 1 interrupt, and prefix cache-hit rate on retry. |
| 7 | **File-tag hashline + `seen_lines` guard** (per-model selectable alongside `replace`/`sloppy`, *not* global default) | **High (model-dependent)** — omp itself reverted several cheap models to `replace`/`sloppy`, so must be benchmarked per model `[read-in-code]` `[measured-by-them]` `[guess]` | Small (Medium w/ AST recovery) | `crates/edit/src/store.rs`, `crates/edit/src/modes/hashline/`, `packages/coding-agent/src/utils/edit-mode.ts` | Run 100 real repo edit mutations across our exact worker models comparing `str_replace`, `sloppy`, and file-tag `[path#XXXX]` hashline on pass@1, output tokens, and stale-edit catch rate. |
| 8 | **Internal URL router (`SchemeSpec`) + `conflict://<N>` / `conflict://*`** | **High** — keeps tool catalog small, unifies `agent://`/`conflict://`/`skill://`, clean merge-queue resolution `[read-in-code]` `[guess]` | Small | `packages/coding-agent/src/internal-urls/router.ts`, `packages/coding-agent/src/internal-urls/conflict-protocol.ts`, `packages/coding-agent/src/tools/conflict-uri.ts` | Benchmark 30 real merge conflicts on cheap workers using raw `edit` vs `conflict://<N>` + `conflict://*`; compare resolution accuracy, turns, and leftover-marker rate. |
| 9 | **CoW lane isolation (`omp-iso` pattern)** + **retained warm `WorkPool` workers** | **High** — near-instant lane cloning (APFS `clonefile` / reflink / overlayfs) and warm-cache worker reuse `[read-in-code]` `[guess]` | Medium | `crates/iso/src/lib.rs`, `packages/coding-agent/src/task/workpool.ts` | Time 16-way parallel lane setup + diff extraction vs `git worktree`, and measure total tokens on 20 homogeneous items with fresh workers vs a 4-worker warm pool. |
| 10 | **Command-output minimizer (with spill URL) + read-summary / read-supersede** | **Medium–High** — shrinks noisy test/git/large-file outputs in worker context `[read-in-code]` `[guess]` | Medium | `crates/shell/src/minimizer.rs`, `packages/coding-agent/src/tools/read-summary.ts`, `packages/coding-agent/src/tools/read-supersede.ts` | Replay 50 worker runs with/without output filtering and file summaries; measure total input tokens and verify no drop in debugging accuracy (workers follow spill/range links when needed). |
| 11 | **Per-model compat table + CLI-mounted discoverable tools** | **Medium** — prevents schema bloat and captures model quirks (e.g., Gemini inline tool docs, per-model compaction thresholds) `[read-in-code]` `[guess]` | Small | `packages/catalog/src/compat/rules/`, `packages/coding-agent/src/tools/tool-commands.ts`, `packages/coding-agent/src/config/inline-tool-descriptors-mode.ts` | Measure tool-call accuracy and prompt tokens on Gemini/cheap workers with inline vs schema descriptors and with rare tools mounted behind CLI `--help`. |
| 12 | **Advisor role (`agent-end` or on-stuck escalation only)** + **margin-optimal eviction** | **Medium** — per-turn frontier advisor is too expensive for wide cheap-worker pools, but final-yield/stuck review + `f(i)=saved-rewrite` eviction are high-signal `[read-in-code]` `[guess]` | Medium | `packages/coding-agent/src/advisor/runtime.ts`, `packages/coding-agent/src/advisor/tool-result-eviction.ts`, `packages/coding-agent/src/session/session-advisors.ts` | Compare strong worker alone vs cheap worker + `agent-end` strong advisor vs cheap worker + every-3rd-turn advisor on 50 multi-step tasks; measure pass rate per dollar. |
| 13 | **Kernel-defined closures as subagent tools** | **Medium** — lets root kernel synthesize task-specific tools/validators in memory for workers `[read-in-code]` `[guess]` | Medium | `packages/coding-agent/src/task/eval-tools.ts`, `packages/coding-agent/src/eval/js/worker-core.ts` | Prototype 5 orchestration tasks where the root defines a custom query/check function and hands it to 4 cheap workers; measure rounds saved vs shelling out or passing files. |
| 14 | **Ski-rental prompt-cache warmer** | **Low–Medium** — useful mainly for long-lived root sessions idling near 5m TTL, less so for short-lived workers `[read-in-code]` `[guess]` | Medium | `packages/coding-agent/src/session/cache-warmer.ts` | Simulate real root-session inter-turn gap distributions against provider cache-write vs refresh pricing to verify positive net savings before implementing. |
| 15 | **Do not adopt now**: embedded bash VM + 99 builtins, `snapcompact` PNG-frame compaction, LSP/DAP/desktop/collab | **Low / Negative** — huge maintenance surface; Atlas is already native Ergo, and `snapcompact` requires vision models and struggles with code indentation per upstream comments `[read-in-code]` `[guess]` | Large | `crates/shell/`, `crates/builtins/`, `packages/snapcompact/src/snapcompact.ts` | Only revisit embedded builtins if fork/exec latency shows up >5% of wall time in Atlas worker profiles. |