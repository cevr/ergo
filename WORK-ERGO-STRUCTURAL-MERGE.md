Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WORK-ERGO-STRUCTURAL-MERGE (branch ember/work-ergo-structural-merge, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
[START TODAY 2/3] Eliminate line-merge false conflicts on .ergo files across parallel agent workspaces: modules/work/work/units.ergo and merge.ergo:207-214 already implement structural 3-way declaration+member merging (MergeUnits) for any [language.NAME] plugin, and plugins/go + plugins/typescript exist, but no .ergo Splitter exists so every .ergo file merges as raw Git text lines. Build compiler/worksplit (pure Ergo over self-hosted compiler/syntax.Parse) and thin plugin command plugins/ergo/cmd/ergo-split implementing work's JSON-lines Splitter protocol (UnitsOf -> UnitsAre / Unreadable), wire [language.ergo] in work.toml and '*.ergo merge=work' in .gitattributes, and prove the Splitter laws across generated programs and every .ergo file in this repository.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
GOMAXPROCS=6 sh -c 'cd compiler && ../bin/ergo test --fresh -k "^(UnitsAreTheFile|KeysAreUnique|CommentEditIsNoChange|TwoDisjointErgoDeclsMergeClean)$" ./worksplit' 2>&1 | awk '/^ok law .*UnitsAreTheFile/{a=1} /^ok law .*KeysAreUnique/{b=1} /^ok law .*CommentEditIsNoChange/{c=1} /^ok law .*TwoDisjointErgoDeclsMergeClean/{d=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && d && !f)}'
```
Red at the base: READ at main daea13194: work.toml:1-32 (only [language.go]), .gitattributes:1-68 (no *.ergo merge=work rule), ls plugins/ (only go and typescript), modules/work/work/language.ergo:7-9 ('in process (the Ergo provider, WG3b) or from a child process'). RAN done_cmd at daea13194: exit 2 ('source file must have .ergo extension' — compiler/worksplit does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Create compiler/worksplit/split.ergo over compiler/syntax.Parse: cut an .ergo source text into lossless top-level Unit slices (imports grouped as one unit Key='import' with path-keyed members so concurrent import additions merge as a set; func, method Type.Name, type with struct fields / interface ops & member laws / union variants as members, machine with states/transitions as members, context with bindings as members, let, law, test, extern; duplicate keys disambiguated with ' #2' as plugins/go/split.go does; leading doc/line comments attached from the newline after the previous declaration, trailing bytes preserved to EOF; syntax errors return Unreadable). 2. Implement JSON-lines wire handler in compiler/worksplit/wire.ergo and thin CLI plugins/ergo/cmd/ergo-split/main.ergo answering UnitsOf and CommentOf (NotProvided for level-2 ops). 3. Keep modules/work/work/ untouched so scripts/residue WorkCoreReadsNoLanguage continues to hold (0 non-std imports in modules/work/work/). 4. Add '*.ergo merge=work' to .gitattributes (keeping examples/atlas/cmd/atlas/commands_gen.ergo's more specific merge=ergo-lines after it so Git's last-match-wins keeps commands_gen.ergo as ergo-lines) and [language.ergo] in work.toml. 5. Prove laws UnitsAreTheFile, KeysAreUnique, CommentEditIsNoChange, and TwoDisjointErgoDeclsMergeClean, plus kill mutants worksplit-drops-trailing-bytes, worksplit-imports-not-member-split, worksplit-method-drops-receiver-key, and worksplit-comment-included-in-hash.

## Read first
modules/work/work/language.ergo:1-140; modules/work/work/plugin.ergo:1-130; modules/work/work/units.ergo:1-180; modules/work/work/merge.ergo:180-250; plugins/go/split.go:1-220; compiler/syntax/parse.ergo; compiler/syntax/tree.ergo; internal/residue/language_seam.go:1-65.

## Writable
compiler/worksplit/split.ergo, compiler/worksplit/wire.ergo, compiler/worksplit/testdata/mutants.json, plugins/ergo/ergo.mod, plugins/ergo/go.mod, plugins/ergo/cmd/ergo-split/main.ergo, work.toml, .gitattributes, internal/linked. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `GOMAXPROCS=6 sh -c 'cd compiler && ../bin/ergo test --fresh ./worksplit && ../bin/ergo lint ./worksplit && ../bin/ergo fmt --check ./worksplit'`
2. `GOMAXPROCS=6 sh -c 'cd plugins/ergo && ../../bin/ergo check ./... && ../../bin/ergo fmt --check ./...'`
3. `GOMAXPROCS=6 go run ./scripts/residue`
4. `m=$(mktemp /tmp/wsplit-mut.XXXXXX) && GOMAXPROCS=6 go run ./scripts/mutants -fresh -workers 2 -run '^worksplit-' compiler/worksplit 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): serves native: built directly on self-hosted compiler/syntax in pure Ergo; cuts false merge conflicts on compiler/**/*.ergo across parallel native-backend lanes; Splitter laws are authority.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
