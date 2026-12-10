Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# MODFETCH-NATIVE-GET (branch ember/modfetch-native-get, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
Package `compiler/toolchain` (imported by `compiler/cmd/tooldump`) implements pure-Ergo Minimal Version Selection (`ResolveMVS` in `compiler/toolchain/mvs.ergo`, held by `law MvsResolutionIsDeterministic`) and module-proxy + `sumdb` zip fetching, `h1:` dirhash verification, and atomic read-only staging into `<cache>/pkgs/mods/<escaped-mod>@<ver>-<h1>/` (`FetchModule` in `compiler/toolchain/modfetch.ergo`, held by `law FetchedModuleMatchesSumDBAndGoSum` and `law TamperedZipOrNoteLeavesStoreUnchanged`).

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f compiler/toolchain/mvs.ergo ] && [ -f compiler/toolchain/modfetch.ergo ] || { echo 'missing compiler/toolchain/mvs.ergo or modfetch.ergo'; exit 1; }; } && { git grep -F 'MvsResolutionIsDeterministic' -- compiler/toolchain/ >/dev/null || { echo 'missing MvsResolutionIsDeterministic in compiler/toolchain/'; exit 1; }; } && { git grep -F 'FetchedModuleMatchesSumDBAndGoSum' -- compiler/toolchain/ >/dev/null || { echo 'missing FetchedModuleMatchesSumDBAndGoSum in compiler/toolchain/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-modfetch.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])(MvsResolutionIsDeterministic|FetchedModuleMatchesSumDBAndGoSum|TamperedZipOrNoteLeavesStoreUnchanged)\$" ./toolchain' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?MvsResolutionIsDeterministic([[:space:]]|$)/{a=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?FetchedModuleMatchesSumDBAndGoSum([[:space:]]|$)/{b=1} /^ok (law|test) ([A-Za-z0-9_]+[.])?TamperedZipOrNoteLeavesStoreUnchanged([[:space:]]|$)/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `ls compiler/toolchain/mvs.ergo compiler/toolchain/modfetch.ergo` -> `No such file or directory`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/toolchain/sumdb.ergo:1-220 (`VerifyNote`, `ProveRecord`, `VerifierKey`), compiler/toolchain/toolchain.ergo:1-220 (`PlanZipEntries`, `EscapeModulePath` or zip validation helpers), and compiler/cmd/tooldump/main.ergo:1-120. 2. Create `compiler/toolchain/mvs.ergo` (pure Ergo, zero `import go`): define `type ModVer { Path string, Version string }`, semver comparison `CompareSemver(a string, b string) int`, and `ResolveMVS(roots []ModVer, reqs Map[ModVer, []ModVer]) []ModVer fails ToolchainError` selecting for every reachable module path the maximum required semantic version in sorted path order. Place `law MvsResolutionIsDeterministic(seed int)` beside `ResolveMVS` proving order-independence under permuted root/requirement lists and monotonic maximum-version selection against a brute-force fixed-point oracle. 3. Create `compiler/toolchain/modfetch.ergo`: define an operation type `ProxySource` (`FetchMod(path, ver) string fails ToolchainError`, `FetchZip(path, ver) string fails ToolchainError`, `LookupSumDB(path, ver) SumProof fails ToolchainError`) with an in-memory provider and an `http` client provider; compute Go `h1:` zip dirhash (`sha256` over sorted `<sha256hex>  <relpath>\n` lines of zip files after verifying every zip entry starts with `<path>@<ver>/` and contains no `..` or symlink escape); verify `VerifyNote` and `ProveRecord` (`sumdb.ergo`) plus optional expected `ergo.sum`/`go.sum` line; unpack read-only files (`0444`) into `<cache>/staging/<tmp>/` under `fs.Files` (`fs.NewTestHost()` in `TestAmbient` laws) and atomically `Rename` to `<cache>/pkgs/mods/<escaped>@<ver>-<h1-hex>/` (returning the existing verified path on cache hit). Place `law FetchedModuleMatchesSumDBAndGoSum(seed int)` and `law TamperedZipOrNoteLeavesStoreUnchanged(seed int)` beside `FetchModule`. 4. Add a `"mvs"` request dispatch arm in `compiler/cmd/tooldump/main.ergo` calling `toolchain.ResolveMVS` so `tooldump` exercises the new exports without breaking existing `-probe` or `-req` arms. 5. Add mutant rows `selfhost-toolchain-mvs-picks-lower`, `selfhost-toolchain-modfetch-skips-dirhash`, `selfhost-toolchain-modfetch-skips-sumdb`, and `selfhost-toolchain-modfetch-zip-prefix` in `compiler/toolchain/testdata/mutants.json`, all killed by the new laws. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
compiler/toolchain/sumdb.ergo:1-220; compiler/toolchain/toolchain.ergo:1-220; compiler/cmd/tooldump/main.ergo:1-120; docs/specs/native-backend/architecture.md:619-645.

## Writable
compiler/toolchain/mvs.ergo, compiler/toolchain/modfetch.ergo, compiler/toolchain/testdata/mutants.json, compiler/cmd/tooldump/main.ergo, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./toolchain && ../bin/ergo lint ./cmd/tooldump && ../bin/ergo fmt --check ./toolchain ./cmd/tooldump'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./toolchain'`
3. `go run ./scripts/mutants -check-apply compiler/toolchain`
4. `m=$(mktemp /tmp/gf-modfetch-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^selfhost-toolchain-(mvs|modfetch)-' compiler/toolchain 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b Go tool deletion — pure-Ergo `ergo get` module fetch without `go get`) and NORTH_STAR.md:112 (shared content-addressed cache under 10 GiB cap).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
