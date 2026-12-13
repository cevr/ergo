Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MUTANTS-ERGO-CHECK-APPLY-NAMES-ROWS-THAT-DO-NOT-APPLY (branch ember/mutants-ergo-check-apply-names-rows-that-do-not-apply, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
`ergo verify mutants --check-apply [PATH...]` (compiler/cmd/ergo) reads the ledgers the paths name (a package folder, a ledger file, DIR/...), applies each row's from/to to its file's text in memory, and prints one line per row that does not apply exactly once (ledger, row, file, why: 'from not found', 'from found N times', 'file not found', 'decl does not hold the edit'), exit 1 if any, 0 if none, 2 on a bad flag: what scripts/mutants/checkapply.go does for Go's flag -check-apply. The decision is the existing compiler/mutants anchor code (NEAREST EXISTING: compiler/mutants/anchor.ergo verifyAppliedOutcome and the AnchorConflict reasons; the mode calls it, it adds no second matcher). Caller: RunVerifyExec's mutants branch (compiler/cmd/ergo/verify_cmd.ergo:70) through ParseMutantsOptions.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ for n in MutantsCheckApplyNamesEachRowThatDoesNotApply; do git grep -q -E -e "^(law|test) $n([^A-Za-z0-9_]|\$)" -- compiler/cmd/ergo || { echo "missing law or test $n in compiler/cmd/ergo"; exit 1; }; done; } && { git grep -q -e '"--check-apply"' -- compiler/cmd/ergo || { echo 'the Ergo runner has no --check-apply'; exit 1; }; } && { d=$(mktemp -d /tmp/k-done.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k MutantsCheckApply ./cmd/ergo' > "$d/log" 2>&1; rc=0; for n in MutantsCheckApplyNamesEachRowThatDoesNotApply; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$n([[:space:]]|\$)" "$d/log" || { echo "not ok in -k MutantsCheckApply ./cmd/ergo: $n"; rc=1; }; done; grep -E '^(FAIL|panic)' "$d/log" | cut -c1-200; rm -rf "$d"; [ $rc -eq 0 ]; }; }
```
Red at the base: RAN at bd51a4b560: `cd compiler && ../bin/ergo verify mutants --check-apply ./mutants` -> 'unknown option --check-apply' then the usage (options: --derived --strict --fresh -k --skip --seed --states --json). `git grep -n -i 'check-apply' -- compiler/mutants compiler/cmd/ergo` -> no line. scripts/mutants/main.go:98 declares the Go flag.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/mutants/checkapply.go whole (what it prints and when). 2. Add CheckApply bool to MutantsOptions and the flag to the options parser (compiler/cmd/ergo/dispatch.ergo ParseUnifiedOptions, or locally in ParseMutantsOptions: follow how --derived is read). 3. In the run, before any scratch is staged: for each loaded ledger row call the anchor check and print its line; return 1 if any printed. 4. law MutantsCheckApplyNamesEachRowThatDoesNotApply over drawn ledgers in a memory file system: rows whose from occurs 0, 1 or 2 times, a missing file, a decl that does not hold the edit; the printed set equals the model's (count occurrences by strings.Count over the file text, scoped to the decl when the row has one) and no exec.Runner call is recorded. Mutants: the 'found twice' case read as applying; the decl scope ignored; a judge call made in the mode. Laws run the command in memory (fstest.NewMemory, a scripted exec.Runner: the form of the laws at mutants_cmd.ergo:1100-1260); no law builds or runs a binary. Name the mutant each law catches and add it to compiler/cmd/ergo/testdata/mutants.json or compiler/mutants/testdata/mutants.json. Do NOT delete scripts/mutants or re-point its callers: MUTANTS-CALLERS-RUN-THE-ERGO-RUNNER does that once every mode has its twin. ergo fmt on every .ergo file you touch; commit; go run ./scripts/residue after the commit.

## Read first
compiler/cmd/ergo/mutants_cmd.ergo:55-125 (options, MutantExecCommand, extractKillerFilter), :700-960 (the judge loop, stageMutantScratch, cleanup); compiler/mutants/anchor.ergo, ledger.ergo:1-300, plan.ergo; scripts/mutants/main.go:60-210 (the Go runner's flags) and the Go file named in the method; docs/tooling.md, 'Mutant ledger'. scripts/mutants/checkapply.go (whole).

## From the root
- Base: main 518 (e6fb8f4c3f12098db327a494c20f2d3bb821e0e5), not the planner's base: read the files as they are now; a line number here is the planner's and may have moved. If the Done is already green at this base, stop and say so: that is a result.
- Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible".
- An equivalent mutant is no row (ruling 34): delete it with the equivalence argument in the commit message. A row whose killer needs more than a few seconds is a flaky table line. A port never deletes the only measure of a bound (ruling 35): say so and keep it.

## Writable
compiler/mutants/, compiler/cmd/ergo/mutants_cmd.ergo, compiler/cmd/ergo/verify_cmd.ergo, compiler/cmd/ergo/dispatch.ergo, compiler/cmd/ergo/testdata/mutants.json, compiler/mutants/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo fmt --check ./mutants ./cmd/ergo'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./mutants'`
3. `sh -c 'cd compiler && ../bin/ergo test --fresh -k Mutant ./cmd/ergo'`
4. `go run ./scripts/mutants -check-apply compiler/mutants compiler/cmd/ergo`
5. `go run ./scripts/mutants -check-touched bd51a4b56048e4c6c5e384191411713e5f3e8f47 compiler/mutants compiler/cmd/ergo`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Owner, 2026-12-11 (roadmap/ROADMAP.md, verbatim): "for now, our goal is get off to native backend, and we can fix the fallout after we're done"; "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future". ROADMAP.md milestones R4 ("The repository runs without Go (M2): its tests, mutant ledgers, gate and lander run on the native route") and R5 ("git ls-files '*.go' is empty, or each file left is named with its reason"). Rules of 2026-12-11 (the riff): no new .go file under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a new residue rule is written in compiler/hygiene; a Go-free twin deletes its Go counterpart or names the caller that blocks it; a wrapper nothing calls is not a caller. AGENTS.md: "Go is the only target (owner, 2026-10-26)" is superseded for the backend by the native pivot (docs/decisions.md, NB-7; LANG-COMPLETE-1209 planner.md section 6.3 orders the migration).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
