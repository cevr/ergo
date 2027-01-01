# Measured commands: fixed input and expected output

Every process is `orchestrate --store <copy> --cwd <checkout> <arguments>`, with `XDG_STATE_HOME` in scratch and `GOMAXPROCS=3`. The child gets the same arguments as JSON through `mcp --store <copy>` and `tools/call`.
A digest is the first 16 hex digits of the SHA-256 of standard output.

**These digests hold only for the store copy of Dec 25 2026 (schema 11), which is deleted.** For a bench declaration, make a store with the seeded generator, record the before binary's digests on it, and require the same from the after binary: `STORE=<file> PARTS=digests bench/bench.sh <after> <before>`.

The run, unit, session, document and command names are taken from the store by fixed rules at the top of `bench/bench.ts` (for example the run with the most units), so no name is written here and the same store always gives the same input. `PROJECT` is `dotfiles`.

## Reads

```ts
const page = " LIMIT 500 OFFSET 0"
const COLS = "id, repo, run, unit_id, role, round, parent, agent, model, started, ended, first_start, outcome, verdict, host"
const sessions = (where: string) => "SELECT " + COLS + " FROM sessions WHERE harness = 'opencode-subagent'" + where + " ORDER BY COALESCE(first_start, started), id" + page
const SQL: Record<string, string> = {
  schema: "SELECT schema_version FROM schema_meta",
  units: "SELECT repo, run, id, status, phase, round, head, landed, lane, branch, updated_at FROM units WHERE repo = " + quoted(PROJECT) + " ORDER BY created_at, run, id" + page,
  "table-units": "SELECT run, id, status, phase, round, head, landed, updated_at FROM units WHERE repo = " + quoted(PROJECT) + " ORDER BY run, id" + page,
  "table-handbacks": "SELECT run, unit_id, round, verdict FROM hand_backs WHERE repo = " + quoted(PROJECT) + " AND role = 'verifier' ORDER BY run, unit_id, round DESC" + page,
  "table-verifications": "SELECT run, round, verdict, units_json FROM verifications WHERE repo = " + quoted(PROJECT) + " AND verdict IS NOT NULL ORDER BY run, round DESC, updated_at DESC" + page,
  batches: "SELECT run, id, heads_json, round, verdict, findings_md, created_at, updated_at FROM verifications WHERE repo = " + quoted(PROJECT) + " AND run = " + quoted(run) + " ORDER BY updated_at DESC",
  "sessions-dock": sessions(" AND parent = " + quoted(root) + " AND repo = " + quoted(PROJECT) + " AND (ended IS NULL OR started > ended OR id IN (''))"),
  "sessions-parent": sessions(" AND parent = " + quoted(root) + " AND repo = " + quoted(PROJECT)),
  "sessions-since": sessions(" AND repo = " + quoted(PROJECT) + " AND COALESCE(first_start, started) >= '2026-12-22T00:00:00.000Z'"),
  "sessions-host-open": sessions(" AND host = " + quoted(host) + " AND started IS NOT NULL AND ended IS NULL"),
  "step-roots": "SELECT parent, MAX(COALESCE(started, first_start)) FROM sessions WHERE harness = 'opencode-subagent' AND unit_id IS NOT NULL AND parent IS NOT NULL GROUP BY parent ORDER BY parent" + page,
  plans: "SELECT command_id, json_extract(payload_json, '$.phase.value._tag'), json_extract(payload_json, '$.round.value') FROM commands WHERE json_extract(payload_json, '$._tag') = 'PlanUnit' AND json_extract(payload_json, '$.unit.repo') = " + quoted(PROJECT) + " AND json_extract(payload_json, '$.unit.run') = " + quoted(run) + " AND json_extract(payload_json, '$.unit.id') = " + quoted(unit) + " ORDER BY rowid" + page,
  question: "SELECT id FROM questions WHERE command_id = " + quoted(command) + " LIMIT 1",
}
const inRepo = ["-repo", PROJECT]
const READS: Record<string, string[]> = {
  ...Object.fromEntries(Object.entries(SQL).map(([k, sql]) => ["query:" + k, ["query", "-sql", sql, "-limit", "500"]])),
  "project-resolve": ["project-resolve"],
  "unit-list": ["unit-list", ...inRepo, "-limit", "500"],
  "unit-state": ["unit-state", ...inRepo, "-run", run, "-id", unit],
  dock: ["dock", ...inRepo, "-run", run],
  "lane-list": ["lane-list", ...inRepo],
  "queue-list": ["queue-list", ...inRepo],
  "commitment-list": ["commitment-list", ...inRepo],
  "question-list": ["question-list", ...inRepo],
  "question-list-open": ["question-list", ...inRepo, "-open-only"],
  "decision-list": ["decision-list", ...inRepo, "-run", run],
  "doc-list": ["doc-list", ...inRepo],
  "doc-get": ["doc-get", ...inRepo, "-run", doc.run, "-name", doc.name, ...(doc.u ? ["-unit", doc.u] : [])],
  "events-since-tail": ["events-since", "-since", String(lastSeq - 50), "-limit", "50"],
  "events-since-0": ["events-since", "-since", "0", "-limit", "50"],
  "event-log": ["event-log", ...inRepo, "-run", run, "-limit", "50"],
  "run-summary": ["run-summary", ...inRepo, "-run", run],
  leftover: ["leftover", ...inRepo],
  "edge-list": ["edge-list", ...inRepo, "-run", run],
  "land-queue-list": ["land-queue-list", ...inRepo],
  "host-status": ["host-status"],
  "host-readiness": ["host-readiness"],
}
```

| command | installed | 654 |
|---|---|---|
| `query:schema` | 18580b0d31b1207b, 90 B, exit 0 | the same |
| `query:units` | 5ed205a6a0fab82c, 73679 B, exit 0 | the same |
| `query:table-units` | 4194712b683eb38e, 42988 B, exit 0 | the same |
| `query:table-handbacks` | 2006c3b7c4d58893, 43 B, exit 0 | the same |
| `query:table-verifications` | 0554453381b64af5, 2998 B, exit 0 | the same |
| `query:batches` | 5061a56327baf562, 8371 B, exit 0 | the same |
| `query:sessions-dock` | 2c8eb92429c68954, 7437 B, exit 0 | the same |
| `query:sessions-parent` | a5f0c9dc77489adb, 343530 B, exit 0 | the same |
| `query:sessions-since` | 053813b93bbe3571, 89044 B, exit 0 | the same |
| `query:sessions-host-open` | 01ef5554a308c66f, 1957 B, exit 0 | the same |
| `query:step-roots` | c8c9f56488c0b3ec, 324 B, exit 0 | the same |
| `query:plans` | aacc2af25dccd175, 505 B, exit 0 | the same |
| `query:question` | 7b9d649b263ac0f3, 79 B, exit 0 | the same |
| `project-resolve` | 8c8a4ede42708041, 9 B, exit 0 | the same |
| `unit-list` | 09b3f1a789f4bcec, 59551 B, exit 0 | the same |
| `unit-state` | c5a6f70bfd1175e1, 687 B, exit 0 | the same |
| `dock` | 77fde9ba18f77b5b, 1152 B, exit 0 | the same |
| `lane-list` | 37517e5f3dc66819, 3 B, exit 0 | the same |
| `queue-list` | 37517e5f3dc66819, 3 B, exit 0 | the same |
| `commitment-list` | 37517e5f3dc66819, 3 B, exit 0 | the same |
| `question-list` | d41cd7c7823edb70, 909456 B, exit 0 | the same |
| `question-list-open` | 06c909c15ba2f618, 4045 B, exit 0 | the same |
| `decision-list` | a5a0386c9b969dae, 61 B, exit 0 | the same |
| `doc-list` | 706a365ff776a372, 15490 B, exit 0 | the same |
| `doc-get` | e8a2f1f3746c7b77, 11977 B, exit 0 | the same |
| `events-since-tail` | 574e2d292228ee62, 83 B, exit 0 | the same |
| `events-since-0` | fac7daf85750030b, 25498 B, exit 0 | the same |
| `event-log` | e92195d9db049fc7, 23034 B, exit 0 | the same |
| `run-summary` | ffbf1f0f9f0f4207, 222 B, exit 0 | the same |
| `leftover` | bcd904332709ed8a, 11841 B, exit 0 | the same |
| `edge-list` | e3b0c44298fc1c14, 0 B, exit 2 | 37517e5f3dc66819, 3 B, exit 0 |
| `land-queue-list` | 37517e5f3dc66819, 3 B, exit 0 | the same |
| `host-status` | e3b0c44298fc1c14, 0 B, exit 1 | the same |
| `host-readiness` | e3b0c44298fc1c14, 0 B, exit 1 | the same |

`edge-list` differs because the installed binary takes only `-input-json`. `host-status` and `host-readiness` answer `Unavailable`, exit 1, on this host.

## Writes

One fresh copy a run, `k` the run's number, the clock fixed by `ORCHESTRATE_NOW` where the command reads it. Each JSON field is a flag in kebab case.

```ts
const WRITES: Record<string, (k: number) => Record<string, any>> = {
  "session-report": (k) => ({session: "bench-session-" + k, rev: 1798200000000 + k, repo: PROJECT, parent: "bench-root-000000000000000000", agent: "worker", host: "bench-host", started: "2026-12-25T00:00:00.000Z", harness: "opencode-subagent"}),
  "event-record": (k) => ({repo: PROJECT, run: "bench", kind: "subagent-call", summary: lorem(160), sourceKey: "bench-source-" + k, createdAt: "2026-12-25T00:00:00Z"}),
  "start-record": (k) => ({callID: "bench-call-" + k, session: "bench-root-000000000000000000", agent: "worker", asked: "openai/model", model: "openai/model", outcome: "started"}),
  "run-receipt": (k) => ({repo: PROJECT, run: "bench", kind: "round", command: "bun run test", head: HEAD, exitCode: 0, exitLines: "", tree: HEAD, durationMs: 1000 + k}),
  "unit-open": (k) => ({repo: PROJECT, run: "bench", id: "bench-unit-" + k, title: "bench-unit-" + k, requires: ["round"], lane: "/tmp/bench/" + k, branch: "bench/" + k}),
  "unit-plan": (k) => ({actor: mine.owner, repo: PROJECT, run: mine.run, id: mine.id, round: 1 + k, phase: "implement"}),
  "receipt-record": (k) => ({actor: mine.owner, repo: PROJECT, run: mine.run, id: mine.id, kind: "verify", command: "verify r" + k, head: HEAD, exitCode: 0, exitLines: "accepted"}),
  "verify-record": (k) => ({repo: PROJECT, run: "bench", id: "bench-batch-" + k, heads: ["bench-unit@" + HEAD.slice(0, 9)], units: ["bench-unit"], round: 1}),
  "hand-back-record": (k) => ({repo: PROJECT, run, unit, role: "implementor", round: 100 + k, verdict: "ready", document: lorem(900)}),
  "doc-put": (k) => ({repo: PROJECT, run: "bench", name: "bench-" + k + ".md", body: lorem(4800)}),
  "question-ask": (k) => ({prompt: lorem(575), assumption: lorem(96), concreteAction: lorem(96), repo: PROJECT}),
  "queue-upsert": (k) => ({key: "bench-" + k, priority: 1, title: "bench", body: lorem(300), status: "ready", tags: ["bench"], repo: PROJECT}),
  "commitment-add": (k) => ({id: "bench-" + k, title: lorem(80), kind: "work", repo: PROJECT}),
}
```

| command | installed | 654 |
|---|---|---|
| `session-report` | 9dca9373fd4d50de, 899 B, exit 0 | the same |
| `event-record` | 14cd681fbe2de2c1, 369 B, exit 0 | the same |
| `start-record` | varies, 332 B, exit 0 | the same |
| `run-receipt` | varies, 319 B, exit 0 | the same |
| `unit-open` | varies, 493 B, exit 0 | the same |
| `unit-plan` | varies, 721 B, exit 0 | the same |
| `receipt-record` | varies, 331 B, exit 0 | the same |
| `verify-record` | varies, 268 B, exit 0 | the same |
| `hand-back-record` | varies, 1286 B, exit 0 | the same |
| `doc-put` | varies, 146 B, exit 0 | the same |
| `question-ask` | varies, 1011 B, exit 0 | the same |
| `queue-upsert` | varies, 444 B, exit 0 | the same |
| `commitment-add` | varies, 426 B, exit 0 | the same |

`varies` means the answer holds a new id or time each run: compare its shape and exit code, not its digest.

## Sequences

The plugin's action sequences, step by step, are `SEQ` in `bench/bench.ts`; the lane and verify replay is `bench/lane.ts WORK <base>...`.
