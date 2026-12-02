#!/bin/sh
# nb2stage.sh OUT: B*. Runs compiler/nb2/cmd/nb2stage (a small program
# checked in memory and built by compiler/nb2/backend's Direct provider) on
# the Go route and in the nb2 interpreter (nb2 stage), prints both lines, then "B* equal", "B* differs" or "B* refused:
# WHY". Exit 0 on equal or refused (a refusal is never agreement: it is the
# gap still to close), 1 when they differ. Run from the repository root.
set -e
out=${1:?usage: nb2stage.sh OUT}
root=$(pwd)
mkdir -p "$out"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
gol=$(cd compiler && "$root/bin/ergo" run ./nb2/cmd/nb2stage)
set +e
nbl=$("$out/nb2" stage "$root/compiler" "$root/std" ./nb2/cmd/nb2stage compiler/nb2/cmd/nb2stage 2>&1)
set -e
echo "go:     $gol"
echo "interp: $nbl"
case "$nbl" in
*refused*) echo "B* refused: $nbl" ;;
"$gol") echo "B* equal" ;;
*) echo "B* differs"; exit 1 ;;
esac
