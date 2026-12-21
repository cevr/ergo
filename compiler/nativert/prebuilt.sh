#!/bin/sh
# prebuilt.sh compiles compiler/nativert's freestanding C units to
# deterministic objects and writes them as generated hex byte tables, one
# per target: compiler/nativert/prebuilt_linux_amd64.ergo and
# compiler/nativert/prebuilt_linux_arm64.ergo (ELF64), the hosted
# compiler/nativert/prebuilt_linux_amd64_hosted.ergo and
# compiler/nativert/prebuilt_linux_arm64_hosted.ergo (HostedLinux()'s units
# with HostedLinuxFlags(), from hosted.ergo: position independent, against
# libc's headers, for a dynamic executable; set_hosted_target), and
# compiler/nativert/prebuilt_darwin_arm64.ergo (Mach-O64 arm64, on a
# darwin/arm64 Mac only). It mirrors scripts/nativert-prebuilt/main.go: the
# header list, freestanding unit list, compiler flags and darwin/arm64's
# unit list declarations are read from compiler/nativert/nativert.ergo
# (Headers(), Freestanding(), FreestandingFlags(), DarwinAbsent(),
# DarwinArms()). Every host writes the live digest of the declared
# darwin/arm64 sources into prebuilt_darwin_arm64_live.ergo. Run from the
# repository root:
#
#   sh compiler/nativert/prebuilt.sh                      # write every table this host can build
#   sh compiler/nativert/prebuilt.sh --target linux/arm64 # write one table
#   sh compiler/nativert/prebuilt.sh --target linux/amd64-hosted
#   sh compiler/nativert/prebuilt.sh --target linux/arm64-hosted
#   sh compiler/nativert/prebuilt.sh --check              # exit 1 if stale
#   sh compiler/nativert/prebuilt.sh --self-test          # generator self test
#
# A Linux table records the compiler that built it, pinned in nativert.ergo
# (nativertPinnedCompilers()): under another compiler, or none, the table is
# not written (exit 1) and --check prints "not checked here" for it (exit 0).

set -u
set -f

toolPATH=/usr/bin:/bin
SCRIPT=$0
case "$SCRIPT" in
  /*) ;;
  *) SCRIPT="$(pwd)/$SCRIPT" ;;
esac

die() {
  printf 'nativert-prebuilt: %s\n' "$1" >&2
  exit 1
}

WORK=
cleanup() {
  if [ -n "${WORK:-}" ] && [ -d "$WORK" ]; then
    rm -rf -- "$WORK"
  fi
}

HOST_OS=$(uname -s)
HOST_ARCH=$(uname -m)
MAC_BUILD_HOST=0
case "$HOST_OS/$HOST_ARCH" in
  Darwin/arm64)
    MAC_BUILD_HOST=1
    HOST_NAME=darwin/arm64
    ;;
  Darwin/*)
    HOST_NAME=darwin/$HOST_ARCH
    ;;
  Linux/x86_64)
    HOST_NAME=linux/amd64
    ;;
  Linux/aarch64|Linux/arm64)
    HOST_NAME=linux/arm64
    ;;
  *)
    HOST_NAME=$HOST_OS/$HOST_ARCH
    ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  SHA256_TOOL=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  SHA256_TOOL=shasum
else
  SHA256_TOOL=
fi
[ -n "$SHA256_TOOL" ] || die "needs sha256sum or shasum on the PATH"

file_sha256() {
  if [ "$SHA256_TOOL" = shasum ]; then
    shasum -a 256 "$1" | cut -d' ' -f1
  else
    sha256sum "$1" | cut -d' ' -f1
  fi
}

stream_sha256() {
  if [ "$SHA256_TOOL" = shasum ]; then
    shasum -a 256 | cut -d' ' -f1
  else
    sha256sum | cut -d' ' -f1
  fi
}

# set_target configures the global target variables for one platform.
set_target() {
  TARGET_FORMAT=ELF64
  TARGET_MACHO=0
  TARGET_CPU_TYPE=
  TARGET_MACHINE=
  TARGET_MACONLY=0
  TARGET_DIGEST_NAME=
  TARGET_LIVE_PATH=
  TARGET_LIVE_NAME=
  TARGET_FRESH_FUNC=
  TARGET_SHARED=0
  TARGET_COMPILER_LET=
  TARGET_HOSTED=0
  TARGET_PIN_NAME=
  TARGET_FLAGS_LET=
  case "$1" in
    linux/amd64)
      TARGET_NAME=linux/amd64
      TARGET_DIR=amd64
      TARGET_CC=cc
      TARGET_OUT=compiler/nativert/prebuilt_linux_amd64.ergo
      TARGET_MACHINE=62
      TARGET_OBJS_FUNC=PrebuiltLinuxAmd64
      TARGET_NAMES_FUNC=PrebuiltLinuxAmd64Names
      TARGET_OBJ_PREFIX=prebuiltObj
      TARGET_FLAGS=
      TARGET_SHARED=1
      TARGET_COMPILER_LET=prebuiltLinuxAmd64Compiler
      ;;
    linux/amd64-hosted)
      set_hosted_target amd64
      ;;
    linux/arm64-hosted)
      set_hosted_target arm64
      ;;
    linux/arm64)
      TARGET_NAME=linux/arm64
      TARGET_DIR=arm64
      TARGET_CC=aarch64-linux-gnu-gcc
      TARGET_OUT=compiler/nativert/prebuilt_linux_arm64.ergo
      TARGET_MACHINE=183
      TARGET_OBJS_FUNC=PrebuiltLinuxArm64
      TARGET_NAMES_FUNC=prebuiltLinuxArm64Names
      TARGET_OBJ_PREFIX=prebuiltArm64Obj
      TARGET_FLAGS=-mno-outline-atomics
      TARGET_SHARED=0
      TARGET_COMPILER_LET=prebuiltLinuxArm64Compiler
      ;;
    darwin/arm64)
      TARGET_NAME=darwin/arm64
      TARGET_DIR=darwin_arm64
      TARGET_CC=clang
      TARGET_OUT=compiler/nativert/prebuilt_darwin_arm64.ergo
      TARGET_FORMAT=Mach-O64
      TARGET_MACHO=1
      TARGET_CPU_TYPE=16777228
      TARGET_MACONLY=1
      TARGET_DIGEST_NAME=prebuiltDarwinArm64SourcesSHA256
      TARGET_LIVE_PATH=compiler/nativert/prebuilt_darwin_arm64_live.ergo
      TARGET_LIVE_NAME=prebuiltDarwinArm64LiveSourcesSHA256
      TARGET_FRESH_FUNC=PrebuiltDarwinArm64IsFresh
      TARGET_OBJS_FUNC=PrebuiltDarwinArm64
      TARGET_NAMES_FUNC=prebuiltDarwinArm64Names
      TARGET_OBJ_PREFIX=prebuiltDarwinArm64Obj
      TARGET_FLAGS="-target arm64-apple-macos14.4"
      TARGET_SHARED=0
      ;;
    *)
      die "no target $1"
      ;;
  esac
}

# set_hosted_target configures the hosted Linux table of machine $1 (amd64
# or arm64): the freestanding linux/$1 target's compiler, machine and
# target flags, built from HostedLinux()'s units with HostedLinuxFlags(),
# pinned to linux/$1's compiler.
set_hosted_target() {
  set_target "linux/$1"
  sht_first=$(printf '%s' "$1" | cut -c1 | tr 'abcdefghijklmnopqrstuvwxyz' 'ABCDEFGHIJKLMNOPQRSTUVWXYZ')
  sht_arch="$sht_first$(printf '%s' "$1" | cut -c2-)"
  TARGET_NAME=linux/$1-hosted
  TARGET_DIR=$1-hosted
  TARGET_OUT=compiler/nativert/prebuilt_linux_$1_hosted.ergo
  TARGET_OBJS_FUNC=PrebuiltLinux"$sht_arch"Hosted
  TARGET_NAMES_FUNC=PrebuiltLinux"$sht_arch"HostedNames
  TARGET_OBJ_PREFIX=prebuiltLinux"$sht_arch"HostedObj
  TARGET_SHARED=0
  TARGET_HOSTED=1
  TARGET_PIN_NAME=linux/$1
  TARGET_COMPILER_LET=prebuiltLinux"$sht_arch"HostedCompiler
  TARGET_FLAGS_LET=prebuiltLinux"$sht_arch"HostedFlags
}

look_tool() {
  lt_name=$1
  case "$lt_name" in
    */*)
      printf '%s\n' "$lt_name"
      return 0
      ;;
  esac
  lt_oldifs=$IFS
  IFS=:
  for lt_dir in $toolPATH; do
    if [ -z "$lt_dir" ]; then lt_dir=.; fi
    lt_p="${lt_dir%/}/$lt_name"
    if [ -f "$lt_p" ] && [ ! -d "$lt_p" ] && [ -x "$lt_p" ]; then
      IFS=$lt_oldifs
      printf '%s\n' "$lt_p"
      return 0
    fi
  done
  IFS=$lt_oldifs
  return 1
}

# extract_spec prints one item per line from a function body in nativert.ergo.
# mode "names" extracts Source{Name: "..."} names, mode "strings" extracts
# quoted string literals, mode "arms" extracts Linux/Darwin field pairs as
# "linux darwin" lines.
extract_spec() {
  es_mode=$1
  es_sig=$2
  es_file=$3
  awk -v mode="$es_mode" -v sig="$es_sig" '
    BEGIN { src = "" }
    { src = src $0 "\n" }
    END {
      at = index(src, sig)
      if (at == 0) { print "missing \"" sig "\"" > "/dev/stderr"; exit 1 }
      after = at + length(sig)
      rem = substr(src, after)
      open = index(rem, "{")
      if (open == 0) { print "missing opening brace for \"" sig "\"" > "/dev/stderr"; exit 1 }
      brace = after + open - 1
      depth = 1; inStr = 0; inComment = 0; i = brace + 1; n = length(src)
      body = ""; closed = 0
      for (; i <= n; i++) {
        c = substr(src, i, 1)
        if (inComment) {
          if (c == "\n") inComment = 0
          continue
        }
        if (inStr) {
          if (c == "\\" && i + 1 <= n) { i++; continue }
          if (c == "\"") inStr = 0
          continue
        }
        if (c == "/" && i + 1 <= n && substr(src, i + 1, 1) == "/") { inComment = 1; i++; continue }
        if (c == "\"") { inStr = 1; continue }
        if (c == "{") { depth++; continue }
        if (c == "}") {
          depth--
          if (depth == 0) { body = substr(src, brace + 1, i - brace - 1); closed = 1; break }
        }
      }
      if (!closed) { print "unterminated \"" sig "\"" > "/dev/stderr"; exit 1 }
      if (mode == "names") {
        count = 0
        rest = body
        while (match(rest, /Name:[[:space:]]*"[^"]+"/)) {
          tok = substr(rest, RSTART, RLENGTH)
          q = index(tok, "\"")
          name = substr(tok, q + 1, length(tok) - q - 1)
          if (name in seen) { print "duplicate name \"" name "\" in \"" sig "\"" > "/dev/stderr"; exit 1 }
          seen[name] = 1
          print name
          count++
          rest = substr(rest, RSTART + RLENGTH)
        }
        if (count == 0) { print "no Source{Name: ...} entries in \"" sig "\"" > "/dev/stderr"; exit 1 }
      } else if (mode == "arms") {
        count = 0; pending = ""
        rest = body
        while (match(rest, /(Linux|Darwin):[[:space:]]*"[^"]+"/)) {
          tok = substr(rest, RSTART, RLENGTH)
          key = tok
          sub(/:.*/, "", key)
          q = index(tok, "\"")
          val = substr(tok, q + 1, length(tok) - q - 1)
          if (key == "Linux") {
            if (pending != "") { print "unpaired Linux arm \"" pending "\" in \"" sig "\"" > "/dev/stderr"; exit 1 }
            pending = val
          } else {
            if (pending == "") { print "unpaired Darwin arm \"" val "\" in \"" sig "\"" > "/dev/stderr"; exit 1 }
            print pending " " val
            pending = ""
            count++
          }
          rest = substr(rest, RSTART + RLENGTH)
        }
        if (pending != "") { print "unpaired Linux arm \"" pending "\" in \"" sig "\"" > "/dev/stderr"; exit 1 }
        if (count == 0) { print "no Linux/Darwin pairs in \"" sig "\"" > "/dev/stderr"; exit 1 }
      } else {
        count = 0; i = 1; n = length(body)
        while (i <= n) {
          c = substr(body, i, 1)
          if (c == "\"") {
            i++
            raw = ""
            closedStr = 0
            while (i <= n) {
              d = substr(body, i, 1)
              if (d == "\\" && i + 1 <= n) { raw = raw d substr(body, i + 1, 1); i += 2; continue }
              if (d == "\"") { i++; closedStr = 1; break }
              raw = raw d
              i++
            }
            if (!closedStr) { print "unterminated string in \"" sig "\"" > "/dev/stderr"; exit 1 }
            out = ""; j = 1; m = length(raw)
            while (j <= m) {
              ch = substr(raw, j, 1)
              if (ch == "\\" && j + 1 <= m) {
                nx = substr(raw, j + 1, 1)
                if (nx == "n") out = out "\n"
                else if (nx == "t") out = out "\t"
                else if (nx == "r") out = out "\r"
                else if (nx == "\\") out = out "\\"
                else if (nx == "\"") out = out "\""
                else if (nx == "a") out = out sprintf("%c", 7)
                else if (nx == "b") out = out sprintf("%c", 8)
                else if (nx == "f") out = out sprintf("%c", 12)
                else if (nx == "v") out = out sprintf("%c", 11)
                else { print "unsupported escape in \"" sig "\"" > "/dev/stderr"; exit 1 }
                j += 2
                continue
              }
              out = out ch
              j++
            }
            print out
            count++
          } else {
            i++
          }
        }
        if (count == 0) { print "no string literals in \"" sig "\"" > "/dev/stderr"; exit 1 }
      }
    }
  ' "$es_file"
}

# derive_darwin_units is main.go's darwinUnitList: Freestanding() with
# each DarwinArms() unit in its arm's place, minus DarwinAbsent().
derive_darwin_units() {
  ddw_oldifs=$IFS
  IFS='
'
  for ddw_name in $SPEC_UNITS; do
    ddw_skip=0
    for ddw_absent in $SPEC_DARWIN_ABSENT; do
      if [ "$ddw_name" = "$ddw_absent" ]; then ddw_skip=1; fi
    done
    if [ "$ddw_skip" = 1 ]; then continue; fi
    ddw_out=$ddw_name
    for ddw_arm in $SPEC_DARWIN_ARMS; do
      ddw_linux=${ddw_arm%% *}
      ddw_darwin=${ddw_arm#* }
      if [ "$ddw_name" = "$ddw_linux" ]; then
        ddw_out=$ddw_darwin
        break
      fi
    done
    printf '%s\n' "$ddw_out"
  done
  IFS=$ddw_oldifs
}

# derive_hosted_units is HostedLinux() in hosted.ergo: Freestanding()
# without the units its filter names (its string literals that are no
# Source{Name: ...}), then its Source{Name: ...} units.
derive_hosted_units() {
  dhu_oldifs=$IFS
  IFS='
'
  for dhu_name in $SPEC_UNITS; do
    dhu_skip=0
    for dhu_lit in $SPEC_HOSTED_LITS; do
      if [ "$dhu_name" = "$dhu_lit" ]; then dhu_skip=1; fi
    done
    for dhu_add in $SPEC_HOSTED_ADDS; do
      if [ "$dhu_name" = "$dhu_add" ]; then dhu_skip=0; fi
    done
    if [ "$dhu_skip" = 1 ]; then continue; fi
    printf '%s\n' "$dhu_name"
  done
  for dhu_add in $SPEC_HOSTED_ADDS; do
    printf '%s\n' "$dhu_add"
  done
  IFS=$dhu_oldifs
}

load_spec() {
  ls_nvdir=$1
  ls_path="$ls_nvdir/nativert.ergo"
  [ -r "$ls_path" ] || die "read $ls_path: no such file"
  SPEC_HEADERS=$(extract_spec names "func Headers() []Source" "$ls_path") || die "$ls_path: Headers() extraction failed"
  SPEC_UNITS=$(extract_spec names "func Freestanding() []Source" "$ls_path") || die "$ls_path: Freestanding() extraction failed"
  SPEC_FLAGS=$(extract_spec strings "func FreestandingFlags() []string" "$ls_path") || die "$ls_path: FreestandingFlags() extraction failed"
  SPEC_DARWIN_ABSENT=$(extract_spec strings "func DarwinAbsent() []string" "$ls_path") || die "$ls_path: DarwinAbsent() extraction failed"
  SPEC_DARWIN_ARMS=$(extract_spec arms "func DarwinArms() []DarwinArm" "$ls_path") || die "$ls_path: DarwinArms() extraction failed"
  SPEC_PINS=$(extract_spec strings "func nativertPinnedCompilers() []nativertPinnedCompiler" "$ls_path") || die "$ls_path: nativertPinnedCompilers() extraction failed"
  SPEC_DARWIN_UNITS=$(derive_darwin_units) || exit 1
  [ -n "$SPEC_DARWIN_UNITS" ] || die "$ls_path: darwin/arm64 unit list is empty"
  ls_hosted="$ls_nvdir/hosted.ergo"
  [ -r "$ls_hosted" ] || die "read $ls_hosted: no such file"
  SPEC_HOSTED_LITS=$(extract_spec strings "func HostedLinux() []Source" "$ls_hosted") || die "$ls_hosted: HostedLinux() extraction failed"
  SPEC_HOSTED_ADDS=$(extract_spec names "func HostedLinux() []Source" "$ls_hosted") || die "$ls_hosted: HostedLinux() extraction failed"
  SPEC_HOSTED_FLAGS=$(extract_spec strings "func HostedLinuxFlags() []string" "$ls_hosted") || die "$ls_hosted: HostedLinuxFlags() extraction failed"
  SPEC_HOSTED_UNITS=$(derive_hosted_units) || exit 1
  SPEC_NVDIR=$ls_nvdir
}

# select_units sets TARGET_UNITS to the declared unit list for TARGET_NAME.
select_units() {
  TARGET_SPEC_FLAGS=$SPEC_FLAGS
  TARGET_LIST_NAME="Freestanding() in nativert.ergo"
  if [ "$TARGET_MACONLY" = 1 ]; then
    TARGET_UNITS=$SPEC_DARWIN_UNITS
  elif [ "$TARGET_HOSTED" = 1 ]; then
    TARGET_UNITS=$SPEC_HOSTED_UNITS
    TARGET_SPEC_FLAGS=$SPEC_HOSTED_FLAGS
    TARGET_LIST_NAME="HostedLinux() in hosted.ergo"
  else
    TARGET_UNITS=$SPEC_UNITS
  fi
}

sources_sha256() {
  ss_nvdir=$1
  ss_out=$(
    {
      for ss_name in $SPEC_HEADERS; do
        ss_file="$ss_nvdir/$ss_name"
        [ -r "$ss_file" ] || { printf 'nativert-prebuilt: read %s: no such file\n' "$ss_file" >&2; exit 1; }
        ss_size=$(wc -c < "$ss_file" | tr -d '[:space:]')
        printf '%s\000%s\000' "$ss_name" "$ss_size"
        cat "$ss_file"
      done
      for ss_name in $TARGET_UNITS; do
        ss_file="$ss_nvdir/$ss_name"
        [ -r "$ss_file" ] || { printf 'nativert-prebuilt: read %s: no such file\n' "$ss_file" >&2; exit 1; }
        ss_size=$(wc -c < "$ss_file" | tr -d '[:space:]')
        printf '%s\000%s\000' "$ss_name" "$ss_size"
        cat "$ss_file"
      done
    } | stream_sha256
  ) || die "sources sha256 failed"
  printf '%s\n' "$ss_out"
}

unit_func_name() {
  uf_prefix=$1
  uf_cfile=$2
  uf_base=${uf_cfile%.c}
  uf_out=$uf_prefix
  uf_oldifs=$IFS
  IFS=_
  for uf_part in $uf_base; do
    if [ -z "$uf_part" ]; then continue; fi
    uf_first=$(printf '%s' "$uf_part" | cut -c1 | tr 'abcdefghijklmnopqrstuvwxyz' 'ABCDEFGHIJKLMNOPQRSTUVWXYZ')
    uf_rest=$(printf '%s' "$uf_part" | cut -c2-)
    uf_out="${uf_out}${uf_first}${uf_rest}"
  done
  IFS=$uf_oldifs
  printf '%s\n' "$uf_out"
}

base_flags_line() {
  bfl_oldifs=$IFS
  IFS='
'
  bfl_out=
  bfl_list=${TARGET_SPEC_FLAGS:-$SPEC_FLAGS}
  for bfl_f in $bfl_list; do
    if [ -z "$bfl_out" ]; then
      bfl_out=$bfl_f
    else
      bfl_out="$bfl_out $bfl_f"
    fi
  done
  IFS=$bfl_oldifs
  printf '%s\n' "$bfl_out"
}

flags_line() {
  fl_out=$(base_flags_line)
  if [ -n "${TARGET_FLAGS:-}" ]; then
    fl_out="$fl_out $TARGET_FLAGS"
  fi
  fl_out="$fl_out -frandom-seed=nativert:<name> -ffile-prefix-map=<dir>=."
  printf '%s\n' "$fl_out"
}

# validate_elf_object checks one compiled object's ELF magic, minimum size,
# and e_machine against the target. It prints the failure and returns 1.
validate_elf_object() {
  ve_file=$1
  ve_want=$2
  ve_tname=$3
  ve_uname=$4
  ve_size=$(wc -c < "$ve_file" | tr -d '[:space:]')
  ve_magic=$(od -An -tx1 -N4 "$ve_file" | tr -d '[:space:]')
  if [ "$ve_size" -lt 64 ] || [ "$ve_magic" != "7f454c46" ]; then
    printf '%s: output is not an ELF object\n' "$ve_uname" >&2
    return 1
  fi
  set -- $(od -An -tx1 -j18 -N2 "$ve_file")
  ve_lo=$1
  ve_hi=$2
  ve_mach=$((0x$ve_lo + 0x$ve_hi * 256))
  if [ "$ve_mach" -ne "$ve_want" ]; then
    printf '%s: e_machine is %d, but %s objects are %d\n' "$ve_uname" "$ve_mach" "$ve_tname" "$ve_want" >&2
    return 1
  fi
  return 0
}

# validate_macho_object checks one compiled object's Mach-O 64 header:
# magic MH_MAGIC_64, cputype CPU_TYPE_ARM64 and filetype MH_OBJECT. It
# prints the failure and returns 1.
validate_macho_object() {
  vm_file=$1
  vm_want=$2
  vm_tname=$3
  vm_uname=$4
  vm_size=$(wc -c < "$vm_file" | tr -d '[:space:]')
  if [ "$vm_size" -lt 32 ]; then
    printf '%s: output is shorter than a Mach-O 64 header\n' "$vm_uname" >&2
    return 1
  fi
  set -- $(od -An -tx1 -N16 "$vm_file")
  vm_b0=$1; vm_b1=$2; vm_b2=$3; vm_b3=$4
  vm_c0=$5; vm_c1=$6; vm_c2=$7; vm_c3=$8
  vm_t0=${13}; vm_t1=${14}; vm_t2=${15}; vm_t3=${16}
  vm_magic_hex="${vm_b3}${vm_b2}${vm_b1}${vm_b0}"
  if [ "$vm_magic_hex" != "feedfacf" ]; then
    vm_magic=$((0x$vm_magic_hex))
    printf '%s: output is not a Mach-O 64 object (magic 0x%x)\n' "$vm_uname" "$vm_magic" >&2
    return 1
  fi
  vm_cpu_hex="${vm_c3}${vm_c2}${vm_c1}${vm_c0}"
  vm_cpu=$((0x$vm_cpu_hex))
  if [ "$vm_cpu" -ne "$vm_want" ]; then
    printf '%s: cputype is 0x%x, but %s objects are 0x%x\n' "$vm_uname" "$vm_cpu" "$vm_tname" "$vm_want" >&2
    return 1
  fi
  vm_type_hex="${vm_t3}${vm_t2}${vm_t1}${vm_t0}"
  vm_type=$((0x$vm_type_hex))
  if [ "$vm_type" -ne 1 ]; then
    printf '%s: Mach-O filetype is %d, but %s objects are MH_OBJECT (1)\n' "$vm_uname" "$vm_type" "$vm_tname" >&2
    return 1
  fi
  return 0
}

# pinned_compiler prints the first line of --version of the compiler that
# builds the current target's table (nativertPinnedCompilers(), read as
# Target, Version pairs).
pinned_compiler() {
  pc_target=${TARGET_PIN_NAME:-$TARGET_NAME}
  pc_found=$(printf '%s\n' "$SPEC_PINS" | awk -v t="$pc_target" 'NR % 2 == 1 { k = $0; next } k == t { print; exit }')
  [ -n "$pc_found" ] || die "nativert.ergo pins no compiler for $pc_target in nativertPinnedCompilers()"
  printf '%s\n' "$pc_found"
}

# host_compiler prints the first line of --version of the current target's
# compiler on this host, or what stands in its place.
host_compiler() {
  hc_cc=$(look_tool "$TARGET_CC") || {
    printf 'no %s on %s\n' "$TARGET_CC" "$toolPATH"
    return 0
  }
  hc_line=$(env -i PATH="$toolPATH" LC_ALL=C "$hc_cc" --version 2>/dev/null) || {
    printf 'a %s whose --version fails\n' "$TARGET_CC"
    return 0
  }
  printf '%s\n' "$hc_line" | sed -n 1p
}

# compiler_here sets PINNED_CC and FOUND_CC for the current target and
# succeeds when they are the same; a Mac-only table has no pin here.
compiler_here() {
  PINNED_CC=
  FOUND_CC=
  [ "$TARGET_MACONLY" = 1 ] && return 0
  PINNED_CC=$(pinned_compiler) || exit 1
  FOUND_CC=$(host_compiler)
  [ "$PINNED_CC" = "$FOUND_CC" ]
}

render_target() {
  rt_out=$1
  rt_nvdir=$SPEC_NVDIR
  rt_hash=$(sources_sha256 "$rt_nvdir") || exit 1
  rt_cc=$(look_tool "$TARGET_CC") || die "$TARGET_NAME needs $TARGET_CC on the PATH"
  rt_ccdir=$(mktemp -d "$WORK/cc.XXXXXX") || die "mktemp failed"
  for rt_name in $SPEC_HEADERS; do
    cp "$rt_nvdir/$rt_name" "$rt_ccdir/$rt_name" || die "copy header $rt_name failed"
  done
  for rt_name in $TARGET_UNITS; do
    cp "$rt_nvdir/$rt_name" "$rt_ccdir/$rt_name" || die "read $rt_name failed"
    rt_src="$rt_ccdir/$rt_name"
    rt_base=${rt_name%.c}
    rt_obj="$rt_ccdir/$rt_base.o"
    if ! env -i PATH="$toolPATH" LC_ALL=C "$rt_cc" $TARGET_SPEC_FLAGS ${TARGET_FLAGS:-} \
      "-frandom-seed=nativert:$rt_name" "-ffile-prefix-map=$rt_ccdir=." \
      -c -o "$rt_obj" "$rt_src"; then
      die "$TARGET_CC $rt_name: compile failed"
    fi
    if [ "$TARGET_MACHO" = 1 ]; then
      validate_macho_object "$rt_obj" "$TARGET_CPU_TYPE" "$TARGET_NAME" "$rt_name" || exit 1
    else
      validate_elf_object "$rt_obj" "$TARGET_MACHINE" "$TARGET_NAME" "$rt_name" || exit 1
    fi
  done

  rt_gen=scripts/nativert-prebuilt
  rt_kind=freestanding
  rt_regen="go run ./scripts/nativert-prebuilt"
  if [ "$TARGET_HOSTED" = 1 ]; then
    rt_gen=compiler/nativert/prebuilt.sh
    rt_kind=hosted
    rt_regen="sh compiler/nativert/prebuilt.sh --target $TARGET_NAME"
  elif [ "$TARGET_SHARED" != 1 ]; then
    rt_regen="$rt_regen -target $TARGET_NAME"
  fi
  rt_flags_line=$(flags_line)

  {
    printf '// Code generated by %s; DO NOT EDIT.\n' "$rt_gen"
    printf '//\n'
    printf '// Precompiled deterministic %s %s %s runtime objects\n' "$TARGET_NAME" "$TARGET_FORMAT" "$rt_kind"
    printf '%s\n' "// stored as hex string literals (lowered directly to .rodata OStr in nb2"
    printf '%s\n' "// without requiring embed.File lowering). Regenerate with:"
    printf '//\n'
    printf '//\t%s\n\n' "$rt_regen"
    if [ "$TARGET_SHARED" = 1 ]; then
      printf '%s\n' "// PrebuiltSourcesSHA256 is the SHA-256 of Headers() and Freestanding() C sources."
      printf 'let PrebuiltSourcesSHA256 = "%s"\n\n' "$rt_hash"
      printf '%s\n' "// PrebuiltFlags is the pinned compiler flag line used to build each unit."
      printf 'let PrebuiltFlags = "%s"\n\n' "$rt_flags_line"
    elif [ -n "$TARGET_DIGEST_NAME" ]; then
      printf '// %s is the SHA-256 of the headers and the declared %s C sources this table was built from; -check on a host that cannot build it compares only this digest.\n' "$TARGET_DIGEST_NAME" "$TARGET_NAME"
      printf 'let %s = "%s"\n\n' "$TARGET_DIGEST_NAME" "$rt_hash"
    fi
    if [ -n "$TARGET_COMPILER_LET" ]; then
      printf '// %s is the first line of --version of the compiler that built this table (nativertPinnedCompilers in nativert.ergo); no other compiler writes or checks it.\n' "$TARGET_COMPILER_LET"
      printf 'let %s = "%s"\n\n' "$TARGET_COMPILER_LET" "$(pinned_compiler)"
    fi
    if [ -n "$TARGET_FLAGS_LET" ]; then
      printf '// %s is the compiler flag line of each unit: HostedLinuxFlags() in hosted.ergo, then the seed and the prefix map.\n' "$TARGET_FLAGS_LET"
      printf 'let %s = "%s"\n\n' "$TARGET_FLAGS_LET" "$rt_flags_line"
    fi
    if [ "$TARGET_HOSTED" = 1 ]; then
      printf "// %s are HostedLinux()'s C unit names in link order.\n" "$TARGET_NAMES_FUNC"
    else
      printf '// %s are the freestanding C unit names in link order.\n' "$TARGET_NAMES_FUNC"
    fi
    printf 'func %s() []string {\n' "$TARGET_NAMES_FUNC"
    printf '\t[]string{\n'
    for rt_name in $TARGET_UNITS; do
      printf '\t\t"%s",\n' "$rt_name"
    done
    printf '\t}\n}\n\n'
    printf '// %s returns the deterministic precompiled %s %s\n' "$TARGET_OBJS_FUNC" "$TARGET_NAME" "$TARGET_FORMAT"
    if [ "$TARGET_MACONLY" = 1 ]; then
      printf '%s\n' "// objects for the declared darwin/arm64 units, one relocatable .o unit per C file so objfmt's"
    elif [ "$TARGET_HOSTED" = 1 ]; then
      printf '%s\n' "// objects for HostedLinux(), position independent against libc's headers for a dynamic"
      printf '%s\n' "// executable, one relocatable .o unit per C file so objfmt's"
    else
      printf "%s\n" "// objects for Freestanding(), one relocatable .o unit per C file so objfmt's"
    fi
    printf '%s\n' "// archive rule drops unreached units."
    printf 'func %s() [][]byte {\n' "$TARGET_OBJS_FUNC"
    printf '\t[][]byte{\n'
    for rt_name in $TARGET_UNITS; do
      rt_fn=$(unit_func_name "$TARGET_OBJ_PREFIX" "$rt_name")
      printf '\t\tdecodePrebuiltHex(%s()),\n' "$rt_fn"
    done
    printf '\t}\n'
    if [ "$TARGET_SHARED" = 1 ]; then
      printf '}\n\n'
      printf '%s\n' "func decodePrebuiltNibble(c byte) byte {"
      printf '\tif c >= byte(48) && c <= byte(57) {\n'
      printf '\t\treturn c - byte(48)\n'
      printf '\t}\n'
      printf '\tif c >= byte(97) && c <= byte(102) {\n'
      printf '\t\treturn c - byte(97) + byte(10)\n'
      printf '\t}\n'
      printf '\tif c >= byte(65) && c <= byte(70) {\n'
      printf '\t\treturn c - byte(65) + byte(10)\n'
      printf '\t}\n'
      printf '\tbyte(0)\n'
      printf '%s\n' "}"
      printf '\n'
      printf '%s\n' "func decodePrebuiltHex(s string) []byte {"
      printf '\tlet n = s.Len() / 2\n'
      printf '\tlet mut out = []byte{}\n'
      printf '\tlet mut i = 0\n'
      printf '\tfor i < n {\n'
      printf '\t\tlet hi = decodePrebuiltNibble(s[i*2])\n'
      printf '\t\tlet lo = decodePrebuiltNibble(s[i*2+1])\n'
      printf '\t\tout = out.Append(hi*byte(16) + lo)\n'
      printf '\t\ti = i + 1\n'
      printf '\t}\n'
      printf '\tout\n'
      printf '%s\n' "}"
    else
      printf '}\n'
    fi
    for rt_name in $TARGET_UNITS; do
      rt_base=${rt_name%.c}
      rt_obj="$rt_ccdir/$rt_base.o"
      rt_fn=$(unit_func_name "$TARGET_OBJ_PREFIX" "$rt_name")
      rt_size=$(wc -c < "$rt_obj" | tr -d '[:space:]')
      rt_sum=$(file_sha256 "$rt_obj")
      rt_hex=$(od -An -v -tx1 "$rt_obj" | tr -d ' \t\r\n')
      printf '\n// %s (%s bytes, sha256 %s)\n' "$rt_name" "$rt_size" "$rt_sum"
      printf 'func %s() string { "%s" }\n' "$rt_fn" "$rt_hex"
    done
  } > "$rt_out" || die "write $rt_out failed"
}

count_units() {
  printf '%s\n' "$1" | awk 'NF { n++ } END { print n + 0 }'
}

render_live() {
  rl_out=$1
  rl_hash=$(sources_sha256 "$SPEC_NVDIR") || exit 1
  {
    printf '%s\n' "// Code generated by scripts/nativert-prebuilt; DO NOT EDIT."
    printf '%s\n' "//"
    printf '// The live SHA-256 of the headers and the declared %s C sources,\n' "$TARGET_NAME"
    printf '%s\n' "// written on every host (pure hashing). Regenerate with:"
    printf '%s\n' "//"
    printf '%s\n' "//	go run ./scripts/nativert-prebuilt"
    printf '\n'
    printf '// %s is the SHA-256 of the headers and the declared %s C sources on disk.\n' "$TARGET_LIVE_NAME" "$TARGET_NAME"
    printf 'let %s = "%s"\n\n' "$TARGET_LIVE_NAME" "$rl_hash"
    printf '// %s reports whether the %s table was built from the sources on disk (its recorded digest equals the live one); a %s build refuses a stale table.\n' "$TARGET_FRESH_FUNC" "$TARGET_NAME" "$TARGET_NAME"
    printf 'func %s() bool { %s == %s }\n' "$TARGET_FRESH_FUNC" "$TARGET_DIGEST_NAME" "$TARGET_LIVE_NAME"
  } > "$rl_out" || die "write $rl_out failed"
}

write_live() {
  wl_tmp="$WORK/live-$TARGET_DIR.ergo"
  render_live "$wl_tmp"
  cp "$wl_tmp" "$TARGET_LIVE_PATH" || die "write $TARGET_LIVE_PATH failed"
}

check_target() {
  if ! compiler_here; then
    printf 'nativert-prebuilt: %s: built by %s; this host has %s: not checked here\n' "$TARGET_NAME" "$PINNED_CC" "$FOUND_CC"
    return 0
  fi
  ct_out=$TARGET_OUT
  ct_regen="go run ./scripts/nativert-prebuilt"
  if [ "$TARGET_HOSTED" = 1 ]; then
    ct_regen="sh compiler/nativert/prebuilt.sh --target $TARGET_NAME"
  fi
  [ -r "$ct_out" ] || die "$ct_out is missing or unreadable: run $ct_regen"
  ct_have_names=$(extract_spec strings "func $TARGET_NAMES_FUNC() []string" "$ct_out") || \
    die "$ct_out: unit list unreadable: run go run ./scripts/nativert-prebuilt"
  ct_have_csv=$(printf '%s\n' "$ct_have_names" | tr '\n' ',')
  ct_want_csv=$(printf '%s\n' "$TARGET_UNITS" | tr '\n' ',')
  if [ "$ct_have_csv" != "$ct_want_csv" ]; then
    if [ "$TARGET_MACONLY" = 1 ]; then
      ct_have_n=$(count_units "$ct_have_names")
      ct_want_n=$(count_units "$TARGET_UNITS")
      die "$ct_out lists $ct_have_n units and wants $ct_want_n: run go run ./scripts/nativert-prebuilt"
    fi
    die "$ct_out unit list differs from $TARGET_LIST_NAME: run $ct_regen"
  fi
  if [ "$TARGET_MACONLY" = 1 ]; then
    [ -r "$TARGET_LIVE_PATH" ] || die "$TARGET_LIVE_PATH is missing or unreadable: run go run ./scripts/nativert-prebuilt"
    ct_live_want="$WORK/live-want-$TARGET_DIR.ergo"
    render_live "$ct_live_want"
    if ! cmp -s "$TARGET_LIVE_PATH" "$ct_live_want"; then
      die "$TARGET_LIVE_PATH does not hold the live SHA-256 of the declared $TARGET_NAME sources: run go run ./scripts/nativert-prebuilt"
    fi
    if [ "$MAC_BUILD_HOST" != 1 ]; then
      ct_recorded=$(
        awk -v pre="let $TARGET_DIGEST_NAME = \"" '
          index($0, pre) == 1 {
            rest = substr($0, length(pre) + 1)
            if (length(rest) >= 65 && substr(rest, 65, 1) == "\"") {
              hex = substr(rest, 1, 64)
              if (hex ~ /^[0-9a-f]+$/) { print hex; exit }
            }
          }' "$ct_out"
      )
      if [ -z "$ct_recorded" ]; then
        die "$ct_out records no well-formed $TARGET_DIGEST_NAME: run go run ./scripts/nativert-prebuilt -target $TARGET_NAME on a darwin/arm64 Mac"
      fi
      ct_live_hash=$(sources_sha256 "$SPEC_NVDIR") || exit 1
      if [ "$ct_recorded" != "$ct_live_hash" ]; then
        printf 'nativert-prebuilt: stale %s: recorded %s, live %s: %s builds are refused until a Mac rebuilds the table (go run ./scripts/nativert-prebuilt -target %s)\n' \
          "$TARGET_NAME" "$ct_recorded" "$ct_live_hash" "$TARGET_NAME" "$TARGET_NAME"
      fi
      return 0
    fi
  fi
  if [ "$TARGET_SHARED" = 1 ]; then
    ct_flags_line=$(flags_line)
    if ! grep -Fq -- "let PrebuiltFlags = \"$ct_flags_line\"" "$ct_out"; then
      die "$ct_out flags differ from FreestandingFlags() in nativert.ergo: run go run ./scripts/nativert-prebuilt"
    fi
    ct_hash=$(sources_sha256 "$SPEC_NVDIR") || exit 1
    if ! grep -Fq -- "let PrebuiltSourcesSHA256 = \"$ct_hash\"" "$ct_out"; then
      die "$ct_out PrebuiltSourcesSHA256 differs from Headers()+Freestanding() on disk: run go run ./scripts/nativert-prebuilt"
    fi
  fi
  ct_want="$WORK/want-$TARGET_DIR.ergo"
  render_target "$ct_want"
  if ! cmp -s "$ct_out" "$ct_want"; then
    die "$ct_out is stale: run $ct_regen"
  fi
}

write_target() {
  if ! compiler_here; then
    die "$TARGET_NAME tables are built by $PINNED_CC; this host has $FOUND_CC: not written"
  fi
  wt_tmp="$WORK/out-$TARGET_DIR.ergo"
  render_target "$wt_tmp"
  cp "$wt_tmp" "$TARGET_OUT" || die "write $TARGET_OUT failed"
}

make_fake_elf() {
  mf_path=$1
  mf_machine=$2
  mf_lo=$(printf '%03o' $((mf_machine % 256)))
  mf_hi=$(printf '%03o' $((mf_machine / 256)))
  mf_fmt="\\177\\105\\114\\106\\002\\001\\001\\000\\000\\000\\000\\000\\000\\000\\000\\000\\001\\000\\$mf_lo\\$mf_hi"
  printf "$mf_fmt" > "$mf_path" || return 1
  dd if=/dev/zero bs=1 count=44 >> "$mf_path" 2>/dev/null || return 1
}

make_fake_macho() {
  mf_path=$1
  mf_cpu=$2
  mf_type=$3
  mf_c0=$(printf '%03o' $((mf_cpu % 256)))
  mf_c1=$(printf '%03o' $(((mf_cpu / 256) % 256)))
  mf_c2=$(printf '%03o' $(((mf_cpu / 65536) % 256)))
  mf_c3=$(printf '%03o' $(((mf_cpu / 16777216) % 256)))
  mf_t0=$(printf '%03o' $((mf_type % 256)))
  mf_t1=$(printf '%03o' $(((mf_type / 256) % 256)))
  mf_t2=$(printf '%03o' $(((mf_type / 65536) % 256)))
  mf_t3=$(printf '%03o' $(((mf_type / 16777216) % 256)))
  mf_fmt="\\317\\372\\355\\376\\$mf_c0\\$mf_c1\\$mf_c2\\$mf_c3\\000\\000\\000\\000\\$mf_t0\\$mf_t1\\$mf_t2\\$mf_t3"
  printf "$mf_fmt" > "$mf_path" || return 1
  dd if=/dev/zero bs=1 count=16 >> "$mf_path" 2>/dev/null || return 1
}

expect_fail() {
  xf_dir=$1
  xf_needle=$2
  shift 2
  xf_log="$WORK/selftest-fail.log"
  if ( cd "$xf_dir" && sh "$SCRIPT" "$@" ) > "$xf_log" 2>&1; then
    die "self-test: expected failure matching '$xf_needle' but command passed: $*"
  fi
  if ! grep -Fq -- "$xf_needle" "$xf_log"; then
    cat "$xf_log" >&2
    die "self-test: failure output did not name '$xf_needle'"
  fi
}

self_test() {
  [ -d compiler/nativert ] || die "self-test must run from the repository root"
  ST="$WORK/selftest"
  mkdir -p "$ST/compiler" || die "mkdir selftest failed"
  cp -R compiler/nativert "$ST/compiler/nativert" || die "copy nativert tree failed"
  ORIG=$PWD/compiler/nativert

  # 1. --check passes on a clean copy.
  ST_LOG="$WORK/selftest-clean.log"
  if ! ( cd "$ST" && sh "$SCRIPT" --check ) > "$ST_LOG" 2>&1; then
    cat "$ST_LOG" >&2
    die "self-test: --check failed on clean copy"
  fi

  # 2 to 4 check the linux/amd64 table's drift, which only its pinned
  # compiler checks; elsewhere --check says so and passes (see 4b).
  load_spec compiler/nativert
  set_target linux/amd64
  if compiler_here; then
  # 2. A changed C source makes --check fail naming PrebuiltSourcesSHA256.
  printf '\n/* self-test source mutation */\n' >> "$ST/compiler/nativert/ergo_sys.c"
  expect_fail "$ST" PrebuiltSourcesSHA256 --check --target linux/amd64
  cp "$ORIG/ergo_sys.c" "$ST/compiler/nativert/ergo_sys.c"

  # 3. Unit-list drift from Freestanding(): added, removed, reordered.
  awk 'BEGIN { done = 0 }
    {
      print
      if (!done && index($0, "Source{Name: \"ergo_os.c\", Bytes: osC},") > 0) {
        print "\t\tSource{Name: \"ergo_extra.c\", Bytes: osC},"
        done = 1
      }
    }' "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: added-unit mutation failed"
  grep -Fq 'ergo_extra.c' "$WORK/nativert.mut" || die "self-test: added-unit mutation did not apply"
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "unit list differs from Freestanding()" --check --target linux/amd64

  awk 'index($0, "Source{Name: \"ergo_task.c\", Bytes: taskC},") > 0 { next } { print }' \
    "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: removed-unit mutation failed"
  if grep -Fq 'Source{Name: "ergo_task.c"' "$WORK/nativert.mut"; then
    die "self-test: removed-unit mutation did not apply"
  fi
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "unit list differs from Freestanding()" --check --target linux/amd64

  awk '
    index($0, "Source{Name: \"ergo_fs.c\", Bytes: fsC},") > 0 { fs = $0; next }
    index($0, "Source{Name: \"ergo_os.c\", Bytes: osC},") > 0 && fs != "" { print; print fs; fs = ""; next }
    { print }
  ' "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: reordered-unit mutation failed"
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "unit list differs from Freestanding()" --check --target linux/amd64

  # 4. Changed freestanding flags.
  sed 's/"-O2"/"-O3"/' "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: flags mutation failed"
  grep -Fq '"-O3"' "$WORK/nativert.mut" || die "self-test: flags mutation did not apply"
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "flags differ from FreestandingFlags()" --check --target linux/amd64
  cp "$ORIG/nativert.ergo" "$ST/compiler/nativert/nativert.ergo"
  fi

  # 4b. Under another compiler than the pinned one a linux table is not
  # written (exit 1) and --check says "not checked here" and passes.
  sed 's/Target: "linux\/amd64", Version: "[^"]*"/Target: "linux\/amd64", Version: "cc (self-test) 0.0"/' \
    "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: compiler pin mutation failed"
  grep -Fq 'cc (self-test) 0.0' "$WORK/nativert.mut" || die "self-test: compiler pin mutation did not apply"
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "linux/amd64 tables are built by cc (self-test) 0.0; this host has " --target linux/amd64
  cmp -s "$ORIG/prebuilt_linux_amd64.ergo" "$ST/compiler/nativert/prebuilt_linux_amd64.ergo" || \
    die "self-test: a refused write changed the linux/amd64 table"
  if ! ( cd "$ST" && sh "$SCRIPT" --check --target linux/amd64 ) > "$WORK/selftest-pin.log" 2>&1; then
    cat "$WORK/selftest-pin.log" >&2
    die "self-test: --check under another compiler failed"
  fi
  grep -Fq "linux/amd64: built by cc (self-test) 0.0; this host has " "$WORK/selftest-pin.log" || \
    die "self-test: --check under another compiler did not say it was not checked here"
  cp "$ORIG/nativert.ergo" "$ST/compiler/nativert/nativert.ergo"

  # 5. ELF e_machine validation accepts 62 (amd64) and 183 (arm64) for their
  # own target and rejects each for the other.
  make_fake_elf "$WORK/elf64-amd64.o" 62 || die "self-test: fake amd64 ELF failed"
  make_fake_elf "$WORK/elf64-arm64.o" 183 || die "self-test: fake arm64 ELF failed"
  validate_elf_object "$WORK/elf64-amd64.o" 62 linux/amd64 ergo_sys.c || \
    die "self-test: rejected valid amd64 ELF header"
  validate_elf_object "$WORK/elf64-arm64.o" 183 linux/arm64 ergo_sys.c || \
    die "self-test: rejected valid arm64 ELF header"
  if validate_elf_object "$WORK/elf64-arm64.o" 62 linux/amd64 ergo_sys.c 2> "$WORK/elf.err"; then
    die "self-test: accepted e_machine 183 as linux/amd64"
  fi
  grep -Fq 'e_machine is 183, but linux/amd64 objects are 62' "$WORK/elf.err" || \
    die "self-test: wrong amd64 e_machine error text"
  if validate_elf_object "$WORK/elf64-amd64.o" 183 linux/arm64 ergo_sys.c 2> "$WORK/elf.err"; then
    die "self-test: accepted e_machine 62 as linux/arm64"
  fi
  grep -Fq 'e_machine is 62, but linux/arm64 objects are 183' "$WORK/elf.err" || \
    die "self-test: wrong arm64 e_machine error text"

  # 6. The live digest is written on every host; a darwin/arm64 Mac also
  # writes the table, byte-identical to the checked-in files.
  rm -f "$ST/compiler/nativert/prebuilt_darwin_arm64_live.ergo"
  if [ "$MAC_BUILD_HOST" = 1 ]; then
    rm -f "$ST/compiler/nativert/prebuilt_darwin_arm64.ergo"
  fi
  if ( cd "$ST" && sh "$SCRIPT" --target darwin/arm64 ) > "$WORK/selftest-darwin-write.log" 2>&1; then
    [ "$MAC_BUILD_HOST" = 1 ] || die "self-test: --target darwin/arm64 succeeded off a darwin/arm64 Mac"
  else
    if [ "$MAC_BUILD_HOST" = 1 ]; then
      cat "$WORK/selftest-darwin-write.log" >&2
      die "self-test: --target darwin/arm64 failed on a darwin/arm64 Mac"
    fi
    grep -Fq "darwin/arm64 can only be built on a darwin/arm64 Mac" "$WORK/selftest-darwin-write.log" || \
      die "self-test: off-Mac darwin/arm64 write failed without the Mac-only message"
  fi
  cmp -s "$ORIG/prebuilt_darwin_arm64_live.ergo" "$ST/compiler/nativert/prebuilt_darwin_arm64_live.ergo" || \
    die "self-test: written live digest differs from the checked-in one"
  if [ "$MAC_BUILD_HOST" = 1 ]; then
    cmp -s "$ORIG/prebuilt_darwin_arm64.ergo" "$ST/compiler/nativert/prebuilt_darwin_arm64.ergo" || \
      die "self-test: written darwin/arm64 table differs from the checked-in one"
  fi

  # 7. A changed darwin unit source makes --check fail naming the live file.
  printf '\n/* self-test darwin source mutation */\n' >> "$ST/compiler/nativert/ergo_os_darwin.c"
  expect_fail "$ST" "prebuilt_darwin_arm64_live.ergo does not hold the live SHA-256" --check --target darwin/arm64
  cp "$ORIG/ergo_os_darwin.c" "$ST/compiler/nativert/ergo_os_darwin.c"

  # 8. A Freestanding() unit the darwin table lacks makes --check name the
  # unit counts.
  st_darwin_units=$(extract_spec strings "func prebuiltDarwinArm64Names() []string" "$ORIG/prebuilt_darwin_arm64.ergo") || \
    die "self-test: cannot read checked-in darwin unit list"
  st_have_n=$(count_units "$st_darwin_units")
  st_want_n=$((st_have_n + 1))
  awk 'BEGIN { done = 0 }
    {
      print
      if (!done && index($0, "Source{Name: \"ergo_os.c\", Bytes: osC},") > 0) {
        print "\t\tSource{Name: \"ergo_extra.c\", Bytes: osC},"
        done = 1
      }
    }' "$ORIG/nativert.ergo" > "$WORK/nativert.mut" || die "self-test: added-unit mutation failed"
  cp "$WORK/nativert.mut" "$ST/compiler/nativert/nativert.ergo"
  expect_fail "$ST" "prebuilt_darwin_arm64.ergo lists $st_have_n units and wants $st_want_n" --check --target darwin/arm64
  cp "$ORIG/nativert.ergo" "$ST/compiler/nativert/nativert.ergo"

  # 9. Mach-O validation accepts CPU_TYPE_ARM64 with MH_OBJECT and rejects
  # another cputype or filetype.
  make_fake_macho "$WORK/macho-arm64.o" 16777228 1 || die "self-test: fake arm64 Mach-O failed"
  validate_macho_object "$WORK/macho-arm64.o" 16777228 darwin/arm64 ergo_sys.c || \
    die "self-test: rejected valid arm64 Mach-O header"
  make_fake_macho "$WORK/macho-x86.o" 16777223 1 || die "self-test: fake x86 Mach-O failed"
  if validate_macho_object "$WORK/macho-x86.o" 16777228 darwin/arm64 ergo_sys.c 2> "$WORK/macho.err"; then
    die "self-test: accepted cputype 0x1000007 as darwin/arm64"
  fi
  grep -Fq 'cputype is 0x1000007, but darwin/arm64 objects are 0x100000c' "$WORK/macho.err" || \
    die "self-test: wrong Mach-O cputype error text"
  make_fake_macho "$WORK/macho-exec.o" 16777228 2 || die "self-test: fake executable Mach-O failed"
  if validate_macho_object "$WORK/macho-exec.o" 16777228 darwin/arm64 ergo_sys.c 2> "$WORK/macho.err"; then
    die "self-test: accepted Mach-O filetype 2 as MH_OBJECT"
  fi
  grep -Fq 'Mach-O filetype is 2, but darwin/arm64 objects are MH_OBJECT (1)' "$WORK/macho.err" || \
    die "self-test: wrong Mach-O filetype error text"
  printf '%s\n' "nativert-prebuilt: self-test ok"
}

main() {
  check=0
  selftest=0
  sel=
  while [ $# -gt 0 ]; do
    case "$1" in
      --check|-check)
        check=1
        shift
        ;;
      --self-test|-self-test)
        selftest=1
        shift
        ;;
      --target|-target)
        [ $# -ge 2 ] || die "flag needs an argument: $1"
        sel=$2
        shift 2
        ;;
      --target=*|-target=*)
        sel=${1#*=}
        shift
        ;;
      --)
        shift
        break
        ;;
      -*)
        die "flag provided but not defined: $1"
        ;;
      *)
        die "unexpected argument: $1"
        ;;
    esac
  done
  [ $# -eq 0 ] || die "unexpected argument: $1"

  WORK=$(mktemp -d "${TMPDIR:-/tmp}/nativert-prebuilt-XXXXXX") || die "mktemp failed"
  trap cleanup 0
  trap 'cleanup; exit 1' 1 2 3 15

  if [ "$selftest" = 1 ]; then
    self_test
    return 0
  fi

  if [ -z "$sel" ] || [ "$sel" = all ]; then
    if [ "$MAC_BUILD_HOST" = 1 ]; then
      TARGET_LIST="darwin/arm64"
    elif [ "$check" = 1 ]; then
      # The Mac-only table cannot be rebuilt here: its drift is reported
      # before the Linux tables a Linux host can rebuild.
      TARGET_LIST="darwin/arm64 linux/amd64 linux/amd64-hosted linux/arm64 linux/arm64-hosted"
    else
      TARGET_LIST="linux/amd64 linux/amd64-hosted linux/arm64 linux/arm64-hosted darwin/arm64"
    fi
  else
    case "$sel" in
      linux/amd64|linux/amd64-hosted|linux/arm64|linux/arm64-hosted|darwin/arm64)
        TARGET_LIST=$sel
        ;;
      *)
        die "unknown -target \"$sel\" (want linux/amd64, linux/amd64-hosted, linux/arm64, linux/arm64-hosted, darwin/arm64, or none for every table)"
        ;;
    esac
  fi

  load_spec compiler/nativert
  for t in $TARGET_LIST; do
    set_target "$t"
    select_units
    if [ "$check" = 1 ]; then
      check_target
    else
      if [ "$TARGET_MACONLY" = 1 ]; then
        write_live
        if [ "$MAC_BUILD_HOST" != 1 ]; then
          if [ "$sel" = "$TARGET_NAME" ]; then
            die "$TARGET_NAME can only be built on a darwin/arm64 Mac (this host is $HOST_NAME)"
          fi
          printf 'nativert-prebuilt: skipping %s: built only on a darwin/arm64 Mac\n' "$TARGET_NAME" >&2
          continue
        fi
      fi
      write_target
    fi
  done
  return 0
}

main "$@"
