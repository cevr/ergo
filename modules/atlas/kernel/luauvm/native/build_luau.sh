#!/bin/sh
# build_luau.sh: build the kernelprobe Luau C ABI library from the pinned Luau
# commit, with no Rust and nothing written outside OUT.
#
#   sh native/build_luau.sh OUT
#
# OUT/luau is the source at native/luau.pin, OUT/obj the objects, and
# OUT/lib holds libluau_c.a and the shared library (libluau_c.so on Linux,
# libluau_c.dylib on macOS). Re-running against the same OUT reuses the clone:
# it is restored to the pin and the patch series in native/patches applies
# again.
set -eu

SCRIPT_DIR=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
PIN=$(tr -d ' \t\n' < "$SCRIPT_DIR/luau.pin")
[ -n "$PIN" ] || { echo "build_luau: empty pin at $SCRIPT_DIR/luau.pin" >&2; exit 1; }
[ $# -eq 1 ] || { echo "usage: sh native/build_luau.sh OUT" >&2; exit 2; }
OUT=$1
CXX=${CXX:-c++}
LUAU_DIR=$OUT/luau

mkdir -p "$OUT/lib" "$OUT/obj"

if [ ! -d "$LUAU_DIR/.git" ]; then
  mkdir -p "$LUAU_DIR"
  git -C "$LUAU_DIR" init -q
fi
if ! git -C "$LUAU_DIR" remote get-url origin >/dev/null 2>&1; then
  git -C "$LUAU_DIR" remote add origin https://github.com/luau-lang/luau
fi
if [ "$(git -C "$LUAU_DIR" rev-parse --verify -q HEAD || true)" != "$PIN" ]; then
  echo "==> fetching luau $PIN"
  git -C "$LUAU_DIR" fetch -q --depth 1 origin "$PIN"
  git -C "$LUAU_DIR" checkout -q --detach FETCH_HEAD
fi
HEAD=$(git -C "$LUAU_DIR" rev-parse HEAD)
[ "$HEAD" = "$PIN" ] || { echo "build_luau: $LUAU_DIR is at $HEAD, not the pin $PIN" >&2; exit 1; }

# A re-run restores the pin's tracked files, then applies the series again.
git -C "$LUAU_DIR" checkout -q -- .

failed=0
for patch in "$SCRIPT_DIR"/patches/*.patch; do
  [ -f "$patch" ] || continue
  if ! git -C "$LUAU_DIR" apply --check "$patch"; then
    echo "build_luau: patch does not apply: $patch" >&2
    failed=1
  elif ! git -C "$LUAU_DIR" apply "$patch"; then
    echo "build_luau: patch failed to apply: $patch" >&2
    failed=1
  else
    echo "==> applied patch $(basename "$patch")"
  fi
done
[ "$failed" -eq 0 ] || exit 1

INC=""
for d in Common Ast Bytecode Compiler VM; do
  if [ -d "$LUAU_DIR/$d/include" ]; then
    INC="$INC -I$LUAU_DIR/$d/include"
  fi
done

echo "==> luau pin $PIN"
echo "==> compiler $("$CXX" --version | head -n 1)"

SHIM_OBJ=$OUT/obj/luau_c.o
echo "==> compiling the kernelprobe shim"
"$CXX" -std=c++17 -O2 -DNDEBUG -fPIC -I"$SCRIPT_DIR/include" $INC -I"$LUAU_DIR/VM/src" \
  -c "$SCRIPT_DIR/luau_c/luau_c.cpp" -o "$SHIM_OBJ"

LOG=$OUT/obj/compile.log
: > "$LOG"
n=0
fail=0
for d in Common Ast Bytecode Compiler VM; do
  [ -d "$LUAU_DIR/$d/src" ] || continue
  for f in "$LUAU_DIR/$d"/src/*.cpp; do
    [ -f "$f" ] || continue
    n=$((n + 1))
    obj="$OUT/obj/${d}_$(basename "$f").o"
    if ! "$CXX" -std=c++17 -O2 -DNDEBUG -fno-math-errno -fPIC $INC \
      -I"$LUAU_DIR/$d/src" -c "$f" -o "$obj" >> "$LOG" 2>&1; then
      fail=$((fail + 1))
      echo "build_luau: failed to compile $f" >&2
      tail -n 20 "$LOG" | cut -c1-220 >&2
    fi
  done
done
[ "$fail" -eq 0 ] || { echo "build_luau: $fail of $n sources failed" >&2; exit 1; }

set -- "$SHIM_OBJ"
for o in "$OUT"/obj/*.o; do
  [ "$o" = "$SHIM_OBJ" ] && continue
  set -- "$@" "$o"
done

STATIC=$OUT/lib/libluau_c.a
ar rcs "$STATIC" "$@"

case $(uname -s) in
  Darwin)
    SHARED=$OUT/lib/libluau_c.dylib
    "$CXX" -dynamiclib -O2 -o "$SHARED" "$@" -lm -lpthread
    ;;
  *)
    SHARED=$OUT/lib/libluau_c.so
    "$CXX" -shared -O2 -o "$SHARED" "$@" -lm -lpthread
    ;;
esac

size_of() { wc -c < "$1" | tr -d ' '; }
echo "==> luau sources $n"
echo "==> $STATIC $(size_of "$STATIC") bytes"
echo "==> $SHARED $(size_of "$SHARED") bytes"
