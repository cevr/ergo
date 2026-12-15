Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS (branch ember/nativert-prebuilt-has-darwin-arm64-objects, base 5986787de2175b8d154f94a5bc0aa94ebe42cbb8 = origin main 547, landed 2026-12-15T04:45Z)

## Why
After NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS the generator has a table of targets. This unit adds darwin/arm64: Mach-O objects compiled on a Mac with the pinned flags, written to compiler/nativert/prebuilt_darwin_arm64.ergo with `PrebuiltDarwinArm64()`. The table cannot be made on Linux, so each table records the digest of the C sources it was built from (`PrebuiltSourcesSHA256`, prebuilt_linux_amd64.ergo:10): on Linux `-check` recomputes the digest and prints `STALE darwin/arm64` (exit 1) when the sources moved since the Mac built it. compiler/obs/native/native.ergo:87 takes the table for darwin, which removes the last `cc` a user's command reaches.

Class: R3 Mach-O chain (MAC) and item 6 (the C compiler), from LC (LC-NB2-EMIT-ARM64-AND-DARWIN-MACHO, split by cause): no prebuilt runtime exists for darwin/arm64, so a Mac user's build and `ergo record` would need cc

## Done (the law)
From the repository root, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -f compiler/nativert/prebuilt_darwin_arm64.ergo || { echo 'missing compiler/nativert/prebuilt_darwin_arm64.ergo'; exit 1; }; } && { [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && go run ./scripts/nativert-prebuilt -check -target darwin/arm64 && t=$(mktemp /tmp/j-done.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])PrebuiltDarwinArm64ObjectsAreMachOArm64\$" ./nativert' > "$t" 2>&1; grep -E '^(ok|FAIL|PASS|ergo test)' "$t" | cut -c1-200; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*PrebuiltDarwinArm64ObjectsAreMachOArm64([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
Red at the base: NOT RUN by the root (the file compiler/nativert/prebuilt_darwin_arm64.ergo is absent on main 547: checked). The planner read: RAN at bd51a4b560: `ls compiler/nativert/prebuilt*` prints prebuilt_linux_amd64.ergo and prebuilt_test.ergo only. Red after NATIVERT-SYS-LAYER-HAS-A-DARWIN-ARM (the C does not compile for darwin before it) and NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS (the generator's target table). This unit is MAC: its Done runs on an Apple Silicon Mac (on Linux it stops at its Darwin guard, which is not evidence of the cause; the cause is the READ above). Its staleness check runs on Linux; the table itself cannot be made there: clang on the workbox has no macOS SDK (`'bits/wordsize.h' file not found` when cross-compiling compiler/nativert for arm64-apple-macos). Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Add the darwin/arm64 row to the generator's target table: compiler `clang -target arm64-apple-macos13` (state the minimum version in the request), Mach-O output. On a host that is not a Mac the target is not built; `-check` compares only the recorded source digest and prints STALE on a difference. 2. Generate the table on the Mac. 3. Test `PrebuiltDarwinArm64ObjectsAreMachOArm64` in prebuilt_test.ergo (a fixed case: every object decodes with objfmt.DecodeMachO64 with cputype arm64, and the unit names equal the darwin unit list). Mutant `nativert-prebuilt-darwin-serves-an-elf-table`, same killer. 4. native.ergo:87 gains the darwin arm and the law `RecordTakesThePrebuiltRuntimeWhereOneExists` gains the platform. 5. `ergo fmt`.

## Read first
scripts/nativert-prebuilt/main.go (after NATIVERT-PREBUILT-HAS-LINUX-ARM64-OBJECTS); compiler/nativert/prebuilt_linux_amd64.ergo:1-60; compiler/obs/native/native.ergo:80-100.

## Ask
Decide alone: the names of unexported helpers, the fixture text of the test, the ledger row ids. Ask the root before: changing a refusal's or a diagnostic's wording that another unit's Done greps, exporting a name this brief does not list, or writing outside writable_paths. Stop and report if a file does not fit the lines named in read. Ask the root which Mac runs the unit and how its result comes back (the macOS check of AGENTS.md runs on every batch head before main). Ask the root before deciding: who regenerates the darwin table when a Linux unit changes the runtime's C (assumption: the lander's macOS check does, and a STALE table blocks main, not the unit).

## From the root
Known reds at this base (main 547), not yours; none is in your lines below, and if you meet one say "same at the base" and go on: (1) TestCompilerCheckAgrees of internal/selfhostcheck (a known-reds row); (2) `go run ./scripts/examples`; (3) TestSelfHostedLintHoldsCeilings (the three standing red lines of the tables of main 543 to 545); also `cd modules/cells && ergo test ./...` and `cd modules/wayland && ergo test ./...` (S108; their fixes are in the trial). "ergo lint A B" exits 2 for two paths: lint one path at a time. SHARED LEDGER: compiler/nativert/testdata/mutants.json is edited by other units that run beside yours. Change only your own rows; add a new row at the END of the array; never reformat or reorder the file. The root merges the ledgers at intake. OWNER (relayed by the Bite root 04:40Z 2026-12-15, verbatim): "the goal is that ergo also builds on the mac, so that gap should be fixed ourselves while the native work is being done in that session". This unit is the first of the Mac half; the Linux half (emit selects its target and writes Mach-O) runs beside it as batch bite-1 and touches none of your files. This unit was planned by planner J (Fable, 2026-12-13) at bd51a4b560 and was NOT screened by the root at main 547: if a file or line the brief names is not as it says at your base, say which and go by the file. HOST: an Apple Silicon Mac with the Xcode command line tools.

## Writable
scripts/nativert-prebuilt/main.go, scripts/nativert-prebuilt/main_test.go, compiler/nativert/prebuilt_darwin_arm64.ergo, compiler/nativert/prebuilt_test.ergo, compiler/obs/native/native.ergo, compiler/nativert/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. `{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && go run ./scripts/nativert-prebuilt -check -target darwin/arm64`
2. `go run ./scripts/nativert-prebuilt -check # on Linux: the two Linux tables are fresh and the darwin digest matches`
3. `go test -count=1 ./scripts/nativert-prebuilt`
4. `go run ./scripts/residue`

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): tmp/orchestrate/wf10/roadmap/ROADMAP.md (owner, 2026-12-11: "we should have kind of a roadmap, detailed enough so that we don't need to be blocked in the future"; "for now, our goal is get off to native backend, and we can fix the fallout after we're done"), milestone R3 (M1): every ergo command passes in the Go-free environment on Linux x86-64, then arm64 and Mach-O; LANG-COMPLETE-1209/planner.md sections 2, 3.4, 4 and 6.1; the riff's rules of 2026-12-11 (no new .go under internal/stage0*, internal/residue, runtime/v1 or runtime/rt; a Go-free twin deletes its Go counterpart or names the caller that blocks it; name the mutant each new test catches).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
