#!/bin/sh
# play.sh DRIVER: play each line of the file scripts on DRIVER (scope_test.c, --script) and hold its events
# to the file want: the events the Go route gave on these scripts, recorded before it goes, at commit
# 8520cdaf1e, by scripts/scopeagree there (a program of one function per task, on a testing.VirtualClock).
#
# A script is a fork tree: tasks apart by "/", each a list of OP*10000+ARG (the ops are at OP_FORK in
# scope_test.c). An event is "TIME TASK CODE ARG". The language orders the events of one task and the virtual
# instants, so the events are grouped by task, in the order they happened. The orders the scope rules define
# across tasks are checked by the player itself (script_orders), which exits 1 when one is broken.
#
# The players are deterministic for a seed. The language leaves open which of two tasks acts first, so each
# script is played with three seeds and the parts it leaves unordered are sorted, here as in want.
set -u
LC_ALL=C
export LC_ALL
here=$(cd "$(dirname "$0")" && pwd)
# The deadline only stops a hung player, which then reads "the player exited 124" under its script's line.
deadline=
command -v timeout > /dev/null && deadline="timeout 60"

play() {
	while read -r script; do
		echo "== $script"
		out=$($deadline "$1" --script "$script" "$2" < /dev/null) || { echo "the player exited $?"; return; }
		printf '%s\n' "$out" | sort -s -k2,2n
	done < "$here/scripts"
}

for seed in 1 2 3; do
	play "$1" "$seed" | diff -u "$here/want" - || {
		echo "scope-events: seed $seed: the native scopes' events are not the recorded ones" >&2
		exit 1
	}
done
echo "scope-events: every script gives the recorded events"
