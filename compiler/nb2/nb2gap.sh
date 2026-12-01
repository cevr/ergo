#!/bin/sh
# nb2gap.sh OUT [-v]: how much of the compiler's own closure nb2 lowers. Builds
# compiler/nb2/cmd/nb2 with the tree's bin/ergo, checks compiler/cmd/ergo as
# ergo check does, lowers every function of every package it loads, one at a
# time, and prints each refusal family's count, then "packages P functions F
# lowered L refused R". Run from the repository root.
set -e
out=${1:?usage: nb2gap.sh OUT [-v]}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
if [ "$2" = -v ]; then
	"$out/nb2" gap -v "$root/compiler" ./cmd/ergo
else
	"$out/nb2" gap "$root/compiler" ./cmd/ergo
fi
