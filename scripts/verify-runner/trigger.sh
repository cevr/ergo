#!/bin/sh
# trigger.sh [--print] [--local] <full main hash>: install the runner's files (run.sh, backlog.sh, steps.txt,
# void.txt, and scripts/bound's bound.sh, which bounds each step's memory) in the runner box's ~/.cache/ergo-verify/bin and queue the hash there. The runner fetches origin, so
# only a landed hash verifies. Returns at once; one run at a time on the box, and a newer hash replaces a queued
# one, never the running one. Results: pull.sh <hash>.
#
#   remote (default)  from another host: send this folder's copies to ERGO_VERIFY_BOX (default bite-hel) by ssh
#   --local           on the box itself (the lander's after-landing hook, scripts/land/land.sh LAND_AFTER): take
#                     the files from the hash's own tree in ERGO_VERIFY_HUB (default the main checkout,
#                     /home/exedev/Developer/personal/ergo); a hash without them keeps the installed ones
#   --from REV        with --local: take the files from REV's tree instead (a runner fix not yet on main)
#   --print           print what would run and change nothing
#
# Either way the files are written beside bin and renamed into place: a running sh keeps reading its old run.sh.
set -u
P=0 LOCAL=0 FROM=
while :; do
	case "${1:-}" in
	--print) P=1; shift ;;
	--local) LOCAL=1; shift ;;
	--from) FROM=${2:-}; [ -n "$FROM" ] || { echo "trigger.sh: --from needs a revision" >&2; exit 2; }; shift 2 ;;
	*) break ;;
	esac
done
H=${1:-}
echo "$H" | grep -Eq '^[0-9a-f]{40}$' || { echo "usage: sh trigger.sh [--print] [--local [--from REV]] <full 40-hex hash>" >&2; exit 2; }
[ -z "$FROM" ] || [ $LOCAL -eq 1 ] || { echo "trigger.sh: --from goes with --local" >&2; exit 2; }
REV=${FROM:-$H}
# FILES are paths under scripts/; each is installed in bin under its base name (NAMES).
FILES="verify-runner/run.sh verify-runner/backlog.sh verify-runner/steps.txt verify-runner/void.txt bound/bound.sh"
NAMES=
for f in $FILES; do NAMES="$NAMES ${f##*/}"; done
if [ $LOCAL -eq 1 ]; then
	HUB=${ERGO_VERIFY_HUB:-/home/exedev/Developer/personal/ergo}
	V=${ERGO_VERIFY_HOME:-$HOME/.cache/ergo-verify}
	B=$V/bin
	if [ $P -eq 1 ]; then
		echo "for f in $FILES: git -C $HUB show $REV:scripts/\$f > $B.new/\$(basename \$f), then mv -f $B.new/\$(basename \$f) $B/; sh $B/run.sh enqueue $H"
		exit 0
	fi
	mkdir -p "$B" "$B.new" || exit 1
	have=1
	for f in $FILES; do
		git -C "$HUB" show "$REV:scripts/$f" > "$B.new/${f##*/}" 2>/dev/null || { have=0; break; }
	done
	if [ $have -eq 1 ]; then
		for f in $NAMES; do mv -f "$B.new/$f" "$B/$f" || exit 1; done
		echo "hel: installed the runner of $REV"
	else
		[ -z "$FROM" ] || { echo "hel: $REV has no scripts/verify-runner in $HUB" >&2; exit 1; }
		echo "hel: $H has no scripts/verify-runner in $HUB; the installed runner stays"
	fi
	[ -f "$B/run.sh" ] || { echo "hel: no runner installed in $B" >&2; exit 1; }
	exec sh "$B/run.sh" enqueue "$H"
fi
BOX=${ERGO_VERIFY_BOX:-bite-hel}
here=$(cd "$(dirname "$0")/.." && pwd)
B='.cache/ergo-verify/bin'
remote="mkdir -p $B $B.new && tar -xf - -C $B.new --strip-components=1 && for f in$NAMES; do mv -f $B.new/\$f $B/\$f; done && sh $B/run.sh enqueue $H"
if [ $P -eq 1 ]; then
	echo "tar -cf - -C $here $FILES | ssh -o BatchMode=yes -o ConnectTimeout=5 $BOX '$remote'"
	exit 0
fi
# shellcheck disable=SC2086
tar -cf - -C "$here" $FILES | timeout -k 1 20 ssh -o BatchMode=yes -o ConnectTimeout=5 "$BOX" "$remote"
