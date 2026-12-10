Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ERGO-VERIFY-CASES-RUNS-GOLDEN-CASES-IN-ERGO (branch ember/ergo-verify-cases-runs-golden-cases-in-ergo, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/cmd/ergo/verify_cmd.ergo` (with a new `compiler/cmd/ergo/cases_cmd.ergo`) implements `ergo verify cases [TARGET] --cases DIR [--record]` in pure Ergo: parsing `--cases DIR` (exit 2 when missing or repeated, matching `cmd/ergo/verify.go:86-120`), building `TARGET` (default `.`) to a scratch executable via `RunBuild` / `exec.Runner`, loading golden cases with `cases.LoadDir(casesDir, workDir, record)`, executing each case through `exec.Runner`, judging stdout/stderr/status via `cases.Judge`, printing `FormatVerdictLine` / `VerdictFormatDiff`, and returning 0 when all cases pass and 1 on any failed case (2 on problem/flag error), proved by `law VerifyCasesJudgesStdoutStderrAndStatus` and 3 fresh-killed `^cli-verify-cases-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'VerifyCasesJudgesStdoutStderrAndStatus' -- compiler/cmd/ergo/ >/dev/null || { echo 'missing VerifyCasesJudgesStdoutStderrAndStatus in compiler/cmd/ergo/'; exit 1; }; } && { git grep -F 'compiler/cases' -- compiler/cmd/ergo/cases_cmd.ergo >/dev/null || { echo 'compiler/cmd/ergo/cases_cmd.ergo does not import compiler/cases'; exit 1; }; } && d=$(mktemp -d /tmp/gf-vcases.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])VerifyCasesJudgesStdoutStderrAndStatus\$" ./cmd/ergo' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?VerifyCasesJudgesStdoutStderrAndStatus([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `compiler/cmd/ergo/verify_cmd.ergo:91-98` (`if first == "conform" || first == "cases"`) prints `"ergo verify cases: subcommand requires the host verification harness"` and exits 2 even though `compiler/cases/runner.ergo` already implements `LoadDir`, `Judge`, `VerdictFormatDiff`, `FormatVerdictLine`, and `FormatProblems` in pure Ergo.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `cmd/ergo/verify.go:86-145` (`verifyCasesCommand`), `compiler/cases/runner.ergo:235-465` (`Judge`, `VerdictPassed`, `VerdictFormatDiff`, `FormatVerdictLine`, `FormatProblems`, `LoadDir`), and `compiler/cmd/ergo/verify_cmd.ergo:80-130`. 2. In `verify_cmd.ergo`, route `if first == "cases" { return runVerifyCases(args[1:args.Len()], workDir, environ, exe) }` (keeping `first == "conform"` as is). 3. Create `compiler/cmd/ergo/cases_cmd.ergo` importing `compiler/cases`, `exec`, `filepath`, `fs`, `fstest`, `io`, `strings`, `time`: parse `--help`/`-h`, `--cases DIR` / `--cases=DIR` (refuse missing `--cases DIR` or duplicate `--cases` with exit 2 and Go's exact error message from `cmd/ergo/verify.go:93-116`), `--record`, and optional single target package path (default `"."`); load cases via `cases.LoadDir(absCasesDir, workDir, record)` (if `problems.Len() > 0`, print `cases.FormatProblems(problems)` to stderr and return code); build the target binary via `exec.Runner` (`exe build -o <scratchBin> <target>`), run each case `c` with `c.Args`, `c.Stdin`, and `c.Env` through `exec.Runner`, judge via `cases.Judge`, print `FormatVerdictLine` (and `VerdictFormatDiff` on failure), clean up `<scratchBin>`, and return 0 if all pass else 1. 4. Add `law VerifyCasesJudgesStdoutStderrAndStatus(seed int)` over `fstest.MapFS` + `exec.Script` testing flag errors, passing golden cases, and stdout/stderr/status mismatches, and append 3 `^cli-verify-cases-` rows to `compiler/cmd/ergo/testdata/mutants.json`.

## Read first
cmd/ergo/verify.go:86-150; compiler/cases/runner.ergo:1-100, 235-470; compiler/cmd/ergo/verify_cmd.ergo:75-135.

## From the root
Shares files with: ERGO-VERIFY-HYGIENE-RUNS-THE-REPO-RULES (shares compiler/cmd/ergo/verify_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json); MUTANTS-READS-AND-MERGES-SHARED-COMMANDS (shares compiler/cmd/ergo/testdata/mutants.json); CLI-SUBCOMMANDS-AND-NB2-ACCEPT-STD-FLAG-THROUGH-STDROOT (shares compiler/cmd/ergo/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/cmd/ergo/cases_cmd.ergo, compiler/cmd/ergo/verify_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/gf-vcases-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cli-verify-cases-' compiler/cmd/ergo 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7a/NB-7b self-hosted CLI parity) and `LANG-COMPLETE-1209` `LC-NATIVE-WORKSPACE-AND-REPO-GATE` (M1/M2 `ergo verify cases` off Go).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
