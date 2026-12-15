#!/bin/sh
# self_test.sh: the shell tests of bound.sh, run by scripts/bound/main_test.go
# (TestSelfTests) and by hand in any /bin/sh. It replaces bound_linux_test.go.
#
# Test 1 (route law): the user manager's scope when its address is in the
# environment, else a child cgroup of a writable cgroup with the memory
# controller, else on darwin an unbounded run that says so, and on Linux a
# failure that runs nothing. Stand-ins (ERGO_BOUND_*) keep it off real cgroups.
# Mutants it alone kills (testdata/mutants.json):
# bound-route-ignores-user-manager, bound-linux-fallback-unbounded; with
# the cgroup test it kills bound-route-ignores-cgroup.
# Test 2 (cgroup route): a named command in a real cgroup has memory.max 64M
# (67108864) and memory.swap.max 0, leaves a SIGTERM-ignoring process behind,
# and stop kills it and removes the cgroup. Run delegated under systemd-run
# when the user manager is reachable, else in the caller's own cgroup.
# Mutants it alone kills (testdata/mutants.json):
# bound-cgroup-no-memory-max, bound-cgroup-swap-on, bound-cgroup-stop-no-kill.
#
# On a non-Linux host it prints a skip and exits 0: the cgroup route is cgroup v2.
set -eu

if [ "$(uname -s)" != Linux ]; then
	echo "self_test.sh: skip: not Linux" >&2
	exit 0
fi

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
bound=$here/bound.sh
work=$(mktemp -d /tmp/ergo-bound-self-test.XXXXXX)

cleanup() {
	sh "$bound" stop ergo-bound-test 2>/dev/null || :
	rm -rf -- "$work"
}
trap cleanup 0
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

fail() {
	echo "self_test.sh: FAIL: $*" >&2
	exit 1
}

# fake_cgroup makes a cgroup tree in a temporary directory that bound.sh
# reads as the caller's (ERGO_BOUND_CGROUP_ROOT, ERGO_BOUND_PROC_CGROUP),
# with the given controllers.
make_cgroup() {
	mkdir -p "$1/a"
	printf '%s\n' "$2" > "$1/a/cgroup.controllers"
	: > "$1/a/cgroup.procs"
	: > "$1/a/cgroup.subtree_control"
	printf '0::/a\n' > "$1/proc-cgroup"
}

check_route() {
	id=$1
	name=$2
	want=$3
	shift 3
	if out=$(env -i "$@" sh "$bound" route 2>/dev/null); then rc=0; else rc=$?; fi
	got=$(printf '%s' "$out" | sed 's/^[[:space:]]*//;s/[[:space:]]*$//')
	if [ "$got" != "$want" ] || { [ "$rc" -eq 0 ] && [ -z "$want" ]; } || { [ "$rc" -ne 0 ] && [ -n "$want" ]; }; then
		fail "route ($name) = '$got' (exit $rc), want '$want'"
	fi
	case $want in
	""|unbounded) ;;
	*) return 0 ;;
	esac
	marker=$work/marker-$id
	if msg=$(env -i "$@" sh "$bound" run 1M -- sh -c ': > "$0"' "$marker" 2>&1); then rc=0; else rc=$?; fi
	if [ -e "$marker" ]; then ran=1; else ran=0; fi
	if [ "$want" = unbounded ]; then want_ran=1; else want_ran=0; fi
	if [ "$ran" -ne "$want_ran" ] || { [ "$rc" -eq 0 ] && [ "$ran" -ne 1 ]; } || { [ "$rc" -ne 0 ] && [ "$ran" -ne 0 ]; } || ! printf '%s' "$msg" | grep -q 'bound.sh: '; then
		fail "run on route '$want' ($name): ran=$ran exit=$rc output='$msg'"
	fi
}

mkdir -p "$work/bin"
printf '#!/bin/sh\nexit 0\n' > "$work/bin/systemd-run"
chmod 755 "$work/bin/systemd-run"
orig_path=$PATH
fake_path=$work/bin:$orig_path

make_cgroup "$work/cg1" "cpu memory"
make_cgroup "$work/cg2" "cpu memory"
make_cgroup "$work/cg3" "cpu"
make_cgroup "$work/cg4" "cpu"

check_route 1 "user manager" systemd \
	"PATH=$fake_path" "XDG_RUNTIME_DIR=/nonexistent/loop-probe-x" \
	"ERGO_BOUND_CGROUP_ROOT=$work/cg1" "ERGO_BOUND_PROC_CGROUP=$work/cg1/proc-cgroup"
check_route 2 "own cgroup" cgroup \
	"PATH=$fake_path" \
	"ERGO_BOUND_CGROUP_ROOT=$work/cg2" "ERGO_BOUND_PROC_CGROUP=$work/cg2/proc-cgroup"
check_route 3 "darwin" unbounded \
	"PATH=$fake_path" "ERGO_BOUND_OS=Darwin" \
	"ERGO_BOUND_CGROUP_ROOT=$work/cg3" "ERGO_BOUND_PROC_CGROUP=$work/cg3/proc-cgroup"
check_route 4 "linux without either" "" \
	"PATH=$fake_path" \
	"ERGO_BOUND_CGROUP_ROOT=$work/cg4" "ERGO_BOUND_PROC_CGROUP=$work/cg4/proc-cgroup"

out=$work/cgroup-out
mkdir -p "$out"
driver=$(cat <<'DRIVER'
set -u
c=/sys/fs/cgroup$(sed -n 's/^0:://p' /proc/self/cgroup)
sh "$0" run -n ergo-bound-test 64M -- sh -c 'd=/sys/fs/cgroup$(sed -n "s/^0:://p" /proc/self/cgroup); cat "$d/memory.max" "$d/memory.swap.max" > "$0/caps"; (trap "" TERM; exec sleep 600) > /dev/null 2>&1 &' "$1" || exit 1
[ -d "$c/ergo-bound-test" ] || { echo "the named bound is gone before stop"; exit 1; }
sh "$0" stop ergo-bound-test
[ ! -d "$c/ergo-bound-test" ] || { echo "the named bound stays after stop"; exit 1; }
DRIVER
)
if [ -n "${XDG_RUNTIME_DIR:-}" ] && command -v systemd-run >/dev/null 2>&1; then
	if msg=$(systemd-run --user --scope -q -p Delegate=yes -p MemoryMax=512M -p MemorySwapMax=0 -- env -u XDG_RUNTIME_DIR -u DBUS_SESSION_BUS_ADDRESS sh -c "$driver" "$bound" "$out" 2>&1); then rc=0; else rc=$?; fi
	how="systemd-run --user --scope"
else
	if msg=$(env -u XDG_RUNTIME_DIR sh -c "$driver" "$bound" "$out" 2>&1); then rc=0; else rc=$?; fi
	how="sh -c"
fi
if [ "$rc" -ne 0 ]; then
	fail "$how: exit $rc: $msg"
fi
if [ ! -f "$out/caps" ]; then
	fail "the command did not write its caps"
fi
got=$(tr -s '[:space:]' ' ' < "$out/caps" | sed 's/^ *//;s/ *$//')
if [ "$got" != "67108864 0" ]; then
	fail "memory.max, memory.swap.max of the command's cgroup = '$got', want '67108864 0'"
fi
echo "self_test.sh: ok"
