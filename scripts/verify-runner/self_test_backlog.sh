#!/bin/sh
# self_test_backlog.sh: the self-tests of backlog.sh's scope stop, bound.sh's
# scope collection and run.sh's per-step scope cleanup, run by "sh run.sh
# --self-test" on a box without Go. They port
# TestBacklogRunsTheItemAfterAScopeThatDidNotEnd and
# TestRunStepScopeDoesNotCollideOnLingeringChild. On a box where
# systemd-run --user is unavailable they print a skip and exit 0.
# Mutants they alone kill (testdata/mutants.json):
# vr-backlog-scope-not-stopped, vr-backlog-scope-not-collected,
# verify-runner-stopitem-no-sigkill, verify-runner-step-no-cleanup.
set -eu

if [ "$(uname -s)" != Linux ] || [ -z "${XDG_RUNTIME_DIR:-}" ] || ! command -v systemd-run >/dev/null 2>&1 ||
	! systemd-run --user --scope -q true >/dev/null 2>&1; then
	echo "self_test_backlog: skip: systemd-run --user unavailable" >&2
	exit 0
fi

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
run_sh=$here/run.sh
backlog_sh=$here/backlog.sh

# The runner's own switches would point the scripts at another home or bound.
for n in $(env | sed -n 's/=.*//; /^ERGO_VERIFY_/p; /^ERGO_BACKLOG_/p'); do
	unset "$n"
done

root=$(mktemp -d "${TMPDIR:-/tmp}/self-test-backlog.XXXXXX")
backlog_unit=
step_prefix=
cleanup() {
	if [ -n "$backlog_unit" ]; then
		systemctl --user stop "$backlog_unit.scope" >/dev/null 2>&1 || :
		systemctl --user reset-failed "$backlog_unit.scope" >/dev/null 2>&1 || :
	fi
	if [ -n "$step_prefix" ]; then
		listOut=$(systemctl --user list-units --no-legend --plain "$step_prefix-*.scope" 2>/dev/null || :)
		printf '%s\n' "$listOut" | while read -r u _; do
			[ -n "$u" ] || continue
			systemctl --user kill -s KILL "$u" >/dev/null 2>&1 || :
			systemctl --user stop "$u" >/dev/null 2>&1 || :
			systemctl --user reset-failed "$u" >/dev/null 2>&1 || :
		done
	fi
	rm -rf "$root"
}
trap cleanup EXIT
trap 'exit 129' HUP
trap 'exit 130' INT
trap 'exit 143' TERM

fail() {
	echo "self_test_backlog: FAIL: $*" >&2
	exit 1
}

# make_repo SRC makes SRC a git repository with one commit: an executable
# bin/ergo, bin/ergo-self and a README, so backlog.sh's checkout takes it as
# the built tree without a clone or a build.
make_repo() {
	src=$1
	mkdir -p "$src/bin"
	for b in ergo ergo-self; do
		printf '#!/bin/sh\nexit 0\n' > "$src/bin/$b"
		chmod 755 "$src/bin/$b"
	done
	printf 'backlog test\n' > "$src/README"
	git --no-optional-locks -C "$src" init -q
	git --no-optional-locks -C "$src" add bin/ergo bin/ergo-self README
	git --no-optional-locks -C "$src" -c user.name=verify-runner -c user.email=verify-runner@example.com \
		-c commit.gpgsign=false commit -q --no-verify -m one
	git --no-optional-locks -C "$src" rev-parse HEAD
}

# wait_gone PID waits for PID to end (a zombie counts as ended): tail --pid
# stops at the process exit; the timeout only stops a hung check.
wait_gone() {
	pid=$1
	timeout 10 tail --pid="$pid" -f /dev/null >/dev/null 2>&1 || :
	if kill -0 "$pid" 2>/dev/null; then
		state=$(sed -n 's/^.*) \([A-Z]\).*/\1/p' "/proc/$pid/stat" 2>/dev/null || :)
		[ "$state" = Z ] || return 1
	fi
	return 0
}

# 1. TestBacklogRunsTheItemAfterAScopeThatDidNotEnd: three items in one
# runner home of its own, each in the runner's systemd scope under the fixed
# scope name and 16M bound: one leaves a process behind, one is killed for
# memory, one writes a marker. The marker and clean results prove the active
# and failed scopes did not refuse the fixed name to the next item.
v1=$root/case1/verify
src1=$v1/backlog/src
hash1=$(make_repo "$src1")
mkdir -p "$v1/backlog"
printf '%s\n' "$hash1" > "$v1/backlog/hash"
{
	printf '%s\n' "leave mkfifo \"\$OUT/ready\"; (trap ': > \"\$OUT/got_term\"; exit 0' TERM; sleep 600 & echo ok > \"\$OUT/ready\"; wait \$!) >/dev/null 2>&1 & echo \$! > \"\$OUT/left.pid\"; read -r _ < \"\$OUT/ready\""
	printf '%s\n' 'oom dd if=/dev/zero of=/dev/null bs=256M count=1'
	printf '%s\n' 'marker echo ok > "$OUT/marker"'
} > "$v1/backlog/items.txt"
backlog_unit=ergo-verify-backlog-test-$$.$$
i=0
while [ $i -lt 3 ]; do
	if ! out=$(cd "$here" && env ERGO_VERIFY_HOME="$v1" ERGO_BACKLOG_UNIT="$backlog_unit" ERGO_BACKLOG_MEMORY_MAX=16M \
		sh "$backlog_sh" next "$hash1" 2>&1); then
		fail "sh backlog.sh next $hash1: $out"
	fi
	i=$((i + 1))
done

outdir=$v1/out/backlog/$hash1
n=0
for f in "$outdir"/scratch/*/marker; do
	[ -e "$f" ] && n=$((n + 1)) || :
done
[ "$n" -eq 1 ] || fail "the item after the two that did not end did not write its marker (found $n, want 1)"
[ -f "$outdir/results.txt" ] || fail "missing $outdir/results.txt"
rows=$(wc -l < "$outdir/results.txt" | tr -d ' ')
[ "$rows" -eq 3 ] || fail "results.txt has $rows rows, want 3"
row=0
while IFS= read -r line; do
	row=$((row + 1))
	set -f; set -- $line; set +f
	code=${1:-}
	sec=${2:-}
	case "$sec" in *s) ;; *) fail "results.txt row $row is '$line', want \"EXIT SECONDSs ITEM: RESULT\"" ;; esac
	case "$code" in ''|*[!0-9]*) fail "results.txt row $row has exit '$code': not an integer" ;; esac
	case $row in
	1) name=leave want=zero ;;
	2) name=oom want=nonzero ;;
	3) name=marker want=zero ;;
	esac
	if [ "$want" = zero ]; then
		[ "$code" -eq 0 ] || fail "the $name item exited $code, want 0; row '$line'"
	else
		[ "$code" -ne 0 ] || fail "the $name item exited 0: the 16M bound did not kill it, so no failed scope was made; row '$line'"
	fi
done < "$outdir/results.txt"
n=0
for f in "$outdir"/logs/*.log; do
	[ -e "$f" ] || continue
	n=$((n + 1))
	if grep -q 'already loaded' "$f"; then
		fail "$f holds \"already loaded\": an item's scope refused the name"
	fi
done
[ "$n" -eq 3 ] || fail "logs/ has $n logs, want 3"
n=0
pidfile=
for f in "$outdir"/scratch/*/left.pid; do
	[ -e "$f" ] || continue
	n=$((n + 1))
	pidfile=$f
done
[ "$n" -eq 1 ] || fail "the first item did not record the process it left (found $n left.pid)"
pid=$(tr -d ' \n' < "$pidfile")
case "$pid" in ''|*[!0-9]*) fail "$pidfile is '$pid': not a pid" ;; esac
wait_gone "$pid" || fail "the process the first item left (pid $pid) is still running after backlog.sh next returned: the scope was not stopped"
n=0
for f in "$outdir"/scratch/*/got_term; do
	[ -e "$f" ] && n=$((n + 1)) || :
done
[ "$n" -eq 0 ] || fail "stopitem sent SIGTERM before SIGKILL; lingering child wrote got_term"

# 2. TestRunStepScopeDoesNotCollideOnLingeringChild: two steps via run.sh,
# the first leaving a SIGTERM-ignoring child and the second writing a marker.
# The marker, clean step logs and the child's exit prove step() gives each
# step a unique scope and SIGKILLs lingering processes when it ends.
v2=$root/case2/verify
repo2=$root/case2/repo
mkdir -p "$repo2"
hash2=$(make_repo "$repo2")
git --no-optional-locks clone -q --mirror "$repo2" "$v2/mirror.git"
steps=$root/case2/steps.txt
printf '%s\n' "lingering 30 64M mkfifo \"\$SCRATCH/ready\"; (trap '' TERM; sleep 600 & echo ok > \"\$SCRATCH/ready\"; wait \$!) >/dev/null 2>&1 & echo \$! > \"\$SCRATCH/left.pid\"; read -r _ < \"\$SCRATCH/ready\"" > "$steps"
printf '%s\n' 'marker 30 64M : > "$SCRATCH/marker"' >> "$steps"
step_prefix=vr-test-step-$$
if ! out=$(cd "$here" && env ERGO_VERIFY_HOME="$v2" ERGO_VERIFY_STEP_PREFIX="$step_prefix" \
	sh "$run_sh" run "$hash2" "$steps" testrun 2>&1); then
	fail "sh run.sh run $hash2: $out"
fi
summary=$(cat "$v2/out/testrun/summary.txt" 2>/dev/null || :)
[ "$summary" = "steps 4 green 4 red 0 void 0 skipped 0" ] ||
	fail "summary.txt = '$summary', want 'steps 4 green 4 red 0 void 0 skipped 0'"
[ -e "$v2/scratch/testrun/marker" ] || fail "second step did not write marker"
for f in "$v2/out/testrun/logs"/*.log; do
	[ -e "$f" ] || continue
	if grep -q 'already loaded' "$f"; then
		fail "$f holds \"already loaded\": step scope collided"
	fi
done
pidfile=$v2/scratch/testrun/left.pid
[ -f "$pidfile" ] || fail "first step did not write left.pid"
pid=$(tr -d ' \n' < "$pidfile")
case "$pid" in ''|*[!0-9]*) fail "$pidfile is '$pid': not a pid" ;; esac
wait_gone "$pid" || fail "lingering child (pid $pid) is still running after run.sh returned"

exit 0
