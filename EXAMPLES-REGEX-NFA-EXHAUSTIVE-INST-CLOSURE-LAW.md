Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-REGEX-NFA-EXHAUSTIVE-INST-CLOSURE-LAW (branch ember/examples-regex-nfa-exhaustive-inst-closure-law, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`examples/regex/nfa/program.ergo:12` defines the closed 6-variant union `type Inst = Byte{C byte, Next int} | AnyByte{Next int} | Set{Class syntax.Class, Next int} | Split{X int, Y int} | Save{Name string, Open bool, Next int} | Accept{}`, yet `accepts` and `include` (`nfa/machine.ergo:80,112`) and `includeWorkspace` and `accepting` (`nfa/workspace.ergo:64,75`) use `case _:` rest arms, and `nfa/workspace.ergo` has no direct law holding its generation-marked frontier closure equal to `machine.ergo`'s pure `closure`. After this unit: all four `Inst` matches in `machine.ergo` and `workspace.ergo` name their variants exhaustively (`case Byte, AnyByte, Set, Split, Save:` / `case Byte, AnyByte, Set, Accept:`), and `workspace.ergo` declares `law WorkspaceClosureAgreesWithPureClosure(seed int)` beside `includeWorkspace`, killing mutant `regex-nfa-workspace-closure-skips-save`.

Class: Examples upgrade, examples/regex: nfa/machine.ergo:80,112 and nfa/workspace.ergo:64,75 match closed union Inst with rest arms case _:

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) WorkspaceClosureAgreesWithPureClosure([^A-Za-z0-9_]|$)" -- examples/regex/nfa || { echo "missing law or test WorkspaceClosureAgreesWithPureClosure in examples/regex/nfa"; exit 1; }; } && { ! git grep -q -E '^[[:space:]]*case[[:space:]]+_:' -- examples/regex/nfa/workspace.ergo || { echo 'rest arm case _: remains in examples/regex/nfa/workspace.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/swarm-stdx-ex.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/regex && ../../bin/ergo test --fresh -k "(^|[.])(WorkspaceClosureAgreesWithPureClosure)$" ./nfa' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*WorkspaceClosureAgreesWithPureClosure([[:space:]]|$)" "$d/log" || { echo "not ok in examples/regex/nfa: WorkspaceClosureAgreesWithPureClosure"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root. The planner read: NOT RUN (planner SWARM-STDX ran nothing). READ at 3d0647f4ae023e75f7361076d3bae7dca8dbd910: examples/regex/nfa/machine.ergo:80,112 and workspace.ergo:64,75 use 'case _:' on Inst and workspace.ergo has no law WorkspaceClosureAgreesWithPureClosure. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/regex/nfa/program.ergo:1-35`, `examples/regex/nfa/machine.ergo:70-125`, `examples/regex/nfa/workspace.ergo:1-95`, and `examples/regex/testdata/mutants.json`. 2. Replace `case _:` in `accepts` (`machine.ergo:80`) and `accepting` (`workspace.ergo:75`) with `case Byte, AnyByte, Set, Split, Save:`, and replace `case _:` in `include` (`machine.ergo:112`) and `includeWorkspace` (`workspace.ergo:64`) with `case Byte, AnyByte, Set, Accept:` (and check both files so zero `case _:` remain). 3. Beside `includeWorkspace` in `workspace.ergo`, add `law WorkspaceClosureAgreesWithPureClosure(seed int)`: compile `p = Build(syntax.Sample(seed))`, seed a `NewWorkspace(p)` across multiple generations (calling `nextGeneration` + `includeWorkspace(p, p.start)` twice to exercise generation reuse), and assert the frontier slice equals `closure(p, []int{p.start})` and `accepting(&w, p) == accepts(p, closure(p, []int{p.start}))`; add mutant `regex-nfa-workspace-closure-skips-save` (omitting `w.includeWorkspace(p, s.Next)` in `case Save as s:` of `includeWorkspace`) in `examples/regex/testdata/mutants.json`. Run `ergo fmt`.

## Read first
examples/regex/nfa/program.ergo:1-35; examples/regex/nfa/machine.ergo:70-125; examples/regex/nfa/workspace.ergo:1-95; examples/regex/testdata/mutants.json.

## Ask
Decide alone. Keep the law beside includeWorkspace in workspace.ergo (S115).

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/regex/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by SWARM-STDX (Carbon, 2026-12-14) and was NOT screened by the root: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/regex/nfa/machine.ergo, examples/regex/nfa/workspace.ergo, examples/regex/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/regex && ../../bin/ergo fmt --check ./nfa && ../../bin/ergo lint ./nfa'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/regex && ../../bin/ergo test --fresh -j 2 ./nfa'`
3. `go run ./scripts/mutants -check-apply examples/regex/testdata/mutants.json`
4. `m=$(mktemp /tmp/swarm-stdx-exmut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^regex-nfa-workspace-closure-' examples/regex/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^regex-nfa-workspace-closure- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214D/SWARM-STDX brief (owner, 2026-12-14: "we need to be swarming. let's get a hundred deep seek agents going right now. as many as we can, obviously, and hydrogen and all that."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
