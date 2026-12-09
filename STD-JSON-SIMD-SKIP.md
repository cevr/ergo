Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-JSON-SIMD-SKIP (branch ember/std-json-simd-skip, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Close the JSON structural-skip gap (plan.md:3784 U1b JSON-SKIP & examples/npm/GAPS.md): std/json/native.ergo (landed at c3d2f0a46f) scans string bodies and whitespace 1 byte at a time, spending ~4% of cold npm packument instructions scanning skipped registry metadata (79% of packument bytes in unjs/upm's measurement), while Go's simd/archsimd does not exist on the native backend. Add pure-Ergo 64-bit SWAR (SIMD-within-a-register) 8-byte-at-a-time unescaped-string-interior and whitespace scanners in std/json/native.ergo (with scalar tail and exact UTF-8/control-byte validation preserved), compiling identically to native x86-64/arm64 via compiler/nb2 with zero Go FFI.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh -k "^(WordSkipAgreesWithByteSkip|WordSkipReducesLoopIterations)$" ./json' 2>&1 | awk '/^ok law .*WordSkipAgreesWithByteSkip/{a=1} /^ok law .*WordSkipReducesLoopIterations/{b=1} /^FAIL/{f=1} {print} END{exit !(a && b && !f)}'
```
Red at the base: READ at main daea13194: std/json/native.ergo (byte-by-byte string and whitespace loops; 0 word-parallel scan helpers or laws). RAN done_cmd at daea13194: exit 1 ('no test or law matches --filter "^WordSkipAgreesWithByteSkip$" in ./json').. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In std/json/native.ergo, keep the byte-by-byte string scan and whitespace skip as the reference functions and add 64-bit SWAR word scan helpers (packing 8 bytes little-endian into uint64 with zero unsafe, detecting any byte < 0x20, '"' (0x22), '\\' (0x5c), or >= 0x80 via standard Mycroft `(w - 0x0101010101010101) & ~w & 0x8080808080808080` + XOR masks, advancing 8 bytes per clean ASCII word and handing off to the scalar loop on any flagged word or <8-byte tail). 2. Prove law WordSkipAgreesWithByteSkip placing quotes, backslashes, control chars 0x00..0x1f, invalid UTF-8, and multi-byte UTF-8 at every byte offset 0..72 and buffer alignment, asserting identical cursor offset and identical error/value verdict. 3. Prove counted complexity law WordSkipReducesLoopIterations (exposing step counter on a 128-byte clean ASCII string: word-scan steps <= 20 vs 128 scalar steps, never wall-clock). 4. Verify nb2 jsoncursor stdcorpus agreement still passes and kill mutants json-swar-misses-control-byte-0x1f, json-swar-misses-backslash-lane7, json-swar-off-by-one-tail, and json-swar-highbit-utf8-bypass.

## Read first
std/json/native.ergo:1-350; std/json/stream.ergo:1-140; modules/simd/scan/; compiler/nb2/ (jsoncursor stdcorpus test from 1cb041093b).

## Writable
std/json/native.ergo, std/json/testdata/mutants.json, internal/stage0front/stdsnap/std.snap, internal/stage0front/stdsnap_gen.go, internal/linked. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./json && ../bin/ergo lint ./json && ../bin/ergo fmt --check ./json'`
2. `GOMAXPROCS=6 sh -c 'cd compiler && ../bin/ergo test --fresh -k "jsoncursor" ./nb2/...'`
3. `GOMAXPROCS=6 go run ./scripts/residue`
4. `m=$(mktemp /tmp/json-swar-mut.XXXXXX) && GOMAXPROCS=6 go run ./scripts/mutants -fresh -workers 2 -run '^json-swar-' std/json 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): serves native: pure-Ergo 64-bit SWAR vector-in-register acceleration inside std/json/native.ergo lowers directly through compiler/nb2 to native 64-bit ALU instructions with zero Go-only archsimd lock-in; law + nb2 agreement are authority.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
