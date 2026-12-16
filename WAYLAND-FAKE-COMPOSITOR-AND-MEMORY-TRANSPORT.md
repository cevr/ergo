Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WAYLAND-FAKE-COMPOSITOR-AND-MEMORY-TRANSPORT (branch ember/wayland-fake-compositor-and-memory-transport, base 473b5373179ee454d391d348b44fdd7e3ff809ec = origin wf10-keep/trial at 01:45Z 12-16)

## Why
Implements `modules/wayland/client/memory.ergo` (`FakeTransport` and `MemoryShmBuffer`, both `..core.Closer`, failing typed `TransportClosed` on EOF with zero `(T, bool)` returns) and `modules/wayland/fake/{compositor.ergo,compositor_test.ergo}` (deterministic wire-level Wayland server validating headers, bound objects, opcodes, `xdg_surface.ack_configure` before commit, `xdg_wm_base.ping`/`pong`, `wl_shm` `ARGB8888` frame snapshots, `wl_buffer.release`, and scripted pointer/key/configure/close injections), passing `HandshakeAdvertisesGlobalsAndConfigures`, `PingPongAlwaysReplies`, `CommitWritesPixelsAndReleasesOldBuffer`, `PointerAndKeyEventsMapToInput`, and `ProtocolViolationFailsTyped`, and killing mutant `wayland-xdg-pong-wrong-serial`.

Class: Class 4 (Linux Wayland window host, part 3 of 4): deterministic wire-level FakeCompositor and in-memory FakeTransport (typed TransportClosed, owned Closer)

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f modules/wayland/fake/compositor.ergo && test -f modules/wayland/client/memory.ergo || { echo 'missing fake/compositor.ergo or client/memory.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/nh-wlfake.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/wayland && ../../bin/ergo test --fresh ./fake' > "$d/log" 2>&1; rc=0; for law in HandshakeAdvertisesGlobalsAndConfigures PingPongAlwaysReplies CommitWritesPixelsAndReleasesOldBuffer PointerAndKeyEventsMapToInput ProtocolViolationFailsTyped; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$law([[:space:]]|$)" "$d/log" || { echo "not ok in modules/wayland/fake: $law"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1 (and after Unit 2): `modules/wayland/fake/compositor.ergo` and `modules/wayland/client/memory.ergo` do not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
0. RULING 41 (2026-12-15): the contract files of modules/wayland/{client,proto,screen} that SPEC-NATIVE-WAYLAND-WINDOW-HOST committed were removed from the tree (unit MODULES-WAYLAND-CONTRACTS-WAIT-FOR-THEIR-FIRST-PROVIDER; its request lists the paths) because a contract with no provider is an S108 error on main. If a contract your unit PROVIDES is missing at your base, restore it first, byte for byte: `git show 1fdacca9bb5e7e4af75c350007c7dd425dbfe19b:<path> > <path>`, never edit it after, and give back the spec item numbers it cites if they were unnumbered (take that paragraph's form from 1fdacca9bb). Restore only what you provide: a contract with no provider at your head must stay out. 1. Leave `modules/wayland/client/contracts.ergo` untouched. 2. Implement bidirectional in-memory `FakeTransport` (`NewPair() (FakeTransport, FakeTransport)`) and `MemoryShmBuffer` in `client/memory.ergo` with typed `TransportClosed` failure on closed peer EOF and `..core.Closer`. 3. Implement `FakeCompositor` in `fake/compositor.ergo` + `compositor_test.ergo` per `docs/specs/native-window-host.md` (`units/UI-WAYLAND-WINDOW/spec.md:172-215`), with the 5 compositor laws co-located beside `FakeCompositor` and mutant `wayland-xdg-pong-wrong-serial`.

## Read first
docs/specs/native-window-host.md; modules/wayland/client/contracts.ergo; modules/wayland/proto/{display,shm,xdg,seat}.ergo; tmp/orchestrate/wf10/units/UI-WAYLAND-WINDOW/spec.md:172-215.

## Ask
Decide alone: internal object map representation in FakeCompositor. Zero wall-clock waits; zero `(T, bool)` signatures.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: modules/wayland/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. docs/spec/stdlib.md is also edited by UI-GROUP-ARGS-SPEC 5961f75700 (at the intake, not in your base): keep your edit to its own section; a conflict at the intake is a merge round. The opcodes of WAYLAND-PROTO f186f04c93 (in your base) were never checked against the protocol XML: if the fake compositor finds one wrong, say which in your request and do not fix it outside Writable. This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
modules/wayland/client/memory.ergo, modules/wayland/fake/compositor.ergo, modules/wayland/fake/compositor_test.ergo, modules/wayland/testdata/mutants.json, modules/wayland/client/**, docs/spec/stdlib.md, docs/specs/native-window-host.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/wayland && ../../bin/ergo lint ./client && ../../bin/ergo lint ./fake && ../../bin/ergo fmt --check ./client && ../../bin/ergo fmt --check ./fake'`
2. `go run ./scripts/mutants -check-apply modules/wayland`
3. `m=$(mktemp /tmp/nh-mut-wlf.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^wayland-xdg-pong-' modules/wayland > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'mutant ^wayland-xdg-pong- survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Pure Ergo, deterministic in-memory wire peer, typed `TransportClosed`, owned `Closer` handles; EMBER budget.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
