Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# WAYLAND-PROTO-MACHINES-XDG-SHM-SEAT (branch ember/wayland-proto-machines-xdg-shm-seat, base 416ffa4366d168dac207fd133be1f5508c2f1fb3 = origin wf10-keep/trial at 20:00Z 12-15 (git fetch origin wf10-keep/trial; an ancestor of the branch tip))

## Why
Implements `modules/wayland/proto/{display.ergo,shm.ergo,xdg.ergo,seat.ergo,proto_test.ergo}` (leaving `proto/contracts.ergo` untouched): opcodes and typed message builders/parsers for `wl_display`, `wl_registry`, `wl_callback`, `wl_compositor`, `wl_surface`, `wl_shm`, `wl_shm_pool`, `wl_buffer`, `xdg_wm_base`, `xdg_surface`, `xdg_toplevel`, `wl_seat`, `wl_pointer`, and `wl_keyboard`; `SurfaceMachine` enforcing `ack_configure` before `attach`+`commit` and `ping`->`pong` (`ConfigureBeforeAttach`); 2-slot `ShmPoolTracker` enforcing `wl_buffer.release` (`ShmBufferReleasedOnce`); and `wl_pointer.frame` event coalescer + evdev keycode table, killing mutants `wayland-xdg-attach-before-ack` and `wayland-shm-reuse-busy-buffer`.

Class: Class 4 (Linux Wayland window host, part 2 of 4): wl_display/registry, wl_shm double-buffer tracker, xdg-shell SurfaceMachine, and wl_seat frame coalescer in modules/wayland/proto

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f modules/wayland/proto/xdg.ergo && test -f modules/wayland/proto/shm.ergo || { echo 'missing xdg.ergo or shm.ergo in modules/wayland/proto'; exit 1; }; } && d=$(mktemp -d /tmp/nh-wlproto.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/wayland && ../../bin/ergo test --fresh ./proto' > "$d/log" 2>&1; rc=0; for law in ConfigureBeforeAttach ShmBufferReleasedOnce; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$law([[:space:]]|$)" "$d/log" || { echo "not ok in modules/wayland/proto: $law"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: NOT SCREENED by the root. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1 (and after Unit 2): `modules/wayland/proto/{display,shm,xdg,seat}.ergo` do not exist. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
0. RULING 41 (2026-12-15): the contract files of modules/wayland/{client,proto,screen} that SPEC-NATIVE-WAYLAND-WINDOW-HOST committed were removed from the tree (unit MODULES-WAYLAND-CONTRACTS-WAIT-FOR-THEIR-FIRST-PROVIDER; its request lists the paths) because a contract with no provider is an S108 error on main. If a contract your unit PROVIDES is missing at your base, restore it first, byte for byte: `git show 1fdacca9bb5e7e4af75c350007c7dd425dbfe19b:<path> > <path>`, never edit it after, and give back the spec item numbers it cites if they were unnumbered (take that paragraph's form from 1fdacca9bb). Restore only what you provide: a contract with no provider at your head must stay out. 1. Leave `modules/wayland/proto/contracts.ergo` untouched. 2. Implement `display.ergo`, `shm.ergo` (`ShmPoolTracker` implementing `ShmPoolProtocol`), `xdg.ergo` (`SurfaceMachine` implementing `SurfaceProtocol`), and `seat.ergo` (`FrameCoalescer` + Linux evdev US-layout keymap & modifier mask) per `docs/specs/native-window-host.md` (`units/UI-WAYLAND-WINDOW/spec.md:136-150,196-222`), with named test contexts in `proto_test.ergo`. 3. Add mutants `wayland-xdg-attach-before-ack` and `wayland-shm-reuse-busy-buffer`.

## Read first
docs/specs/native-window-host.md; modules/wayland/proto/contracts.ergo; modules/wayland/wire/codec.ergo; tmp/orchestrate/wf10/units/UI-WAYLAND-WINDOW/spec.md:136-150,196-222.

## Ask
Decide alone: evdev keycode lookup table layout in seat.ergo. Never modify contracts.ergo.

## From the root
Known reds at this base, not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck; (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings; (4) 19 tests of scripts/gate (two stale rows of scripts/gate/durations.json; its fix is verified and entering the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: modules/wayland/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. SIBLING FILES: a function whose first parameter is a type of your file is called in the method form (p.F(…)), never bare (the owner ruled it today, q70). This unit was planned on 2026-12-14 at an older base and was not screened: if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
modules/wayland/proto/display.ergo, modules/wayland/proto/shm.ergo, modules/wayland/proto/xdg.ergo, modules/wayland/proto/seat.ergo, modules/wayland/proto/proto_test.ergo, modules/wayland/testdata/mutants.json, modules/wayland/proto/**, docs/spec/stdlib.md, docs/specs/native-window-host.md. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd modules/wayland && ../../bin/ergo lint ./proto && ../../bin/ergo fmt --check ./proto'`
2. `go run ./scripts/mutants -check-apply modules/wayland`
3. `m=$(mktemp /tmp/nh-mut-wlp.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^wayland-(xdg-attach|shm-reuse)-' modules/wayland > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant in modules/wayland/proto survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Pure Ergo machines & exhaustive matches, zero `import go`, leaves SPEC unit files untouched; EMBER single-package budget.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
