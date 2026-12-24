#!/bin/sh
# play.sh DRIVER: play each line of the file scripts on DRIVER (actor_test.c, actor_surface_test.c) and hold
# its events to the file want: the events the Go route gave on these scripts, recorded before it goes, at
# commit 8520cdaf1e, by scripts/actoragree there (std actor on a testing.VirtualClock).
#
# "script TEXT" is an actor script of --script (its form is at script_parse in actor_test.c). The language
# orders one sender's messages to one actor and nothing across senders or monitor reports: the steps
# ("d ACTOR SENDER Q") are grouped by actor and sender, in the order they happened, and the other lines are
# sorted. "play2 INTS" is a script of --play2, whose one driver plays in order: its lines are as they are.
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
	while read -r mode script; do
		echo "== $mode $script"
		case $mode in
		script)
			out=$($deadline "$1" --script "$script" "$2" < /dev/null) || { echo "the player exited $?"; return; }
			printf '%s\n' "$out" | grep '^d ' | sort -s -k2,2n -k3,3n
			printf '%s\n' "$out" | grep -v -e '^d ' -e '^$' | sort
			;;
		play2)
			# The script's integers are the player's arguments.
			# shellcheck disable=SC2086
			$deadline "$1" --play2 "$2" $script < /dev/null || { echo "the player exited $?"; return; }
			;;
		*) echo "a malformed line" ;;
		esac
	done < "$here/scripts"
}

for seed in 1 2 3; do
	play "$1" "$seed" | diff -u "$here/want" - || {
		echo "actor-events: seed $seed: the native actors' events are not the recorded ones" >&2
		exit 1
	}
done
echo "actor-events: every script gives the recorded events"
