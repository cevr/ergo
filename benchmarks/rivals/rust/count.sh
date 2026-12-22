#!/bin/sh
# count.sh: build the Ergo and Go forms of the std-count cases that have a
# Rust rival (scripts/stdcount), build the Rust rivals, and count the three
# in one run on this machine. Writes docs/receipts/rust-rivals.md.
#
#   sh benchmarks/rivals/rust/count.sh [ROUNDS] [MACHINE-NOTE]
#
# Run from the repository root, with bin/ergo built from this checkout,
# on Linux with kernel.perf_event_paranoid 2 or lower.
set -eu
rounds=${1:-5}
machine=${2:-}
repo=$(pwd)
scratch=$(mktemp -d /tmp/rust-rivals.XXXXXX)
# The regexp selects, in cases.go order: the four prelude Map cases, base64
# Encode (1 KiB), crc32, bits and cmp: c0 to c7 (runner/src/main.rs).
go run ./scripts/stdcount -ergo "$repo/bin/ergo" -scratch "$scratch" -check \
  -only '^(prelude/|base64/Encode \(1 KiB\)|crc32/|bits/|cmp/)'
(cd benchmarks/rivals/rust && cargo build --release --locked)
benchmarks/rivals/rust/target/release/rival-runner \
  -ergo "$scratch/bin/stdcount-ergo" -go "$scratch/bin/stdcount-go" \
  -rust "$repo/benchmarks/rivals/rust/target/release" \
  -rounds "$rounds" -repo "$repo" -machine "$machine" -out docs/receipts/rust-rivals.md
