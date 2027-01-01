// grow.ts STORE FACTOR [LOGFACTOR]: makes a scratch copy FACTOR times as large, by copies of its own rows under new keys
// (each copy k: every run, session, call and command id gets the suffix ~k; the repositories stay, as a real store grows).
// LOGFACTOR holds back the two JSON logs (events, commands: 82% of the bytes) where the disk cannot take FACTOR.
// SQL, on a scratch copy only: refuses a path that is not under a "tmp" or "golden" folder.
import {Database} from "bun:sqlite"
const [,, store = "", f = "10", lf = f] = process.argv
if (!/\/(tmp|golden)\//.test(store)) throw new Error("not a scratch copy: " + store)
const db = new Database(store)
db.exec("PRAGMA synchronous=OFF; PRAGMA journal_mode=MEMORY; PRAGMA foreign_keys=OFF; PRAGMA cache_size=-400000; PRAGMA temp_store=MEMORY")
const SUFFIX = new Set(["run", "command_id", "call_id", "session_id", "child", "parent", "source_key"])
const own: Record<string, string[]> = {sessions: ["id"], receipts: ["id"], reviews: ["key"], closes: ["key"], commitments: ["id"], queue: ["key"], lanes: ["path"], land_queue: ["head"]}
const number: Record<string, string> = {events: "seq", questions: "id", event_log: "id"}
for (const t of ["events", "commands", "units", "questions", "decisions", "event_log", "sessions", "receipts", "verifications", "starts", "reviews", "closes", "documents", "edges", "hand_backs"]) {
  const cols = (db.query("PRAGMA table_info(" + t + ")").all() as any[]).map((c) => c.name as string)
  const n = number[t]; const top = n === undefined ? 0 : Number((db.query("SELECT COALESCE(max(" + n + "),0) x FROM " + t).get() as any).x)
  const rows = Number((db.query("SELECT COALESCE(max(rowid),0) x FROM " + t).get() as any).x)
  const many = Number(t === "events" || t === "commands" ? lf : f)
  const pick = cols.map((c) => c === n ? c + " + ?1 * " + top : SUFFIX.has(c) || own[t]?.includes(c) ? c + " || '~' || ?1" : c)
  const ins = db.query("INSERT INTO " + t + " (" + cols.join(",") + ") SELECT " + pick.join(",") + " FROM " + t + " WHERE rowid <= " + rows + " AND ?1 > 0")
  db.exec("BEGIN"); for (let k = 1; k < many; k++) ins.run(k); db.exec("COMMIT")
}
db.exec("UPDATE schema_meta SET next_question_id = (SELECT max(id) + 1 FROM questions), next_event_id = (SELECT max(id) + 1 FROM event_log)")
db.exec("PRAGMA journal_mode=WAL"); db.exec("PRAGMA wal_checkpoint(TRUNCATE)")
console.log(JSON.stringify({factor: +f, log_factor: +lf, bytes: Number((db.query("PRAGMA page_count").get() as any).page_count) * 4096}))
db.close()
