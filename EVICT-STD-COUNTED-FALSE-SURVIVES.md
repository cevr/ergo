Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EVICT-STD-COUNTED-FALSE-SURVIVES (branch ember/evict-std-counted-false-survives, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
In `compiler/evict/evict.ergo`, `SharedSnapshotInodeCountsOnce` exercises store trees where an inode under `std/` was already visited earlier in the same `Measure` walk (and/or across two hard-linked `std/` snapshot entries), so mutating `let counted = w.inodes.Get(k) != option.None` at `evict.ergo:726` to `let counted = false` (ledger row `evict-std-inode-recounted`) is killed fresh.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
m=$(mktemp /tmp/eb-evictm.XXXXXX) && { { grep -F 'evict-std-inode-recounted' compiler/evict/testdata/mutants.json >/dev/null || { echo 'missing row evict-std-inode-recounted in compiler/evict/testdata/mutants.json'; exit 1; }; } && go run ./scripts/mutants -fresh -workers 2 -run '^evict-std-inode-recounted$' compiler/evict 2>&1 | tee "$m" && grep -E '^mutants: 1 judged: 1 killed$' "$m" && rm -f "$m"; }
```
Red at the base: READ compiler/evict/evict.ergo:715-735,765-915 and compiler/evict/testdata/mutants.json at 838e044cd658a111277519302921092f33144d8d (confirming state.md:2980): `evict.ergo:726` computes `let counted = w.inodes.Get(k) != option.None`, and `SharedSnapshotInodeCountsOnce` (`:771`) never seeds two `std/` entries or an earlier-walked `content/`/`toolchain/` entry sharing the same `(Dev, Ino)` that reaches line 726 with `k` already in `w.inodes`, so `let counted = false` survives.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/evict/evict.ergo:255-320` (the order `Measure` walks `Kind` roots into `w`), `:705-745` (`stdEntries` / line 726 `let counted = w.inodes.Get(k) != option.None`), and `:765-935` (`SharedSnapshotInodeCountsOnce` and its seeded `memory.Disk` generator). 2. Update the seeded store generator in `SharedSnapshotInodeCountsOnce` so seeded cases include files under `std/` (specifically the flat/untagged `std/` path that hits line 726) sharing an inode `(Dev, Ino)` with an item walked earlier in `Measure` (or another flat `std/` file), so `Measure`'s total bytes only equal `uniqueBytes` when `counted` zeroes the second link's `Bytes`. 3. Format `compiler/evict/evict.ergo` with `bin/ergo fmt` and add ledger row `evict-std-inode-recounted` (`from`: `\t\tlet counted = w.inodes.Get(k) != option.None\n`, `to`: `\t\tlet counted = false\n`, killer `compiler/evict:SharedSnapshotInodeCountsOnce`) to `compiler/evict/testdata/mutants.json`. 4. Run done_cmd and accept_cmds.

## Read first
compiler/evict/evict.ergo:255-325,705-935; compiler/evict/testdata/mutants.json:1-90.

## From the root
Strengthen the law; do not relax it so the row dies another way. If the mutant is equivalent (no input of the law can tell the two apart), say so with the reason and hand back with nothing changed.

## Writable
compiler/evict/evict.ergo, compiler/evict/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./evict && ../bin/ergo fmt --check ./evict'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./evict'`
3. `go run ./scripts/mutants -check-apply compiler/evict`
4. `m=$(mktemp /tmp/eb-evicta.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^evict-std-inode-recounted$' compiler/evict 2>&1 | tee "$m" && grep -E '^mutants: 1 judged: 1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md lines 22-24 (every branch of a law's invariant kills its semantic mutant) and NORTH_STAR.md line 91 (Measured implementation evidence).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
