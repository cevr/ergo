# Batch bite-1 (for the Bite root's implementors): the Linux half of "Ergo builds on the Mac", 5 units, on main 547

Owner, relayed by the Bite root 2026-12-15T04:40Z (verbatim): "the goal is that ergo also builds on the mac, so that gap should be fixed ourselves while the native work is being done in that session - and eventually we want to migrate all of our baclend services etc to ergo so thencli pinata amd verifixatoon labs are good starts"

Base of the first unit: 5986787de2175b8d154f94a5bc0aa94ebe42cbb8 (origin main 547, landed 2026-12-15T04:45Z). The units are a STACK: each starts from the head of the one before it (3 forks into 4 and 5).

1. NB2-EMIT-HELPERS-ARE-GENERIC-OVER-THE-EMITTER (110 min): every emit helper that builds code takes its assembler as a type parameter; none names Amd64Asm.
2. OBJFMT-EMITTER-NAMES-ITS-CALLEE-SAVED-REGISTERS (100 min), on 1.
3. NB2-EMIT-NATIVE-LINKS-FOR-ITS-TARGET (100 min), on 2: a Target value (linux/amd64 | linux/arm64) selects assembler, start object and linker.
4. NB2-EMIT-WRITES-MACH-O-FOR-DARWIN-ARM64 (115 min), on 3: the darwin/arm64 Target: a signed Mach-O image, checked on Linux by its law.
5. ERGO-BUILD-PLATFORM-LINUX-ARM64-LINKS-AND-RUNS (100 min), on 3: `ergo build --platform linux/arm64` of examples/native-hello runs under qemu-aarch64 (the host needs qemu-user).

Each <ID>.md is the implementor's brief as the hel root writes it for its own Opus implementors; <ID>.unit.json holds the same unit as data (done_cmd, accept_cmds, writable_paths). The hel root has NOT run the Done lines at 547; it checked that each law they name is absent on main 547 and that the sites the first Goal names are still there. Run each Done at the base first: green at the base = stop and say so.

## What to change for your host
- Where a brief names a lane or a path under /home/exedev/Developer/personal/ergo/tmp/orchestrate, use your own checkout and your own run folder. The hand-back is NOT a request file on hel: it is a branch and a message (below).
- Every line calls `bin/ergo`: build it first in the checkout, and again after you change the compiler: `CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo` (Go 1.27.4).
- Keep every heavy command in its memory scope as written (systemd-run --user --scope ... MemoryMax). A generated test program once reached 46.7 GB.
- AGENTS.md of the repository is law for the implementor (Tests: name the mutant each new law catches and put it in the ledger; no fixed waits; no wall-clock bounds).

## Hand back
- Push each unit's head to origin as `ember/<id lowercased>` (one branch per unit; never push to main, never force). The hel root's intake takes every origin ember/* head into its rolling trial; the merge queue lands it. A source conflict with the trial comes back to you as a merge round with the file list.
- Then message the hel root (ses_dc5d83e9dffeDq9koVqYrxiDBX): the unit, the head, the Done's exit at the base and at the head with its last line, each accept line's exit, each new ledger row and its fresh run, what was assumed, and Left (exact) if anything is.
- A question about a unit: message the hel root; do not widen a unit's Writable list.

## What runs beside you (collisions)
compiler/nb2/emit is edited by units in flight on hel (the native build cache: emit/, rc/, backend/; fiber units: frame.ergo, call.ergo) and by the exe box's batch exe-6 (compiler/nb2/fromcheck mostly). Unit 1 changes signatures in eleven files: keep its diff to what its Goal names and push it as soon as it is green, so the others merge onto it and not the reverse. The hel root's planners cut no new unit over these five units' files while they are open.

## The Mac half (not in this batch)
The hel root runs it through the Mac root, on the MacBook: NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS (now), then ERGO-BUILD-ON-A-MAC-RUNS-HELLO (after 4, 5 and the objects), NATIVE-GREEN-EXAMPLES-AGREE-ON-DARWIN-ARM64, GOFREE-ROWS-PASS-ON-A-MAC.
