Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-TUI-PICKER-OWNED-LIVE-MODE (branch ember/examples-tui-picker-owned-live-mode, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
`examples/tui/cmd/tui/main.ergo:5-7,34` still reads `io.Stdin.ReadAll()` up front with an outdated comment `'Ergo has no raw mode ... yet (G-ex-c-15)'`, so running `tui` interactively in a real terminal blocks until Ctrl-D EOF instead of reacting per keystroke. After this unit: when `term.Enter(term.RawMode)` succeeds on an interactive terminal, `tui` steps `picker.Picker` live per `term.Terminal.ReadKey()` and renders each frame immediately, restoring `termios` via owned `term.Guard.Close()` on pick, cancel, or failure (`test LiveTerminalStepsPerKeyAndRestores` on `term.NewScript`), while non-terminal piped stdin (`NotTerminal`) falls back to `io.Stdin.ReadAll()` keeping all 4 existing `examples/tui/cases/*` green and killing mutant `tui-live-leaks-raw-on-cancel`.

Class: Class 4 (example live TUI picker): upgrades examples/tui from batch ReadAll-only to interactive owned term.Enter(RawMode) when stdin is a terminal

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) LiveTerminalStepsPerKeyAndRestores([^A-Za-z0-9_]|$)" -- examples/tui/cmd/tui || { echo 'missing LiveTerminalStepsPerKeyAndRestores in examples/tui/cmd/tui'; exit 1; }; } && d=$(mktemp -d /tmp/nh-tuipick.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/tui && ../../bin/ergo test --fresh ./cmd/tui' > "$d/log" 2>&1; rc=$?; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*LiveTerminalStepsPerKeyAndRestores([[:space:]]|$)" "$d/log" || { echo 'not ok in examples/tui: LiveTerminalStepsPerKeyAndRestores'; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1: `examples/tui/cmd/tui/main.ergo:5-38` does not import `term` and calls `io.Stdin.ReadAll()` unconditionally. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Update `examples/tui/cmd/tui/main.ergo`: bind `term.Terminal: term.NewHost()` in `main`; in `runInteractive`, try `let _ = term.Enter(term.RawMode)` (`catch { case term.NotTerminal: ... }` falling back to `io.Stdin.ReadAll()` for piped `cases/*`), step `picker.Picker` on each `term.Terminal.ReadKey()` until `Choice != option.None` or `EndOfInput`, writing `screen.Frame` to `io.Stderr` (or `io.Stdout` before final pick, matching existing `-frames` output on piped runs), and ensuring `Guard.Close()` restores `Modes() == []` on cancel/error. 2. Add `test LiveTerminalStepsPerKeyAndRestores` and mutant `tui-live-leaks-raw-on-cancel`.

## Read first
examples/tui/cmd/tui/main.ergo:1-85; examples/tui/picker/run.ergo:1-80; std/term/guard.ergo.

## Ask
Decide alone: mapping from `term.Key` to `tui/keys.Key`.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/tui/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/tui/cmd/tui/main.ergo, examples/tui/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/tui && ../../bin/ergo lint ./cmd/tui && ../../bin/ergo fmt --check ./cmd/tui'`
2. `go run ./scripts/examples tui`
3. `m=$(mktemp /tmp/nh-mut-tui.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^tui-live-' examples/tui > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^tui-live- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Owned `term.Guard` (`..core.Closer`), no bracket callback, keeps all piped `examples/tui/cases/*` green; EMBER budget.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
