#!/bin/sh
# CodeConformsToModel: for seeds 1..N, the node binary runs the seed's
# schedules on the memory store and ergo conform decides whether each
# trace is a behaviour of its machine of models/fleet, its always laws
# checked on every state that explains it:
#   - fleet trace SEED: the ownership protocol (modules/fleet/owner),
#     against Design;
#   - fleet trace SEED route: the ingress (modules/fleet/route), against
#     RouteDesign;
#   - fleet trace SEED pool: the pool (modules/fleet/pool, on the memory
#     Runner), against PoolDesign.
# A failing seed prints the seed, the trace's path and the replay command.
#
# Why the CLI and not a law: models/fleet is a model folder with no
# module, so no package of modules/fleet can import its machines.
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
for machine in Design RouteDesign PoolDesign; do
	mode=""
	[ "$machine" = RouteDesign ] && mode=route
	[ "$machine" = PoolDesign ] && mode=pool
	seed=1
	taken=""
	while [ "$seed" -le "$n" ]; do
		trace="$out/$machine-seed-$seed.jsonl"
		"$node" trace "$seed" $mode >"$trace" || { echo "$machine seed $seed: fleet trace exited $?"; bad=1; }
		if ! report=$("$ergo" conform models/fleet --machine "$machine" --trace "$trace" 2>&1); then
			echo "$machine seed $seed: does not conform: $trace"
			echo "$report" | head -5
			echo "replay: $node trace $seed $mode >$trace && $ergo conform models/fleet --machine $machine --trace $trace"
			bad=1
		fi
		taken="$taken
$(echo "$report" | sed -n 's/^  signals never taken: //p')"
		seed=$((seed + 1))
	done
	echo "$machine seeds 1..$n: $( [ $bad -eq 0 ] && echo conform || echo 'some do not conform')"
	echo "$machine signals never taken, per seed, counted:"
	echo "$taken" | tr ',' '\n' | sed 's/^ *//' | grep -v '^$' | sort | uniq -c
done
exit $bad
