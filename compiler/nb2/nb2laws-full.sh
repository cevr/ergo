#!/bin/sh
# nb2laws-full.sh OUT [PKG...]: runs the repository's top-level laws across
# all of std/... and compiler/... as a Go-free oracle for compiler/nb2.
# Designed for the MacBook (or full sweeps on Linux): builds compiler/nb2/cmd/nb2
# once with the tree's bin/ergo, runs ./std/... plus all ./compiler/<dir>/...
# subtrees in bounded-memory batches (15 subtrees per batch) so peak RSS stays
# modest, and prints aggregated FOUND lines, refusals by cause, combined
# "laws holds H refused R disagree D of N", native counts, scoreboard, and
# wall-clock elapsed time. Exits 1 on any disagree or load error.
# Run from the repository root.
set -eu
out=${1:?usage: nb2laws-full.sh OUT [PKG...]}
shift
case "$out" in
  /*) ;;
  *) out="$(pwd)/$out" ;;
esac
root=$(pwd)
mkdir -p "$out/bin" "$out/batches"
t0=$(date +%s)
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)

run_batch() {
	name=$1
	shift
	bt0=$(date +%s)
	log="$out/batches/$name.out"
	rc=0
	"$out/nb2" laws -std "$root/std" -native-dir "$out/bin" "$@" >"$log" 2>&1 || rc=$?
	bt1=$(date +%s)
	belapsed=$((bt1 - bt0))
	summary=$(grep '^laws holds ' "$log" | tail -n 1 || true)
	if [ -z "$summary" ]; then
		echo "batch $name: FAILED (exit $rc, ${belapsed}s)" >&2
		cat "$log" >&2
		return 2
	fi
	nsummary=$(grep '^native laws holds ' "$log" | tail -n 1 || true)
	echo "batch $name (${belapsed}s): $summary | $nsummary" >&2
	if [ "$rc" -ne 0 ]; then
		return 1
	fi
	return 0
}

rm -f "$out/batches/"*.out
any_disagree=0
any_error=0

if [ "$#" -gt 0 ]; then
	rc=0
	run_batch custom "$@" || rc=$?
	if [ "$rc" -eq 1 ]; then any_disagree=1; fi
	if [ "$rc" -gt 1 ]; then any_error=1; fi
else
	rc=0
	run_batch std ./std/... || rc=$?
	if [ "$rc" -eq 1 ]; then any_disagree=1; fi
	if [ "$rc" -gt 1 ]; then any_error=1; fi

	batch_idx=0
	count=0
	set --
	for d in compiler/*; do
		[ -d "$d" ] || continue
		has_ergo=$(find "$d" -name '*.ergo' -not -path '*/testdata/*' -print 2>/dev/null | head -n 1)
		[ -n "$has_ergo" ] || continue
		set -- "$@" "./$d/..."
		count=$((count + 1))
		if [ "$count" -ge 15 ]; then
			batch_idx=$((batch_idx + 1))
			rc=0
			run_batch "compiler-$batch_idx" "$@" || rc=$?
			if [ "$rc" -eq 1 ]; then any_disagree=1; fi
			if [ "$rc" -gt 1 ]; then any_error=1; fi
			set --
			count=0
		fi
	done
	if [ "$count" -gt 0 ]; then
		batch_idx=$((batch_idx + 1))
		rc=0
		run_batch "compiler-$batch_idx" "$@" || rc=$?
		if [ "$rc" -eq 1 ]; then any_disagree=1; fi
		if [ "$rc" -gt 1 ]; then any_error=1; fi
	fi
fi

t1=$(date +%s)
elapsed=$((t1 - t0))

# Aggregate FOUND lines, refusal causes, and totals across all batches.
grep -h '^FOUND ' "$out/batches/"*.out 2>/dev/null || true

TAB=$(printf '\t')
awk -F "$TAB" '
/^refused\t/ {
	c = $3
	for (i = 4; i <= NF; i++) c = c "\t" $i
	rc[c] += $2
}
END {
	for (c in rc) printf "refused\t%d\t%s\n", rc[c], c
}
' "$out/batches/"*.out | sort -t "$TAB" -k2,2nr -k3,3

awk -F "$TAB" '
/^native\trefused\t/ {
	c = $4
	for (i = 5; i <= NF; i++) c = c "\t" $i
	nc[c] += $3
}
END {
	for (c in nc) printf "native\trefused\t%d\t%s\n", nc[c], c
}
' "$out/batches/"*.out | sort -t "$TAB" -k3,3nr -k4,4

awk -v elapsed="$elapsed" '
/^laws holds / { h += $3; r += $5; d += $7; n += $9 }
/^native laws holds / { nh += $4; nr += $6; nd += $8; nn += $10 }
END {
	printf "laws holds %d refused %d disagree %d of %d\n", h, r, d, n
	printf "native laws holds %d refused %d disagree %d of %d\n", nh, nr, nd, nn
	printf "scoreboard: holds %d of %d (interp), %d of %d (native) in %ds\n", h, n, nh, nn, elapsed
}
' "$out/batches/"*.out

if [ "$any_error" -ne 0 ] || [ "$any_disagree" -ne 0 ]; then
	exit 1
fi
