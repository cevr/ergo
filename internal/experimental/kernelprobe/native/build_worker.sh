#!/bin/sh
# build_worker.sh OUT: builds OUT/atlas-kernel, the kernel worker (one Luau VM
# per process speaking line-delimited JSON frames), from this checkout.
# LUAU_SRC names a Luau checkout at the pin; another script fetches it.
# Steps: the Luau VM and compiler and this folder's shim (luau_c.cpp) into
# OUT/libluau_c.a and OUT/libluau_c.so; the Ergo worker
# (examples/atlas/cmd/atlas-kernel) emitted as readable Go into OUT/go by ergo
# build --go-text; that module linked with cgo against OUT/libluau_c.a,
# statically. ergo build links with CGO_ENABLED=0 only
# (internal/stage0/build/action.go), so the binary it links itself holds the
# no-VM stub of kernel/luauvm/shim (OUT/atlas-kernel.nocgo, unused), and the last
# step is a cgo go build of the Go text it emitted.
set -eu
OUT="${1:?usage: build_worker.sh OUT}"
: "${LUAU_SRC:?LUAU_SRC names a Luau checkout}"
NATIVE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$NATIVE/../../../.." && pwd)"
JOBS="${GOMAXPROCS:-6}"
mkdir -p "$OUT/obj"
OUT="$(cd "$OUT" && pwd)"

INC=""
for d in Common Ast Bytecode Compiler VM; do INC="$INC -I$LUAU_SRC/$d/include"; done
export INC LUAU_SRC OUT

echo "==> luau $(git -C "$LUAU_SRC" rev-parse HEAD 2>/dev/null || echo unknown)"
for d in Common Ast Bytecode Compiler VM; do
  for f in "$LUAU_SRC/$d"/src/*.cpp; do [ -f "$f" ] && echo "$d $f"; done
done | xargs -P "$JOBS" -n 2 sh -c '
  o="$OUT/obj/$0_$(basename "$1").o"
  if [ ! -f "$o" ] || [ "$1" -nt "$o" ]; then
    g++ -O2 -DNDEBUG -fno-math-errno -fPIC -std=c++17 $INC -I"$LUAU_SRC/$0/src" -c "$1" -o "$o"
  fi'
g++ -O2 -DNDEBUG -fPIC -std=c++17 -Wall -I"$NATIVE/include" $INC -c "$NATIVE/luau_c/luau_c.cpp" -o "$OUT/luau_c.o"
rm -f "$OUT/libluau_c.a"
ar rcs "$OUT/libluau_c.a" "$OUT/luau_c.o" "$OUT"/obj/*.o
g++ -shared -O2 -o "$OUT/libluau_c.so" "$OUT/luau_c.o" "$OUT"/obj/*.o -lm -lpthread

ERGO="$ROOT/bin/ergo"
if [ ! -x "$ERGO" ]; then
  (cd "$ROOT" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o "$OUT/ergo" ./cmd/ergo)
  ERGO="$OUT/ergo"
fi
echo "==> ergo build --go-text $OUT/go"
rm -rf "$OUT/go"
cd "$ROOT/examples/atlas"
"$ERGO" build --go-text "$OUT/go" ./cmd/atlas-kernel -o "$OUT/atlas-kernel.nocgo" > "$OUT/ergo-build.log" 2>&1 || { tail -n 40 "$OUT/ergo-build.log"; exit 1; }
echo "==> go build with cgo in $OUT/go"
# Go's build cache keys a cgo link on the text of CGO_LDFLAGS, not on the
# archive's bytes: the archive is linked under a name of its digest, so a
# changed VM or shim is never linked from the cache.
SUM="$(sha256sum "$OUT/libluau_c.a" | cut -c1-16)"
rm -f "$OUT"/luau-*.a
cp "$OUT/libluau_c.a" "$OUT/luau-$SUM.a"
cd "$OUT/go"
GOWORK=off GOFLAGS= CGO_ENABLED=1 CGO_LDFLAGS="$OUT/luau-$SUM.a -lstdc++ -lm" \
  go build -trimpath -buildvcs=false -ldflags '-s -w -linkmode external -extldflags -static' -o "$OUT/atlas-kernel" .
ls -l "$OUT/atlas-kernel"
