// shape.ts STORE OUT: the store's shape, never its content: numbers and schema names only.
import {Database} from "bun:sqlite"
const [,, store, out] = process.argv
const db = new Database(store, {readonly: true})
const one = (sql: string) => db.query(sql).get() as any
const q = (n: string) => '"' + n + '"'
const tables: any = {}
for (const {name} of db.query("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name").all() as any[]) {
  const rows = one("SELECT count(*) n FROM " + q(name)).n
  const columns: any = {}
  for (const c of db.query("PRAGMA table_info(" + q(name) + ")").all() as any[]) {
    const r = one("SELECT avg(length(CAST(" + q(c.name) + " AS BLOB))) m, max(length(CAST(" + q(c.name) + " AS BLOB))) x, avg(" + q(c.name) + " IS NULL) z, count(DISTINCT " + q(c.name) + ") d FROM " + q(name))
    columns[c.name] = {type: c.type, pk: c.pk, mean_bytes: r.m === null ? null : +r.m.toFixed(1), max_bytes: r.x, null_share: r.z === null ? null : +r.z.toFixed(4), distinct: r.d}
  }
  const size = one("SELECT sum(pgsize) b, count(*) p FROM dbstat WHERE name = '" + name + "'")
  tables[name] = {rows, bytes: size.b, pages: size.p, columns}
}
const indexes = (db.query("SELECT m.name, m.tbl_name t, (m.sql IS NULL) auto, (m.sql LIKE '% WHERE %') partial, (SELECT sum(pgsize) FROM dbstat d WHERE d.name = m.name) b FROM sqlite_master m WHERE type='index' ORDER BY m.name").all() as any[])
  .map((i) => ({name: i.name, table: i.t, auto: !!i.auto, partial: !!i.partial, bytes: i.b, columns: (db.query("PRAGMA index_info(" + q(i.name) + ")").all() as any[]).map((c) => c.name)}))
// The mix of the two append-only JSON tables, by the tag of the command or event (a schema name).
const commands = Object.fromEntries((db.query("SELECT json_extract(payload_json,'$._tag') t, count(*) n, avg(length(payload_json)) m, max(length(payload_json)) x FROM commands GROUP BY t ORDER BY n DESC").all() as any[]).map((r) => [r.t, {rows: r.n, mean_bytes: +r.m.toFixed(1), max_bytes: r.x}]))
const p = (n: string) => (Object.values(one("PRAGMA " + n))[0])
await Bun.write(out, JSON.stringify({schema: p("user_version"), page_size: p("page_size"), page_count: p("page_count"), freelist: p("freelist_count"), journal: "wal", tables, indexes, commands_by_kind: commands}, null, 1) + "\n")
