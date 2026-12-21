#!/bin/sh
# base-lane.sh: the second lane of a batch, acc-NAME-base at BASE, made and built only when a step is red.
#   base-lane.sh run O NAME BASE LOG CMD   make the lane on first use (lanework create, its head asserted to be BASE,
#                                          bin/ergo built once), run CMD there (sh -c, in a 16G scope, timeout 3000 s)
#                                          with its output in LOG; exits CMD's code, or 97 when the lane cannot be made
#                                          or built (LOG then says why: the caller subtracts nothing).
#   base-lane.sh remove O NAME             remove the lane with --force only when its tree is clean; else keep it.
# Lines it prints: "BASE LANE acc-NAME-base at <hash>", "BASE LANE acc-NAME-base NOT MADE: why",
# "BASE LANE acc-NAME-base removed", "BASE LANE KEPT (dirty N): path".
# Test switches: LANEWORK (the lane tool; default the repository's lanework.sh), LANE_DIR (where lanes live).
LW=${LANEWORK:-/home/exedev/Developer/personal/ergo/scripts/lanework/lanework.sh}; LD=${LANE_DIR:-/workspaces/.work/ergo}
V=$(cd "$(dirname "$0")" && pwd); v=$1; O=$2; name=$3; d=$LD/acc-$name-base
case $v in
run) B=$4; lg=$5; c=$6
  if [ ! -f "$O/base.ready" ]; then
    if [ -f "$O/base.broken" ]; then cat "$O/base.broken" > "$lg"; exit 97; fi
    (cd / && sh "$LW" create "acc-$name-base" "$B") > "$O/base-lane.log" 2>&1 < /dev/null
    why=""
    if [ "$(git -C "$d" rev-parse HEAD 2>/dev/null)" != "$B" ]; then why="lane $d is not at the base $B (tail $O/base-lane.log)"
    else (cd "$d" && . ./.git/lane.env; unset GOMEMLIMIT GOFLAGS; export GOMAXPROCS=6; systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 sh "$V/../build-tree-ergo.sh" --only-stage0) > "$O/base-build.log" 2>&1 < /dev/null || why="bin/ergo does not build at the base (tail $O/base-build.log)"; fi
    if [ -n "$why" ]; then echo "BASE LANE acc-$name-base NOT MADE: $why" | tee "$O/base.broken" > "$lg"; cat "$lg"; exit 97; fi
    : > "$O/base.ready"; echo "BASE LANE acc-$name-base at $B"
  fi
  (cd "$d" && . ./.git/lane.env; unset GOMEMLIMIT GOFLAGS; export GOMAXPROCS=6 LANE_ROOT="$d"; systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -- nice -n 19 timeout 3000s sh -c "$c") > "$lg" 2>&1 < /dev/null ;;
remove) [ -d "$d" ] || exit 0
  x=$(git -C "$d" status --short | grep -vc '^?? bin')
  if [ "$x" = 0 ]; then (cd /workspaces/ergo 2>/dev/null || cd /; sh "$LW" remove "$d" --force) > /dev/null 2>&1 && echo "BASE LANE acc-$name-base removed" || echo "BASE LANE KEPT (remove failed): $d"
  else echo "BASE LANE KEPT (dirty $x): $d"; fi ;;
*) echo "usage: base-lane.sh run O NAME BASE LOG CMD | remove O NAME" >&2; exit 2 ;;
esac
