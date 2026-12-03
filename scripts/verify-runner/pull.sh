#!/bin/sh
# pull.sh [<hash> | backlog | NAME]: copy the runner box's results (~/.cache/ergo-verify/out/<x>/) into the
# orchestrator's verdict-debt/hel/<x>/ (ERGO_VERIFY_DEST); no argument copies every result folder. Prints each
# copied summary.txt, or "running" when a run has not ended (summary.txt is written only at its end).
set -u
BOX=${ERGO_VERIFY_BOX:-bite-hel}
DEST=${ERGO_VERIFY_DEST:-/home/exedev/.cache/baton/wf10/verdict-debt/hel}
x=${1:-}
mkdir -p "$DEST/$x"
rsync -a --delete --timeout=120 -e "ssh -o BatchMode=yes -o ConnectTimeout=5" "$BOX:.cache/ergo-verify/out/$x/" "$DEST/$x/" || exit $?
if [ -n "$x" ]; then
	if [ -f "$DEST/$x/cut" ] && [ ! -f "$DEST/$x/summary.txt" ]; then echo "$x $(cat "$DEST/$x/cut")"; elif [ -f "$DEST/$x/summary.txt" ]; then echo "$x $(cat "$DEST/$x/summary.txt")"; elif [ -f "$DEST/$x/results.txt" ] || [ "$x" = backlog ]; then echo "$x pulled"; else echo "$x running"; fi
fi
