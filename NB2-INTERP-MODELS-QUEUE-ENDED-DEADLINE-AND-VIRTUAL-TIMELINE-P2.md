Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE-P2 (branch ember/nb2-interp-models-queue-ended-deadline-and-virtual-timeline-p2, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
Complete `NB2-INTERP-MODELS-QUEUE-ENDED-DEADLINE-AND-VIRTUAL-TIMELINE` (and wire `hostExtraValueRC` from `NB2-INTERP-MODELS-HOST-FS-WRITES-STAT-CLONE-AND-BOUNDED-MAP-P2`) in `compiler/nb2/interp/{interp,seq}.ergo`: add `firing bool` on `Machine` (`interp.ergo:105`) and `rcHeap` (`seq.ergo:490`) for `ergo_machine_firing_on`/`off`/`now` (`compiler/nativert/ergo_timeline.c:168-172`); route `name == "ergo_qended"`, `name == "ergo_vtimeline_new"`, `strings.HasPrefix(name, "ergo_deadline_")`, and `strings.HasPrefix(name, "ergo_machine_firing_")` in `external` (`interp.ergo:890`) and `externalRC` (`seq.ergo:1204`); drop owned child handles for `rcKindAlarms` and `rcKindDeadline` in `dropCell` (`seq.ergo:594`); and delegate `case _: hostExtraValueRC(h, op)` in `hostValueRC` (`seq.ergo:3131`). Drawn-input `law DeadlineAndVirtualTimelineMatchPlainAndRC` in `interp.ergo` checking `CheckRC` with 0 leaks across all new externs, plus mutant `interp-deadline-vtimeline-qended` in `compiler/nb2/interp/testdata/mutants.json`.

Class: R1 agreement refusal cause 27 (timeoutscope), part 2 of 2: route ergo_qended, ergo_vtimeline_new, ergo_deadline_*, ergo_machine_firing_*, RC child-cell drops, and hostExtraValueRC in interp.ergo and seq.ergo

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -q -E -e "^[[:space:]]*(law|test) DeadlineAndVirtualTimelineMatchPlainAndRC([^A-Za-z0-9_]|\$)" -- compiler/nb2/interp || { echo "missing law or test DeadlineAndVirtualTimelineMatchPlainAndRC in compiler/nb2/interp"; exit 1; }; } && d=$(mktemp -d /tmp/w1214g-done.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -k "(^|[.])(DeadlineAndVirtualTimelineMatchPlainAndRC)\$" ./nb2/interp' > "$d/log" 2>&1; rc=0; grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*DeadlineAndVirtualTimelineMatchPlainAndRC([[:space:]]|\$)" "$d/log" || { echo "not ok in compiler/nb2/interp: DeadlineAndVirtualTimelineMatchPlainAndRC"; rc=1; }; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner G ran nothing). READ at 2838bfa264: compiler/nb2/interp/interp.ergo:890-921 and seq.ergo:1204-1232 do not route ergo_qended, ergo_vtimeline_new, ergo_deadline_*, or ergo_machine_firing_*; seq.ergo:583-599 does not drop child handles of rcKindAlarms/rcKindDeadline; seq.ergo:3131 returns rvZero() for extra host ops. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read compiler/nb2/interp/interp.ergo:95-155,889-925, compiler/nb2/interp/seq.ergo:480-605,1204-1240,3111-3135, timeline.ergo, tokens.ergo, handle.ergo, and host.ergo (`hostExtraValueRC`).
2. Add `firing bool` (initialized `false`) on `Machine` in `interp.ergo` and `rcHeap` in `seq.ergo`, and model `ergo_machine_firing_on` (`firing = true`), `ergo_machine_firing_off` (`firing = false`), and `ergo_machine_firing_now` (`boolV(m.firing)` / `rvInt(if h.firing { 1 } else { 0 })`) matching `compiler/nativert/ergo_timeline.c:168-172`.
3. In `external` (`interp.ergo:897,910`) and `externalRC` (`seq.ergo:1211,1224`): route `|| name == "ergo_qended"` to `queueExtern`/`queueExternRC`, `|| name == "ergo_vtimeline_new"` to `timelineExtern`/`timelineExternRC`, `strings.HasPrefix(name, "ergo_deadline_")` to `deadlineExtern`/`deadlineExternRC`, and `strings.HasPrefix(name, "ergo_machine_firing_")` to the firing helpers.
4. In `dropCell` (`seq.ergo:594`), add an arm for `c.kind == rcKindAlarms || c.kind == rcKindDeadline` that calls `dropCell(h, e.cell, ctx)` for any `e` in `c.elems` with `e.cell != 0` (matching `ergo_alarms_drop_payload` and `ergo_deadline_drop_payload`). In `hostValueRC` (`seq.ergo:3131`), replace `case _: rvZero()` with `case _: hostExtraValueRC(h, op)`.
5. Add drawn-input `law DeadlineAndVirtualTimelineMatchPlainAndRC(start int32, step1 int32, step2 int32)` in `interp.ergo` building a small MIR program calling `ergo_vtimeline_new`, `ergo_timeline_alarms`, `ergo_alarms_now`, `ergo_deadline_new`/`arm`/`armed`/`take_fired`/`stop`, `ergo_queue_new`/`ergo_qended`/`ergo_queue_end`, and `ergo_machine_firing_on`/`now`/`off` and asserting `CheckRC` parity with 0 live cells leaked. Add mutant `interp-deadline-vtimeline-qended` in `compiler/nb2/interp/testdata/mutants.json`. Run `ergo fmt`.

## Read first
compiler/nb2/interp/interp.ergo:95-155,889-925; compiler/nb2/interp/seq.ergo:480-605,1204-1240,3111-3135; compiler/nb2/interp/timeline.ergo; compiler/nb2/interp/tokens.ergo; compiler/nb2/interp/host.ergo; compiler/nativert/ergo_timeline.c:168-173.

## Ask
Decide alone.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nb2/interp/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
compiler/nb2/interp/interp.ergo, compiler/nb2/interp/seq.ergo, compiler/nb2/interp/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo fmt --check ./nb2/interp'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp'`
3. `go run ./scripts/mutants -check-apply compiler/nb2/interp`
4. `m=$(mktemp /tmp/w1214g-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^interp-deadline-vtimeline-(fire-on-advance|qended)$' compiler/nb2/interp > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of ^interp-deadline-vtimeline-(fire-on-advance|qended)$ survives'; }; rm -f "$m"; [ $rc -eq 0 ]`
5. `go run ./scripts/residue`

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
