Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MUTANTS-SHARED-COMMANDS-TABLE-MERGE-ERGO-TWIN (branch ember/mutants-shared-commands-table-merge-ergo-twin, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
compiler/mutants/shared_cmds.ergo exports `ParseSharedCommands(text string) []NamedCommand fails LedgerError`, `MergeSharedCommands(ledger LedgerData, shared []NamedCommand) LedgerData fails LedgerError`, and `StripSharedCommands(ledger LedgerData, shared []NamedCommand) LedgerData` porting scripts/mutants/ledger.go:130-156 and 200-245 (`loadSharedCommands`, redeclaration check, merge on read, strip on write), proved by `law SharedCommandsMergeRejectRedeclareAndStrip(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'SharedCommandsMergeRejectRedeclareAndStrip' -- compiler/mutants/ >/dev/null || { echo 'missing SharedCommandsMergeRejectRedeclareAndStrip in compiler/mutants/'; exit 1; }; } && { git grep -n 'func MergeSharedCommands(' -- compiler/mutants/shared_cmds.ergo >/dev/null || { echo 'missing MergeSharedCommands in compiler/mutants/shared_cmds.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-mshcmd.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])SharedCommandsMergeRejectRedeclareAndStrip\$" ./mutants' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?SharedCommandsMergeRejectRedeclareAndStrip([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): `git grep -n 'SharedCommands' -- compiler/mutants` -> nothing (95efc63306 `w-mutants-shared-commands-one-table` added scripts/mutants/commands.json and loadSharedCommands/writeLedger in scripts/mutants/ledger.go:130-245, while compiler/mutants/ledger.ergo has no shared-commands reader, merge, or strip).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/mutants/ledger.go:120-160, 200-248, scripts/mutants/commands.json, scripts/mutants/shared_commands_test.go:1-77, and compiler/mutants/ledger.ergo:35-185 (`NamedCommand`, `LedgerData`, `LedgerError`, `parseCommands`). Leave existing `ParseLedger` signatures untouched so no importer breaks. 2. Create compiler/mutants/shared_cmds.ergo: `ParseSharedCommands(text string) []NamedCommand fails LedgerError` decodes a JSON object `{name: [words...]}` (returning `[]NamedCommand{}` when `strings.TrimSpace(text) == ""` so an absent `commands.json` fixture passes `""`) and validates every entry as Go's `loadSharedCommands` and `validateLedger` do (non-empty name without whitespace or `':'`, non-empty words without empty strings, no duplicate keys). 3. `MergeSharedCommands(ledger LedgerData, shared []NamedCommand) LedgerData fails LedgerError`: if any `c` in `ledger.Commands` has the same `Name` as an entry of `shared`, fail with `InvalidField{Field: "commands." + c.Name, Reason: "redeclares shared command " + c.Name}`; otherwise return `LedgerData{..ledger, Commands: merged}` containing `ledger.Commands` plus `shared`. `StripSharedCommands(ledger LedgerData, shared []NamedCommand) LedgerData`: return `LedgerData{..ledger, Commands: kept}` with every command whose `Name` is in `shared` removed, preserving the order of `ledger`'s own commands. 4. Write `law SharedCommandsMergeRejectRedeclareAndStrip(seed uint64)`: for seeded valid ledgers and shared tables (plus the real `scripts/mutants/commands.json` names `nb2agree`, `nb2asserts`, `residue`), check: (a) `StripSharedCommands(MergeSharedCommands(l, s), s).Commands` equals `l.Commands` when names are disjoint; (b) `MergeSharedCommands` fails `InvalidField` whenever `l` and `s` share any command name; (c) `ParseSharedCommands` rejects malformed JSON, non-object roots, empty word lists, and names holding `':'` or space. 5. Append rows `mutants-shared-cmds-redeclare-allowed`, `mutants-shared-cmds-strip-drops-local`, and `mutants-shared-cmds-colon-name-allowed` to compiler/mutants/testdata/mutants.json, killed by `compiler/mutants:law:SharedCommandsMergeRejectRedeclareAndStrip`. Format with `bin/ergo fmt` and run Done and accept lines (derived internal/linked regenerates at landing).

## Read first
scripts/mutants/ledger.go:120-160, 200-248; scripts/mutants/commands.json; scripts/mutants/shared_commands_test.go:1-77; compiler/mutants/ledger.ergo:35-185.

## From the root
compiler/mutants exists and is imported by the self-hosted CLI: write only your new file and APPEND your ledger rows.

## Writable
compiler/mutants/shared_cmds.ergo, compiler/mutants/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./mutants && ../bin/ergo fmt --check ./mutants'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./mutants'`
3. `go run ./scripts/mutants -check-apply compiler/mutants`
4. `m=$(mktemp /tmp/gf-mshcmd-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^mutants-shared-cmds-' compiler/mutants 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: `ergo verify mutants` replaces `scripts/mutants`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
