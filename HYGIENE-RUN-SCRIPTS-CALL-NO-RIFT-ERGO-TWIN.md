Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-RUN-SCRIPTS-CALL-NO-RIFT-ERGO-TWIN (branch ember/hygiene-run-scripts-call-no-rift-ergo-twin, base d180368d0a09f7467ee891a01a4163bb3a2ae7ea = origin wf10/ember-hyg-all2, accepted)

## Why
compiler/hygiene/rift.ergo has `func ParseRiftAllow(allowPath string, text string) (Map[string, string], []string)` and `func RiftFindings(names []string, texts []string, allow Map[string, string], allowPath string) []string`, the Ergo twin of internal/residue/rift.go (`RunScriptsCallNoRift`), matching `rift`/`workrift` commands and doc `use [isolated ]rift(s)` lines, skipping `docs/decisions.md` and `/testdata/`, and reporting unused allowlist rows, proved by `law RunScriptsAndDocsCallNoRift(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'RunScriptsAndDocsCallNoRift' -- compiler/hygiene/ >/dev/null || { echo 'missing RunScriptsAndDocsCallNoRift in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func RiftFindings(' -- compiler/hygiene/rift.ergo >/dev/null || { echo 'no RiftFindings in compiler/hygiene/rift.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hrift.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])RunScriptsAndDocsCallNoRift\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?RunScriptsAndDocsCallNoRift([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base d180368d0a: `ls compiler/hygiene/rift.ergo` -> `No such file or directory`; `git grep -n 'RiftFindings' -- compiler/hygiene` -> nothing (internal/residue/rift.go:28 RunScriptsCallNoRift has no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/rift.go:1-90, internal/residue/testdata/rift-allow.txt, and compiler/hygiene/bytes.ergo + allow.ergo + work_registry.ergo. Use `isWordByte` and `isDigitByte` of bytes.ergo and `isSpaceByte` of work_registry.ergo; declare NO byte-class helper, and prefix private helpers with `rift`. 2. Implement `ParseRiftAllow(allowPath string, text string) (Map[string, string], []string)` matching `readRiftAllow` (lines 70-89: skip `""` and `#` lines; require 2 tab-separated fields with `fields[0] != ""` and `strings.TrimSpace(fields[1]) != ""`, else finding `"\(allowPath):\(i + 1): want `path<TAB>reason`, got \(strconv.Quote(line))"`). 3. Implement `RiftFindings(names []string, texts []string, allow Map[string, string], allowPath string) []string`: skip `name == ""`, `name == "docs/decisions.md"`, or `strings.Contains("/" + name, "/testdata/")`; `doc = strings.HasSuffix(name, ".md")`; a line matches `riftCall` when at start-of-line or right after `isSpaceByte(b)` or `;`, `&`, `|`, `(`, `` ` ``, `"`, `'` comes `rift` or `workrift`, 1+ `isSpaceByte`, one of `create`, `remove`, `list`, `gc`, `new`, `adopt`, `status`, `init`, and end-of-line or `!isWordByte`; in a `.md` file a line also matches `useRift` (`(?i)\buse (?:isolated )?rifts?\b`, single ASCII space `' '` as in Go's literal pattern, word boundaries via `isWordByte`). Formatting: `"\(name):\(i + 1) runs or names Rift for the run; lanes are work's (scripts/lanework/lanework.sh): \(strings.TrimSpace(line))"`. If `allow` has `name` and the file had >= 1 hit, mark `name` used and suppress its findings; after all files, iterate `allow` keys in insertion order and for each unused `name` append `"\(allowPath): row \(name) admits no Rift line; remove it"`. 4. Write `law RunScriptsAndDocsCallNoRift(seed uint64)` planting scripts and `.md` docs (including `docs/decisions.md`, `/testdata/`, quoted `"workrift create"`, `use isolated rifts` in `.md` vs `.sh` where `use rifts` is NOT flagged, word-boundary near-misses `adrift list` / `rift statusx`, allowlisted active and stale rows, malformed allowlist rows). 5. APPEND rows `hygiene-rift-doc-only-check-on-scripts` (`doc &&` dropped), `hygiene-rift-stale-allow-ignored`, and `hygiene-rift-boundary-dropped` at the END of compiler/hygiene/testdata/mutants.json, killed by `compiler/hygiene:law:RunScriptsAndDocsCallNoRift`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
internal/residue/rift.go:1-90; internal/residue/testdata/rift-allow.txt; compiler/hygiene/bytes.ergo; compiler/hygiene/allow.ergo:1-95; compiler/hygiene/work_registry.ergo:75-95.

## From the root
Your base is the accepted hygiene head: fetch origin wf10/ember-hyg-all2 (d180368d0a09f7467ee891a01a4163bb3a2ae7ea). Four other lanes add other files to compiler/hygiene on the same base at the same time: write ONLY your new file, APPEND your rows at the END of compiler/hygiene/testdata/mutants.json and change no existing row, declare no helper another file of the package already has (read bytes.ergo and work_registry.ergo first), and prefix every private helper with your rule's name.

## Writable
compiler/hygiene/rift.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hrift-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-rift-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
