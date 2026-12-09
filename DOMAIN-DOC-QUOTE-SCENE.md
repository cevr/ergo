Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# DOMAIN-DOC-QUOTE-SCENE (branch ember/domain-doc-quote-scene, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
docs/domain.md:355-396 quotes SceneAgreesWithStory and its helper sceneStoryHolds verbatim from examples/pipeline/pipeline/scene.ergo:520-571 via the quote marker `<!-- quote examples/pipeline/pipeline/scene.ergo SceneAgreesWithStory sceneStoryHolds -->`, so `go test -count=1 -run '^TestDomainDocQuotesResolve$' ./scripts/examples` exits 0.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
t=$(mktemp /tmp/eb-domdoc.XXXXXX) && { { grep -F 'SceneAgreesWithStory sceneStoryHolds' docs/domain.md >/dev/null || { echo 'missing updated SceneAgreesWithStory sceneStoryHolds quote marker in docs/domain.md'; exit 1; }; } && go test -count=1 -v -timeout 30m -run '^TestDomainDocQuotesResolve$' ./scripts/examples 2>&1 | tee "$t" && grep -E '^--- PASS: TestDomainDocQuotesResolve ' "$t" && rm -f "$t"; }
```
Red at the base: RAN `go test -count=1 -v -run '^TestDomainDocQuotesResolve$' ./scripts/examples` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`domain_doc_test.go:36: docs/domain.md:356: the block is not examples/pipeline/pipeline/scene.ergo SceneAgreesWithStory now; the source says: ... law SceneAgreesWithStory(flaky []int, seed int) { sceneStoryHolds(flaky, seed) }`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/examples/domain_doc_test.go:13-85 to see how `<!-- quote FILE NAME... -->` joins multiple named declarations from an example file with `\n\n`. 2. Read examples/pipeline/pipeline/scene.ergo:520-572 (`SceneAgreesWithStory` and `sceneStoryHolds`, excluding `test SceneAgreesWithStoryMinIntSeed` between them). 3. Update docs/domain.md:355 from `<!-- quote examples/pipeline/pipeline/scene.ergo SceneAgreesWithStory -->` to `<!-- quote examples/pipeline/pipeline/scene.ergo SceneAgreesWithStory sceneStoryHolds -->` and replace lines 357-396 inside the fenced block with the exact declaration texts of `SceneAgreesWithStory` and `sceneStoryHolds` separated by one blank line (`\n\n`), leaving all other blocks (including the block anchored by mutant `dk1-doc-drift` in scripts/examples/testdata/mutants.json:464) untouched. 4. Run done_cmd and all accept_cmds (residue after commit).

## Read first
scripts/examples/domain_doc_test.go:1-95; docs/domain.md:350-402; examples/pipeline/pipeline/scene.ergo:519-573; scripts/examples/testdata/mutants.json:460-468.

## Writable
docs/domain.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `go vet ./scripts/examples/...`
2. `t=$(mktemp /tmp/eb-domacc.XXXXXX) && go test -count=1 -v -timeout 30m -run '^TestDomainDoc' ./scripts/examples 2>&1 | tee "$t" && grep -E '^--- PASS: TestDomainDocQuotesResolve ' "$t" && rm -f "$t"`
3. `go run ./scripts/mutants -check-apply scripts/examples`
4. `m=$(mktemp /tmp/eb-dommut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^dk1-doc-drift$' scripts/examples 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 5 (worked examples are the authoritative source of domain modeling) and AGENTS.md line 22 (mutant `dk1-doc-drift` killed by `TestDomainDocQuotesResolve`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
