Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# AGREEJUDGE-ERGO-BINARY-AGREES-WITH-SCRIPTS-AGREEJUDGE (branch ember/agreejudge-ergo-binary-agrees-with-scripts-agreejudge, base 67cfeba7a4463a4a86d05f571ad02ebfd0508447 = origin wf10/ember-nb2-judgecmd: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`scripts/agreejudge/ergo_parity_test.go` builds `compiler/nb2/cmd/agreejudge` via `bin/ergo build` (or freshly built `cmd/ergo`) and runs both the built Ergo `agreejudge` binary and `scripts/agreejudge`'s `run()` over real repository excuse files (`compiler/nb2/testdata/oracle-wrong.txt`, `agree-known.txt`, `interp-bound.txt`, `laws-known.txt`) and synthesized landing-shaped multi-tier outcome logs (clean excused exit 0, unexcused failure exit 1, stale row exit 1, laws mode `-laws` exit 0/1, malformed flag/file exit 2), asserting identical exit status, stdout, and stderr.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'TestBuiltErgoAgreejudgeMatchesGoOnRealTables' -- scripts/agreejudge/ >/dev/null || { echo 'missing TestBuiltErgoAgreejudgeMatchesGoOnRealTables in scripts/agreejudge/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-agpar.XXXXXX) && { env ERGO_IRC="$d/irc" go test -v -count=1 -run '^TestBuiltErgoAgreejudgeMatchesGoOnRealTables$' ./scripts/agreejudge 2>&1 | tee "$d/log" && grep -F '--- PASS: TestBuiltErgoAgreejudgeMatchesGoOnRealTables' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted judgecmd head (67cfeba7a4): `ls scripts/agreejudge/ergo_parity_test.go` -> `No such file or directory` (wf10 state.md 2026-12-10T13:37:43Z: `OWED BEFORE ANY SCRIPT SWITCHES TO IT: the built Ergo command against "go run ./scripts/agreejudge" on a real landing's outcome files (same exit, same output)`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `scripts/agreejudge/main.go`, `scripts/agreejudge/main_test.go`, `compiler/nb2/judgecmd/run.ergo`, `compiler/nb2/cmd/agreejudge/main.ergo`, and `ls compiler/nb2/testdata/*.txt` (the real excuse tables used by `nb2agree.sh` and `nb2laws.sh`). 2. Create `scripts/agreejudge/ergo_parity_test.go` (`TestBuiltErgoAgreejudgeMatchesGoOnRealTables`): locate repo root, use `../../bin/ergo` (building `cmd/ergo` into `t.TempDir()` if `bin/ergo` is absent) to run `ergo build -o <tmp>/agreejudge ./nb2/cmd/agreejudge` in `compiler/`, parse the real excuse tables under `compiler/nb2/testdata/` (`oracle-wrong.txt`, `agree-known.txt`, etc.) to synthesize realistic outcome logs matching every active row (so exit 0 holds with 0 stale rows), plus an outcome log dropping one row (exit 1 stale), an outcome log adding an unexcused `disagree` / `crash` / `leak` (exit 1), a `-laws` run over real laws excuse rows (exit 0 and exit 1), and bad flags/missing files (exit 2); fix any edge discrepancy in `compiler/nb2/judgecmd/run.ergo` if uncovered (adding a law clause + ledger row in `compiler/nb2/judgecmd/testdata/mutants.json` if `run.ergo` changes). 3. Clean up all temporary directories (`t.TempDir()`).

## Read first
scripts/agreejudge/main.go:1-180; scripts/agreejudge/main_test.go:1-160; compiler/nb2/judgecmd/run.ergo:1-220; compiler/nb2/nb2agree.sh:315-340.

## Writable
scripts/agreejudge/ergo_parity_test.go, compiler/nb2/judgecmd/run.ergo, compiler/nb2/judgecmd/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `d=$(mktemp -d /tmp/gf-agpar-t.XXXXXX) && env ERGO_IRC="$d/irc" go test -count=1 ./scripts/agreejudge && rm -rf "$d"`
2. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/judgecmd && ../bin/ergo fmt --check ./nb2/judgecmd'`
3. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/judgecmd'`
4. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b differential verification before retiring Go tools) and wf10 state.md 2026-12-10T13:37:43Z (explicitly owed before switching scripts).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
