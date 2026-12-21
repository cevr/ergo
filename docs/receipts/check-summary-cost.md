# Check summary cost: a body-only dependency edit, checked

W-CHECK-SUMMARY-COST-DECIDES, round 1, 2026-12-07, base d4ed8e892. The store was warmed by one cold check of compiler/cmd/ergo (900 s, 65 packages checked, ERGO_STAGE_REPORT). X is "cd compiler && ../bin/ergo check ./cmd/ergo"; Y is "cd compiler && ../bin/ergo check ./syntax", the edited package alone. Each run is the first check of one body-only edit (a literal inside a function body: no signature, no exported name), reverted after it. Cost is "perf stat -e instructions:u" over the whole process; "packages" is the stage report's packages_checked.

edit: compiler/syntax/lexerror.ergo:45, the lexStream body (four texts, one per run)
X: 6326839566229 instructions:u, packages 65, 1266 s - the first edit, law verdicts cold (perf stat -e instructions:u -- ../bin/ergo check ./cmd/ergo)
X: 427637086174 | 412384543918 | 433249754071 instructions:u, packages 65 each, 54-63 s - three later edits, median 427637086174 (same command)
Y: 93267578360 instructions:u, packages 1, 24 s - the first edit (../bin/ergo check ./syntax)
Y: 26262209666 | 26487086244 | 26264649122 instructions:u, packages 1 each - three later edits, median 26264649122 (same command)
share: 0.94 - (427637086174 - 26264649122) / 427637086174; 0.98 on the first edit
edit: std/strings/native.ergo:288, the splitN body (count(s, sep) + 1 -> 1 + count(s, sep))
X: 83670520 instructions:u, packages 0, std_packages_decoded 0 - ../bin/ergo check ./cmd/ergo, the base's cost: the workspace std is not an input of the tool's check
Y: 6985982580 instructions:u, packages 1 - cd std && ../bin/ergo check ./strings
share: -82.5 - (83670520 - 6985982580) / 83670520; the edit is not an input of X
control: the un-edited base after these edits cost 444075572348 instructions:u, packages 65; its next run 84349789, packages 0

decision: wire by CHECK-SUMMARY-WIRED

goal: the client key reads the dependency's summary hash; law: a body-only edit of a dependency rechecks one package (stage report packages_checked = 1 for check ./cmd/ergo after the edit). The folder cannot be wired as written: it has no decoder back to what check/load hands an importer, and it drops generic bodies, borrows, refinement predicates and mapped content (the riff verdict's Carbon table), so the unit rewrites it into the summary of docs/design.md:315-316.
done: a law for that (packages_checked = 1 after a body-only dependency edit), red at its base and green at its head, plus the receipt line that keeps this one.
paths: compiler/check/summary/**, compiler/check/load/**, compiler/cachekey/**, cmd/ergo/checktree.go, cmd/ergo/checkcut.go, internal/stage0front/**.
