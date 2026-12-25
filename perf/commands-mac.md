# The commands to gate on

One section for each port, to be committed there as bench/commands.md. No command reaches a network. The digest is the first 16 letters of the sha256 of standard output, from the Go route at the stated head. bench/worlds.sh and bench/table.ts make every input.

Gate on instructions and allocations. For commands that work on many files, gate on system calls: reclaim's survey took 1.4x to 2x the instructions an hour later on the same tree.

A digest marked "per world" holds a path, a port or a plan's name that changes with the scratch folder: record it again where the inputs are made, or compare the file that is written. manna's inputs are the owner's stores, so its repository needs small fixture stores before these can be committed.

## ytt (4b54512cc9)

| command | input | exit | bytes | digest |
|---|---|---|---|---|
| `--help` | none | 0 | 961 | 7960867338737023 |
| `longtalk___ -o .` | the fake YouTube of ergo/differential/youtube.ts, scenario longtalk___ | 0 | 111 | 770414b965f8028e, per world |
| `longtalk___ --json -o .` | the same | 0 | 112 | 01d29f2d81807fdf, per world |
| `ytt-work cues.xml json` | captionsXml(20_000) of ergo/differential/recordings.ts; the driver bench/drivers/ytt-work | 0 | 2195459 | 2be16fee79d68061 |

## linear (8e4a22429e)

| command | input | exit | bytes | digest |
|---|---|---|---|---|
| `--version` | none | 0 | 14 | c5a21fdd6ffa92a5 |
| `issue list --json` | parity/fake-linear.ts with parity/world.ts made(1) | 0 | 652 | 8ccfa46e8b5b50a1 |
| `issue view ENG-123 --comments --children --relations --json` | the same | 0 | 1325 | 249b8a54f432c47c |
| `issue list --limit 250 --json` | the same with page size 250 and 1,000 more issues | 0 | 72947 | aeb3ee96f21a5fd8 |
| `api graphql --query "query { viewer { id } }"` | a loopback server that answers 60,000 equal rows | 0 | 4980012 | dc7933dfb908c18a |

## okra (80791c7e13)

| command | input | exit | bytes | digest |
|---|---|---|---|---|
| `--help` | none | 0 | 747 | e61e6cc6680e63cf |
| `repo list` | an index of 2,000 packages (bench/worlds.sh) | 0 | 152525 | 18df151a77837bfa |
| `skills add s1/skill-1 … skill-50` | 50 local skills of 1 file | 0 | 15 | bc41dbe4a60b158e |
| `skills add s10/skill-1 … skill-50` | 50 local skills of 10 files | 0 | 15 | bc41dbe4a60b158e |
| `repo clean --days 30` | 600 checkouts, 300 of them last used in 2020 | 0 | 13 | 8345c2083b7c39c3 |

## manna (586b211671)

| command | input | exit | bytes | digest |
|---|---|---|---|---|
| `--help` | none | 0 | 1406 | aa5e932f68421af0 |
| `verse "john 3:16"` | bible.db | 0 | 158 | 59ac648e735ce014 |
| `concordance H157 --json` | bible.db | 0 | 15096 | feb40dbcb23a0759 |
| `notes list --json` | a fake osascript with 20 notes | 0 | 4303 | bfa7f4403b1fa4fd |
| `ties "Daniel 8:14"` | the clone of ~/.bible | 0 | 13687 | c1fc14c70d27c33e |
| `find faith without works is dead` | the clone of ~/.bible, data/onnxruntime beside the binary | 0 | 3937 | b502f9097450ed2c |

## reclaim (df08c498c5)

| command | input | exit | bytes | digest |
|---|---|---|---|---|
| `(no arguments)` | none | 2 | 0 | e3b0c44298fc1c14 |
| `survey` | an empty home | 0 | 93 | d3c626400bd03b8a |
| `survey` | the generated home (bench/worlds.sh) | 0 | 37586 | 2565f927de79edd3, per world |
| `apply --plan ID --force --dry-run` | the plan the survey just wrote | 0 | 1010 | fce84bb819f55c71, per world |
