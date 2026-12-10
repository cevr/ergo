Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# COMPILER-EVAL-NATIVES-USE-STD-UTF8-SHA256-CRC32 (branch ember/compiler-eval-natives-use-std-utf8-sha256-crc32, base f7062fcc8423829280943603b04567773a5158fc = main 501)

## Why
The evaluator's natives for unicode.IsDigit, IsLetter, IsSpace, IsUpper call std utf8's functions of the same names (std/utf8/utf8.ergo:49-60); crypto/sha256.Sum256 is std sha256.Sum over the bytes (std/sha256/sha256.ergo:15: Sum(s string) string, 32 raw bytes); hash/crc32.ChecksumIEEE and Update with the IEEE table are std crc32.ChecksumBytes and UpdateBytes (std/crc32/crc32.ergo:22-26). natives_pure.ergo has no `import go unicode`, `import go crypto/sha256` or `import go hash/crc32` line, and the law EvalDigestNativesAgreeWithStd holds.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'EvalDigestNativesAgreeWithStd' -- compiler/eval/ >/dev/null || { echo 'missing EvalDigestNativesAgreeWithStd in compiler/eval/'; exit 1; }; } && { ! git grep -nE '^import go (unicode|crypto/sha256|hash/crc32)$' -- compiler/eval/natives_pure.ergo; } && d=$(mktemp -d /tmp/gf-evdig.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])EvalDigestNativesAgreeWithStd\$" ./eval' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?EvalDigestNativesAgreeWithStd([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (d20d55b61): `git grep -n '^import go' -- compiler/eval/natives_pure.ergo` -> lines 3 `math`, 5 `strconv`, 7 `crypto/sha256`, 8 `hash/crc32`, 9 `unicode`. Uses: unicode.IsDigit/IsLetter/IsSpace/IsUpper (3 each: lines near 1539), sha256.Sum256 (natives_pure.ergo:1190 `let arr = sha256.Sum256(msg)`), crc32.Update(crc, crc32.IEEETable, bs) (1730), crc32.ChecksumIEEE(bs) (1738). The gap log (/tmp/gofree-plan/gap.log) refuses `compiler/eval.InvokeRound2PureNative<TAB>type: basic 0`: the Go crc32.Table value is one of the reasons this function has no native form.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. In natives_pure.ergo replace the three import lines by `import utf8`, `import sha256`, `import crc32` (std packages; if a name clashes with a local, read S108's message: an alias is allowed only for a clash). 2. unicode.IsX(r) -> utf8.IsX(r) at the twelve sites (the strings "unicode.IsSpace" in the name table at 1351-1440 are the NAMES of the natives the evaluator answers: they stay). 3. sha256SumBytes (1189-1196): `strings.Bytes(sha256.Sum(strings.FromBytes(msg)))` (check std strings has FromBytes and Bytes: grep -n '^func FromBytes\|^func Bytes' std/strings/*.ergo; std/sha256/sha256.ergo:15-18 does the same the other way). 4. crc32.Update(crc, crc32.IEEETable, bs) -> crc32.UpdateBytes(crc, bs); crc32.ChecksumIEEE(bs) -> crc32.ChecksumBytes(bs). The evaluator's own check that the table argument IS the IEEE table (line 1728 "unsupported table") stays as it is. 5. Law beside sha256SumBytes: `law EvalDigestNativesAgreeWithStd(s string, crc uint32)`: sha256SumBytes(strings.Bytes(s)) has 32 bytes and equals strings.Bytes(sha256.Sum(s)); the empty text's digest starts 0xe3, 0xb0, 0xc4, 0x42 (the known SHA-256 of ""); and, through the two native entry points if they are callable from a law (else through the helper functions you call from them), ChecksumIEEE of s equals Update(0, s) and the CRC of "123456789" is 0xCBF43926. 6. Mutant rows eval-natives-std-digest-...: (a) sha256SumBytes returns the first 20 bytes; (b) the crc Update native ignores its crc argument (starts from 0). Ledger rows go in compiler/eval/testdata/mutants.json (57 rows today: copy the shape of one; killers name a law or test of compiler/eval that exists and fails under the mutant: run it to see; if no existing law kills the mutant, write the law beside the function and name it). 7. Run the Done line and the accept lines.

## Read first
compiler/eval/natives_pure.ergo:1-10, 185-200, 1183-1196, 1535-1550, 1720-1740; std/utf8/utf8.ergo:45-61; std/sha256/sha256.ergo:8-22; std/crc32/crc32.ergo:1-27.

## From the root
FOR THE MAC or the exe box (nothing here needs a native Linux run); one unattended turn. CLASS 1: this unit is on the road OFF GO (the owner, 2026-12-09: "so that we get off of Go completely. I want this ASAP"): 1: off Go: M2, compiler packages import no Go package (compiler/eval/natives_pure.ergo: 3 of its 5 Go imports). Run the Done at the base FIRST and quote its exit code and last line (the planner's run at the base: exit 1 at main 501 f7062fcc8; last line: missing EvalDigestNativesAgreeWithStd in compiler/eval/); if it is already green there, stop, change nothing and say so. The full hash in your hand-back is copied from `git rev-parse HEAD`. Keep to GOMAXPROCS 4 for every go command on the exe box. A package's testdata/mutants.json and compiler/ergo.cases are shared with other units running now: add your rows and lines, change no other line. Measured by a sibling unit today: compiler/eval/natives_pure.ergo:1730's crc32.Update call is refused by the native lowering as "extern: the Go value hash/crc32.IEEETable"; it goes away with this unit's move to std crc32 (std exposes the IEEE table only). Yours to decide (the planner's note): Decide alone. If std utf8's IsSpace differs from Go's unicode.IsSpace on any rune (it is `unicode.IsSpace(r)` on the Go route: std/utf8/utf8.ergo:60), it does not: no question.

## Writable
compiler/eval/natives_pure.ergo, compiler/eval/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./eval && ../bin/ergo fmt --check ./eval'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./eval'`
3. `go run ./scripts/mutants -check-apply compiler/eval`
4. `m=$(mktemp /tmp/gf-evdig-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^eval-natives-std-digest-' compiler/eval 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b deletes the Go route) and LANG-COMPLETE-1209/planner.md section 6.2/6.3 (milestone M2, Go-free repository: what replaces each Go tool before the deletion).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
