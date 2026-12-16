Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# NATIVERT-DARWIN-SCHEDULER-RUNS-A-SPAWNED-FIBER (branch ember/nativert-darwin-scheduler-runs-a-spawned-fiber, base 1a1246c3357dd3dedd800de988901b764c7618d3 = the Mac's hello head with the thread-block prologue (origin ember/ergo-build-on-a-mac-runs-hello); it is not in the trial yet: stack on it)

## Why
On darwin/arm64 a task spawned through the native runtime's scheduler never runs: the hello worker found that the spawning bump fiber is never resumed, and its second-thread test goes around the scheduler with ergo_darwin_call_on_thread. So a native Mac program runs only while it stays on its first fiber: every example with a task, an actor or a timeout is out, and NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64 cannot be judged. After this unit a task spawned by task.Go on a Mac runs to its end and is joined, with the output and exit code of the Go route, and the step counter's thread-specific slot (CountStepTSD) is read correctly on a worker thread.

Class: a roadmap blocker (it unblocks NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64; named by the Mac root from the hello hand-back, 06:1xZ 12-16; cause NOT yet read by anyone)

## Done (the law)
From the repository root, this line exits 0 on an Apple Silicon Mac:
```
{ [ "$(uname -s)-$(uname -m)" = Darwin-arm64 ] || { echo 'this Done runs on an Apple Silicon Mac'; exit 1; }; } && f=$(git grep -l -E '^[[:space:]]*(law|test) DarwinArm64PrologueReadsThreadBlockAndRuns[ ({]' -- compiler | head -n 1) && { [ -n "$f" ] || { echo 'no DarwinArm64PrologueReadsThreadBlockAndRuns under compiler/: the base is not the hello head'; exit 1; }; } && d=$(dirname "$f") && { git grep -q -E '^[[:space:]]*(law|test) DarwinArm64SpawnedTaskRunsAndJoins[ ({]' -- "$d" || { echo "missing DarwinArm64SpawnedTaskRunsAndJoins in $d"; exit 1; }; } && t=$(mktemp /tmp/j-done.XXXXXX) && { sh -c "cd compiler && ../bin/ergo test --fresh -k '(^|[.])DarwinArm64SpawnedTaskRunsAndJoins\$' ./${d#compiler/}" > "$t" 2>&1; grep -E '^(ok|FAIL|PASS|ergo test)' "$t" | cut -c1-200; awk '/^ok (law |test )?([A-Za-z0-9_]+[.])*DarwinArm64SpawnedTaskRunsAndJoins([[:space:]]|$)/{ok=1} /^FAIL/{f=1} END{exit !(ok && !f)}' "$t"; rc=$?; rm -f "$t"; [ $rc -eq 0 ]; }
```
The test DarwinArm64SpawnedTaskRunsAndJoins sits beside DarwinArm64PrologueReadsThreadBlockAndRuns (same package, same helpers). It builds, with the self-hosted compiler for darwin/arm64, at least two programs and runs each: (1) main spawns a task with task.Go, the task computes a value in a loop long enough to yield at least once, main joins it and prints the value; (2) two tasks hand a value back and forth over a channel a fixed number of times and main prints the count. Each program's stdout and exit code equal the Go route's for the same source. A third case proves the step counter on a worker thread: a task under a step limit (the limit the std task tests use) is stopped by the limit on darwin as on the Go route. Red at the base: the test does not exist; and the program of case 1, built by hand at the base, never prints (quote what it does: hang, crash, exit code). If case 1 already passes at the base, stop and say so.

## Method
1. Reproduce at the base with the smallest program (case 1) and say in one sentence where the spawned fiber is lost: created and never queued; queued and never picked (the darwin worker loop or the kqueue park in io_darwin_kqueue.c never returns to the run queue); picked and the first switch into it faults or returns at once (the arm64 context switch, the new fiber's stack and guard, or the thread block: your own change publishes it by ergo_darwin_tb_init and reads it through TPIDRRO_EL0 and a pthread TSD slot, and a fiber switch on another thread must see that thread's block, not the spawner's). That sentence is a result even if the fix does not fit (hand it back).
2. Fix the cause in the runtime's darwin arm: no change to a Linux path without asking; no second scheduler; ergo_darwin_call_on_thread stays only where a test needs a bare thread.
3. `make -C compiler/nativert test-host` exits 2 at the base on a Mac (the getfsstat worker: "same at the base", ergo_net.c). If the scheduler's C tests cannot run on a Mac because of it, say what stops the build in one line under Left; do not fix ergo_net.c here unless it is one guarded include.
4. Regenerate the darwin table on the Mac (the generator's darwin target) and commit prebuilt_darwin_arm64.ergo; NEVER commit internal/linked or prebuilt_darwin_arm64_live.ergo from a Mac (say "linked is stale" in the hand-back: the root regenerates both on Linux).
5. One mutant row per fix site in the ledger of the package that holds the test (the row reverts the fix; the test kills it), judged fresh.

## Read first
compiler/nativert: the scheduler, fiber and darwin io units (docs units.md line 156 lists sched.c, fiber.c and io_darwin_kqueue.c under one Owns), ergo_os_darwin.c (ergo_darwin_tb_init), the arm64 context switch; compiler/nativeabi/thread.ergo; your own hand-back of ERGO-BUILD-ON-A-MAC-RUNS-HELLO (Left: the darwin scheduler task path; CountStepTSD on a worker thread); AGENTS.md "Tests".

## Ask
Ask the Mac root (it relays to the Ergo root) before: changing a file that the Linux build compiles in a way that alters a Linux path; adding a runtime unit to the darwin list (ruling 43: the list is declared); changing how emitted code finds the thread block (decided 02:26Z 12-16: TPIDRRO_EL0 plus a TSD slot).

## From the root
Known reds at this base, not yours; if you meet one say "same at the base" and go on: TestCompilerCheckAgrees; `go run ./scripts/examples` (the modules/desktop layout preflight; its fix is in the fold); TestSelfHostedLintHoldsCeilings. OBJFMT-MACHO-LINKS-NATIVERT-LIBSYSTEM-AND-TLV-IMPORTS (hel, 1e995defc4) is entering the trial and also writes compiler/objfmt/machoexec.ergo (the libSystem list, archive reach, GOT/TLV relaxation): do not rework the linker here beyond a symbol this fix needs; name each symbol you add so the root merges the lists. linux/arm64 has no ergo_stack_grow_trap definition (your Left line): not this unit's.

## Writable
compiler/nativert/ (the scheduler, fiber, darwin io and darwin os units and their headers: the darwin arms), compiler/nativert/prebuilt_darwin_arm64.ergo, the package that holds DarwinArm64PrologueReadsThreadBlockAndRuns (the new test and its helpers), that package's testdata/mutants.json, compiler/objfmt/machoexec.ergo (only a libSystem symbol the fix imports). Nothing else; never internal/linked, prebuilt_darwin_arm64_live.ergo or prebuilt_linux_*.ergo.


## Also green before you hand back (quote each exit code; a line that needs a tool this host lacks: quote the exact error and go on, the root runs every line on Linux)
1. the Done of ERGO-BUILD-ON-A-MAC-RUNS-HELLO and `DarwinArm64PrologueReadsThreadBlockAndRuns` still pass (quote each)
2. `sh -c 'cd compiler && ../bin/ergo lint ./<the test's package> && ../bin/ergo fmt --check ./<the test's package>'`
3. `go run ./scripts/mutants -check-apply <the test's package path>`
4. the new rows judged fresh: `go run ./scripts/mutants -fresh -workers 2 -run '^<your row prefix>' <the test's package path>` ends "mutants: N judged: N killed"
5. `go run ./scripts/nativert-prebuilt -check -target darwin/arm64` (red only on the live digest is expected: say so)
6. `go run ./scripts/residue`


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
