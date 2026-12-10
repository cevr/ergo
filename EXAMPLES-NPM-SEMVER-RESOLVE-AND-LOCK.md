Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-NPM-SEMVER-RESOLVE-AND-LOCK (branch ember/examples-npm-semver-resolve-and-lock, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
New worked example module `examples/npm` (with zero `import go` and zero `go.Foreign`) provides package `npm` (`semver.ergo`, `resolve.ergo`, `lock.ergo`) and binary `cmd/lnpm/main.ergo` (`lnpm resolve` and `lnpm lock` over a JSON manifest + registry fixture), held by laws `SemverRangeMatchesModel`, `ResolvedGraphSatisfiesEveryRange`, and `LockIsAFixedPoint` and `scripts/examples` golden CLI cases.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f examples/npm/npm/semver.ergo ] && [ -f examples/npm/cmd/lnpm/main.ergo ] || { echo 'missing examples/npm/npm/semver.ergo or examples/npm/cmd/lnpm/main.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-ex-npm.XXXXXX) && { sh -c 'cd examples/npm && ../../bin/ergo test --fresh -k "(^|[.])(SemverRangeMatchesModel|ResolvedGraphSatisfiesEveryRange|LockIsAFixedPoint)\$" ./...' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?SemverRangeMatchesModel([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?ResolvedGraphSatisfiesEveryRange([[:space:]]|$)/{b=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?LockIsAFixedPoint([[:space:]]|$)/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls examples/npm` -> `No such file or directory`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read examples/render/{ergo.mod,go.mod,tags,README.md}, examples/render/cases/frame/{args,expected.out,expected.status}, and examples/render/cases/bad-size/{args,expected.err,expected.out,expected.status} for the exact worked-example layout expected by `go run ./scripts/examples npm`. 2. Create `examples/npm/ergo.mod` (`module npm`), `examples/npm/go.mod` (`module example/npm`, `go 1.27`), `examples/npm/tags` (`default`), and `examples/npm/README.md`. 3. In `examples/npm/npm/semver.ergo` (zero `import go`), implement `Version{Major int, Minor int, Patch int, Pre string}`, `ParseVersion`, `CompareVersion`, and npm range parsing/matching (`^`, `~`, `>=`, `<=`, `>`, `<`, `=`, `*`, space-AND, `||`-OR, including npm's `^0.y.z` and prerelease-same-tuple rule) with typed failure `BadSemver{Text string, Reason string}`, plus `law SemverRangeMatchesModel(a int, b int, kind int)` checking caret/tilde/comparator semantics against an explicit interval predicate. 4. In `examples/npm/npm/resolve.ergo`, define `Registry` operation type (`Versions(pkg string) []Release fails RegistryError`) with an in-memory provider and implement deterministic highest-satisfying npm graph resolution `Resolve(rootDeps Map[string, string]) LockGraph fails Unsolvable | BadSemver | RegistryError needs Registry` (reusing already-selected highest compatible version when it satisfies a new edge, allocating a nested/scoped package key when ranges conflict, and detecting cycles cleanly), held by `law ResolvedGraphSatisfiesEveryRange(seed int)` (every dependency edge in the returned `LockGraph` satisfies its semver range and permuting dependency map insertion order yields an identical `LockGraph`). 5. In `examples/npm/npm/lock.ergo`, implement canonical JSON lockfile encoding/decoding (`FormatLock(g LockGraph) string`, `ParseLock(text string) LockGraph fails BadLock`) using `std/json`, held by `law LockIsAFixedPoint(seed int)` (`ParseLock(FormatLock(g)) == g` and `FormatLock(ParseLock(FormatLock(g))) == FormatLock(g)`). 6. Create `examples/npm/cmd/lnpm/main.ergo` implementing `lnpm resolve --registry-json JSON --deps-json JSON` (printing canonical lock JSON and exit 0, or error to stderr and exit 1 on `Unsolvable` / bad input) with two golden `cases/` (`resolve` and `unsolvable`). 7. Add mutant rows `examples-npm-semver-caret-zero-major`, `examples-npm-resolve-picks-incompatible`, and `examples-npm-lock-drops-integrity` in `examples/npm/testdata/mutants.json`, killed by the three laws. 8. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
examples/render/ergo.mod:1-5; examples/render/go.mod:1-10; examples/render/tags:1-2; examples/render/cmd/render/main.ergo:1-60; std/json/native.ergo:1-80.

## Writable
examples/npm/ergo.mod, examples/npm/go.mod, examples/npm/tags, examples/npm/README.md, examples/npm/npm/semver.ergo, examples/npm/npm/resolve.ergo, examples/npm/npm/lock.ergo, examples/npm/cmd/lnpm/main.ergo, examples/npm/cases/resolve/args, examples/npm/cases/resolve/expected.out, examples/npm/cases/resolve/expected.status, examples/npm/cases/unsolvable/args, examples/npm/cases/unsolvable/expected.err, examples/npm/cases/unsolvable/expected.out, examples/npm/cases/unsolvable/expected.status, examples/npm/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/npm && ../../bin/ergo lint ./npm && ../../bin/ergo lint ./cmd/lnpm && ../../bin/ergo fmt --check ./npm ./cmd/lnpm'`
2. `sh -c 'cd examples/npm && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/mutants -check-apply examples/npm`
4. `m=$(mktemp /tmp/gf-exnpm-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^examples-npm-(semver|resolve|lock)-' examples/npm 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples npm`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:112 (shared package/store discipline) and research/WORK-STORE-1209/owner.md:1-15 (owner request for an in-repo pure-Ergo npm package-manager example).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
