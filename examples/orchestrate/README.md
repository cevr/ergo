# orchestrate

The ledger of an orchestration run as one binary, used by OpenCode over
MCP stdio and by hand on the command line. Its surfaces are generated from
the operation type `orchestrate.Api` in `modules/orchestrate/orchestrate`
(`ergo gen api|rpc|cli|mcp`), so the tools, the commands and the domain cannot
drift apart.

A unit is keyed by `repo`, `run` and `id`. It opens with the receipt kinds
its verdict requires. A receipt is one run of a check: the command, the
head it ran at, its exit code and its exit lines. The verdicts are a
machine: open, accepted at a head, landed at the accepted head. Accept and
land hold only when the latest receipt of every required kind at the head
exited 0; otherwise they fail with a typed refusal, `Unverified` (the kinds
missing or red at the head) or `NotAcceptedHead`.

    orchestrate mcp [--store PATH]          MCP tools and subscribable resources on stdin/stdout
    orchestrate serve --http ADDR [--store PATH]  Streamable HTTP MCP (/mcp SSE) + /readiness + /events
    orchestrate wait [THRESHOLD FLAGS] [--json]   Edge-triggered readiness wait with hysteresis
    orchestrate events [--repo R --run N] [--since CURSOR] [--follow] [--json]
    orchestrate surface                     The compatibility surface, one line per flag, MCP property and --json field
    orchestrate [--store PATH] [--json] COMMAND ...
    orchestrate-server --store PATH [--addr ADDR]  The Api over HTTP: Effect RPC at /rpc, a health answer at /health

`cmd/orchestrate-server/main.ergo` hosts the generated Effect RPC server (`orchestraterpc`), with the law `RouteServesTheProject`. It prints `listening ADDR` first (default `127.0.0.1:0`), has no authentication, and knows no caller's directory, so a call that needs a project names its `repo`.

Commands cover units (`unit-open`, `receipt-record`, `unit-state`, `unit-list`, `unit-accept`, `unit-land`, `unit-close`, `unit-transfer`), the dock (`dock`: one row per session, jobs and shells alike, in fixed columns name, phase, agent, model, status and first start, ordered by first start), planning units (`planning-open`, `unit-result`: a unit outside implement -> verify -> land that carries edges and a result document and closes; receipts, accept and land refuse it), run summaries (`run-summary`), landing leases (`landing-begin`, `landing-end`: the only way a run head moves), structured decisions (`decision-record`, `decision-list`), integration landings (`landing-record`, which numbers a landing one past the run's highest when `--landing-number` is left out, and `landing-list`), operational events and incremental streams (`event-record`, `event-log`, `events-since`), log import (`import-plan`), commitments (`commitment-add`, `commitment-assign`, `commitment-land`, `commitment-decide`, `commitment-set`, `commitment-release`, `commitment-reopen`, `commitment-list`), queue items (`queue-upsert`, `queue-remove`, `queue-list`, and `queue-replace`/`queue-get`: a session's whole queue at a revision), async questions (`question-ask`, `question-answer`, `question-list`), host telemetry & readiness (`host-status`, `host-processes`, `host-readiness`), agent sessions (`session-report`, into the `sessions` table), records (`verify-record`, `hand-back-record`, `hand-back-route`, `start-record`, `run-receipt`), the work graph (`edge-add`, `edge-meet`, `edge-list`: what each unit or item waits on, met by its target and never reopened; `unit-plan`, `run-set`, `run-plan`: a unit's Done law, round and phase, and the run's goal and plan), lands made outside the ledger (`unit-landed-observed`, and `reconcile`, which asks git in the checkout whether `main` holds each open unit's head, by ancestry or by patch) and read-only SQL over the ledger's tables (`query --sql`: one `SELECT`, `WITH` or `VALUES` statement on a connection opened read-only; every write is refused), and rows a newer binary wrote (`unknown-rows`: the stored commands and events whose tag this binary does not know, which every other read skips instead of failing). The MCP `query` tool's description carries the `CREATE TABLE` text of every table, read from the store it serves.

The surface hooks and scripts depend on is pinned in `surface/surface.pin`, one line per CLI flag (`cli`), MCP input property (`mcp`) and `--json` output field of a scenario of the pinned operations (`out`); `orchestrate surface` prints the current one. The law `Surface.KeepsEveryPinnedLine` fails when a pinned line is gone (a command, flag, tool, property or field removed, or its type changed) and passes on an addition; after an addition, regenerate the pin with `orchestrate surface > surface/surface.pin`.
MCP resources (`resources/list`, `resources/read`, `resources/subscribe`, `resources/unsubscribe`) expose `orchestrate://run/<repo>/<run>/summary`, `orchestrate://run/<repo>/<run>/events`, `orchestrate://host/readiness`, and `orchestrate://host/status`, pushing `notifications/resources/updated` and `notifications/message` on ledger state changes and readiness edges.

The store is one SQLite file per host, written only by these two binaries:
`--store PATH`, else `$XDG_STATE_HOME/orchestrate/ledger.db` (by default
`~/.local/state/orchestrate/ledger.db`). Opening a v1 to v7 database migrates
non-destructively to schema v9 (each unit gets the actor of its opening command as owner, else `unknown`; the landing lease moves into `run_meta`, keeping a lease held in the old `landing_leases` table; v6 adds the empty `sessions` table; v7 the work graph; v8 a session's `harness` and `first_start`, the order a dock lists sessions in, and a unit's `kind`; v9 batch verifications, hand-backs, start routing facts, run receipts with no unit, a unit's spec, a decision's owner and review time, pinned notes (`decision-record --category note`, scope host or project, body at most 400 characters), and session references (`--refs-json`, each `<host>:ses_<id>/msg_<id>`) on queue entries, questions, commitments, decisions and hand-backs); a binary of an older schema refuses a newer store, so replace the binary before the MCP servers restart; future schema versions are refused. A run with no head yet takes its first lease with `landing-begin --expected-head` set to the current main SHA, which becomes the run head. `:memory:` keeps a private store
for the life of the process. `ORCHESTRATE_NOW` (a Unix second) fixes the
clock and `ORCHESTRATE_HOST_STATIC` (a JSON host snapshot) fixes `os/host.Static`
for deterministic case runs; by default `os/host.NewHost()` reads live host telemetry.

The case `mcp-verdict` drives a whole MCP session: it opens a unit, records
a red receipt and is refused the verdict as `Unverified`, then records a
green one at the same head and is accepted. The case `mcp-ledger` exercises
`unit-close`, commitments, queue items, and async questions over MCP stdio.
The case `mcp-progressive` exercises progressive-disclosure queries (`import-plan`,
`run-summary`, filtered/paginated `unit-list`, `decision-list`, `landing-list`,
`event-log`, and `unit-state` drill-down). The cases `host-status`, `host-processes`,
and `mcp-host` exercise `host-status` and `host-processes` over CLI and MCP stdio
against a deterministic `os/host.Static` snapshot. The cases `wait-ready`, `wait-timeout`,
`events-since`, and `mcp-subscribe` exercise edge-triggered readiness waits, cursor event
queries, and live MCP resource subscriptions/notifications. The case `mcp-tandem` drives two
orchestrators over one ledger: B is refused `LaneHeld` on A's lane, `NotOwner` on A's unit and
`LandingBusy` during A's lease; A's `landing-end` moves the head, and B's `landing-begin` from
the old head is refused `StaleHead`. The case `query-select` lists the tables through `query`,
`query-write-refused` is a `DELETE` refused as `InvalidInput`, and `session-report` reports an ended session. The case `mcp-graph` adds a unit edge and a wake edge, meets the wake by a signal and the unit edge by an observed land (twice: the second is a no-op), sets and reads back the run plan, and reconciles twice to the same report. The case `mcp-waits` answers "what is not finished and what does each wait on" in one `SELECT` (units not landed or closed, left-joined to their open edges); its unit `A` handed back ready and sits in phase `verify`, awaiting a verdict.
