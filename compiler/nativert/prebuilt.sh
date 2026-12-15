#!/bin/sh
# prebuilt.sh compiles compiler/nativert's freestanding C units to
# deterministic ELF64 .o objects and writes them as generated hex byte
# tables, one per target: compiler/nativert/prebuilt_linux_amd64.ergo and
# compiler/nativert/prebuilt_linux_arm64.ergo. It mirrors
# scripts/nativert-prebuilt/main.go: the header list, freestanding unit list
# and compiler flags are read from compiler/nativert/nativert.ergo
# (Headers(), Freestanding(), FreestandingFlags()). Run from the repository
# root:
#
#   sh compiler/nativert/prebuilt.sh                      # write both tables
#   sh compiler/nativert/prebuilt.sh --target linux/arm64 # write one table
#   sh compiler/nativert/prebuilt.sh --check              # exit 1 if stale
#   sh compiler/nativert/prebuilt.sh --self-test          # generator self test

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

# set_target configures the global target variables for one platform.
set_target() {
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
      ;;
    *)
      die "no target $1"
      ;;
  esac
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
# quoted string literals.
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

load_spec() {
  ls_nvdir=$1
  ls_path="$ls_nvdir/nativert.ergo"
  [ -r "$ls_path" ] || die "read $ls_path: no such file"
  SPEC_HEADERS=$(extract_spec names "func Headers() []Source" "$ls_path") || die "$ls_path: Headers() extraction failed"
  SPEC_UNITS=$(extract_spec names "func Freestanding() []Source" "$ls_path") || die "$ls_path: Freestanding() extraction failed"
  SPEC_FLAGS=$(extract_spec strings "func FreestandingFlags() []string" "$ls_path") || die "$ls_path: FreestandingFlags() extraction failed"
  SPEC_NVDIR=$ls_nvdir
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
      for ss_name in $SPEC_UNITS; do
        ss_file="$ss_nvdir/$ss_name"
        [ -r "$ss_file" ] || { printf 'nativert-prebuilt: read %s: no such file\n' "$ss_file" >&2; exit 1; }
        ss_size=$(wc -c < "$ss_file" | tr -d '[:space:]')
        printf '%s\000%s\000' "$ss_name" "$ss_size"
        cat "$ss_file"
      done
    } | sha256sum | cut -d' ' -f1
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
  for bfl_f in $SPEC_FLAGS; do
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

render_target() {
  rt_out=$1
  rt_nvdir=$SPEC_NVDIR
  rt_hash=$(sources_sha256 "$rt_nvdir") || exit 1
  rt_cc=$(look_tool "$TARGET_CC") || die "$TARGET_NAME needs $TARGET_CC on the PATH"
  rt_ccdir=$(mktemp -d "$WORK/cc.XXXXXX") || die "mktemp failed"
  for rt_name in $SPEC_HEADERS; do
    cp "$rt_nvdir/$rt_name" "$rt_ccdir/$rt_name" || die "copy header $rt_name failed"
  done
  for rt_name in $SPEC_UNITS; do
    cp "$rt_nvdir/$rt_name" "$rt_ccdir/$rt_name" || die "read $rt_name failed"
    rt_src="$rt_ccdir/$rt_name"
    rt_base=${rt_name%.c}
    rt_obj="$rt_ccdir/$rt_base.o"
    if ! env -i PATH="$toolPATH" LC_ALL=C "$rt_cc" $SPEC_FLAGS ${TARGET_FLAGS:-} \
      "-frandom-seed=nativert:$rt_name" "-ffile-prefix-map=$rt_ccdir=." \
      -c -o "$rt_obj" "$rt_src"; then
      die "$TARGET_CC $rt_name: compile failed"
    fi
    validate_elf_object "$rt_obj" "$TARGET_MACHINE" "$TARGET_NAME" "$rt_name" || exit 1
  done

  rt_regen="go run ./scripts/nativert-prebuilt"
  if [ "$TARGET_SHARED" != 1 ]; then
    rt_regen="$rt_regen -target $TARGET_NAME"
  fi
  rt_flags_line=$(flags_line)

  {
    printf '%s\n' "// Code generated by scripts/nativert-prebuilt; DO NOT EDIT."
    printf '//\n'
    printf '// Precompiled deterministic %s ELF64 freestanding runtime objects\n' "$TARGET_NAME"
    printf '%s\n' "// stored as hex string literals (lowered directly to .rodata OStr in nb2"
    printf '%s\n' "// without requiring embed.File lowering). Regenerate with:"
    printf '//\n'
    printf '//\t%s\n\n' "$rt_regen"
    if [ "$TARGET_SHARED" = 1 ]; then
      printf '%s\n' "// PrebuiltSourcesSHA256 is the SHA-256 of Headers() and Freestanding() C sources."
      printf 'let PrebuiltSourcesSHA256 = "%s"\n\n' "$rt_hash"
      printf '%s\n' "// PrebuiltFlags is the pinned compiler flag line used to build each unit."
      printf 'let PrebuiltFlags = "%s"\n\n' "$rt_flags_line"
    fi
    printf '// %s are the freestanding C unit names in link order.\n' "$TARGET_NAMES_FUNC"
    printf 'func %s() []string {\n' "$TARGET_NAMES_FUNC"
    printf '\t[]string{\n'
    for rt_name in $SPEC_UNITS; do
      printf '\t\t"%s",\n' "$rt_name"
    done
    printf '\t}\n}\n\n'
    printf '// %s returns the deterministic precompiled %s ELF64\n' "$TARGET_OBJS_FUNC" "$TARGET_NAME"
    printf "%s\n" "// objects for Freestanding(), one relocatable .o unit per C file so objfmt's"
    printf '%s\n' "// archive rule drops unreached units."
    printf 'func %s() [][]byte {\n' "$TARGET_OBJS_FUNC"
    printf '\t[][]byte{\n'
    for rt_name in $SPEC_UNITS; do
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
    for rt_name in $SPEC_UNITS; do
      rt_base=${rt_name%.c}
      rt_obj="$rt_ccdir/$rt_base.o"
      rt_fn=$(unit_func_name "$TARGET_OBJ_PREFIX" "$rt_name")
      rt_size=$(wc -c < "$rt_obj" | tr -d '[:space:]')
      rt_sum=$(sha256sum "$rt_obj" | cut -d' ' -f1)
      rt_hex=$(od -An -v -tx1 "$rt_obj" | tr -d ' \t\r\n')
      printf '\n// %s (%s bytes, sha256 %s)\n' "$rt_name" "$rt_size" "$rt_sum"
      printf 'func %s() string { "%s" }\n' "$rt_fn" "$rt_hex"
    done
  } > "$rt_out" || die "write $rt_out failed"
}

check_target() {
  ct_out=$TARGET_OUT
  [ -r "$ct_out" ] || die "$ct_out is missing or unreadable: run go run ./scripts/nativert-prebuilt"
  ct_have_names=$(extract_spec strings "func $TARGET_NAMES_FUNC() []string" "$ct_out") || \
    die "$ct_out: unit list unreadable: run go run ./scripts/nativert-prebuilt"
  ct_have_csv=$(printf '%s\n' "$ct_have_names" | tr '\n' ',')
  ct_want_csv=$(printf '%s\n' "$SPEC_UNITS" | tr '\n' ',')
  if [ "$ct_have_csv" != "$ct_want_csv" ]; then
    die "$ct_out unit list differs from Freestanding() in nativert.ergo: run go run ./scripts/nativert-prebuilt"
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
    die "$ct_out is stale: run go run ./scripts/nativert-prebuilt"
  fi
}

write_target() {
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
    TARGET_LIST="linux/amd64 linux/arm64"
  else
    case "$sel" in
      linux/amd64|linux/arm64)
        TARGET_LIST=$sel
        ;;
      *)
        die "unknown -target \"$sel\" (want linux/amd64, linux/arm64, or none for every table)"
        ;;
    esac
  fi

  load_spec compiler/nativert
  for t in $TARGET_LIST; do
    set_target "$t"
    if [ "$check" = 1 ]; then
      check_target
    else
      write_target
    fi
  done
  return 0
}

main "$@"
