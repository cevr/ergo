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
# A run stopped at the hang bound (TEST_AGREE_HANG seconds, default 900)
# is a DIFF on either side, never an equal pair.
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
# with that MemoryMax; otherwise runs go directly under timeout. The
# Done line for hosts without that scope drops the wrapper the same way.
#
# --self-test runs no build and feeds the comparison stub outputs.
# Mutant rows the self-test checks:
#   - a FAIL on one side read as equal (ok vs FAIL must DIFF)
#   - a name missing on one side read as equal (must DIFF)
#   - a refused line read as a pass (refused name must print refused,
#     and a missing decided name with no refusal must still DIFF)
#   - two stopped runs read as equal (both exit 124 must DIFF)
#   - a run exiting nonzero (a refused package's 2) terminates the
#     sweep through set -e leaked out of run_timed (must not)
#   - scripts/land/reach.tsv invokes sh scripts/examples/test-agree.sh
# With PKG arguments, runs only those packages (the sweep in chunks);
# with none, every std package and native-green example package.
# Run from the repository root.
set -u

hang=${TEST_AGREE_HANG:-900}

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

run_timed() {
	# No set -e/-e toggling here: it persists after the function returns
	# and would kill the sweep on the first nonzero run (a refused
	# package exits 2). The caller holds set +e around the call and
	# captures $? itself.
	rt_out=$1
	shift
	timeout "$hang" $scope_prefix "$@" >"$rt_out" 2>&1
	rt_rc=$?
	return "$rt_rc"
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
	cp_diff=0
	cp_refused=0

	if [ "$cp_src" -eq 124 ] || [ "$cp_hrc" -eq 124 ]; then
		printf 'DIFF %s -: stage0 %s, selfhost %s (stopped at the hang bound of %ss)\n' "$cp_pkg" "$cp_src" "$cp_hrc" "$hang"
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

run_self_test() {
	st_self=$1
	st_dir=$(mktemp -d "${TMPDIR:-/tmp}/ergo-test-agree-selftest.XXXXXX")
	trap 'rm -rf "$st_dir"' EXIT INT TERM
	mkdir -p "$st_dir/work"

	check() {
		ck_label=$1; ck_wrc=$2; ck_pat=$3; ck_src=$4; ck_hrc=$5
		set +e
		ck_out=$(compare_pkg stub "$st_dir/stage0.out" "$st_dir/selfhost.out" "$ck_src" "$ck_hrc" "$st_dir/work")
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
	check "(v) both-stopped" 1 '^DIFF stub -: stage0 124, selfhost 124' 124 124 || return 1
	check "(v) one-stopped" 1 '^DIFF stub -: stage0 124, selfhost 0' 124 0 || return 1

	# (vi) run_timed returning nonzero must not kill the sweep: the
	# caller captures the code and the comparison still runs.
	printf '#!/bin/sh\nexit 2\n' >"$st_dir/stub.sh"
	chmod +x "$st_dir/stub.sh"
	set +e
	run_timed "$st_dir/timed.out" "$st_dir/stub.sh"
	st_trc=$?
	set -e
	if [ "$st_trc" -ne 2 ]; then
		printf 'self-test (vi) failed: run_timed rc=%s, want 2\n' "$st_trc" >&2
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

root=$(pwd)
ergo="$root/bin/ergo"
[ -x "$ergo" ] || { printf 'test-agree: missing %s\n' "$ergo" >&2; exit 2; }
[ -d "$root/std" ] || { printf 'test-agree: missing %s/std\n' "$root" >&2; exit 2; }

out=$(mktemp -d "${TMPDIR:-/tmp}/ergo-test-agree.XXXXXX")
trap 'rm -rf "$out"' EXIT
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
	set +e
	run_timed "$out/work/stage0.out" "$ergo" test --fresh "$pkg"
	src=$?
	ERGO_STD="$root/std"
	export ERGO_STD
	run_timed "$out/work/selfhost.out" "$self_ergo" test "$pkg"
	hrc=$?
	set -e
	if ! compare_pkg "$pkg" "$out/work/stage0.out" "$out/work/selfhost.out" "$src" "$hrc" "$out/work"; then
		fail=1
	fi
done <"$pkg_list"

printf 'test-agree done: %s\n' "$(if [ "$fail" -eq 0 ]; then echo holds; else echo DIFFS; fi)"
exit "$fail"
