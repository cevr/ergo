Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-RPC-PARSE-HAS-AN-ERGO-ROW (HOST: the Linux exe box; branch ember/std-rpc-parse-has-an-ergo-row, base a7d3a2b95bcefe51704bef0fd149a4dfc24d6558 = origin wf10/g503-merge: main 502 with the accepted heads of Landing 503 merged, the tree main 503 will have)

## Why
runtime/v1/rpc.RPCParse (one JSON envelope per non-blank line when framed, else a single JSON object or JSON array of envelopes, failing Malformed on invalid JSON or non-object items) has an Ergo body parseBody in std/rpc/parse.ergo, its row in std/native.externs, its line in std/native.laws, and law ParseAgreesWithGo, removing `no native.externs row for github.com/cevr/ergo/runtime/v1/rpc.RPCParse` from nb2gap.sh.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'ParseAgreesWithGo' -- std/rpc/ >/dev/null || { echo 'missing ParseAgreesWithGo in std/rpc/'; exit 1; }; } && { git grep -F 'runtime/v1/rpc.RPCParse' -- std/native.externs >/dev/null || { echo 'no row for RPCParse in std/native.externs'; exit 1; }; } && { git grep -F 'runtime/v1/rpc.RPCParse' -- std/native.laws >/dev/null || { echo 'no law line for RPCParse in std/native.laws'; exit 1; }; } && d=$(mktemp -d /tmp/gf-rpcp.XXXXXX) && { sh -c 'cd std && ../bin/ergo test --fresh -k "(^|[.])ParseAgreesWithGo\$" ./rpc' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?ParseAgreesWithGo([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; } && go test -count=1 -run '^TestNativeExternRowsResolve$' ./std && g=$(mktemp -d /tmp/gf-rpcp-gap.XXXXXX) && { sh compiler/nb2/nb2gap.sh "$g" -v > "$g/gap.log" 2> "$g/gap.err" && grep -E '^loaded: packages [0-9]+' "$g/gap.log" && ! grep -F 'RPCParse' "$g/gap.log"; rc=$?; rm -rf "$g"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): a scratch directory/gofree-plan2/gap.log: `rpc.parse<TAB>extern: no native.externs row for github.com/cevr/ergo/runtime/v1/rpc.RPCParse`. READ: std/rpc/rpc.ergo:129 `extern go github.com/cevr/ergo/runtime/v1/rpc.RPCParse func parse(text string, framed bool) []Envelope fails Malformed`; runtime/v1/rpc/rpc.go:108-145.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read runtime/v1/rpc/rpc.go:95-146 (`rpcEnvelope`, `RPCParse`), std/rpc/rpc.ergo:50-135 (`Envelope`, `Malformed`, `Answer` — check which fields of `Malformed` `Answer` actually reads: `Malformed.Name` vs `Reason`!), and std/rpc/native.ergo (at your base, `taggedBody`/`tagOfBody`/`requestBody` show how `std/rpc` scans raw JSON tokens without changing raw `id` and `payload` token bytes!). 2. Critical wire detail: in Go's `rpcEnvelope`, `ID` and `Payload` are `json.RawMessage`, so `Envelope.ID` and `Envelope.Payload` preserve the exact raw JSON substring (e.g. `"0"` vs `0`, `{"a": 1}` verbatim), whereas `Tag` (`"_tag"`) and `RPC` (`"tag"`) are decoded JSON strings (and missing fields default to `""`, type mismatch on `_tag`/`tag` fails `Malformed{Name: "Malformed", ...}`, syntax error fails `Malformed{Name: "SyntaxError", ...}`). Implement a small hand/std-json raw-value scanner in `std/rpc/parse.ergo` (`parseBody(text string, framed bool) []Envelope fails Malformed`) that validates full JSON syntax of the whole value/line (numbers, strings, booleans, null, arrays, objects), extracts top-level object members `_tag` (must be string or null -> `""`), `tag` (must be string or null -> `""`), `id` (exact raw JSON slice), and `payload` (exact raw JSON slice), handles `framed == true` (split on `'\n'`, skip blank trimmed lines, one object per line; empty framed input returns `[]Envelope{}`) and `framed == false` (trimmed starts with `'['` -> JSON array of envelope objects, else single JSON envelope object; empty unframed input fails `SyntaxError`). 3. Add `github.com/cevr/ergo/runtime/v1/rpc.RPCParse<TAB>rpc<TAB>parseBody` to std/native.externs and `github.com/cevr/ergo/runtime/v1/rpc.RPCParse<TAB>rpc.ParseAgreesWithGo` to std/native.laws. 4. Write `law ParseAgreesWithGo(s string, k int)`: generate single objects, arrays, ndjson multi-line streams (with numeric and string `id`s, nested object/array `payload`s, escaped quotes in `tag`, blank lines), syntax errors (truncated JSON, trailing tokens), and type mismatches (`"_tag": 123`, primitive `42` instead of object), comparing `parseBody` with Go's `parse` on `[]Envelope` equality and `Malformed.Name` (`"SyntaxError"` vs `"Malformed"`). 5. Add mutant rows `rpc-parse-id-unquoted`, `rpc-parse-framed-array-accepted`, and `rpc-parse-syntax-error-named-malformed` in std/rpc/testdata/mutants.json, killed by `std/rpc:law:ParseAgreesWithGo`. Run Done and accept lines.

## Read first
runtime/v1/rpc/rpc.go:95-146; std/rpc/rpc.ergo:50-135; std/rpc/native.ergo; std/native.externs:250-270; std/native.laws:370-395.

## From the root
This unit is for the LINUX exe box (x86-64), not the Mac: its Done executes native Linux binaries. One unattended turn; decide from the files and say what you assumed. Run every heavy command under a memory limit of 8 GiB (24 GiB for a test under internal/selfhostcheck or a native agreement or gap script) if the box offers one. Another lane adds std/rpc/readexit.ergo and its rows on the same base now: write only your file and APPEND your rows and lines (std/native.externs, std/native.laws, std/rpc/testdata/mutants.json) at the end.

## Writable
std/rpc/parse.ergo, std/rpc/testdata/mutants.json, std/native.externs, std/native.laws. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd std && ../bin/ergo lint ./rpc && ../bin/ergo fmt --check ./rpc'`
2. `sh -c 'cd std && ../bin/ergo test --fresh -j 2 ./rpc'`
3. `go run ./scripts/mutants -check-apply std/rpc`
4. `m=$(mktemp /tmp/gf-rpcp-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^rpc-parse-' std/rpc 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/specs/native-backend/std-externs.md and docs/decisions.md:55 (NB-7a).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
