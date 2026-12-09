Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# ATLAS-KERNEL-CELL-SHOWS-EVERY-RETURNED-VALUE (branch ember/atlas-kernel-cell-shows-every-returned-value, base 21e8f02b18d68b4438e95d54f4a2861b67b5168e = origin wf10/atlas-kernel-one-live-vm-fixture)

## Why
The Atlas kernel worker (examples/atlas/cmd/atlas-kernel; its Luau state is internal/experimental/kernelprobe/native/luau_c/luau_c.cpp) answers a cell with one "ended" frame whose "value" is the cell's result. An eval of a model working through it (2026-12-09) found that a cell that returns several values shows only the first: `return 1, 2` ends with "value":1, and the model loses the rest without a word. A second finding of the same eval is NOT this unit: a table holding a nil field shows as [].

## Goal
A cell's ended frame carries every value the cell returned, in order, and a host can tell "one value" from "several":
- `return 1` keeps today's frame exactly: "value":1 (no frame of an existing test changes).
- `return 1, "a", true` ends with a frame that holds all three in order. Choose the shape by reading how the frame is written and read today (luau_c.cpp's ended writer; modules/atlas/kernel/worker/frames.ergo reads the worker's frames on the Ergo side): the smallest additive one, for example a "values":[1,"a",true] member present only when the count is not one, with "value" still the first. Say the shape in the hand-back; it is a wire addition, never a change of an existing member.
- `return` with no value keeps today's frame.
- A returned nil in the middle (`return 1, nil, 3`) keeps its place (three entries, the second null).
Deterministic: the same cells give the same bytes.

## Done (the law)
With OUT an empty scratch directory (the root of this host gives you LUAU_SRC, a prebuilt Luau source tree; do not fetch your own):
`sh internal/experimental/kernelprobe/native/build_worker.sh "$OUT" && KERNELPROBE_LIB_DIR="$OUT" go test -count=1 -v -run '^TestWorkerCellShowsEveryReturnedValue$' ./internal/experimental/kernelprobe`
prints `--- PASS: TestWorkerCellShowsEveryReturnedValue` (not SKIP) and exits 0. At the base the test does not exist ("no tests to run"): that is red. The test drives the built worker like its neighbours in worker_test.go, one session with the four cells above, each checked on its ended frame, and the session run twice gives identical lines.

## Read first
internal/experimental/kernelprobe/worker_test.go (TestWorkerCellHasJSON is the newest neighbour); luau_c.cpp: where a cell's results become the ended frame's "value"; modules/atlas/kernel/worker/frames.ergo (do NOT edit it: if the Ergo side must learn the new member, that is a line in your hand-back and the next unit); AGENTS.md "Tests".

## Writable
internal/experimental/kernelprobe/native/luau_c/luau_c.cpp and internal/experimental/kernelprobe/worker_test.go (only your new test and a helper it needs). Nothing else.

## Also green before you hand back (quote each exit code)
1. `go vet ./internal/experimental/kernelprobe/...`
2. `KERNELPROBE_LIB_DIR="$OUT" go test -count=1 ./internal/experimental/kernelprobe` exits 0 with no failing test
3. `go run ./scripts/residue` (exit 0, no output; AFTER your commit)
The mutant for the test rule: name in the hand-back the one-line change to your code that each cell catches (for example "the writer stops after the first result"); this package has no ledger file, do not create one.

## Not yours (a line in the hand-back if you meet them)
A table holding a nil field shows as []; the Ergo side's reading of the new member.

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row: name, origin, file, from, to, and the killer fields the neighbours carry). No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch. Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- You have no question channel worth waiting on: decide from the files and say what you assumed.
- Write nothing outside the writable paths. Never edit a generated file or anything under internal/linked.

## Hand back (as your last message, plain text)
The head commit; the Done command's exit code at the base (before your change) and at your head, each with its last output line; each "also green" command with its exit code; each new ledger row (name, the from and to text, which test kills it); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.