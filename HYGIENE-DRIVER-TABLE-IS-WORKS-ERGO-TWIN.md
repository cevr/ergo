Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-DRIVER-TABLE-IS-WORKS-ERGO-TWIN (branch ember/hygiene-driver-table-is-works-ergo-twin, base d180368d0a09f7467ee891a01a4163bb3a2ae7ea = origin wf10/ember-hyg-all2, accepted)

## Why
compiler/hygiene/driver_table.ergo has `func DriverTableFindings(classesSrc string, mergeSrc string, attrs string) []string`, the Ergo twin of internal/residue/driver_table.go (`DriverTableIsWorks`), reporting the exact Go error texts when classes.ergo, merge.ergo or .gitattributes lacks its table or disagrees on class order, driver settings (`name`, `driver`) or `merge=ergo-CLASS` attributes, proved by `law DriverTableMatchesWorkClasses(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'DriverTableMatchesWorkClasses' -- compiler/hygiene/ >/dev/null || { echo 'missing DriverTableMatchesWorkClasses in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func DriverTableFindings(' -- compiler/hygiene/driver_table.ergo >/dev/null || { echo 'no DriverTableFindings in compiler/hygiene/driver_table.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hdrv.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])DriverTableMatchesWorkClasses\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?DriverTableMatchesWorkClasses([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base d180368d0a: `ls compiler/hygiene/driver_table.ergo` -> `No such file or directory`; `git grep -n 'DriverTable' -- compiler/hygiene` -> nothing (compiler/hygiene at d180368d0a holds 8 laws; internal/residue/driver_table.go:39 DriverTableIsWorks has no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/driver_table.go:1-102, .gitattributes:1-35, modules/work/classes/classes.ergo:1-25, modules/work/work/merge.ergo (grep `DriverSettings`), and compiler/hygiene/bytes.ergo + work_registry.ergo. Use `isWordByte` and `isDigitByte` of bytes.ergo (`isSpaceByte` already exists in work_registry.ergo: do NOT redeclare `isWordByte`, `isDigitByte`, `isSpaceByte`, or any byte-class helper; prefix any file-private helpers with `driverTable`). 2. Implement `DriverTableFindings(classesSrc string, mergeSrc string, attrs string) []string` scanning by hand over lines/bytes (std/regex has no submatch API) in Go's exact order: (a) find the first line starting `let ClassNames = []string{` up to `}` in `classesSrc` (if absent, return `[]string{"modules/work/classes/classes.ergo declares no `let ClassNames = []string{...}`"}`); parse comma-separated quoted names into `work`; (b) find the first line matching `^#\s+for c in ([a-z ]+); do$` in `attrs` (if absent, return `[]string{".gitattributes has no `#   for c in CLASSES; do` line in its driver table"}`); compare `strings.Fields(h)` to `work` with `slices.Equal`, formatting mismatches as Go's `%v` (`[a b c]`, helper `driverTableFmtSlice(xs []string) string` -> `"[" + strings.Join(xs, " ") + "]"`); (c) extract `"merge.ergo-\\(c).(name|driver)", "([^"]*)"` pairs from `mergeSrc` (replacing `\\(c)` with `CLASS`; if `want` does not have both `name` and `driver` — i.e. count != 2 — return Go's fatal text for `DriverSettings`) and `^#\s+git config merge\.ergo-\$c\.(name|driver) "([^"]*)"$` from `attrs` (replacing `$c` with `CLASS`); check `name` then `driver` (and any extra key in `got`, though the pattern admits only `name` and `driver`), formatting `%q` with `strconv.Quote`; (d) for every non-comment, non-blank pattern line of `attrs` (`!strings.HasPrefix(line, "#")` and first byte not whitespace, followed by whitespace and later a word-bounded `merge=ergo-([a-z]+)` where the next byte is end-of-line or `!isWordByte`), if `!slices.Contains(work, cls)` append `".gitattributes gives a file merge=ergo-" + cls + ", a class work merge-file does not have (" + driverTableFmtSlice(work) + ")"`. 3. Write `law DriverTableMatchesWorkClasses(seed uint64)`: build seeded valid `(classesSrc, mergeSrc, attrs)` triples over subsets/permutations of classes (`cases`, `externs`, `laws`, `mutants`, `tsv`) and perturb by seed (clean, swapped/missing class in header loop, drifted `driver` or `name` template, unknown `merge=ergo-rogue` attribute on a pattern line, `# merge=ergo-rogue` comment ignored, missing `ClassNames` or header loop) and assert `slices.Equal(DriverTableFindings(...), want)`. 4. APPEND rows `hygiene-driver-table-class-order-ignored`, `hygiene-driver-table-placeholder-unsubstituted`, and `hygiene-driver-table-comment-line-scanned` at the END of compiler/hygiene/testdata/mutants.json (change no existing row), killed by `compiler/hygiene:law:DriverTableMatchesWorkClasses`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
internal/residue/driver_table.go:1-102; .gitattributes:1-35; modules/work/classes/classes.ergo:1-25; compiler/hygiene/bytes.ergo; compiler/hygiene/work_registry.ergo:1-95.

## From the root
Your base is the accepted hygiene head: fetch origin wf10/ember-hyg-all2 (d180368d0a09f7467ee891a01a4163bb3a2ae7ea); it lands with Landing 503.

## Writable
compiler/hygiene/driver_table.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hdrv-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-driver-table-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
