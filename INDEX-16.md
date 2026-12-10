# Ember batch 16, 2026-12-10T13:20:48Z

Three units, one per free lane; each brief is self-contained. START NOW (host mac), all three at once.

1. TYPES-IMPORT-ALIAS-ROW-LEDGER-IS-ALL-KILLED.md: base 5136212c1ffc02430608de21895dc5db8acfb367 (main, Landing 502), branch ember/types-import-alias-row-ledger-is-all-killed, about 45 min. A fix for a red on main: first.
2. NB2-JUDGE-LAW-DRAWS-ESCAPED-AND-PIPED-DETAILS.md: base 999d3b861aecedafbb99f0a28abc3da947cce9cd (origin wf10/ember-nb2-judge-run, accepted), branch ember/nb2-judge-law-draws-escaped-and-piped-details, about 25 min.
3. NB2-JUDGECMD-RUNS-AGREEJUDGE-FLAGS-AND-FILES-IN-ERGO.md: base 999d3b861aecedafbb99f0a28abc3da947cce9cd (origin wf10/ember-nb2-judge-run, accepted), branch ember/nb2-judgecmd-runs-agreejudge-flags-and-files-in-ergo, about 55 min. The root added the command's entry (compiler/nb2/cmd/agreejudge/main.ergo) to its paths.

Units 2 and 3 run side by side: 2 edits compiler/nb2/judge, 3 creates compiler/nb2/judgecmd and imports it.

For every unit of every batch from here on: a unit that changes what std exports regenerates the std snapshot before its hand-back (`go test ./internal/stage0front -run TestStdSnapshotIsCurrent -update-std-snapshot`, committed as its own commit); the strconv head of batch 15 came back without it.

Batch 17 (three more, for the lanes these free) follows within the hour.
