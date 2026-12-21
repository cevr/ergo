#!/bin/sh
# build_worker.sh OUT: builds OUT/atlas-kernel, the kernel worker (one Luau VM
# per process speaking line-delimited JSON frames), from this checkout, on the
# native route. LUAU_SRC names a Luau checkout at the pin (luau.pin);
# build_luau.sh fetches one.
# Steps: the Luau VM and compiler and this folder's ABI (luau_c/luau_c.cpp)
# into OUT/libluau_c.a and OUT/libluau_c.so; then the Ergo worker
# (examples/atlas/cmd/atlas-kernel) built by bin/ergo-self (ERGO_SELF names
# another), which declares the ABI as extern c (modules/atlas/kernel/luauvm,
# abi.ergo) and names libluau_c.so in its DT_NEEDED (examples/atlas/ergo.mod:
# link c luau shared libluau_c.so). The executable carries no rpath: start it
# with OUT on LD_LIBRARY_PATH, or install libluau_c.so in a folder the loader
# searches; without it the loader refuses to start the worker.
set -eu
OUT="${1:?usage: build_worker.sh OUT}"
: "${LUAU_SRC:?LUAU_SRC names a Luau checkout}"
NATIVE="$(cd "$(dirname "$0")" && pwd)"
ROOT="$(cd "$NATIVE/../../../../.." && pwd)"
JOBS="${GOMAXPROCS:-6}"
CXX="${CXX:-c++}"
case "$(uname -s)" in
  Darwin) SHARED=libluau_c.dylib; SHAREDFLAG=-dynamiclib ;;
  *) SHARED=libluau_c.so; SHAREDFLAG=-shared ;;
esac
mkdir -p "$OUT/obj"
OUT="$(cd "$OUT" && pwd)"

INC=""
for d in Common Ast Bytecode Compiler VM; do INC="$INC -I$LUAU_SRC/$d/include"; done
export INC LUAU_SRC OUT CXX

echo "==> luau $(git -C "$LUAU_SRC" rev-parse HEAD 2>/dev/null || echo unknown)"
for d in Common Ast Bytecode Compiler VM; do
  for f in "$LUAU_SRC/$d"/src/*.cpp; do [ -f "$f" ] && echo "$d $f"; done
done | xargs -P "$JOBS" -n 2 sh -c '
  o="$OUT/obj/$0_$(basename "$1").o"
  if [ ! -f "$o" ] || [ "$1" -nt "$o" ]; then
    $CXX -O2 -DNDEBUG -fno-math-errno -fPIC -std=c++17 $INC -I"$LUAU_SRC/$0/src" -c "$1" -o "$o"
  fi'
"$CXX" -O2 -DNDEBUG -fPIC -std=c++17 -Wall -I"$NATIVE/include" $INC -I"$LUAU_SRC/VM/src" -c "$NATIVE/luau_c/luau_c.cpp" -o "$OUT/luau_c.o"
rm -f "$OUT/libluau_c.a"
ar rcs "$OUT/libluau_c.a" "$OUT/luau_c.o" "$OUT"/obj/*.o
"$CXX" $SHAREDFLAG -O2 -o "$OUT/$SHARED" "$OUT/luau_c.o" "$OUT"/obj/*.o -lm -lpthread

ERGO_SELF="${ERGO_SELF:-$ROOT/bin/ergo-self}"
if [ ! -x "$ERGO_SELF" ]; then
  (cd "$ROOT/compiler" && ../bin/ergo build -o "$OUT/ergo-self" ./cmd/ergo)
  ERGO_SELF="$OUT/ergo-self"
fi
echo "==> $ERGO_SELF build ./cmd/atlas-kernel"
cd "$ROOT/examples/atlas"
"$ERGO_SELF" build -o "$OUT/atlas-kernel" ./cmd/atlas-kernel > "$OUT/ergo-build.log" 2>&1 || { tail -n 40 "$OUT/ergo-build.log"; exit 1; }
ls -l "$OUT/atlas-kernel" "$OUT/$SHARED"
