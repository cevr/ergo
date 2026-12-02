#!/bin/sh
# nb2laws.sh OUT [PKG...]: runs the repository's own top-level laws as a
# Go-free oracle for compiler/nb2. Builds compiler/nb2/cmd/nb2 with the
# tree's bin/ergo, then runs "nb2 laws" on the named packages, printing
# FOUND lines on any disagree, refusals by cause, and
# "laws holds H refused R disagree D of N". Exits 1 only on disagree.
# With no PKG arguments, runs the clean fast oracle set (compiler/syntax,
# compiler/check/facts, and the std packages unaffected by open CORE
# fromcheck bugs in found.md); pass ./std/... explicitly to sweep all std.
# Run from the repository root.
set -eu
out=${1:?usage: nb2laws.sh OUT [PKG...]}
shift
case "$out" in
  /*) ;;
  *) out="$(pwd)/$out" ;;
esac
root=$(pwd)
mkdir -p "$out/bin"
(cd compiler && "$root/bin/ergo" build -o "$out/nb2" ./nb2/cmd/nb2)
if [ "$#" -eq 0 ]; then
	# std/strings excluded from the default light set while CALL/E3's
	# MutArgs native call-ABI gap in compiler/nb2/emit/call.ergo is open
	# (3 native FOUNDs in found.md; interp holds cleanly after Landing 349).
	set -- ./compiler/syntax ./compiler/check/facts \
		./std/api ./std/bits ./std/cmp ./std/color ./std/core \
		./std/graph ./std/json ./std/math ./std/semver \
		./std/tasks ./std/time ./std/utf8
fi
"$out/nb2" laws -std "$root/std" -native-dir "$out/bin" "$@"
