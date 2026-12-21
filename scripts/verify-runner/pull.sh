#!/bin/sh
# pull.sh [--local] [<hash> | backlog | NAME]: the runner's results. Remote (default, from another host): copy the
# runner box's ~/.cache/ergo-verify/out/<x>/ into the orchestrator's verdict-debt/hel/<x>/ (ERGO_VERIFY_DEST); no
# argument copies every result folder. --local (on the box): copy nothing; the results are read in place, in
# ERGO_VERIFY_HOME/out/<x>/ (default ~/.cache/ergo-verify). Prints the folder, then each summary.txt, or "running"
# when a run has not ended (summary.txt is written only at its end).
set -u
LOCAL=0
[ "${1:-}" = "--local" ] && { LOCAL=1; shift; }
x=${1:-}
if [ $LOCAL -eq 1 ]; then
	DIR=${ERGO_VERIFY_HOME:-$HOME/.cache/ergo-verify}/out
else
	BOX=${ERGO_VERIFY_BOX:-bite-hel}
	DIR=${ERGO_VERIFY_DEST:-/home/exedev/.cache/baton/wf10/verdict-debt/hel}
	mkdir -p "$DIR/$x"
	rsync -a --delete --timeout=120 -e "ssh -o BatchMode=yes -o ConnectTimeout=5" "$BOX:.cache/ergo-verify/out/$x/" "$DIR/$x/" || exit $?
fi
echo "results: $DIR/$x"
if [ -n "$x" ]; then
	if [ -f "$DIR/$x/cut" ] && [ ! -f "$DIR/$x/summary.txt" ]; then echo "$x $(cat "$DIR/$x/cut")"; elif [ -f "$DIR/$x/summary.txt" ]; then echo "$x $(cat "$DIR/$x/summary.txt")"; elif [ -f "$DIR/$x/results.txt" ] || [ "$x" = backlog ]; then echo "$x pulled"; elif [ -d "$DIR/$x" ]; then echo "$x running"; else echo "$x: no results"; exit 1; fi
fi
