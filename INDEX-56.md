# Ember batch 56 (the Mac only): 1 unit, on the trial tip that holds all four darwin arms

Base: 7eb5fa51ad03af7d5065845c290a535344bc0727 (origin wf10-keep/trial at 19:30Z 2026-12-15). Head back as origin ember/nativert-prebuilt-darwin-arm64-joins-host-units.

- NATIVERT-PREBUILT-DARWIN-ARM64-JOINS-HOST-UNITS: the four darwin host arms (os, fs and sys-fs, net, exec) join the darwin unit list of scripts/nativert-prebuilt, leave darwinAbsent (only ergo_mem.c stays, by design), run under test-free-darwin, and the darwin/arm64 prebuilt table is regenerated on the Mac with all 32 Mach-O objects. It also pastes the ten ledger rows the four arm reports hold, settles the sched.c link, and reports three checks (the exec request string against the arm64 Darwin ABI and nb2's Mach-O emitter; darwinErrnoText; the kqueue connect that leaves a socket nonblocking).

State of the arms in the trial: os 1952975800 (intake, clean), net 8b4abc26ed and exec ad1691b3a7 (intake, clean), fs as the hel root's merge 177cb548e3 (the Mac head 157a94ef3f conflicted only in internal/linked; the merge also regenerated the Linux amd64 table because ergo_fs.c changed). The darwin/arm64 table is STALE at this base by design (ruling 44): Linux checks note it and exit 0; darwin builds are refused until this unit rebuilds it.

A Linux finding from your fs report (follow-up 2: the linux/arm64 values of H_O_DIRECTORY and the root's H_O_NOFOLLOW in ergo_fs.c are x86's) is a unit of the hel side, owed, not in this batch.
