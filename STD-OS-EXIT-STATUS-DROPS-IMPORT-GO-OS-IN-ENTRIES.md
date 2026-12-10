Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-OS-EXIT-STATUS-DROPS-IMPORT-GO-OS-IN-ENTRIES (branch ember/std-os-exit-status-drops-import-go-os-in-entries, base 67cfeba7a4463a4a86d05f571ad02ebfd0508447 = origin wf10/ember-nb2-judgecmd: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`std/os/os.ergo` exports `func ExitStatus(code int) fails Exit` (returning cleanly when `code == 0`, failing `Exit{Code: parsed, Message: ""}` when `code` is in `1..125` or `129..192`, and `Exit{Code: 1, Message: ""}` otherwise, so every scope's cleanup runs per `docs/spec/stdlib.md:2795`), documented in `docs/spec/stdlib.md`, proved by `law ExitStatusReturnsZeroAndMapsNonZeroToCode` and 2 fresh-killed `^os-exit-status-` mutant rows in `std/os/testdata/mutants.json`; `compiler/nb2/cmd/agreejudge/main.ergo` drops `import go goos os` and `go.Foreign` in favor of `try os.ExitStatus(judgecmd.Run(os.Process.Args()))`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ExitStatusReturnsZeroAndMapsNonZeroToCode' -- std/os/ >/dev/null || { echo 'missing ExitStatusReturnsZeroAndMapsNonZeroToCode in std/os/'; exit 1; }; } && { ! git grep -nE '^import go ' -- compiler/nb2/cmd/agreejudge/ || { echo 'import go remains in compiler/nb2/cmd/agreejudge/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-osexit.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])ExitStatusReturnsZeroAndMapsNonZeroToCode\$" ./os && cd ../compiler && ../bin/ergo build -o '"$d"'/agreejudge ./nb2/cmd/agreejudge' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ExitStatusReturnsZeroAndMapsNonZeroToCode([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted judgecmd head (67cfeba7a4): `git grep -n '^import go ' -- compiler/nb2/cmd/agreejudge/` -> `compiler/nb2/cmd/agreejudge/main.ergo:9:import go goos os` (`goos.Exit(judgecmd.Run(os.Process.Args()))` at line 18); `git grep -n '^func ExitStatus' -- std/os/` -> nothing.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/os/os.ergo:45-65` (`Exit`, `Code`, `ParseCode`), `docs/spec/stdlib.md:2790-2805` (Rule 3: `os.Exit` is a failure in the row, never a call that skips scope cleanup!), `compiler/cmd/ergo/main.ergo:29-38, 69-77`, and `compiler/nb2/cmd/agreejudge/main.ergo:1-20`. 2. In `std/os/os.ergo` right after `Code`, declare `func ExitStatus(code int) fails Exit`: if `code == 0 { return }`; `let parsed = ParseCode(code) catch { case Unsatisfied: return Exit{Code: 1, Message: ""} }`; `return Exit{Code: parsed, Message: ""}`. 3. Add `law ExitStatusReturnsZeroAndMapsNonZeroToCode(code int)` beside `ExitStatus` testing `code == 0` (returns without failure), `1..125` and `129..192` (fails `Exit{Code: Code(code), Message: ""}`), and out-of-range values `-5`, `126`, `127`, `128`, `193`, `255` (fails `Exit{Code: 1, Message: ""}`), plus 2 rows `os-exit-status-zero-fails` and `os-exit-status-out-of-range-clamps-wrong` in `std/os/testdata/mutants.json`. 4. Document `os.ExitStatus(code int) fails os.Exit` in `docs/spec/stdlib.md:2795`. 5. In `compiler/nb2/cmd/agreejudge/main.ergo`, remove `import go goos os` and `| go.Foreign`, change `func main()` to `func main() fails os.Exit needs os.Ambient`, and replace `goos.Exit(...)` with `try os.ExitStatus(judgecmd.Run(os.Process.Args()))`; in `compiler/cmd/ergo/main.ergo` replace both 8-line `ParseCode` exit blocks with `try os.ExitStatus(code)`.

## Read first
std/os/os.ergo:45-65; docs/spec/stdlib.md:2790-2805; compiler/nb2/cmd/agreejudge/main.ergo:1-20; compiler/cmd/ergo/main.ergo:20-80.

## From the root
Shares files with: STD-UTF8-EXPORTS-IS-PUNCT-AND-IS-SYMBOL (shares docs/spec/stdlib.md). Keep to your ranges; move and reformat nothing.

## Writable
std/os/os.ergo, std/os/testdata/mutants.json, docs/spec/stdlib.md, compiler/nb2/cmd/agreejudge/main.ergo, compiler/cmd/ergo/main.ergo. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./os && ../bin/ergo fmt --check ./os'`
2. `sh -c 'cd compiler && ../bin/ergo lint ./nb2/cmd/agreejudge && ../bin/ergo fmt --check ./nb2/cmd/agreejudge'`
3. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./os'`
4. `go run ./scripts/mutants -check-apply std/os`
5. `m=$(mktemp /tmp/gf-osexit-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^os-exit-status-' std/os 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go imports), docs/spec/stdlib.md:2795 (`os.Exit` runs all scope cleanups), and wf10 state.md 2026-12-10T13:37:43Z (`STD-OS-EXITS-WITH-A-CODE` owed).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
