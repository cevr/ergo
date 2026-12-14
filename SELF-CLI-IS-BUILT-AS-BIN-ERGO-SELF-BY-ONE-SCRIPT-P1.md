Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# SELF-CLI-IS-BUILT-AS-BIN-ERGO-SELF-BY-ONE-SCRIPT-P1 (branch ember/self-cli-is-built-as-bin-ergo-self-by-one-script-p1, base 85ac003ed5747b4a4660c208db6563ebdb6ea482 = origin main 540, landed 2026-12-14T19:05Z)

## Why
scripts/build-ergo.sh builds staged bin/ergo and bin/ergo-self (preserving mtime when bytes match) with --self-test and mutant row. No single script builds both `bin/ergo` (stage 0 `./cmd/ergo`) and `bin/ergo-self` (`compiler/cmd/ergo` built by `bin/ergo`). After this part: `scripts/build-ergo.sh` (new, POSIX `sh`, `set -eu`) builds `bin/ergo` with `CGO_ENABLED=0 go build -trimpath -buildvcs=false` and `bin/ergo-self` with `(cd compiler && ../bin/ergo build -o ... ./cmd/ergo)`, staging each to a temp file and replacing the destination only when `cmp -s` reports changed bytes (preserving mtime on unchanged builds and leaving old binaries intact on failure), supports `--self-test` over stub compilers, `.gitignore` ignores `/bin/ergo-self` (if `/bin/` is not already whole-ignored), `docs/tooling.md` documents `scripts/build-ergo.sh`, and `scripts/lanework/testdata/mutants.json` records a mutant dropping the `cmp -s` mtime guard.

Class: K self-CLI build script (1 of 3): scripts/build-ergo.sh builds staged bin/ergo and bin/ergo-self with --self-test, .gitignore, and docs

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ [ -f scripts/build-ergo.sh ] || { echo 'missing scripts/build-ergo.sh'; exit 1; }; } && { sh scripts/build-ergo.sh --self-test || { echo 'scripts/build-ergo.sh --self-test failed'; exit 1; }; }
```
Red at the base: RAN by the root at main 540 (85ac003ed5) up to its first build step: exit 1, last line "missing scripts/build-ergo.sh". The planner read: NOT RUN (planner F ran nothing). READ at 2838bfa264: git ls-tree scripts has no build-ergo.sh. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read scripts/build-work.sh:1-25, scripts/gate/steps.go:216-224,575-605 (`stagedBuild` rule), compiler/nb2/nb2fixpoint.sh (`--self-test` style), `.gitignore`, `docs/tooling.md`, and `scripts/lanework/testdata/mutants.json` (how shell script `--self-test` killers are spelled). 2. Write `scripts/build-ergo.sh` (`--only-stage0` optional flag if a caller only wants `bin/ergo`, default building both `bin/ergo` and `bin/ergo-self`, staged in `bin/.ergo.tmp.$$` / `bin/.ergo-self.tmp.$$` and moved only when `! [ -f dest ] || ! cmp -s tmp dest`, unlinking `tmp` otherwise; `--self-test` exercises unchanged-mtime preservation and failed-build preservation over stub `go` and `ergo` scripts in `mktemp -d`). 3. Update `.gitignore` (if needed for `bin/ergo-self`) and `docs/tooling.md`, and add mutant `build-ergo-overwrites-unchanged-binary` in `scripts/lanework/testdata/mutants.json`.

## Read first
scripts/build-work.sh:1-25; scripts/gate/steps.go:216-224, 575-605; .gitignore; docs/tooling.md; scripts/lanework/testdata/mutants.json.; AGENTS.md "Tests".

## Ask
Decide alone: stub layout in `--self-test`. Do not edit gate, lanework.sh, or land.sh (-P2 and -P3 own them).

## From the root
Known reds at this base (main 540), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) TestNb2FbSharesItsPackage on fromcheck.countPkgUnique (its fix is accepted on the Linux host and lands with 541); (3) TestSelfHostedTestAgreesWithErgo of internal/selfhostcheck (the self-hosted test command omits the --skip-law line; its fix runs on the Linux host). `go run ./scripts/residue`, TestStdExternCallersHoldAuthority, TestStdGoShareOnlyFalls and TestRepoLayoutIsClean exited 0 at main 539 (the Mac root's run of 18:1xZ); not rerun at 540. "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: scripts/lanework/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned at the Linux host's trial tip 2838bfa264 and screened at main 540: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
scripts/build-ergo.sh, .gitignore, docs/tooling.md, scripts/lanework/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -n scripts/build-ergo.sh && sh scripts/build-ergo.sh --self-test`
2. `go run ./scripts/mutants -check-apply scripts/lanework`
3. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214F brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more."); AGENTS.md Tests (name the mutant each new law catches; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
