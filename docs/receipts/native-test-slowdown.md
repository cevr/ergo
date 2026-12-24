# Native test slowdown: bisect of std/tz/host (2460afedb6..caea483b66)

commit: 308430dd32db5084f8cdbfd5c877d9599dd55bca

2460afedb6 std/tz/host 95 s
caea483b66 std/tz/host 423 s
b778962bbf std/tz/host 400 s
71ea6eb5bc std/tz/host 95 s
bef76421a2 std/tz/host 469 s
09903172bd std/tz/host 97 s
5ed96198f9 std/tz/host 94 s
f8181529a4 std/tz/host 422 s
a0cb33037a std/tz/host 425 s
ad5e632a5a std/tz/host 98 s
308430dd32 std/tz/host 426 s

## Result

The single commit between `2460afedb6` and `caea483b66` after which
`(cd std && ../bin/ergo-self test --fresh -j 1 ./tz/host)` becomes four times
slower is `308430dd32db5084f8cdbfd5c877d9599dd55bca`
(`feat(nb2/interp): model std exec's spawn, replace, pipe and terminal calls in a test folder`):

- Parent `ad5e632a5a` (`308430dd32^`): **98 s** (97.82 s, exit 0, 4 ok)
- Commit `308430dd32`: **426 s** (426.17 s, exit 0, 4 ok) — **4.35x slower**

There is no second step: every measured point fell cleanly into either
`94–98 s` or `400–469 s` (no midpoint between `150 s` and `350 s`).

## Does the same commit explain modules/work/git/checkout?

Yes. Measured on the same box with
`(cd modules/work && ../../bin/ergo-self test --fresh -j 1 ./git/checkout)`
(exit 0, 6 ok / `PASS (6 tests)` at every point):

2460afedb6 modules/work/git/checkout 111 s
ad5e632a5a modules/work/git/checkout 108 s
308430dd32 modules/work/git/checkout 1015 s
caea483b66 modules/work/git/checkout 1106 s

Across `ad5e632a5a` -> `308430dd32`, `modules/work/git/checkout` jumps from
`108 s` (108.30 s) to `1015 s` (1015.00 s) — **9.37x slower** (+907 s),
accounting for the regression across `2460afedb6` (110.79 s) to `caea483b66`
(1106.25 s).

## Which change in 308430dd32 costs the time (read from its diff)

In `308430dd32`, `testsandboxIsOp(name)` (`compiler/nb2/interp/testsandbox.ergo:255`)
changed its default arm from `false` to `execspawnIsOp(name)` -> `execspawnRowOf(name)`
(`compiler/nb2/interp/execspawn.ergo:296`), which builds a local function literal
`let row = func(...)` and returns `option.Option[execspawnRow]` on every fall-through of
`isHostOp(name)` (`compiler/nb2/interp/host.ergo:41`), and `isHostOp` runs on every
`OExt` instruction in the interpreter hot loop (`interp.ergo:718,727`, `poly.ergo:403`,
`seq.ergo:1675`), where every non-host runtime extern falls all the way through to
`testsandboxIsOp`.

Files touched by `308430dd32`: `compiler/nb2/interp/execspawn.ergo` (+1083),
`compiler/nb2/interp/testsandbox.ergo` (+25/-5), `compiler/nb2/interp/host.ergo` (+5/-1),
and `compiler/nb2/interp/testdata/mutants.json` (+8/-4). For `modules/work/git/checkout`,
in addition to the `isHostOp` hot-path overhead, `testsandboxAsk` also inspects
`ergo_exec_run`/`ergo_exec_run_in` via `execspawnHoldsNUL` and starts the perl keeper
via `execspawnOfNUL` whenever a generated command, argument, or environment entry
contains a NUL byte.

No source changes are made here; the fix is a later row.

## Machine and commands

- Machine: lane box `bite-cristian-hel` (8 CPUs, Linux/amd64, `GOMAXPROCS=6`, 16G memory ask), one measurement at a time.
- Per-commit build from `git archive`:
  - `git archive --format=tar COMMIT | tar -x -C WORK`
  - `(cd WORK && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo)`
  - `(cd WORK/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)`
- Timing commands:
  - `std/tz/host`: `(cd WORK/std && ../bin/ergo-self test --fresh -j 1 ./tz/host)` (every point exited 0, 4 ok, `PASS (4 tests)`)
  - `modules/work/git/checkout`: `(cd WORK/modules/work && ../../bin/ergo-self test --fresh -j 1 ./git/checkout)` (every point exited 0, 6 ok, `PASS (6 tests)`)

## Bisect steps

### Step 1: First-parent landings (`2460afedb6..caea483b66`, 18 points)

| Order | Commit | `std/tz/host` | `modules/work/git/checkout` | Role | Subject |
| --- | --- | ---: | ---: | --- | --- |
| 1 | `2460afedb6` | 95 s (94.85 s) | 111 s (110.79 s) | good endpoint | `merge: atlas-the-one-shot-worker-runs-its-cells-on-a-port-the-binary-binds` |
| 2 | `caea483b66` | 423 s (422.63 s) | 1106 s (1106.25 s) | bad endpoint | `chore: regenerate after landing g641` |
| 3 | `b778962bbf` | 400 s (399.91 s) | — | midpoint [8/17] | `merge: 04b4c0c4c5f9028b26e8212eec6a49a245e2c484 (orchestrator)` |
| 4 | `71ea6eb5bc` | 95 s (94.74 s) | — | midpoint [4/8] | `merge: 30a470e7b7a44072e3126b65a41470a390125358 (orchestrator)` |
| 5 | `bef76421a2` | 469 s (469.49 s) | — | midpoint [6/8] | `merge: c4fe5931d695db1d2fc6bcf413c586c2abd8c782 (orchestrator)` |
| 6 | `09903172bd` | 97 s (97.24 s) | — | midpoint [5/6] | `chore: regenerate after landing g633` |

Transition on first-parent landings: `09903172bd` (97 s) -> `bef76421a2` (469 s), landing g634.

### Step 2: Inside landing `bef76421a2` (`09903172bd..c4fe5931d6`, 6 points)

`bef76421a2^2` is `c4fe5931d6` (identical git tree to `bef76421a2`, 469 s).

| Order | Commit | `std/tz/host` | `modules/work/git/checkout` | Role | Subject |
| --- | --- | ---: | ---: | --- | --- |
| 7 | `5ed96198f9` | 94 s (94.49 s) | — | midpoint [2/5] | `merge: eval-runs-board-eventlogs-deliveragain-breaks-without-holding-every-state-it-visited-whole` |
| 8 | `f8181529a4` | 422 s (422.14 s) | — | midpoint [3/5] | `merge: nb2-interp-models-std-execs-spawn-replace-pipe-and-terminal-runtime-calls` |

Transition inside landing `bef76421a2`: `5ed96198f9` (94 s) -> `f8181529a4` (422 s).

### Step 3: Inside unit merge `f8181529a4` (`ad5e632a5a..a0cb33037a`, 3 points)

`f8181529a4^2` is `a0cb33037a`; `git merge-base f8181529a4^1 f8181529a4^2` is `ad5e632a5a`, which is `308430dd32^`.

| Order | Commit | `std/tz/host` | `modules/work/git/checkout` | Role | Subject |
| --- | --- | ---: | ---: | --- | --- |
| 9 | `a0cb33037a` | 425 s (424.61 s) | — | branch tip | `test(nb2/interp): bound a run that asks in a loop in the spawn model's laws` |
| 10 | `ad5e632a5a` | 98 s (97.82 s) | 108 s (108.30 s) | parent (`308430dd32^`) | `merge: native-waitfor-keeps-its-deadline-by-a-non-blocking-running-exited-on-both-native-tiers` |
| 11 | `308430dd32` | 426 s (426.17 s) | 1015 s (1015.00 s) | culprit commit | `feat(nb2/interp): model std exec's spawn, replace, pipe and terminal calls in a test folder` |
