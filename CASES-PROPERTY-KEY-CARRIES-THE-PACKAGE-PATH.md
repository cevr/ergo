Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# CASES-PROPERTY-KEY-CARRIES-THE-PACKAGE-PATH (branch ember/cases-property-key-carries-the-package-path, base eee353a3c02c45d9fdd03cc5a8a54a469aec840d = main 508 (eee353a3c0, landed 16:39Z on 12-11))

## Why
`cmd/ergo` (`casestore.go`, `test.go`, `evaluated.go`, `affected.go`) passes the analyzed package's module-qualified import path (`l.analysis.Root().Path`, e.g. `example.com/m/sub`, not `pkg.Path` which is `"main"` for root-checked packages) to `lawledger.PropertyKey` when recording and pruning `ergo.cases`, and checks `PropertyKey(pkgPath, label)` first with legacy fallback to `PropertyKey("main", label)` when loading stored cases (matching `compiler/cmd/ergo/test_cmd.ergo:553-556`). Two sibling packages in one module with same-named laws no longer collide in `ergo.cases`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q 'func TestCasesStoreSeparatesSiblingPackages(' -- cmd/ergo/casestore_test.go || { echo 'missing TestCasesStoreSeparatesSiblingPackages'; exit 1; }; } && t=$(mktemp /tmp/cases-key-done.XXXXXX) && { go test -count=1 -timeout 10m -v -run '^TestCasesStore' ./cmd/ergo > "$t" 2>&1; grep -E '^(--- |ok|FAIL|panic)' "$t" | cut -c1-200; grep -q -E '^--- PASS: TestCasesStoreSeparatesSiblingPackages ' "$t" && ! grep -q -E '^--- FAIL' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: READ in /workspaces/.work/ergo/plan-h (bd51a4b560) and parent `d1d2f4709b`: `cmd/ergo/test.go:383` and `cmd/ergo/evaluated.go:46,68` pass `l.analysis.Root().Package` (`*check.Package`, whose `.Path` is `"main"`, as `cmd/ergo/casestore_test.go:98` hardcodes `lawledger.PropertyKey("main", "law Bound")`!) instead of `l.analysis.Root().Path` (`internal/stage0front/packages.go:18`, the package's module-qualified import path). As a result, `pkgA:law:Same` and `pkgB:law:Same` in one module both write `main.law Same` into `ergo.cases` and overwrite/replay each other's tapes.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
Stacked on `CMD-STORED-CASES-UNREADABLE-FILE-REFUSES` (`d1d2f4709b5123ea041dcd38371add5d1e4c36e4`). HOOKS: `loadStoredCasesForPkg` (`cmd/ergo/casestore.go:65`), `updateCasesStore` (`cmd/ergo/casestore.go:107`), `cmd/ergo/test.go:383`, `cmd/ergo/evaluated.go:46,68`, and `cmd/ergo/affected.go:400,418`. 1. Read `internal/stage0front/packages.go:15-35` (`LoadedPackage.Path` vs `LoadedPackage.Package.Path`), `cmd/ergo/casestore.go:40-185, 275-325`, and `compiler/cmd/ergo/test_cmd.ergo:545-575` (which already reads `PropertyKey(pkgPath, label)` then fallback `PropertyKey("main", label)`). 2. Pass the real module-qualified `pkgPath string` (from `l.analysis.Root().Path` in `test.go` and `evaluated.go`, and the package import path in `affected.go` / `--prune-cases` in `casestore.go`) into `loadStoredCasesForPkg(target, pkgPath, pkg)` and `updateCasesStore(target, pkgPath, pkg, ...)`: when writing/updating, use `lawledger.PropertyKey(pkgPath, ...)` (`pkgPath` falling back to `pkg.Path` only when `pkgPath == ""`); when loading/pruning, match `lawledger.PropertyKey(pkgPath, label)` first and fall back to `lawledger.PropertyKey("main", label)` only when no entry exists under `pkgPath` so legacy `main.*` entries in existing `ergo.cases` files still replay and prune cleanly. 3. Update existing assertions in `cmd/ergo/casestore_test.go` where needed and add `TestCasesStoreSeparatesSiblingPackages` (two packages `a` and `b` in one module both declaring `law Bound(x int)` with distinct failing counterexamples in `ergo.cases` neither overwrite nor cross-replay each other, while a legacy `main.law Bound` entry still replays; why a Go test: tests Stage 0's `cmd/ergo` CLI adapter). Add ledger row `cases-key-drops-pkg-path` in `cmd/ergo/testdata/mutants.json`.

## Read first
cmd/ergo/casestore.go:40-185, cmd/ergo/casestore.go:275-325, cmd/ergo/test.go:375-395, cmd/ergo/evaluated.go:40-75, cmd/ergo/affected.go:395-425, compiler/cmd/ergo/test_cmd.ergo:545-575

## From the root
Base on origin wf10-keep/base (main 508). The planner saw the Done red at bd51a4b560, an older tree: run it once first; green at the base = stop and say so.

## Writable
cmd/ergo/casestore.go, cmd/ergo/casestore_test.go, cmd/ergo/test.go, cmd/ergo/evaluated.go, cmd/ergo/affected.go, cmd/ergo/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./cmd/ergo`
2. `t=$(mktemp /tmp/cases-key-acc.XXXXXX) && { go test -count=1 -timeout 15m -v -run '^TestCasesStore' ./cmd/ergo > "$t" 2>&1; grep -E '^(--- FAIL|ok|FAIL|panic)' "$t" | cut -c1-200; ! grep -q -E '^--- FAIL' "$t" && grep -q -E '^ok[[:space:]]' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }`
3. `go run ./scripts/mutants -check-apply cmd/ergo`
4. `m=$(mktemp /tmp/cases-key-mut.XXXXXX) && { go run ./scripts/mutants -fresh -workers 2 -run '^cases-key-drops-pkg-path$' cmd/ergo 2>&1 | tee "$m"; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; rm -f "$m"; [ $rc -eq 0 ]; }`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Two sibling packages in one module get distinct `<importPath>.<label>` keys in `ergo.cases`; legacy `main.<label>` entries still load; `cases-key-drops-pkg-path` killed fresh.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
