Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-W1-AUDIO-DSP (branch ember/render-w1-audio-dsp, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
Create `modules/render/dsp`: Q32 phase-exact oscillators (`Sine`, `Saw`, `Square`, `Triangle`, seeded `xorshift64` `Noise`), integer ADSR envelope, Q16.16 biquad filter with note-local warmup, saturating 16-bit stereo mixer, `Synthesizer` operation type (`CpuSynth` provider) evaluating block `k` (`[k*B..(k+1)*B)`) independently of prior blocks, and canonical 44-byte RIFF WAVE PCM16 stereo encoder/decoder, with laws `BlockOrderIndependent`, `MixCommutativeAndZeroIdentity`, and `WavRoundTripExact`.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ test -d modules/render/dsp || { echo 'missing modules/render/dsp'; exit 1; }; } && d=$(mktemp -d /tmp/eb-dsp.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(BlockOrderIndependent|MixCommutativeAndZeroIdentity|WavRoundTripExact)\$" ./dsp' 2>&1 | tee "$d/log" && awk '/^ok law ([A-Za-z0-9_]+[.])?BlockOrderIndependent([[:space:]]|$)/{a=1} /^ok law ([A-Za-z0-9_]+[.])?MixCommutativeAndZeroIdentity([[:space:]]|$)/{b=1} /^ok law ([A-Za-z0-9_]+[.])?WavRoundTripExact([[:space:]]|$)/{c=1} {print} END{exit !(a && b && c)}' "$d/log"; rc=$?; rm -rf "$d"; exit $rc; }
```
Red at the base: RAN `test -d modules/render/dsp` at 838e044cd658a111277519302921092f33144d8d: exit 1 (`modules/render/dsp` does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `modules/render/scene/scene.ergo` and `modules/render/README.md`. 2. Create `modules/render/dsp/synth.ergo` defining `Score` (SampleRate default 48000, `Note` events with start/duration in samples, `Patch` with `Sine`/`Saw`/`Square`/`Triangle`/`Noise` + integer ADSR + Q16.16 biquad coefficients + `GainPermille` + `PanPermille`), `Synthesizer` operation type, and `CpuSynth` provider using closed-form Q32 phase `uint32((uint64(sampleOffset) * stepQ32) & 0xffffffff)` from each note's own `StartSample` (and note-local biquad recurrence from `max(note.StartSample, blockStart - warmup)` so rendering block 1 before block 0 equals contiguous `[0..2*B)` sample-for-sample!), with co-located laws `BlockOrderIndependent` and `MixCommutativeAndZeroIdentity`. 3. Create `modules/render/dsp/wav.ergo` implementing canonical 44-byte RIFF `WAVE` `fmt ` / `data` 16-bit little-endian stereo PCM encoder and decoder with typed `WavError` failures and co-located law `WavRoundTripExact`. 4. Format with `bin/ergo fmt`, add `render-dsp-*` rows to `modules/render/testdata/mutants.json`, and run done_cmd and accept_cmds.

## Read first
modules/render/README.md:1-80; modules/render/scene/scene.ergo:1-120; modules/render/testdata/mutants.json:1-60.

## From the root
FOR THE EXE BOX (one unattended turn). Your base is main 501 (f7062fcc8423, landed 2026-12-09T21:09Z), newer than the plan this unit was written against: trust the tree you are in; line numbers in the method are from an older base, find each place by its text. Run the Done at the base FIRST: if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. A new package in pure Ergo: integers and fixed point only, no float, no go.Foreign, written from the specifications the brief names, no file translated from another project. A law lives beside the declaration it is about (the checker's S115). modules/render/testdata/mutants.json and modules/render/ergo.cases are shared with other render units running now: add your rows and lines, change no other. Keep to GOMAXPROCS 4 for every go command. KNOWN from the path2d unit on this box: `ergo check --strict --fresh` gives every law of a package one shared step pool, and a law that spends hundreds of thousands of steps leaves the laws after it "incomplete (the package's evaluation used its step pool)". Size each law's drawn cases so the whole package finishes inside the pool (short blocks, few notes: say the step count each law printed); if it cannot, say so in Left with the counts, do not drop a law.

## Writable
modules/render/dsp, modules/render/testdata/mutants.json, modules/render/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo check --strict --fresh ./dsp && ../../bin/ergo lint ./dsp && ../../bin/ergo fmt --check ./dsp'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./dsp'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/eb-dspm.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-dsp-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules render`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- There is no question channel on this box: where the brief and the files do not settle something, decide, go on, and state what you assumed in the hand-back. Do not stop to ask.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves AGENTS.md line 5 (operation types with co-located laws) and NORTH_STAR.md line 79 (Guarantees: sample-exact block-order independence).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
