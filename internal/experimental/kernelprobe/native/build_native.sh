#!/usr/bin/env bash
set -eu

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
SCRATCH="${KERNELPROBE_SCRATCH:-/tmp/kernelprobe}"
OUT_DIR="${KERNELPROBE_LIB_DIR:-$SCRATCH/lib}"
PSYCHOSCRIPT_DIR="${PSYCHOSCRIPT_DIR:-$SCRATCH/psychoscript}"
RUSTUP_HOME="${RUSTUP_HOME:-$SCRATCH/rustup}"
CARGO_HOME="${CARGO_HOME:-$SCRATCH/cargo}"

export RUSTUP_HOME CARGO_HOME
export PATH="$CARGO_HOME/bin:$PATH"

mkdir -p "$SCRATCH" "$OUT_DIR"

if [ ! -d "$PSYCHOSCRIPT_DIR/rust" ]; then
  git clone --depth 1 https://github.com/anomalyco/psychoscript "$PSYCHOSCRIPT_DIR"
fi

echo "==> Building psychoscript_c (cdylib + staticlib)..."
PSY_BUILD="$SCRATCH/psychoscript_c_build"
mkdir -p "$PSY_BUILD/src"
cp "$SCRIPT_DIR/psychoscript_c/src/lib.rs" "$PSY_BUILD/src/lib.rs"
sed "s|/tmp/kernelprobe/psychoscript|$PSYCHOSCRIPT_DIR|g" "$SCRIPT_DIR/psychoscript_c/Cargo.toml" > "$PSY_BUILD/Cargo.toml"
cp "$PSYCHOSCRIPT_DIR/rust/Cargo.lock" "$PSY_BUILD/Cargo.lock"

RUSTFLAGS="${RUSTFLAGS:--C embed-bitcode=no}" CARGO_BUILD_JOBS="${CARGO_BUILD_JOBS:-4}" cargo build \
  --manifest-path "$PSY_BUILD/Cargo.toml" \
  --release \
  -j "${CARGO_BUILD_JOBS:-4}"

cp "$PSY_BUILD/target/release/libpsychoscript_c.so" "$OUT_DIR/libpsychoscript_c.so"
cp "$PSY_BUILD/target/release/libpsychoscript_c.a" "$OUT_DIR/libpsychoscript_c.a"

echo "==> Building luau_c shared & static libraries (pinned Luau VM + Compiler)..."
# One way to build Luau: the script that pins, fetches, patches and compiles it.
sh "$SCRIPT_DIR/build_luau.sh" "$SCRATCH"
for lib in libluau_c.a libluau_c.so libluau_c.dylib; do
  src="$SCRATCH/lib/$lib"
  [ -f "$src" ] || continue
  [ "$src" = "$OUT_DIR/$lib" ] || cp "$src" "$OUT_DIR/$lib"
done

ls -lh "$OUT_DIR"
