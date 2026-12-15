Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE (branch ember/lc-spec-release-pipeline-and-governance, base 9b8f5d90849807c0edafc86a91139855f37efb62 = origin wf10-keep/trial at 9b8f5d9084 (20:55Z 12-15))

## Why
Today the only way to get an `ergo` is `go build ./cmd/ergo` (stage 0) and then `bin/ergo build ./cmd/ergo` in compiler (the self-hosted CLI). With Go gone the first step has no source: a checked-in or downloaded native seed must build the compiler, and a user needs an artifact per platform (linux/amd64, linux/arm64, darwin/arm64) with std at `<prefix>/share/ergo/std` (compiler/cmd/ergo/stdroot/stdroot.ergo:31 finds it there). After the unit the document decides the seed chain (which binary is the seed, how a new seed is made and verified to reproduce itself: compiler/nb2/nb2fixpoint.sh is the existing fixpoint check), the artifacts, their signing and `ergo upgrade`, CI with no Go on the runner, and what the 1.0 compatibility promise covers, and ends with the implementation units.

Class: R3 milestone, from LC (LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE, unchanged): no document says how a Go-free ergo is bootstrapped from a seed, released, signed and upgraded

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
test -f docs/specs/release-and-governance.md && awk '/^## Native Seed Bootstrap Chain/{s=1} /^## Release Artifacts, Signing, and Upgrade/{r=1} /^## Hosted CI Without Go/{c=1} /^## Governance and 1\.0 Compatibility Promise/{g=1} /^## Implementation Units/{u=1} END{exit !(s && r && c && g && u)}' docs/specs/release-and-governance.md
```
Red at the base: NOT SCREENED by the root. The planner read: RAN in /workspaces/.work/ergo/plan-j at bd51a4b560: `test -f docs/specs/release-and-governance.md` exits 1. The LC unit's Done is red on this base for the same reason. READ scripts/bootstrap and README.md at bd51a4b560: the build instructions start from the Go toolchain. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/bootstrap, compiler/nb2/nb2fixpoint.sh, compiler/cmd/ergo/stdroot/stdroot.ergo, docs/specs/stage0-bump.md (how the Go seed is bumped today), README.md's install section, NORTH_STAR.md. 2. Prior-art section: Gleam ships one Rust-built binary per platform from CI; ReScript ships prebuilt binaries in npm packages per platform; Elixir needs Erlang installed and ships precompiled archives; a self-hosted compiler's seed (Go's own bootstrap chain from go1.4, Zig's wasm seed) is the nearest prior art for the chain: say which shape fits a compiler whose runtime objects are already prebuilt tables in the source. 3. Decide each heading; each decision names an owner quote or is marked the spec's own choice with its reason. 4. `## Implementation Units`: one row per unit with its red check; the first is the seed's reproducibility check on linux/amd64.

## Read first
scripts/bootstrap; compiler/nb2/nb2fixpoint.sh; compiler/cmd/ergo/stdroot/stdroot.ergo; docs/specs/stage0-bump.md; README.md; NORTH_STAR.md; PRIOR_ART.md; tmp/orchestrate/wf10/research/LANG-COMPLETE-1209/units.json (the LC unit's method) and planner.md section 6.1.

## Ask
Decide alone: the wording and the section order beyond the five headings. Ask the root before deciding: whether the seed binary is checked into the repository or fetched by digest, and where releases are published. Work on the assumption: fetched by digest from the releases of the repository's host, never checked in.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. A ROADMAP ROW (batch 60), cut by the root on 12-15 from the planner's row with every parent accepted. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
docs/specs/release-and-governance.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `test -f docs/specs/release-and-governance.md && awk '/^## Native Seed Bootstrap Chain/{s=1} /^## Release Artifacts, Signing, and Upgrade/{r=1} /^## Hosted CI Without Go/{c=1} /^## Governance and 1\.0 Compatibility Promise/{g=1} /^## Implementation Units/{u=1} END{exit !(s && r && c && g && u)}' docs/specs/release-and-governance.md`
2. `go run ./scripts/specrefs`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future"; "for now, our goal is get off to native backend, and we can fix the fallout after we're done"), milestone R3 (M1): every ergo command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O; LANG-COMPLETE-1209/planner.md sections 2, 3.4, 4 and 6.1; the riff's rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it; name the mutant each new test catches).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
