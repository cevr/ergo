#!/bin/sh
# nb2order.sh OUT [N]: checks that the oracle corpus is deterministic on the
# Go route. Builds the corpus as nb2agree.sh does (compiler/nb2/cmd/nb2
# corpus, then the Go route's one binary), runs every program of its
# manifest N times (default 10) and compares the observations: stdout, the
# first stderr line and the exit status. A program that prints something
# in Map iteration order (random per run on the Go route, insertion order
# in nb2) shows more than one. Prints "ORDER NAME: K outputs in N runs"
# for each such program, then "order: D of P programs vary in N runs";
# exit 1 when any varies. Too slow for a landing check: a step after one.
# Run from the repository root.
set -e
out=${1:?usage: nb2order.sh OUT [N]}
runs=${2:-10}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
list="$root/compiler/nb2/testdata/agree-programs.txt"
set --
while read -r spec; do
	case "$spec" in '' | '#'*) continue ;; esac
	set -- "$@" -pkg "${spec%%=*}=${spec#*=}"
done <"$list"
"$out/nb2" corpus -o "$out/corpus" -std "$root/std" "$@"
"$root/bin/ergo" build -o "$out/goroute.bin" "$out/corpus/goroute"
p=0; varies=0
while read -r name rest; do
	[ -n "$name" ] || continue
	p=$((p+1))
	: >"$out/seen"
	i=0
	while [ "$i" -lt "$runs" ]; do
		set +e
		"$out/goroute.bin" "$name" >"$out/stdout" 2>"$out/stderr"
		status=$?
		set -e
		{ echo "exit $status $(head -n 1 "$out/stderr")"; cat "$out/stdout"; } | cksum >>"$out/seen"
		i=$((i+1))
	done
	k=$(sort -u "$out/seen" | wc -l | tr -d ' ')
	if [ "$k" != 1 ]; then
		varies=$((varies+1))
		echo "ORDER $name: $k outputs in $runs runs"
	fi
done <"$out/corpus/manifest.txt"
echo "order: $varies of $p programs vary in $runs runs"
[ "$varies" = 0 ]
