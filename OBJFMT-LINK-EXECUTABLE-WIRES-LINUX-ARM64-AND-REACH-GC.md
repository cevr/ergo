Goal of the whole effort (owner, verbatim): "Yeah, I should say to restate our goal, we want to match go as the floor and then lower the floor wherever possible, without incorrectly changing semantics. If we can correctly change semantics, I mean, like introduce a better way, that's fine, but that's the goal. So Go acts as the initial oracle, and then we can move past it if possible"

# OBJFMT-LINK-EXECUTABLE-WIRES-LINUX-ARM64-AND-REACH-GC (branch ember/objfmt-link-executable-wires-linux-arm64-and-reach-gc, base c88bf0ab6b83c7213199fd4af448294e912a836c = origin wf10/ember-objfmt-elf-arm64: an accepted head of group 504 (cut before the 503 integration head; it lands with group 504), which this unit stacks on)

## Why
`LinkExecutable(LinkELF64, objs, entry)` in `compiler/objfmt/link.ergo` inspects the first decoded ELF input's `Machine` (`ElfMachineX86_64` vs `ElfMachineAArch64`), dispatches `EM_AARCH64` inputs to `compiler/objfmt/elf_arm64.ergo` (returning a populated `Linked{Image, Entry, Syms, Stats}` and refusing mixed-architecture `EM_X86_64` + `EM_AARCH64` input sets with typed `NotLinked` kind `"machine"`), and `LinkLinuxArm64` prunes unreached input objects/sections from `entry`'s relocation reach graph (matching x86-64 `LinkKeepsWhatIsReached`), proved by `law LinkExecutableDispatchesArm64AndKeepsWhatIsReached` and 3 fresh-killed `^elfarm64-reach-` mutant rows.

## Done (the law)
From the repository root, after `go build -o bin/ergo ./cmd/ergo`, this line exits 0 (it was written for the Linux host; the memory scope and the timeout wrapper are removed here; a scratch path under /tmp may be any scratch directory of yours):
```
{ git grep -F 'LinkExecutableDispatchesArm64AndKeepsWhatIsReached' -- compiler/objfmt/ >/dev/null || { echo 'missing LinkExecutableDispatchesArm64AndKeepsWhatIsReached in compiler/objfmt/'; exit 1; }; } && d=$(mktemp -d /tmp/gf-elfa64.XXXXXX) && { sh -c 'cd compiler && ../bin/ergo test --fresh -k "(^|[.])LinkExecutableDispatchesArm64AndKeepsWhatIsReached\$" ./objfmt' 2>&1 | tee "$d/log" && awk '/^ok (law|test) ([A-Za-z0-9_]+[.])?LinkExecutableDispatchesArm64AndKeepsWhatIsReached([[:space:]]|$)/{ok=1} /^FAIL/{f=1} {print} END{exit !(ok && !f)}' "$d/log"; rc=$?; rm -rf "$d"; [ $rc -eq 0 ]; }
```
Red at the base: RAN at accepted elf_arm64 head (c88bf0ab6b): `git show c88bf0ab6b:compiler/objfmt/link.ergo | sed -n '900,912p'` -> `LinkExecutable` calls `linkELF64(objs, entry)` unconditionally (which refuses `EM_AARCH64` with `machine` error, leaving `LinkLinuxArm64` in `elf_arm64.ergo` with zero callers in `LinkExecutable` and no dead-section reach pruning).. Run it at the base first and quote its exit code and last line. If it is already green at the base, stop and say so.

## Method
1. Read `compiler/objfmt/link.ergo:150-340` (x86-64 `linkELF64` reach walk and `LinkKeepsWhatIsReached`), `compiler/objfmt/link.ergo:890-915` (`LinkExecutable`), and `compiler/objfmt/elf_arm64.ergo:1-674`. 2. In `elf_arm64.ergo`, add entry-reach section GC matching `link.ergo`: starting from the `(input, section)` defining `entry`, walk relocations transitively across local symbols and defined global symbols, marking reached `(input, section)` pairs; skip unreached loaded sections during layout, copying, and relocation patching; expose `linkELF64Arm64(objs [][]byte, entry string) Linked fails NotLinked` (keeping `LinkLinuxArm64` calling it). 3. In `link.ergo` (`LinkExecutable` `case LinkELF64:`), decode `objs[0]`'s ELF machine: when `ElfMachineAArch64`, call `try linkELF64Arm64(objs, entry)`, else `try linkELF64(objs, entry)`. 4. Add `law LinkExecutableDispatchesArm64AndKeepsWhatIsReached(seed uint32)` and append 3 `^elfarm64-reach-` rows to `compiler/objfmt/testdata/mutants.json`.

## Read first
compiler/objfmt/elf_arm64.ergo:1-674; compiler/objfmt/link.ergo:150-350, 890-960.

## From the root
Shares files with: OBJFMT-MACHO64-LINKS-LIBSYSTEM-SYMBOL-IMPORTS (shares compiler/objfmt/testdata/mutants.json). Keep to your ranges; move and reformat nothing.

## Writable
compiler/objfmt/elf_arm64.ergo, compiler/objfmt/link.ergo, compiler/objfmt/testdata/mutants.json, compiler/ergo.cases. Nothing else.

## Also green before you hand back (quote each exit code; a line that needs a tool this Mac lacks: quote the exact error and go on, the root runs every line on Linux)
1. `sh -c 'cd compiler && ../bin/ergo lint ./objfmt && ../bin/ergo fmt --check ./objfmt'`
2. `sh -c 'cd compiler && ../bin/ergo test --fresh -j 2 ./objfmt'`
3. `go run ./scripts/mutants -check-apply compiler/objfmt`
4. `m=$(mktemp /tmp/gf-elfa64-mut.XXXXXX) && go run ./scripts/mutants -fresh -workers 2 -run '^elfarm64-reach-' compiler/objfmt 2>&1 | tee "$m" && grep -E '^mutants: ([1-9][0-9]*) judged: \1 killed$' "$m" && rm -f "$m"`
5. `go run ./scripts/residue`
A new ledger row is run fresh once: `go run ./scripts/mutants -fresh -workers 2 -run '^<row>$' <package>` prints "1 judged: 1 killed".

## Rules of this repository (they hold on any host)
- Read AGENTS.md "Tests" before you write a test: before you add a test, name the mutant it kills that no existing law, property or test kills, and put that row in the package's ledger (testdata/mutants.json; copy the shape of a neighbouring row; a row of an .ergo file has its from and to written as `bin/ergo fmt` prints them). Prefer a law, then a seeded property. No fixed waits, no wall-clock bounds, no pinned counts of generated data.
- gofmt on every Go file you touch; `bin/ergo fmt` on every .ergo file you touch; a package's ergo.cases is a committed record (commit the lines a green run writes, restore the lines a red run wrote). `go run ./scripts/residue` AFTER your commits: exit 0, no output. Never edit a generated file or anything under internal/linked by hand.
- Conventional Commits. Commit in your workspace; never push, never merge, never touch main.
- Scope never grows: a second cause you meet is a line in your hand-back, not a fix. A hand-back with N of M done and an exact Left list is a result; do not hold finished work back for unfinished work.
- This unit was planned for a stronger model. ASK when the brief and the files do not settle a design question: your question reaches the root that wrote this brief (a minute or two each way); go on meanwhile with what does not depend on the answer. Do not ask what a file answers.
- Write nothing outside the writable paths.
- Screen this unit passed (keep to it): docs/decisions.md:55 (NB-7b Linux arm64 ELF64 target) and Planner B brief Slice 4 (`the Linux arm64 link`).

## Hand back (as your last message, plain text)
The head commit; the Done line's exit code at the base and at your head, each with its last output line; each "also green" line with its exit code; each new ledger row (name, from, to, its killer, its fresh run); what you assumed; Left (exact) if anything is; and three lines of prior art (how Gleam, ReScript and Elixir's tools handle the same problem).

Finish the whole list; be economical.
