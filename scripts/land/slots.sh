#!/bin/sh
# slots.sh COMMAND [ARGS...]: one host-wide limit on heavy Ergo work: at
# most SLOTS_N of these run at once, across every lane. It waits for any
# free slot (a blocking lock with a short bound on one slot at a time, in
# rotation, so a long holder never starves a waiter), then runs the command
# holding it.
#
#   SLOTS_N      the slot count (8: bite-cristian-hel's 32 threads at GOMAXPROCS 4)
#   SLOTS_DIR    the slots' lock files ($HOME/.cache/ergo-slots)
#   SLOTS_CORES  a taskset core list the command runs on (none; the old shared box: 2-15)
#   SLOTS_NICE   the command's niceness (none; the old shared box: 19)
#   GOMAXPROCS   given to the command (4)
set -u
N=${SLOTS_N:-8}
D=${SLOTS_DIR:-$HOME/.cache/ergo-slots}
CORES=${SLOTS_CORES:-}
NICE=${SLOTS_NICE:-}
: "${GOMAXPROCS:=4}"
export GOMAXPROCS
[ "$#" -gt 0 ] || { sed -n '2,13p' "$0" >&2; exit 2; }
mkdir -p "$D" || exit 2
[ -z "$CORES" ] || set -- taskset -c "$CORES" "$@"
[ -z "$NICE" ] || set -- nice -n "$NICE" "$@"
s=$(($$ % N + 1))
while :; do
  i=1
  while [ "$i" -le "$N" ]; do
    exec 9>"$D/slot-$i"
    if flock -n 9; then exec "$@"; fi
    exec 9>&-
    i=$((i + 1))
  done
  exec 9>"$D/slot-$s"
  if flock -w 7 9; then exec "$@"; fi
  exec 9>&-
  s=$((s % N + 1))
done
