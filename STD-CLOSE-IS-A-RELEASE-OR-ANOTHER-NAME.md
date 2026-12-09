Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-CLOSE-IS-A-RELEASE-OR-ANOTHER-NAME (branch ember/std-close-is-a-release-or-another-name, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Resolve all 7 undeclared Close sites where 'ergo fix' wrote legacy (release) clauses: declare Closer on modules/atlas/stateimage.View (which owns an mmap) and rename session end-signals Close -> End in std/lsp and std/mcp (and their callers), so 'ergo fix' in a scratch clone writes 0 release clauses.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
d=$(mktemp -d /tmp/x-stdclose.XXXXXX) && { ! git grep -n 'func Close(' std/lsp/ std/mcp/ && git clone -q --shared . "$d"/repo && (cd "$d"/repo && "$OLDPWD"/bin/ergo fix >/dev/null 2>&1 || true; ! git diff | grep -E '^\+.*\(release\)') && bin/ergo check std:lsp std:mcp std:mcp/memory; }
```
Red at the base: Part C.1 & units/FIX-RELEASE-PASS-LEAVES-A-CHECKING-TREE/round-1-request.md [READ]: 'ergo fix' writes 7 release clauses (View in modules/atlas/stateimage/view.ergo; Transport, LiveTransport, MemoryTransport, StdioTransport in std/lsp/transport.ergo; Notifier in std/mcp/mcp.ergo; LiveTransport in std/mcp/memory/memory.ergo) that turn std/lsp, std/mcp, and std/mcp/memory red with S108.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In modules/atlas/stateimage/view.ergo, View wraps an owned mmap ('func Close(v own View) { v.mapping.Close() }'): declare Closer properly with (release) on Close and satisfy ownership checks across stateimage. 2. In std/lsp (Transport, LiveTransport, MemoryTransport, StdioTransport) and std/mcp + std/mcp/memory (Notifier, LiveTransport), Close is an idempotent end-of-session signal taken by shared/mut reference rather than linear resource destruction (as std/queue's End): rename Close -> End across std/lsp, std/mcp, stdcorpus/{h,s}, and examples/orchestrate, updating std/ergo.laws and regenerating stdsnap if needed. 3. Run Done to verify 'bin/ergo fix' in a scratch clone writes 0 '(release)' lines.

## Read first
docs/spec/resources.md (R1, R19); docs/decisions.md (2026-11-10 q53: 'one name for one act: a release is Close; a half-close is not a release'); tmp/orchestrate/wf10/units/FIX-RELEASE-PASS-LEAVES-A-CHECKING-TREE/round-1-request.md; std/lsp/transport.ergo; std/mcp/mcp.ergo; std/mcp/memory/memory.ergo; modules/atlas/stateimage/view.ergo.

## Writable
std/lsp, std/mcp, std/ergo.laws, internal/stage0front/stdsnap_data.go, modules/atlas/stateimage, modules/atlas/testdata/mutants.json, compiler/nb2/testdata/stdcorpus/h/lsp.ergo, compiler/nb2/testdata/stdcorpus/s/mcp_mem.ergo, examples/orchestrate. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `bin/ergo test std:lsp std:mcp std:mcp/memory std:mcp/httpmcp std:mcp/stdio`
2. `sh -c 'cd modules/atlas && ../../bin/ergo test ./stateimage && ../../bin/ergo lint ./stateimage'`
3. `go run ./scripts/examples -modules atlas`
4. `go run ./scripts/examples orchestrate`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): Serves docs/decisions.md q53 (one name for one act: Close is a release, End is a session signal) and unblocks retiring legacy Stage-0 release fixers. DELETES 7 ambiguous pseudo-Close signatures.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
