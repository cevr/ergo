Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-SERVE-LAW-LEAKS-ITS-WAL-DIR (branch ember/atlas-serve-law-leaks-its-wal-dir, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
`modules/atlas/sqlite.NewWALStore` allocates a per-instance temporary directory stored on `WALStore` and `CloseWAL` removes that directory after closing the SQLite DB, so `SqliteBootReconcilesIdempotently` (and a direct WAL lifecycle law `WalStoreCloseRemovesDir`) leaves zero `atlas-sqlite-wal-*` directories in `TMPDIR`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
d=$(mktemp -d /tmp/eb-atlaswal.XXXXXX) && { { grep -F 'WalStoreCloseRemovesDir' modules/atlas/sqlite/store.ergo >/dev/null || { echo 'missing law WalStoreCloseRemovesDir in modules/atlas/sqlite/store.ergo'; exit 1; }; } && mkdir -p "$d/tmp" && TMPDIR="$d/tmp" ERGO_LAWCACHE=off sh -c 'cd modules/atlas && ../../bin/ergo test --fresh -k "(^|[.])(WalStoreCloseRemovesDir|SqliteBootReconcilesIdempotently)\$" ./sqlite ./serve' 2>&1 | tee "$d/log" && awk '/^ok (law|test) .*WalStoreCloseRemovesDir/{a=1} /^ok law .*SqliteBootReconcilesIdempotently/{b=1} {print} END{exit !(a && b)}' "$d/log" && test -z "$(ls -A "$d/tmp")" && rm -rf "$d"; }
```
Red at the base: READ modules/atlas/sqlite/store.ergo:17-20,58-65,78-87,450-464 at 838e044cd658a111277519302921092f33144d8d: `freshWALDir()` calls `os.MkdirTemp("", "atlas-sqlite-wal-*")` into global `lawWALDir` and never removes it, while `CloseWAL(w WALStore)` only calls `db.Close()`, leaving `atlas-sqlite-wal-*` in `TMPDIR` after `ergo test modules/atlas/serve`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/atlas/sqlite/store.ergo:16-88` and `:450-540`, plus `modules/atlas/serve/boot.ergo:454-495`. 2. Add `dir string` to `WALStore` (`store.ergo:17-20`), replace the process-global `lawWALDir` / `freshWALDir` leak with a per-`NewWALStore()` `os.MkdirTemp("", "atlas-sqlite-wal-*")` directory (removing `dir` on open failure), and in `CloseWAL(w WALStore)` (`store.ergo:79-87`) remove `w.dir` via `os.RemoveAll(w.dir)` after `db.Close()` (even if `db.Close()` fails, remove `w.dir` before propagating the failure). 3. Add a law/test `WalStoreCloseRemovesDir` in `modules/atlas/sqlite/store.ergo` checking that opening a `NewWALStore()`, writing/reading, and calling `CloseWAL()` removes its directory from disk (`os.Stat` reports not-exist). 4. Format with `bin/ergo fmt`, add mutant row `atlas-sqlite-wal-dir-kept` (skipping `os.RemoveAll(w.dir)` in `CloseWAL`) to `modules/atlas/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
modules/atlas/sqlite/store.ergo:1-95,448-545; modules/atlas/serve/boot.ergo:454-495.

## From the root
Two other workers touch files near yours on other branches: one adds laws under modules/atlas/subagent and modules/atlas/unitrun (the module ledger and ergo.cases merge by rows and lines: add yours, leave the rest), and one may rename or re-type Close across std (STD-CLOSE-IS-A-RELEASE-OR-ANOTHER-NAME): keep your change to what CloseWAL removes, and do not rename it.

## Writable
modules/atlas/sqlite/store.ergo, modules/atlas/testdata/mutants.json, modules/atlas/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/atlas && ../../bin/ergo lint ./sqlite && ../../bin/ergo lint ./serve && ../../bin/ergo fmt --check ./sqlite ./serve'`
2. `sh -c 'cd modules/atlas && ../../bin/ergo test --fresh -j 2 ./sqlite ./serve'`
3. `go run ./scripts/mutants -check-apply modules/atlas`
4. `m=$(mktemp /tmp/eb-atlasm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^atlas-sqlite-wal-dir-' modules/atlas 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves NORTH_STAR.md line 89 (Completed owned cleanup) and AGENTS.md lines 22-24 (law/test paired with mutant `atlas-sqlite-wal-dir-kept`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
