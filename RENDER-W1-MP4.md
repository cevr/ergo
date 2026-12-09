Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-W1-MP4 (branch ember/render-w1-mp4, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Create `modules/render/mp4`: fixed-point BT.709 `RgbToYuv420`, H.264 Constrained Baseline I-slice `I_PCM` macroblock encoder/decoder with RBSP `0x000003` emulation-prevention escaping and SPS cropping for non-16-multiple sizes, RFC 9639 Streamable Subset FLAC lossless stereo encoder/decoder (`SUBFRAME_CONSTANT` and `SUBFRAME_VERBATIM`, CRC-8 and CRC-16), and fast-start ISO-BMFF `.mp4` muxer/demuxer behind operation type `ClipCodec` (`RefLossless` provider), with laws `Mp4RoundTripExact`, `BoxesWellFormed`, and `CompressedAgreesWithReference`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -d modules/render/mp4 || { echo 'missing modules/render/mp4'; exit 1; }; } && d=$(mktemp -d /tmp/eb-mp4.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(Mp4RoundTripExact|BoxesWellFormed|CompressedAgreesWithReference)\$" ./mp4' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?Mp4RoundTripExact([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])?BoxesWellFormed([[:space:]]|$)/{b=1} /^ok law ([A-Za-z0-9_]+[.])?CompressedAgreesWithReference([[:space:]]|$)/{c=1} {print} END{exit !(a && b && c)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `test -d modules/render/mp4` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`modules/render/mp4` does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/image/png/encode.ergo:1-138` and `modules/render/raster/raster.ergo`. 2. Implement integer BT.709 `RgbToYuv420` (even dimensions; macroblock padding + SPS `frame_cropping_flag=1` when `W` or `H` is not a multiple of 16) and H.264 Constrained Baseline (`profile_idc=66`, `level_idc=52`, `disable_deblocking_filter_idc=1`) I-slice `I_PCM` macroblock (`mb_type=25` `ue(v)` + `pcm_alignment_zero_bit` + 256 Y + 64 Cb + 64 Cr bytes) encoder/decoder with RBSP `0x000003` emulation-prevention byte insertion/removal in `modules/render/mp4/h264.ergo`. 3. Implement RFC 9639 Streamable Subset FLAC encoder/decoder (34-byte `STREAMINFO` in `dfLa`, `SUBFRAME_CONSTANT` for silent channels and `SUBFRAME_VERBATIM` otherwise, CRC-8 poly `0x07` and CRC-16 poly `0x8005`) in `modules/render/mp4/flac.ergo`. 4. Implement fast-start ISO-BMFF `.mp4` muxer/demuxer (`ftyp`, `moov` with `avc1`/`avcC` video trak + `fLaC`/`dfLa` audio trak, `mdat`) behind `ClipCodec` (`RefLossless` provider) in `modules/render/mp4/mp4.ergo` with co-located laws `Mp4RoundTripExact`, `BoxesWellFormed`, and `CompressedAgreesWithReference`. 5. Format with `bin/ergo fmt`, add `render-mp4-*` rows to `modules/render/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
modules/image/png/encode.ergo:1-138; modules/render/raster/raster.ergo:1-120; modules/render/testdata/mutants.json:1-60.

## From the root
FOR EITHER BOX (the Mac or the exe box; one unattended turn on the exe box). Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. A new package in pure Ergo: integers and fixed point only, no float, no go.Foreign, written from the specifications the brief names, no file translated from another project. A law lives beside the declaration it is about (the checker's S115). modules/render/testdata/mutants.json and modules/render/ergo.cases are shared with other render units running now: add your rows and lines, change no other. Keep to GOMAXPROCS 4 for every go command on the exe box.

## Writable
modules/render/mp4, modules/render/testdata/mutants.json, modules/render/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo check --strict --fresh ./mp4 && ../../bin/ergo lint ./mp4 && ../../bin/ergo fmt --check ./mp4'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./mp4'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/eb-mp4m.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-mp4-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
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
- Screen this unit passed (keep to it): Serves AGENTS.md line 5 (operation types with co-located round-trip laws) and NORTH_STAR.md line 79 (lossless container/codec guarantees).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
