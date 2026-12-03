#!/bin/sh
# dry.sh [--tools] [CASE...]: the lander's acceptance law. A dry landing by
# scripts/land/land.sh alone, against a scratch bare clone of origin with a
# scratch hub, base, batch lane and ledger store under one temporary
# directory; it prints one line per case and exits 0 only when all hold.
#
#   1  a no-op head lands in ordinary mode: origin, hub and base are one new hash
#   2  a no-op head lands in bump mode, its Light verify having run
#   3  a head whose Light verify is red lands nothing: the three hashes are
#      unchanged, the lease is ended, the batch lane is clean
#   4  a landing killed mid-run (the lander kills itself at a step, then a
#      killed tool's edits are left in the lane) is detected by the next call
#      and restarted, and lands once; one killed after the origin push is
#      recognised as landed and pushes nothing again
#   5  a head that conflicts with main only in the derived set passes the
#      pre-check and lands; one that conflicts in a source file is held with
#      the file named
#   6  a landing calls its after-landing hook (LAND_AFTER) once, with the
#      landed hash, and ends with DONE OK while the hook still runs; the
#      hook's failure is a line in after.log, never the landing's
#
# By default the derived-file tools and Go checks are logged, not run
# (LAND_TOOLS=skip); --tools runs them for real in cases 1 and 2 (the deep
# runner's: two regenerations of the whole tree). The scratch origin is the
# lane's HEAD. The run refuses to start when the hub's origin is not a path
# under its own temporary directory, so it can never push to a real remote.
set -u

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
LAND=$ROOT/scripts/land/land.sh
tools=skip
if [ "${1:-}" = --tools ]; then
  tools=run
  shift
fi
cases=${*:-1 2 3 4 5 6}
[ "$tools" = skip ] || [ "$#" -gt 0 ] || cases="1 2"

T=$(mktemp -d "${TMPDIR:-/tmp}/land-dry.XXXXXX") || exit 2
setup_fail() {
  echo "dry: setup failed: $*; scratch kept at $T" >&2
  exit 2
}

export GIT_AUTHOR_NAME=land-dry GIT_AUTHOR_EMAIL=land-dry@localhost
export GIT_COMMITTER_NAME=land-dry GIT_COMMITTER_EMAIL=land-dry@localhost
src=$(git -C "$ROOT" rev-parse HEAD) || setup_fail "no HEAD in $ROOT"
git clone -q --bare --shared --no-tags "$ROOT" "$T/origin.git" || setup_fail 'clone origin'
git -C "$T/origin.git" update-ref refs/heads/main "$src" || setup_fail 'origin main'
git -C "$T/origin.git" config core.logAllRefUpdates always
git clone -q --shared --branch main "$T/origin.git" "$T/hub" || setup_fail 'clone hub'
git clone -q --shared --branch main "$T/hub" "$T/base" || setup_fail 'clone base'
git clone -q --shared --branch main "$T/base" "$T/lane" || setup_fail 'clone lane'
url=$(git -C "$T/hub" remote get-url origin)
case $url in
  "$T"/?*) ;;
  *) echo "dry: refused: the hub's origin $url is not under $T" >&2; exit 2 ;;
esac
orchestrate project-set --store "$T/ledger.db" --json --actor land-dry --command-id project-1 \
  --key ergo --remote "$T/origin.git" >/dev/null || setup_fail 'ledger store'

export LAND_DRY_ROOT="$T" LAND_HUB="$T/hub" LAND_BASE="$T/base" LAND_LANE="$T/lane"
export LAND_LOG_DIR="$T/logs" LAND_STATE_DIR="$T/logs" LAND_LOCK="$T/land.lock" LAND_ORIGIN=origin
export LAND_STORE="$T/ledger.db" LAND_REPO=ergo LAND_RUN=dry LAND_ACTOR=lander
export LAND_BRANCH_PREFIX=land/ LAND_TOOLS="$tools" LAND_AFTER=
[ "$tools" = run ] || export LAND_MEMORY_MAX=
unset LAND_KILL_AT

main_of() { git -C "$T/hub" rev-parse refs/heads/main; }
origin_of() { git -C "$T/origin.git" rev-parse refs/heads/main; }
three() { echo "$(origin_of) $(main_of) $(git -C "$T/base" rev-parse HEAD)"; }
lease_open() {
  orchestrate query --store "$T/ledger.db" --json \
    --sql "select lease_actor from run_meta where repo = 'ergo' and run = 'dry'" | grep -q CellText
}
lane_clean() { [ -z "$(git -C "$T/lane" status --porcelain)" ]; }

# landed_once checks that origin, hub and base are one hash, not $1, and
# the lease is ended; it prints the hash.
landed_once() {
  set -- "$1" $(three)
  [ "$2" = "$3" ] && [ "$3" = "$4" ] || { echo "origin, hub and base differ: $2 $3 $4"; return 1; }
  [ "$2" != "$1" ] || { echo "main did not move from $1"; return 1; }
  ! lease_open || { echo "the lease is still open"; return 1; }
  echo "$2"
}

# mkhead NAME PARENT [PATH TEXT]...: a commit on PARENT whose files PATH
# hold TEXT, as the hub's branch NAME; prints its hash.
mkhead() {
  name=$1
  parent=$2
  shift 2
  idx=$T/index.$name
  GIT_INDEX_FILE=$idx git -C "$T/hub" read-tree "$parent" || return 1
  while [ "$#" -ge 2 ]; do
    blob=$(printf '%s\n' "$2" | git -C "$T/hub" hash-object -w --stdin) || return 1
    GIT_INDEX_FILE=$idx git -C "$T/hub" update-index --add --cacheinfo "100644,$blob,$1" || return 1
    shift 2
  done
  tree=$(GIT_INDEX_FILE=$idx git -C "$T/hub" write-tree) || return 1
  c=$(git -C "$T/hub" commit-tree "$tree" -p "$parent" -m "dry: $name") || return 1
  git -C "$T/hub" update-ref "refs/heads/$name" "$c" || return 1
  echo "$c"
}

fails=0
report() {
  if [ "$2" = ok ]; then
    echo "case $1 ok: $3"
  else
    echo "case $1 FAIL: $3"
    fails=$((fails + 1))
  fi
}

case1() {
  before=$(main_of)
  h=$(mkhead dry-1 "$before") || { report 1 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d1 --mode ordinary --head "dry-1=$h" 2>&1)
  [ $? = 0 ] || { report 1 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 1 fail "$got"; return; }
  [ "$(git -C "$T/hub" rev-parse "$got^2" 2>/dev/null)" = "$h" ] ||
    [ "$(git -C "$T/hub" rev-parse "$got^^2" 2>/dev/null)" = "$h" ] || { report 1 fail "main $got does not merge $h"; return; }
  grep -q '^LANDED main' "$T/logs/gd1.log" && grep -q '^DONE OK' "$T/logs/gd1.log" || { report 1 fail 'no LANDED or DONE OK in the log'; return; }
  report 1 ok "ordinary no-op head landed: origin = hub = base = $(echo "$got" | cut -c1-9)"
}

case2() {
  before=$(main_of)
  h=$(mkhead dry-2 "$before") || { report 2 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d2 --mode bump --head "dry-2=$h" --verify 'touch "$LAND_DRY_ROOT/verified-2"' 2>&1)
  [ $? = 0 ] || { report 2 fail "land exit nonzero: $out"; return; }
  got=$(landed_once "$before") || { report 2 fail "$got"; return; }
  [ -f "$T/verified-2" ] || { report 2 fail 'the Light verify did not run'; return; }
  grep -q '^== LIGHT VERIFY (1)' "$T/logs/gd2.log" || { report 2 fail 'no LIGHT VERIFY line'; return; }
  report 2 ok "bump no-op head landed after its Light verify: $(echo "$got" | cut -c1-9)"
}

case3() {
  before=$(three)
  h=$(mkhead dry-3 "$(main_of)") || { report 3 fail 'mkhead'; return; }
  out=$(sh "$LAND" run --group d3 --mode ordinary --head "dry-3=$h" --verify 'false' 2>&1)
  [ $? != 0 ] || { report 3 fail "a red Light verify landed: $out"; return; }
  [ "$(three)" = "$before" ] || { report 3 fail "the hashes moved: $before -> $(three)"; return; }
  ! lease_open || { report 3 fail 'the lease is open'; return; }
  lane_clean || { report 3 fail 'the batch lane is dirty'; return; }
  st=$(sh "$LAND" status) && [ "$st" = "no landing begun" ] || { report 3 fail "status: $st"; return; }
  grep -q '^VERIFY FAILED' "$T/logs/gd3.log" && grep -q '^DONE FAILED' "$T/logs/gd3.log" || { report 3 fail 'no VERIFY FAILED or DONE FAILED in the log'; return; }
  report 3 ok "red Light verify landed nothing; lease ended, batch lane clean"
}

case4() {
  before=$(main_of)
  readme=$(git -C "$T/hub" rev-parse "$before:README.md")
  h=$(mkhead dry-4a "$before") || { report 4 fail 'mkhead'; return; }
  LAND_KILL_AT=regenerated sh "$LAND" run --group d4a --mode ordinary --head "dry-4a=$h" >/dev/null 2>&1
  r=$?
  [ "$r" = 137 ] || { report 4 fail "the kill at regenerated gave exit $r"; return; }
  st=$(sh "$LAND" status)
  [ $? = 3 ] && case $st in *"no live process"*) true ;; *) false ;; esac || { report 4 fail "status after the kill: $st"; return; }
  out=$(sh "$LAND" run --group d4z --mode ordinary --head "dry-4a=$h" 2>&1)
  [ $? = 3 ] || { report 4 fail "a new landing over the dead one was not refused: $out"; return; }
  # What a killed tool leaves: an edited tracked file and a new one.
  echo 'killed mid-write' >>"$T/lane/README.md"
  echo 'killed mid-write' >"$T/lane/dry-junk"
  out=$(sh "$LAND" resume 2>&1)
  [ $? = 0 ] || { report 4 fail "resume after the kill at regenerated: $out"; return; }
  got=$(landed_once "$before") || { report 4 fail "$got"; return; }
  [ "$(git -C "$T/hub" rev-parse "$got:README.md")" = "$readme" ] || { report 4 fail 'the restart landed the killed tool'"'"'s edit'; return; }
  ! git -C "$T/hub" cat-file -e "$got:dry-junk" 2>/dev/null || { report 4 fail 'the restart landed the killed tool'"'"'s file'; return; }
  lane_clean || { report 4 fail 'the batch lane is dirty after the restart'; return; }

  before=$got
  h=$(mkhead dry-4b "$before") || { report 4 fail 'mkhead'; return; }
  LAND_KILL_AT=origin sh "$LAND" run --group d4b --mode ordinary --head "dry-4b=$h" >/dev/null 2>&1
  r=$?
  [ "$r" = 137 ] || { report 4 fail "the kill at origin gave exit $r"; return; }
  pushed=$(origin_of)
  [ "$pushed" != "$before" ] || { report 4 fail 'the kill at origin came before the push'; return; }
  n=$(git -C "$T/origin.git" reflog show --format=%H refs/heads/main | wc -l)
  sh "$LAND" status >/dev/null
  [ $? = 3 ] || { report 4 fail 'status did not see the dead landing after the push'; return; }
  out=$(sh "$LAND" resume 2>&1)
  [ $? = 0 ] || { report 4 fail "resume after the kill at origin: $out"; return; }
  got=$(landed_once "$before") || { report 4 fail "$got"; return; }
  [ "$got" = "$pushed" ] || { report 4 fail "origin moved again after the kill: $pushed -> $got"; return; }
  [ "$(git -C "$T/origin.git" reflog show --format=%H refs/heads/main | wc -l)" = "$n" ] || { report 4 fail 'origin was pushed again'; return; }
  report 4 ok "killed landings detected; one restarted from a clean lane and landed once, one recognised as landed"
}

case5() {
  before=$(main_of)
  set -- internal/linked/code/code.go std/ergo.laws internal/stage0front/stdsnap/std.snap \
    internal/stage0front/stdsnap_gen.go runtime/v1/files_gen.go internal/selfhostcheck/testdata/check_agree.sites
  mainside=
  headside=
  for f in "$@"; do
    mainside="$mainside $f main-side"
    headside="$headside $f head-side"
  done
  # shellcheck disable=SC2086
  m=$(mkhead dry-5-main "$before" README.md main-side $mainside) || { report 5 fail 'mkhead main'; return; }
  # shellcheck disable=SC2086
  x=$(mkhead dry-5-derived "$before" $headside) || { report 5 fail 'mkhead derived'; return; }
  y=$(mkhead dry-5-source "$before" README.md head-side) || { report 5 fail 'mkhead source'; return; }
  # main moves to m, as a landing before this one moved it.
  git -C "$T/hub" merge -q --ff-only dry-5-main && git -C "$T/hub" push -q origin main &&
    git -C "$T/base" fetch -q "$T/hub" main && git -C "$T/base" merge -q --ff-only FETCH_HEAD &&
    orchestrate landing-begin --store "$T/ledger.db" --json --actor land-dry --command-id dry-5-begin --repo ergo \
      --run dry --expected-head "$before" --lifetime-seconds 600 >/dev/null &&
    orchestrate landing-end --store "$T/ledger.db" --json --actor land-dry --command-id dry-5-end --repo ergo \
      --run dry --new-head "$m" >/dev/null || { report 5 fail 'moving main'; return; }
  pre=$(sh "$LAND" precheck --head "dry-5-source=$y" --head "dry-5-derived=$x" 2>&1)
  [ $? = 1 ] || { report 5 fail "the pre-check held nothing: $pre"; return; }
  printf '%s\n' "$pre" | grep -q "^HOLD dry-5-source $y: conflict with main in source: README.md $" ||
    { report 5 fail "the source conflict is not held naming README.md: $pre"; return; }
  printf '%s\n' "$pre" | grep -q "^OK dry-5-derived $x (theirs)$" || { report 5 fail "the derived-only conflict was held: $pre"; return; }
  out=$(sh "$LAND" run --group d5 --mode ordinary --head "dry-5-derived=$x" 2>&1)
  [ $? = 0 ] || { report 5 fail "the derived-only head did not land: $out"; return; }
  got=$(landed_once "$m") || { report 5 fail "$got"; return; }
  for f in "$@"; do
    [ "$(git -C "$T/hub" show "$got:$f")" = head-side ] || { report 5 fail "$f did not take the head's side"; return; }
  done
  report 5 ok "derived-only conflict passed the pre-check and landed; source conflict held naming README.md"
}

# case6's hook records its hash, then waits for release.fifo and fails: the
# landing must end before the hook does. Every writer of after.fifo (the
# lander, the detached hook and its wrapper) has closed it once the reader
# ends, so the reader's end is the hook's end, its line in after.log written.
# release lets case6's hook end; a hook that never started leaves no reader,
# so the write stops after a minute instead of hanging the run.
release() { timeout 60 sh -c 'echo go >"$1"' release "$T/release.fifo"; }

case6() {
  before=$(main_of)
  h=$(mkhead dry-6 "$before") || { report 6 fail 'mkhead'; return; }
  mkfifo "$T/after.fifo" "$T/release.fifo" || { report 6 fail 'mkfifo'; return; }
  printf '%s\n' 'printf "%s\n" "$1" >>"$(dirname "$0")/after.calls"' 'read -r _ <"$(dirname "$0")/release.fifo"' 'exit 3' >"$T/hook.sh"
  timeout 300 cat "$T/after.fifo" >/dev/null &
  reader=$!
  out=$(LAND_AFTER="sh $T/hook.sh" timeout 300 sh "$LAND" run --group d6 --mode ordinary --head "dry-6=$h" 2>&1 7>"$T/after.fifo")
  r=$?
  [ "$r" = 0 ] || { release; report 6 fail "land exit $r while its hook ran: $out"; return; }
  got=$(landed_once "$before") || { release; report 6 fail "$got"; return; }
  grep -q '^DONE OK' "$T/logs/gd6.log" || { release; report 6 fail 'no DONE OK in the log'; return; }
  release
  wait "$reader" || { report 6 fail 'the hook did not end'; return; }
  [ "$(cat "$T/after.calls" 2>/dev/null)" = "$got" ] || { report 6 fail "the hook's calls: $(cat "$T/after.calls" 2>/dev/null | tr '\n' ' '), want $got once"; return; }
  grep -q "^[0-9TZ:-]* end gd6 $got: exit 3$" "$T/logs/after.log" || { report 6 fail "after.log: $(cat "$T/logs/after.log")"; return; }
  report 6 ok "the hook ran once with $(echo "$got" | cut -c1-9) after DONE OK; its exit 3 is in after.log only"
}

for c in $cases; do
  case $c in
    1 | 2 | 3 | 4 | 5 | 6) "case$c" ;;
    *) echo "dry: no case $c" >&2; exit 2 ;;
  esac
done
if [ "$fails" -gt 0 ]; then
  echo "dry: $fails case(s) failed; scratch kept at $T"
  exit 1
fi
case $T in */land-dry.??????) rm -rf "$T" ;; esac
exit 0
