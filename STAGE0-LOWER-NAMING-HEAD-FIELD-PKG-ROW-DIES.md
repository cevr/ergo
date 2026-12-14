Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STAGE0-LOWER-NAMING-HEAD-FIELD-PKG-ROW-DIES (branch ember/stage0-lower-naming-head-field-pkg-row-dies, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
TestFileStatNeedsOnlyAmbient type-checks LowerIR with a local named fs so naming-head-field-pkg-unreserved dies. `MUTANT-LEDGERS-EVERY-ROW-COMPILES-STAGE0-LOWER` (`round-1-request.md`, Left) reports that `naming-head-field-pkg-unreserved` (`internal/stage0/lower/naming.go:457`, replacing `hostPkgsDeep(t, deep, nil)` with `hostPkgsIn(t, nil)`) survives even though its named killer `TestFileStatNeedsOnlyAmbient` (`internal/stage0/lower/host_filestat_test.go:53`) runs. Reading `host_filestat_test.go:54-101` shows why: line 58 calls `typecheckGo` only on the text-lowered `p`, whereas lines 84-100 run `LowerIR(factsUnit(t, ir))` without type-checking the emitted IR Go files and without binding a local variable `fs` that collides with `io/fs` (the package named by `hostfs.FileInfo`'s `fs.FileMode` field in the IR head). After the unit: `TestFileStatNeedsOnlyAmbient` binds `let fs = 0` inside `ir`'s `statSize` and type-checks the `LowerIR` Go output in process, killing `naming-head-field-pkg-unreserved`.

Class: Owed hand-back (MUTANT-LEDGERS-EVERY-ROW-COMPILES-STAGE0-LOWER): surviving row naming-head-field-pkg-unreserved killed in process by TestFileStatNeedsOnlyAmbient

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E 'naming-head-field-pkg-unreserved' -- internal/stage0/lower/host_filestat_test.go || { echo 'TestFileStatNeedsOnlyAmbient in host_filestat_test.go does not yet name or test naming-head-field-pkg-unreserved'; exit 1; }; } && m=$(mktemp /tmp/w1214e-nhfp.XXXXXX) && { go run ./scripts/mutants -fresh -workers 1 -run '^naming-head-field-pkg-unreserved$' internal/stage0/lower > "$m" 2>&1; grep -E '^mutants: 1 judged: 1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'naming-head-field-pkg-unreserved still survives'; }; rm -f "$m"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "TestFileStatNeedsOnlyAmbient in host_filestat_test.go does not yet name or test naming-head-field-pkg-unreserved". The planner read: NOT RUN (planner E ran nothing). READ at 2838bfa264: `internal/stage0/lower/host_filestat_test.go:70-101` runs `LowerIR(factsUnit(t, ir))` with no local `fs` variable and no Go type-check of `files`; `round-1-request.md` proves `go run ./scripts/mutants -fresh -run '^naming-head-field-pkg-unreserved$' internal/stage0/lower` exits 1 (`survived`). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `internal/stage0/lower/naming.go:445-535`, `internal/stage0/lower/host_filestat_test.go:48-102`, and `internal/stage0/lower/typecheck_test.go` (how `LowerIR` emitted files are type-checked in process with `go/types`). 2. In `TestFileStatNeedsOnlyAmbient` (`host_filestat_test.go:70-101`), add a local `let fs = 0` in `statSize` (`int(info.Size) + fs`) and type-check the `LowerIR` emitted Go files in process (`typecheckGoFiles` / `typecheckGo`), updating the doc comment at `:51-52` to cite `naming-head-field-pkg-unreserved`. Keep the existing `FileStat(local\d+)` call check intact so `s2fb-ir-via-as-method` and `s2fb-text-via-as-method` continue to die. 3. Run every accept line.

## Read first
internal/stage0/lower/naming.go:445-535; internal/stage0/lower/host_filestat_test.go:1-102; internal/stage0/lower/typecheck_test.go.; AGENTS.md "Tests".

## Ask
Decide alone. Create no new .go file under internal/stage0/lower.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
internal/stage0/lower/host_filestat_test.go. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go test -count=1 -short -run '^TestFileStatNeedsOnlyAmbient$' ./internal/stage0/lower`
2. `go run ./scripts/mutants -check-apply internal/stage0/lower`
3. `m=$(mktemp /tmp/w1214e-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 1 -run '^naming-head-field-pkg-unreserved$' internal/stage0/lower > "$m" 2>&1; grep -E '^mutants: 1 judged: 1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'naming-head-field-pkg-unreserved survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214E brief (owner, 2026-12-14T16:55Z: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
