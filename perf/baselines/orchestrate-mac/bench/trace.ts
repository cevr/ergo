// trace.ts WORK TRACED_BINARY: the SQL statements each command runs, counted, with their full scans: sqlite3's own
// EXPLAIN QUERY PLAN on the store copy. The traced binary is the same source with modules/sqlite/driver/driver.go printing
// each statement to standard error as "SQLT <sql>" (execWith, queryWith, BeginImmediate, BeginDeferred). Prints table and
// index names only.
import {Database} from "bun:sqlite"
import {appendFileSync, copyFileSync, rmSync} from "node:fs"
const [work = "", exe = ""] = process.argv.slice(2)
const env = {...process.env, XDG_STATE_HOME: work + "/xdg", GOMAXPROCS: "3"}, co = work + "/checkout"
const store = work + "/tmp/trace.db"
const fresh = () => { for (const x of ["", "-wal", "-shm"]) rmSync(store + x, {force: true}); Bun.spawnSync(["cp", "-c", work + "/golden/ledger.db", store]) }
fresh()
const db = new Database(work + "/golden/ledger.db"); db.exec("PRAGMA query_only=1")
const get = (sql: string) => db.query(sql).get() as any
const run = get("SELECT run r FROM units WHERE repo='dotfiles' GROUP BY run ORDER BY count(*) DESC, run LIMIT 1").r, id = get("SELECT id i FROM units WHERE repo='dotfiles' AND run='" + run + "' ORDER BY id LIMIT 1").i
const R = {repo: "dotfiles", run}
const cases: Array<[string, any]> = [["query", {sql: "SELECT schema_version FROM schema_meta"}], ["project-resolve", {}], ["unit-list", R], ["unit-state", {...R, id}], ["dock", R], ["lane-list", {repo: "dotfiles"}], ["queue-list", {repo: "dotfiles"}], ["commitment-list", {repo: "dotfiles"}], ["question-list", {repo: "dotfiles"}], ["doc-list", R], ["events-since", {since: 0, limit: 50}], ["event-log", R], ["run-summary", R], ["leftover", {repo: "dotfiles"}],
  ["session-report", {commandID: "t1", actor: "bench", session: "bench-s", rev: 1, repo: "dotfiles"}], ["event-record", {commandID: "t2", actor: "bench", repo: "dotfiles", run: "bench", kind: "note", summary: "x"}], ["start-record", {commandID: "t3", actor: "bench", callID: "c", session: "bench-s", agent: "worker", outcome: "started"}], ["run-receipt", {commandID: "t4", actor: "bench", repo: "dotfiles", run: "bench", kind: "round", command: "x", head: "0123456789abcdef0123456789abcdef01234567", exitCode: 0, exitLines: ""}], ["unit-open", {commandID: "t5", actor: "bench", repo: "dotfiles", run: "bench", id: "u", title: "u", requires: ["round"]}], ["unit-plan", {commandID: "t6", actor: "bench", repo: "dotfiles", run: "bench", id: "u", round: 1}], ["queue-upsert", {commandID: "t7", actor: "bench", key: "k", priority: 1, title: "x", body: "x", status: "ready", tags: ["a"], repo: "dotfiles"}], ["question-ask", {commandID: "t8", actor: "bench", prompt: "x", assumption: "x", concreteAction: "x", repo: "dotfiles"}], ["doc-put", {commandID: "t9", actor: "bench", repo: "dotfiles", run: "bench", name: "x.md", body: "x"}]]
const child = Bun.spawn([exe, "mcp", "--store", store], {env, cwd: co, stdin: "pipe", stdout: "pipe", stderr: "pipe"})
let log = ""; void (async () => { for await (const c of child.stderr) log += new TextDecoder().decode(c) })()
const waiting = new Map<number, (m: any) => void>(); let n = 0
void (async () => { let rest = ""; const d = new TextDecoder(); for await (const c of child.stdout) { rest += d.decode(c, {stream: true}); let i; while ((i = rest.indexOf("\n")) >= 0) { const l = rest.slice(0, i); rest = rest.slice(i + 1); if (l === "") continue; const m = JSON.parse(l); if (m.id !== undefined) waiting.get(m.id)?.(m) } } })()
const send = (method: string, params: any) => new Promise<any>((done) => { n++; waiting.set(n, done); child.stdin.write(JSON.stringify({jsonrpc: "2.0", id: n, method, params}) + "\n"); child.stdin.flush() })
const report = (name: string, failed: boolean, why = "") => {
  const st = log.split("\n").filter((l) => l.startsWith("SQLT ")).map((l) => l.slice(5)); log = ""
  const scans = new Map<string, number>()
  for (const s of st) if (/^\s*(SELECT|WITH)/i.test(s)) { try { for (const r of db.query("EXPLAIN QUERY PLAN " + s).all() as any[]) if (/^SCAN /.test(r.detail)) scans.set(r.detail, (scans.get(r.detail) ?? 0) + 1) } catch {} }
  const row = {command: name, statements: st.length, begin: st.filter((s) => /^BEGIN/.test(s)).length, whole_ledger_loads: st.filter((s) => /FROM receipts ORDER BY seq_order ASC$/.test(s.trim())).length, scans: Object.fromEntries(scans), failed, ...(why ? {why} : {})}
  appendFileSync(work + "/results/trace.jsonl", JSON.stringify(row) + "\n"); console.log("trace", JSON.stringify(row))
}
await send("initialize", {protocolVersion: "2025-06-18", capabilities: {}, clientInfo: {name: "b", version: "1"}}); await Bun.sleep(100); report("(start)", false)
for (const [name, args] of cases) { const m = await send("tools/call", {name, arguments: {...args, cwd: co}}); await Bun.sleep(1200); report(name, m.error !== undefined || m.result?.isError === true, m.error !== undefined || m.result?.isError ? String(m.error?.message ?? m.result.content[0].text).slice(0, 80) : "") }
log = ""; await Bun.sleep(5000); report("(5 s idle)", false)
const t0 = performance.now(); child.stdin.end(); const gone = await Promise.race([child.exited.then(() => true), Bun.sleep(12000).then(() => false)]); console.log("exit after stdin closes:", gone ? Math.round(performance.now() - t0) + " ms" : "none in 12 s"); if (!gone) child.kill()
for (const x of ["", "-wal", "-shm"]) rmSync(store + x, {force: true})
process.exit(0)
