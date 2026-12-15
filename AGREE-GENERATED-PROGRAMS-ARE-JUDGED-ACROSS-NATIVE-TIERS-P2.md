Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS-P2 (branch ember/agree-generated-programs-are-judged-across-native-tiers-p2, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
Update `compiler/nb2/nb2agree.sh:151-210` so a program shard with no Go-route binary/oracle (`NB2AGREE_NO_GO=1` / generated native-only mode) emits each non-refused tier's observation row without fabricating a `go oracle` line and the fold passes those rows straight to the Ergo `agreejudge` (`compiler/nb2/cmd/agreejudge`), and add a `nooracle` case to `compiler/nb2/cmd/nb2/testdata/agreefold.sh` testing both agreeing and disagreeing native tiers with no `go` line over the 3-program `agreefold.sh` fixture. Depends on running `NB2-UNIQUE-COUNT-BUILDS-ITS-PROGRAM-VIEW-ONCE` (`compiler/nb2/cmd/nb2/`) and `AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS-P1`.

Class: R4 Go-free agreement judge, part 2 of 2: nb2agree.sh fold passes oracle-less program rows through unchanged with an agreefold.sh case

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -F 'nooracle' -- compiler/nb2/cmd/nb2/testdata/agreefold.sh || { echo 'missing nooracle case in compiler/nb2/cmd/nb2/testdata/agreefold.sh'; exit 1; }; } && sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && sh compiler/nb2/cmd/nb2/testdata/agreefold.sh nooracle && sh compiler/nb2/cmd/nb2/testdata/agreefold.sh split'
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/nb2/nb2agree.sh:176 unconditionally writes 'outcome go oracle "$goobs"' and compiler/nb2/cmd/nb2/testdata/agreefold.sh:15 has only split|missing|truncated|listed|once|died|jobs. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/nb2agree.sh:135-260, compiler/nb2/cmd/nb2/testdata/agreefold.sh (whole), and compiler/nb2/judge/judge.ergo.
2. In `compiler/nb2/nb2agree.sh`, support oracle-less programs (e.g. when `NB2AGREE_NO_GO=1` or when no Go route observation exists for a generated entry): omit `outcome go oracle`, write each non-refused tier's observation row in the form `AGREE-GENERATED-PROGRAMS-ARE-JUDGED-ACROSS-NATIVE-TIERS-P1` parses, and ensure `-fold` passes oracle-less rows through unchanged (building/invoking `compiler/nb2/cmd/agreejudge` when judging oracle-less runs if `scripts/agreejudge` is still invoked for Go-oracle runs).
3. Add the `nooracle` case to `compiler/nb2/cmd/nb2/testdata/agreefold.sh` verifying that an oracle-less 3-program run passes when `interp`, `native`, and `rcnative` agree and fails naming `DISAGREE` when two tiers print different observations.

## Read first
compiler/nb2/nb2agree.sh:135-260; compiler/nb2/cmd/nb2/testdata/agreefold.sh; compiler/nb2/judge/judge.ergo; compiler/nb2/cmd/agreejudge/.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/nb2agree.sh, compiler/nb2/cmd/nb2/testdata/agreefold.sh. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -n compiler/nb2/nb2agree.sh`
2. `sh -n compiler/nb2/cmd/nb2/testdata/agreefold.sh`
3. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && sh compiler/nb2/cmd/nb2/testdata/agreefold.sh nooracle && sh compiler/nb2/cmd/nb2/testdata/agreefold.sh split'`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: get off to the native backend); W1214G brief (owner, 2026-12-14: "What can we do to increase our sub-agents? I want hydrogen. I want Ember on the MacBook. I want more. Maybe even in the byte-Christian exekbox, put as many Ember as we can on that as well."); rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it); AGENTS.md Tests (name the mutant each new law or test catches that nothing kills today; prefer a law, then a seeded property; no fixed waits, no wall-clock bounds, no pinned counts)

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
