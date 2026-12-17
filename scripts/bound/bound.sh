#!/bin/sh
# bound.sh: run a command under a memory bound the kernel enforces, by the route the caller can reach. One
# body: the Makefile of compiler/nativert and the verify-runner's run.sh and backlog.sh call this file; the
# mutants runner runs the same text (package bound embeds it).
#
#   sh bound.sh run [-n NAME] MEM -- CMD...  run CMD with memory.max MEM (bytes, or a K, M or G suffix) and swap
#                                            off; exit with CMD's status. A NAME bound stays until "stop NAME"
#                                            (processes CMD leaves behind included); an unnamed one is killed and
#                                            removed when CMD ends.
#   sh bound.sh stop NAME                    SIGKILL every process of NAME's bound and remove it; quiet when absent
#   sh bound.sh route                        print the route: systemd, cgroup or unbounded
#
# The routes, in order:
#   systemd    the user manager is reachable (XDG_RUNTIME_DIR set, systemd-run on PATH): a transient scope NAME
#              (systemd-run --user --scope --collect -p MemoryMax -p MemorySwapMax=0).
#   cgroup     no user manager, as in a gate step (the gate gives a step no XDG_RUNTIME_DIR) or in a scope with
#              Delegate=yes: a child cgroup NAME of the caller's own cgroup, which it may write and which has the
#              memory controller. The caller's processes move to its leaf child (cgroup v2 enables a controller
#              for children only of a cgroup with no processes of its own), the child gets memory.max,
#              memory.swap.max 0 and memory.oom.group 1, and CMD starts in it. It stays below the caller's
#              cgroup, so the caller's own bound and kill (a gate step's) still cover it; a systemd-run from there
#              would leave that subtree, or fail without the user manager's bus.
#   unbounded  a platform with neither mechanism (darwin): CMD runs as it is, with one line saying so.
# On Linux with neither route the script fails with one line naming what it lacked, and runs nothing.
#
# ERGO_BOUND_CGROUP_ROOT, ERGO_BOUND_PROC_CGROUP and ERGO_BOUND_OS stand in for /sys/fs/cgroup, /proc/self/cgroup
# and uname -s, for the route's test.
set -u
R=${ERGO_BOUND_CGROUP_ROOT:-/sys/fs/cgroup}
P=${ERGO_BOUND_PROC_CGROUP:-/proc/self/cgroup}
LEAF=ergo-bound-leaf

# own prints the caller's cgroup: the one this process is in, or the cgroup above it when that is the leaf
# an earlier run moved the caller's processes to.
own() {
	c=$R$(sed -n 's/^0:://p' "$P")
	c=${c%/}
	[ "${c##*/}" = "$LEAF" ] && c=${c%/*}
	echo "$c"
}

# route prints the route, or fails with the one line saying what Linux lacked.
route() {
	if [ -n "${XDG_RUNTIME_DIR:-}" ] && command -v systemd-run >/dev/null 2>&1; then
		echo systemd
		return 0
	fi
	if [ "${ERGO_BOUND_OS:-$(uname -s)}" != Linux ]; then
		echo unbounded
		return 0
	fi
	c=$(own)
	if grep -qw memory "$c/cgroup.controllers" 2>/dev/null && [ -w "$c/cgroup.procs" ] && [ -w "$c/cgroup.subtree_control" ]; then
		echo cgroup
		return 0
	fi
	echo "bound.sh: no memory bound here: no user manager (XDG_RUNTIME_DIR unset or no systemd-run) and no writable cgroup with the memory controller ($c)" >&2
	return 1
}

# enable moves the processes of cgroup $1 to its leaf child until the memory controller is on for its children.
enable() {
	grep -qw memory "$1/cgroup.subtree_control" && return 0
	mkdir -p "$1/$LEAF" || return 1
	i=0
	while [ $i -lt 100 ]; do
		while read -r p; do
			{ echo "$p" > "$1/$LEAF/cgroup.procs"; } 2>/dev/null
		done < "$1/cgroup.procs"
		{ echo +memory > "$1/cgroup.subtree_control"; } 2>/dev/null && return 0
		grep -qw memory "$1/cgroup.subtree_control" && return 0
		i=$((i + 1))
	done
	echo "bound.sh: cannot enable the memory controller below $1" >&2
	return 1
}

# drop kills every process of cgroup $1 and its children, waits until the kernel reads it empty, and removes it.
drop() {
	[ -d "$1" ] || return 0
	{ echo 1 > "$1/cgroup.kill"; } 2>/dev/null
	i=0
	while [ $i -lt 200 ] && ! grep -qx 'populated 0' "$1/cgroup.events" 2>/dev/null; do
		sleep 0.05
		i=$((i + 1))
	done
	find "$1" -depth -type d -exec rmdir {} + 2>/dev/null
	[ ! -d "$1" ] || echo "bound.sh: $1 stays" >&2
}

run() {
	name=
	[ "${1:-}" != -n ] || { name=$2; shift 2; }
	mem=${1:?usage: bound.sh run [-n NAME] MEM -- CMD...}
	shift
	[ "${1:-}" = -- ] && shift
	[ $# -gt 0 ] || { echo "usage: bound.sh run [-n NAME] MEM -- CMD..." >&2; exit 2; }
	how=$(route) || exit 125
	case $how in
	systemd)
		[ -z "$name" ] || systemctl --user reset-failed "$name.scope" 2>/dev/null
		exec systemd-run --user --scope -q ${name:+--unit="$name"} --collect -p MemoryMax="$mem" -p MemorySwapMax=0 -- "$@"
		;;
	unbounded)
		echo "bound.sh: no memory bound on $(uname -s): $1 runs unbounded" >&2
		exec "$@"
		;;
	esac
	c=$(own)
	enable "$c" || exit 125
	auto=
	[ -n "$name" ] || { name=bound-$$-$(date +%s%N); auto=1; }
	d=$c/$name
	drop "$d"
	mkdir "$d" || exit 125
	{ echo "$mem" > "$d/memory.max" && echo 1 > "$d/memory.oom.group"; } || { rmdir "$d"; exit 125; }
	if [ -e "$d/memory.swap.max" ]; then echo 0 > "$d/memory.swap.max" || { rmdir "$d"; exit 125; }; fi
	if [ -z "$auto" ]; then
		echo $$ > "$d/cgroup.procs" || exit 125
		exec "$@"
	fi
	trap 'drop "$d"; exit 143' TERM INT HUP
	sh -c 'echo $$ > "$0/cgroup.procs" && exec "$@"' "$d" "$@" &
	wait $!
	rc=$?
	drop "$d"
	exit $rc
}

stop() {
	name=${1:?usage: bound.sh stop NAME}
	how=$(route 2>/dev/null) || how=
	if [ "$how" = systemd ]; then
		systemctl --user kill -s KILL "$name.scope" 2>/dev/null || :
		systemctl --user stop "$name.scope" 2>/dev/null || :
		i=0
		while [ $i -lt 50 ] && systemctl --user is-active --quiet "$name.scope" 2>/dev/null; do
			sleep 0.1
			i=$((i + 1))
		done
		return 0
	fi
	drop "$(own)/$name"
}

case ${1:-} in
run) shift; run "$@" ;;
stop) shift; stop "$@" ;;
route) route ;;
*) echo "usage: sh bound.sh run [-n NAME] MEM -- CMD... | stop NAME | route" >&2; exit 2 ;;
esac
