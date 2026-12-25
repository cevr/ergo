#!/bin/sh
# Native builds whose functions have names. Ergo's Mach-O link keeps no function symbol, so OUT/ergo-named is the compiler
# from a scratch clone of its source with two changes: machoexec.ergo keeps local names in Linked.Syms, and emit/entry.ergo
# appends "\nPERFSYMS\n" and lines "ADDRESS NAME" to the image. The code is the same; a program's names go to NAME.map.
. "$(dirname "$0")/env.sh"
R=$SCRATCH/ergo; export ERGO_STD=$R/std ERGO_ROOT=$R ERGO_CACHE=$OUT/ecache2 GOMAXPROCS=4; mkdir -p "$ERGO_CACHE"
one() { cd "$2" || exit; "$OUT/ergo-named" build -o "$OUT/$1.named" "$3" > "$OUT/$1.named.log" 2>&1; s=$?
  [ $s = 0 ] && LC_ALL=C sed -n '/^PERFSYMS$/,$p' "$OUT/$1.named" | sed 1d | sort -n > "$OUT/$1.map"; echo "$1.named $s $(wc -l < "$OUT/$1.map")"; }
if [ $# = 3 ]; then one "$@"; else one reclaim "$SCRATCH/src/reclaim" ./cmd/reclaim; one linear-parity "$SCRATCH/src/linear/ergo" ./cmd/linear-parity; fi
