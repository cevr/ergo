Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# HYGIENE-ATLAS-PRINTERS-MASK-LOGINS-ERGO-TWIN (branch ember/hygiene-atlas-printers-mask-logins-ergo-twin, base d180368d0a09f7467ee891a01a4163bb3a2ae7ea = origin wf10/ember-hyg-all2, accepted)

## Why
compiler/hygiene/atlas_mask.ergo has `func AtlasLoginMaskFindings(name string, text string) []string` and `func UnmaskedLogins(line string) []string`, the Ergo twin of internal/residue/atlas_mask.go (`AtlasPrintersMaskLogins`), skipping tests and generated `modules/atlas/api/api(cli|rpc|mcp|api)/` paths and `atlasLoginKeys` key lines, and reporting Go's exact finding text for unmasked `\(...)` login/account interpolations and `AccountID: string(` fields, proved by `law AtlasPrintersMaskEveryLogin(seed uint64)`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'AtlasPrintersMaskEveryLogin' -- compiler/hygiene/ >/dev/null || { echo 'missing AtlasPrintersMaskEveryLogin in compiler/hygiene/'; exit 1; }; } && { git grep -n 'func AtlasLoginMaskFindings(' -- compiler/hygiene/atlas_mask.ergo >/dev/null || { echo 'no AtlasLoginMaskFindings in compiler/hygiene/atlas_mask.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-hamask.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])AtlasPrintersMaskEveryLogin\$" ./hygiene' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?AtlasPrintersMaskEveryLogin([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at base d180368d0a: `ls compiler/hygiene/atlas_mask.ergo` -> `No such file or directory`; `git grep -n 'AtlasLoginMask' -- compiler/hygiene` -> nothing (internal/residue/atlas_mask.go:71 AtlasPrintersMaskLogins has no Ergo twin).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read internal/residue/atlas_mask.go:1-118 and compiler/hygiene/bytes.ergo + work_registry.ergo (`isWordByte` and `isDigitByte` live in bytes.ergo, `isSpaceByte` in work_registry.ergo: declare NO byte-class helper; prefix private helpers with `atlasMask`). 2. Implement `atlasMaskInterpolations(line string) []string` balancing `(` and `)` after `\(` exactly as Go's `interpolations` (lines 28-49); `UnmaskedLogins(line string) []string` checking each interpolation `e` for case-insensitive substring `login`, `accountid` or `account.id` without `MaskLogin(`, `Masked(` or `DescribeScope(`, plus scanning `line` for word-bounded `AccountID:` followed by zero or more `isSpaceByte` bytes and `string(` (returning the matched slice `AccountID:...string(` as Go's `unmaskedField.FindString` does). 3. Implement `AtlasLoginMaskFindings(name string, text string) []string`: return `[]string{}` when `name == ""`, base filename is `"tests.ergo"` or ends with `"_tests.ergo"`, or `name` starts with `"modules/atlas/api/apicli/"`, `"modules/atlas/api/apirpc/"`, `"modules/atlas/api/apimcp/"` or `"modules/atlas/api/apiapi/"`; otherwise scan lines skipping the 5 `atlasLoginKeys` `(file, frag)` pairs and emitting `"\(name):\(n + 1): \(at) prints a login unmasked; print it through session.MaskLogin (learning 14), or list a key in atlasLoginKeys"`. 4. Write `law AtlasPrintersMaskEveryLogin(seed uint64)`: include Go's 6 self-check anchor lines (atlas_mask.go:72-79) and seeded files mixing masked interpolations (`MaskLogin(`, `Masked(`, `DescribeScope(`), nested parentheses inside `\(...)`, case-folded `Login`/`AccountID`/`account.ID`, bare `AccountID:   string(a.ID)`, word-boundary near-miss `MyAccountID: string(x)`, `atlasLoginKeys` exempted lines, and `_tests.ergo` / `apicli/` skipped paths. 5. APPEND rows `hygiene-atlas-mask-case-fold-dropped`, `hygiene-atlas-mask-nested-paren-cut`, and `hygiene-atlas-mask-word-boundary-dropped` at the END of compiler/hygiene/testdata/mutants.json, killed by `compiler/hygiene:law:AtlasPrintersMaskEveryLogin`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
internal/residue/atlas_mask.go:1-118; compiler/hygiene/bytes.ergo; compiler/hygiene/work_registry.ergo:75-95.

## From the root
Your base is the accepted hygiene head: fetch origin wf10/ember-hyg-all2 (d180368d0a09f7467ee891a01a4163bb3a2ae7ea). Four other lanes add other files to compiler/hygiene on the same base at the same time: write ONLY your new file, APPEND your rows at the END of compiler/hygiene/testdata/mutants.json and change no existing row, declare no helper another file of the package already has (read bytes.ergo and work_registry.ergo first), and prefix every private helper with your rule's name.

## Writable
compiler/hygiene/atlas_mask.ergo, compiler/hygiene/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./hygiene && ../bin/ergo fmt --check ./hygiene'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./hygiene'`
3. `go run ./scripts/mutants -check-apply compiler/hygiene`
4. `m=$(mktemp /tmp/gf-hamask-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^hygiene-atlas-mask-' compiler/hygiene 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
