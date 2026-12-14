Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SELFHOST-CONFORM-JUDGES-A-TRACE-P1 (branch ember/selfhost-conform-judges-a-trace-p1, base fd4436d4da807030173ef271bb5f6f3d5dd864ed = origin main 539, landed 2026-12-14T17:08Z)

## Why
compiler/cmd/ergo/conform_cmd.ergo implements RunConform over compiler/eval and std/explore.Conformance with law ConformFindsTheFirstRejectedStep. Create `compiler/cmd/ergo/conform_cmd.ergo` exporting `RunConform(args []string, workDir string, environ []string, tooling Tooling) int needs fs.Files | io.Stdout | io.Stderr` matching `cmd/ergo/conform.go:60-400`: parse `[DIR] --machine M --trace FILE [--hidden K] [--stutter] [--limit N] [--eval-steps N] [--json] [--help]`, check the target package once (refusing `import go` bindings with exit 2 saying Go bindings are unsupported on the native route), synthesize the in-memory `zz_ergo_conform.ergo` `ergoConformEntry` calling `std/explore`'s `Conformance` (`conform.go:230-397`), evaluate `ergoConformEntry` with `compiler/eval`, and print stage 0's verdict text or `--json` returning everystate's exit codes (`0` Conforms, `20` Mismatch, `21` TraceError, `22` OverLimit, `23` Broken, `1` check/eval failure, `2` usage error). Drawn-input `law ConformFindsTheFirstRejectedStep(events []bool)` in `conform_cmd.ergo` and mutant `cmd-ergo-conform-judges-stops-after-first-event` in `compiler/cmd/ergo/testdata/mutants.json`.

Class: R3 CLI gap, conform, part 1 of 2: RunConform implementation and trace-step law in compiler/cmd/ergo/conform_cmd.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) ConformFindsTheFirstRejectedStep([^A-Za-z0-9_]|\$)" -- compiler/cmd/ergo || { echo "missing law or test ConformFindsTheFirstRejectedStep in compiler/cmd/ergo"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(ConformFindsTheFirstRejectedStep)\$" ./cmd/ergo' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*ConformFindsTheFirstRejectedStep([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/cmd/ergo: ConformFindsTheFirstRejectedStep"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at main 539 (fd4436d4da) up to its first build step: exit 1, last line "missing law or test ConformFindsTheFirstRejectedStep in compiler/cmd/ergo". The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: git ls-tree compiler/cmd/ergo has no conform_cmd.ergo and no RunConform or ConformFindsTheFirstRejectedStep. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read cmd/ergo/conform.go:1-398 (read only: flags, synthetic `zz_ergo_conform.ergo` source generation over `std/explore`, verdict JSON fields, text output, and exit codes 0/20/21/22/23/1/2), compiler/cmd/ergo/inspect_cmd.ergo:98-135 (how a command loads and checks an in-memory/overlay target with `stdroot` + `driver` + `modcheck`), and compiler/eval/runner.ergo.
2. Write `compiler/cmd/ergo/conform_cmd.ergo` with `RunConform(args []string, workDir string, environ []string, tooling Tooling) int needs fs.Files | io.Stdout | io.Stderr`: parse flags; load target package files from `fs.Files`; if the package imports `go`, print an explicit refusal to `io.Stderr` and return 2; build `zz_ergo_conform.ergo` in memory with `ergoConformEntry` calling `explore.Conformance`; re-check with `zz_ergo_conform.ergo` appended in memory and run `ergoConformEntry` through `compiler/eval`; decode the JSON verdict and format stage 0's exact lines and exit code (`conformReport`, `conform.go:187-226`).
3. Write drawn-input `law ConformFindsTheFirstRejectedStep(events []bool)` in `conform_cmd.ergo` calling `RunConform` over an `fstest.NewMemory` module declaring a two-state machine and a trace built from `events` (up to e.g. 8 steps): returns 0 and prints `conforms:` when every step holds, else returns 20 and names `mismatch at line K:` for the 1-based index `K` of the first rejected step. Add mutant `cmd-ergo-conform-judges-stops-after-first-event` in `compiler/cmd/ergo/testdata/mutants.json`. Run `ergo fmt`.

## Read first
cmd/ergo/conform.go:1-398; compiler/cmd/ergo/inspect_cmd.ergo:98-135; compiler/eval/runner.ergo:1-120; std/explore/.; AGENTS.md "Tests".

## Ask
Decide alone.

## From the root
Known reds at this base (main 539), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) go test ./internal/stage0/stdlib fails TestStdOperationTypesHaveLaws on supervise.maskGate (its fix is accepted on the Linux host and lands with 540); (2) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (3) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exit 0 at this base (the Mac root's run of 18:1xZ). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/cmd/ergo/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 539: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/cmd/ergo/conform_cmd.ergo, compiler/cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./cmd/ergo && ../bin/ergo fmt --check ./cmd/ergo'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./cmd/ergo'`
3. `go run ./scripts/mutants -check-apply compiler/cmd/ergo`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^cmd-ergo-conform-judges-stops-after-first-event$' compiler/cmd/ergo > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^cmd-ergo-conform-judges-stops-after-first-event$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
