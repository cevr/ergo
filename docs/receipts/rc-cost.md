# RC cost receipt (NB-4E): the static half

Spec: [units, NB-4E](../specs/native-backend/units.md#nb-4e-rc-cost-receipt),
[architecture, Perceus RC cost](../specs/native-backend/architecture.md#perceus-rc-cost).
Every number is a static count over the direct backend's mir, never a time.
The dynamic half (executed counts from the `ERGO_RT_STATS` counters) waits
on NB-4 and is **unmeasured**, never 0.

## How to read and rerun

```
bin/ergo run ./compiler/nb2/cmd/nb2rccost -- ./compiler/nb2/mir ./compiler/nb2/rc ./compiler/nb2/interp ./compiler/nb2/emit ./compiler/nb2/fromcheck
```

For each package directory the tool checks the package as `nb2 build` does,
lowers every function to mir (`compiler/nb2/fromcheck`, same-package callees
too), inserts the reference counts (`compiler/nb2/rc`) and prints one line a
package; `compiler/nb2/cmd/nb2rccost/count.ergo` names each field:

- **funcs**: production functions counted (`*_test.ergo` left out); a
  function `fromcheck` refuses is named on stderr, never dropped silently.
- **dups**, **drops**: the `ODup` and `ODrop` operations; **refdrops**:
  drops of a reference local (0 today: `emit` drops a captured frame's
  slots without an op); **rc_ops**: their sum.
- **touches**: the variable and field reads and writes counted on the code
  before `rc.Insert`; **ins**: the counted functions' mir instructions.
- **dups_per_touch**, **dups_per_ins**: dups per touch and per instruction,
  three decimals; a zero denominator reads 0.000, never a division by zero.
- **src**: a content key of the package's production source files, from the
  parsed text the count lowered.

## Holding a package to an earlier run

`-against FILE` reads an earlier run's report: any file holding `pkg=`
lines works (this receipt's table saved as text does; other lines are
ignored). A reported package whose own source did not change — the row in
FILE has the same `src` key — may not rise: its `dups` and its `rc_ops` are
compared, and a rise exits 1 naming the package, the count it got and the
base count. A row whose key differs prints `changed: <pkg>` and a package
FILE has no row for prints `new: <pkg>`; neither is held, because the
package's own source changed. A malformed FILE is exit 2. Exit 1 also means
a package could not be read, checked or counted; 0 is done.

So a head is held to what the same code cost at the base, never to an
absolute number that a landing adding code would outgrow.

```
bin/ergo run ./compiler/nb2/cmd/nb2rccost -- -against rc-cost-base.txt ./compiler/nb2/mir ./compiler/nb2/rc ./compiler/nb2/interp ./compiler/nb2/emit ./compiler/nb2/fromcheck
```

## Receipt (2026-12-07, lane x-drop-perceusir-and-rccost, main a242f363d)

```
pkg=compiler/nb2/mir funcs=105 rc_ops=2041 dups=191 drops=1850 refdrops=0 touches=1090 ins=13175 dups_per_touch=0.175 dups_per_ins=0.014 src=22dcbf6b3d160349b14d848ad99a7f94045848e356198f3292633f59c7db589e
pkg=compiler/nb2/rc funcs=80 rc_ops=1026 dups=314 drops=712 refdrops=0 touches=749 ins=13444 dups_per_touch=0.419 dups_per_ins=0.023 src=1eb1832955a53991f08f14e2b9a1639f311990f746fc35504564c7a541c8a81c
pkg=compiler/nb2/interp funcs=234 rc_ops=6736 dups=440 drops=6296 refdrops=0 touches=4298 ins=41229 dups_per_touch=0.102 dups_per_ins=0.011 src=35bc3694b5bb6f619c109405ea9da8f905d8ef5e1cb0a89fa8921bc73dac546c
pkg=compiler/nb2/emit funcs=440 rc_ops=15826 dups=4004 drops=11822 refdrops=0 touches=6245 ins=82315 dups_per_touch=0.641 dups_per_ins=0.049 src=33f30162ce77e44671e922fc50d4acbc7c1bc1273b28c02b0c070fd8314307dd
pkg=compiler/nb2/fromcheck funcs=430 rc_ops=16402 dups=809 drops=15593 refdrops=0 touches=6626 ins=87214 dups_per_touch=0.122 dups_per_ins=0.009 src=54ce76d42706ef2024b6e02f0c9f97527c4e6ff87def40becc7609abd93517f7
```

The same run twice on one tree prints the same lines: `-against` that report
holds every package (exit 0), and a base row with a lower count fails
(`nb2rccost: compiler/nb2/mir: dups 191 above base 150`, exit 1).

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
