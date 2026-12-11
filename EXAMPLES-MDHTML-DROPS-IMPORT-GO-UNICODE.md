Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# EXAMPLES-MDHTML-DROPS-IMPORT-GO-UNICODE (branch ember/examples-mdhtml-drops-import-go-unicode, base b8f743f595d810d2ccf6b1d42d32368030f119a9 = the accepted head of STD-UTF8-EXPORTS-IS-PUNCT-AND-IS-SYMBOL (origin wf10/std-utf8-exports-is-punct-and-is-symbol))

## Why
`examples/mdhtml/markdown/inline.ergo` has no `import go` line: `Punctuation(r rune)` calls `utf8.IsPunct(r) || utf8.IsSymbol(r)` from `std/utf8`, proved by `law PunctuationCoversUnicodePunctAndSymbol` beside `Punctuation`, fresh-killed ledger row `mdhtml-symbols-are-not-punctuation` in `examples/mdhtml/testdata/mutants.json`, and `go run ./scripts/examples mdhtml`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
python3 -c "import json,sys; d=json.load(open('examples/mdhtml/testdata/mutants.json')); rows=d['mutants'] if isinstance(d,dict) else d; r=[x for x in rows if x['name']=='mdhtml-symbols-are-not-punctuation']; ok=len(r)==1 and 'utf8.IsPunct(r) || utf8.IsSymbol(r)' in r[0]['from'] and any(k=='examples/mdhtml/markdown:PunctuationCoversUnicodePunctAndSymbol' for k in r[0]['killers']); print('row ok' if ok else 'the row mdhtml-symbols-are-not-punctuation is not re-anchored on utf8.IsPunct(r) || utf8.IsSymbol(r) with the killer examples/mdhtml/markdown:PunctuationCoversUnicodePunctAndSymbol'); sys.exit(0 if ok else 1)" && { ! git grep -nE '^import go ' -- examples/mdhtml/ || { echo 'import go remains in examples/mdhtml/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-mdh.XXXXXX) && { sh -c 'cd examples/mdhtml && ../../bin/ergo test --fresh -k "(^|[.])PunctuationCoversUnicodePunctAndSymbol\$" ./markdown' 2>&1 | tee "$d/log" && awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*PunctuationCoversUnicodePunctAndSymbol([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (a7d3a2b95b): `git grep -n '^import go ' -- examples/mdhtml/` -> `examples/mdhtml/markdown/inline.ergo:5:import go unicode` (calling `unicode.IsPunct(r) || unicode.IsSymbol(r)` at line 301 while `import utf8` is already at line 9).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `examples/mdhtml/markdown/inline.ergo:1-15` and `:298-315` (`Punctuation` and `Flanking`), and `examples/mdhtml/testdata/mutants.json` (if absent, create it following `examples/cborpack/testdata/mutants.json`). 2. Delete `import go unicode` at line 5 (`import utf8` is already at line 9) and rewrite line 301 to `func Punctuation(r rune) bool { utf8.IsPunct(r) || utf8.IsSymbol(r) }`. 3. Beside `Punctuation`, add `test PunctuationCoversUnicodePunctAndSymbol { ... }` with one assert per fixed case: `Punctuation('!')`, `Punctuation('+')`, `Punctuation('\u20ac')`, `!Punctuation('a')`, `!Punctuation(' ')` (fixed cases are a test, never a law; a law that compares Punctuation with its own body is no evidence). 4. The ledger ALREADY holds this mutant as the row `mdhtml-symbols-are-not-punctuation` (examples/mdhtml/testdata/mutants.json, about line 203), whose `from` names `unicode.`: RE-ANCHOR that row, add no new one: its `from` becomes `utf8.IsPunct(r) || utf8.IsSymbol(r)`, its `to` `utf8.IsPunct(r)` (both exactly as `ergo fmt` prints the line), and its `killers` gain `examples/mdhtml/markdown:PunctuationCoversUnicodePunctAndSymbol` (keep the Go killer already there). 5. Format with `bin/ergo fmt`, run the Done line and every accept line.

## Read first
examples/mdhtml/markdown/inline.ergo:1-15, 295-320; std/utf8/utf8.ergo:45-75.

## From the root
NEAREST EXISTING: std/utf8 IsPunct and IsSymbol (std/utf8/utf8.ergo:64 and :68 at the base): this unit adds no exported name. The base's embedded std snapshot is stale by design (the landing regenerates it): the tool falls back to the std sources by itself; do not regenerate or commit internal/stage0front files.

## Writable
examples/mdhtml/markdown/inline.ergo, examples/mdhtml/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd examples/mdhtml && ../../bin/ergo lint ./markdown && ../../bin/ergo fmt --check ./markdown'`
2. `sh -c 'cd examples/mdhtml && ../../bin/ergo test --fresh -j 2 ./...'`
3. `go run ./scripts/examples mdhtml`
4. `go run ./scripts/mutants -check-apply examples/mdhtml`
5. `m=$(mktemp /tmp/gf-mdh-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^mdhtml-symbols-are-not-punctuation$' examples/mdhtml 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes Go interop; makes `examples/mdhtml` 100% Go-free).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
