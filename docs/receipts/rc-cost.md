# RC cost receipt (NB-4E): the static half

Spec: [units, NB-4E](../specs/native-backend/units.md#nb-4e-rc-cost-receipt),
[architecture, Perceus RC cost](../specs/native-backend/architecture.md#perceus-rc-cost).
Every number is a static count over the IR, never a time. The dynamic half
(`rccost run W1`, the `ERGO_RT_STATS` counters) waits on NB-4 and is
**unmeasured**, never 0.

## How to read and rerun

```
bin/ergo run ./compiler/cmd/rccost -- static ./compiler/...
```

For each package (production files, `*_test.ergo` left out) the tool
types it with `compiler/check`, lowers it with `compiler/lower` to
`compiler/ir`, and runs each built function through `compiler/perceus`
(`FromIR`, then `LowerProgram`). One row per package, then `total`:

- **funcs**: functions `compiler/lower` built; **lowered**: of them,
  those `FromIR` and `LowerProgram` took; **refused**: the others, each
  counted under the IR kind `FromIR` does not lower (`refused N KIND`
  lines, most first); **stopped**: functions `compiler/lower` itself did
  not build (`stopped N CAUSE` lines). Nothing is skipped silently.
- **allocs**: allocation sites; **dup**, **drop**: what Perceus emitted
  (`TransformStats`); **reuse**: drop/alloc pairs fused in place;
  **arena**: allocations promoted to the scoped arena.
- **base-dup**, **base-drop**: the scoped baseline of the same Program
  (`compiler/cmd/rccost/baseline.ergo`): a dup at every copy of a counted
  value (a call or return argument, a stored value, an edge argument, a
  field read or use that binds a value), and for every counted binding (a
  parameter, a block parameter, an instruction's result) a drop at every
  exit of its scope reachable from its definition, the scope being the
  function. Its law, `ScopedBaselineCountsEveryCopyAndExit`, checks it
  against drawn programs whose counts the drawing keeps.
- **removed**: `1 - (dup + drop) / (base-dup + base-drop)`.

## First receipt (2026-11-29, lane nb-4e-rc-cost)

```
package                              funcs   lowered   refused   stopped    allocs       dup      drop     reuse     arena  base-dup base-drop   removed
total                                  430       264       166      8457       659         6       167         4         0      1172       924     91.7%
```

Ratchet: **removed 91.7%** over 264 functions; it may only rise as the
reach grows (a fall at equal reach is a bug with a named
`compiler/perceus` follow-up). Run: 53 s wall, 1.2 GB peak (one process,
`GOMAXPROCS=2`), all packages typed in one program and lowered one at a
time.

Per package, the rows with any emitted operation are the tool's output;
the largest: `compiler/sketchtest` 99.5%, `compiler/fix` 98.4%,
`compiler/front` 92.5% (84 + 77 baseline against 0 + 12),
`compiler/sketchfront` 86.5%, `compiler/gen` 81.4%.

### What the counts do not cover yet

- **Reach.** 8,457 functions are stopped by `compiler/lower` (its S4
  slice; top causes: "untyped let value" 757, "fails row / frame:
  non-flat method required" 482, "callee: a type not basic" 304; the
  packages are typed without the Go host's EXT/FOREIGN tables and std
  packages such as `dense` are loaded as interfaces only, so their
  shapes are not proved). Of the 430 built, 166 use an IR kind
  `FromIR`'s subset does not lower: field 54, range 39, len 23, pcall 14,
  store 10, switch 10, index 6, tswitch 5, append 4, mcall 1 (the subset
  is NB-4A's; NB-4 grows it).
- **Arena 0** is structural, not measured absence: `FromIR` classifies a
  local only as scalar or counted, and the IR carries no escape facts,
  so no value is an arena candidate.
- **Own reuse.** The IR carries no `own` facts either; the 4 reuse pairs
  are rc drop/alloc pairs.

## Fixed on the way (own commit)

`compiler/lower`'s IR numbered a function's formals first in its local
rows but did not list them; `FromIR` read its first `params` Locals as
the parameters. 282 of 417 functions were refused ("N parameters of N
locals") and the rest misread their parameter slots. Now `ir.Func`
carries `Formals` (in memory; the JSON wire, fixed by Go's irFunc, is
unchanged), `compiler/lower` declares them (`addFormals`: the frame's
slots, the environment as `env`), and `FromIR` takes them (law
`FromIRParamsAreTheFormals`). Calls: `compiler/lower` writes every call
with no result type; `FromIR` read that as void and 8 functions failed
validation (an argument of no value). A call whose value is read now
defines one of its context's class (law `FromIRUsedCallsDefineValues`).
After both: 0 count-mismatch refusals, 0 invalid CFGs.

## Cycle-free types (MoonBit research): not stateable yet

MoonBit emits retain and release that skip its cycle buffer for types the
compiler knows are cycle-free. The Ergo law would read: a value of a
cycle-free type can never reach itself. `compiler/perceus` cannot state
it today, because it has no type facts:

- `ValueSpec.TypeTag` is an opaque index (into the IR's strings); no
  table says which tags a tag's fields may hold.
- `OpStore` writes a field by index with no declared field type, so the
  verifier's heap (which does track children) cannot tell a store that
  respects the type from one that does not.

Missing, in order: (1) a type table on `Program`, for each tag the tags
its fields and elements may hold, produced from the checker's records,
unions and slice/map element types (through `compiler/lower`'s IR, as
`Formals` now is); (2) a judgement `CycleFree(tag)`: no path in that table
from the tag back to itself; (3) the law beside the verifier: on drawn
programs whose stores respect the table, no object of a cycle-free tag is
reachable from itself in the verifier's heap. Ergo records are values, so
cycles can only pass through slices, maps and unions; the table makes that
visible.
