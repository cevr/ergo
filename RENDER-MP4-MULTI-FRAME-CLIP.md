Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# RENDER-MP4-MULTI-FRAME-CLIP (branch ember/render-mp4-multi-frame-clip, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
`modules/render/mp4` widens `Clip` from a single `Frame` with no frame rate to `Clip{Frames []Frame, Fps int, Rate int, Samples []byte}` (requiring `Frames.Len() >= 1`, uniform frame dimensions across `Frames`, `Fps >= 1`, and admitting `96000` Hz FLAC sample-rate code `11`), writes and parses multi-sample `stts`, `stsz`, `stsc`, and `stco` ISO-BMFF sample tables with one length-prefixed H.264 `I_PCM` IDR sample per frame, and holds `Mp4RoundTripExact`, `BoxesWellFormed`, and `CompressedAgreesWithReference` over multi-frame clips.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'Frames []Frame' -- modules/render/mp4/mp4.ergo >/dev/null || { echo 'Clip in modules/render/mp4/mp4.ergo still lacks Frames []Frame'; exit 1; }; } && { git grep -F '96000' -- modules/render/mp4/flac.ergo >/dev/null || { echo 'flac.ergo still omits 96000 Hz'; exit 1; }; } && d=$(mktemp -d /tmp/gf-mp4-multi.XXXXXX) && { sh -c 'cd modules/render && ../../bin/ergo test --fresh -k "(^|[.])(Mp4RoundTripExact|BoxesWellFormed|CompressedAgreesWithReference)\$" ./mp4' 2>&1 | tee "$d/log" && awk '/^ok law .*Mp4RoundTripExact/{a=1} /^ok law .*BoxesWellFormed/{b=1} /^ok law .*CompressedAgreesWithReference/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in /workspaces/.work/ergo/plan-d (a7d3a2b95b): `git grep -n 'type Clip ' -- modules/render/mp4/mp4.ergo` prints `modules/render/mp4/mp4.ergo:45: type Clip { Video Frame, Rate int, Samples []byte }` (`mp4.ergo:494` refuses any track with `sample_count != 1`, and `flac.ergo:12` omits `96000`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read modules/render/mp4/mp4.ergo:35-535, modules/render/mp4/flac.ergo:1-160, and modules/render/mp4/h264.ergo:1-160 (also check `git grep 'modules/render/mp4'` — nothing outside `modules/render/mp4` imports it yet). 2. In `flac.ergo:12,130-150`, add `96000` to `flacRates` with RFC 9639 header sample-rate code `0b1011` (`11`). 3. In `mp4.ergo`, update `type Clip { Frames []Frame, Fps int, Rate int, Samples []byte }`: validate `Frames.Len() >= 1`, `Fps >= 1 && Fps <= 240`, and every frame in `Frames` shares `(Frames[0].W, Frames[0].H)` (else fail `BadClip`). Encode the video track with `mdhd` `timescale = c.Fps`, `duration = c.Frames.Len()`, `mvhd` `duration` = `max(videoDurationMs, audioDurationMs)`, `stts` with 1 entry `(sample_count = N, sample_delta = 1)`, `stsc` with `(first_chunk = 1, samples_per_chunk = N, sample_desc_idx = 1)`, `stsz` with `sample_size = 0`, `sample_count = N` and each frame's 4-byte-length-prefixed NALU size, and `stco` pointing to the contiguous run of `N` video samples in `mdat`. 4. Update `parseTrak` and `parseMovie` to read `stts` (`Fps = video.timescale / delta` when `delta >= 1`), `stsz` per-sample byte lengths, and `stco`/`stsc` sample offsets inside `mdat`, decoding all `N` H.264 samples back into `Frames []Frame`. 5. Update `drawnClip` so laws draw `1..4` distinct frames per clip and sample rates including `96000`, keeping all 8 existing `render-mp4-*` mutant rows updated/killed and adding `render-mp4-drops-second-frame` and `render-mp4-wrong-fps-timescale`. 6. Run `bin/ergo fmt`, `done_cmd`, and all `accept_cmds`.

## Read first
modules/render/mp4/mp4.ergo:35-540; modules/render/mp4/flac.ergo:1-160; modules/render/testdata/mutants.json:440-590.

## From the root
Shares files with: RENDER-RIG-LAW-AGAINST-A-REFERENCE-FOLD (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); GEN-MCP-IMAGE-CONTENT-BLOCK (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-FRAME-NEXT-DUE-AND-REASONS (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)); RENDER-DEFERRED-WORK-COUNTED-QUEUE (modules/render/testdata/mutants.json:580+ (append rows, merge=ergo-rows)). Keep to your ranges; move and reformat nothing.

## Writable
modules/render/mp4/mp4.ergo, modules/render/mp4/flac.ergo, modules/render/mp4/h264.ergo, modules/render/testdata/mutants.json. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd modules/render && ../../bin/ergo lint ./mp4 && ../../bin/ergo fmt --check ./mp4'`
2. `sh -c 'cd modules/render && ../../bin/ergo test --fresh -j 2 ./mp4'`
3. `go run ./scripts/mutants -check-apply modules/render`
4. `m=$(mktemp /tmp/gf-mp4m-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^render-mp4-' modules/render 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/examples -modules render`
6. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): plan.md:14289 (Owner q26: 'Agent-made video + sound' — a multi-frame video clip with audio) and state.md:4220 (RENDER-MP4-MULTI-FRAME-CLIP).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
