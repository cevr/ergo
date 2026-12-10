Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-WORK-CORE-READS-NO-LANGUAGE-ERGO-TWIN (branch ember/hygiene-work-core-reads-no-language-ergo-twin, base d180368d0a09f7467ee891a01a4163bb3a2ae7ea = origin wf10/ember-hyg-all2, accepted)

## Why
compiler/hygiene/language_seam.ergo has `func WorkCoreLanguageFindings(name string, text string, stdDirs []string) []string`, the Ergo twin of internal/residue/language_seam.go (`WorkCoreReadsNoLanguage`), reporting Go's exact finding text for any `import [ALIAS] PATH` in a non-testdata `.ergo` file of `modules/work/work` whose path is neither a `stdDirs` folder other than `testdata` and `code` nor under `github.com/cevr/ergo/modules/work/`, proved by `law WorkCoreImportsOnlyStdAndWork(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'WorkCoreImportsOnlyStdAndWork' -- compiler/hygiene/ >/dev/null || { echo 'missing WorkCoreImportsOnlyStdAndWork in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func WorkCoreLanguageFindings(' -- compiler/hygiene/language_seam.ergo >/dev/null || { echo 'no WorkCoreLanguageFindings in compiler/hygiene/language_seam.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hseam.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])WorkCoreImportsOnlyStdAndWork\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?WorkCoreImportsOnlyStdAndWork([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base d180368d0a: `ls compiler/hygiene/language_seam.ergo` -> `No such file or directory`; `git grep -n 'WorkCoreLanguage' -- compiler/hygiene` -> nothing (internal/residue/language_seam.go:26 WorkCoreReadsNoLanguage has no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/language_seam.go:1-72 and compiler/hygiene/bytes.ergo + work_registry.ergo. Use `isWordByte` and `isDigitByte` of bytes.ergo (`!isDigitByte(c) && isWordByte(c)` is Go's `[A-Za-z_]` start of an alias identifier!) and `isSpaceByte` of work_registry.ergo; declare NO byte-class helper, and prefix private helpers with `workSeam`. 2. Implement `WorkCoreLanguageFindings(name string, text string, stdDirs []string) []string`: if `!strings.HasSuffix(name, ".ergo") || strings.Contains("/" + name, "/testdata/")`, return `[]string{}`; build allowed std set from `stdDirs` excluding `"testdata"` and `"code"`; for each 0-based line `i` of `text`, trim whitespace and match `^import\s+(?:[A-Za-z_][A-Za-z0-9_]*\s+)?([^\s]+)$` by hand (`import` + 1+ `isSpaceByte`; if two space-separated tokens follow, the first must start with `isWordByte(c) && !isDigitByte(c)` and continue with `isWordByte` bytes — note `import go os` has alias `go` and path `os`, or `import c code` has alias `c` and path `code`! — strip surrounding `"` from path); if path is neither in the allowed std set nor starts with `"github.com/cevr/ergo/modules/work/"`, append `"\(name):\(i + 1) imports \(path): the core reads a language only through work/language.ergo's Splitter, Indexer and Checker"`. 3. Write `law WorkCoreImportsOnlyStdAndWork(seed uint64)`: draw `stdDirs` including `strings`, `fs`, `code`, `testdata`, and plant `.ergo`, `/testdata/` and `.md` files with plain and aliased imports of std packages, `code` (forbidden!), `c code` (forbidden!), `github.com/cevr/ergo/modules/work/classes` (allowed), `github.com/cevr/ergo/modules/git/repo` (forbidden!), `compiler/syntax` (forbidden!), and non-import lines (`// import code`, `importBad x`, `import 9bad strings`); assert `slices.Equal(WorkCoreLanguageFindings(...), want)`. 4. APPEND rows `hygiene-work-seam-code-std-admitted` (`d != "code"` dropped), `hygiene-work-seam-aliased-import-missed` (aliased 2-token form skipped), and `hygiene-work-seam-testdata-checked` (`/testdata/` filter dropped) at the END of compiler/hygiene/testdata/mutants.json, killed by `compiler/hygiene:law:WorkCoreImportsOnlyStdAndWork`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
internal/residue/language_seam.go:1-72; compiler/hygiene/bytes.ergo; compiler/hygiene/work_registry.ergo:75-95.

## From the root
Your base is the accepted hygiene head: fetch origin wf10/ember-hyg-all2 (d180368d0a09f7467ee891a01a4163bb3a2ae7ea). Four other lanes add other files to compiler/hygiene on the same base at the same time: write ONLY your new file, APPEND your rows at the END of compiler/hygiene/testdata/mutants.json and change no existing row, declare no helper another file of the package already has (read bytes.ergo and work_registry.ergo first), and prefix every private helper with your rule's name.

## Writable
compiler/hygiene/language_seam.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hseam-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-work-seam-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go tools) and LANG-COMPLETE-1209/planner.md section 6.3 (M2: port surviving residue rules to compiler/hygiene).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
