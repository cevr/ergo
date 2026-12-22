#!/bin/sh
# self_test_drivers.sh: checks lanework.sh trial and drivers against
# .gitattributes merge-driver tables and a fake work doctor -here -fix.
# Runs under sh with only git; writes no configuration into a clone
# except through drivers.
set -eu

tmp=
cleanup() {
  [ -n "$tmp" ] && rm -rf "$tmp"
}
trap cleanup 0 1 2 15
tmp=$(mktemp -d "${TMPDIR:-/tmp}/lanework-drivers.XXXXXX")

here=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
lanework_sh=$here/lanework.sh

fail() {
  printf 'self_test_drivers: %s\n' "$*" >&2
  exit 1
}

# The fixture's environment: fixed Git identity, no user or system
# configuration, and the fake work tool.
GIT_AUTHOR_NAME=t
GIT_AUTHOR_EMAIL=t@t
GIT_COMMITTER_NAME=t
GIT_COMMITTER_EMAIL=t@t
GIT_CONFIG_GLOBAL=/dev/null
GIT_CONFIG_NOSYSTEM=1
LANE_MIN_FREE_GIB=0
export GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM LANE_MIN_FREE_GIB

fixture_attributes='# By hand, once per clone:
#
#   for c in lines; do
#     git config merge.ergo-$c.name "work merge-file $c"
#     git config merge.ergo-$c.driver "sort -u %A %B -o %A # $c"
#   done
ledger.txt merge=ergo-lines
'

g() {
  d=$1
  shift
  git --no-optional-locks -C "$d" "$@"
}

write() {
  f=$1
  text=$2
  printf '%s' "$text" > "$f"
}

# new_fixture makes a main checkout and a fake work tool in a fresh folder,
# setting fdir and main.
new_fixture() {
  fdir=$(mktemp -d "$tmp/f.XXXXXX")
  main=$fdir/main
  work=$fdir/work
  # The fake work tool answers work doctor -here -fix: when the fixture
  # holds doctor-writes, it sets the driver in the current clone.
  {
    printf '%s\n' '#!/bin/sh' 'set -eu'
    printf 'dir=%s\n' "$fdir"
    printf '%s\n' 'if [ "$1 ${2:-} ${3:-}" = "doctor -here -fix" ] && [ -f "$dir/doctor-writes" ]; then'
    printf '%s\n' '  git config merge.ergo-lines.driver "$(cat "$dir/doctor-writes")"'
    printf '%s\n' '  exit 0' 'fi' 'exit 0'
  } > "$work"
  chmod 755 "$work"
  g "$fdir" init -q -b main "$main"
  g "$main" commit -q --allow-empty -m base
  export WORK="$work" ERGO_WORK_SOURCE="$main" ERGO_MAIN_CHECKOUT="$main"
  export LANE_GOCACHE="$fdir/gocache"
}

# diverge commits, in the main checkout, an attributes table naming the
# ergo-lines driver, a ledger, and branches x and y that add a line to it
# and change other.txt when asked.
diverge() {
  other_x=$1
  other_y=$2
  write "$main/.gitattributes" "$fixture_attributes"
  write "$main/ledger.txt" 'a
'
  write "$main/other.txt" 'o
'
  g "$main" add .
  g "$main" commit -q -m ledger
  for side in x y; do
    g "$main" checkout -q -b "$side" main
    line=$side
    write "$main/ledger.txt" "a
$line
"
    if [ "$side" = x ] && [ "$other_x" = 1 ] || [ "$side" = y ] && [ "$other_y" = 1 ]; then
      write "$main/other.txt" "$side
"
    fi
    g "$main" commit -q -am "$side"
  done
  g "$main" checkout -q main
}

lanework() {
  d=$1
  shift
  (cd "$d" && sh "$lanework_sh" "$@")
}

# trial merges two branches with the attributes' driver table, leaves the
# clone's configuration untouched, and reports a real conflict alone.
new_fixture
fdir1=$fdir
main1=$main
diverge 0 0
if out=$(lanework "$main1" trial x y 2>&1); then
  case "$out" in
    *"merge clean"*) ;;
    *) fail "trial x y: $out; want a clean merge with the table's ergo-lines driver" ;;
  esac
else
  fail "trial x y: $out; want a clean merge with the table's ergo-lines driver"
fi
if grep -q merge "$main1/.git/config"; then
  fail "trial wrote configuration into the clone: $(cat "$main1/.git/config")"
fi

new_fixture
fdir2=$fdir
main2=$main
diverge 1 1
if out=$(lanework "$fdir2" trial x y "$main2" 2>&1); then
  fail "trial x y with other.txt changed on both sides: succeeded: $out; want exit 1 naming other.txt alone"
fi
case "$out" in
  *"conflict other.txt"*) ;;
  *) fail "trial x y with other.txt changed on both sides: $out; want exit 1 naming other.txt alone" ;;
esac
case "$out" in
  *"conflict ledger.txt"*) fail "trial x y with other.txt changed on both sides: $out; want exit 1 naming other.txt alone" ;;
esac

# drivers writes the attributes' driver into a clone that lacks it, so a
# plain git merge there takes the ledger by its driver.
new_fixture
fdir3=$fdir
main3=$main
diverge 0 0
if out=$(lanework "$main3" drivers 2>&1); then
  :
else
  fail "drivers: $out"
fi
got=$(g "$main3" config --get merge.ergo-lines.driver)
want='sort -u %A %B -o %A # lines'
[ "$got" = "$want" ] || fail "merge.ergo-lines.driver in the clone is '$got'; want '$want'"
g "$main3" checkout -q x
g "$main3" merge -q --no-edit y >/dev/null 2>&1 || fail "plain git merge of x and y failed after drivers"

# drivers asks work first: work's table writes the driver, and the
# attributes' header only fills what work left.
new_fixture
fdir4=$fdir
main4=$main
diverge 0 0
write "$fdir4/doctor-writes" 'work merge-file -path %P lines %O %A %B'
if out=$(lanework "$main4" drivers 2>&1); then
  :
else
  fail "drivers: $out"
fi
got=$(g "$main4" config --get merge.ergo-lines.driver)
want='work merge-file -path %P lines %O %A %B'
[ "$got" = "$want" ] || fail "merge.ergo-lines.driver in the clone is '$got'; want work's '$want'"

# The repository's own attributes give the lists of the Go left the lines
# class: two branches that each delete a neighbouring line merge to both
# deletions, which a text merge reports as a conflict.
for list in compiler/hygiene/testdata/go-left.txt compiler/hygiene/testdata/go-frozen.txt; do
  new_fixture
  cp "$here/../../.gitattributes" "$main/.gitattributes"
  mkdir -p "$main/${list%/*}"
  write "$main/$list" 'a
b
c
d
'
  g "$main" add .
  g "$main" commit -q -m list
  for gone in b c; do
    g "$main" checkout -q -b "without-$gone" main
    printf '%s\n' a b c d | grep -v "$gone" > "$main/$list"
    g "$main" commit -q -am "without $gone"
  done
  g "$main" checkout -q main
  # The lines both sides kept: the set merge of two deletions.
  g "$main" config merge.ergo-lines.driver 'grep -Fxf %B %A > %A.kept && mv %A.kept %A'
  out=$(lanework "$main" trial without-b without-c 2>&1) ||
    fail "trial of two deletions in $list: $out; want a clean merge by the repository's .gitattributes"
  tree=${out##*tree }
  got=$(g "$main" show "${tree%)}:$list" | tr '\n' ' ')
  [ "$got" = 'a d ' ] || fail "two deletions in $list merged to '$got'; want 'a d '"
done

printf 'self_test_drivers: ok\n'
