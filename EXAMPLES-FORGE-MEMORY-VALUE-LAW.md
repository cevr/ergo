Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-FORGE-MEMORY-VALUE-LAW (branch ember/examples-forge-memory-value-law, base f38eab57ee96c47cbc69001e621e896e04b76dc9 = origin wf10-keep/trial at 18:52Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
EXAMPLES law row (uses laws, as AGENTS.md says examples should): examples/forge/memory/ores.ergo declares Value and examples/forge has no mutant ledger. After this unit: law OresHoldOnlyGradedWorthsAndRefuseTheRest(pick uint8) stands beside Value and holds: for c = Standard(): c.Value("tin") == 5, c.Value("copper") == 10, c.Value("iron") == 25, c.Value("gold") == 100 and c.Value("lead") fails forge.Slag{Name: "lead"}; NewOres of a map holding one ore at a worth w with forge.IsGrade(w) false (read forge.IsGrade in examples/forge/forge) refuses that ore as Slag. It kills the mutant forge-ores-keep-an-ungraded-worth (ores.ergo:18: "if forge.IsGrade(worth) {" becomes "if true {").

Class: 4

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) OresHoldOnlyGradedWorthsAndRefuseTheRest([^A-Za-z0-9_]|$)" -- examples/forge/memory || { echo "missing law or test OresHoldOnlyGradedWorthsAndRefuseTheRest in examples/forge/memory"; exit 1; }; } && d=$(mktemp -d /tmp/w1215s.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/forge && ../../bin/ergo test --fresh -k "(^|[.])(OresHoldOnlyGradedWorthsAndRefuseTheRest)$" ./memory' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*OresHoldOnlyGradedWorthsAndRefuseTheRest([[:space:]]|$)" "$d/log" || { echo "not ok in examples/forge/memory: OresHoldOnlyGradedWorthsAndRefuseTheRest"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner W1215S ran nothing). READ at acbd03ccce67e069ebd9318b3a1d85e031322050: examples/forge/memory/ores.ergo has no law OresHoldOnlyGradedWorthsAndRefuseTheRest (git grep of the name: none); ores.ergo:18: "if forge.IsGrade(worth) {" becomes "if true {". Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/forge/memory/ores.ergo:1-38 and examples/forge/forge (func IsGrade, type Slag). 2. FIRST apply the mutant by hand (ores.ergo:18: "if forge.IsGrade(worth) {" becomes "if true {") and run cd examples/forge && ../../bin/ergo test --fresh ./... : if any law or test FAILs under it, revert, change nothing, and hand back "already killed by <name>" (AGENTS.md Tests: no law without a mutant that only it kills). 3. Revert. Beside Value in examples/forge/memory/ores.ergo (never a laws file: S115) add law OresHoldOnlyGradedWorthsAndRefuseTheRest(pick uint8): for c = Standard(): c.Value("tin") == 5, c.Value("copper") == 10, c.Value("iron") == 25, c.Value("gold") == 100 and c.Value("lead") fails forge.Slag{Name: "lead"}; NewOres of a map holding one ore at a worth w with forge.IsGrade(w) false (read forge.IsGrade in examples/forge/forge) refuses that ore as Slag. A function whose first parameter is a type of this package is called in the method form (x.F(...), never F(x)); helpers are unexported and sit beside the law. 4. Ledger: CREATE examples/forge/testdata/mutants.json holding this one row, in the form of examples/lru/testdata/mutants.json (keys name, origin, file, anchor, from, to, rule, killers); if scripts/residue or any repository rule refuses a new ledger file, stop and hand back its line; the row is named forge-ores-keep-an-ungraded-worth, origin "wf10 W1215S", file examples/forge/memory/ores.ergo, from/to the exact one-line change of step 2, rule one sentence, killers the law in the form a neighbouring law-killed row uses (git grep -n ":law:" -- "examples/*/testdata/mutants.json" | sed -n 1,3p). 5. Run ../../bin/ergo fmt on the package.

## Read first
examples/forge/memory/ores.ergo:1-38; examples/forge/forge (func IsGrade, type Slag); examples/lru/testdata/mutants.json (ledger form)

## Ask
Decide alone: the drawn values and the unexported helpers of the law. Do not create a laws file; do not change Value.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: examples/forge/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
examples/forge/memory/ores.ergo, examples/forge/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/forge && ../../bin/ergo fmt --check ./memory && ../../bin/ergo lint ./memory'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd examples/forge && ../../bin/ergo test -j 4 ./...'`
3. `go run ./scripts/mutants -check-apply examples/forge/testdata/mutants.json`
4. `m=$(mktemp /tmp/w1215s-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^forge-ores-keep-an-ungraded-worth$' examples/forge/testdata/mutants.json > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'the mutant forge-ores-keep-an-ungraded-worth survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1215S brief (owner, 2026-12-15: "i want to be swarm, and i want at least 20 to 30 sub-agents happening at once."); AGENTS.md Tests (name the mutant each new law catches; a law lives beside its declaration; no fixed waits, no wall-clock bounds, no pinned counts); rules.md 2026-12-15T12:02Z (a unit that writes examples/<e>/ runs that example's tests) and 17:12Z (method form)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
