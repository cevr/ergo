#!/bin/sh
# conform.sh DRIVER ERGO: hold the native supervisor's traces to models/supervise, for what the Go route has
# no counterpart for: a crash during a restart (DRIVER --conform-sup, against Design, with --stutter, since a
# crash's State read logs nothing) and a supervisor that ends while children start (--conform-shut, against
# Shutdown). A run is deterministic for its seed; the lines it may log are the model's. ERGO is the ergo
# whose "verify conform" judges them.
set -u
driver=$1
ergo=$2
models=$(cd "$(dirname "$0")/../../../../models/supervise" && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
defects=0

judge() {
	mode=$1
	seed=$2
	shift 2
	"$driver" "$mode" "$seed" < /dev/null > "$dir/trace.jsonl" || {
		echo "actor-conform: $mode seed $seed: the player exited $?" >&2
		exit 1
	}
	"$ergo" verify conform "$models" "$@" --trace "$dir/trace.jsonl" > "$dir/verdict" 2>&1 || {
		echo "actor-conform: $mode seed $seed: not a behaviour of $2:" >&2
		cat "$dir/verdict" "$dir/trace.jsonl" >&2
		exit 1
	}
}

seed=1
while [ "$seed" -le SEEDS ]; do
	judge --conform-sup "$seed" --machine Design --stutter
	grep -q '"Fresh","args":{"ok":false}' "$dir/trace.jsonl" && defects=1
	judge --conform-shut "$seed" --machine Shutdown
	seed=$((seed + 1))
done
[ "$defects" -eq 1 ] || {
	echo "actor-conform: no trace has a crash during a restart" >&2
	exit 1
}
echo "actor-conform: every trace is a behaviour of its model"
