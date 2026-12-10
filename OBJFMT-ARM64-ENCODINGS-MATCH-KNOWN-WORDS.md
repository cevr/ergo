Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OBJFMT-ARM64-ENCODINGS-MATCH-KNOWN-WORDS (branch ember/objfmt-arm64-encodings-match-known-words, base 5136212c1ffc02430608de21895dc5db8acfb367 = main, Landing 502)

## Why
In compiler/objfmt/arm64.ergo, beside A64Encode, a law A64FormsMatchArchitecturalWords(seed uint64) holds objfmt's A64Encode across all 48 forms (0..A64Forms) and NewArm64Asm()'s emitted little-endian bytes and branch fixups against an independent ARMv8-A bitfield reference and pinned architectural machine words. Today A64EncodeDecodeRoundTrip (arm64.ergo, about line 952) checks the encoder only against objfmt's own decoder, so an opcode or bit-offset error shared by both passes.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'A64FormsMatchArchitecturalWords' -- compiler/objfmt/arm64.ergo >/dev/null || { echo 'missing A64FormsMatchArchitecturalWords in compiler/objfmt/arm64.ergo'; exit 1; }; } && d=$(mktemp -d /tmp/gf-a64w.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])A64FormsMatchArchitecturalWords\$" ./objfmt' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?A64FormsMatchArchitecturalWords([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN in the lane (5136212c1f): `ls compiler/objfmt/arm64words` -> `No such file or directory`; READ: compiler/objfmt/arm64.ergo:952 (`A64EncodeDecodeRoundTrip` checks `DecodeA64(A64Encode(i)) == i` only against objfmt's own decoder, so any symmetric opcode or bit-offset error shared by encoder and decoder passes). OBJFMT-LINKS-A-MACHO64-ARM64-EXECUTABLE is running on compiler/objfmt/{machoexec.ergo,link.ergo,testdata/mutants.json}.. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
CHANGED BY THE ROOT from the plan: the plan put this law in a new package compiler/objfmt/arm64words. A law lives with the declaration it is about (AGENTS.md; the checker's S115), and a package nothing imports is a site of the orphan-package lint rule. So the law and its unexported reference tables go in compiler/objfmt/arm64.ergo, directly after A64EncodeDecodeRoundTrip; its ledger rows go in compiler/objfmt/testdata/mutants.json with names starting "arm64-words-". 1. Read compiler/objfmt/arm64.ergo:40-470 (`A64Inst`, the 48 form constants `A64Movz`..`A64SubExt`, `A64Encode`) and compiler/objfmt/arm64emit.ergo:1-260, 620-752 (`NewArm64Asm`, `MoveImm`, `Load`, `Store`, `Enter`, `Leave`, `Return`, `Jump`, `JumpIf`, `Finalize` / label fixups). Touch NO file in compiler/objfmt/ itself (OBJFMT-LINKS-A-MACHO64-ARM64-EXECUTABLE owns compiler/objfmt/testdata/mutants.json right now). 2. Create compiler/objfmt/arm64.ergo importing `bits`, `compiler/objfmt`, `rand`: write an exported `ReferenceWord(i objfmt.A64Inst) uint32 fails objfmt.Unencodable` from ARMv8-A C6.2 instruction bit layouts (check fixed top bits [31:21], Rd [4:0], Rn [9:5], Rm [20:16], Ra [14:10], hw [22:21] and imm16 [20:5] for MOVZ/MOVK/MOVN, sh [22] and imm12 [21:10] for ADD/SUB immediate, immr [21:16] and imms [15:10] with N=1 [22] for UBFM/SBFM, size [31:30] and imm12/imm9 for LDR/STR/LDUR/STUR, imm7 [21:15] for STP pre-index and LDP post-index, imm26 [25:0] for B/BL, imm19 [23:5] and cond [3:0] for B.cond, immlo [30:29] and immhi [23:5] for ADRP, option [15:13] and imm3 [12:10] for ADD/SUB extended register, imm16 [20:5] for BRK `0xd4200000` and SVC `0xd4000001`, RET X30 `0xd65f03c0`). 3. Include a table of known assembled words (e.g. `ret` = `0xd65f03c0`, `svc #0` = `0xd4000001`, `brk #1` = `0xd4200020`, `movz x0, #0x1234, lsl #16` = `0xd2a24680`, `stp x29, x30, [sp, #-16]!` = `0xa9bf7bfd`, `ldp x29, x30, [sp], #16` = `0xa8c17bfd`, `add x0, x1, x2` = `0x8b020020`, `sub sp, sp, #32` = `0xd10083ff`, `b #-4` = `0x17ffffff`, `adrp x0, #1` = `0xb0000000`) and check both `objfmt.A64Encode` and `ReferenceWord` equal every pinned word, PLUS `Arm64Asm` little-endian bytes (`Enter`, `MoveImm`, `Arith`, `JumpIf` forward/backward label fixup, `Leave`, `Return`) decode word-by-word and match `ReferenceWord`. 4. Write `law A64FormsMatchArchitecturalWords(seed uint64)` drawing valid operands for every one of the 48 forms `0..objfmt.A64Forms` (plus out-of-range operands that both `A64Encode` and `ReferenceWord` must refuse) and checking `objfmt.A64Encode(inst) == ReferenceWord(inst)` and `objfmt.DecodeA64(w) == inst`. If you discover an actual bit-layout defect in `compiler/objfmt/arm64.ergo`, DO NOT edit `arm64.ergo` (out of writable_paths): ask/report the exact form and word to the root. 5. Create compiler/objfmt/objfmt/testdata/mutants.json with 4 rows `objfmt-adrp-immlo-shift`, `objfmt-stp-imm7-scale`, `objfmt-bcond-imm19-shift`, and `objfmt-ubfm-n-bit` mutating `ReferenceWord`, each killed by `compiler/objfmt/objfmt:law:A64FormsMatchArchitecturalWords`. Format with `bin/ergo fmt` and run Done and accept lines.

## Read first
compiler/objfmt/arm64.ergo:1-475, 950-1010; compiler/objfmt/arm64emit.ergo:1-160, 650-752; compiler/objfmt/amd64model/testdata/mutants.json:1-40.

## From the root
Another lane on this Mac writes other files of compiler/objfmt (the Mach-O arm64 executable) and its ledger: touch only arm64.ergo, append your ledger rows at the END of compiler/objfmt/testdata/mutants.json and change no existing row. If a form in arm64.ergo disagrees with the ARMv8-A manual, that is a finding: stop, hand back the form, the word the manual gives and the word the encoder gives; do not fix the encoder in this unit.

## Writable
compiler/objfmt/arm64.ergo, compiler/objfmt/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./objfmt && ../bin/ergo fmt --check ./objfmt'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./objfmt'`
3. `go run ./scripts/mutants -check-apply compiler/objfmt`
4. `m=$(mktemp /tmp/gf-a64w-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^arm64-words-' compiler/objfmt 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:10 (compiler/nb2 over compiler/objfmt is the direct native backend; arm64 Mach-O and Linux arm64 depend on A64Encode).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
