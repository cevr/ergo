Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-UTF8-EXPORTS-IS-PUNCT-AND-IS-SYMBOL (branch ember/std-utf8-exports-is-punct-and-is-symbol, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
std/utf8/utf8.ergo exports `IsPunct(r rune) bool` and `IsSymbol(r rune) bool` beside `IsSpace`, backed by Go's `unicode.IsPunct` / `unicode.IsSymbol` on the Go route and the existing `std/native.externs:51-52` rows (`utf8.isPunct`, `utf8.isSymbol`) on the native route, documented in `docs/spec/stdlib.md`, proved by `law IsPunctAndIsSymbolAreGos` and two fresh-killed ledger rows in `std/utf8/testdata/mutants.json`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'IsPunctAndIsSymbolAreGos' -- std/utf8/ >/dev/null || { echo 'missing IsPunctAndIsSymbolAreGos in std/utf8/'; exit 1; }; } && { git grep -nE '^func (IsPunct|IsSymbol)\(' -- std/utf8/utf8.ergo | awk 'END{exit !(NR==2)}' || { echo 'std/utf8/utf8.ergo does not declare both IsPunct and IsSymbol'; exit 1; }; } && d=$(mktemp -d /tmp/gf-u8ps.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])IsPunctAndIsSymbolAreGos\$" ./utf8' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?IsPunctAndIsSymbolAreGos([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `git grep -nE '^func (IsPunct|IsSymbol)\(' -- std/utf8/` -> nothing (`std/utf8/utf8.ergo:49-60` exports `IsDigit`, `IsLetter`, `IsUpper`, `IsSpace`; `std/utf8/native.ergo:257-259` already has `isPunct` and `isSymbol` and `std/native.externs:51-52` already maps `unicode.IsPunct` and `unicode.IsSymbol` to them, while `examples/mdhtml/markdown/inline.ergo:5` still carries `import go unicode` solely for `IsPunct` and `IsSymbol`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `std/utf8/utf8.ergo:45-65` (`IsDigit`, `IsLetter`, `IsUpper`, `IsSpace`), `std/utf8/native.ergo:255-305` (`isPunct`, `isSymbol`, `classRune`, `ClassesAgreeWithGo`), `std/native.externs:51-52`, and `std/strconv/testdata/mutants.json` (for std ledger row JSON shape). 2. In `std/utf8/utf8.ergo` right after `IsSpace`, add doc comments and declarations: `func IsPunct(r rune) bool { unicode.IsPunct(r) }` (Unicode category P, as Go's `unicode.IsPunct`) and `func IsSymbol(r rune) bool { unicode.IsSymbol(r) }` (Unicode category S, as Go's `unicode.IsSymbol`). 3. Add `law IsPunctAndIsSymbolAreGos(r rune, k int)` beside them: test `let c = classRune(r, k); IsPunct(c) == isPunct(c) && IsSymbol(c) == isSymbol(c)` plus explicit anchors `IsPunct('!') && IsPunct('\u2014') && !IsPunct('a') && !IsPunct('+') && IsSymbol('+') && IsSymbol('\u20ac') && !IsSymbol('!') && !IsSymbol('a')`. 4. Update `docs/spec/stdlib.md:124` (`strings`, `utf8` row) to list `utf8.IsPunct` and `utf8.IsSymbol` alongside the other `utf8.Is*` predicates. 5. Create `std/utf8/testdata/mutants.json` with `about` and two rows: `utf8-is-punct-symbol-punct-calls-symbol` (`decl`: `"IsPunct"`, `from`: `"func IsPunct(r rune) bool { unicode.IsPunct(r) }"`, `to`: `"func IsPunct(r rune) bool { unicode.IsSymbol(r) }"`) and `utf8-is-punct-symbol-symbol-calls-punct` (`decl`: `"IsSymbol"`, `from`: `"func IsSymbol(r rune) bool { unicode.IsSymbol(r) }"`, `to`: `"func IsSymbol(r rune) bool { unicode.IsPunct(r) }"`), both with `origin`: `"wf10 STD-UTF8-EXPORTS-IS-PUNCT-AND-IS-SYMBOL"`, `file`: `"std/utf8/utf8.ergo"`, and `killers`: `["std/utf8:law:IsPunctAndIsSymbolAreGos"]`. 6. Do not regenerate `std/ergo.laws`, `std.snap`, or `internal/linked` (regenerated at landing). Run the Done line and every accept line.

## Read first
std/utf8/utf8.ergo:1-95; std/utf8/native.ergo:250-308; std/native.externs:48-56; docs/spec/stdlib.md:120-130; std/strconv/testdata/mutants.json:1-40.

## Writable
std/utf8/utf8.ergo, std/utf8/testdata/mutants.json, docs/spec/stdlib.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./utf8 && ../bin/ergo fmt --check ./utf8'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./utf8'`
3. `go run ./scripts/mutants -check-apply std/utf8`
4. `m=$(mktemp /tmp/gf-u8ps-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^utf8-is-punct-symbol-' std/utf8 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go interop; std utf8 already holds the native range tables and extern mappings, matching STD-STRCONV-EXPORTS-FORMAT-UINT-AND-QUOTE-RUNE).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
