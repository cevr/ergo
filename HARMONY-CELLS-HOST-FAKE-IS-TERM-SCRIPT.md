Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HARMONY-CELLS-HOST-FAKE-IS-TERM-SCRIPT (branch ember/harmony-cells-host-fake-is-term-script, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
`modules/cells/host` exports no terminal double (`Fake` and `NewFake` in `modules/cells/host/sample.ergo:220-253` and their mention in `modules/cells/README.md` are gone); `std/term.Script` (`std/term/term.ergo:201`) records writes when bound as `io.Stdout` (`Write` + `Writes() []string`), and `modules/cells/host`'s laws (`PatchIsOneFrame` at `modules/cells/host/run.ergo:58` and all package laws) run green on `std/term.Script`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -q -E '(type Fake\b|func NewFake\b)' -- modules/cells/host || { echo 'Fake/NewFake still in modules/cells/host'; exit 1; }; } && d=$(mktemp -d /tmp/harm-fake.XXXXXX) && { sh -c 'cd modules/cells && ../../bin/ergo test --fresh ./host' 2>&1 | tee "$d/log"; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*PatchIsOneFrame([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-h (bd51a4b560): `git grep -n 'type Fake\|func NewFake' -- modules/cells/host` -> `modules/cells/host/sample.ergo:221:type Fake {` and `230:func NewFake(keys []term.Key, w term.Window) Fake {`. Meanwhile `std/term.Script` (`std/term/term.ergo:201-275`) already implements `term.Terminal` (`SetMode`, `Restore`, `ReadKey`, `Size`, `Modes`) and only lacked `io.Stdout` (`Write`, `Writes`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
NEAREST EXISTING: `std/term.Script` (`std/term/term.ergo:201-275`, `Modes(s Script) []Mode`) and `io.NewBuffer()` (`std/io`) ; why on `term.Script`: `2026-12-11-harmony.md` Done specifies `modules/cells/host exports no terminal double; its laws run on std/term.Script (which gains the write log if they need it)` — `PatchIsOneFrame` (`modules/cells/host/run.ergo:58`) asserts each frame is emitted in ONE `Write` call (`writes.Len()`), which `io.Buffer` concatenates! 1. Read `std/term/term.ergo:195-280`, `modules/cells/host/sample.ergo:215-260`, and `modules/cells/host/run.ergo:45-115`. 2. Extend `term.Script` in `std/term/term.ergo` with `writes sync.Ref[[]string]`, `implements Terminal, io.Stdout` (`func Write(s Script, text string)` appending `text` to `s.writes`, and `func Writes(s Script) []string { s.writes.Get() }`, called by `modules/cells/host/run.ergo:PatchIsOneFrame` and a new law `ScriptRecordsEachWriteInOrder` in `std/term/term.ergo` + ledger row `term-script-writes-dropped` in `std/term/testdata/mutants.json` + `std/ergo.laws` update if needed). 3. Delete `Fake`, `NewFake`, and `Fake`'s methods from `modules/cells/host/sample.ergo:220-253`, update `modules/cells/README.md` and `modules/cells/testdata/mutants.json` (removing/updating any rows on `sample.ergo`'s deleted `Fake` and moving `run.ergo` onto `term.NewScript`), and run `ergo fmt`.

## Read first
std/term/term.ergo:195-285, modules/cells/host/sample.ergo:215-260, modules/cells/host/run.ergo:45-120, modules/cells/README.md

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
std/term/term.ergo, std/term/testdata/mutants.json, std/ergo.laws, internal/stage0/stdlib/testdata/mutants.json, modules/cells/host/sample.ergo, modules/cells/host/run.ergo, modules/cells/README.md, modules/cells/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./term && ../bin/ergo fmt --check ./term && ../bin/ergo test --fresh ./term && ../bin/ergo verify laws'`
2. `sh -c 'cd modules/cells && ../../bin/ergo lint ./host && ../../bin/ergo fmt --check ./host && ../../bin/ergo test --fresh ./host'`
3. `go run ./scripts/mutants -check-apply std/term internal/stage0/stdlib modules/cells`
4. `m=$(mktemp /tmp/harm-fake-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^term-script-writes-' std/term 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): `Fake` and `NewFake` are completely absent from `modules/cells`; `term.Script.Writes()` has callers in both `std/term` laws and `modules/cells/host/run.ergo`; `std/ergo.laws` and all touched ledgers pass.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
