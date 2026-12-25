# Receipt: the check/expr law that loads three small packages a case, and its memory

Measured 2026-12-24 and 2026-12-25 on hel (Linux/amd64, shared, loaded), one law a process: `ergo-self test --fresh -j 1 -k '^LAW$' ./check/expr`, 100 cases, one run each. Peak is the process's VmHWM; live is the largest live heap Go's gctrace printed. The base is `e8bbe7119e`; the head is `ab50e4fa53`, the checked tip this unit measured. This unit changes no source.

peak of the law at the base, MB: 1919
peak of its neighbour, MB: 1838
the piece that holds the memory: the reused interpreter machine's per-case state (compiler/nb2/interp Machine, reused by runInterpCase in compiler/nb2/laws/laws.ergo), which grew from case to case until the rewind of d785b88cb2; no piece of the law's fixture
peak at the head, MB: 1881

The law is `ExternTargetsReadOnlySummaries` as the tree holds it: three call places a case. The neighbour is `ExternCInATaskNeedsWaitNone`, given at the head: at the base it did not end in 100 minutes.

## The 12.4 GB was another form of the law, and was not reproduced

The 12.4 GB was recorded for the law's first form, one call place a case (`14966a018f`), which `7a9b6a3ef4` replaced with the three-place form before the base. For this receipt it was written again as the scratch law `OnePlace`. Its highest peak here is 3540 MB. The recorded figure is from an older commit; why it was higher is not known.

## Peaks

"No copy" is a scratch build with the fix of the machine copy (below) applied; the head holds that fix itself.

| Law | Build | Exit | Peak MB | Live MB | CPU s |
|---|---|---|---|---|---|
| ExternTargetsReadOnlySummaries | base | 0 | 1919 | not taken | 8179 |
| ExternCInATaskNeedsWaitNone | base | cut at 100 min | at least 1963 | at least 1095 | 5814 |
| OnePlace | base, no copy | 0 | 3540 | 1899 | 6575 |
| OnePlace | head without the rewind | 0 | 3145 | 1592 | 336 |
| OnePlace | head | 0 | 2084 | 1088 | 333 |
| ExternTargetsReadOnlySummaries | head | 0 | 1881 | 961 | 172 |
| ExternCInATaskNeedsWaitNone | head | 0 | 1838 | 981 | 170 |

## The cause

The two head builds of `OnePlace` differ in one line: `lawsRewindCase` answers false, the mutant `nb2-laws-no-rewind-between-cases`. Without the rewind the sampled live heap climbs through the cases, 1035 MB to 1523 MB in 80 s; with it, it stays between 949 and 1038 MB. Which of the machine's tables (slices, slice versions, cells) holds most was not measured.

A second cost was time, not held memory: at the base `interpMaterialize(*m, ...)` copied the machine with its program at each `==` (interp.ergo:1532). Both runs that were cut stood in that copy. The head has no such call.

## The fixture's pieces

Base, no copy. These laws are judged by the evaluator, not the interpreter, so the table compares the pieces with each other and does not show the growth above. Each peak includes checking and compiling the package.

| Piece | Peak MB | Live MB |
|---|---|---|
| parse the host package | 1331 | 674 |
| load the task package | 1099 | 576 |
| load the host package | 1622 | 822 |
| load the host package and check one importer | 1765 | 933 |
