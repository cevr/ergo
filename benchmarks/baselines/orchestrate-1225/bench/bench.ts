// bench.ts: the orchestrate climb's harness (bun). Run it through bench.sh, which clones the store and removes it after.
//   bun bench.ts <work dir> <part>...   parts: digests cli writes floor start idle calls sequences held explain
// Binaries: <work>/bin/<name>, named in ORCH_BINS (comma list, first is the "before"). Store: <work>/golden/ledger.db.
// Each part appends its rows to <work>/results/<part>.jsonl and prints one line per row. Names in a row are command names,
// never a cell of the store.
import {Database} from "bun:sqlite"
import {dlopen, ptr} from "bun:ffi"
import {appendFileSync, cpSync, existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync} from "node:fs"
import {createHash} from "node:crypto"

const [work = "", ...parts] = process.argv.slice(2)
const N = Number(process.env.ORCH_N ?? 20)
const BINS = (process.env.ORCH_BINS ?? "installed,orch-go").split(",")
const STORE = process.env.ORCH_STORE ?? work + "/golden/ledger.db"
const LABEL = process.env.ORCH_LABEL ?? "1x"
// Nothing here may reach the host's store: the default store of every child is under the work dir, and each child names one.
const env = {...process.env, XDG_STATE_HOME: work + "/xdg", GOMAXPROCS: "3"}
const NOW = "1798200000"
mkdirSync(work + "/results", {recursive: true}); mkdirSync(work + "/tmp", {recursive: true})
const bin = (name: string) => work + "/bin/" + name
const median = (xs: number[]) => { const s = [...xs].sort((a, b) => a - b); return s.length === 0 ? 0 : s.length % 2 ? s[(s.length - 1) / 2]! : (s[s.length / 2 - 1]! + s[s.length / 2]!) / 2 }
const at = (xs: number[], p: number) => [...xs].sort((a, b) => a - b)[Math.min(xs.length - 1, Math.floor(xs.length * p))]!
const round = (x: number) => Math.round(x * 1000) / 1000
const put = (part: string, row: Record<string, unknown>) => { appendFileSync(work + "/results/" + part + ".jsonl", JSON.stringify({store: LABEL, ...row}) + "\n"); console.log(part, JSON.stringify(row)) }

const lib = dlopen("libSystem.B.dylib", {proc_pid_rusage: {args: ["i32", "i32", "ptr"], returns: "i32"}, mach_timebase_info: {args: ["ptr"], returns: "i32"}})
const tb = new Uint32Array(2); lib.symbols.mach_timebase_info(ptr(tb)); const tick = tb[0]! / tb[1]! / 1e6
/** A live process's cost so far: its own CPU and its reaped children's (git), ms; instructions; peak footprint. */
const usage = (pid: number) => {
  const b = new BigUint64Array(80); lib.symbols.proc_pid_rusage(pid, 6, ptr(b)); const n = (o: number) => Number(b[o / 8]!)
  return {cpu: (n(16) + n(24)) * tick, child: (n(96) + n(104)) * tick, instr: n(248), peak: n(240), foot: n(72), read: n(144), written: n(152)}
}

// ── What the commands name, chosen from the store by rule, never printed ──
const db = new Database(STORE); db.exec("PRAGMA query_only=1")
const get = (sql: string, ...a: any[]) => (Object.values((db.query(sql).get(...a) as any) ?? {x: ""})[0] as string)
const PROJECT = process.env.ORCH_PROJECT ?? "dotfiles"
const run = get("SELECT run FROM units WHERE repo=? GROUP BY run ORDER BY count(*) DESC, run LIMIT 1", PROJECT)
const unit = get("SELECT id FROM units WHERE repo=? AND run=? ORDER BY id LIMIT 1", PROJECT, run)
const mine = db.query("SELECT run,id,owner FROM units WHERE repo=? AND status='open' ORDER BY run,id LIMIT 1").get(PROJECT) as any // the unit the per-unit writes move, by its owner
const root = get("SELECT parent FROM sessions WHERE repo=? AND parent IS NOT NULL GROUP BY parent ORDER BY count(*) DESC, parent LIMIT 1", PROJECT)
const host = get("SELECT host FROM sessions WHERE host IS NOT NULL GROUP BY host ORDER BY count(*) DESC, host LIMIT 1")
const doc = db.query("SELECT run,unit_id u,name FROM documents WHERE repo=? ORDER BY bytes DESC, run, unit_id, name LIMIT 1").get(PROJECT) as any
const command = get("SELECT command_id FROM questions ORDER BY id DESC LIMIT 1")
const remote = get("SELECT remote FROM projects WHERE key=?", PROJECT)
const lastSeq = Number(get("SELECT max(seq) FROM events"))
const nextQ = Number(get("SELECT max(id) FROM questions")) + 1
/** What the plugin asks for one open unit's accepted verdict (run-docs.ts verdictAt): the LIKE read, two documents for each decided batch that names it, the unit's document list and its own findings. */
const LIKE = (u: string) => "SELECT run, id, heads_json, round, verdict, findings_md, created_at, updated_at FROM verifications WHERE repo = '" + PROJECT + "' AND verdict IS NOT NULL AND (units_json LIKE '%\"" + u.replaceAll("_", "\\_") + "\"%' ESCAPE '\\' OR heads_json LIKE '%\"" + u.replaceAll("_", "\\_") + "=%' ESCAPE '\\') ORDER BY updated_at DESC"
const opened = db.query("SELECT DISTINCT id, lane FROM units WHERE repo=? AND status='open' AND lane IS NOT NULL ORDER BY id").all(PROJECT) as any[]
const placed = opened.filter((u) => existsSync(u.lane)); const openUnits = (placed.length > 0 ? placed : opened).slice(0, 50).map((u) => {
  const batches = db.query(LIKE(u.id)).all() as any[]
  const own = batches.length === 0 ? [] : db.query("SELECT DISTINCT run, name FROM documents WHERE repo=? AND unit_id=? AND name LIKE '%findings%'").all(PROJECT, u.id) as any[]
  return {id: u.id as string, batches: batches.map((b) => ({run: b.run, id: b.id, f: b.findings_md})), own}
})
db.close()
const co = work + "/checkout"
if (!existsSync(co)) { mkdirSync(co); Bun.spawnSync(["git", "init", "-q", co]); Bun.spawnSync(["git", "-C", co, "remote", "add", "origin", "https://" + remote + ".git"]) }

const quoted = (s: string) => "'" + s.replaceAll("'", "''") + "'"
const COLS = "id, repo, run, unit_id, role, round, parent, agent, model, started, ended, first_start, outcome, verdict, host"
const page = " LIMIT 500 OFFSET 0"
const sessions = (where: string) => "SELECT " + COLS + " FROM sessions WHERE harness = 'opencode-subagent'" + where + " ORDER BY COALESCE(first_start, started), id" + page
/** The plugin's own reads (mods/orchestrate/ledger-store.ts, ledger/run-docs.ts, mods/status/ledger/run-tables.ts), word for word. */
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
const HEAD = "0123456789abcdef0123456789abcdef01234567"
const lorem = (n: number) => "measure the cost of one ledger write and keep it flat ".repeat(Math.ceil(n / 54)).slice(0, n)
/** Each write command, its body the store's mean length (shape-mac.json); k makes the ids of one run its own. */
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
const ONLY = new RegExp(process.env.ORCH_ONLY ?? "") // of the commands, the ones this run measures
for (const list of [SQL, READS, WRITES] as Array<Record<string, unknown>>) for (const k of Object.keys(list)) if (!ONLY.test(k)) delete list[k]
const flag = (name: string) => "-" + name.replace(/ID$/, "-id").replace(/[A-Z]/g, (c) => "-" + c.toLowerCase())
const cliWrite = (tool: string, args: Record<string, any>, id: string) => [tool, "-command-id", id, "-actor", args.actor ?? "bench", ...Object.entries(args).filter(([k]) => k !== "actor").flatMap(([k, v]) => Array.isArray(v) ? v.flatMap((e) => [flag(k), e]) : [flag(k), String(v)])]

const clone = (name: string, warm = true) => { const d = work + "/tmp/" + name; for (const x of ["", "-wal", "-shm"]) rmSync(d + x, {force: true}); Bun.spawnSync(["cp", "-c", STORE, d]); if (warm) Bun.spawnSync(["sh", "-c", 'cat "$0" > /dev/null', d]); return d }
const COST = work + "/tmp/cost"
/** One process: its cost (ru.c) and its standard output's size and digest. */
const once = (exe: string, args: string[]) => {
  rmSync(COST, {force: true})
  const p = Bun.spawnSync([work + "/bin/ru", COST, exe, ...args], {env, cwd: co, stdout: "pipe", stderr: "pipe"})
  const cost = JSON.parse(readFileSync(COST, "utf8"))
  return {...cost, out: p.stdout.length, err: p.stderr.length, digest: createHash("sha256").update(p.stdout).digest("hex").slice(0, 16), why: p.exitCode === 0 && cost.exit === 0 ? "" : p.stderr.toString().slice(0, 60).split(":").slice(0, 2).join(":")}
}
const summary = (rs: any[]) => ({n: rs.length, wall_ms: round(median(rs.map((r) => r.wall_ms))), wall_p90: round(at(rs.map((r) => r.wall_ms), 0.9)), cpu_ms: round(median(rs.map((r) => r.user_ms + r.sys_ms))), child_cpu_ms: round(median(rs.map((r) => r.c_ms))), minstr: round(median(rs.map((r) => r.instr)) / 1e6), peak_mb: round(median(rs.map((r) => r.peak)) / 1048576), rss_mb: round(median(rs.map((r) => r.rss)) / 1048576), faults: median(rs.map((r) => r.faults)), majflt: median(rs.map((r) => r.majflt)), disk_read_kb: round(median(rs.map((r) => r.diskr)) / 1024), out_bytes: median(rs.map((r) => r.out)), exit: rs[0].exit, digest: new Set(rs.map((r) => r.digest)).size === 1 ? rs[0].digest : "varies"})

// ── One long-lived child, as the plugin holds it: orchestrate mcp --store S, one JSON line a request ──
const startMcp = async (exe: string, store: string, extra: Record<string, string> = {}) => {
  const t0 = performance.now()
  const child = Bun.spawn([exe, "mcp", "--store", store], {env: {...env, ...extra}, cwd: co, stdin: "pipe", stdout: "pipe", stderr: "ignore"})
  const waiting = new Map<number, (m: any) => void>(); let id = 0; let last = 0
  void (async () => { let rest = ""; const dec = new TextDecoder(); for await (const chunk of child.stdout) { rest += dec.decode(chunk, {stream: true}); let i; while ((i = rest.indexOf("\n")) >= 0) { const line = rest.slice(0, i); rest = rest.slice(i + 1); if (line === "") continue; last = line.length; const m = JSON.parse(line); if (m.id !== undefined) { waiting.get(m.id)?.(m); waiting.delete(m.id) } } } })()
  const send = (method: string, params: any) => new Promise<any>((done) => { id++; waiting.set(id, done); child.stdin.write(JSON.stringify({jsonrpc: "2.0", id, method, params}) + "\n"); child.stdin.flush() })
  await send("initialize", {protocolVersion: "2025-06-18", capabilities: {}, clientInfo: {name: "bench", version: "1"}})
  const ready = performance.now() - t0
  child.stdin.write('{"jsonrpc":"2.0","method":"notifications/initialized"}\n')
  const call = async (name: string, args: any) => { const a = performance.now(); const m = await send("tools/call", {name, arguments: args}); return {ms: performance.now() - a, bytes: last, failed: m.error !== undefined || m.result?.isError === true, text: m.result?.content?.[0]?.text ?? m.error?.message ?? ""} }
  return {child, pid: child.pid, ready, send, call, stop: async () => { child.stdin.end(); await child.exited }}
}
type Mcp = Awaited<ReturnType<typeof startMcp>>
const q = (sql: string, cwd = true) => ["query", {sql, limit: 500, ...(cwd ? {cwd: co} : {})}] as const
const w = (tool: string, k: number) => [tool, {actor: "bench", ...WRITES[tool]!(k), commandID: "bench-" + tool + "-" + LABEL + "-" + k, cwd: co}] as const
const steady = async (m: Mcp, name: string, calls: number, each: (k: number) => Promise<{failed: boolean; text: string; bytes?: number}>) => {
  await each(1_000_000)
  const u0 = usage(m.pid); const walls: number[] = []; let failed = 0, bytes = 0, why = ""
  for (let k = 0; k < calls; k++) { const a = performance.now(); const r = await each(k); walls.push(performance.now() - a); bytes = r.bytes ?? 0; if (r.failed) { failed++; why = r.text.slice(0, 40) } }
  const u1 = usage(m.pid)
  return {name, n: calls, wall_ms: round(median(walls)), wall_p90: round(at(walls, 0.9)), wall_max: round(Math.max(...walls)), cpu_ms: round((u1.cpu - u0.cpu) / calls), child_cpu_ms: round((u1.child - u0.child) / calls), minstr: round((u1.instr - u0.instr) / calls / 1e6), written_kb: round((u1.written - u0.written) / calls / 1024), peak_mb: round(u1.peak / 1048576), answer_bytes: bytes, failed, ...(why ? {why: why.replace(/[^A-Za-z_":{ ]/g, "")} : {})}
}

const PARTS: Record<string, () => Promise<void>> = {
  /** Each read's answer digest at a fixed clock, and whether every binary gives the same. */
  digests: async () => { for (const [name, args] of Object.entries(READS)) { const s = clone("d.db"); const got = BINS.map((b) => { const p = Bun.spawnSync([bin(b), "--store", s, "--cwd", co, ...args], {env: {...env, ORCHESTRATE_NOW: NOW}, stdout: "pipe", stderr: "pipe"}); return createHash("sha256").update(p.stdout).digest("hex").slice(0, 16) + ":" + p.stdout.length + ":" + p.exitCode }); put("digests", {name, answers: Object.fromEntries(BINS.map((b, i) => [b, got[i]])), same: new Set(got).size === 1}) } },
  /** Each read as a process of its own: warm, interleaved; then cold, the binary and the store fresh clones the file cache has never held. */
  cli: async () => {
    const store = clone("r.db"); const got: Record<string, any[]> = {}
    for (let i = 0; i < N + 1; i++) for (const [name, args] of Object.entries(READS)) for (const b of i % 2 ? BINS : [...BINS].reverse()) { const r = once(bin(b), ["--store", store, "--cwd", co, ...args]); if (i > 0) (got[name + "|" + b] ??= []).push(r) }
    for (const [key, rs] of Object.entries(got)) { const [command, binary] = key.split("|"); put("cli", {command, binary, temp: "warm", ...summary(rs), ...(rs[0].why ? {why: rs[0].why} : {})}) }
    for (const name of ["query:schema", "query:units", "query:plans", "dock", "leftover"].filter((name) => READS[name] !== undefined)) for (const b of BINS) { const rs = []; for (let i = 0; i < 5; i++) { const s = clone("c.db", false); const x = work + "/tmp/cold-bin"; rmSync(x, {force: true}); Bun.spawnSync(["cp", "-c", bin(b), x]); rs.push(once(x, ["--store", s, "--cwd", co, ...READS[name]!])) } put("cli", {command: name, binary: b, temp: "cold", ...summary(rs)}) }
  },
  /** Each write as a process of its own on a fresh clone, warmed. */
  writes: async () => { const got: Record<string, any[]> = {}; for (let i = 0; i < N; i++) for (const [name, args] of Object.entries(WRITES)) for (const b of BINS) { const s = clone("w.db"); (got[name + "|" + b] ??= []).push(once(bin(b), ["--store", s, "--cwd", co, ...cliWrite(name, args(1), "bench-" + name)])) } for (const [key, rs] of Object.entries(got)) { const [command, binary] = key.split("|"); put("writes", {command, binary, ...summary(rs), ...(rs[0].why ? {why: rs[0].why} : {})}) } },
  /** The floors: empty programs, and the binary on an empty store. */
  floor: async () => {
    const list: Record<string, [string, string[]]> = {}
    for (const e of ["empty-c", "empty-go", "empty-native"]) if (existsSync(bin(e))) list[e] = [bin(e), []]
    for (const b of BINS) { const s = work + "/tmp/empty-" + b + ".db"; for (const x of ["", "-wal", "-shm"]) rmSync(s + x, {force: true}); once(bin(b), ["--store", s, "query", "-sql", SQL.schema!]); list["surface|" + b] = [bin(b), ["surface"]]; list["query:schema on an empty store|" + b] = [bin(b), ["--store", s, "query", "-sql", SQL.schema!]]; list["unit-list on an empty store|" + b] = [bin(b), ["--store", s, "unit-list", "-repo", "x", "-run", "x"]] }
    const got: Record<string, any[]> = {}
    for (let i = 0; i < N + 1; i++) for (const [k, [e, a]] of Object.entries(list)) { const r = once(e, a); if (i > 0) (got[k] ??= []).push(r) }
    for (const [k, rs] of Object.entries(got)) put("floor", {name: k, ...summary(rs)})
  },
  /** The child's start, as a server restart pays it. */
  start: async () => { for (const b of BINS) for (const kind of ["store", "empty"]) { const rows: any[] = []; for (let i = 0; i < 7; i++) { const s = kind === "store" ? clone("s.db") : work + "/tmp/start-empty.db"; if (kind === "empty") for (const x of ["", "-wal", "-shm"]) rmSync(s + x, {force: true}); const m = await startMcp(bin(b), s); const u = usage(m.pid); const a = performance.now(); await m.send("tools/list", {}); const list = performance.now() - a; rows.push({ready: m.ready, list, ...u}); await m.stop() } put("start", {binary: b, on: kind, n: 7, ready_ms: round(median(rows.map((r) => r.ready))), tools_list_ms: round(median(rows.map((r) => r.list))), cpu_ms: round(median(rows.map((r) => r.cpu))), minstr: round(median(rows.map((r) => r.instr)) / 1e6), peak_mb: round(median(rows.map((r) => r.peak)) / 1048576), foot_mb: round(median(rows.map((r) => r.foot)) / 1048576)}) } },
  /** The child doing nothing: what a second of a server's life costs. */
  idle: async () => { const secs = Number(process.env.ORCH_IDLE ?? 60); const kids: Array<{b: string; kind: string; m: Mcp; u: any; t: number}> = []; for (const b of BINS) for (const kind of ["store", "empty"]) { const s = kind === "store" ? clone("i-" + b + ".db") : work + "/tmp/idle-empty-" + b + ".db"; const m = await startMcp(bin(b), s); kids.push({b, kind, m, u: null, t: 0}) } await Bun.sleep(3000); for (const k of kids) { k.u = usage(k.m.pid); k.t = performance.now() } await Bun.sleep(secs * 1000); for (const k of kids) { const u = usage(k.m.pid); const s = (performance.now() - k.t) / 1000; put("idle", {binary: k.b, on: k.kind, seconds: round(s), cpu_ms_per_s: round((u.cpu - k.u.cpu) / s), child_cpu_ms_per_s: round((u.child - k.u.child) / s), minstr_per_s: round((u.instr - k.u.instr) / 1e6 / s), foot_mb: round(u.foot / 1048576), peak_mb: round(u.peak / 1048576)}); await k.m.stop() } },
  /** Each call on the long-lived child: the plugin's reads with and without cwd, and its writes. */
  calls: async () => {
    const reps = Number(process.env.ORCH_CALLS ?? 100)
    for (const b of BINS) {
      const m = await startMcp(bin(b), clone("m.db"))
      put("calls", {binary: b, ...(await steady(m, "ping", reps, async () => { await m.send("ping", {}); return {failed: false, text: ""} }))})
      put("calls", {binary: b, ...(await steady(m, "project-resolve", reps, () => m.call("project-resolve", {cwd: co})))})
      for (const [name, sql] of Object.entries(SQL)) put("calls", {binary: b, ...(await steady(m, "query:" + name, Math.min(reps, name === "plans" ? 20 : reps), () => m.call(...q(sql))))})
      put("calls", {binary: b, ...(await steady(m, "query:schema without cwd", reps, () => m.call(...q(SQL.schema!, false))))})
      for (const name of Object.keys(WRITES)) put("calls", {binary: b, ...(await steady(m, name, Math.min(reps, 50), (k) => m.call(...w(name, k))))})
      await m.stop()
    }
  },
  /** A slow write's answer against what it holds back: the answer after a quiet second, then the next read sent at once. */
  held: async () => { for (const b of BINS) { const m = await startMcp(bin(b), clone("h.db")); for (const tool of ["session-report", "event-record"]) { const answer: number[] = [], next: number[] = []; for (let k = 0; k < 20; k++) { await Bun.sleep(600); answer.push((await m.call(...w(tool, 5000 + k))).ms); next.push((await m.call(...q(SQL.schema!))).ms) } put("held", {binary: b, name: tool, n: 20, answer_ms: round(median(answer)), next_read_ms: round(median(next))}) } await m.stop() } },
  /** What one action of a session asks of the child, in the plugin's order (mods d169b8fe); arrays inside run at once. */
  sequences: async () => {
    const table = [["project-resolve", {cwd: co}], [q(SQL["table-units"]!, false), q(SQL["table-handbacks"]!, false), q(SQL["table-verifications"]!, false)]] as any[]
    const SEQ: Record<string, (k: number) => any[]> = {
      "status (tables, ledger probe, lost work)": () => [[...table[1], q(SQL.units!)], ["project-resolve", {cwd: co}], q(SQL.units!), q(SQL["sessions-parent"]!)],
      ["status and verify, the accepted verdict of " + openUnits.length + " open units with a lane"]: () => openUnits.flatMap((u): any[] => [q(LIKE(u.id)), ...(u.batches.length === 0 ? [] : [["doc-list", {repo: PROJECT, unit: u.id, cwd: co}], ...u.batches.flatMap((b) => [["doc-get", {repo: PROJECT, run: b.run, name: b.id, cwd: co}], ["doc-get", {repo: PROJECT, run: b.run, name: b.f ?? b.id, cwd: co}]]), ...u.own.map((d: any) => ["doc-get", {repo: PROJECT, run: d.run, unit: u.id, name: d.name, cwd: co}])])]),
      "lane, off its answer": (k) => [...table, q(SQL.units!), w("unit-open", k), q(SQL.units!)],
      "verify, before its answer": (k) => [...table, q(SQL.batches!), w("doc-put", k), w("verify-record", k)],
      "verify, off its answer": (k) => [...table, q(SQL.units!), q(SQL.plans!), w("unit-plan", k)],
      "land, before its answer": () => [...table, q(SQL.batches!)],
      "land, off its answer (6 checks, 1 unit)": (k) => [["project-resolve", {cwd: co}], ...[0, 1, 2, 3, 4, 5].map((c) => w("run-receipt", k * 10 + c)), q(SQL.units!), w("receipt-record", k)],
      "dock refresh": () => [[q(SQL.units!), q(SQL["sessions-dock"]!)]],
      "queue check": () => [q(SQL.units!), ...table, q(SQL["sessions-parent"]!)],
      "settle pass, each minute": () => [q(SQL["sessions-host-open"]!)],
      "a subagent's start and end": (k) => [w("session-report", k * 10), w("event-record", k), w("start-record", k), w("session-report", k * 10 + 1), w("session-report", k * 10 + 2)],
    }
    for (const b of BINS) { const m = await startMcp(bin(b), clone("q.db")); for (const [name, steps] of Object.entries(SEQ)) { const calls = steps(0).reduce((n: number, s: any) => n + (Array.isArray(s[0]) ? s.length : 1), 0); put("sequences", {binary: b, calls, ...(await steady(m, name, 20, async (k) => { let failed = false, text = ""; for (const s of steps(k)) { const rs = Array.isArray(s[0]) ? await Promise.all(s.map((c: any) => m.call(c[0], c[1]))) : [await m.call(s[0], s[1])]; for (const r of rs) if (r.failed) { failed = true; text = r.text } } return {failed, text} }))}) } await m.stop() }
  },
  /** The plan of each of the plugin's reads: a full scan of a table that grows is a finding. */
  explain: async () => { const d = new Database(STORE); d.exec("PRAGMA query_only=1"); for (const [name, sql] of Object.entries({...SQL, "events after a cursor (every call, every 2 s)": "SELECT seq, command_id, event_json FROM events WHERE seq > " + lastSeq + " ORDER BY seq", "events from 0 (the child's start)": "SELECT seq, command_id, event_json FROM events WHERE seq > 0 ORDER BY seq"})) put("explain", {name, plan: (d.query("EXPLAIN QUERY PLAN " + sql).all() as any[]).map((r) => r.detail)}); d.close() },
}
for (const part of parts) { if (PARTS[part] === undefined) throw new Error("no part " + part + ": " + Object.keys(PARTS).join(" ")); await PARTS[part]!() }
process.exit(0)
