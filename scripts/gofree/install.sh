# install.sh [OUT]: build an install prefix for Go-free runs.
#
# OUT (or $OUT or $PREFIX, default build/gofree-prefix under the repository
# root) receives bin/ergo, built by ${ERGO:-bin/ergo} from
# compiler/cmd/ergo in compiler/, and share/ergo/std copied from std/ with
# std/gostd removed: the Go-backed part of the standard library is
# intentionally not installed, so a Go-free run cannot reach it. The result
# matches stdroot.Installed's first search path (<exe dir>/../share/ergo/std),
# so <prefix>/bin/ergo finds its std with no environment variable set.
# Run from the repository root.
set -eu

root=$(cd "$(dirname -- "$0")/../.." && pwd -P)
out=${1:-${OUT:-${PREFIX:-$root/build/gofree-prefix}}}
case $out in
/*) ;;
*) out=$(pwd)/$out ;;
esac
ergo=${ERGO:-bin/ergo}
case $ergo in
/*) ;;
*/*) ergo=$root/$ergo ;;
esac

mkdir -p "$out/bin" "$out/share/ergo/std"
(cd "$root/compiler" && "$ergo" build -o "$out/bin/ergo" ./cmd/ergo)
cp -R "$root/std/." "$out/share/ergo/std/"
rm -rf "$out/share/ergo/std/gostd"
chmod +x "$out/bin/ergo"
printf 'installed %s\n' "$out/bin/ergo"
