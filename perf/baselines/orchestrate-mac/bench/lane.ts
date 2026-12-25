// lane.ts WORK REPO...: what one lane and one verify wait on besides the binary, step by step, on a scratch copy of a work
// base (cp -c -R), its origin a local bare clone (no network, so a real fetch costs its round trips more) and work's own
// records under WORK/home. No real base, workspace or record is written.
import {appendFileSync, existsSync, mkdirSync, rmSync, writeFileSync} from "node:fs"
const [work = "", ...repos] = process.argv.slice(2)
const N = Number(process.env.ORCH_LANES ?? 5)
const env = {...process.env, HOME: work + "/home", // work keeps its records under the home folder
  GIT_AUTHOR_NAME: "bench", GIT_AUTHOR_EMAIL: "bench@localhost", GIT_COMMITTER_NAME: "bench", GIT_COMMITTER_EMAIL: "bench@localhost", GIT_OPTIONAL_LOCKS: "0", GIT_TERMINAL_PROMPT: "0"}
const median = (xs: number[]) => [...xs].sort((a, b) => a - b)[Math.floor(xs.length / 2)]!
mkdirSync(work + "/results", {recursive: true}); mkdirSync(work + "/home", {recursive: true})
if (Bun.spawnSync(["work", "bases", "-json"], {env}).stdout.toString().trim() !== "[]") throw new Error("work still reads the host's bases, or WORK/home was used before")
const run = (cwd: string, ...cmd: string[]) => { const t = performance.now(); const p = Bun.spawnSync(cmd, {cwd, env, stdout: "pipe", stderr: "pipe"}); return {ms: performance.now() - t, ok: p.exitCode === 0, out: p.stdout.toString().trim(), err: p.stderr.toString().trim()} }
for (const repo of repos) {
  const name = repo.split("/").pop()!, home = work + "/bases", base = home + "/" + name, bare = home + "/" + name + ".git"
  mkdirSync(home, {recursive: true}); rmSync(base, {recursive: true, force: true}); rmSync(bare, {recursive: true, force: true})
  const got = new Map<string, number[]>(); const bad = new Map<string, string>()
  const step = (key: string, cwd: string, ...cmd: string[]) => { const r = run(cwd, ...cmd); if (!got.has(key)) got.set(key, []); got.get(key)!.push(r.ms); if (!r.ok) bad.set(key, r.err.slice(0, 160)); return r }
  const files = Number(run("/", "sh", "-c", 'find "$0" | wc -l', repo).out)
  step("setup: cp -c -R of the base", "/", "cp", "-c", "-R", repo, base)
  run(base, "git", "worktree", "prune"); run("/", "git", "clone", "-q", "--bare", "--local", base, bare)
  run(base, "git", "remote", "set-url", "origin", bare); run(base, "git", "fetch", "-q", "origin")
  const head = run(base, "git", "rev-parse", "HEAD").out; run(base, "git", "update-ref", "refs/remotes/origin/HEAD", head)
  run(base, "work", "init"); const hook = run(base, "work", "trust")
  // An older origin/HEAD's child: the unit's head a verify merges.
  for (let i = 0; i < N; i++) {
    const lane = "bench-" + i
    step("list: work bases", base, "work", "bases", "-json"); step("list: work list", base, "work", "list", "-json")
    for (const c of [["rev-parse", "--show-toplevel"], ["rev-parse", "--verify", "refs/heads/" + lane]]) run(base, "git", ...c)
    const made = step("create: work new (clone, its git steps, hook)", base, "work", "new", "-json", "-branch", lane, lane)
    let path = ""; try { path = JSON.parse(made.out).path } catch {}
    if (path === "" || !path.startsWith(work.replace(/^\/private/, "")) && !path.startsWith(work) && !path.startsWith("/private" + work)) { bad.set("create", "no path in the scratch dir"); break }
    if (existsSync(path + "/scripts/postcreate.ts")) step("  of it, the postcreate hook alone (again)", path, "bun", "scripts/postcreate.ts")
    step("create: git reset --hard", path, "git", "reset", "--quiet", "--hard", "HEAD")
    step("create: inspect, git status + ls-files", path, "git", "status", "--porcelain"); step("create: inspect, git status + ls-files (2)", path, "git", "ls-files", "-z", "--others", "--exclude-standard")
    step("base sync: git fetch (local origin)", base, "git", "fetch", "--quiet", "--no-tags", "origin")
    step("base sync: git merge --ff-only", path, "git", "merge", "--ff-only", "-q", "origin/HEAD")
    writeFileSync(path + "/bench-unit.txt", lane); run(path, "git", "add", "bench-unit.txt"); run(path, "git", "-c", "commit.gpgsign=false", "commit", "--no-verify", "-qm", "test: bench"); const unit = run(path, "git", "rev-parse", "HEAD").out
    // A verify of that unit: its own workspace, the unit's head merged in.
    const v = step("verify: work new", base, "work", "new", "-json", "-branch", "verify-" + lane, "verify-" + lane); let vp = ""; try { vp = JSON.parse(v.out).path } catch {}
    if (vp !== "") { step("verify: git reset --hard", vp, "git", "reset", "--quiet", "--hard", "HEAD"); step("verify: git fetch the unit's lane", vp, "git", "fetch", "-q", path, unit); step("verify: git merge the unit", vp, "git", "-c", "commit.gpgsign=false", "merge", "--no-ff", "--no-verify", "-q", "-m", "test: bench", unit) }
    const bareClone = work + "/bases/plain"; rmSync(bareClone, {recursive: true, force: true}); step("floor: cp -c -R alone", "/", "cp", "-c", "-R", base, bareClone); step("  its removal", "/", "rm", "-rf", bareClone)
  }
  for (const [key, xs] of got) { const row = {repo: name, files, step: key, n: xs.length, wall_ms: Math.round(median(xs) * 10) / 10, max_ms: Math.round(Math.max(...xs) * 10) / 10, ...(bad.has(key) ? {failed: bad.get(key)} : {})}; appendFileSync(work + "/results/lane.jsonl", JSON.stringify(row) + "\n"); console.log("lane", JSON.stringify(row)) }
  for (const [k, v] of bad) if (!got.has(k)) console.log("lane failed", k, v)
  if (!hook.ok) console.log("lane: work trust failed:", hook.err.slice(0, 200))
}
rmSync(work + "/bases", {recursive: true, force: true}); rmSync(work + "/home", {recursive: true, force: true})
