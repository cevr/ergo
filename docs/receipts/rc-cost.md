# RC cost receipt (NB-4E): the static half

Spec: [units, NB-4E](../specs/native-backend/units.md#nb-4e-rc-cost-receipt),
[architecture, Perceus RC cost](../specs/native-backend/architecture.md#perceus-rc-cost).
Every number is a static count over the direct backend's mir, never a time.
The dynamic half (executed counts from the `ERGO_RT_STATS` counters) waits
on NB-4 and is **unmeasured**, never 0.

## How to read and rerun

```
bin/ergo run ./compiler/nb2/cmd/nb2rccost -- -check-ceilings compiler/nb2/testdata/rccost-ceilings.txt \
  ./compiler/nb2/mir ./compiler/nb2/rc ./compiler/nb2/interp ./compiler/nb2/emit ./compiler/nb2/fromcheck
```

For each package directory the tool checks the package as `nb2 build` does,
lowers every function to mir (`compiler/nb2/fromcheck`), inserts the
reference counts (`compiler/nb2/rc`) and prints one line a package;
`compiler/nb2/cmd/nb2rccost/count.ergo` names each field:

- **funcs**: production functions counted (`*_test.ergo` left out); a
  function `fromcheck` refuses is named on stderr, never dropped silently.
- **dups**, **drops**: the `ODup` and `ODrop` operations; **refdrops**:
  drops of a reference local (0 today: `emit` drops a captured frame's
  slots without an op); **rc_ops**: their sum.
- **touches**: the variable and field reads and writes counted on the code
  before `rc.Insert`; **ins**: the counted functions' mir instructions.
- **dups_per_touch**, **dups_per_ins**: dups per touch and per instruction,
  three decimals; a zero denominator reads 0.000, never a division by zero.
- **ceilings**: `-check-ceilings FILE` holds a reported package to its
  `PKG MAX_DUPS MAX_RC_OPS` row and fails (exit 1) on a rise; a package with
  no row is not held.

Exit 1 also means a package could not be read, checked or counted; 2 is
usage or a malformed ceiling file.

## Receipt (2026-12-07, lane x-drop-perceusir-and-rccost)

```
pkg=compiler/nb2/mir funcs=105 rc_ops=2041 dups=191 drops=1850 refdrops=0 touches=1090 ins=13175 dups_per_touch=0.175 dups_per_ins=0.014
pkg=compiler/nb2/rc funcs=80 rc_ops=1026 dups=314 drops=712 refdrops=0 touches=749 ins=13444 dups_per_touch=0.419 dups_per_ins=0.023
pkg=compiler/nb2/interp funcs=234 rc_ops=6736 dups=440 drops=6296 refdrops=0 touches=4298 ins=41229 dups_per_touch=0.102 dups_per_ins=0.011
pkg=compiler/nb2/emit funcs=440 rc_ops=15826 dups=4004 drops=11822 refdrops=0 touches=6245 ins=82315 dups_per_touch=0.641 dups_per_ins=0.049
pkg=compiler/nb2/fromcheck funcs=430 rc_ops=16402 dups=809 drops=15593 refdrops=0 touches=6626 ins=87214 dups_per_touch=0.122 dups_per_ins=0.009
```

The ceiling file's rows are older than these counts for four of the five
packages (`compiler/nb2/mir` rc_ops 2036, `compiler/nb2/interp` dups 400,
`compiler/nb2/emit` rc_ops 15822, `compiler/nb2/fromcheck` dups 804), so the
`-check-ceilings` run above exits 1 on those four rows at this tree. The
rises are not this receipt's: the unit that raised a count lowers the row
with it, and a ceiling only moves down.

## What the counts do not cover yet

- **Reference drops of frames.** `refdrops` is 0 because `emit` drops a
  captured frame's slots without an op; until it writes one, a frame's
  reference is not counted.
- **Reuse and arena.** `nb2rccost` counts reference operations, not the
  reuse pairs or arena promotions NB-4E's gate scores; those are dynamic
  facts and wait on NB-4.
- **Reach.** A package is counted only when every function lowers to mir; a
  refusal on stderr leaves that function out of `funcs` and out of every
  count, named so it is never a silent skip.

## Cycle-free types (MoonBit research): not stateable yet

MoonBit emits retain and release that skip its cycle buffer for types the
compiler knows are cycle-free. The Ergo law would read: a value of a
cycle-free type can never reach itself. `compiler/perceus` cannot state it
today, because it has no type facts:

- `ValueSpec.TypeTag` is an opaque index (into the IR's strings); no table
  says which tags a tag's fields may hold.
- `OpStore` writes a field by index with no declared field type, so the
  verifier's heap (which does track children) cannot tell a store that
  respects the type from one that does not.

Missing, in order: (1) a type table on `Program`, for each tag the tags its
fields and elements may hold, produced from the checker's records, unions
and slice/map element types; (2) a judgement `CycleFree(tag)`: no path in
that table from the tag back to itself; (3) the law beside the verifier: on
drawn programs whose stores respect the table, no object of a cycle-free tag
is reachable from itself in the verifier's heap. Ergo records are values, so
cycles can only pass through slices, maps and unions; the table makes that
visible.
