// Mutation controls for the #108 checks: each mutant weakens one overflow
// check in a scratch copy of the module, and the correctness suite must fail.
//
//   node benchmarks/ovf/mutants.mjs
//
// Prints one line per mutant and exits 1 if any mutant survives.
import { spawnSync } from "node:child_process";
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));

const mutants = [
  {
    name: "go: signed mul high-word check weakened to `shi != 0 && shi != -1`",
    file: "kernels.go",
    from: "return int64(lo), shi != int64(lo)>>63",
    to: "return int64(lo), shi != 0 && shi != -1",
    run: ["go", ["test", "-count=1", "-run", "^Test", "."]],
  },
  {
    name: "go: addOverflows drops the negative-side compare",
    file: "kernels.go",
    from: "return (b > 0 && a > math.MaxInt64-b) || (b < 0 && a < math.MinInt64-b)",
    to: "return (b > 0 && a > math.MaxInt64-b)",
    run: ["go", ["test", "-count=1", "-run", "^Test", "."]],
  },
  {
    name: "js: checked ops return r without the asIntN comparison",
    file: "js/kernels.mjs",
    from: "  return r === BigInt.asIntN(64, r) ? r : overflow();",
    to: "  return r;",
    all: true,
    run: ["node", ["js/checks.mjs"]],
  },
];

let survived = 0;
for (const m of mutants) {
  const dir = mkdtempSync(join(tmpdir(), "ovf-mutant-"));
  try {
    for (const f of ["go.mod", "kernels.go", "kernels_test.go", "js"]) cpSync(join(here, f), join(dir, f), { recursive: true });
    const path = join(dir, m.file);
    const source = readFileSync(path, "utf8");
    if (!source.includes(m.from)) throw new Error(`mutant "${m.name}": pattern not found; the mutant no longer applies`);
    writeFileSync(path, m.all ? source.replaceAll(m.from, m.to) : source.replace(m.from, m.to));
    const r = spawnSync(m.run[0], m.run[1], { cwd: dir, encoding: "utf8", env: { ...process.env, GOWORK: "off" } });
    const killed = r.status !== 0;
    if (!killed) survived++;
    let firstFailure = (r.stdout + r.stderr).split("\n").find((l) => /kernels_test\.go:\d+/.test(l)) ?? "";
    try {
      const report = JSON.parse(r.stdout);
      firstFailure = `${report.failures.length}+ failures, first: ${report.failures[0]}`;
    } catch {}
    console.log(`${killed ? "killed  " : "SURVIVED"} ${m.name}${firstFailure ? ` :: ${firstFailure.trim().slice(0, 160)}` : ""}`);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
process.exit(survived === 0 ? 0 : 1);
