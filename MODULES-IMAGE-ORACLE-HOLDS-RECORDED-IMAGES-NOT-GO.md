Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODULES-IMAGE-ORACLE-HOLDS-RECORDED-IMAGES-NOT-GO (branch ember/modules-image-oracle-holds-recorded-images-not-go, base e6fb8f4c3f12098db327a494c20f2d3bb821e0e5 = origin main 518, landed 2026-12-13T03:39Z)

## Why
modules/image/oracle/oracle.ergo:1-6: 'Package oracle holds modules/image to a second implementation, Go's image/png and golang.org/x/image/draw, while Go is the backend: the laws of Reference run natively against GoImage, its Go-backed provider, on seeded images of every layout and depth'; :6 `import go .../modules/image/goimage`. The seeded half cannot be recorded (AGENTS.md: no pinned digests of generated corpora): for seeded images the laws that outlive Go are the module's own (decode of encode is the image; a scale by 1 is the image; nearest scaling picks source pixels), which need no second implementation: check they exist (`git grep -n '^law' modules/image`) and add the missing one only if a ledger row needs it. The authored half is recordable: a set of PNG files of every colour type, bit depth and interlace (the module's testdata, extended from the public PngSuite set if the root agrees) with, beside each, the straight RGBA 16-bit pixels Go's decoder gives today (NAME.rgba, written once by a scratch program while Go lives), and for three sizes and three filters the scaled pixels. The Reference operation type keeps one provider, Recorded, that answers from those files; its laws run against it.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ n=$(git grep -n -E '^import go ' -- 'modules/image/*.ergo' | wc -l | tr -d ' '); [ "$n" -eq 0 ] || { echo "modules/image holds itself to a Go implementation ($n import go lines):"; git grep -n -E '^import go ' -- 'modules/image/*.ergo' | cut -c1-160 | sed -n '1,8p'; exit 1; }; } && { n=$(git ls-files -- 'modules/image/goimage/*.go' 'modules/image/ergo.bind/*' | wc -l | tr -d ' '); [ "$n" -eq 0 ] || { echo "the Go image reference and its binding: $n tracked files"; exit 1; }; } && { d=$(mktemp -d /tmp/k-done.XXXXXX) && { sh -c 'cd modules/image && ../../bin/ergo test --fresh ./...' > "$d/log" 2>&1; awk '/^ok /{ok=1} /^(FAIL|panic)/{f=1} END{exit !(ok && !f)}' "$d/log"; rc=$?; [ $rc -eq 0 ] || { grep -v '^ok ' "$d/log" | cut -c1-200 | sed -n '1,20p'; echo './... does not pass ergo test'; }; rm -rf "$d"; [ $rc -eq 0 ]; }; }
```
Red at the base: RAN at bd51a4b560: oracle.ergo:6 as quoted; `git ls-files 'modules/image/goimage/*.go' | wc -l` -> 1; modules/image/ergo.bind holds the generated binding (4 extern go lines).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. The rows of modules/image/testdata/mutants.json killed by the oracle's laws: list them. 2. Record (scratch Go program, not committed: its command line goes in the request). 3. Recorded provider; laws re-pointed; every listed row is still killed (apply each). A row only the seeded Go comparison killed is listed for the root with the law that would kill it. 4. Delete the Go.

## Read first
modules/image/oracle/oracle.ergo (whole); modules/image/goimage; modules/image/testdata (ls); the ledger.

## From the root
- Base: main 518 (e6fb8f4c3f12098db327a494c20f2d3bb821e0e5), not the planner's base: read the files as they are now; a line number here is the planner's and may have moved. If the Done is already green at this base, stop and say so: that is a result.
- Owner, 2026-12-13 (verbatim): "let's keep swarming. as many hydrogen, as many deep seek, as many ember agents as we can put so that we can move as fast as possible".
- An equivalent mutant is no row (ruling 34): delete it with the equivalence argument in the commit message. A row whose killer needs more than a few seconds is a flaky table line. A port never deletes the only measure of a bound (ruling 35): say so and keep it.

## Writable
modules/image/oracle/, modules/image/goimage/, modules/image/ergo.bind/, modules/image/testdata/, modules/image/ergo.mod, modules/image/go.mod. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/image && ../../bin/ergo fmt --check ./...'`
2. `sh -c 'cd modules/image && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/mutants -check-apply modules/image`
4. `go run ./scripts/mutants -check-touched bd51a4b56048e4c6c5e384191411713e5f3e8f47 modules/image`
5. `go run ./scripts/residue`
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
