#!/usr/bin/env bash
# The base64 floor (wf10 STD-BASE64-ERGO): std/base64's Encode and Decode
# of 1 MiB against Go's encoding/base64 as a Go caller with a string calls
# it (EncodeToString of the string's bytes; DecodeString made a string),
# counted in user-space instructions per MiB by scripts/stdcount (its cases
# "base64/Encode (1 MiB)" and "base64/Decode (1 MiB)").
#
#   bash scripts/stdcount/base64.sh [ROUNDS]
#
# ROUNDS defaults to 5 (the median is printed). ERGO=<path> uses an ergo
# binary built from this checkout; else the script builds one. Every
# program stdcount builds and runs, runs in a memory-bounded scope
# (MemoryMax=2G, no swap); the tool builds in one of 8G. Exits 1 when either Ergo count is above Go's:
# std is held to Go's library as its floor (owner: slower is a bug).
# Needs Linux, perf events (kernel.perf_event_paranoid 2 or lower) and a
# systemd user session.
set -u
repo=$(cd "$(dirname "$0")/../.." && pwd) || exit 2
cd "$repo" || exit 2
rounds=${1:-5}
scratch=$(mktemp -d "${TMPDIR:-/tmp}/b64count.XXXXXX") || exit 2
trap 'rm -rf "$scratch"' EXIT
bounded() {
  systemd-run --user --scope -q -p MemoryMax=2G -p MemorySwapMax=0 -- nice -n 19 "$@"
}
# The two tool builds get a larger bound: the compiler's build is not a
# program under count.
building() {
  systemd-run --user --scope -q -p MemoryMax=8G -p MemorySwapMax=0 -- nice -n 19 "$@"
}
ergo=${ERGO:-}
if [ -z "$ergo" ]; then
  ergo="$scratch/ergo"
  building go build -o "$ergo" ./cmd/ergo || exit 1
fi
case "$ergo" in /*) ;; *) ergo="$repo/$ergo" ;; esac
building go build -o "$scratch/stdcount" ./scripts/stdcount || exit 1
bounded env GOMAXPROCS=2 "$scratch/stdcount" -ergo "$ergo" -scratch "$scratch/run" \
  -only '^base64/(Encode|Decode) \(1 MiB\)$' -rounds "$rounds" -out "$scratch/receipt.md" || exit 1
awk -F'|' 'NF > 10 && /^\| `base64` \| (Encode|Decode) \(1 MiB\)/ {
  gsub(/ /, "", $5); gsub(/ /, "", $6); gsub(/^ +| +$/, "", $3)
  e = $5 + 0; g = $6 + 0
  printf "%s: ergo %d, go %d instructions:u per MiB (%.2fx)\n", $3, e, g, e / g
  n++
  if (e > g) bad++
}
END {
  if (n != 2) { print "base64 floor: expected 2 rows in the receipt, found " n; exit 2 }
  if (bad) { print "base64 floor: RED, Ergo does more work than Go"; exit 1 }
  print "base64 floor: green"
}' "$scratch/receipt.md"
