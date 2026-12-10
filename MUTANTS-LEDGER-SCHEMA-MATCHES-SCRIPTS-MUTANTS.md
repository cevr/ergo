Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MUTANTS-LEDGER-SCHEMA-MATCHES-SCRIPTS-MUTANTS (branch ember/mutants-ledger-schema-matches-scripts-mutants, base 3e3687a84767483f86da144cf756bcf3fd674a3b = origin wf10/ember-mutants-shared-cmds: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`compiler/mutants/ledger.ergo` defines `AnchorSpec{File string, Text string, Tests []string}`, `RegenerateSpec{Dir string, Argv []string}`, and `MutantRow.Refused string` (instead of `Files`/`Decls`, `Tool`/`Args`/`Note`, and `Refused bool`), updates `FormatLedger` / `LedgerArena` and `compiler/cmd/ergo/mutants_cmd.ergo:671` (`row.Refused != ""`), and proves round-trip parity with `scripts/mutants/ledger.go` via `law LedgerSchemaMatchesGoAnchorRegenAndRefused` and 3 fresh-killed `^mutants-ledger-schema-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'LedgerSchemaMatchesGoAnchorRegenAndRefused' -- compiler/mutants/ >/dev/null || { echo 'missing LedgerSchemaMatchesGoAnchorRegenAndRefused in compiler/mutants/'; exit 1; }; } && { ! git grep -F 'Refused    bool' -- compiler/mutants/ledger.ergo >/dev/null || { echo 'MutantRow.Refused is still bool in compiler/mutants/ledger.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-mschema.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])LedgerSchemaMatchesGoAnchorRegenAndRefused\$" ./mutants && ../bin/ergo test --fresh -j 2 ./cmd/ergo' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?LedgerSchemaMatchesGoAnchorRegenAndRefused([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted mutants head (3e3687a847): `git grep -n 'Files \[\]string\|Refused    bool' -- compiler/mutants/ledger.ergo` -> `ledger.ergo:9: Files []string`, `ledger.ergo:16: Tool string`, `ledger.ergo:33: Refused bool` (rejecting real repository `testdata/mutants.json` files that carry `anchor.file`, `anchor.text`, `regenerate.dir`, `regenerate.argv`, or `refused: "..."`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/mutants/ledger.go:75-115` (`Anchor{File, Text, Tests}`, `Regenerate{Dir, Argv}`, `Refused string`), `compiler/mutants/ledger.ergo:1-760`, and `compiler/cmd/ergo/mutants_cmd.ergo:665-680` (the sole external reader of `row.Refused`). 2. In `compiler/mutants/ledger.ergo`: change `AnchorSpec` to `{File string, Text string, Tests []string}` (keys `"file"`, `"text"`, `"tests"`), `RegenerateSpec` to `{Dir string, Argv []string}` (keys `"dir"`, `"argv"`, validating `Dir != ""` and `Argv.Len() > 0`), and `MutantRow.Refused` to `string` (`asString` on `"refused"`, emitted when `r.Refused != ""`; update `a.MutantRefused` in `LedgerArena` to push `r.Refused != ""`); update existing fixtures in `ledger.ergo` (e.g. line 729) and any affected `from`/`to` in `compiler/mutants/testdata/mutants.json`. 3. In `compiler/cmd/ergo/mutants_cmd.ergo:671`, pass `row.Refused != ""`. 4. Add `law LedgerSchemaMatchesGoAnchorRegenAndRefused(seed uint64)` round-tripping `ParseLedger(FormatLedger(d))` with populated `Anchor.{File,Text,Tests}`, `Regenerate.{Dir,Argv}`, and `Refused` reason text and asserting unknown legacy keys (`files`, `tool`) fail `UnknownField`, and append 3 `^mutants-ledger-schema-` rows to `compiler/mutants/testdata/mutants.json`.

## Read first
scripts/mutants/ledger.go:75-190; compiler/mutants/ledger.ergo:1-760; compiler/cmd/ergo/mutants_cmd.ergo:660-685.

## From the root
Shares files with: MUTANTS-READS-AND-MERGES-SHARED-COMMANDS (shares compiler/cmd/ergo/mutants_cmd.ergo); CLI-SUBCOMMANDS-AND-NB2-ACCEPT-STD-FLAG-THROUGH-STDROOT (shares compiler/cmd/ergo/mutants_cmd.ergo). Keep to your ranges; move and reformat nothing.

## Writable
compiler/mutants/ledger.ergo, compiler/mutants/testdata/mutants.json, compiler/cmd/ergo/mutants_cmd.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./mutants && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./mutants ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./mutants ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/mutants`
4. `m=$(mktemp /tmp/gf-mschema-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^mutants-ledger-schema-' compiler/mutants 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go `scripts/mutants`) and `GOFREE-SWARM-1210B/planner.md` section 6 (explicitly queued for post-503).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
