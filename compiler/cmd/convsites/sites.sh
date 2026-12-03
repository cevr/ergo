#!/bin/sh
# sites.sh OUT: run in the repository root. Builds convsites and prints
# every integer conversion the checker left unproven (Narrows, Proof none)
# in compiler/, modules/ and examples/ to OUT, one tab-separated row each:
# file, line, column, operand type, target type, proof, package, source.
set -u
out=$1
tool=${TMPDIR:-/tmp}/convsites.bin
go build -o bin/ergo ./cmd/ergo || exit 1
bin/ergo build -o "$tool" ./compiler/cmd/convsites >/dev/null 2>&1 || { echo "convsites: build failed" >&2; exit 1; }
: > "$out"
"$tool" -unproven ./compiler/... >> "$out"
for top in modules examples; do
  for d in $top/*/; do
    pkgs=$(find "$d" -name '*.ergo' -not -path '*/testdata/*' | xargs -r -n1 dirname | sort -u | sed 's|^|./|')
    [ -n "$pkgs" ] || continue
    echo "# group $d" >> "$out"
    "$tool" -unproven $pkgs >> "$out" 2>&1 || echo "# error $d exit $?" >> "$out"
  done
done
