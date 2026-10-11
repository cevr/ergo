// One command reproduces the #108 measurement:
//
//   node benchmarks/ovf/run.mjs
//
// It runs the correctness checks first (agreement, overflow controls, hash
// policy, cross-target equality), then inspects the Go build (-gcflags=-m
// and the disassembly) to prove the checks survived, then times the Go and
// JS variants. No sample is taken while the one-minute load average is above
// OVF_MAX_LOAD (default 4); the runner waits instead, up to
// OVF_LOAD_WAIT_MINUTES (default 240), and records every wait.
//
// Output: benchmarks/ovf/results/<UTC stamp>/ with raw samples, the checks,
// the inspection receipts, loads.json, env.json and summary.md.
import { spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { cpus, tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const MAX_LOAD = Number(process.env.OVF_MAX_LOAD ?? 4);
const WAIT_MINUTES = Number(process.env.OVF_LOAD_WAIT_MINUTES ?? 240);
const SAMPLES = Number(process.env.OVF_SAMPLES ?? 10);
const GO_VARIANTS = ["wrap", "defect", "option", "commaok", "defect-xor", "defect-div"];
const JS_VARIANTS = ["wrap", "defect", "option", "defect-range"];
const ENGINES = ["node", "bun"];

const stamp = new Date().toISOString().replace(/[-:]/g, "").replace(/\..*/, "Z");
const out = process.env.OVF_OUT ?? join(here, "results", stamp);
mkdirSync(out, { recursive: true });
const work = mkdtempSync(join(tmpdir(), "ovf-"));
const loads = [];

function log(message) {
  console.error(`[ovf ${new Date().toISOString()}] ${message}`);
}

function run(cmd, args, { cwd = here, allowFail = false } = {}) {
  const r = spawnSync(cmd, args, { cwd, encoding: "utf8", maxBuffer: 256 << 20, env: { ...process.env, GOWORK: "off" } });
  if (r.error) throw r.error;
  if (r.status !== 0 && !allowFail) {
    throw new Error(`${cmd} ${args.join(" ")} exited ${r.status}\n${r.stdout}\n${r.stderr}`);
  }
  return r;
}

function loadavg() {
  return readFileSync("/proc/loadavg", "utf8").trim();
}

function sleep(ms) {
  Atomics.wait(new Int32Array(new SharedArrayBuffer(4)), 0, 0, ms);
}

// waitForLoad blocks until the one-minute load is at most MAX_LOAD and
// records the reading. It never lets a timed phase start above the limit.
function waitForLoad(phase) {
  const deadline = Date.now() + WAIT_MINUTES * 60_000;
  let waited = 0;
  for (;;) {
    const raw = loadavg();
    const one = Number(raw.split(" ")[0]);
    if (one <= MAX_LOAD) {
      loads.push({ phase, at: new Date().toISOString(), event: "start", loadavg: raw, waitedSeconds: waited });
      return;
    }
    if (Date.now() > deadline) {
      loads.push({ phase, at: new Date().toISOString(), event: "abandoned", loadavg: raw, waitedSeconds: waited });
      writeFileSync(join(out, "loads.json"), JSON.stringify(loads, null, 2) + "\n");
      throw new Error(`load stayed above ${MAX_LOAD} for ${WAIT_MINUTES} minutes before ${phase}; nothing timed`);
    }
    if (waited % 300 === 0) log(`waiting before ${phase}: loadavg ${raw}`);
    sleep(15_000);
    waited += 15;
  }
}

function recordLoad(phase, event) {
  loads.push({ phase, at: new Date().toISOString(), event, loadavg: loadavg() });
}

const stats = (xs) => {
  const s = [...xs].sort((a, b) => a - b);
  const mid = s.length >> 1;
  const median = s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
  return { n: s.length, median, min: s[0], max: s[s.length - 1] };
};

// ---- environment ------------------------------------------------------------

const cpuModel = (readFileSync("/proc/cpuinfo", "utf8").match(/model name\s*:\s*(.*)/) ?? [])[1] ?? cpus()[0]?.model;
const env = {
  stamp,
  gitHead: run("git", ["rev-parse", "HEAD"]).stdout.trim(),
  gitDirty: run("git", ["status", "--porcelain", "--", "."]).stdout.trim() !== "",
  kernel: run("uname", ["-srm"]).stdout.trim(),
  cpu: cpuModel,
  logicalCpus: cpus().length,
  go: run("go", ["version"]).stdout.trim(),
  goEnv: run("go", ["env", "GOARCH", "GOOS", "GOAMD64"]).stdout.trim().split("\n"),
  node: run("node", ["-p", "process.version + ' v8 ' + process.versions.v8"]).stdout.trim(),
  bun: run("bun", ["-p", "Bun.version + ' webkit ' + process.versions.webkit"]).stdout.trim(),
  maxLoad: MAX_LOAD,
  samples: SAMPLES,
};
writeFileSync(join(out, "env.json"), JSON.stringify(env, null, 2) + "\n");
log(`results in ${out}`);

// ---- correctness before timing ----------------------------------------------

log("go correctness tests");
const goTests = run("go", ["test", "-count=1", "-run", "^Test", "-v", "."]);
writeFileSync(join(out, "go-tests.txt"), goTests.stdout);
const goJSON = Object.fromEntries(
  [...goTests.stdout.matchAll(/OVF_JSON (.*)$/gm)].map((m) => {
    const v = JSON.parse(m[1]);
    return [v.kind, v.value];
  }),
);
const expected = goJSON["accounting-total"];
if (!expected) throw new Error("go agreement test emitted no accounting total");

const jsChecks = {};
for (const engine of ENGINES) {
  log(`${engine} correctness checks`);
  const r = run(engine, [join(here, "js", "checks.mjs")]);
  jsChecks[engine] = JSON.parse(r.stdout);
  writeFileSync(join(out, `js-checks-${engine}.json`), JSON.stringify(jsChecks[engine], null, 2) + "\n");
  if (jsChecks[engine].accountingTotal !== expected) throw new Error(`${engine} accounting total ${jsChecks[engine].accountingTotal} != go ${expected}`);
  if (jsChecks[engine].hashPolicy.wrap.value !== goJSON["hash-policy"].wrap.value) throw new Error(`${engine} hash wrap differs from go`);
}

// ---- Go build inspection ----------------------------------------------------

log("go build inspection");
const testBinary = join(work, "ovf.test");
const build = run("go", ["test", "-c", "-o", testBinary, "-gcflags=-m", "."]);
const mLines = build.stderr.split("\n").filter((l) => l.includes("kernels.go:"));
writeFileSync(join(out, "go-gcflags-m.txt"), mLines.join("\n") + "\n");
// Receipts name source files relative to the repository, never by the
// checkout's absolute path.
const objdump = run("go", ["tool", "objdump", "-s", "ovf\\.(Accounting|BenchmarkAccounting\\.func1$)", testBinary]).stdout.replaceAll(here + "/", "benchmarks/ovf/");
writeFileSync(join(out, "go-objdump.txt"), objdump);
const symbols = {};
for (const block of objdump.split(/^TEXT /m).slice(1)) {
  const name = block.slice(0, block.indexOf("(SB)")).replace("effra.local/benchmarks/ovf.", "");
  symbols[name] = block;
}
const has = (symbol, re) => re.test(symbols[symbol] ?? "");
const inspection = {
  "wrap (inlined into BenchmarkAccounting.func1): IMULQ, no MULQ, no gopanic": has("BenchmarkAccounting.func1", /\sIMULQ\s/) && !has("BenchmarkAccounting.func1", /\sMULQ\s/) && !has("BenchmarkAccounting.func1", /gopanic/),
  "defect: bits.Mul64 MULQ, compares, gopanic": has("AccountingDefect", /\sMULQ\s/) && has("AccountingDefect", /\sCMPQ\s/) && has("AccountingDefect", /runtime\.gopanic/),
  "defect-xor: MULQ, XORQ, gopanic": has("AccountingDefectXor", /\sMULQ\s/) && has("AccountingDefectXor", /\sXORQ\s/) && has("AccountingDefectXor", /runtime\.gopanic/),
  "defect-div: IDIVQ, gopanic": has("AccountingDefectDiv", /\sIDIVQ\s/) && has("AccountingDefectDiv", /runtime\.gopanic/),
  "option: MULQ, compares": has("AccountingOption", /\sMULQ\s/) && has("AccountingOption", /\sCMPQ\s/),
  "commaok: MULQ, compares": has("AccountingCommaOK", /\sMULQ\s/) && has("AccountingCommaOK", /\sCMPQ\s/),
  "checked helpers inlined into the kernels (-gcflags=-m)": ["addDefect", "subDefect", "mulDefect", "addOption", "subOption", "mulOption", "addOK", "subOK", "mulOK"].every((f) => mLines.some((l) => l.includes(`inlining call to ${f}`))),
  "Option boxes in the loop do not escape (-gcflags=-m)": mLines.some((l) => /efOption\[int64\]\(efOptionSome\[int64\]\{\.\.\.\}\) does not escape/.test(l)),
};
writeFileSync(join(out, "go-inspection.json"), JSON.stringify(inspection, null, 2) + "\n");
for (const [check, ok] of Object.entries(inspection)) if (!ok) throw new Error(`inspection failed: ${check}`);

// ---- Go timing --------------------------------------------------------------

const benchLine = /^BenchmarkAccounting\/(\S+?)-\d+\s+(\d+)\s+([\d.]+) ns\/op\s+(\d+) B\/op\s+(\d+) allocs\/op/gm;
const parseBench = (text) => [...text.matchAll(benchLine)].map((m) => ({ variant: m[1], iterations: Number(m[2]), ns: Number(m[3]), bytes: Number(m[4]), allocs: Number(m[5]) }));

log("go -count=10");
waitForLoad("go-count10");
const count10 = run(testBinary, ["-test.run", "^$", "-test.bench", "^BenchmarkAccounting$", "-test.benchmem", "-test.count", String(SAMPLES)]).stdout;
recordLoad("go-count10", "end");
writeFileSync(join(out, "go-bench-count10.txt"), count10);

log("go interleaved");
let interleaved = "";
for (let round = 0; round < SAMPLES; round++) {
  waitForLoad(`go-interleaved-${round}`);
  for (let k = 0; k < GO_VARIANTS.length; k++) {
    const v = GO_VARIANTS[(round + k) % GO_VARIANTS.length];
    interleaved += run(testBinary, ["-test.run", "^$", "-test.bench", `^BenchmarkAccounting/${v}$`, "-test.benchmem", "-test.count", "1"]).stdout;
  }
  recordLoad(`go-interleaved-${round}`, "end");
}
writeFileSync(join(out, "go-bench-interleaved.txt"), interleaved);

// ---- JS timing --------------------------------------------------------------

log("js cold");
const cold = [];
for (let round = 0; round < SAMPLES; round++) {
  waitForLoad(`js-cold-${round}`);
  for (const engine of ENGINES) {
    for (let k = 0; k < JS_VARIANTS.length; k++) {
      const v = JS_VARIANTS[(round + k) % JS_VARIANTS.length];
      cold.push(JSON.parse(run(engine, [join(here, "js", "bench.mjs"), "cold", v, expected]).stdout));
    }
  }
  recordLoad(`js-cold-${round}`, "end");
}
writeFileSync(join(out, "js-cold.jsonl"), cold.map((s) => JSON.stringify(s)).join("\n") + "\n");

const warm = {};
for (const engine of ENGINES) {
  log(`${engine} warm`);
  waitForLoad(`js-warm-${engine}`);
  warm[engine] = JSON.parse(run(engine, [join(here, "js", "bench.mjs"), "warm", expected, String(SAMPLES)]).stdout);
  recordLoad(`js-warm-${engine}`, "end");
  writeFileSync(join(out, `js-warm-${engine}.json`), JSON.stringify(warm[engine], null, 2) + "\n");
}
writeFileSync(join(out, "loads.json"), JSON.stringify(loads, null, 2) + "\n");

// ---- summary ----------------------------------------------------------------

const fmt = (x, digits = 0) => x.toLocaleString("en-US", { maximumFractionDigits: digits, minimumFractionDigits: digits });
const ratio = (x, base) => `${fmt(x / base, 2)}x`;
const summary = { env, expected, go: {}, js: { cold: {}, warm: {} } };
const lines = [
  `# #108 checked-overflow measurement ${stamp}`,
  "",
  `Head ${env.gitHead}${env.gitDirty ? " (benchmarks/ovf dirty)" : ""}; ${env.cpu}, ${env.logicalCpus} logical CPUs; ${env.kernel}.`,
  `${env.go} (${env.goEnv.join(" ")}); node ${env.node}; bun ${env.bun}.`,
  `Accounting total on every variant and both targets: ${expected}. Samples per cell: ${SAMPLES}. Max load admitted: ${MAX_LOAD}.`,
  "",
];

for (const [label, text] of [
  ["Go, -count=10", count10],
  ["Go, interleaved (one process per sample, rotated order)", interleaved],
]) {
  const rows = parseBench(text);
  const by = Object.fromEntries(GO_VARIANTS.map((v) => [v, rows.filter((r) => r.variant === v)]));
  const base = stats(by.wrap.map((r) => r.ns)).median;
  summary.go[label] = {};
  lines.push(`## ${label}`, "", "| Variant | Median ns/op | Min | Max | Median vs wrap | B/op | allocs/op |", "| --- | ---: | ---: | ---: | ---: | ---: | ---: |");
  for (const v of GO_VARIANTS) {
    const s = stats(by[v].map((r) => r.ns));
    summary.go[label][v] = { ...s, bytes: by[v][0]?.bytes, allocs: by[v][0]?.allocs };
    lines.push(`| ${v} | ${fmt(s.median, 1)} | ${fmt(s.min, 1)} | ${fmt(s.max, 1)} | ${ratio(s.median, base)} | ${by[v][0]?.bytes} | ${by[v][0]?.allocs} |`);
  }
  lines.push("");
}

for (const engine of ENGINES) {
  const base = stats(cold.filter((s) => s.engine.startsWith(engine) && s.variant === "wrap").map((s) => s.ns)).median;
  lines.push(`## ${engine} cold (first call in a fresh process, µs)`, "", "| Variant | Median | Min | Max | Median vs wrap |", "| --- | ---: | ---: | ---: | ---: |");
  summary.js.cold[engine] = {};
  for (const v of JS_VARIANTS) {
    const s = stats(cold.filter((x) => x.engine.startsWith(engine) && x.variant === v).map((x) => x.ns / 1000));
    summary.js.cold[engine][v] = s;
    lines.push(`| ${v} | ${fmt(s.median, 1)} | ${fmt(s.min, 1)} | ${fmt(s.max, 1)} | ${ratio(s.median, base / 1000)} |`);
  }
  lines.push("");
  const w = warm[engine].nsPerCall;
  const wbase = stats(w.wrap).median;
  lines.push(`## ${engine} warm (${warm[engine].engine}, ${warm[engine].reps} calls per sample, µs per call)`, "", "| Variant | Median | Min | Max | Median vs wrap |", "| --- | ---: | ---: | ---: | ---: |");
  summary.js.warm[engine] = {};
  for (const v of JS_VARIANTS) {
    const s = stats(w[v].map((x) => x / 1000));
    summary.js.warm[engine][v] = s;
    lines.push(`| ${v} | ${fmt(s.median, 2)} | ${fmt(s.min, 2)} | ${fmt(s.max, 2)} | ${ratio(s.median, wbase / 1000)} |`);
  }
  lines.push("");
}

const starts = loads.filter((l) => l.event === "start").map((l) => Number(l.loadavg.split(" ")[0]));
const ends = loads.filter((l) => l.event === "end").map((l) => Number(l.loadavg.split(" ")[0]));
lines.push(
  "## Host load",
  "",
  `One-minute load at the start of timed phases: median ${fmt(stats(starts).median, 2)}, max ${fmt(stats(starts).max, 2)}; at their end: median ${fmt(stats(ends).median, 2)}, max ${fmt(stats(ends).max, 2)}. Total wait for admission: ${loads.reduce((t, l) => t + (l.waitedSeconds ?? 0), 0)} s. Every reading is in loads.json.`,
  "",
);
summary.loads = { starts: stats(starts), ends: stats(ends) };
writeFileSync(join(out, "summary.md"), lines.join("\n"));
writeFileSync(join(out, "summary.json"), JSON.stringify(summary, null, 2) + "\n");
log(`done: ${join(out, "summary.md")}`);
