Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OBJFMT-MACHO64-LINKS-LIBSYSTEM-SYMBOL-IMPORTS (branch ember/objfmt-macho64-links-libsystem-symbol-imports, base 4ae2e8a637e5ffd93f4664f9aa3597321956711f = origin wf10/ember-objfmt-macho-exec: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`linkMachOExecutable` in `compiler/objfmt/machoexec.ergo` resolves undefined external symbols (`_write`, `_exit`, `_mmap`, etc.) against `LC_LOAD_DYLIB` `/usr/lib/libSystem.B.dylib` (dylib ordinal 1) instead of refusing them: synthesizing `__TEXT,__stubs` (`ADRP x16, slot@PAGE; LDR x16, [x16, slot@PAGEOFF]; BR x16`, 12 bytes per imported symbol) and `__DATA,__got` (8-byte pointer slot per imported symbol, `S_NON_LAZY_SYMBOL_POINTERS`), emitting `LC_DYLD_INFO_ONLY` non-lazy bind opcodes and `LC_SYMTAB` / `LC_DYSYMTAB` undefined + indirect symbol tables before ad-hoc code-signing, proved by `law MachOExecutableBindsLibSystemImports` (including executing a linked arm64 Mach-O image that calls `_write` and `_exit` on macOS!) and 4 fresh-killed `^objfmt-macho-imports-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'MachOExecutableBindsLibSystemImports' -- compiler/objfmt/ >/dev/null || { echo 'missing MachOExecutableBindsLibSystemImports in compiler/objfmt/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-machoimp.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])MachOExecutableBindsLibSystemImports\$" ./objfmt' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?MachOExecutableBindsLibSystemImports([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted Mach-O r2 head (4ae2e8a637): `compiler/objfmt/machoexec.ergo:6-10` (`relocatable arm64 objects whose symbols are all defined`) refuses any input object with an undefined symbol (`NotLinked` kind `"undefined"`), so no Mach-O arm64 executable linked by `objfmt` can call `libSystem` (`_write`, `_exit`, `_mmap`).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/objfmt/machoexec.ergo` in full (`4ae2e8a637`: load commands, `__TEXT`/`__DATA`/`__LINKEDIT` sizing, relocation patching, `SignMachOAdHoc`, and `MachOExecutableIsWellFormed`) and `compiler/objfmt/arm64.ergo` (`EncodeAdrp`, `EncodeLdrUnsigned64`, `EncodeBr`, `DecodeA64`). 2. Collect sorted unique undefined external symbol names (`_`-prefixed Mach-O externs not defined in any input object; keep refusing an undefined `entry` symbol with `NotLinked`!): when `imps` is non-empty: (a) append `__TEXT,__stubs` (`size = 12 * imps.Len()`, align 4, `flags = 0x80000408`, `reserved1 = 0`, `reserved2 = 12`) and `__DATA,__got` (`size = 8 * imps.Len()`, align 8, `flags = 0x06`, `reserved1 = imps.Len()`); (b) encode each 12-byte stub in `__stubs[k]` using `ADRP x16, gotSlotAddr@PAGE`, `LDR x16, [x16, gotSlotAddr@PAGEOFF]`, `BR x16`; (c) route `ARM64_RELOC_BRANCH26` targeting imported symbol `k` to `stubAddr[k]`, and `ARM64_RELOC_GOT_LOAD_PAGE21` / `PAGEOFF12` (and 8-byte `ARM64_RELOC_UNSIGNED`) targeting `k` to `gotSlotAddr[k]`, incrementing `st.GotSlots`; (d) in `__LINKEDIT` before the 16-byte-aligned code signature, write the dyld bind info stream (`LC_DYLD_INFO_ONLY.bind_off` / `bind_size`), `LC_SYMTAB` undefined `nlist_64` entries (`n_type = 0x01`, `n_desc = 0x0100` dylib ordinal 1) + string table, and `LC_DYSYMTAB` (`iundefsym = 0`, `nundefsym = imps.Len()`, `indirectsymoff` with `2 * imps.Len()` `uint32` indices `[0..N-1, 0..N-1]`), then sign ad hoc over all preceding bytes! 3. Add `law MachOExecutableBindsLibSystemImports(seed uint32)` verifying `DecodeMachO64`, stub `ADRP`/`LDR`/`BR` instruction decoding via `DecodeA64`, dyld bind opcodes, indirect symtab, and ad-hoc signature hash, PLUS executing a linked Mach-O arm64 binary that calls `_write(1, msg, len)` and `_exit(seededCode)` on macOS arm64 and reporting stdout + exit code in the hand-back. 4. Append 4 `^objfmt-macho-imports-` rows to `compiler/objfmt/testdata/mutants.json`.

## Read first
compiler/objfmt/machoexec.ergo:1-850; compiler/objfmt/machosign.ergo:1-180; compiler/objfmt/arm64.ergo:1-220; compiler/objfmt/macho.ergo:1-200.

## From the root
Shares files with: OBJFMT-LINK-EXECUTABLE-WIRES-LINUX-ARM64-AND-REACH-GC (shares compiler/objfmt/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/objfmt/machoexec.ergo, compiler/objfmt/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./objfmt && ../bin/ergo fmt --check ./objfmt'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./objfmt'`
3. `go run ./scripts/mutants -check-apply compiler/objfmt`
4. `m=$(mktemp /tmp/gf-machoimp-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^objfmt-macho-imports-' compiler/objfmt 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b Mach-O arm64 target) and Planner B brief Slice 4 (`Mach-O imports (the arm64 executable links and runs on the Mac as of today: next are undefined symbols bound to libSystem)`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
