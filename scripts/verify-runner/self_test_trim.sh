#!/bin/sh
# self_test_trim.sh: the self-test of "sh run.sh trim", run by TestSelfTests (main_test.go) in POSIX sh on a box
# without Go or the Go test binary. The four subcases are those of the old Go test TestTrimBoundsTheRunnersCaches:
# every child of tmp/ goes (a read-only tree too) while a gocache under its cap stays, a gocache over its cap is
# cleaned, nothing goes while another live runner holds runner.lock, and a home that is not an absolute path below
# / is refused. Mutants it alone kills (testdata/mutants.json): vr-trim-tmp-kept, vr-trim-readonly-kept,
# vr-trim-cap-ignored, vr-trim-lock-ignored, vr-trim-home-guard-dropped.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
run_sh=$here/run.sh

unset ERGO_VERIFY_HOME ERGO_VERIFY_GOCACHE_MAX_KB ERGO_VERIFY_ORIGIN

root=$(mktemp -d "${TMPDIR:-/tmp}/self-test-trim.XXXXXX")
cleanup() {
	chmod -R u+w "$root" 2>/dev/null || :
	rm -rf "$root"
}
trap cleanup EXIT HUP INT TERM

fail() {
	echo "self_test_trim: $*" >&2
	exit 1
}

# home ROOT sets home_dir to a runner home with a test's leftovers in tmp/ (one of them read-only) and a
# 64 KiB cache entry.
home_dir=
home() {
	home_dir=$1/verify
	for f in tmp/TestX123/001/f tmp/go-build9/b001/a.o tmp/ro/mod/f gocache/00/entry-d; do
		mkdir -p "$home_dir/$(dirname "$f")"
		dd if=/dev/zero of="$home_dir/$f" bs=65536 count=1 2>/dev/null
	done
	chmod 555 "$home_dir/tmp/ro/mod"
}

# trim DIR HOME CAPKB runs "sh run.sh trim" in DIR with the runner's home and gocache cap as given.
trim() {
	( cd "$1" && env ERGO_VERIFY_HOME="$2" ERGO_VERIFY_GOCACHE_MAX_KB="$3" sh "$run_sh" trim )
}

# count DIR prints how many children DIR has.
count() {
	[ -d "$1" ] || fail "$1: missing"
	ls -A "$1" | wc -l | tr -d ' '
}

cached() {
	[ -e "$1/gocache/00/entry-d" ]
}

# 1. tmp emptied, cache under its cap kept.
r=$root/under
mkdir -p "$r"
home "$r"
if ! out=$(trim "$r" "$home_dir" 1073741824 2>&1); then fail "trim: $out"; fi
[ "$(count "$home_dir/tmp")" -eq 0 ] || fail "tmp/ keeps $(ls -A "$home_dir/tmp" | tr '\n' ' ') after trim"
cached "$home_dir" || fail "a gocache under its cap lost its entry"

# 2. cache over its cap cleaned.
r=$root/over
mkdir -p "$r"
home "$r"
if ! out=$(trim "$r" "$home_dir" 1 2>&1); then fail "trim: $out"; fi
cached "$home_dir" && fail "a gocache over its 1 KB cap kept its entry"

# 3. another runner holds the lock: this script is alive and is not the shell that trims.
r=$root/lock
mkdir -p "$r"
home "$r"
mkdir -p "$home_dir/runner.lock"
printf '%s\n' "$$" > "$home_dir/runner.lock/pid"
if ! out=$(trim "$r" "$home_dir" 1 2>&1); then fail "trim: $out"; fi
[ "$(count "$home_dir/tmp")" -eq 3 ] || fail "tmp/ keeps $(ls -A "$home_dir/tmp" | tr '\n' ' ') while another runner holds the lock, want its 3 children"
cached "$home_dir" || fail "the gocache was cleaned while another runner holds the lock"

# 4. relative home refused.
r=$root/relative
mkdir -p "$r"
home "$r"
if out=$(trim "$r" verify 1 2>&1); then fail "trim with home \"verify\" exited 0: $out"; fi
[ "$(count "$r/verify/tmp")" -eq 3 ] || fail "a refused trim left tmp/ with $(ls -A "$r/verify/tmp" | tr '\n' ' '), want its 3 children"
cached "$r/verify" || fail "a refused trim cleaned the gocache"

exit 0
