// import-wf10 moves a baton run directory into an orchestrate ledger, so the
// ledger file is all a new host needs: the run's plan.md, common.md and
// permitted-departures.txt, and each unit's owner.md, spec.md, state.md and
// round-N-request.md become documents (repo, run, unit, name), for every unit
// directory whatever its state. A unit directory with no unit row takes the
// state the --status file gives it (the orchestrator writes it; tab-separated:
// unit, open|landed|closed, close kind, reason, head when landed): open opens
// it, owned by wf10-orchestrator with a review seven days on; landed opens it
// and records its head as landed; closed opens it and closes it with its kind
// and reason. A directory with no row and no line is refused by name: the
// tool writes nothing and lists them. Run logs stay out.
//
// The orchestrator runs it, never a migration:
//
//   bun examples/orchestrate/scripts/import-wf10.ts --store <ledger.db> [--status <units.tsv>] [--bin <orchestrate>] [--dir <run dir>] [--repo ergo] [--run wf10] [--dry-run [--list <path>]]
//
// --dry-run reads the ledger, prints what a real run would write, and writes
// to --list (default <dir>/units/ORCH-MODS-V9/import-units.txt) each unit
// directory with no unit row and what it holds, for the status file. Every
// write has a command ID made from its content, so a second run writes
// nothing new.
import { createHash } from "node:crypto";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";

const DOCUMENT_CAP = 8 * 1024 * 1024; // orchestrate.DocumentCap
const RUN_FILES = ["plan.md", "common.md", "permitted-departures.txt"];
const UNIT_FILE = /^(owner|spec|state)\.md$|^round-\d+-request\.md$/;
const OWNER = "wf10-orchestrator";

type Options = { store: string; bin: string; dir: string; repo: string; run: string; dry: boolean; status: string; list: string };

function options(argv: string[]): Options {
  const o: Options = { store: "", bin: "orchestrate", dir: "/home/exedev/.cache/baton/wf10", repo: "ergo", run: "wf10", dry: false, status: "", list: "" };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    const value = () => {
      const v = argv[++i];
      if (v === undefined) fail(`${a} needs a value`);
      return v;
    };
    if (a === "--store") o.store = value();
    else if (a === "--bin") o.bin = value();
    else if (a === "--dir") o.dir = value();
    else if (a === "--repo") o.repo = value();
    else if (a === "--run") o.run = value();
    else if (a === "--dry-run") o.dry = true;
    else if (a === "--status") o.status = value();
    else if (a === "--list") o.list = value();
    else fail(`unknown argument ${a}`);
  }
  if (o.store === "") fail("--store names the ledger (a scratch copy until the orchestrator says otherwise)");
  if (o.list === "") o.list = join(o.dir, "units", "ORCH-MODS-V9", "import-units.txt");
  return o;
}

function fail(message: string): never {
  console.error(`import-wf10: ${message}`);
  process.exit(2);
}

function orchestrate(o: Options, args: string[]): unknown {
  const r = Bun.spawnSync([o.bin, "--store", o.store, ...args, "--json"], { stdout: "pipe", stderr: "pipe" });
  const out = r.stdout.toString();
  if (r.exitCode !== 0) fail(`${args[0]} failed (exit ${r.exitCode}): ${out.trim()} ${r.stderr.toString().trim()}`);
  return out.trim() === "" ? null : JSON.parse(out);
}

// rows reads every row of sql (ordered by the caller), 500 at a time: query answers at most 500.
function rows(o: Options, sql: string): string[][] {
  const out: string[][] = [];
  for (let offset = 0; ; offset += 500) {
    const answer = orchestrate(o, ["query", "--sql", `${sql} LIMIT 500 OFFSET ${offset}`, "--limit", "500"]) as { rows: { value: unknown }[][] };
    out.push(...answer.rows.map((row) => row.map((cell) => String(cell.value))));
    if (answer.rows.length < 500) return out;
  }
}

type Status = { state: "open" | "landed" | "closed"; close: string; reason: string; head: string };

function statuses(path: string): Map<string, Status> {
  const out = new Map<string, Status>();
  if (path === "") return out;
  readFileSync(path, "utf8").split("\n").forEach((line, i) => {
    if (line.trim() === "" || line.startsWith("#")) return;
    const [unit, state, close = "", reason = "", head = ""] = line.split("\t").map((f) => f.trim());
    const where = `${path}:${i + 1}`;
    if (state !== "open" && state !== "landed" && state !== "closed") fail(`${where}: ${unit}: state is open, landed or closed, not "${state}"`);
    if (state === "closed" && (close === "" || reason === "")) fail(`${where}: ${unit}: a closed unit names its close kind and reason`);
    if (state === "landed" && head === "") fail(`${where}: ${unit}: a landed unit names its head`);
    if (out.has(unit)) fail(`${where}: ${unit} has two lines`);
    out.set(unit, { state, close, reason, head });
  });
  return out;
}

function holds(o: Options, unit: string): string {
  const dir = join(o.dir, "units", unit);
  const names = readdirSync(dir);
  const rounds = names.map((n) => /^round-(\d+)-request\.md$/.exec(n)).filter((m) => m !== null).map((m) => Number(m![1]));
  const last = Math.max(...names.map((n) => statSync(join(dir, n)).mtimeMs), statSync(dir).mtimeMs);
  return [unit, names.includes("state.md") ? "state.md" : "no state.md", rounds.length === 0 ? "no round" : `round ${Math.max(...rounds)}`, new Date(last).toISOString()].join("\t");
}

function quoted(s: string): string {
  return "'" + s.replaceAll("'", "''") + "'";
}

function digest(body: Buffer): string {
  return createHash("sha256").update(body).digest("hex");
}

type Doc = { unit: string; name: string; path: string };

function documents(o: Options): Doc[] {
  const out: Doc[] = [];
  for (const name of RUN_FILES) {
    const path = join(o.dir, name);
    if (existsSync(path)) out.push({ unit: "", name, path });
  }
  const unitsDir = join(o.dir, "units");
  for (const unit of readdirSync(unitsDir).sort()) {
    const dir = join(unitsDir, unit);
    if (!statSync(dir).isDirectory()) continue;
    for (const name of readdirSync(dir).sort()) {
      if (UNIT_FILE.test(name)) out.push({ unit, name, path: join(dir, name) });
    }
  }
  return out;
}

function unitDirs(o: Options): string[] {
  const unitsDir = join(o.dir, "units");
  return readdirSync(unitsDir).filter((u) => statSync(join(unitsDir, u)).isDirectory()).sort();
}

const o = options(process.argv.slice(2));
if (!existsSync(o.store)) fail(`no ledger at ${o.store}`);
const known = new Set(rows(o, `SELECT id FROM units WHERE repo = ${quoted(o.repo)} AND run = ${quoted(o.run)} ORDER BY id`).map((r) => r[0]));
const latest = new Map<string, string>();
for (const [unit, name, d] of rows(o, `SELECT unit_id, name, digest FROM documents AS d WHERE repo = ${quoted(o.repo)} AND run = ${quoted(o.run)} AND revision = (SELECT max(revision) FROM documents AS e WHERE e.repo = d.repo AND e.run = d.run AND e.unit_id = d.unit_id AND e.name = d.name) ORDER BY unit_id, name`)) {
  latest.set(unit + "/" + name, d);
}

const toOpen = unitDirs(o).filter((u) => !known.has(u));
const status = statuses(o.status);
const unclassified = toOpen.filter((u) => !status.has(u));
const counts = { units: unitDirs(o).length, unitsOpen: toOpen.length, unitsKnown: 0, documents: 0, put: 0, same: 0, tooBig: 0, bytes: 0 };
counts.unitsKnown = counts.units - counts.unitsOpen;
const tooBig: string[] = [];
const puts: { doc: Doc; sum: string; size: number }[] = [];
for (const doc of documents(o)) {
  counts.documents++;
  const body = readFileSync(doc.path);
  if (body.length > DOCUMENT_CAP) {
    counts.tooBig++;
    tooBig.push(`${doc.path} (${body.length} bytes)`);
    continue;
  }
  const sum = digest(body);
  if (latest.get(doc.unit + "/" + doc.name) === sum) {
    counts.same++;
    continue;
  }
  counts.put++;
  counts.bytes += body.length;
  puts.push({ doc, sum, size: body.length });
}

console.log(`${o.dry ? "dry run" : "import"} of ${o.dir} into ${o.store} as ${o.repo}/${o.run}`);
const byState = (s: string) => toOpen.filter((u) => status.get(u)?.state === s).length;
console.log(`units: ${counts.units} directories, ${counts.unitsKnown} with a unit row, ${counts.unitsOpen} without: ${byState("open")} open, ${byState("landed")} landed, ${byState("closed")} closed, ${unclassified.length} with no line in the status file`);
console.log(`documents: ${counts.documents} files, ${counts.put} to put (${counts.bytes} bytes), ${counts.same} unchanged, ${counts.tooBig} over the ${DOCUMENT_CAP}-byte cap`);
for (const t of tooBig) console.log(`  over the cap, not imported: ${t}`);
if (o.dry) {
  await Bun.write(o.list, ["# unit\tstate.md\tlast round\tlast modified", ...toOpen.map((u) => holds(o, u))].join("\n") + "\n");
  console.log(`listed the ${toOpen.length} directories with no unit row in ${o.list}`);
  process.exit(0);
}
if (unclassified.length > 0) fail(`no state for ${unclassified.length} unit directories with no unit row (give each a line in --status): ${unclassified.join(", ")}`);

for (const unit of toOpen) {
  const s = status.get(unit)!;
  const key = ["--repo", o.repo, "--run", o.run, "--id", unit];
  orchestrate(o, ["unit-open", "--command-id", `import-${o.run}-open-${unit}`, "--actor", OWNER, ...key, "--title", unit, "--requires", "acceptance"]);
  if (s.state === "landed") orchestrate(o, ["unit-landed-observed", "--command-id", `import-${o.run}-landed-${unit}`, "--actor", OWNER, ...key, "--head", s.head]);
  if (s.state === "closed") orchestrate(o, ["unit-close", "--command-id", `import-${o.run}-close-${unit}`, "--actor", OWNER, ...key, "--close", s.close, "--reason", s.reason]);
}
for (const { doc, sum } of puts) {
  const unit = doc.unit === "" ? [] : ["--unit", doc.unit];
  orchestrate(o, ["doc-put", "--command-id", `import-${o.run}-doc-${doc.unit || "-"}-${doc.name}-${sum.slice(0, 16)}`, "--actor", OWNER, "--repo", o.repo, "--run", o.run, ...unit, "--name", doc.name, "--file", doc.path]);
}
console.log(`opened ${toOpen.length} units, put ${puts.length} documents`);
