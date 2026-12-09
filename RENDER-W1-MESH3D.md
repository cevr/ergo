Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-W1-MESH3D (branch ember/render-w1-mesh3d, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Create `modules/render/mesh3d`: plain canonical JSON `Scene3D` codec (vertices, validated triangle indices, materials with base RGBA + `Nearest`|`Bilinear` filter + `Repeat`|`ClampToEdge` wrap + PNG texture decoding via pure-Ergo `modules/image/png`, directional light, camera), exact integer Q16.16 `Sample` (Nearest and Q8-weight Bilinear), and `ShadeLambert`, with laws `MeshRoundTrip`, `ConstantTextureIsFilterAndUvInvariant`, `BilinearMatchesNearestAtTexelCenters`, and `LambertMonotoneInCosineAndBounded`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -d modules/render/mesh3d || { echo 'missing modules/render/mesh3d'; exit 1; }; } && d=$(mktemp -d /tmp/eb-m3d.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(MeshRoundTrip|ConstantTextureIsFilterAndUvInvariant|BilinearMatchesNearestAtTexelCenters|LambertMonotoneInCosineAndBounded)\$" ./mesh3d' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?MeshRoundTrip([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])?ConstantTextureIsFilterAndUvInvariant([[:space:]]|$)/{b=1} /^ok law ([A-Za-z0-9_]+[.])?BilinearMatchesNearestAtTexelCenters([[:space:]]|$)/{c=1} /^ok law ([A-Za-z0-9_]+[.])?LambertMonotoneInCosineAndBounded([[:space:]]|$)/{e=1} {print} END{exit !(a && b && c && e)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `test -d modules/render/mesh3d` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`modules/render/mesh3d` does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/image/png/decode.ergo:1-90`, `modules/image/raster/image.ergo:1-65`, `modules/render/go.mod`, and `modules/render/ergo.mod`. 2. Wire `github.com/cevr/ergo/modules/image` (`=> ../image`) in `modules/render/go.mod` (and `modules/render/ergo.mod` if needed, copying `modules/fleet/go.mod` + `ergo.mod`), importing ONLY pure-Ergo `modules/image/png` and `modules/image/raster` (never `modules/image/oracle`). 3. Create `modules/render/mesh3d/scene3d.ergo` with `Scene3D` (vertices, bounds-checked triangle triples, materials, directional light, camera), canonical JSON codec, PNG texture decoding to premultiplied RGBA8, and co-located law `MeshRoundTrip`. 4. Create `modules/render/mesh3d/sample.ergo` implementing exact integer `Sample(tex, uQ16, vQ16, filter, wrap)` (`Nearest`: `(uCoord * W) >> 16` after wrap/clamp; `Bilinear`: half-texel-centered `sx = uQ16*W - 32768`, Q8 weights `wx0 = 256 - fx, wx1 = fx` summing to 256, `(w00*c00 + w10*c10 + w01*c01 + w11*c11 + 32768) >> 16`) and `ShadeLambert`, with co-located laws `ConstantTextureIsFilterAndUvInvariant`, `BilinearMatchesNearestAtTexelCenters`, and `LambertMonotoneInCosineAndBounded`. 5. Format with `bin/ergo fmt`, add `render-mesh3d-*` rows to `modules/render/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
modules/image/png/decode.ergo:1-90; modules/image/raster/image.ergo:1-65; modules/fleet/go.mod:1-25; modules/render/go.mod:1-20.

## From the root
FOR EITHER BOX (the Mac or the exe box; one unattended turn on the exe box). Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. A new package in pure Ergo: integers and fixed point only, no float, no go.Foreign, written from the specifications the brief names, no file translated from another project. A law lives beside the declaration it is about (the checker's S115). modules/render/testdata/mutants.json and modules/render/ergo.cases are shared with other render units running now: add your rows and lines, change no other. Keep to GOMAXPROCS 4 for every go command on the exe box. You are the only unit that edits modules/render/go.mod and modules/render/ergo.mod: say exactly what you changed in them and why.

## Writable
modules/render/mesh3d, modules/render/go.mod, modules/render/ergo.mod, modules/render/testdata/mutants.json, modules/render/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo check --strict --fresh ./mesh3d && ../../bin/ergo lint ./mesh3d && ../../bin/ergo fmt --check ./mesh3d'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./mesh3d'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/eb-m3dm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-mesh3d-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules render`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- If your box has no question channel (the exe box): where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 5 (domain laws co-located with implementations) and NORTH_STAR.md line 79 (exact integer texture sampling and Lambert invariants).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
