Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# STD-ED25519-PURE (branch ember/std-ed25519-pure, base 838e044cd658a111277519302921092f33144d8d = origin/main)

## Why
Close the remaining pure-tier crypto gap from PURE-TIER-WIDEN (breakages.md:92 `crypto/ed25519` still requires `go.Foreign` in gostd) while shrinking compiler code (2-for-1 deletion bias): compiler/toolchain/sumdb.ergo already implements ~350 lines of pure-Ergo RFC 8032 Ed25519 field/curve verification privately, leaving Sign/NewKeyFromSeed unimplemented for user modules and Go/Ergo transparency-log note tests. Lift the RFC 8032 implementation into `std/ed25519` (`NewKeyFromSeed`, `Public`, `Sign`, `Verify`, typed key/sig length failures), delete the private copy in `compiler/toolchain/sumdb.ergo` in favor of `import ed25519`, and prove RFC 8032 vectors + Sign/Verify laws.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh -k "^(SignThenVerifyRoundTrips|TamperedMessageOrSigIsRefused|Rfc8032TestVectorsHold)$" ./ed25519' 2>&1 | awk '/^ok law .*SignThenVerifyRoundTrips/{a=1} /^ok law .*TamperedMessageOrSigIsRefused/{b=1} /^ok (law|test) .*Rfc8032TestVectorsHold/{c=1} /^FAIL/{f=1} {print} END{exit !(a && b && c && !f)}'
```
Red at the base: READ at main daea13194: compiler/toolchain/sumdb.ergo:679 (private ed25519Verify), std/gostd/src/crypto/ed25519/ed25519.ergo:62 (needs go.Foreign), ls std/ed25519 (missing). RAN done_cmd at daea13194: exit 2 ('source file must have .ergo extension' — std/ed25519 does not exist).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Create std/ed25519/ed25519.ergo over std/sha512 (zero Go imports, empty needs row): lift the GF(2^255-19) and Edwards25519 extended-point operations from compiler/toolchain/sumdb.ergo, add scalar clamping + base-point multiplication for NewKeyFromSeed(seed []byte) PrivateKey fails BadKeyLength, Public(priv PrivateKey) PublicKey, Sign(priv PrivateKey, message []byte) []byte, and Verify(pub PublicKey, message []byte, sig []byte) bool (enforcing canonical S < L and small-order/non-canonical point rejection per RFC 8032 / Go crypto/ed25519). 2. Replace the private Ed25519 math in compiler/toolchain/sumdb.ergo with std/ed25519.Verify, migrating/re-anchoring sumdb's mutant row cleanly. 3. Prove laws SignThenVerifyRoundTrips, TamperedMessageOrSigIsRefused (bit-flip in msg, R, or S, and S >= L malleability check), and Rfc8032TestVectorsHold. 4. Kill mutants ed25519-accepts-noncanonical-s, ed25519-skips-clamping, ed25519-wrong-sha512-prefix, and ed25519-accepts-short-sig.

## Read first
compiler/toolchain/sumdb.ergo:1-700; compiler/toolchain/testdata/mutants.json; std/sha512/; internal/selfhostcheck/toolchain_agree_test.go:500-540.

## Writable
std/ed25519/ed25519.ergo, std/ed25519/testdata/mutants.json, compiler/toolchain/sumdb.ergo, compiler/toolchain/testdata/mutants.json, docs/spec/stdlib.md, internal/stage0front/stdsnap/std.snap, internal/stage0front/stdsnap_gen.go, internal/linked. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `GOMAXPROCS=6 sh -c 'cd std && ../bin/ergo test --fresh ./ed25519 && ../bin/ergo lint ./ed25519 && ../bin/ergo fmt --check ./ed25519'`
2. `GOMAXPROCS=6 sh -c 'cd compiler && ../bin/ergo test --fresh ./toolchain && ../bin/ergo lint ./toolchain'`
3. `GOMAXPROCS=6 go run ./scripts/residue`
4. `m=$(mktemp /tmp/ed-mut.XXXXXX) && GOMAXPROCS=6 go run ./scripts/mutants -fresh -workers 2 -run '^ed25519-' std/ed25519 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand; this unit changes a compiler or std input, so run `go run ./scripts/linked` after your last source commit and commit what it rewrites as its own commit.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): serves native: 100% pure-Ergo std/ed25519 eliminates gostd crypto/ed25519 go.Foreign dependency and deletes ~350 duplicate lines from compiler/toolchain/sumdb.ergo; laws are authority.

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
