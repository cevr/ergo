#!/bin/sh
# self_test_coverage.sh: the self-test of coverage.sh (the runner's coverage audit), run by "sh run.sh --self-test" in
# POSIX sh on a box without Go. It audits this checkout (every package placed once, the lists read), then a small
# fixture tree with one change each: an exclusion row without a tab, with an empty reason, with an empty package,
# twice, stale; a package in no place and in two; a nativert test rule no step names, and one under a red row; a
# malformed step, a repeated step name, no ergo task gate step; and a frozen row over a gate-covered package, which
# passes. The old Go tests TestPackageCoverage, TestExclusionsFormatAndConflicts, TestStepsParsing and
# TestNativertMakefileTestTargetsCovered (coverage_test.go) held these. Mutants it alone kills
# (testdata/mutants.json): vr-step-line-dropped, runner-drops-nativert-scope-step, vr-irspike-exclusion-dropped,
# vr-exclusion-line-dropped, vr-underscore-go-dir-exclusion-dropped, vr-exclusion-no-reason-accepted,
# vr-double-counted-accepted, vr-uncovered-package-accepted.
set -eu

here=$(cd "$(dirname "$0")" && pwd)
cov=$here/coverage.sh
repo=$(cd "$here/../.." && pwd)

root=$(mktemp -d "${TMPDIR:-/tmp}/self-test-coverage.XXXXXX")
trap 'rm -rf "$root"' EXIT HUP INT TERM

fail() {
	echo "self_test_coverage: $*" >&2
	exit 1
}

out=$(sh "$cov" "$repo") || fail "this checkout's coverage audit failed:
$out"

T=$root/tree
VR=$T/scripts/verify-runner
mkdir -p "$VR" "$T/pkg/a" "$T/sep" "$T/compiler/nativert"
echo 'module x' > "$T/go.mod"
echo 'package a' > "$T/pkg/a/a_test.go"
echo 'module sep' > "$T/sep/go.mod"
echo 'package sep' > "$T/sep/b_test.go"
printf 'test: test-x test-y\ntest-x: a.c\n\tcc a.c\ntest-y:\n\ttrue\n' > "$T/compiler/nativert/Makefile"
steps='# the list
task-gate 10 8G bin/ergo-self task gate --fresh
gate-full 10 8G ./scripts/gate.sh --full
nx 10 8G make -C compiler/nativert test-x test-y'
excl='# rows
sep	separate Go module (sep/go.mod)'

# audit STEPS EXCLUSIONS: run coverage.sh over the fixture with these lists; its output in got, its exit in rc.
got= rc=
audit() {
	printf '%s\n' "$1" > "$VR/steps.txt"
	printf '%s\n' "$2" > "$VR/exclusions.txt"
	rc=0
	got=$(sh "$cov" "$T") || rc=$?
}

# refused WHAT WANT STEPS EXCLUSIONS: the audit fails and says WANT.
refused() {
	audit "$3" "$4"
	[ "$rc" -eq 1 ] || fail "$1: exit $rc, want 1 (output: $got)"
	case "$got" in *"$2"*) ;; *) fail "$1: no '$2' in: $got" ;; esac
}

audit "$steps" "$excl"
[ "$rc" -eq 0 ] || fail "the fixture's own lists were refused (exit $rc): $got"

refused 'a row without a tab' 'want <package>' "$steps" "$excl
pkg/a needs macOS"
refused 'an empty reason' 'pkg/a has empty reason' "$steps" "$excl
pkg/a	 "
refused 'an empty package' 'empty package name' "$steps" "$excl
	a reason"
refused 'a package listed twice' 'sep repeats line' "$steps" "$excl
sep	again"
refused 'a stale row' "unknown or stale package 'nope/pkg'" "$steps" "$excl
nope/pkg	gone"
refused 'a package in no place' 'sep: accounted for in none' "$steps" '# none'
refused 'a package in two places' 'pkg/a: accounted for in 2 places' "$steps" "$excl
pkg/a	needs macOS"
refused 'a nativert rule no step names' "test-y is not a make target" "task-gate 10 8G bin/ergo-self task gate
nx 10 8G make -C compiler/nativert test-x" "$excl"
refused 'a nativert rule under a red row' 'carries' "task-gate 10 8G bin/ergo-self task gate
nx 10 8G make -C compiler/nativert test-x" "$excl
compiler/nativert:test-y	red at main: it fails"
refused 'a malformed step' 'want NAME TIMEOUT MEMORY COMMAND' "$steps
badline" "$excl"
refused 'a repeated step name' 'step nx repeats line' "$steps
nx 10 8G true" "$excl"
refused 'no ergo task gate step' 'no step runs ergo task gate' "gate-full 10 8G ./scripts/gate.sh --full
nx 10 8G make -C compiler/nativert test-x test-y" "$excl"

audit "$steps" "$excl
pkg/a	frozen: the gate runs it, not green"
[ "$rc" -eq 0 ] || fail "a frozen row over a gate-covered package was refused (exit $rc): $got"
