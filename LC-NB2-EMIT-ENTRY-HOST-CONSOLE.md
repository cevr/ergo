Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LC-NB2-EMIT-ENTRY-HOST-CONSOLE (branch ember/lc-nb2-emit-entry-host-console, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Native executables built through `compiler/nb2` whose `main` declares `needs io.Console` (including `func main() needs io.Console` and `func main() fails os.Exit needs io.Console`) lower and link without refusing with `emit entry: no func main() or func Main(argc int) int or string`, passing the host `io.Console` provider to `main` and flushing output on exit, proved by law `NativeEntryBindsHostConsole`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'NativeEntryBindsHostConsole' -- compiler/nb2/emit/ >/dev/null || { echo 'missing NativeEntryBindsHostConsole in compiler/nb2/emit/'; exit 1; }; } && d=$(mktemp -d /tmp/eb-con.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])NativeEntryBindsHostConsole\$" ./nb2/emit' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?NativeEntryBindsHostConsole([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: READ compiler/nb2/emit/entry.ergo at 838e044cd658a111277519302921092f33144d8d: `entry.ergo` refuses any `main` taking a capability parameter (`emit entry: no func main() or func Main(argc int) int or string`), and `NativeEntryBindsHostConsole` does not exist in `compiler/nb2/emit`.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/nb2/emit/entry.ergo`, `compiler/nb2/emit/entry_test.ergo`, `compiler/nb2/fromcheck/fromcheck.ergo`, and `std/io/io.ergo` (how host `io.Console` is constructed at program entry on the Go route). 2. In `compiler/nb2/fromcheck` (or `emit/entry.ergo`), when the entry package's `main` takes runtime capability `io.Console` (erased `Ambient` aside), synthesize an entry wrapper `func $entry_main()` (or bind the lowered `io.Console` host provider in `entry.ergo`) that constructs the host `io.Console` value, calls `main`, and preserves zero-leak `LinkedRC` accounting on both normal and `fails os.Exit` returns. 3. Add seeded law/property `NativeEntryBindsHostConsole` in `compiler/nb2/emit/entry_test.ergo` compiling and running seeded `func main() needs io.Console` and `func main() fails os.Exit needs io.Console` programs through `LinkedRC`, verifying stdout, stderr, exit status, and 0 leaked RC blocks. 4. Format with `bin/ergo fmt`, add `emit-entry-console-*` mutant rows to `compiler/nb2/emit/testdata/mutants.json`, and run done_cmd and accept_cmds (remember: `ergo lint` takes ONE path per call!).

## Read first
compiler/nb2/emit/entry.ergo:1-180; compiler/nb2/emit/entry_test.ergo:1-140; std/io/io.ergo:1-140.

## From the root
Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. NATIVE MAIN LINE. Two other workers touch compiler/nb2/fromcheck on other branches (one in expr.ergo's localType, one in the laws package): keep your fromcheck edit to the entry wrapper, in as few files as the fix allows, and name the functions you touched. The gap line on the Mac is `dash compiler/nb2/nb2gap.sh` (bash 3.2 refuses the script). The agreement run (nb2agree) is the root's, on Linux: do not wait for it.

## Writable
compiler/nb2/emit/entry.ergo, compiler/nb2/emit/entry_test.ergo, compiler/nb2/emit/testdata/mutants.json, compiler/nb2/fromcheck, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/emit && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/emit ./nb2/fromcheck'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/emit ./nb2/fromcheck'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/emit`
4. `m=$(mktemp /tmp/eb-conm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^emit-entry-console-' compiler/nb2/emit 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves docs/decisions.md line 49 (direct native backend compiles real CLI binaries with `func main() needs io.Console`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
