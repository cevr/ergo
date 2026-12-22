# deps

A package dependency resolver. It reads a manifest (a project's own needs and the registry of releases it may choose from), chooses the newest version of each package that keeps every constraint on it, and prints the packages in the order to build them (`deps resolve`), the shortest chain of needs that pulls one package in (`deps why PACKAGE`), or each need between the chosen packages (`deps graph`). `-f FILE` names the manifest (default `deps.txt`).

```text
# a comment
project site
  needs web ^2.1
  needs log >=1.2 <2

package web 2.3.1
  needs log ^1.4
```

Constraints are npm ranges, read by std `semver` as node-semver reads them: `=V`, `>=V`, `>V`, `<=V`, `<V`, `^V`, `~V`, x-ranges (`1.x`, `*`), partial versions, hyphen ranges and `||`, several comparators in one want meaning all of them. A release version is a full `MAJOR.MINOR.PATCH`.

Tag: `default`. It is an original program, not a port. Its goldens were made by running the program and checked by hand against the manifest in `testdata/`.

## Layout

The program is a module of packages (`ergo.mod`: `module deps`), in the Go layout:

| folder | what it holds |
| --- | --- |
| `graph/` | A directed graph over any ordered node type. `graph.ergo` (`Graph[N ordered]`, `Of`, `Add`, `Link`, `Order` failing `Cycle[N]` with the cycle's path, `Path`, and their laws). Pure. |
| `resolve/` | The resolver and its contract. `index.ergo` (the contract `Index`, an operation type with two laws, its failures, and `Constraint`: a std `semver.Range` with the text the manifest wrote), `resolve.ergo` (`Resolve`, its failures `NoVersion`, `NoPlan`, `TooHard`, `Circular`, and `Why`), `table.ergo` (`Table`, an in-package `Index`, and the generators the laws run over), `faulty_tests.ergo`. Pure but for its `Index`. |
| `manifest/` | The file format. `manifest.ergo` (`Manifest`, `BadLine`, the machine `Reader` whose state is the block being read, `Step`, `Read`, `Format` and two laws), `tests.ergo` (the stories of its lines). Pure. |
| `memory/` | `Registry`, the `Index` of a manifest's releases (`NewRegistry`), which keeps `Index`'s laws and, by the law `ResolvesAsTable`, resolves as `resolve.Table` does. |
| `cmd/deps/` | The binary. `main.ergo` binds the host's `os.Process`, `fs.Files` and `io.Stdout`, and a `memory.Registry` of the manifest, and is the only place that chooses them. Its law `EveryPlanResolvesAgain` runs the commands over an `fstest.Memory`; the recorded cases under `cases/` hold each command's output and each failure's message. |

## What it shows

- **A typed failure that carries the evidence.** `graph.Order` fails `Cycle[N]{Path}`, the path of the cycle; `resolve.Resolve` fails `NoVersion{Name, Wants}` with every want on the package and who wrote it, `Circular{Path}` with the pinned versions in the ring, `NoPlan`, `TooHard{Steps}`, `UnknownPackage` or `UnknownVersion`. `cmd/deps` catches each by name, with no `case _`, and prints it (`deps: no version of log keeps every want:` and each want with its source).
- **A union and exhaustive `match`.** The manifest reader matches the pair `(first word, indented)`; versions and ranges are std `semver`'s.
- **A machine.** `manifest.Reader` is `machine[Block, Signal]`: its state is `Top | InProject | InRelease`, a line `Enter`s a block, a needs line `Stay`s with one more need, a comment is `Ignore`d, and the end is `Done` with the manifest. For a whole document, `Read` streams the lines through the narrower `Step`, then calls `Finish` for the manifest. Both operations report invalid input as `BadLine`.
- **A contract in the domain, providers named after their dependency.** `resolve` declares `Index` with the laws `VersionsAreNewestFirst` and `EveryVersionHasNeeds`; `resolve.Table` and `memory.Registry` provide it; `main` chooses `memory.Registry`.
- **A backtracking search over a pointer.** `solve` is a Go programmer's depth-first search with a step budget in a `*search`, which also records the first dead end that one package is to blame for.
- **Laws, each killed by its own mutant.** `graph` states seven (`OrderRespectsEdges`, `OrderHasEveryNodeOnce`, `OrderIsDeterministic`, `CycleIsAClosedWalk`, `BackEdgeIsACycle`, `PathFollowsEdges`, `PathIsShortest`), `resolve` three (`ResolutionIsSound`, `ResolutionIsDeterministic`, `NoVersionIsHonest`) and two on `Index`, `manifest` two (`ReadInvertsFormat`, `NoiseChangesNothing`). `ergo test` runs each, and `cmd/deps` checks that a resolved plan, pinned exactly, resolves to itself. For each law there is a mutant of the program that breaks it, and the law itself fails on it (18 of 18 when `semver` was still this program's, `mutants.json` in the batch-12 ex-upgrade run dir; its six laws moved to std `semver`'s with SQ4).

## Run it

```sh
sh scripts/build-ergo.sh
./bin/ergo run examples/deps/cmd/deps resolve -f examples/deps/testdata/deps.txt
./bin/ergo test examples/deps/resolve
./bin/ergo test ./examples/deps/cmd/deps --cases examples/deps/cases
```

## Cases

`resolve`, `why`, `graph` (the three commands over `testdata/deps.txt`), `conflict` (`NoVersion` with its wants), `ring` (`Circular`), `why-not-needed`, `bad-line`, `missing-file`, `usage` and `help`.

## Limits found

Each is written up with a repro in the lane's gap file (`gaps-ex-d.md`).

- **G-ex-d-9** (still open after T4) Generated ints rarely meet, so the laws' generators are steered by hand (`resolve.NameOf`, `Few`, `RootOf`, `graph.Crowded`, `Few`, `Downhill`). Measured at batch 12 with T4's wider generators, seeds 1 to 5: with the graph steering removed, mutants g1 and g5 survive their own laws; with the names and versions not folded mod 3, r1 survives and r3 is killed by one seed of five. So the steering stays.
- **G-ex-d-12** (closed in L9 by owner decision): `needs` stays a keyword, as `fails` and `takes` do; a parameter named `needs` gets "needs is a keyword (the capability row) and is not a name; choose another name" (batch-12 K4).
- **G-ex-d-13** A top-level law is not generic, so the graph laws are stated at `int` nodes. Since L4 a law of a generic operation type runs at each provider's instance (`examples/relay`); `graph.Graph` is a record with functions, not an operation type, so its laws stay at `int`.
- **G-exup-1** (closed in batch 13) `ergo test` runs the laws of `resolve.Index` against `memory.Registry` too, in package `memory`, building each provider with `NewRegistry`; `memory/tests.ergo` checks them again over the steered names.
- Known from other lanes: a required positional argument's `Get` is an `Option` (std-strengths F1).

Closed in batch 12: **G-ex-d-10** (L3: `return` leaves a `with`, so `report`, `SoundOrFailed`, `Honest` and `ringOf` are gone); **G-ex-d-14** and G-ex-b-15 (the value rule: `appended`, `appendedNeed`, `copiedWants` and `graph.copied` are gone, and `pinned` copies by assignment); **G-ex-d-5** (W3: `Manifest` has `==`, so `manifest.Same` is gone); G-ex-b-16 (K3: `let b = if …` needs no annotation); the property tests that restated the laws (V1 runs the laws, and the 18 mutants of `mutants.json` are now killed by the laws themselves, seeds 1 to 3); the hand `fs.Files` of `cmd/deps`'s tests (U1: `fstest.NewMemory`).
