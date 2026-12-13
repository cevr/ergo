Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-ADMIT-HAS-AN-ERGO-SEMAPHORE (branch ember/examples-admit-has-an-ergo-semaphore, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
examples/admit/semaphore/semaphore.ergo:9 `import go golang.org/x/sync/semaphore`, :12 `type Gate { capacity int, w go.Ref[semaphore.Weighted] } implements jobs.Gate`; examples/admit/cmd/admit/main.ergo:18 `import go errors` for :73 errors.Join; examples/admit/ergo.bind/golang.org/x/sync (5 extern go lines) and examples/admit/testdata/sync/semaphore/semaphore.go (the vendored Go source the binding was made from). The contract jobs.Gate already has an in-memory provider (examples/admit/memory): the example's point after Go is the gate as a machine (states: free permits and a FIFO of waiters; transitions acquire, release, cancel) with the laws a weighted semaphore owes (permits never exceed capacity; a release wakes the longest waiter that fits; a cancelled waiter takes nothing), AGENTS.md's 'machines, laws, exhaustive match'. errors.Join becomes a join of the refusals' texts in the entry.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ n=$(git grep -n -E '^import go ' -- 'examples/admit/*.ergo' | wc -l | tr -d ' '); [ "$n" -eq 0 ] || { echo "examples/admit imports Go packages ($n import go lines):"; git grep -n -E '^import go ' -- 'examples/admit/*.ergo' | cut -c1-160 | sed -n '1,8p'; exit 1; }; } && { n=$(git ls-files -- 'examples/admit/ergo.bind/*' 'examples/admit/testdata/*.go' | wc -l | tr -d ' '); [ "$n" -eq 0 ] || { echo "examples/admit's Go binding and vendored Go: $n tracked files"; exit 1; }; } && { d=$(mktemp -d /tmp/k-done.XXXXXX) && { sh -c 'cd examples/admit && ../../bin/ergo test --fresh ./...' > "$d/log" 2>&1; awk '/^ok /{ok=1} /^(FAIL|panic)/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; [ $rc -eq 0 ] || { grep -v '^ok ' "$d/log" | cut -c1-200 | sed -n '1,20p'; echo './... does not pass ergo test'; }; rm -rf "$d"; [ $rc -eq 0 ]; }; }
```
Red at the base: RAN at bd51a4b560: the two import lines as quoted; `git ls-files 'examples/admit/ergo.bind/*' 'examples/admit/testdata/*.go' | wc -l` -> 3.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. The machine and its laws in examples/admit/semaphore (name the mutant each law catches: capacity check dropped; LIFO wake; a cancelled waiter keeps its permits; put them in the example's ledger). 2. The recorded cases must print what they print today (the Go runner of examples compares): a difference is a behaviour change to report. 3. Delete the binding, the vendored Go, go.mod if the example has no other Go.

## Read first
examples/admit/README.md; semaphore/semaphore.ergo; jobs (the Gate contract); memory.

## From the root
- Base: main 518 (e6fb8f4c3f12098db327a494c20f2d3bb821e0e5), not the planner's base: read the files as they are now; a line number here is the planner's and may have moved. If the Done is already green at this base, stop and say so: that is a result.
- Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible".
- An equivalent mutant is no row (ruling 34): delete it with the equivalence argument in the commit message. A row whose killer needs more than a few seconds is a flaky table line. A port never deletes the only measure of a bound (ruling 35): say so and keep it.

## Writable
examples/admit/. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/admit && ../../bin/ergo fmt --check ./...'`
2. `sh -c 'cd examples/admit && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/examples admit`
4. `go run ./scripts/mutants -check-apply examples/admit`
5. `go run ./scripts/mutants -check-touched bd51a4b56048e4c6c5e384191411713e5f3e8f47 examples/admit`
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
