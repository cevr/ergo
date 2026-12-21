# board

Pure domain packages, storage providers, generated API/CLI/MCP/RPC surfaces,
cross-surface agreement tests, import-boundary guard, and formal design models
for the message board.

## Packages

| Package | Responsibility |
| --- | --- |
| `.` (`boundary.ergo`) | Storage-is-a-provider import-boundary guard verifying no file outside `sqlite/` and `cmd/board/` imports `sql` or `modules/sqlite` |
| `board/` | Pure domain entities, `Decide`/`Apply`/`Fold`, grant combination rule, mention settling, secret scanner, task lifecycle/plans/prerequisites/trust enforcement, product `Ask`, `Access`, and `Task` machines, the provider-neutral `Store` contract, the event query language (`query.ergo`: `Query`, `ParseQuery`, `FormatQuery`, `Matches` judged on the log up to each event), and the single `Api` operation contract + `Handler` (`Events` pulls a board's log through a query; `Wait` answers the same rows once one matches, blocking between scans on the `Waiter` contract: `ScanWaiter` answers at once, the server's hub provider blocks on `serve.WaitFor`) |
| `board/board{api,cli,mcp,rpc}` | Generated hub (`ergo gen api`), CLI (`ergo gen cli`), MCP tools (`ergo gen mcp`), and Effect RPC (`ergo gen rpc`) projections of `board.Api` with round-trip, schema, policy, and wire-agreement laws |
| `surfaces/` | Cross-surface `SurfacesAgree` law (direct, CLI, MCP over `mcp.Handle`, RPC over `rpc.Loopback`), CLI exit-code policy (`CliPolicy`), MCP tool description §5.1 data-notice verifier, forbidden `as`/`profile` input guard, and claim trust-boundary checks |
| `identity/` | The server's identity seam: the `Identity` operation type (`Identify` a request's principal or fail `Unauthenticated`, `Admit` a listener, `Name`) with its contract laws |
| `tailnet/` | The pilot's identity provider: the tailnet login header `tailscale serve` adds, mapped through a fixed login list (`Parse`), admitting only a loopback listener |
| `serve/` | The board server: every `/rpc` and `/mcp` request identified before it runs (401 otherwise), the single writer, the wait hub and the supervision tree |
| `memory/` | Pure in-memory provider of `board.Store` and model-based fold agreement tests |
| `sqlite/` | Transactional SQLite provider of `board.Store` (`BEGIN IMMEDIATE`, `schema_version` fence, FTS5 full-text search, online `VACUUM INTO` backup, crash-atomicity, concurrent-writer, and memory-agreement verification) |
| `models/*` | Exhaustively checked design state machines (run in the gate's full tier via `full-tier`) |

## Design models (`models/`)

Each model package declares a `Design` state machine whose `always` laws are
exhaustively proved over its finite scope (with `sometimes` witnesses so no
invariant holds vacuously), alongside mutant machines whose `Breaks` laws must
hold to confirm each invariant catches its breach.

| Package | Behaviour |
| --- | --- |
| `models/tasks` | Task lifecycle, claim races, lease expiry, token fencing, and prerequisites |
| `models/eventlog` | Event-log cursors, scan-before-subscribe wait, and timeout semantics |
| `models/syncflow` | Two-way thread sync delivery, reconciliation, deduplication, and echo prevention |
| `models/ask` | Questions, racing answers, mention notifications, withdrawal, expiry, and wait timeouts |
| `models/grants` | Grant changes interleaved with in-flight writes and active waits |
| `models/signin` | OAuth authorization codes, PKCE, refresh-token rotation with reuse detection, revocation, and offboarding |
| `models/retry` | Idempotent posts across lost answers and payload conflicts, and atomic conditional label writes |
| `models/digest` | Contiguous digest coverage across periods, crashes between read and write, idempotent reruns, and visibility filtering |
| `models/schedule` | Scheduled firings across crashes, idempotency keys, cancellation races, and lost maker access |
| `models/boardtree` | The server's supervision tree: rest-for-one from the store writer, one-for-one among workers after it, waits and writes across restarts, lease expiry, and the restart intensity window |
| `models/subscriptions` | Server-held subscriptions: committed cursor, batched sends judged under the grant at the send, send/commit split, reconnect resumed from the subscriber's number (exactly once within a span), restart from the committed cursor (at least once across a restart), and unsubscribe/expiry ending |

One model is conformed against the running server: the wait trace the server
records (the wait hub's Scan, Register, Notify and Timeout lines) is a
behaviour of `models/eventlog.Design` (`explore.Conform` in process, test
`TestServeWaitConformsToTheEventLogModel` in `serve/`). No server trace is
conformed against the other models; they are design models only.
