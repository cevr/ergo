#!/usr/bin/env bash
# Laws prototype (#125) end-to-end check: builds ef from this checkout and
# runs every law example on Go and JavaScript, comparing receipts across
# targets. Exits non-zero when an outcome differs from the expectation.
# Usage: examples/laws/run.sh [scratch-dir]
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
scratch=${1:-$(mktemp -d)}
mkdir -p "$scratch"
work="$scratch/laws-run"
rm -rf "$work"
mkdir -p "$work"
cp "$root"/examples/laws/*.ef "$work"/
(cd "$root" && go build -o "$scratch/ef" ./cmd/ef)
ef="$scratch/ef"
cd "$work"
fail=0

expect() { # file field-path expected
  local got
  got=$(jq -r "$2" "$1")
  if [[ "$got" != "$3" ]]; then
    echo "FAIL $1 $2: got $got, want $3"
    fail=1
  fi
}

run_both() { # source expected-exit
  local status=0
  "$ef" test --target both "$1" > "$1.out" 2> "$1.err" || status=$?
  if [[ "$status" -ne "$2" ]]; then
    echo "FAIL ef test --target both $1 exited $status, want $2"; cat "$1.err"; fail=1
  fi
  jq -c 'select(.lawComparison) | .lawComparison' "$1.out"
  # Every program must agree across targets, whatever its expected exit:
  # EF172 also exits 1, so the exit code alone cannot tell a refutation from
  # a disagreement.
  local agree
  agree=$(jq -r 'select(.lawComparison) | .lawComparison.agree' "$1.out")
  if [[ "$agree" != true ]]; then
    echo "FAIL $1: lawComparison.agree is $agree"; fail=1
  fi
  for target in go js; do
    echo "-- $1 on $target"
    jq -c '.laws[] | {id, status, cases, digest, counterexample, failure, justifier}' "dist/${1%.ef}.laws.$target.json"
  done
}

echo "== order.ef (lawful compare, one trusted law)"
run_both order.ef 0
expect dist/order.laws.go.json '[.laws[].status] | join(",")' 'tested,tested,tested,tested,tested,tested,trusted,tested'

echo "== order-broken.ef (broken compare)"
run_both order-broken.ef 1
expect dist/order-broken.laws.go.json '[.laws[].status] | join(",")' 'tested,refuted,refuted,refuted'
expect dist/order-broken.laws.js.json '.laws[1].counterexample' 'a = User { age: -1, name: "" }, b = User { age: 0, name: "" }'
expect dist/order-broken.laws.js.json '.laws[2].counterexample' 'a = User { age: 0, name: "" }, b = User { age: -1, name: "" }, c = User { age: -2, name: "" }'
expect dist/order-broken.laws.js.json '.laws[3].counterexample' 'a = User { age: 9223372036854775807, name: "" }, b = User { age: 0, name: "" }'
jq -r 'select(.stderr) | .stderr' order-broken.ef.out | grep -a '^EF170' | sort -u

echo "== codec.ef (lossless and lossy JSON codecs)"
run_both codec.ef 1
expect dist/codec.laws.go.json '[.laws[].status] | join(",")' 'tested,refuted'
expect dist/codec.laws.go.json '.laws[1].counterexample' 'value = Profile { active: false, name: "", score: -1 }'

echo "== build reads the receipt"
if "$ef" build order-broken.ef > build.out 2> build.err; then
  echo "FAIL ef build admitted refuted laws"; fail=1
else
  cat build.err
fi
"$ef" build order.ef > /dev/null
echo "ef build order.ef: admitted"
"$ef" run order.ef
"$ef" run --target js order.ef

echo "== root seed override (exploration: its own receipt, never gating)"
{ EFFRA_LAW_SEED=7 "$ef" test --target both order-broken.ef 2> /dev/null || true; } | jq -c 'select(.lawComparison) | .lawComparison | {rootSeed, gating, agree}'
expect dist/order-broken.laws.go.seed-7.json '.rootSeed' '7'
expect dist/order-broken.laws.go.json '.rootSeed' '0'

echo "== host boundary library (benchmarks/laws/ts/lib.mjs on wf10/spike-laws)"
"$ef" test --target both sorted.ef > /dev/null 2>&1
"$ef" build --target js sorted.ef
grep -a -c '__ef_export_' dist/sorted.mjs
grep -a 'SortedBy\|__ef_export_' dist/sorted.d.mts

echo "== review-1 probes (examples/laws/probes.sh)"
if ! "$root/examples/laws/probes.sh" "$ef" "$scratch"; then
  fail=1
fi

if [[ "$fail" -ne 0 ]]; then
  echo "laws run: FAILED"
  exit 1
fi
echo "laws run: ok"
