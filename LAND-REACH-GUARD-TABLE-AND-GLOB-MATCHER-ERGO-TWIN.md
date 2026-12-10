Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LAND-REACH-GUARD-TABLE-AND-GLOB-MATCHER-ERGO-TWIN (branch ember/land-reach-guard-table-and-glob-matcher-ergo-twin, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
New pure-Ergo package compiler/landreach has `ParseGuards(file string, text string) []Guard fails BadGuard`, `MatchGuard(g Guard, path string) (bool, string)`, `GuardCommand(g Guard, capture string) string`, `ScopeLine(line string) string`, and `ShellQuote(s string) string` porting scripts/land/reach/main.go:108-206, 405-425, and 518-527, held to the Go semantics and the repository's real scripts/land/reach.tsv rows by `law GuardGlobsCaptureAndScopeAsReach`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'GuardGlobsCaptureAndScopeAsReach' -- compiler/landreach/ >/dev/null || { echo 'missing GuardGlobsCaptureAndScopeAsReach in compiler/landreach/'; exit 1; }; } && { git grep -n 'func ParseGuards(' -- compiler/landreach/ >/dev/null || { echo 'missing ParseGuards in compiler/landreach/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-lreach.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])GuardGlobsCaptureAndScopeAsReach\$" ./landreach' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?GuardGlobsCaptureAndScopeAsReach([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): `ls compiler/landreach` -> `No such file or directory`; `git grep -n 'GuardGlobsCaptureAndScopeAsReach' -- compiler` -> nothing (scripts/land/reach/main.go is 528 lines of Go with no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/land/reach/main.go:108-206 (`guard`, `loadGuards`, `compileGlob`, `match`, `command`), :405-425 (`scope`), :518-527 (`shellQuote`), scripts/land/reach.tsv (26 lines), and scripts/land/reach/main_test.go:70-190. 2. Create compiler/landreach/guards.ergo: define `type BadGuard { Message string }`, `type Guard { Glob string, Cmd string }` (plus any pre-split segment slice). `ParseGuards(file string, text string) []Guard fails BadGuard` skips blank lines and lines whose trimmed text starts with `#`, splits on `"\t"` requiring exactly 2 non-blank fields (`"\(file):\(n): want GLOB<TAB>COMMAND"`), checks whether `Glob` has at least one single-segment `*` capture (a segment equal to `"**"` is NOT a capture), and refuses `strings.Contains(cmd, "{1}") && !captures` with `"\(file):\(n): command names {1} but \(strconv.Quote(glob)) captures nothing"`. 3. Implement `MatchGuard(g Guard, p string) (bool, string)` matching `compileGlob` by recursive or DP segment/byte matching (std/regex has no general submatch API): split `g.Glob` on `'/'` into pattern segments: a segment `"**"` at the end (`i == segs.Len()-1`) matches everything (`i == 0`) or `""` / `"/" + anything` after the prefix; a non-final `"**"` matches zero or more `"seg/"` folders (try leftmost longest first so the first `*` capture matches Go regexp's leftmost-greedy submatch); any other segment matches within one path component (`'*'` matches zero or more non-`'/'` bytes greedily and the FIRST `'*'` in `g.Glob` records `capture`; `'?'` matches one non-`'/'` byte; any other byte matches literally). `GuardCommand(g Guard, capture string) string` replaces every `"{1}"` in `g.Cmd` with `capture`. 4. Implement `ScopeLine(line string) string` (returns `line` unchanged when `strings.Contains(line, "MemoryMax=")`; else wraps in `"systemd-run --user --scope -q -p MemoryMax=" + mem + " -p MemorySwapMax=0 -E GOMAXPROCS=6 -- nice -n 19 " + line` with `mem = "24G"` when `line` contains `"selfhostcheck"` or `"nb2agree"`, else `"8G"`) and `ShellQuote(s string) string` (exact port of main.go:519-527). 5. Write `law GuardGlobsCaptureAndScopeAsReach(seed uint64)` checking: (a) seeded globs with `**`, `*`, `?` and literal segments against matching and non-matching paths (verifying first-`*` capture, `{1}` substitution, refusal of `{1}` when only `**` is present, `#` comments, bad tab counts); (b) `ScopeLine` idempotence on pre-scoped `MemoryMax=` lines, 24G on `selfhostcheck`/`nb2agree`, 8G otherwise; (c) `ShellQuote` on empty, safe, space-containing, and single-quote-containing strings. 6. Add mutant rows `landreach-guards-double-star-captures`, `landreach-guards-scope-wraps-twice`, `landreach-guards-heavy-8g`, and `landreach-guards-star-crosses-slash` in compiler/landreach/testdata/mutants.json, all killed by the law. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
scripts/land/reach/main.go:108-206, 405-425, 518-527; scripts/land/reach.tsv:1-26; scripts/land/reach/main_test.go:70-190.

## From the root
This package gets its caller in the next unit (the reach command's entry in Ergo, stacked on your head): export exactly the five functions the brief names, so that unit can import them. Until then the package is a known site of the orphan-package lint rule; add nothing to any ratchet file.

## Writable
compiler/landreach/guards.ergo, compiler/landreach/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./landreach && ../bin/ergo fmt --check ./landreach'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./landreach'`
3. `go run ./scripts/mutants -check-apply compiler/landreach`
4. `m=$(mktemp /tmp/gf-lreach-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^landreach-guards-' compiler/landreach 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: port scripts/land to pure Ergo).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
