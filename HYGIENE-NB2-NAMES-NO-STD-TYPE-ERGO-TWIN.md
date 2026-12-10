Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-NB2-NAMES-NO-STD-TYPE-ERGO-TWIN (branch ember/hygiene-nb2-names-no-std-type-ergo-twin, base d180368d0a09f7467ee891a01a4163bb3a2ae7ea = origin wf10/ember-hyg-all2, accepted)

## Why
compiler/hygiene/nb2_std_names.ergo has `func StdDeclaredTypes(pkg string, src string) []string` and `func Nb2StdTypeFindings(name string, src string, stdTypes Map[string, bool]) []string`, the Ergo twin of internal/residue/nb2_std_names.go (`Nb2NamesNoStdType`), extracting exported `type Name` / `extern go ... type Name` declarations of std packages and reporting non-comment `"P.Name"` / `"P.Name[...]"` string literals in non-test, non-testdata `.ergo` files of `compiler/nb2`, proved by `law Nb2LiteralsNameNoStdType(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'Nb2LiteralsNameNoStdType' -- compiler/hygiene/ >/dev/null || { echo 'missing Nb2LiteralsNameNoStdType in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func Nb2StdTypeFindings(' -- compiler/hygiene/nb2_std_names.ergo >/dev/null || { echo 'no Nb2StdTypeFindings in compiler/hygiene/nb2_std_names.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hnb2.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])Nb2LiteralsNameNoStdType\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?Nb2LiteralsNameNoStdType([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base d180368d0a: `ls compiler/hygiene/nb2_std_names.ergo` -> `No such file or directory`; `git grep -n 'Nb2StdType' -- compiler/hygiene` -> nothing (internal/residue/nb2_std_names.go:20 Nb2NamesNoStdType has no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/nb2_std_names.go:1-96 and compiler/hygiene/bytes.ergo + work_registry.ergo. Use `isWordByte` and `isDigitByte` of bytes.ergo (`c >= 'A' && c <= 'Z'` for upper-case start, `c >= 'a' && c <= 'z'` for lower-case start, `isWordByte` for `\w` and `[A-Za-z0-9_]`); declare NO byte-class helper, and prefix private helpers with `nb2Std`. 2. Implement `StdDeclaredTypes(pkg string, src string) []string` matching `^(?:extern go \S+ )?type ([A-Z]\w*)` on each line of `src` and returning `pkg + "." + typeName` entries. 3. Implement `Nb2StdTypeFindings(name string, src string, stdTypes Map[string, bool]) []string`: return `[]string{}` when `!strings.HasSuffix(name, ".ergo")`, `strings.HasSuffix(name, "_test.ergo")`, or `strings.Contains("/" + name, "/testdata/")`; on each 0-based line `i`, skip if `strings.HasPrefix(strings.TrimSpace(line), "//")`; scan `line` for every match of `"([a-z][a-z0-9_]*)\.([A-Z][A-Za-z0-9_]*)(?:\[[^"]*)?"` (advance past the closing `'"'` of a match just as `FindAllStringSubmatch` does!) and when `stdTypes.Get(pkg + "." + typ) != option.None` append `"\(name):\(i + 1): names the std type \(lit); read it from std's rows (handles-from-rows.md)"` where `lit` includes the surrounding quotes (`m[0]`). 4. Write `law Nb2LiteralsNameNoStdType(seed uint64)` building `stdTypes` from seeded `StdDeclaredTypes` sources (both `type Stream` and `extern go runtime/v1.File type File`, ignoring unexported `type private`), and testing non-test, `_test.ergo`, `/testdata/`, `//` comment lines, generic `"sync.Ref[int]"` literals, two literals on one line, and unknown non-std `"mir.Block"` literals. 5. APPEND rows `hygiene-nb2-std-extern-decl-missed`, `hygiene-nb2-std-generic-bracket-missed`, and `hygiene-nb2-std-test-file-flagged` at the END of compiler/hygiene/testdata/mutants.json, killed by `compiler/hygiene:law:Nb2LiteralsNameNoStdType`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
internal/residue/nb2_std_names.go:1-96; compiler/hygiene/bytes.ergo; compiler/hygiene/work_registry.ergo:75-95.

## From the root
Your base is the accepted hygiene head: fetch origin wf10/ember-hyg-all2 (d180368d0a09f7467ee891a01a4163bb3a2ae7ea). Four other lanes add other files to compiler/hygiene on the same base at the same time: write ONLY your new file, APPEND your rows at the END of compiler/hygiene/testdata/mutants.json and change no existing row, declare no helper another file of the package already has (read bytes.ergo and work_registry.ergo first), and prefix every private helper with your rule's name.

## Writable
compiler/hygiene/nb2_std_names.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hnb2-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-nb2-std-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
