# Ember batch 60: 4 roadmap rows whose parents are accepted (the owner, 20:50Z 12-15: no fill; roadmap rows only)

Base for all: 9b8f5d90849807c0edafc86a91139855f37efb62 (origin wf10-keep/trial at 20:55Z 2026-12-15). Heads come back as origin ember/<id lowercased>.

ORDER: the first two need Linux and go to the exe box, in this order; the other two run on either host.

Not screened at this base by hel (each was red at a1e2c93e74 by its first clause): each brief's first step runs the Done once at the base and quotes it; "green at the base" is a complete hand-back.

BUILD FIRST in every lane: bin/ergo of a fresh clone can be an old binary (std is embedded in it): CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo before any ergo command.

SIBLING FILES: every private func, type and top-level let a unit declares starts with its file's stem; a function whose first parameter is a type of the unit's file is called in the method form (S108 otherwise once a sibling lands).

- NB2-FROMCHECK-LOWERS-A-LISTENERS-ACCEPT-TO-ITS-CONN-BODY (linux, 90 min): compiler/nb2/fromcheck: a value of an extern go type bound to an Ergo body (net.Listener, net.UnixListener) lowers where its sibling body type (net.Conn, net.UnixConn) is wanted; 14 refused 
- ERGO-TEST-STD-VERDICTS-AGREE-WITH-STAGE0 (linux, 100 min): A checked-in script compares the self-hosted ergo test with bin/ergo over std, package by package, and holds zero differing verdicts
- LANDQUEUE-STORE-KEEPS-HEAD-RECORDS (darwin-or-linux, 75 min): queue.Snapshot persists head records (unit, branch, paths) so a later pass batches InTrial heads without re-listing them (OPUS: 6 files)
- LC-SPEC-RELEASE-PIPELINE-AND-GOVERNANCE (darwin-or-linux, 100 min; a spec document): docs/specs/release-and-governance.md settles the native seed chain, the release artifacts and their signing, hosted CI without Go, and the 1.0 promise
