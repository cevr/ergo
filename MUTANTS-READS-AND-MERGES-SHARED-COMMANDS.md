Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MUTANTS-READS-AND-MERGES-SHARED-COMMANDS (branch ember/mutants-reads-and-merges-shared-commands, base 3e3687a84767483f86da144cf756bcf3fd674a3b = origin wf10/ember-mutants-shared-cmds: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`compiler/cmd/ergo/mutants_cmd.ergo` calls `mutants.ParseSharedCommands` on `<repoRoot>/scripts/mutants/commands.json` when present at or above `workDir` / `store.Root` and `mutants.MergeSharedCommands(ledger, shared)` on every parsed package `testdata/mutants.json` (failing exit 2 naming the file when `commands.json` is malformed or a package ledger redeclares a shared command, matching `scripts/mutants/ledger.go:140-215`), proved by `law MutantsCmdLoadsAndMergesSharedCommands` and 3 fresh-killed `^cli-mutants-shared-cmds-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'MutantsCmdLoadsAndMergesSharedCommands' -- compiler/cmd/ergo/ >/dev/null || { echo 'missing MutantsCmdLoadsAndMergesSharedCommands in compiler/cmd/ergo/'; exit 1; }; } && { git grep -F 'mutants.MergeSharedCommands' -- compiler/cmd/ergo/mutants_cmd.ergo >/dev/null || { echo 'mutants_cmd.ergo does not call mutants.MergeSharedCommands'; exit 1; }; } && d=$(mktemp -d /tmp/gf-mshc.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])MutantsCmdLoadsAndMergesSharedCommands\$" ./cmd/ergo' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?MutantsCmdLoadsAndMergesSharedCommands([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted mutants head (3e3687a847): `git grep -n 'ParseSharedCommands\|MergeSharedCommands' -- compiler/cmd/` -> nothing (`compiler/mutants/shared_cmds.ergo` has `ParseSharedCommands`, `MergeSharedCommands`, and `StripSharedCommands` with zero callers in `compiler/cmd/ergo/mutants_cmd.ergo`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/mutants/shared_cmds.ergo:1-100` (`ParseSharedCommands`, `MergeSharedCommands`), `compiler/cmd/ergo/mutants_cmd.ergo:380-475` (`prepareMutantInputs`), and `scripts/mutants/ledger.go:135-155, 200-225` (`loadSharedCommands`). 2. Add helper `loadSharedMutantCommands(workDir string, modRoot string) []mutants.NamedCommand fails mutantsFail needs fs.Files` in `mutants_cmd.ergo`: walk upward from `workDir` (then `modRoot`) looking for `scripts/mutants/commands.json`; when absent return `[]mutants.NamedCommand{}`; when present read and parse via `mutants.ParseSharedCommands`, converting any `mutants.LedgerError` into `mutantsFail{Code: 2, Message: cmdPath + ": " + ...}`. 3. Call `loadSharedMutantCommands` once at the top of `prepareMutantInputs` and run `ledger = try mergeSharedOrFail(ledgerPath, ledger, shared)` right after `mutants.ParseLedger(lTxt)` at line 443, so `command:<NAME>` killers referencing shared commands resolve and duplicate redeclarations fail with exit 2. 4. Add `law MutantsCmdLoadsAndMergesSharedCommands(seed int)` over `fstest.MapFS` testing: (a) absent `commands.json` succeeds; (b) valid `commands.json` merges into a package ledger so `--list` / `prepareMutantInputs` sees the shared command; (c) redeclared command or malformed `commands.json` exits 2. 5. Append 3 `^cli-mutants-shared-cmds-` rows to `compiler/cmd/ergo/testdata/mutants.json`.

## Read first
compiler/mutants/shared_cmds.ergo:1-120; compiler/cmd/ergo/mutants_cmd.ergo:380-480; scripts/mutants/ledger.go:135-225.

## From the root
Shares files with: ERGO-VERIFY-HYGIENE-RUNS-THE-REPO-RULES (compiler/cmd/ergo/testdata/mutants.json tail); MUTANTS-LEDGER-SCHEMA-MATCHES-SCRIPTS-MUTANTS (compiler/cmd/ergo/mutants_cmd.ergo:430-465 vs :671); CLI-SUBCOMMANDS-AND-NB2-ACCEPT-STD-FLAG-THROUGH-STDROOT (compiler/cmd/ergo/mutants_cmd.ergo:165-175; mutants.json tail); ERGO-VERIFY-CASES-RUNS-GOLDEN-CASES-IN-ERGO (compiler/cmd/ergo/testdata/mutants.json tail). Keep to your ranges; move and reformat nothing.

## Writable
compiler/cmd/ergo/mutants_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/gf-mshc-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cli-mutants-shared-cmds-' compiler/cmd/ergo 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go `scripts/mutants`) and Planner B brief Slice 2 (`compiler/mutants` shared commands caller).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
