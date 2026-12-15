Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-TERM-OWNED-GUARD-MOUSE-AND-KITTY (branch ember/std-term-owned-guard-mouse-and-kitty, base d79bf1a0595d6d3942b71346d5793eb66c25ab92 = origin main 546, landed 2026-12-15T03:26Z)

## Why
`std/term/term.ergo:110,147` exposes mode entry only via bracket callbacks (`Raw`, `NoEcho`), while `std/term/keys.ergo:354-387` maps Kitty functional PUA codes `57348..57399` to PUA `Char` runes, emits duplicate events on Kitty `:3u` key releases, and drops SGR mouse press/release/move/drag (`ESC [<b;x;yM`/`m`) and focus (`ESC [I`/`ESC [O`) into `Other`. After this unit: `std/term/guard.ergo` adds owned `Guard` (`..core.Closer`) and `Enter(m Mode) Guard fails NotTerminal needs Terminal` with law `GuardCloseIsIdempotentAndLIFO`; `std/term/keys.ergo` decodes Kitty functional PUA `57348..57399` to `Insert`/`Delete`/arrows/`PageUp`/`PageDown`/`Home`/`End`/`F{1..35}` and filters `:3` release events; `std/term/mouse.ergo` adds `Mouse`, `MouseAction`, `MouseButton`, `ParseMouse`, `EncodeMouse`, and `ParseFocus` with law `KittyFunctionalAndSgrMouseRoundTrip`, killing mutants `term-guard-double-close-pops-outer`, `term-kitty-pua-decoded-as-char`, and `term-sgr-mouse-release-treated-as-press`.

Class: Class 4 (terminal host std surface): pure-Ergo owned term.Guard (..core.Closer), Kitty functional PUA + release filter, and SGR mouse/focus decoding in std/term

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f std/term/guard.ergo && test -f std/term/mouse.ergo || { echo 'missing std/term/guard.ergo or std/term/mouse.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/nh-termkeys.XXXXXX) && { sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -k "(^|[.])(GuardCloseIsIdempotentAndLIFO|KittyFunctionalAndSgrMouseRoundTrip)$" ./term' > "$d/log" 2>&1; rc=0; for law in GuardCloseIsIdempotentAndLIFO KittyFunctionalAndSgrMouseRoundTrip; do grep -Eq "^ok (law |test )?([A-Za-z0-9_]+[.])*$law([[:space:]]|$)" "$d/log" || { echo "not ok in std/term: $law"; rc=1; }; done; grep -a -E '^(FAIL|panic)' "$d/log" | cut -c1-200; grep -a -q -E '^(FAIL|panic)' "$d/log" && rc=1; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN by the root at the trial tip 84c07273c1 (what main 546 landed, before its regenerate commit) up to its first build step: exit 1, last line `missing std/term/guard.ergo or std/term/mouse.ergo`. The planner read: NOT RUN (planner ran nothing). READ at bb867132f1: `std/term/guard.ergo` and `std/term/mouse.ergo` do not exist; `std/term/keys.ergo:354-387` has no `57348` functional key mapping and rejects `final != 'M'` in `mouseKey`. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Write `std/term/guard.ergo`: `type Guard { closed sync.Ref[bool], restore func() } implements core.Closer`, `func Enter(m Mode) Guard fails NotTerminal needs Terminal` (calls `Terminal.SetMode(m)` and captures a non-ambient restore thunk or `sync.Ref` state), `func Close(g own Guard)` (atomically flips `closed` once and calls `restore()`), and law `GuardCloseIsIdempotentAndLIFO` over `NewScript`. Keep `term.ergo` untouched so `Raw`/`NoEcho` and `term.Key` variants remain compatible with existing callers. 2. Update `std/term/keys.ergo:354-387`: map Kitty `CSI u` codes `57348..57399` (`57348` `Insert`, `57349` `Delete`, `57350..57353` arrows, `57354..57355` `PageUp`/`PageDown`, `57356..57357` `Home`/`End`, `57364..57398` `F{1..35}`) to their named `Key` variants before `withMods`, and inspect `:event-type` in `CSI code ; mods:event u` so `:3` release tokens are skipped in `Decoder.Feed`. 3. Write `std/term/mouse.ergo`: `MouseAction = MouseDown{} | MouseUp{} | MouseMove{} | MouseDrag{} | MouseWheelUp{} | MouseWheelDown{}`, `MouseButton = LeftButton{} | MiddleButton{} | RightButton{} | NoButton{}`, `Mouse { Action MouseAction, Button MouseButton, Mods Mods, Col int, Row int }`, `ParseMouse(bytes string) option.Option[Mouse]`, `EncodeMouse(m Mouse) string`, `ParseFocus(bytes string) option.Option[bool]`, and law `KittyFunctionalAndSgrMouseRoundTrip`. 4. Add the 3 mutant rows to `std/term/testdata/mutants.json`.

## Read first
std/term/term.ergo:40-260; std/term/keys.ergo:110-425; hosts/opentui/tui/keys.ergo:1-140.

## Ask
Decide alone: helper names in guard.ergo and mouse.ergo. Do not add variants to `term.Key` (so `std/prompt` and `examples/gent` matches stay untouched) and do not touch `std/term/term.ergo`.

## From the root
Known reds at this base (main 546), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 and 544). A FOURTH red line of table 544 is in your neighbourhood: `cd modules/cells && ergo test -j 4 ./...` exits non-zero at your base with five `error S108` lines for modules/cells/session/contracts.ergo and modules/cells/faketerm/contracts.ergo (contract-only packages of the spec unit, no provider yet). It is not yours: a unit on the Linux host removes those two files until their provider lands (ruling 41). Do not touch them; if one of your lines runs `./...` in modules/cells and is red ONLY by those S108 lines, say "same at the base" with the lines. "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: std/term/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. This unit was planned by NATIVE-HOSTS (Carbon) at bb867132f1, before its spec unit SPEC-NATIVE-TERMINAL-HOST (40bd7642d1, on main since 544) existed, and screened at f524574166; the spec text is law where the brief and it differ (docs/stdlib.md "UI cell host", docs/decisions.md 2026-12-14): if a file or line the brief names is not as it says at your base, say which and go by the file.

## Writable
std/term/guard.ergo, std/term/keys.ergo, std/term/mouse.ergo, std/term/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo lint ./term && ../bin/ergo fmt --check ./term'`
2. `sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd std && ../bin/ergo test --fresh -j 2 ./term'`
3. `go run ./scripts/mutants -check-apply std/term`
4. `m=$(mktemp /tmp/nh-mut-tk.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^term-(guard-double-close|kitty-pua|sgr-mouse-release)-' std/term > "$m" 2>&1; grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m"; rc=$?; [ $rc -eq 0 ] || { grep -a -E '^(mutants:|SURVIVED|FAIL)' "$m" | cut -c1-200; echo 'a mutant of std/term survives'; }; rm -f "$m"; [ $rc -eq 0 ]`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): W1214D/NATIVE-HOSTS guarantees yardstick: owned `Closer` resource (`Guard`), zero `(T, bool)` returns (use `option.Option[Mouse]`), 3 mutants judged fresh under 10 minutes on EMBER `darwin-or-linux`.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
