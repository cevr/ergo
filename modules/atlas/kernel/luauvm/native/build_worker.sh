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
# link c luau shared libluau_c.so) as OUT/atlas-kernel.bin. The executable
# carries no rpath; OUT/atlas-kernel is a two-line script that puts OUT on
# the loader's path and execs it. Installed elsewhere, libluau_c.so goes in a
# folder the loader searches; without it the loader refuses to start the
# worker.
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
  # A checkout with no bin/ (the mutant runner's) seeds ergo and ergo-self
  # once per tree, in the user cache under a key of the tree's Git state
  # outside this folder, under a lock, one go compile at a time: every test
  # process building its own seed at once ran the box out of memory
  # (12-22: the kernel's OOM killer, four 4-6 GB compiles).
  SUM=sha256sum; command -v sha256sum > /dev/null 2>&1 || SUM="shasum -a 256"
  KEY=$( { git -C "$ROOT" rev-parse HEAD && git -C "$ROOT" diff HEAD -- . ":(exclude)modules/atlas/kernel/luauvm/native" || echo "no git: $ROOT"; } 2> /dev/null | $SUM | cut -c1-24)
  SEED="${XDG_CACHE_HOME:-$HOME/.cache}/ergo/kernelprobe/seed/$KEY"
  mkdir -p "$SEED"
  seed() {
    [ -x "$SEED/ergo-self" ] && return 0
    ERGO="$ROOT/bin/ergo"
    if [ ! -x "$ERGO" ]; then
      (cd "$ROOT" && CGO_ENABLED=0 GOFLAGS=-p=1 go build -trimpath -buildvcs=false -o "$SEED/ergo.new" ./cmd/ergo) && mv "$SEED/ergo.new" "$SEED/ergo"
      ERGO="$SEED/ergo"
    fi
    (cd "$ROOT/compiler" && GOFLAGS=-p=1 "$ERGO" build -o "$SEED/ergo-self.new" ./cmd/ergo) && mv "$SEED/ergo-self.new" "$SEED/ergo-self"
  }
  if command -v flock > /dev/null 2>&1; then
    ( flock 9; seed ) 9> "$SEED/lock"
  else
    until mkdir "$SEED/lock.d" 2> /dev/null; do sleep 1; done
    if seed; then st=0; else st=1; fi; rmdir "$SEED/lock.d"; [ $st = 0 ]
  fi
  ERGO_SELF="$SEED/ergo-self"
fi
echo "==> $ERGO_SELF build ./cmd/atlas-kernel"
cd "$ROOT/examples/atlas"
"$ERGO_SELF" build -o "$OUT/atlas-kernel.bin" ./cmd/atlas-kernel > "$OUT/ergo-build.log" 2>&1 || { tail -n 40 "$OUT/ergo-build.log"; exit 1; }
# OUT/atlas-kernel starts the executable with OUT on the loader's path, so
# the worker runs from OUT as it is built; an installed worker beside an
# installed libluau_c.so is atlas-kernel.bin itself.
cat > "$OUT/atlas-kernel" <<'WRAP'
#!/bin/sh
d=$(dirname "$0")
LD_LIBRARY_PATH="$d${LD_LIBRARY_PATH:+:$LD_LIBRARY_PATH}" DYLD_LIBRARY_PATH="$d${DYLD_LIBRARY_PATH:+:$DYLD_LIBRARY_PATH}" exec "$d/atlas-kernel.bin" "$@"
WRAP
chmod +x "$OUT/atlas-kernel"
ls -l "$OUT/atlas-kernel.bin" "$OUT/$SHARED"
