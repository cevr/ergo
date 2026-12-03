#!/bin/sh
# nb2ladder.sh OUT [NATIVE]: N8 FIRST-RUN, the bring-up ladder. Each of its
# six rungs is one oracle row. The Go-built ergo-nb2 (bin/ergo builds it) is
# the oracle, and the native ergo-nb2 runs the same input.
#
# A rung is equal when stdout, stderr and the exit code match the oracle's,
# and for a build when the bytes it writes match too. The rungs, in order:
#   1. usage;
#   2. check of a one-file package (examples/native-hello/hello);
#   3. build hello, bytes equal;
#   4. check compiler/syntax;
#   5. build itself: the oracle builds ./cmd/ergo-nb2 into stage 1, and
#      stage 1 builds stage 2, equal to stage 1;
#   6. stage 2 builds stage 3, bytes equal to stage 2.
# NATIVE defaults to stage 1.
#
# While stage 1 does not link, rungs 1 to 4 run the oracle twice. Such a row
# reads "oracle deterministic; native absent: <stage 1's first refusal>" and
# is never equal.
#
# Bounds: every run is bounded by ulimit -v (8 GiB; NB2_LADDER_KB overrides),
# which the kernel enforces. timeout (NB2_LADDER_TIMEOUT seconds, default
# 1800) only stops a hang, and names the rung.
#
# A run that dies with signal 11 is rerun once under ulimit -s unlimited to
# name the cause; the rung stays not equal.
#
# The header names the tier the oracle builds, read from the build path's
# source. The last line is the summary:
# "ladder: N of 6 rungs equal; first not equal: <rung>: <why>".
# Exit 1 when a rung differs or a native run fails; an absent native exits 0,
# since it is the gap still to close, never agreement. Run from the
# repository root.
set -u
out=${1:?usage: nb2ladder.sh OUT [NATIVE]}
native=${2:-}
root=$(pwd)
kb=${NB2_LADDER_KB:-8388608}
secs=${NB2_LADDER_TIMEOUT:-1800}
mkdir -p "$out"
out=$(cd "$out" && pwd)
(cd compiler && "$root/bin/ergo" build -o "$out/go-nb2" ./cmd/ergo-nb2) || exit 2
oracle="$out/go-nb2"
if grep -q 'emit.LinkedRC(' compiler/nb2/backend/backend.ergo; then tier=counted; else tier=uncounted; fi
echo "ladder: oracle $oracle builds on the $tier tier"
status=0
equal=0
first=""

# bounded NAME DIR CMD...: CMD in DIR under the memory bound and the hang
# timeout, its stdout, stderr and exit in OUT/NAME.{stdout,stderr,exit}; on
# signal 11, rerun once under ulimit -s unlimited (OUT/NAME.stack).
bounded() {
	n=$1
	dir=$2
	shift 2
	(cd "$dir" && ulimit -v "$kb" && exec timeout "$secs" "$@") >"$out/$n.stdout" 2>"$out/$n.stderr"
	code=$?
	echo "$code" >"$out/$n.exit"
	if [ "$code" = 124 ]; then
		echo "hang: stopped after $secs s" >>"$out/$n.stderr"
	fi
	if [ "$code" = 139 ]; then
		(cd "$dir" && ulimit -v "$kb" && ulimit -s unlimited && exec timeout "$secs" "$@") >/dev/null 2>&1
		echo "signal 11; under ulimit -s unlimited: exit $?" >"$out/$n.stack"
	fi
	return "$code"
}

# verdict RUNG SAME WHY: record one rung.
verdict() {
	if [ "$2" = yes ]; then
		equal=$((equal + 1))
		echo "$1: equal"
		return
	fi
	echo "$1: $3"
	[ -n "$first" ] || first="$1: $3"
}

# side TAG BIN DIR ARGS...: one side of a rung; @BIN@ in ARGS is its output.
side() {
	tag=$1
	bin=$2
	dir=$3
	shift 3
	art="$out/$name.$tag.bin"
	set -- $(printf '%s\n' "$@" | sed "s|@BIN@|$art|")
	bounded "$name.$tag" "$dir" "$bin" "$@"
	for f in stdout stderr; do
		sed "s|$art|OUT|g" "$out/$name.$tag.$f" >"$out/$name.$tag.$f.norm"
	done
}

# same A B: the two sides of the rung agree (output, exit, bytes).
same() {
	for f in stdout.norm stderr.norm exit; do
		cmp -s "$out/$name.$1.$f" "$out/$name.$2.$f" || return 1
	done
	if [ -f "$out/$name.$1.bin" ] || [ -f "$out/$name.$2.bin" ]; then
		cmp -s "$out/$name.$1.bin" "$out/$name.$2.bin" || return 1
	fi
	return 0
}

# stage 1: the oracle builds ergo-nb2 natively.
note=""
if bounded stage1 "$root/compiler" "$oracle" build -o "$out/stage1" ./cmd/ergo-nb2; then
	native=${native:-$out/stage1}
else
	note="native absent: $(cat "$out/stage1.stderr" "$out/stage1.stdout" | grep . | head -1)"
fi

# rung NAME DIR ARGS...
rung() {
	name=$1
	dir=$2
	shift 2
	side oracle "$oracle" "$dir" "$@"
	if [ -z "$native" ]; then
		side again "$oracle" "$dir" "$@"
		if same oracle again; then
			verdict "$name" no "oracle deterministic; $note"
		else
			verdict "$name" no "oracle nondeterministic; $note"
			status=1
		fi
		return
	fi
	side native "$native" "$dir" "$@"
	if same oracle native; then
		verdict "$name" yes ""
	else
		why="differs"
		[ -f "$out/$name.native.stack" ] && why="differs ($(cat "$out/$name.native.stack"))"
		verdict "$name" no "$why"
		status=1
	fi
}

rung usage "$root"
rung check-one-file "$root/examples/native-hello" check ./hello
rung build-hello "$root/examples/native-hello" build -o @BIN@ ./hello
rung check-syntax "$root/compiler" check ./syntax

if [ -z "$native" ]; then
	verdict build-itself no "$note"
	verdict stage3 no "$note"
else
	if bounded stage2 "$root/compiler" "$native" build -o "$out/stage2" ./cmd/ergo-nb2; then
		if [ -f "$out/stage1" ] && cmp -s "$out/stage1" "$out/stage2"; then
			verdict build-itself yes ""
		else
			verdict build-itself no "stage 2 differs from stage 1"
			status=1
		fi
	else
		verdict build-itself no "stage 2 refused: $(head -1 "$out/stage2.stderr")"
		status=1
	fi
	if [ -f "$out/stage2" ] && bounded stage3 "$root/compiler" "$out/stage2" build -o "$out/stage3" ./cmd/ergo-nb2; then
		if cmp -s "$out/stage2" "$out/stage3"; then
			verdict stage3 yes ""
		else
			verdict stage3 no "stage 3 differs from stage 2"
			status=1
		fi
	else
		verdict stage3 no "stage 3 not built"
		status=1
	fi
fi
echo "ladder: $equal of 6 rungs equal; first not equal: ${first:-none}"
exit $status
