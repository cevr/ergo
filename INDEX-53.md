# Ember batch 53 (for the Mac): 1 unit, on main 547: the first of the Mac half of "Ergo builds on the Mac"

Owner, relayed by the Bite root 2026-12-15T04:40Z (verbatim): "the goal is that ergo also builds on the mac, so that gap should be fixed ourselves while the native work is being done in that session"

Base: 5986787de2175b8d154f94a5bc0aa94ebe42cbb8 (origin main 547, landed 2026-12-15T04:45Z). The head comes back as origin ember/<id lowercased>.

- NATIVERT-PREBUILT-HAS-DARWIN-ARM64-OBJECTS: the runtime's C sources compiled on the Mac to Mach-O arm64 objects, stored as compiler/nativert/prebuilt_darwin_arm64.ergo, with the source digest that lets Linux say STALE (90 min). Its Done runs only on Apple Silicon: you are its judge; the Linux lines (accept 2 to 4) run here at intake.

NOT screened by the hel root at 547 (planned by planner J at bd51a4b560); the file it adds is absent on main 547. PRIORITY: ahead of anything else you hold: ERGO-BUILD-ON-A-MAC-RUNS-HELLO (yours next) waits on it and on the Linux half, which the Bite root's implementors run as batch bite-1 (INDEX-bite-1.md on this branch; none of its files are this unit's). More units for your other free lanes follow with the next pump.
