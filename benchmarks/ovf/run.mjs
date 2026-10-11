// One command reproduces the #108 measurement:
//
//   node benchmarks/ovf/run.mjs
//
// It runs the correctness checks and the mutation controls first
// (agreement, overflow controls, hash policy, cross-target equality), then
// inspects the Go build (-gcflags=-m and the disassembly) to prove the checks
// survived, then times the Go and JS variants.
//
// Load rule: nothing is timed while the one-minute load average is above
// OVF_MAX_LOAD (default 4). Each timed phase waits for admission, and a
// sampler reads /proc/loadavg every second while it runs. A phase whose
// start, end or any reading exceeds the limit is rejected: its samples go to
// rejected.jsonl and the phase is retaken. Waiting and rejected attempts
// share one budget, OVF_LOAD_WAIT_MINUTES (default 120); when it runs out the
// runner records every attempt, writes ABANDONED, and exits 3.
//
// Output: benchmarks/ovf/results/<UTC stamp>/ with raw accepted samples,
// rejected.jsonl, the checks, the inspection receipts, loads.json, env.json
// and summary.md.
import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { cpus, tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const MAX_LOAD = Number(process.env.OVF_MAX_LOAD ?? 4);
const BUDGET_MS = Number(process.env.OVF_LOAD_WAIT_MINUTES ?? 120) * 60_000;
const SAMPLES = Number(process.env.OVF_SAMPLES ?? 10);
const GO_VARIANTS = ["wrap", "defect", "option", "commaok", "defect-xor", "defect-div"];
const JS_VARIANTS = ["wrap", "defect", "option", "defect-range"];
const ENGINES = ["node", "bun"];

const stamp = new Date().toISOString().replace(/[-:]/g, "").replace(/\..*/, "Z");
const out = process.env.OVF_OUT ?? join(here, "results", stamp);
mkdirSync(out, { recursive: true });
const work = mkdtempSync(join(tmpdir(), "ovf-"));
const loads = [];
const rejected = [];
let spentMs = 0;

class Abandoned extends Error {}

function log(message) {
  console.error(`[ovf ${new Date().toISOString()}] ${message}`);
}

function run(cmd, args, { cwd = here } = {}) {
  const r = spawnSync(cmd, args, { cwd, encoding: "utf8", maxBuffer: 256 << 20, env: { ...process.env, GOWORK: "off" } });
  if (r.error) throw r.error;
  if (r.status !== 0) throw new Error(`${cmd} ${args.join(" ")} exited ${r.status}\n${r.stdout}\n${r.stderr}`);
  return r;
}

// runAsync lets the load sampler keep reading while a timed child runs.
function runAsync(cmd, args, { cwd = here } = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(cmd, args, { cwd, env: { ...process.env, GOWORK: "off" } });
    let stdout = "";
    let stderr = "";
    child.stdout.on("data", (d) => (stdout += d));
    child.stderr.on("data", (d) => (stderr += d));
    child.on("error", reject);
    child.on("close", (status) => (status === 0 ? resolve(stdout) : reject(new Error(`${cmd} ${args.join(" ")} exited ${status}\n${stdout}\n${stderr}`))));
  });
}

const loadavg = () => readFileSync("/proc/loadavg", "utf8").trim();
const one = (raw) => Number(raw.split(" ")[0]);
const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function persistLoads() {
  writeFileSync(join(out, "loads.json"), JSON.stringify(loads, null, 2) + "\n");
  writeFileSync(join(out, "rejected.jsonl"), rejected.map((r) => JSON.stringify(r)).join("\n") + (rejected.length ? "\n" : ""));
}

function charge(ms, phase) {
  spentMs += ms;
  if (spentMs > BUDGET_MS) {
    loads.push({ phase, at: new Date().toISOString(), event: "abandoned", loadavg: loadavg(), spentSeconds: Math.round(spentMs / 1000) });
    persistLoads();
    throw new Abandoned(`load budget of ${BUDGET_MS / 60_000} minutes spent before ${phase} was accepted`);
  }
}

async function waitForAdmission(phase) {
  let waited = 0;
  for (;;) {
    const raw = loadavg();
    if (one(raw) <= MAX_LOAD) return { raw, waited };
    if (waited % 60_000 === 0) {
      // One admission reading a minute is kept, so an abandoned run still
      // records the load it waited through.
      loads.push({ phase, at: new Date().toISOString(), event: "waiting", loadavg: raw });
      persistLoads();
    }
    if (waited % 300_000 === 0) log(`waiting before ${phase}: loadavg ${raw}`);
    await sleep(5_000);
    waited += 5_000;
    charge(5_000, phase);
  }
}

// timedPhase runs body until one attempt sees the one-minute load at or
// below MAX_LOAD from start to end. Rejected attempts are kept, not dropped.
async function timedPhase(phase, body) {
  for (let attempt = 1; ; attempt++) {
    const { raw: start, waited } = await waitForAdmission(phase);
    const readings = [start];
    const sampler = setInterval(() => readings.push(loadavg()), 1_000);
    const t0 = Date.now();
    let data;
    try {
      data = await body();
    } finally {
      clearInterval(sampler);
    }
    const end = loadavg();
    readings.push(end);
    const max = Math.max(...readings.map(one));
    const entry = { phase, attempt, at: new Date(t0).toISOString(), seconds: (Date.now() - t0) / 1000, waitedSeconds: waited / 1000, start, end, maxOneMinute: max, readings: readings.length };
    if (max <= MAX_LOAD) {
      loads.push({ ...entry, event: "accepted" });
      persistLoads();
      return data;
    }
    loads.push({ ...entry, event: "rejected" });
    rejected.push({ ...entry, loads: readings, data });
    persistLoads();
    log(`rejected ${phase} attempt ${attempt}: load reached ${max}`);
    charge(Date.now() - t0, phase);
  }
}

const stats = (xs) => {
  const s = [...xs].sort((a, b) => a - b);
  const mid = s.length >> 1;
  const median = s.length % 2 ? s[mid] : (s[mid - 1] + s[mid]) / 2;
  return { n: s.length, median, min: s[0], max: s[s.length - 1] };
};

async function main() {
  // ---- environment ----------------------------------------------------------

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
    loadBudgetMinutes: BUDGET_MS / 60_000,
    samples: SAMPLES,
  };
  writeFileSync(join(out, "env.json"), JSON.stringify(env, null, 2) + "\n");
  log(`results in ${out}`);

  // ---- correctness before timing --------------------------------------------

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

  for (const engine of ENGINES) {
    log(`${engine} correctness checks`);
    const checks = JSON.parse(run(engine, [join(here, "js", "checks.mjs")]).stdout);
    writeFileSync(join(out, `js-checks-${engine}.json`), JSON.stringify(checks, null, 2) + "\n");
    if (checks.accountingTotal !== expected) throw new Error(`${engine} accounting total ${checks.accountingTotal} != go ${expected}`);
    if (checks.hashPolicy.wrap.value !== goJSON["hash-policy"].wrap.value) throw new Error(`${engine} hash wrap differs from go`);
  }

  log("mutation controls");
  writeFileSync(join(out, "mutants.txt"), run("node", [join(here, "mutants.mjs")]).stdout);

  // ---- Go build inspection --------------------------------------------------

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

  // ---- Go timing ------------------------------------------------------------

  const benchLine = /^BenchmarkAccounting\/(\S+?)-\d+\s+(\d+)\s+([\d.]+) ns\/op\s+(\d+) B\/op\s+(\d+) allocs\/op/gm;
  const parseBench = (text) => [...text.matchAll(benchLine)].map((m) => ({ variant: m[1], iterations: Number(m[2]), ns: Number(m[3]), bytes: Number(m[4]), allocs: Number(m[5]) }));

  log("go -count=10");
  const count10 = await timedPhase("go-count10", () => runAsync(testBinary, ["-test.run", "^$", "-test.bench", "^BenchmarkAccounting$", "-test.benchmem", "-test.count", String(SAMPLES)]));
  writeFileSync(join(out, "go-bench-count10.txt"), count10);

  log("go interleaved");
  const goRounds = [];
  for (let round = 0; round < SAMPLES; round++) {
    goRounds.push(
      await timedPhase(`go-interleaved-${round}`, async () => {
        let text = "";
        for (let k = 0; k < GO_VARIANTS.length; k++) {
          const v = GO_VARIANTS[(round + k) % GO_VARIANTS.length];
          text += await runAsync(testBinary, ["-test.run", "^$", "-test.bench", `^BenchmarkAccounting/${v}$`, "-test.benchmem", "-test.count", "1"]);
        }
        return text;
      }),
    );
  }
  writeFileSync(join(out, "go-bench-interleaved.txt"), goRounds.join(""));

  // ---- JS timing ------------------------------------------------------------

  log("js cold");
  const cold = [];
  for (let round = 0; round < SAMPLES; round++) {
    const samples = await timedPhase(`js-cold-${round}`, async () => {
      const got = [];
      for (const engine of ENGINES) {
        for (let k = 0; k < JS_VARIANTS.length; k++) {
          const v = JS_VARIANTS[(round + k) % JS_VARIANTS.length];
          got.push({ round, ...JSON.parse(await runAsync(engine, [join(here, "js", "bench.mjs"), "cold", v, expected])) });
        }
      }
      return got;
    });
    cold.push(...samples);
  }
  writeFileSync(join(out, "js-cold.jsonl"), cold.map((s) => JSON.stringify(s)).join("\n") + "\n");

  const warm = {};
  for (const engine of ENGINES) {
    log(`${engine} warm`);
    warm[engine] = JSON.parse(await timedPhase(`js-warm-${engine}`, () => runAsync(engine, [join(here, "js", "bench.mjs"), "warm", expected, String(SAMPLES)])));
    writeFileSync(join(out, `js-warm-${engine}.json`), JSON.stringify(warm[engine], null, 2) + "\n");
  }
  persistLoads();

  // ---- summary --------------------------------------------------------------
  // "vs wrap" is the ratio of medians. "Paired" ratios divide each sample by
  // the wrap sample taken in the same round (same -count iteration, same
  // interleaved round, same warm sample, same cold round): they cancel slow
  // drift in the host and are the noise-robust statement.

  const fmt = (x, digits = 0) => x.toLocaleString("en-US", { maximumFractionDigits: digits, minimumFractionDigits: digits });
  const paired = (xs, base) => stats(xs.map((x, i) => x / base[i]));
  const pairedText = (p) => `${fmt(p.median, 2)} (${fmt(p.min, 2)}–${fmt(p.max, 2)})`;
  const summary = { env, expected, go: {}, js: { cold: {}, warm: {} } };
  const lines = [
    `# #108 checked-overflow measurement ${stamp}`,
    "",
    `Head ${env.gitHead}${env.gitDirty ? " (benchmarks/ovf dirty)" : ""}; ${env.cpu}, ${env.logicalCpus} logical CPUs; ${env.kernel}.`,
    `${env.go} (${env.goEnv.join(" ")}); node ${env.node}; bun ${env.bun}.`,
    `Accounting total on every variant and both targets: ${expected}. Samples per cell: ${SAMPLES}. Max load admitted: ${MAX_LOAD}, enforced from start to end of every timed phase.`,
    "",
  ];

  for (const [label, text] of [
    ["Go, -count=10", count10],
    ["Go, interleaved (one process per sample, rotated order)", goRounds.join("")],
  ]) {
    const rows = parseBench(text);
    const by = Object.fromEntries(GO_VARIANTS.map((v) => [v, rows.filter((r) => r.variant === v)]));
    const wrapNs = by.wrap.map((r) => r.ns);
    const base = stats(wrapNs).median;
    summary.go[label] = {};
    lines.push(`## ${label}`, "", "| Variant | Median ns/op | Min | Max | Median vs wrap | Paired vs wrap, median (min–max) | B/op | allocs/op |", "| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |");
    for (const v of GO_VARIANTS) {
      const ns = by[v].map((r) => r.ns);
      const s = stats(ns);
      const p = paired(ns, wrapNs);
      summary.go[label][v] = { ...s, paired: p, bytes: by[v][0]?.bytes, allocs: by[v][0]?.allocs };
      lines.push(`| ${v} | ${fmt(s.median, 1)} | ${fmt(s.min, 1)} | ${fmt(s.max, 1)} | ${fmt(s.median / base, 2)}x | ${pairedText(p)} | ${by[v][0]?.bytes} | ${by[v][0]?.allocs} |`);
    }
    lines.push("");
  }

  for (const engine of ENGINES) {
    const coldOf = (v) =>
      cold
        .filter((x) => x.engine.startsWith(engine) && x.variant === v)
        .sort((a, b) => a.round - b.round)
        .map((x) => x.ns / 1000);
    const coldWrap = coldOf("wrap");
    lines.push(`## ${engine} cold (first call in a fresh process, µs)`, "", "| Variant | Median | Min | Max | Median vs wrap | Paired vs wrap, median (min–max) |", "| --- | ---: | ---: | ---: | ---: | ---: |");
    summary.js.cold[engine] = {};
    for (const v of JS_VARIANTS) {
      const xs = coldOf(v);
      const s = stats(xs);
      const p = paired(xs, coldWrap);
      summary.js.cold[engine][v] = { ...s, paired: p };
      lines.push(`| ${v} | ${fmt(s.median, 1)} | ${fmt(s.min, 1)} | ${fmt(s.max, 1)} | ${fmt(s.median / stats(coldWrap).median, 2)}x | ${pairedText(p)} |`);
    }
    lines.push("");
    const w = warm[engine].nsPerCall;
    lines.push(`## ${engine} warm (${warm[engine].engine}, ${warm[engine].reps} calls per sample, µs per call)`, "", "| Variant | Median | Min | Max | Median vs wrap | Paired vs wrap, median (min–max) |", "| --- | ---: | ---: | ---: | ---: | ---: |");
    summary.js.warm[engine] = {};
    for (const v of JS_VARIANTS) {
      const s = stats(w[v].map((x) => x / 1000));
      const p = paired(w[v], w.wrap);
      summary.js.warm[engine][v] = { ...s, paired: p };
      lines.push(`| ${v} | ${fmt(s.median, 2)} | ${fmt(s.min, 2)} | ${fmt(s.max, 2)} | ${fmt(s.median / (stats(w.wrap).median / 1000), 2)}x | ${pairedText(p)} |`);
    }
    lines.push("");
  }

  const accepted = loads.filter((l) => l.event === "accepted");
  const maxes = accepted.map((l) => l.maxOneMinute);
  lines.push(
    "## Host load",
    "",
    `${accepted.length} timed phases accepted; ${rejected.length} attempts rejected for exceeding load ${MAX_LOAD} and retaken (their samples are in rejected.jsonl). Highest one-minute load read during any accepted phase: ${fmt(Math.max(...maxes), 2)} (median of per-phase maxima ${fmt(stats(maxes).median, 2)}). Load budget spent on waiting and rejected attempts: ${Math.round(spentMs / 1000)} s. Every reading summary is in loads.json.`,
    "",
  );
  summary.loads = { accepted: accepted.length, rejected: rejected.length, maxima: stats(maxes), spentSeconds: Math.round(spentMs / 1000) };
  writeFileSync(join(out, "summary.md"), lines.join("\n"));
  writeFileSync(join(out, "summary.json"), JSON.stringify(summary, null, 2) + "\n");
  log(`done: ${join(out, "summary.md")}`);
}

try {
  await main();
} catch (error) {
  if (error instanceof Abandoned) {
    writeFileSync(join(out, "ABANDONED"), `${error.message}\n`);
    log(error.message);
    process.exitCode = 3;
  } else {
    throw error;
  }
} finally {
  rmSync(work, { recursive: true, force: true });
}
