#!/bin/sh
# test-agree.sh: holds the verdicts of the self-hosted ergo test
# (compiler/cmd/ergo, built here with bin/ergo) equal to stage 0's
# (bin/ergo test --fresh) over every package of std and over the example
# packages named by scripts/examples/native-green.txt.
#
# Prints "ok PKG" when every obligation both commands decide has the
# same verdict, "DIFF PKG NAME: stage0 <v>, selfhost <v>" when a decided
# obligation differs or is decided on only one side, and
# "refused PKG NAME" for an obligation the self-hosted command refuses
# (its "refused:" lines). Exits 1 on any DIFF; refusals alone exit 0.
# A run is ended only when it hangs: after TEST_AGREE_HANG seconds
# (default 900) the script itself kills the run and every process under it
# (macOS has no timeout command). A hung run on either side is a DIFF that
# says "hung", and a side that never started is a DIFF that says "could not
# run"; neither is ever an equal pair.
#
# Verdict lines parsed: "ok NAME", "ok law NAME", "FAIL NAME" and
# "FAIL law NAME", with any trailing parenthetical (case counts,
# "(evaluated)") or ": detail" cut off, so stage 0's
# "ok law X (100 cases)" and the self-hosted "ok law X (evaluated)"
# name the same obligation. No count is pinned.
#
# Runs inherit the caller's memory scope (the gate's or the host's).
# When TEST_AGREE_MEMORY_MAX is set (say 2G, the gate step budget) and
# systemd-run can start a user scope here, each run is wrapped in one
# with that MemoryMax; otherwise runs start directly. The
# Done line for hosts without that scope drops the wrapper the same way.
#
# --self-test runs no build and feeds the comparison stub outputs.
# Mutant rows the self-test checks:
#   - a FAIL on one side read as equal (ok vs FAIL must DIFF)
#   - a name missing on one side read as equal (must DIFF)
#   - a refused line read as a pass (refused name must print refused,
#     and a missing decided name with no refusal must still DIFF)
#   - two hung runs read as equal (runs that never end must DIFF as hung)
#   - one hung run read as ended (hung on either side alone must DIFF)
#   - the bound is dropped: a hung stub is waited for ever (the self-test
#     does not end)
#   - the bound kills only the run's first process (its child must be dead)
#   - exit 124 read as hung (a run's own exit 124 is an exit code)
#   - a side that could not start is compared by its verdicts (a missing
#     command must DIFF as could not run)
#   - a run's own exit 127 read as could not run (equal verdicts are ok)
#   - a run's stderr lost, or written over its stdout (both must be kept,
#     in order)
#   - a run exiting nonzero (a refused package's 2) terminates the
#     sweep through set -e leaked out of run_timed (must not)
#   - scripts/land/reach.tsv invokes sh scripts/examples/test-agree.sh
# With PKG arguments, runs only those packages (the sweep in chunks);
# with none, every std package and native-green example package.
# Run from the repository root.
set -u

root=$(pwd)

hang=${TEST_AGREE_HANG:-900}
case $hang in
	'' | *[!0-9]*)
		printf 'test-agree: TEST_AGREE_HANG must be whole seconds: %s\n' "$hang" >&2
		exit 2
		;;
esac

scope_prefix=""
probe_scope() {
	if [ -z "${TEST_AGREE_MEMORY_MAX:-}" ]; then
		return 0
	fi
	command -v systemd-run >/dev/null 2>&1 || return 0
	if systemd-run --user --scope -q -p "MemoryMax=$TEST_AGREE_MEMORY_MAX" true >/dev/null 2>&1; then
		scope_prefix="systemd-run --user --scope -q -p MemoryMax=$TEST_AGREE_MEMORY_MAX -p MemorySwapMax=0 -p OOMPolicy=continue --"
	fi
	return 0
}

br_dog=""

# end_tree PID kills PID and every process under it. Each one is stopped before
# its children are listed, so none starts another unseen, and PID is killed
# last. It needs only what POSIX gives ps, awk and kill: macOS has no setsid,
# and dash has no "set -m" without a terminal. A process whose parent already
# ended is under no PID and is not found.
end_tree() {
	et_all=$1
	et_new=$1
	while [ -n "$et_new" ]; do
		kill -STOP $et_new 2>/dev/null || :
		et_new=$(ps -A -o pid= -o ppid= | awk -v all="$et_all" '
			BEGIN { n = split(all, a, " "); for (i = 1; i <= n; i++) tree[a[i]] = 1 }
			($2 in tree) && !($1 in tree) { printf "%s ", $1 }')
		et_all="$et_new$et_all"
	done
	kill -KILL $et_all 2>/dev/null || :
}

# end_watchdog ends the watchdog of a run the script no longer waits for.
end_watchdog() {
	if [ -n "$br_dog" ]; then
		end_tree "$br_dog"
		br_dog=""
	fi
}

# bounded_run WORK IN OUT COMMAND [ARG...] runs COMMAND in WORK, with its stdout
# and stderr both in OUT, and sets br_end to "exit" (br_rc is its exit code),
# "hung" (still running after $hang seconds, killed with the processes under it)
# or "lost" (it never started).
# The inner sh writes down its process id and becomes COMMAND. It is still
# there to mark the run lost only when that failed (dash then runs its EXIT
# trap; bash goes on to the next line under execfail), which tells a command
# that never started from a program whose own exit code is 126 or 127.
bounded_run() {
	br_work=$1
	br_in=$2
	br_out=$3
	shift 3
	rm -f "$br_out.pid" "$br_out.hung" "$br_out.lost"
	(
		sleep "$hang"
		while [ ! -s "$br_out.pid" ] && [ -d "${br_out%/*}" ]; do sleep 1; done
		br_pid=$(cat "$br_out.pid") || exit 0
		: >"$br_out.hung"
		end_tree "$br_pid"
	) </dev/null >/dev/null 2>&1 &
	br_dog=$!
	{
		sh -c '
			br_out=$1
			br_work=$2
			shift 2
			printf "%s\n" "$$" >"$br_out.pid"
			trap ": >\"\$br_out.lost\"" EXIT
			[ -z "${BASH_VERSION:-}" ] || shopt -s execfail
			cd "$br_work" && exec "$@"
			br_rc=$?
			: >"$br_out.lost"
			exit "$br_rc"
		' sh "$br_out" "$br_work" "$@" <"$br_in" >"$br_out" 2>&1
	} 2>/dev/null
	br_rc=$?
	br_end="exit"
	if [ -e "$br_out.hung" ]; then
		br_end="hung"
		wait "$br_dog" 2>/dev/null
		br_dog=""
	else
		br_dog_ended=$br_dog
		end_watchdog
		wait "$br_dog_ended" 2>/dev/null
	fi
	if [ -e "$br_out.lost" ]; then
		br_end="lost"
	fi
}

# run_timed OUT COMMAND [ARG...] runs COMMAND bounded and returns its exit
# code; br_end says how it ended.
run_timed() {
	# No set -e/-e toggling here: it persists after the function returns
	# and would kill the sweep on the first nonzero run (a refused
	# package exits 2). The caller holds set +e around the call and
	# captures $? itself.
	rt_out=$1
	shift
	bounded_run . /dev/null "$rt_out" $scope_prefix "$@"
	return "$br_rc"
}

parse_verdicts() {
	awk '
	{
		line = $0
		sub(/^[[:space:]]+/, "", line)
		verdict = ""
		if (line ~ /^ok /) { verdict = "ok"; sub(/^ok /, "", line) }
		else if (line ~ /^FAIL /) { verdict = "FAIL"; sub(/^FAIL /, "", line) }
		else next
		if (line ~ /^\(/) next
		if (line ~ /^no test or law /) next
		if (line ~ /^no law /) next
		sub(/ \(.*$/, "", line)
		sub(/: .*$/, "", line)
		sub(/:[[:space:]]*$/, "", line)
		if (line == "") next
		print line "\t" verdict
	}' "$1" | sort >"$2"
}

parse_refused() {
	awk '
	{
		line = $0
		idx = index(line, "refused:")
		if (idx == 0) next
		rest = substr(line, idx + 8)
		sub(/^[[:space:]]+/, "", rest)
		name = ""
		colon = index(rest, ": ")
		if (colon > 1) {
			cand = substr(rest, 1, colon - 1)
			if (cand !~ /^the / && cand !~ / / && cand ~ /^[A-Za-z0-9_.\/-]+$/) name = cand
			else if (cand ~ /^law / && cand !~ /;/) name = cand
		}
		if (name == "") name = "-"
		print name
	}' "$1" | sort -u >"$2"
}

verdict_of() {
	awk -F '\t' -v n="$1" '
		$1 == n { if (v == "" || v == $2) v = $2; else v = "multi" }
		END { print v }' "$2"
}

compare_pkg() {
	cp_pkg=$1
	cp_sfile=$2
	cp_hfile=$3
	cp_src=$4
	cp_hrc=$5
	cp_work=$6
	cp_send=$7
	cp_hend=$8
	cp_diff=0
	cp_refused=0

	cp_bad=""
	case $cp_send in
		lost) cp_bad="could not run: stage0: $(head -n 1 "$cp_sfile")" ;;
		hung) cp_bad="hung: stage0, no end after $hang s" ;;
	esac
	case $cp_hend in
		lost) cp_bad="${cp_bad:+$cp_bad; }could not run: selfhost: $(head -n 1 "$cp_hfile")" ;;
		hung) cp_bad="${cp_bad:+$cp_bad; }hung: selfhost, no end after $hang s" ;;
	esac
	if [ -n "$cp_bad" ]; then
		printf 'DIFF %s -: %s\n' "$cp_pkg" "$cp_bad"
		return 1
	fi

	parse_verdicts "$cp_sfile" "$cp_work/stage0.verdicts"
	parse_verdicts "$cp_hfile" "$cp_work/selfhost.verdicts"
	parse_refused "$cp_hfile" "$cp_work/selfhost.refused"

	cp_pkg_refused=0
	if grep -qx -- '-' "$cp_work/selfhost.refused"; then
		cp_pkg_refused=1
	fi

	{ cut -f1 "$cp_work/stage0.verdicts"; cut -f1 "$cp_work/selfhost.verdicts"; } | sort -u >"$cp_work/names"

	while IFS= read -r cp_name || [ -n "$cp_name" ]; do
		[ -n "$cp_name" ] || continue
		cp_sv=$(verdict_of "$cp_name" "$cp_work/stage0.verdicts")
		cp_hv=$(verdict_of "$cp_name" "$cp_work/selfhost.verdicts")
		if [ -n "$cp_sv" ] && [ -n "$cp_hv" ]; then
			if [ "$cp_sv" != "$cp_hv" ]; then
				printf 'DIFF %s %s: stage0 %s, selfhost %s\n' "$cp_pkg" "$cp_name" "$cp_sv" "$cp_hv"
				cp_diff=1
			fi
		elif [ -n "$cp_sv" ]; then
			if [ "$cp_pkg_refused" -eq 1 ] || grep -qxF -- "$cp_name" "$cp_work/selfhost.refused"; then
				printf 'refused %s %s\n' "$cp_pkg" "$cp_name"
				cp_refused=1
			else
				printf 'DIFF %s %s: stage0 %s, selfhost missing\n' "$cp_pkg" "$cp_name" "$cp_sv"
				cp_diff=1
			fi
		else
			printf 'DIFF %s %s: stage0 missing, selfhost %s\n' "$cp_pkg" "$cp_name" "$cp_hv"
			cp_diff=1
		fi
	done <"$cp_work/names"

	while IFS= read -r cp_rname || [ -n "$cp_rname" ]; do
		[ -n "$cp_rname" ] || continue
		if [ "$cp_rname" = "-" ]; then
			if [ ! -s "$cp_work/names" ]; then
				printf 'refused %s -\n' "$cp_pkg"
				cp_refused=1
			fi
			continue
		fi
		if [ -z "$(verdict_of "$cp_rname" "$cp_work/stage0.verdicts")" ] && [ -z "$(verdict_of "$cp_rname" "$cp_work/selfhost.verdicts")" ]; then
			printf 'refused %s %s\n' "$cp_pkg" "$cp_rname"
			cp_refused=1
		fi
	done <"$cp_work/selfhost.refused"

	if [ ! -s "$cp_work/names" ] && [ "$cp_refused" -eq 0 ]; then
		if [ "$cp_src" -ne 0 ] || [ "$cp_hrc" -ne 0 ]; then
			printf 'DIFF %s -: stage0 %s, selfhost %s (no verdicts decided)\n' "$cp_pkg" "$cp_src" "$cp_hrc"
			cp_diff=1
		fi
	fi

	if [ "$cp_diff" -eq 0 ] && [ "$cp_refused" -eq 0 ]; then
		printf 'ok %s\n' "$cp_pkg"
	fi
	if [ "$cp_diff" -ne 0 ]; then
		return 1
	fi
	return 0
}

# judge_pkg PKG ERGO SELF WORK runs PKG's tests with both commands and
# compares them.
judge_pkg() {
	set +e
	run_timed "$4/stage0.out" "$2" test --fresh "$1"
	jp_src=$?
	jp_send=$br_end
	ERGO_STD="$root/std"
	export ERGO_STD
	run_timed "$4/selfhost.out" "$3" test "$1"
	jp_hrc=$?
	jp_hend=$br_end
	set -e
	compare_pkg "$1" "$4/stage0.out" "$4/selfhost.out" "$jp_src" "$jp_hrc" "$4" "$jp_send" "$jp_hend"
}

run_self_test() {
	st_self=$1
	st_dir=$(mktemp -d "${TMPDIR:-/tmp}/ergo-test-agree-selftest.XXXXXX")
	trap 'end_watchdog; rm -rf "$st_dir"' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	mkdir -p "$st_dir/work"

	check() {
		ck_label=$1; ck_wrc=$2; ck_pat=$3; ck_src=$4; ck_hrc=$5; ck_send=${6:-exit}; ck_hend=${7:-exit}
		set +e
		ck_out=$(compare_pkg stub "$st_dir/stage0.out" "$st_dir/selfhost.out" "$ck_src" "$ck_hrc" "$st_dir/work" "$ck_send" "$ck_hend")
		ck_rc=$?
		set -e
		if [ "$ck_rc" -ne "$ck_wrc" ] || ! printf '%s\n' "$ck_out" | grep -q "$ck_pat"; then
			printf 'self-test %s failed: rc=%s (want %s) out=%s\n' "$ck_label" "$ck_rc" "$ck_wrc" "$ck_out" >&2
			return 1
		fi
	}

	printf 'ok Alpha (100 cases)\nok law Beta (100 cases)\nFAIL Gamma: boom\nPASS (2 tests)\n' >"$st_dir/stage0.out"
	printf 'ok Alpha (evaluated)\nok law Beta (evaluated)\nFAIL Gamma: boom (evaluated)\nPASS (2 tests)\n' >"$st_dir/selfhost.out"
	check "(i) equal" 0 '^ok stub$' 0 0 || return 1

	printf 'ok Alpha (evaluated)\nok law Beta (evaluated)\nok Gamma (evaluated)\n' >"$st_dir/selfhost.out"
	check "(ii) fail-vs-ok" 1 '^DIFF stub Gamma: stage0 FAIL, selfhost ok$' 0 1 || return 1

	printf 'FAIL Gamma: boom\n' >"$st_dir/stage0.out"
	printf 'ok Alpha (evaluated)\nok law Beta (evaluated)\nFAIL Gamma: boom (evaluated)\n' >"$st_dir/selfhost.out"
	check "(iii) missing-on-stage0" 1 '^DIFF stub Alpha: stage0 missing, selfhost ok$' 0 0 || return 1

	printf 'ok Alpha (100 cases)\nok law Beta (100 cases)\n' >"$st_dir/stage0.out"
	printf 'ok Alpha (evaluated)\nergo test: stub: refused: law Beta: the evaluator has no native for extern main.up; bin/ergo answers it with its compiled test binary, which is not self-hosted yet\n' >"$st_dir/selfhost.out"
	check "(iv) refused" 0 '^refused stub law Beta$' 0 2 || return 1
	printf 'ok Alpha (evaluated)\n' >"$st_dir/selfhost.out"
	check "(iv) missing-not-refused" 1 '^DIFF stub law Beta: stage0 ok, selfhost missing$' 0 0 || return 1

	printf 'ok Alpha\n' >"$st_dir/stage0.out"
	printf 'ok Alpha (evaluated)\n' >"$st_dir/selfhost.out"
	check "(v) stage0-hung" 1 '^DIFF stub -: hung: stage0, no end after [0-9]* s$' 137 0 hung exit || return 1
	check "(v) selfhost-hung" 1 '^DIFF stub -: hung: selfhost, no end after [0-9]* s$' 0 137 exit hung || return 1

	# (v-a) two runs with equal verdicts that never end: DIFF as hung, and the
	# child each one started is dead too. Both processes read a fifo that has a
	# writer (8) and no data. After the comparison the fifo gets a line for each
	# child: only a child that outlived its run reads it and says so on 9, and
	# the command substitution ends when nobody holds 9 any more. The 1 s bound
	# is what is under test here, not a wait for something else.
	st_s0="$st_dir/s0.sh"
	st_sh="$st_dir/sh.sh"
	mkfifo "$st_dir/never"
	exec 8<>"$st_dir/never"
	printf '#!/bin/sh\necho "ok Alpha"\n(read -r x <"%s"; printf "alive\\n" >&9) &\nwait\n' "$st_dir/never" >"$st_s0"
	cp "$st_s0" "$st_sh"
	chmod +x "$st_s0" "$st_sh"
	set +e
	st_left=$(
		hang=1
		st_rc=0
		judge_pkg stub "$st_s0" "$st_sh" "$st_dir/work" 9>&1 >"$st_dir/hung.out" 2>&1 || st_rc=$?
		printf '%s\n' "$st_rc" >"$st_dir/hung.rc"
		printf 'end\nend\n' >&8
	)
	set -e
	exec 8>&-
	st_out=$(cat "$st_dir/hung.out")
	st_rc=$(cat "$st_dir/hung.rc")
	if [ "$st_rc" -ne 1 ] || [ "$st_out" != "DIFF stub -: hung: stage0, no end after 1 s; hung: selfhost, no end after 1 s" ]; then
		printf 'self-test (v-a) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi
	if [ -n "$st_left" ]; then
		printf 'self-test (v-a) failed: a child of a hung run is still alive\n' >&2
		return 1
	fi

	# (v-b) a run's own exit 124 or 127 is an exit code, not hung or lost
	for st_code in 124 127; do
		printf '#!/bin/sh\necho "ok Alpha"\nexit %s\n' "$st_code" >"$st_s0"
		cp "$st_s0" "$st_sh"
		st_out=$(judge_pkg stub "$st_s0" "$st_sh" "$st_dir/work" 2>&1) || :
		if [ "$st_out" != "ok stub" ]; then
			printf 'self-test (v-b) failed: exit %s out=%s\n' "$st_code" "$st_out" >&2
			return 1
		fi
	done

	# (v-c) a side whose command does not exist: DIFF as could not run
	printf '#!/bin/sh\nexit 0\n' >"$st_s0"
	for st_side in stage0 selfhost; do
		st_rc=0
		if [ "$st_side" = "stage0" ]; then
			st_out=$(judge_pkg stub "$st_dir/none" "$st_s0" "$st_dir/work" 2>&1) || st_rc=$?
		else
			st_out=$(judge_pkg stub "$st_s0" "$st_dir/none" "$st_dir/work" 2>&1) || st_rc=$?
		fi
		case $st_rc:$st_out in
			"1:DIFF stub -: could not run: $st_side: "*) ;;
			*)
				printf 'self-test (v-c) failed: no %s command, rc=%s out=%s\n' "$st_side" "$st_rc" "$st_out" >&2
				return 1
				;;
		esac
	done

	# (vi) run_timed returning nonzero must not kill the sweep: the
	# caller captures the code and the comparison still runs. Its stdout and
	# stderr are both kept, in the order it wrote them.
	printf '#!/bin/sh\necho one\necho two >&2\necho three\nexit 2\n' >"$st_dir/stub.sh"
	chmod +x "$st_dir/stub.sh"
	set +e
	run_timed "$st_dir/timed.out" "$st_dir/stub.sh"
	st_trc=$?
	set -e
	if [ "$st_trc" -ne 2 ]; then
		printf 'self-test (vi) failed: run_timed rc=%s, want 2\n' "$st_trc" >&2
		return 1
	fi
	st_out=$(tr '\n' ' ' <"$st_dir/timed.out")
	if [ "$st_out" != "one two three " ]; then
		printf 'self-test (vi) failed: run_timed kept "%s", want "one two three "\n' "$st_out" >&2
		return 1
	fi
	printf 'ok Alpha\n' >"$st_dir/stage0.out"
	printf 'ok Alpha (evaluated)\n' >"$st_dir/selfhost.out"
	check "(vi) nonzero-run-continues" 0 '^ok stub$' 0 "$st_trc" || return 1

	st_reach="scripts/land/reach.tsv"
	if [ ! -f "$st_reach" ]; then
		st_reach="$(dirname -- "$st_self")/../land/reach.tsv"
	fi
	if ! grep -q 'sh scripts/examples/test-agree.sh' "$st_reach"; then
		printf 'self-test (vii) failed: missing sh scripts/examples/test-agree.sh in %s\n' "$st_reach" >&2
		return 1
	fi

	rm -rf "$st_dir"
	trap - EXIT INT TERM
	printf 'self-test ok\n'
	return 0
}

if [ "${1:-}" = "--self-test" ]; then
	set -e
	case $0 in
	/*) st_self=$0 ;;
	*) st_self=$(pwd)/$0 ;;
	esac
	if [ ! -f "$st_self" ]; then
		st_self=$(command -v -- "$0")
	fi
	run_self_test "$st_self"
	exit $?
fi

set -e

ergo="$root/bin/ergo"
[ -x "$ergo" ] || { printf 'test-agree: missing %s\n' "$ergo" >&2; exit 2; }
[ -d "$root/std" ] || { printf 'test-agree: missing %s/std\n' "$root" >&2; exit 2; }

out=$(mktemp -d "${TMPDIR:-/tmp}/ergo-test-agree.XXXXXX")
trap 'end_watchdog; rm -rf "$out"' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
mkdir -p "$out/work"

probe_scope

(cd "$root/compiler" && "$ergo" build -o "$out/ergo-self" ./cmd/ergo) >"$out/build.err" 2>&1 || {
	printf 'test-agree: building compiler/cmd/ergo failed:\n' >&2
	cat "$out/build.err" >&2
	exit 2
}
self_ergo="$out/ergo-self"

pkg_list="$out/packages"
: >"$pkg_list"
if [ "$#" -gt 0 ]; then
	printf '%s\n' "$@" >"$pkg_list"
else
for d in "$root"/std/*/; do
	case "$d" in */testdata/) continue ;; esac
	ls "$d"*.ergo >/dev/null 2>&1 || continue
	printf './std/%s\n' "$(basename "$d")" >>"$pkg_list"
done
if [ -f "$root/scripts/examples/native-green.txt" ]; then
	cut -f1 "$root/scripts/examples/native-green.txt" | while IFS= read -r ex || [ -n "$ex" ]; do
		case "$ex" in '' | '#'*) continue ;; esac
		[ -d "$root/examples/$ex" ] || continue
		find "$root/examples/$ex" -name '*.ergo' | sed 's|/[^/]*$||' | sort -u | while IFS= read -r dir || [ -n "$dir" ]; do
			printf '.%s\n' "${dir#$root}"
		done
	done | sort -u >>"$pkg_list"
fi
fi

fail=0
while IFS= read -r pkg || [ -n "$pkg" ]; do
	[ -n "$pkg" ] || continue
	if ! judge_pkg "$pkg" "$ergo" "$self_ergo" "$out/work"; then
		fail=1
	fi
done <"$pkg_list"

printf 'test-agree done: %s\n' "$(if [ "$fail" -eq 0 ]; then echo holds; else echo DIFFS; fi)"
exit "$fail"
