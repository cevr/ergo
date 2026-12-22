#!/bin/sh
# native-green.sh [--platform OS/ARCH] [OUT]: holds the examples listed in
# scripts/examples/native-green.txt equal to the Go route (bin/ergo run).
# When OUT is omitted, creates a mktemp -d scratch directory and removes it
# on exit.
# Builds ergo-nb2 once (compiler/cmd/ergo for --platform) with the tree's
# bin/ergo, builds each listed (example, command) natively with ERGO_STD=std,
# runs each listed row
# natively and on the Go route, and prints
# "ok EXAMPLE ARGS" when stdout, stderr and the exit code are equal, or
# "FAIL EXAMPLE ARGS: <what differs>" otherwise. Exits 1 on any FAIL.
# A run is ended only when it hangs: after NATIVE_GREEN_HANG seconds
# (default 900) the script itself kills the run and every process under it
# (macOS has no timeout command). A hung run on either side is a FAIL that says
# "hung", and a side that never started is a FAIL that says "could not run";
# neither is ever an equal pair or a difference.
#
# With --platform linux/arm64 each example is built for linux/arm64 with
# compiler/cmd/ergo (ergo-nb2 build has no --platform yet) and the native
# side runs as qemu-aarch64 BINARY; without qemu-aarch64 on PATH the script
# prints "native-green: --platform linux/arm64 needs qemu-aarch64" and exits
# 2. The Go route stays on the host.
#
# --self-test runs no build and feeds the comparison function through two
# tiny stub scripts in a mktemp directory that it removes before exiting.
# Mutant rows the self-test checks:
#   - comparison ignoring the exit code (native exit 3 against 0 must FAIL)
#   - comparison ignoring stderr (stderr differing must FAIL)
#   - comparison comparing lengths only (same-length byte diff must FAIL)
#   - comparison missing a trailing byte on stdout (1 byte shorter must FAIL)
#   - two hung runs read as equal (runs that never end must FAIL as hung)
#   - the bound is dropped: a hung stub is waited for ever (the self-test
#     does not end)
#   - the bound kills only the run's first process (its child must be dead)
#   - exit 124 read as hung (a program's own exit 124 is an exit code)
#   - a side that could not start is reported as differs (a missing command
#     must FAIL as could not run)
#   - a program's own exit 127 read as could not run (equal 127s are ok)
#   - the wrapper swallowing the exit status (with --platform linux/arm64
#     the qemu wrapper must keep the binary's stdout, stderr and exit code)
#   - omitting OUT creates and removes its mktemp scratch dir, and
#     scripts/land/reach.tsv invokes sh scripts/examples/native-green.sh
# Run from the repository root.
set -eu

hang=${NATIVE_GREEN_HANG:-900}
case $hang in
	'' | *[!0-9]*)
		printf 'native-green: NATIVE_GREEN_HANG must be whole seconds: %s\n' "$hang" >&2
		exit 2
		;;
esac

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

# bounded_run WORK IN OUT ERR COMMAND [ARG...] runs COMMAND in WORK and sets
# br_end to "exit" (br_rc is its exit code), "hung" (still running after $hang
# seconds, killed with the processes under it) or "lost" (it never started).
# The inner sh writes down its process id and becomes COMMAND. It is still
# there to mark the run lost only when that failed (dash then runs its EXIT
# trap; bash goes on to the next line under execfail), which tells a command
# that never started from a program whose own exit code is 126 or 127.
bounded_run() {
	br_work=$1
	br_in=$2
	br_out=$3
	br_err=$4
	shift 4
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
		' sh "$br_out" "$br_work" "$@" <"$br_in" >"$br_out" 2>"$br_err"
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

compare_run() {
	cr_ex=$1
	cr_args=$2
	cr_stdin_label=$3
	cr_work=$4
	cr_nat=$5
	cr_go=$6
	cr_gocmd=$7
	cr_in=$8
	cr_tmp=$9

	cr_label=$cr_ex
	if [ -n "$cr_args" ]; then
		cr_label="$cr_label $cr_args"
	fi
	if [ "$cr_stdin_label" != "-" ]; then
		cr_label="$cr_label < $cr_stdin_label"
	fi

	cr_nat_out="$cr_tmp/nat.out"
	cr_nat_err="$cr_tmp/nat.err"
	cr_go_out="$cr_tmp/go.out"
	cr_go_err="$cr_tmp/go.err"

	eval "set -- $cr_args"

	set +e
	bounded_run "$cr_work" "$cr_in" "$cr_nat_out" "$cr_nat_err" "$cr_nat" "$@"
	cr_nat_end=$br_end
	cr_nat_rc=$br_rc
	if [ -n "$cr_gocmd" ]; then
		bounded_run "$cr_work" "$cr_in" "$cr_go_out" "$cr_go_err" "$cr_go" run "$cr_gocmd" -- "$@"
	else
		bounded_run "$cr_work" "$cr_in" "$cr_go_out" "$cr_go_err" "$cr_go" "$@"
	fi
	cr_go_end=$br_end
	cr_go_rc=$br_rc
	set -e

	cr_bad=""
	case $cr_nat_end in
		lost) cr_bad="could not run: native: $(head -n 1 "$cr_nat_err")" ;;
		hung) cr_bad="hung: native, no end after $hang s" ;;
	esac
	case $cr_go_end in
		lost) cr_bad="${cr_bad:+$cr_bad; }could not run: Go route: $(head -n 1 "$cr_go_err")" ;;
		hung) cr_bad="${cr_bad:+$cr_bad; }hung: Go route, no end after $hang s" ;;
	esac
	if [ -n "$cr_bad" ]; then
		printf 'FAIL %s: %s\n' "$cr_label" "$cr_bad"
		return 1
	fi

	cr_diff=""
	if ! cmp -s "$cr_nat_out" "$cr_go_out"; then
		cr_diff="stdout differs"
	fi
	if ! cmp -s "$cr_nat_err" "$cr_go_err"; then
		if [ -n "$cr_diff" ]; then
			cr_diff="$cr_diff, stderr differs"
		else
			cr_diff="stderr differs"
		fi
	fi
	if [ "$cr_nat_rc" -ne "$cr_go_rc" ]; then
		if [ -n "$cr_diff" ]; then
			cr_diff="$cr_diff, exit $cr_nat_rc != $cr_go_rc"
		else
			cr_diff="exit $cr_nat_rc != $cr_go_rc"
		fi
	fi

	if [ -z "$cr_diff" ]; then
		printf 'ok %s\n' "$cr_label"
		return 0
	fi
	printf 'FAIL %s: %s\n' "$cr_label" "$cr_diff"
	return 1
}

run_self_test() {
	st_self=$1
	st_dir=$(mktemp -d "${TMPDIR:-/tmp}/native-green-selftest.XXXXXX")
	trap 'end_watchdog; rm -rf "$st_dir"' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
	st_nat="$st_dir/nat.sh"
	st_go="$st_dir/go.sh"
	st_run="$st_dir/run"
	mkdir -p "$st_run"

	# (i) equal output and codes: ok
	printf '#!/bin/sh\nprintf "hello\\n"\nprintf "warn\\n" >&2\nexit 0\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "hello\\n"\nprintf "warn\\n" >&2\nexit 0\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -ne 0 ] || ! printf '%s\n' "$st_out" | grep -q '^ok '; then
		printf 'self-test (i) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

	# (ii) equal output, native exit 3 against 0: FAIL
	printf '#!/bin/sh\nprintf "hello\\n"\nexit 3\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "hello\\n"\nexit 0\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ] || ! printf '%s\n' "$st_out" | grep -q '^FAIL .*exit 3 != 0'; then
		printf 'self-test (ii) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

	# (iii) native stdout one byte shorter: FAIL
	printf '#!/bin/sh\nprintf "ab"\nexit 0\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "abc"\nexit 0\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ] || ! printf '%s\n' "$st_out" | grep -q '^FAIL .*stdout differs'; then
		printf 'self-test (iii) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

	# (iv) stderr differing: FAIL
	printf '#!/bin/sh\nprintf "hello\\n"\nprintf "err-nat\\n" >&2\nexit 0\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "hello\\n"\nprintf "err-go\\n" >&2\nexit 0\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ] || ! printf '%s\n' "$st_out" | grep -q '^FAIL .*stderr differs'; then
		printf 'self-test (iv) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

	# (v) same-length stdout byte difference: FAIL (kills length-only comparison)
	printf '#!/bin/sh\nprintf "abc"\nexit 0\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "abd"\nexit 0\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ] || ! printf '%s\n' "$st_out" | grep -q '^FAIL .*stdout differs'; then
		printf 'self-test (v) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

	# (vi) two runs that never end: FAIL as hung, and the child each one
	# started is dead too. Both processes read a fifo that has a writer (8) and
	# no data. After the comparison the fifo gets a line for each child: only a
	# child that outlived its run reads it and says so on 9, and the command
	# substitution ends when nobody holds 9 any more. The 1 s bound is what is
	# under test here, not a wait for something else.
	mkfifo "$st_dir/never"
	exec 8<>"$st_dir/never"
	printf '#!/bin/sh\n(read -r x <"%s"; printf "alive\\n" >&9) &\nwait\n' "$st_dir/never" >"$st_nat"
	cp "$st_nat" "$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_left=$(
		hang=1
		st_rc=0
		compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run" 9>&1 >"$st_dir/hung.out" 2>&1 || st_rc=$?
		printf '%s\n' "$st_rc" >"$st_dir/hung.rc"
		printf 'end\nend\n' >&8
	)
	set -e
	exec 8>&-
	st_out=$(cat "$st_dir/hung.out")
	st_rc=$(cat "$st_dir/hung.rc")
	if [ "$st_rc" -eq 0 ] || [ "$st_out" != "FAIL stub: hung: native, no end after 1 s; hung: Go route, no end after 1 s" ]; then
		printf 'self-test (vi) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi
	if [ -n "$st_left" ]; then
		printf 'self-test (vi) failed: a child of a hung run is still alive\n' >&2
		return 1
	fi

	# (vi-b) a program's own exit 124 or 127 is an exit code: equal ones are ok,
	# and 124 against 0 is a difference
	for st_pair in 124:124 127:127 124:0; do
		printf '#!/bin/sh\nexit %s\n' "${st_pair%:*}" >"$st_nat"
		printf '#!/bin/sh\nexit %s\n' "${st_pair#*:}" >"$st_go"
		chmod +x "$st_nat" "$st_go"
		st_want="ok stub"
		if [ "$st_pair" = "124:0" ]; then
			st_want="FAIL stub: exit 124 != 0"
		fi
		set +e
		st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run" 2>&1)
		set -e
		if [ "$st_out" != "$st_want" ]; then
			printf 'self-test (vi-b) failed: exits %s out=%s\n' "$st_pair" "$st_out" >&2
			return 1
		fi
	done

	# (vi-c) a side whose command does not exist: FAIL as could not run, never
	# as a difference
	for st_side in native "Go route"; do
		printf '#!/bin/sh\nexit 0\n' >"$st_nat"
		cp "$st_nat" "$st_go"
		chmod +x "$st_nat" "$st_go"
		if [ "$st_side" = "native" ]; then
			rm "$st_nat"
		else
			rm "$st_go"
		fi
		set +e
		st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run" 2>&1)
		st_rc=$?
		set -e
		case $st_rc:$st_out in
			0:* | *differs*) st_rc=0 ;;
			*":FAIL stub: could not run: $st_side: "*) ;;
			*) st_rc=0 ;;
		esac
		if [ "$st_rc" -eq 0 ]; then
			printf 'self-test (vi-c) failed: no %s command, out=%s\n' "$st_side" "$st_out" >&2
			return 1
		fi
	done

	# (vii) no-arg invocation creates and removes its mktemp scratch directory,
	# and scripts/land/reach.tsv invokes sh scripts/examples/native-green.sh
	st_reach="scripts/land/reach.tsv"
	if [ ! -f "$st_reach" ]; then
		st_reach="$(dirname -- "$st_self")/../land/reach.tsv"
	fi
	if ! grep -q 'sh scripts/examples/native-green.sh' "$st_reach"; then
		printf 'self-test (vii) failed: missing sh scripts/examples/native-green.sh in %s\n' "$st_reach" >&2
		return 1
	fi

	st_root="$st_dir/root"
	st_tmp="$st_dir/tmp"
	st_seen="$st_dir/seen.out"
	mkdir -p "$st_root/bin" "$st_root/compiler" "$st_root/std" "$st_root/examples/stubex" "$st_root/scripts/examples" "$st_tmp"
	printf 'stubex\tstubcmd\t\t-\n' >"$st_root/scripts/examples/native-green.txt"
	st_nat_stub="$st_dir/stub-nat.sh"
	st_nb2_stub="$st_dir/stub-nb2.sh"
	printf '#!/bin/sh\nprintf "ok\\n"\n' >"$st_nat_stub"
	printf '#!/bin/sh\nif [ "${1:-}" = "build" ]; then\n\tcp "%s" "$3"\n\tchmod +x "$3"\n\texit 0\nfi\nexit 1\n' "$st_nat_stub" >"$st_nb2_stub"
	printf '#!/bin/sh\nif [ "${1:-}" = "build" ]; then\n\tprintf "%%s\\n" "$3" >>"%s"\n\tcp "%s" "$3"\n\tchmod +x "$3"\n\texit 0\nfi\nif [ "${1:-}" = "run" ]; then\n\tprintf "ok\\n"\n\texit 0\nfi\nexit 1\n' "$st_seen" "$st_nb2_stub" >"$st_root/bin/ergo"
	chmod +x "$st_nat_stub" "$st_nb2_stub" "$st_root/bin/ergo"

	set +e
	st_out=$(cd "$st_root" && TMPDIR="$st_tmp" sh "$st_self" 2>"$st_dir/stub.err")
	st_rc=$?
	set -e
	if [ "$st_rc" -ne 0 ] || ! printf '%s\n' "$st_out" | grep -q '^ok stubex$'; then
		printf 'self-test (vii) failed: stub rc=%s out=%s err=%s\n' "$st_rc" "$st_out" "$(cat "$st_dir/stub.err")" >&2
		return 1
	fi
	if ! grep -q '/ergo-native-green\.' "$st_seen"; then
		printf 'self-test (vii) failed: scratch dir not created (%s)\n' "$(cat "$st_seen")" >&2
		return 1
	fi
	st_left=$(ls -A "$st_tmp")
	if [ -n "$st_left" ]; then
		printf 'self-test (vii) failed: scratch residue left in %s: %s\n' "$st_tmp" "$st_left" >&2
		return 1
	fi

	# Also verify scratch dir is removed when the comparison fails (non-zero exit).
	printf '#!/bin/sh\nprintf "bad\\n"\n' >"$st_nat_stub"
	set +e
	st_out=$(cd "$st_root" && TMPDIR="$st_tmp" sh "$st_self" 2>"$st_dir/stub.err")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ]; then
		printf 'self-test (vii) failed: failing stub exited 0\n' >&2
		return 1
	fi
	st_left=$(ls -A "$st_tmp")
	if [ -n "$st_left" ]; then
		printf 'self-test (vii) failed: scratch residue left after fail in %s: %s\n' "$st_tmp" "$st_left" >&2
		return 1
	fi

	# (viii) --platform linux/arm64 passes the platform to the native build
	# and runs the binary through qemu-aarch64 keeping its stdout, stderr and
	# exit status (kills the wrapper swallowing the exit status)
	st_root2="$st_dir/root2"
	st_tmp2="$st_dir/tmp2"
	st_qbin="$st_dir/qbin"
	mkdir -p "$st_root2/bin" "$st_root2/compiler" "$st_root2/std" "$st_root2/examples/stubex" "$st_root2/scripts/examples" "$st_tmp2" "$st_qbin"
	printf 'stubex\tstubcmd\t\t-\n' >"$st_root2/scripts/examples/native-green.txt"
	st_nat_bin="$st_dir/platform-nat.sh"
	printf '#!/bin/sh\nprintf "hello\\n"\nprintf "warn\\n" >&2\nexit 3\n' >"$st_nat_bin"
	st_builder="$st_dir/platform-builder.sh"
	printf '#!/bin/sh\nif [ "${1:-}" != "build" ]; then exit 1; fi\nshift\nst_out=""\nst_plat=""\nwhile [ "$#" -gt 0 ]; do\n\tcase "$1" in\n\t\t-o) st_out=$2; shift 2 ;;\n\t\t--platform) st_plat=$2; shift 2 ;;\n\t\t*) shift ;;\n\tesac\ndone\n[ "$st_plat" = "linux/arm64" ] || { printf "missing --platform linux/arm64\\n" >&2; exit 2; }\ncp "%s" "$st_out"\nchmod +x "$st_out"\nexit 0\n' "$st_nat_bin" >"$st_builder"
	printf '#!/bin/sh\nif [ "${1:-}" = "build" ]; then\n\tcp "%s" "$3"\n\tchmod +x "$3"\n\texit 0\nfi\nif [ "${1:-}" = "run" ]; then\n\tprintf "hello\\n"\n\tprintf "warn\\n" >&2\n\texit 3\nfi\nexit 1\n' "$st_builder" >"$st_root2/bin/ergo"
	printf '#!/bin/sh\nexec "$@"\n' >"$st_qbin/qemu-aarch64"
	chmod +x "$st_nat_bin" "$st_builder" "$st_root2/bin/ergo" "$st_qbin/qemu-aarch64"
	set +e
	st_out=$(cd "$st_root2" && PATH="$st_qbin:$PATH" TMPDIR="$st_tmp2" sh "$st_self" --platform linux/arm64 2>"$st_dir/stub2.err")
	st_rc=$?
	set -e
	if [ "$st_rc" -ne 0 ] || ! printf '%s\n' "$st_out" | grep -q '^ok stubex$'; then
		printf 'self-test (viii) failed: stub rc=%s out=%s err=%s\n' "$st_rc" "$st_out" "$(cat "$st_dir/stub2.err")" >&2
		return 1
	fi

	rm -rf "$st_dir"
	trap - EXIT INT TERM
	printf 'self-test ok\n'
	return 0
}

if [ "${1:-}" = "--self-test" ]; then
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

out=""
platform=""
while [ "$#" -gt 0 ]; do
	case $1 in
		--platform)
			if [ "$#" -lt 2 ] || [ -z "$2" ]; then
				printf 'usage: native-green.sh [--self-test | [--platform OS/ARCH] [OUT]]\n' >&2
				exit 2
			fi
			platform=$2
			shift 2
			;;
		-*)
			printf 'usage: native-green.sh [--self-test | [--platform OS/ARCH] [OUT]]\n' >&2
			exit 2
			;;
		*)
			if [ -n "$out" ] || [ -z "$1" ]; then
				printf 'usage: native-green.sh [--self-test | [--platform OS/ARCH] [OUT]]\n' >&2
				exit 2
			fi
			out=$1
			shift
			;;
	esac
done

if [ "$platform" = "linux/arm64" ] && ! command -v qemu-aarch64 >/dev/null 2>&1; then
	printf 'native-green: --platform linux/arm64 needs qemu-aarch64\n' >&2
	exit 2
fi

if [ -z "$out" ]; then
	out=$(mktemp -d "${TMPDIR:-/tmp}/ergo-native-green.XXXXXX")
	trap 'end_watchdog; rm -rf "$out"' EXIT
else
	trap end_watchdog EXIT
fi
trap 'exit 130' INT
trap 'exit 143' TERM

root=$(pwd)
case $out in /*) ;; *) out=$root/$out ;; esac

list="$root/scripts/examples/native-green.txt"
ergo="$root/bin/ergo"

[ -x "$ergo" ] || { printf 'native-green: missing %s\n' "$ergo" >&2; exit 2; }
[ -f "$list" ] || { printf 'native-green: missing %s\n' "$list" >&2; exit 2; }

mkdir -p "$out/run"

native_builder="$out/ergo-nb2"
if [ -n "$platform" ]; then
	native_builder="$out/ergo-self"
	(cd "$root/compiler" && "$ergo" build -o "$native_builder" ./cmd/ergo) >&2
else
	(cd "$root/compiler" && "$ergo" build -o "$native_builder" ./cmd/ergo-nb2) >&2
fi

tab=$(printf '\t')
seen_builds=" "
failed_builds=" "
fail=0

while IFS= read -r line || [ -n "$line" ]; do
	case $line in '' | '#'*) continue ;; esac
	case $line in
		*"$tab"*"$tab"*"$tab"*) ;;
		*)
			printf 'FAIL %s: malformed row (want 4 tab-separated columns)\n' "$line"
			fail=1
			continue
			;;
	esac
	ex=${line%%"$tab"*}
	r1=${line#*"$tab"}
	cmd=${r1%%"$tab"*}
	r2=${r1#*"$tab"}
	args=${r2%%"$tab"*}
	stdin=${r2#*"$tab"}
	case $stdin in
		*"$tab"*)
			printf 'FAIL %s: malformed row (extra tab column)\n' "$line"
			fail=1
			continue
			;;
	esac

	if [ "$stdin" = "-" ]; then
		in_file="/dev/null"
	else
		case $stdin in
			scripts/examples/testdata/native-green/*) ;;
			*)
				printf 'FAIL %s %s: stdin must be - or under scripts/examples/testdata/native-green/: %s\n' "$ex" "$args" "$stdin"
				fail=1
				continue
				;;
		esac
		in_file="$root/$stdin"
		if [ ! -f "$in_file" ]; then
			printf 'FAIL %s %s: missing stdin file %s\n' "$ex" "$args" "$stdin"
			fail=1
			continue
		fi
	fi

	pair="$ex/$cmd"
	nat_bin="$out/$ex.$cmd"
	case $seen_builds in
		*" $pair "*) ;;
		*)
			seen_builds="$seen_builds$pair "
			build_log="$out/build.$ex.$cmd.err"
			set +e
			if [ -n "$platform" ]; then
				(cd "$root/examples/$ex" && ERGO_STD="$root/std" "$native_builder" build --platform "$platform" -o "$nat_bin" "./cmd/$cmd") >"$build_log" 2>&1
			else
				(cd "$root/examples/$ex" && ERGO_STD="$root/std" "$native_builder" build -o "$nat_bin" "./cmd/$cmd") >"$build_log" 2>&1
			fi
			brc=$?
			set -e
			if [ "$brc" -ne 0 ]; then
				first_line=$(head -n 1 "$build_log")
				printf 'FAIL %s: native build: %s\n' "$ex" "$first_line"
				failed_builds="$failed_builds$pair "
				fail=1
				continue
			fi
			;;
	esac

	case $failed_builds in
		*" $pair "*) continue ;;
	esac

	nat_cmd="$nat_bin"
	if [ "$platform" = "linux/arm64" ]; then
		nat_cmd="$out/run/$ex.$cmd.qemu"
		nat_esc=$(printf '%s' "$nat_bin" | sed 's/[\\"$`]/\\&/g')
		printf '#!/bin/sh\nexec qemu-aarch64 "%s" "$@"\n' "$nat_esc" >"$nat_cmd"
		chmod +x "$nat_cmd"
	fi

	if ! compare_run "$ex" "$args" "$stdin" "$root/examples/$ex" "$nat_cmd" "$ergo" "./cmd/$cmd" "$in_file" "$out/run"; then
		fail=1
	fi
done <"$list"

exit "$fail"
