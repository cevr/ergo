Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-SQLITE-STORE-DROPS-IMPORT-GO-OS (branch ember/atlas-sqlite-store-drops-import-go-os, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
modules/sqlite/sqlite/files.ergo (the SQLite adapter package) exports `TempDirMissing(dir string) bool needs go.Foreign`, and modules/atlas/sqlite/store.ergo replaces `os.MkdirTemp`, `os.OpenRoot`/`RemoveAll`, and `root.Lstat` with `sqlite.TempDir`, `sqlite.RemoveTempDir`, and `sqlite.TempDirMissing`, removing `import go os` (and unused `import filepath`) from modules/atlas/sqlite/store.ergo so `foreign-outside-adapter` reports 0 findings in `modules/atlas` (returning the root ceiling from 8 > 7 back to 7 <= 7) while `law WalStoreChecks.WalStoreCloseRemovesDir` and row `atlas-sqlite-wal-dir-kept` stay green and killed.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ ! git grep -E '^[[:space:]]*import go ' -- modules/atlas/sqlite/store.ergo >/dev/null || { echo 'import go still in modules/atlas/sqlite/store.ergo'; exit 1; }; } && { git grep -F 'func TempDirMissing(' -- modules/sqlite/sqlite/files.ergo >/dev/null || { echo 'missing TempDirMissing in modules/sqlite/sqlite/files.ergo'; exit 1; }; } && sh -c 'cfg=$(mktemp /tmp/atlas-foa.XXXXXX.json) && printf "{\"version\":1,\"rules\":{\"foreign-outside-adapter\":{\"severity\":\"error\"}}}\n" >"$cfg" && cd modules/atlas && ../../bin/ergo lint --lint-config "$cfg" ./sqlite; rc=$?; rm -f "$cfg"; [ "$rc" -eq 0 ] && ../../bin/ergo test --fresh --filter "WalStoreCloseRemovesDir" ./sqlite'
```
Red at the base: RAN & READ at base a7d3a2b95b: `modules/atlas/sqlite/store.ergo:6` has `import go os` alongside `type WalStoreChecks` (:114), causing `foreign-outside-adapter` 8 > 7 (`known-reds.md` 2026-12-10T13:24:52Z: `modules/atlas/sqlite/store.ergo`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/sqlite/sqlite/files.ergo:1-45 and modules/atlas/sqlite/store.ergo:1-177. 2. In `modules/sqlite/sqlite/files.ergo`, add `func TempDirMissing(dir string) bool needs go.Foreign` moving `walDirMissing`'s exact `os.OpenRoot(filepath.Dir(dir))` + `root.Lstat(filepath.Base(dir))` + `os.IsNotExist` check from `modules/atlas/sqlite/store.ergo:130-142` into the SQLite adapter package (and add a law or test + mutant row in `modules/sqlite` if `modules/sqlite` tests `TempDir`/`RemoveTempDir`, or verify `atlas-sqlite-wal-dir-kept` in `modules/atlas` kills `CloseWAL` dropping `removeWALDir`). 3. In `modules/atlas/sqlite/store.ergo`: remove `import filepath` and `import go os` (:5-6); in `NewWALStore` (:61-65) call `sqlite.TempDir("atlas-sqlite-wal-*")` catching `sql.Other as e` -> `WALStore{db: option.None, err: "mkdirtemp: " + e.Message, dir: ""}` (matching `freshWALDir` at `store.ergo:546`!); in `removeWALDir` (:86-93) call `if dir != "" { sqlite.RemoveTempDir(dir) }` (keep `if w.dir != "" {
		removeWALDir(w.dir)
	}` at lines 105-107 unchanged so `atlas-sqlite-wal-dir-kept` in `modules/atlas/testdata/mutants.json` continues to apply!); in `walDirMissing` (:130) delegate to `sqlite.TempDirMissing(dir)`. 4. Run `bin/ergo fmt`, Done, and every accept line.

## Read first
modules/sqlite/sqlite/files.ergo:1-45; modules/atlas/sqlite/store.ergo:1-177, 540-553; modules/atlas/testdata/mutants.json.

## Writable
modules/sqlite/sqlite/files.ergo, modules/sqlite/testdata/mutants.json, modules/atlas/sqlite/store.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/sqlite && ../../bin/ergo fmt --check ./sqlite && ../../bin/ergo check ./sqlite && ../../bin/ergo test --fresh ./sqlite'`
2. `sh -c 'cfg=$(mktemp /tmp/atlas-foa.XXXXXX.json) && printf "{\"version\":1,\"rules\":{\"foreign-outside-adapter\":{\"severity\":\"error\"}}}\n" >"$cfg" && cd modules/atlas && ../../bin/ergo fmt --check ./sqlite && ../../bin/ergo lint --lint-config "$cfg" ./sqlite; rc=$?; rm -f "$cfg"; [ "$rc" -eq 0 ] && ../../bin/ergo test --fresh ./sqlite'`
3. `go run ./scripts/mutants -check-apply modules/atlas`
4. `m=$(mktemp /tmp/atlas-wal-acc.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -memory 4GiB -run '^atlas-sqlite-wal-dir-' modules/atlas 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): NORTH_STAR.md:13 (Go is Stage-0 bootstrap only; retire import go) and known-reds.md:104 (foreign-outside-adapter 8 > 7 on modules/atlas/sqlite/store.ergo).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
