#!/bin/sh
# CodeConformsToModel: for seeds 1..N, the node binary runs the seed's
# schedule on the memory store (fleet trace SEED) and ergo conform decides
# whether the trace is a behaviour of models/fleet's machine Design, its
# always laws checked on every state that explains it. A failing seed
# prints the seed, the trace's path and the replay command.
#
# Why the CLI and not a law: models/fleet is a model folder with no
# module, so no package of modules/fleet can import its machine.
#
#   sh examples/fleet/testdata/conform.sh FLEET ERGO N [OUTDIR]
#
# FLEET is the built node binary (ergo build -o FLEET ./examples/fleet/cmd/fleet,
# from examples/fleet), ERGO the checkout's ergo; run it from the
# repository's root.
set -u
node=$1
ergo=$2
n=$3
out=${4:-${TMPDIR:-/tmp}/fleet-conform}
mkdir -p "$out"
bad=0
seed=1
taken=""
while [ "$seed" -le "$n" ]; do
	trace="$out/seed-$seed.jsonl"
	"$node" trace "$seed" >"$trace" || { echo "seed $seed: fleet trace exited $?"; bad=1; }
	if ! report=$("$ergo" conform models/fleet --machine Design --trace "$trace" 2>&1); then
		echo "seed $seed: does not conform: $trace"
		echo "$report" | head -5
		echo "replay: $fleet trace $seed >$trace && $ergo conform models/fleet --machine Design --trace $trace"
		bad=1
	fi
	taken="$taken
$(echo "$report" | sed -n 's/^  signals never taken: //p')"
	seed=$((seed + 1))
done
echo "seeds 1..$n: $( [ $bad -eq 0 ] && echo conform || echo 'some do not conform')"
echo "signals never taken, per seed, counted:"
echo "$taken" | tr ',' '\n' | sed 's/^ *//' | grep -v '^$' | sort | uniq -c
exit $bad
