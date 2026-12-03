// Re-anchors each mutant row whose from no longer occurs because ergo fmt
// respaced it (run after run.ts). For every row -check-apply reports as
// occurring 0 times, it looks for the from text with the spacing between
// tokens relaxed; when that finds exactly one place in the row's file, the
// row's from becomes that text and its to becomes the formatter's output of
// the mutated file at the same place. Rows it cannot re-anchor are printed and
// left for a person (exit 1); a row that broke for another reason stays as it is.
import { $ } from "bun";
import { resolve } from "node:path";

const root = resolve(import.meta.dir, "..", "..");
const ledgers = (await $`git -C ${root} ls-files '*testdata/mutants.json'`.text()).split("\n").filter(Boolean);
const report = await $`cd ${root} && go run ./scripts/mutants -check-apply ${ledgers}`.nothrow().text();

type Row = { name: string; file: string; from: string; to: string };
const left: string[] = [];
const anchored: string[] = []; // LEDGER-DIR\tNAME of each re-anchored row
let moved = 0;
for (const line of report.split("\n")) {
  const [ledger, name, , why] = line.split("\t");
  if (!why || !/occurs 0 times/.test(why)) continue;
  const path = root + "/" + ledger;
  const text = await Bun.file(path).text();
  const row = (JSON.parse(text).mutants as Row[]).find((m) => m.name === name)!;
  const src = await Bun.file(root + "/" + row.file).text();
  const found = [...src.matchAll(loose(row.from))];
  if (found.length !== 1 || found[0][0] === row.from) continue; // not a spacing move
  const at = found[0].index!;
  const from = found[0][0];
  let to = "";
  if (row.to !== "") {
    const mutated = src.slice(0, at) + row.to + src.slice(at + from.length);
    const proc = await $`${root}/bin/ergo fmt --stdin < ${new Response(mutated)}`.nothrow().quiet();
    const out = proc.stdout.toString();
    const tail = src.slice(at + from.length);
    if (proc.exitCode !== 0 || !out.startsWith(src.slice(0, at)) || !out.endsWith(tail)) {
      left.push(`${ledger}\t${name}\tthe formatted mutant is not local`);
      continue;
    }
    to = out.slice(at, out.length - tail.length);
  }
  const edited = setField(setField(text, name, "from", row.from, from), name, "to", row.to, to);
  if (edited === undefined) {
    left.push(`${ledger}\t${name}\tits row text was not found`);
    continue;
  }
  await Bun.write(path, edited);
  moved++;
  anchored.push(ledger.replace(/\/testdata\/mutants\.json$/, "") + "\t" + name);
  console.log(`${ledger}\t${name}\tre-anchored`);
}
console.log(`${moved} rows re-anchored`);

// A re-anchored row applies again, so residue's list of drifted rows drops it
// (the drop go run ./scripts/residue -fix is said to make).
const driftPath = root + "/internal/residue/testdata/ledger-drift.txt";
const drift = (await Bun.file(driftPath).text()).split("\n");
const keep = drift.filter((l) => !anchored.some((k) => l.startsWith("row\t" + k + "\tfrom\t")));
if (keep.length !== drift.length) await Bun.write(driftPath, keep.join("\n"));
console.log(`${drift.length - keep.length} rows dropped from internal/residue/testdata/ledger-drift.txt`);
if (left.length) {
  console.log("left for a person:\n" + left.join("\n"));
  process.exit(1);
}

// loose matches s with the spacing between a line's tokens relaxed to any run
// of spaces or tabs (none included); each line's indent and the line breaks
// stay as they are.
function loose(s: string): RegExp {
  const lines = s.split("\n").map((line) => {
    const indent = line.match(/^[ \t]*/)![0];
    const chars = [...line.slice(indent.length)].filter((c) => c !== " " && c !== "\t");
    return escape(indent) + chars.map(escape).join("[ \\t]*");
  });
  return new RegExp(lines.join("\n"), "g");
}

// setField rewrites field (from or to) of the row named name in the ledger's
// text, in the encoding the ledger already uses; undefined if it is not there.
function setField(text: string | undefined, name: string, field: string, was: string, now: string): string | undefined {
  if (text === undefined || was === now) return text;
  const start = text.search(new RegExp('"name":\\s*' + escape(JSON.stringify(name))));
  if (start < 0) return undefined;
  const next = text.slice(start + 1).search(/"name":/);
  const end = next < 0 ? text.length : start + 1 + next;
  const region = text.slice(start, end);
  for (const enc of [JSON.stringify, goJSON]) {
    const m = region.match(new RegExp('"' + field + '":\\s*' + escape(enc(was))));
    if (!m) continue;
    const key = m[0].slice(0, m[0].length - enc(was).length);
    const i = start + m.index!;
    return text.slice(0, i) + key + enc(now) + text.slice(i + m[0].length);
  }
  return undefined;
}

function goJSON(s: string): string {
  return JSON.stringify(s).replace(/</g, "\\u003c").replace(/>/g, "\\u003e").replace(/&/g, "\\u0026");
}

function escape(s: string): string {
  return s.replace(/[.*+?^${}()|[\]\\/]/g, "\\$&");
}
