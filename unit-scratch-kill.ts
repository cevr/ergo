import { readFileSync, writeFileSync } from "node:fs";
import { execSync, spawnSync } from "node:child_process";
const rows = JSON.parse(readFileSync("compiler/nativert/testdata/mutants.json", "utf8"));
const list = (Array.isArray(rows) ? rows : rows.mutants).filter((r: any) => r.origin?.includes("NATIVERT-TASK-FIBER-WORD-HOLDS"));
const srcs = readFileSync("compiler/nativert/Makefile", "utf8").match(/^TASK_SRCS = (.*)$/m)![1];
for (const r of list) {
  const orig = readFileSync(r.file, "utf8");
  const n = orig.split(r.from).length - 1;
  if (n !== 1) { console.log(r.name, "applies", n); continue; }
  writeFileSync(r.file, orig.replace(r.from, r.to));
  try {
    execSync("cd compiler/nativert && cc -std=c11 -Wall -Wextra -Werror -O2 -fno-omit-frame-pointer -std=gnu11 -fsanitize=thread -DERGO_WANT_TSAN -g -pthread " + srcs + " ergo_task_alarms_test.c -o /tmp/mut_bin", { stdio: "inherit" });
  } finally { writeFileSync(r.file, orig); }
  let killed = 0;
  for (let i = 0; i < 20; i++) {
    const p = spawnSync("timeout", ["300", "/tmp/mut_bin", "-j"], { env: { ...process.env, TSAN_OPTIONS: "halt_on_error=1" }, encoding: "utf8" });
    if (p.status !== 0) killed++;
  }
  console.log("KILL", r.name, killed, "of 20");
}
