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
# A run is stopped only when it hangs: after NATIVE_GREEN_HANG seconds
# (default 900), and a stopped run on either side is a FAIL that says so,
# never an equal pair.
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
#   - two stopped runs read as equal (exit 124 on both sides must FAIL)
#   - the wrapper swallowing the exit status (with --platform linux/arm64
#     the qemu wrapper must keep the binary's stdout, stderr and exit code)
#   - omitting OUT creates and removes its mktemp scratch dir, and
#     scripts/land/reach.tsv invokes sh scripts/examples/native-green.sh
# Run from the repository root.
set -eu

hang=${NATIVE_GREEN_HANG:-900}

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
	(cd "$cr_work" && timeout "$hang" "$cr_nat" "$@") <"$cr_in" >"$cr_nat_out" 2>"$cr_nat_err"
	cr_nat_rc=$?
	if [ -n "$cr_gocmd" ]; then
		(cd "$cr_work" && timeout "$hang" "$cr_go" run "$cr_gocmd" -- "$@") <"$cr_in" >"$cr_go_out" 2>"$cr_go_err"
	else
		(cd "$cr_work" && timeout "$hang" "$cr_go" "$@") <"$cr_in" >"$cr_go_out" 2>"$cr_go_err"
	fi
	cr_go_rc=$?
	set -e

	if [ "$cr_nat_rc" -eq 124 ] || [ "$cr_go_rc" -eq 124 ]; then
		printf 'FAIL %s: stopped at the hang bound of %ss (native exit %s, Go route exit %s)\n' "$cr_label" "$hang" "$cr_nat_rc" "$cr_go_rc"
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
	trap 'rm -rf "$st_dir"' EXIT INT TERM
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

	# (vi) both runs stopped with equal output: FAIL, never an equal pair
	printf '#!/bin/sh\nprintf "hello\\n"\nexit 124\n' >"$st_nat"
	printf '#!/bin/sh\nprintf "hello\\n"\nexit 124\n' >"$st_go"
	chmod +x "$st_nat" "$st_go"
	set +e
	st_out=$(compare_run stub "" "-" "$st_dir" "$st_nat" "$st_go" "" /dev/null "$st_run")
	st_rc=$?
	set -e
	if [ "$st_rc" -eq 0 ] || ! printf '%s\n' "$st_out" | grep -q '^FAIL .*stopped at the hang bound'; then
		printf 'self-test (vi) failed: rc=%s out=%s\n' "$st_rc" "$st_out" >&2
		return 1
	fi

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
	trap 'rm -rf "$out"' EXIT
	trap 'exit 130' INT
	trap 'exit 143' TERM
fi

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
