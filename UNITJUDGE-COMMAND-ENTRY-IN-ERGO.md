Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# UNITJUDGE-COMMAND-ENTRY-IN-ERGO (branch ember/unitjudge-command-entry-in-ergo, base e8a5a443f191ceff6526d585721b13ef65e972cb = origin wf10/ember-unitjudge: the accepted head of UNITCHECK-ACCEPT-DIFF-AND-RECEIPT-JUDGE-ERGO-TWIN (compiler/unitjudge))

## Why
`compiler/unitjudge/run.ergo` implements `LoadUnit` (accepting both the 19/20-key string schema and the 22-key array schema of `units.json`) and `Run(args []string) int needs exec.Runner | fs.Files | fs.Writes | io.Stdout | io.Stderr` supporting `plan` (`-units`, `-id`, `-repo`, `-skip-run`), `done` (`-units`, `-id`, `-repo`, `-out`), and `accept` (`-units`, `-id`, `-repo`, `-head`, `-merge`), wired to `JudgeDiff`, `SplitTopShell`, `NoTestsRan`, and `JudgeAcceptOutput`, proved by `law UnitJudgeCommandRunsPlanDoneAndAccept`, 4 fresh-killed `^unitjudge-run-` mutant rows, and a building CLI entry `compiler/cmd/unitjudge/main.ergo` with zero `import go`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'UnitJudgeCommandRunsPlanDoneAndAccept' -- compiler/unitjudge/ >/dev/null || { echo 'missing UnitJudgeCommandRunsPlanDoneAndAccept in compiler/unitjudge/'; exit 1; }; } && { [ -f compiler/cmd/unitjudge/main.ergo ] && ! git grep -nE '^import go ' -- compiler/unitjudge/ compiler/cmd/unitjudge/; } && d=$(mktemp -d /tmp/gf-ujcmd.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])UnitJudgeCommandRunsPlanDoneAndAccept\$" ./unitjudge && ../bin/ergo build -o '"$d"'/unitjudge ./cmd/unitjudge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?UnitJudgeCommandRunsPlanDoneAndAccept([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted unitjudge head (e8a5a443f1): `git grep -n 'unitjudge' -- compiler/cmd/` -> nothing (`compiler/unitjudge` has `accept.ergo` and zero callers anywhere in `compiler/`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/unitjudge/accept.ergo` (`MatchWritableGlob`, `LinkedLags`, `JudgeDiff`, `SplitTopShell`, `NoTestsRan`, `JudgeAcceptOutput`) and `scripts/unitcheck/{main,accept,plan}.go`. 2. In `compiler/unitjudge/run.ergo`, implement `LoadUnit(jsonText string, id string) UnitSpec fails UnitLoadError` via `std/json` (`json.Codec[json.Value]`): accept both the 19/20-key Swarm-X JSON shape (`accept_cmds` `;`-joined string, `writable_paths` `,`-joined string) and the 22-key array shape (`accept_cmds: []string`, `writable_paths: []string`, `host`, `opus_grade`, `overlaps`, `frees`), checking 40-hex `base`, non-empty `writable_paths`, and `bump` vs `LinkedLags` on `writable_paths`. 3. Implement `Run(args []string) int needs exec.Runner | fs.Files | fs.Writes | io.Stdout | io.Stderr` dispatching `plan`, `done`, `accept`, and `help`/`-h`/`--help` (exit 2 on missing `-units`/`-id` or unknown command): (a) `plan` checks 40-hex `base` (`git --no-optional-locks -C <repo> cat-file -e <base>^{commit}`), `sh -n` on `done_cmd` and each `accept_cmds` segment, `| tail` / pinned-count refusals, `bump` required when any `writable_paths` entry satisfies `LinkedLags`, and when `-skip-run` is false runs `done_cmd` expecting non-zero exit; (b) `done` runs `sh -c <done_cmd>` in `<repo>`, optionally writes `-out FILE`, and returns its exit code; (c) `accept` requires 40-hex `-head`, reads `git --no-optional-locks -C <repo> diff --name-only <base>..<head>` and `diff <base>..<head>`, calls `JudgeDiff`, runs `done_cmd` (checking exit 0 and `!NoTestsRan`), runs each `accept_cmds` segment through `JudgeAcceptOutput`, prints `accept: OK <ID>` (exit 0) or `accept: BLOCKED <ID> ...` (exit 1). 4. Add `law UnitJudgeCommandRunsPlanDoneAndAccept(seed uint64)` over `fstest.MapFS` + `exec.Script` testing both JSON schemas, `plan -skip-run`, `done`, and `accept` OK vs BLOCKED. 5. Create `compiler/cmd/unitjudge/main.ergo` (binding `os.Process`, `exec.Runner`, `fs.Files`, `fs.Writes`, `io.Stdout`, `io.Stderr`, exiting via `os.ParseCode` -> `os.Exit` with zero `import go`) and append 4 `^unitjudge-run-` rows to `compiler/unitjudge/testdata/mutants.json`.

## Read first
compiler/unitjudge/accept.ergo:1-437; scripts/unitcheck/main.go:1-95; scripts/unitcheck/accept.go:1-160; scripts/unitcheck/plan.go:1-260; compiler/cmd/ergo/main.ergo:18-38.

## Writable
compiler/unitjudge/run.ergo, compiler/unitjudge/testdata/mutants.json, compiler/cmd/unitjudge/main.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./unitjudge && ../bin/ergo lint ./cmd/unitjudge && ../bin/ergo fmt --check ./unitjudge ./cmd/unitjudge'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./unitjudge'`
3. `go run ./scripts/mutants -check-apply compiler/unitjudge`
4. `m=$(mktemp /tmp/gf-ujcmd-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^unitjudge-run-' compiler/unitjudge 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools under scripts/) and wf10 state.md 2026-12-10T15:06:08Z (`compiler/unitjudge` caller owed in Planner B's slice).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
