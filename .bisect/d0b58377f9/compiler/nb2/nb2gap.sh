#!/bin/sh
# nb2gap.sh OUT [-v] [NAME=CLOSURE.md]...: how much of the compiler's own
# closure nb2 lowers. Builds compiler/nb2/cmd/nb2 with the tree's bin/ergo,
# checks compiler/cmd/ergo as ergo check does, lowers every function of every
# package it loads, one at a time, and prints the refusals by cause and by
# owning lane (CORE, POLY, SEQ, CHECKER, MIR), for every loaded package and
# for each closure named (a table go run ./scripts/nb2closure writes, e.g.
# full=closure-full.md lean=closure-lean.md), then
# "NAME: packages P functions F lowered L refused R". Run from the repository
# root.
set -e
out=${1:?usage: nb2gap.sh OUT [-v] [NAME=CLOSURE.md]...}
shift
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
set --  $(for a in "$@"; do case "$a" in -v) echo -v ;; *) echo -closure "$a" ;; esac; done)
"$out/nb2" gap -std "$root/std" "$@" "$root/compiler" ./cmd/ergo ./cmd/ergo-nb2
