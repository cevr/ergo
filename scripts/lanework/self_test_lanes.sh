#!/bin/sh
# self_test_lanes.sh: checks lanework.sh create, env and push against a
# main checkout, a work base and a fake work tool: push reaches the main
# checkout through its path, create guards only origin, every lane shares
# one Go cache, a cache a clone would copy is refused, create trims the
# cache over its bound, and a lane's env puts go.mod's Go first on PATH
# with GOROOT (cases 1 to 6, the go route, with a fake go); with go off
# PATH or ERGO_ROUTE not go, a lane's env names only the shared Ergo cache
# and warm runs scripts/build-ergo.sh and no go (cases 7 and 8). It runs
# with no go on PATH: every go it calls is the fixture's fake.
set -eu

tmp=
cleanup() {
  if [ -n "$tmp" ]; then
    rm -rf "$tmp"
  fi
}
trap cleanup 0 1 2 15

if ! command -v jq >/dev/null 2>&1; then
  printf 'self_test_lanes: skip (lanework.sh needs jq)\n'
  exit 0
fi

tmp=$(mktemp -d "${TMPDIR:-/tmp}/lanework-lanes.XXXXXX")

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
lanework_sh=$here/lanework.sh

fail() {
  printf 'self_test_lanes: %s\n' "$*" >&2
  exit 1
}

GIT_AUTHOR_NAME=t
GIT_AUTHOR_EMAIL=t@t
GIT_COMMITTER_NAME=t
GIT_COMMITTER_EMAIL=t@t
GIT_CONFIG_GLOBAL=/dev/null
GIT_CONFIG_NOSYSTEM=1
export GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM

g() {
  d=$1
  shift
  git --no-optional-locks -C "$d" "$@"
}

# nogo_path is PATH without each folder that holds a go command.
nogo_path=
old_ifs=$IFS
IFS=:
for d in $PATH; do
  [ -n "$d" ] && [ ! -x "$d/go" ] || continue
  nogo_path=${nogo_path:+$nogo_path:}$d
done
IFS=$old_ifs
PATH=$nogo_path
export PATH
command -v go >/dev/null 2>&1 && fail "go is still on PATH: $(command -v go)"
for c in git jq awk flock systemd-run; do
  command -v "$c" >/dev/null 2>&1 || fail "no $c on PATH without go"
done

lanework() {
  d=$1
  shift
  (cd "$d" && sh "$lanework_sh" "$@")
}

# new_fixture makes a main checkout, a work base cloned from it, and the
# fake work tool, with the lane environment pointed at them. The fake work
# tool clones the base into a lane on the branch and, as work does, puts
# the guard on every remote of the clone.
new_fixture() {
  guard=$1
  fdir=$(mktemp -d "$tmp/f.XXXXXX")
  fmain=$fdir/main
  fsrc=$fdir/src
  fwork=$fdir/work
  unset LANE_GOCACHE_MAX_GIB LANE_GO_BIN GOMODCACHE ERGO_ROUTE 2>/dev/null || true
  ERGO_WORK_SOURCE=$fsrc
  ERGO_MAIN_CHECKOUT=$fmain
  WORK=$fwork
  LANE_MIN_FREE_GIB=0
  LANE_GOCACHE=$fdir/gocache
  LANE_ERGO_CACHE=$fdir/ergocache
  export ERGO_WORK_SOURCE ERGO_MAIN_CHECKOUT WORK LANE_MIN_FREE_GIB LANE_GOCACHE LANE_ERGO_CACHE
  # The fake go answers go env as a go would and logs every other call.
  mkdir -p "$fdir/fakego"
  {
    printf '%s\n' '#!/bin/sh'
    printf 'dir=%s\n' "$fdir"
    printf '%s\n' \
      'case "$1 ${2:-}" in' \
      '"env GOROOT") echo "$dir/goroot" ;;' \
      '"env GOMODCACHE") echo "${GOMODCACHE:-$dir/gomod}" ;;' \
      '"env GOOS") echo fakeos ;;' \
      '"env GOARCH") echo fakearch ;;' \
      '*) echo "go $*" >> "$dir/go-calls" ;;' \
      'esac'
  } > "$fdir/fakego/go"
  chmod 755 "$fdir/fakego/go"
  PATH=$fdir/fakego:$nogo_path
  export PATH
  {
    printf '%s\n' '#!/bin/sh' 'set -eu'
    printf 'dir=%s\n' "$fdir"
    printf '%s\n' \
      'if [ "$1 ${2:-} ${3:-}" = "doctor -here -fix" ] && [ -f "$dir/doctor-writes" ]; then' \
      '  git config merge.ergo-lines.driver "$(cat "$dir/doctor-writes")"' \
      '  exit 0' \
      'fi' \
      'case "$2" in' \
      'list)' \
      "  printf '['" \
      '  sep=' \
      '  if [ -f "$dir/lanes" ]; then' \
      '    while read -r p; do' \
      '      printf '"'"'%s{"name":"%s","id":"id-%s","path":"%s","state":{"_tag":"Active"}}'"'"' "$sep" "$(basename "$p")" "$(basename "$p")" "$p"' \
      '      sep=,' \
      '    done < "$dir/lanes"' \
      '  fi' \
      "  printf ']\\n'" \
      '  ;;' \
      'new)' \
      '  path=$dir/lanes-dir/$7' \
      '  git clone -q "$PWD" "$path"' \
      '  git -C "$path" checkout -q -b "$4" "$6"' \
      '  git -C "$path" remote add main-checkout "$(git config remote.main-checkout.url)"' \
      '  for r in origin main-checkout; do git -C "$path" config "remote.$r.pushurl" '"$guard"'; done' \
      '  echo "$path" >> "$dir/lanes"' \
      "  printf '{\"path\":\"%s\"}\\n' \"\$path\"" \
      '  ;;' \
      'esac'
  } > "$fwork"
  chmod 755 "$fwork"
  g "$fdir" init -q -b main "$fmain"
  g "$fmain" commit -q --allow-empty -m base
  g "$fdir" clone -q "$fmain" "$fsrc"
  g "$fsrc" remote add main-checkout "$fmain"
  : > "$fsrc/work.toml"
}

# 1. push reaches the main checkout of a guarded lane and keeps origin's
# guard.
for guard in no-push:workspaces-never-push-origin no-push:lanes-never-push-origin; do
  new_fixture "$guard"
  flane=$fdir/lanes-dir/lane-a
  (cd "$fsrc" && "$fwork" --json new -branch lane-a -from main lane-a) >/dev/null 2>&1 ||
    fail "$guard: fake work new failed"
  g "$flane" commit -q --allow-empty -m work
  if ! out=$(lanework "$flane" push 2>&1); then
    fail "$guard: push from a guarded lane: $out"
  fi
  got=$(g "$fmain" rev-parse refs/heads/lane-a)
  want=$(g "$flane" rev-parse HEAD)
  [ "$got" = "$want" ] ||
    fail "$guard: the main checkout's lane-a is $got; want the lane's head $want"
  got=$(g "$flane" config remote.origin.pushurl)
  [ "$got" = "$guard" ] ||
    fail "$guard: push changed origin's guard to $got"
done

# 2. create leaves only origin guarded: a plain git push reaches the main
# checkout.
new_fixture "no-push:workspaces-never-push-origin"
if ! out=$(lanework "$fdir" create lane-b main 2>&1); then
  fail "create: $out"
fi
flane=$(printf '%s\n' "$out" | tail -n 1)
got=$(g "$flane" config remote.origin.pushurl)
case "$got" in
  no-push:*) ;;
  *) fail "origin's push URL is $got; want a no-push guard" ;;
esac
g "$flane" commit -q --allow-empty -m work
g "$flane" push -q
got=$(g "$fmain" rev-parse refs/heads/lane-b)
want=$(g "$flane" rev-parse HEAD)
[ "$got" = "$want" ] ||
  fail "a plain git push left the main checkout's lane-b at $got; want $want"

# 3. two lanes share one Go cache, and env regenerates the same.
new_fixture "no-push:workspaces-never-push-origin"
cache_want="export GOCACHE=$fdir/gocache"
lanes=
for name in lane-a lane-b; do
  if ! out=$(lanework "$fdir" create "$name" main 2>&1); then
    fail "create $name: $out"
  fi
  lanes="$lanes $(printf '%s\n' "$out" | tail -n 1)"
done
for flane in $lanes; do
  envf=$flane/.git/lane.env
  [ -f "$envf" ] || fail "$flane: no lane.env"
  if ! grep -Fxq "$cache_want" "$envf"; then
    fail "$flane's lane.env is: $(cat "$envf"); want line $cache_want"
  fi
  if ! out=$(lanework "$flane" env 2>&1); then
    fail "env in $flane: $out"
  fi
  if ! printf '%s\n' "$out" | grep -Fxq "$cache_want"; then
    fail "env in $flane is: $out; want line $cache_want"
  fi
done
[ -d "$fdir/gocache" ] || fail "the shared cache's folder is missing"

# 4. create refuses a shared cache a clone or snapshot would copy.
new_fixture "no-push:workspaces-never-push-origin"
for cache in gocache "$fdir/x/../src/c" "$fsrc/.git/gocache" "$fdir/.work/src/gocache"; do
  LANE_GOCACHE=$cache
  export LANE_GOCACHE
  if out=$(lanework "$fdir" create lane-c main 2>&1); then
    fail "create with GOCACHE $cache succeeded: $out; want a refusal of the cache"
  fi
  case "$out" in
    *"shared Go cache"*) ;;
    *) fail "create with GOCACHE $cache: $out; want a refusal of the cache" ;;
  esac
  if [ -e "$fdir/lanes" ]; then
    fail "create with GOCACHE $cache made a lane"
  fi
done

# 5. create keeps every entry under its bound; over it, trims entries
# unused the longest, keeps one used an hour ago and the cache's own files.
new_fixture "no-push:workspaces-never-push-origin"
fcache=$fdir/gocache
mkdir -p "$fcache/ab" "$fcache/cd" "$fcache/ef"
printf 'entry' > "$fcache/ab/old-d"
printf 'entry' > "$fcache/cd/hour-d"
printf 'entry' > "$fcache/trim.txt"
printf 'entry' > "$fcache/README"
printf 'entry' > "$fcache/ef/fresh-a"
now=$(date +%s)
abs_time() {
  if date -d "@$1" +%Y%m%d%H%M >/dev/null 2>&1; then
    date -d "@$1" +%Y%m%d%H%M
  else
    date -r "$1" +%Y%m%d%H%M
  fi
}
touch -t "$(abs_time $((now - 6 * 24 * 3600)))" "$fcache/ab/old-d"
touch -t "$(abs_time $((now - 3600)))" "$fcache/cd/hour-d"
touch -t "$(abs_time $((now - 6 * 24 * 3600)))" "$fcache/trim.txt"
touch -t "$(abs_time $((now - 6 * 24 * 3600)))" "$fcache/README"
touch -t "$(abs_time "$now")" "$fcache/ef/fresh-a"
LANE_GOCACHE_MAX_GIB=40
export LANE_GOCACHE_MAX_GIB
if ! out=$(lanework "$fdir" create lane-d main 2>&1); then
  fail "create under the bound: $out"
fi
for n in ab/old-d cd/hour-d trim.txt README ef/fresh-a; do
  [ -f "$fcache/$n" ] || fail "after create under the bound, $n is missing"
done
LANE_GOCACHE_MAX_GIB=0
export LANE_GOCACHE_MAX_GIB
if ! out=$(lanework "$fdir" create lane-e main 2>&1); then
  fail "create over the bound: $out"
fi
for n in cd/hour-d trim.txt README ef/fresh-a; do
  [ -f "$fcache/$n" ] || fail "after the trim, $n is missing"
done
[ ! -e "$fcache/ab/old-d" ] || fail "after the trim, ab/old-d is still there"

# 6. a lane's env puts go.mod's toolchain Go first on PATH, or LANE_GO_BIN,
# with GOROOT the folder above its bin.
new_fixture "no-push:workspaces-never-push-origin"
printf 'module m\n\ngo 9.9\n\ntoolchain go9.9.9\n' > "$fsrc/go.mod"
mod=$fdir/mod
goos=fakeos
goarch=fakearch
toolchain=$mod/golang.org/toolchain@v0.0.1-go9.9.9.$goos-$goarch/bin
other=$fdir/other-go/bin
for d in "$toolchain" "$other"; do
  mkdir -p "$d"
  printf '#!/bin/sh\n' > "$d/go"
  chmod 755 "$d/go"
done
GOMODCACHE=$mod
export GOMODCACHE
lane_env_case() {
  lname=$1
  over=$2
  want=$3
  LANE_GO_BIN=$over
  export LANE_GO_BIN
  if ! out=$(lanework "$fdir" create "$lname" main 2>&1); then
    fail "create $lname: $out"
  fi
  flane=$(printf '%s\n' "$out" | tail -n 1)
  envf=$flane/.git/lane.env
  [ -f "$envf" ] || fail "$lname: no lane.env"
  exp_path="export PATH=$want:\$PATH GOTOOLCHAIN=local"
  exp_root="export GOROOT=$(dirname "$want")"
  if ! grep -Fxq "$exp_path" "$envf"; then
    fail "$lname's lane.env is: $(cat "$envf"); want line $exp_path"
  fi
  if ! grep -Fxq "$exp_root" "$envf"; then
    fail "$lname's lane.env is: $(cat "$envf"); want line $exp_root"
  fi
}
lane_env_case lane-f "" "$toolchain"
lane_env_case lane-g "$other" "$other"

# 7. off the go route a lane's env is the shared Ergo cache and umask
# alone: with ERGO_ROUTE=native and go on PATH, and with ERGO_ROUTE unset
# and no go on PATH.
for how in flag nogo; do
  new_fixture "no-push:workspaces-never-push-origin"
  if [ "$how" = flag ]; then
    ERGO_ROUTE=native
    export ERGO_ROUTE
  else
    PATH=$nogo_path
    export PATH
  fi
  if ! out=$(lanework "$fdir" create "lane-n-$how" main 2>&1); then
    fail "$how: create off the go route: $out"
  fi
  flane=$(printf '%s\n' "$out" | tail -n 1)
  want=$(printf 'export ERGO_CACHE=%s\numask 022' "$fdir/ergocache")
  got=$(cat "$flane/.git/lane.env")
  [ "$got" = "$want" ] || fail "$how: lane.env off the go route is: $got; want: $want"
  [ -d "$fdir/ergocache" ] || fail "$how: the shared Ergo cache's folder is missing"
  [ ! -e "$fdir/gocache" ] || fail "$how: create off the go route made the Go cache"
  [ ! -e "$fdir/go-calls" ] || fail "$how: create off the go route ran go: $(cat "$fdir/go-calls")"
done

# 8. warm off the go route runs scripts/build-ergo.sh in the source with
# the shared Ergo cache, and no go.
new_fixture "no-push:workspaces-never-push-origin"
ERGO_ROUTE=native
export ERGO_ROUTE
mkdir -p "$fsrc/scripts"
printf 'printf "%%s\\n" "$ERGO_CACHE" > "%s/built"\n' "$fdir" > "$fsrc/scripts/build-ergo.sh"
if ! out=$(lanework "$fdir" warm 2>&1); then
  fail "warm off the go route: $out"
fi
[ -f "$fdir/built" ] || fail "warm off the go route did not run scripts/build-ergo.sh: $out"
got=$(cat "$fdir/built")
[ "$got" = "$fdir/ergocache" ] || fail "warm ran scripts/build-ergo.sh with ERGO_CACHE $got; want $fdir/ergocache"
[ ! -e "$fdir/go-calls" ] || fail "warm off the go route ran go: $(cat "$fdir/go-calls")"
unset ERGO_ROUTE

printf 'self_test_lanes: ok\n'
