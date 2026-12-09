Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-SQLITE-LAW-DIRS-ARE-REMOVED (branch ember/atlas-sqlite-law-dirs-are-removed, base 36788abccf49de8e56280a8c753ba06575af8da3 = origin branch wf10/atlas-sqlite-dirs-base (main 501 merged with the two accepted Atlas heads: the WAL-dir fix ce0c17ace and the cache-write meter ed73b7c9b))

## Why
One run of the sqlite laws of modules/atlas leaves hundreds of directories behind in TMPDIR: at the base, `ergo test --fresh ./sqlite` with a private TMPDIR passes (PASS, 26 tests) and leaves 601 entries, all named atlas-sqlite-wal-*. They come from freshWALDir (modules/atlas/sqlite/store.ergo), which the laws call through nextVerifyDBPath and runAgreesWithMemory (verify.ergo) and OpenSession (paths_tests.ergo). A box that runs these laws all day fills /tmp (the WAL-dir unit before this one fixed the same leak for modules/atlas/serve and named this one in its Left). After this unit a run of the sqlite laws leaves nothing in TMPDIR.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
d=$(mktemp -d /tmp/eb-atlasdirs.XXXXXX) && mkdir -p "$d/tmp" && { TMPDIR="$d/tmp" ERGO_LAWCACHE=off sh -c 'cd modules/atlas && ../../bin/ergo test --fresh ./sqlite' > "$d/log" 2>&1; r=$?; grep -E '^(PASS|FAIL)' "$d/log"; left=$(ls -A "$d/tmp" | grep -c .); echo "test exit $r; entries left in the private TMPDIR: $left"; ls -A "$d/tmp" | head -n 5; [ "$r" = 0 ] && grep -q -E '^PASS \([1-9][0-9]* tests\)' "$d/log" && [ "$left" = 0 ]; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: exit 1, "test exit 0; entries left in the private TMPDIR: 601" after "PASS (26 tests)" (the root's run at the base). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
First find and state the cause: freshWALDir caches its directory in the Ref lawWALDir, yet one run leaves 601 directories, so most calls do not see the cached value (which runs do not share the Ref: a process per law case, a Ref reset per case, or something else). Say which in the hand-back, with the line that shows it; The rule to build: a directory a law makes is removed by the law run that made it, once its last use ends, the way checkWalStoreCloseRemovesDir already does it (store.ergo, root.RemoveAll). Where a cached open store (agreeCachedStore, sqlCachedStore) lives in the directory, close that store before the directory goes; a cache that cannot outlive its directory is dropped, not kept pointing at a removed path; If the cause is that every case runs in its own process, a per-process cache buys nothing: remove freshWALDir's cache and have each caller make and remove its own directory; One law beside the declaration it is about (S115), modelled on WalStoreCloseRemovesDir: after a law body that takes a directory through each of the three callers' paths ends, that directory is not on disk. Rows named atlas-sqlite-law-dirs-* in modules/atlas/testdata/mutants.json (at least two: the removal dropped on the verify path, the removal dropped on the paths-test path), each killed by that law; run them fresh once; No law is deleted, skipped or weakened, and no case count is lowered, to make the Done pass; the 26 tests stay 26 or more

## Read first
modules/atlas/sqlite/store.ergo: freshWALDir, lawWALDir, checkWalStoreCloseRemovesDir and the law WalStoreCloseRemovesDir; modules/atlas/sqlite/verify.ergo: nextVerifyDBPath, cleanupVerifyDB, runAgreesWithMemory; modules/atlas/sqlite/paths_tests.ergo: OpenSession and where its session closes; the row atlas-sqlite-wal-dir-kept in modules/atlas/testdata/mutants.json as the model of a row

## From the root
FOR THE EXE BOX (bite-cristian, Linux), one unattended turn. Run the Done at the base FIRST and quote its last lines; if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command (the box is shared). Run the Done with a private TMPDIR exactly as written: do not point it at a directory you clean yourself afterwards. Accept line 4 is red at the base for the unit's own reason ("0 judged": the rows do not exist yet).

## Writable
modules/atlas/sqlite/store.ergo, modules/atlas/sqlite/verify.ergo, modules/atlas/sqlite/paths_tests.ergo, modules/atlas/testdata/mutants.json, modules/atlas/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/atlas && ../../bin/ergo lint ./sqlite && ../../bin/ergo lint ./serve && ../../bin/ergo fmt --check ./sqlite ./serve'`
2. `sh -c 'cd modules/atlas && ../../bin/ergo test --fresh -j 2 ./sqlite ./serve'`
3. `go run ./scripts/mutants -check-apply modules/atlas`
4. `m=$(mktemp /tmp/eb-atlasm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^atlas-sqlite-law-dirs-' modules/atlas 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
6. `sh -c 'go run ./scripts/examples -modules atlas 2>&1 | tail -n 4'`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
