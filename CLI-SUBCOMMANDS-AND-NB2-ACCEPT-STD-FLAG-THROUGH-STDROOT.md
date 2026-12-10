Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CLI-SUBCOMMANDS-AND-NB2-ACCEPT-STD-FLAG-THROUGH-STDROOT (branch ember/cli-subcommands-and-nb2-accept-std-flag-through-stdroot, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`compiler/cmd/ergo/dispatch.ergo` (`UnifiedOptions` and `ParseUnifiedOptions`) parses `--std DIR` / `--std=DIR`, forwarding `StdDir` through `build_cmd.ergo`, `test_cmd.ergo`, `lint_cmd.ergo`, and `mutants_cmd.ergo` into `stdroot.Find(opts.StdDir, ...)` (replacing hardcoded `""` first arguments), `stdroot.Missing` in `compiler/cmd/ergo/stdroot/stdroot.ergo:95` drops the `(ergo check)` parenthetical restriction, and `compiler/cmd/ergo-nb2/main.ergo` accepts `--std DIR` / `-std DIR`, proved by `law UnifiedSubcommandsHonorStdFlagAndInstalledLayout` and 3 fresh-killed `^cli-std-flag-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'UnifiedSubcommandsHonorStdFlagAndInstalledLayout' -- compiler/cmd/ergo/ >/dev/null || { echo 'missing UnifiedSubcommandsHonorStdFlagAndInstalledLayout in compiler/cmd/ergo/'; exit 1; }; } && { ! git grep -F 'pass --std DIR (ergo check)' -- compiler/cmd/ergo/stdroot/stdroot.ergo >/dev/null || { echo 'stdroot.Missing still restricts --std to ergo check'; exit 1; }; } && d=$(mktemp -d /tmp/gf-stdfl.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])UnifiedSubcommandsHonorStdFlagAndInstalledLayout\$" ./cmd/ergo && ../bin/ergo test --fresh -j 2 ./cmd/ergo-nb2' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?UnifiedSubcommandsHonorStdFlagAndInstalledLayout([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `git grep -n 'stdroot.Find(""' -- compiler/cmd/` -> `compiler/cmd/ergo-nb2/main.ergo:149`, `compiler/cmd/ergo/build_cmd.ergo:255,492,718`, `compiler/cmd/ergo/lint_cmd.ergo:563`, `compiler/cmd/ergo/mutants_cmd.ergo:167` all hardcode `flag = ""` and `ParseUnifiedOptions` rejects `--std` across `build`, `run`, `test`, `lint`, and `mutants` (`stdroot.ergo:95` even says `pass --std DIR (ergo check)`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/cmd/ergo/stdroot/stdroot.ergo:1-97`, `compiler/cmd/ergo/check_cmd.ergo:295-415`, `compiler/cmd/ergo/dispatch.ergo:20-210`, `build_cmd.ergo:245-265, 485-500, 710-725`, `lint_cmd.ergo:555-575`, `mutants_cmd.ergo:160-175`, `test_cmd.ergo`, and `compiler/cmd/ergo-nb2/main.ergo:65-225`. 2. Add `StdDir string` to `UnifiedOptions` and parse `--std DIR` and `--std=DIR` in `ParseUnifiedOptions` (exit 2 on missing value); thread `StdDir` into `BuildOptions`, `LintOptions`, `TestOptions`, and `MutantsOptions` and pass it as argument 1 of `stdroot.Find(opts.StdDir, ...)` (also passing `self.Exe` in `build_cmd.ergo:718` instead of `""` so native `ergo build` outside the repo finds `<exe>/../share/ergo/std`!). 3. Update `stdroot.Missing` at `stdroot.ergo:95` from `pass --std DIR (ergo check)` to `pass --std DIR`. 4. In `compiler/cmd/ergo-nb2/main.ergo`, strip `--std DIR` / `-std DIR` / `--std=DIR` into `Home.StdFlag` and pass it to `stdroot.Find(home.StdFlag, home.Env, home.Exe, root, workDir)`. 5. Add `law UnifiedSubcommandsHonorStdFlagAndInstalledLayout(cmdIdx int, mode int)` in `dispatch.ergo` testing `check`, `build`, `lint`, and `test` over `fstest.MapFS` when `std` lives only at `/custom/std` (`--std /custom/std`) or `/opt/ergo/share/ergo/std` (`Exe: "/opt/ergo/bin/ergo"`), plus a `--std` test in `compiler/cmd/ergo-nb2/main_test.ergo` and 3 `^cli-std-flag-` rows in `compiler/cmd/ergo/testdata/mutants.json`.

## Read first
compiler/cmd/ergo/stdroot/stdroot.ergo:1-97; compiler/cmd/ergo/check_cmd.ergo:295-415; compiler/cmd/ergo/dispatch.ergo:20-220; compiler/cmd/ergo/build_cmd.ergo:245-265, 485-505, 710-725; compiler/cmd/ergo-nb2/main.ergo:65-230.

## From the root
Shares files with: ERGO-VERIFY-HYGIENE-RUNS-THE-REPO-RULES (shares compiler/cmd/ergo/testdata/mutants.json); MUTANTS-READS-AND-MERGES-SHARED-COMMANDS (shares compiler/cmd/ergo/mutants_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json); MUTANTS-LEDGER-SCHEMA-MATCHES-SCRIPTS-MUTANTS (shares compiler/cmd/ergo/mutants_cmd.ergo); ERGO-NB2-TEST-RUNS-NATIVE-TESTS-AND-LAWS (shares compiler/cmd/ergo-nb2/main.ergo, compiler/cmd/ergo-nb2/main_test.ergo); ERGO-VERIFY-CASES-RUNS-GOLDEN-CASES-IN-ERGO (shares compiler/cmd/ergo/testdata/mutants.json); NB2-STAGE2-SELF-BUILD-FIXPOINT-SCRIPT-AND-CHECK (shares compiler/cmd/ergo-nb2. Keep to your ranges; move and reformat nothing.

## Writable
compiler/cmd/ergo/dispatch.ergo, compiler/cmd/ergo/build_cmd.ergo, compiler/cmd/ergo/test_cmd.ergo, compiler/cmd/ergo/lint_cmd.ergo, compiler/cmd/ergo/mutants_cmd.ergo, compiler/cmd/ergo/stdroot/stdroot.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/cmd/ergo-nb2/main.ergo, compiler/cmd/ergo-nb2/main_test.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo lint ./cmd/ergo/stdroot && ../bin/ergo lint ./cmd/ergo-nb2 && ../bin/ergo fmt --check ./cmd/ergo ./cmd/ergo/stdroot ./cmd/ergo-nb2'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo ./cmd/ergo/stdroot ./cmd/ergo-nb2'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/gf-stdfl-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cli-std-flag-' compiler/cmd/ergo 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7a/NB-7b Go-free installed binary layout) and `LANG-COMPLETE-1209` `LC-STD-INSTALLED-RESOLVE` (M1 installed std).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
