Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# GOFREE-ROWS-SCRIPT-RUNS-EVERY-COMMAND-UNDER-ENV-I-P1 (branch ember/gofree-rows-script-runs-every-command-under-env-i-p1, base 85ac003ed5747b4a4660c208db6563ebdb6ea482 = origin main 540, landed 2026-12-14T19:05Z)

## Why
scripts/gofree gets install.sh, rows.sh (`env -i` coreutils-only runner + --self-test + --coverage), and not-commands.txt. Milestone M1 requires every Ergo CLI command to run in a Go-free environment (`env -i` with a `PATH` containing links to coreutils + `git` only, refusing to start if `go`, `cc`, `gcc`, or `clang` resolves on `PATH`). After this part: `scripts/gofree/install.sh` (new) builds `<prefix>/bin/ergo` from `compiler/cmd/ergo` using `${ERGO:-bin/ergo}` and copies `std` (excluding `std/gostd`) to `<prefix>/share/ergo/std`; `scripts/gofree/not-commands.txt` (new) lists the commands intentionally outside Go-free execution (`go`, `bind go`, `replay`, `ps`, `bench`, `lsp`, `mcp`) with reasons; and `scripts/gofree/rows.sh` (new) runs a TSV row file in a scratch copy per row under `env -i` (`HOME`/`TMPDIR` inside scratch, coreutils-only `PATH`, hang bound `${GOFREE_HANG:-900}`), supports `--coverage` against `ergo help` + `not-commands.txt`, and passes `--self-test` over stub `ergo` scripts covering all 5 failure modes (`exit status ignored`, `pending failure counted as FAIL`, `FAIL leaving exit 0`, `go on PATH not refused`, `row mutating tracked folder instead of copy`).

Class: M1 Go-free CLI verification (1 of 2): scripts/gofree/install.sh, rows.sh (--self-test and --coverage), and not-commands.txt

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f scripts/gofree/install.sh ] && [ -f scripts/gofree/rows.sh ] && [ -f scripts/gofree/not-commands.txt ] || { echo 'missing scripts/gofree/{install.sh,rows.sh,not-commands.txt}'; exit 1; }; } && { sh scripts/gofree/rows.sh --self-test || { echo 'scripts/gofree/rows.sh --self-test failed'; exit 1; }; }
```
Red at the base: RAN by the root at main 540 (85ac003ed5) up to its first build step: exit 1, last line "missing scripts/gofree/{install.sh,rows.sh,not-commands.txt}". The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: git ls-tree scripts has no gofree folder. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/examples/native-green.sh:1-120 (`--self-test` header mutant list and scratch lifecycle), compiler/nb2/nb2fixpoint.sh:1-90, and compiler/cmd/ergo/help.ergo:96-145 (the CLI command table). 2. Write `scripts/gofree/install.sh` (`set -eu`, builds `(cd compiler && "$ERGO" build -o "$OUT/bin/ergo" ./cmd/ergo)` and copies `std` without `std/gostd` to `$OUT/share/ergo/std`). 3. Write `scripts/gofree/not-commands.txt` (`#` comments, `COMMAND -- REASON` for `go`, `bind go`, `replay`, `ps`, `bench`, `lsp`, `mcp`). 4. Write `scripts/gofree/rows.sh` (`--rows FILE` defaulting to `scripts/gofree/rows.tsv`, `--coverage`, `--self-test`): construct a symlink-only `bin/` directory from `command -v` of the fixed coreutils + `git` list, assert `go`, `cc`, `gcc`, `clang` do not resolve on that `PATH`, copy each row's fixture folder to a fresh temp folder, run `env -i HOME=... TMPDIR=... PATH=... "$PREFIX/bin/ergo" ...`, print `ok NAME`, `pending NAME (UNIT)`, `now passes NAME (UNIT)`, or `FAIL NAME: ...`, and verify all 5 mutant cases in `--self-test` with stub `ergo` scripts (no build in `--self-test`).

## Read first
scripts/examples/native-green.sh:1-120; compiler/nb2/nb2fixpoint.sh:1-90; compiler/cmd/ergo/help.ergo:96-145; compiler/cmd/ergo/stdroot/stdroot.ergo.; AGENTS.md "Tests".

## Ask
Decide alone: internal shell function names in rows.sh. Do not write rows.tsv or reach.tsv (-P2 owns them).

## From the root
Known reds at this base (main 540), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix is accepted on the Linux host and lands with 541); (3) TestSelfHostedTestAgreesWithErgo of internal/selfhostcheck (the self-hosted test command omits the --skip-law line; its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exited 0 at main 539 (the Mac root's run of 18:1xZ); not rerun at 540. "ergo lint A B" exits 2 for two paths: lint one path at a time. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 540: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
scripts/gofree/install.sh, scripts/gofree/rows.sh, scripts/gofree/not-commands.txt. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -n scripts/gofree/install.sh && sh -n scripts/gofree/rows.sh`
2. `sh scripts/gofree/rows.sh --self-test`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
