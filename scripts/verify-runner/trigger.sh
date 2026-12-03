#!/bin/sh
# trigger.sh [--print] <full main hash>: from the orchestrator host, send run.sh, backlog.sh, steps.txt and void.txt
# (this folder's copies) to the runner box's ~/.cache/ergo-verify/bin and queue the hash there. The runner
# fetches origin, so only a landed hash verifies. Returns at once; one run at a time on the box, and a newer
# hash replaces a queued one, never the running one. --print prints the ssh command and sends nothing.
# Results: pull.sh <hash>. The box is ERGO_VERIFY_BOX (default bite-hel).
set -u
P=0
[ "${1:-}" = "--print" ] && { P=1; shift; }
H=${1:-}
echo "$H" | grep -Eq '^[0-9a-f]{40}$' || { echo "usage: sh trigger.sh [--print] <full 40-hex hash>" >&2; exit 2; }
BOX=${ERGO_VERIFY_BOX:-bite-hel}
here=$(cd "$(dirname "$0")" && pwd)
B='.cache/ergo-verify/bin'
# Unpacked beside bin and renamed into place: a running sh keeps reading its old run.sh.
remote="mkdir -p $B $B.new && tar -xf - -C $B.new && for f in run.sh backlog.sh steps.txt void.txt; do mv -f $B.new/\$f $B/\$f; done && sh $B/run.sh enqueue $H"
if [ $P -eq 1 ]; then
	echo "tar -cf - -C $here run.sh backlog.sh steps.txt void.txt | ssh -o BatchMode=yes -o ConnectTimeout=5 $BOX '$remote'"
	exit 0
fi
tar -cf - -C "$here" run.sh backlog.sh steps.txt void.txt | timeout -k 1 20 ssh -o BatchMode=yes -o ConnectTimeout=5 "$BOX" "$remote"
