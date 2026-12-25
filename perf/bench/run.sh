#!/bin/sh
# The baseline again by one command: setup, the table, the sizes, then baseline.md. Measure with nothing else running.
# RUNS=n for fewer runs, RESULTS=file and BASELINE=file to leave the kept numbers alone, SCRATCH=folder for another scratch.
# After it, for the profiles and heap counts: sh build-prof.sh, then PROFILE=1 bun table.ts PROGRAM. For the smallest programs:
# sh programs.sh, then bun programs.ts. cleanup.sh removes the scratch.
. "$(dirname "$0")/env.sh"; B=$UNIT/bench
sh "$B/setup.sh" || exit 1
for p in floor ytt linear okra manna reclaim; do bun "$B/table.ts" "$p" || exit 1; done
bun "$B/sizes.ts" && bun "$B/report.ts" && echo "report ready"
