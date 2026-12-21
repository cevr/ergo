#!/bin/sh
# test-trial-check.sh: the law of trial-check.sh on the six real commits of
# 2026-12-13, three red trial tips and the three heads that fixed them. Each
# fixture is a scratch lane of that exact commit; trial-check.sh runs in it,
# its last line and its set of red checks are read, and the lane is removed
# before the next one (the host is shared, one lane at a time).
#
# A fixture is wanted by its exit AND by its set of red checks, so a red for
# the wrong class does not pass:
#   1 b71f2b5e red   wanted 1  in {compiler}          (the merge's S108)
#   2 24fdab9e green wanted 0  out {compiler}         (the fix)
#   3 6bbbb459 red   wanted 1  in {std}               (the stale body table)
#   4 fd9695a6 green wanted 1  in {ratchet} out {std} (the fix; the tree
#                still carries the class-3 duplicate the brief's hash missed)
#   5 06f17633 red   wanted 1  in {ratchet}           (the duplicate class)
#   6 87f9bcb5 green wanted 0  set empty              (the fix for both)
# A class red at a fixture that the fixture does not assert (ratchet at 3 and
# 4, for example) does not fail the law; it is printed and goes in the
# request. Exit 0 only if all six are as wanted.
#
# Each hash is in pf-trial505's object store; lanework's failure to find one
# is retried after a fetch from that lane. The only writes are the scratch
# lanes and a mktemp folder under /tmp/opencode.
set -u
R=/home/exedev/Developer/personal/ergo
V=$R/tmp/orchestrate/wf10-hel/land/v5
L=$R/scripts/lanework/lanework.sh
BASE=/workspaces/ergo
TRIAL=/workspaces/.work/ergo/pf-trial505
T=$(mktemp -d /tmp/opencode/trial-law.XXXXXX) || exit 9
case $T in /tmp/opencode/trial-law.*) ;; *) echo "no temp folder"; exit 9;; esac
fails=0
cur=""
start=$(date +%s)
cleanup() {
  if [ -n "$cur" ] && [ -d "$cur" ]; then
    ( cd "$BASE" && sh "$L" remove "$cur" --force >/dev/null 2>&1 )
  fi
  rm -rf "$T"
}
trap cleanup EXIT HUP INT TERM

has() { # has WORD LIST
  case " $2 " in *" $1 "*) return 0;; esac
  return 1
}

fixture() { # fixture N LABEL HASH WANTED MUST-IN MUST-NOT
  n=$1 label=$2 hash=$3 wanted=$4 mustin=$5 mustnot=$6
  lane=/workspaces/.work/ergo/tcheck-$n
  cur=$lane
  if [ -d "$lane" ]; then
    ( cd "$BASE" && sh "$L" remove "$lane" --force >/dev/null 2>&1 )
  fi
  if ! ( cd / && sh "$L" create "tcheck-$n" "$hash" ) >"$T/create-$n.log" 2>&1; then
    git -C "$BASE" fetch -q "$TRIAL" "$hash" >>"$T/create-$n.log" 2>&1
    if ! ( cd / && sh "$L" create "tcheck-$n" "$hash" ) >>"$T/create-$n.log" 2>&1; then
      echo "FAIL FIXTURE $n $label $hash: no lane: $(tail -n 1 "$T/create-$n.log")"
      fails=$((fails+1))
      cur=""
      return
    fi
  fi
  ( cd "$lane" && sh "$V/trial-check.sh" ) >"$T/run-$n.log" 2>&1
  e=$?
  last=$(tail -n 1 "$T/run-$n.log")
  short=$(printf '%s' "$hash" | cut -c1-8)
  bad=""
  if ! grep -q '^TRIAL CHECK REDS:' "$T/run-$n.log"; then
    bad="$bad no-reds-line"
  fi
  reds=$(sed -n 's/^TRIAL CHECK REDS: //p' "$T/run-$n.log" | tail -n 1)
  printf 'FIXTURE %s %s %s: exit %s wanted %s :: %s\n' "$n" "$label" "$short" "$e" "$wanted" "$last"
  [ "$e" = "$wanted" ] || bad="$bad exit-$e-wanted-$wanted"
  for x in $mustin; do has "$x" "$reds" || bad="$bad missing-$x"; done
  for x in $mustnot; do if has "$x" "$reds"; then bad="$bad unexpected-$x"; fi; done
  if [ "$n" = 6 ] && [ -n "$reds" ]; then bad="$bad set-not-empty"; fi
  if [ -n "$bad" ]; then
    printf '  SET {%s}; IN {%s}; OUT {%s}; FAIL:%s\n' "$reds" "$mustin" "$mustnot" "$bad"
    fails=$((fails+1))
  else
    printf '  SET {%s}; IN {%s}; OUT {%s}\n' "$reds" "$mustin" "$mustnot"
  fi
  cur=""
  ( cd "$BASE" && sh "$L" remove "$lane" --force ) >/dev/null 2>&1
}

fixture 1 red    b71f2b5ea6ef67444754d614342e2c4437996cc2 1 "compiler" ""
fixture 2 green  24fdab9ec8320443db23e5ba7121d01a2764792b 0 "" "compiler"
fixture 3 red    6bbbb45900f88e3f2100f18825ac87efc87dcad6 1 "std" ""
fixture 4 green  fd9695a62c5b6517047f9823f7f9e52ea73fcef6  1 "ratchet" "std"
fixture 5 red    06f17633d007355b25f0f82be120433d543be03d 1 "ratchet" ""
fixture 6 green  87f9bcb5caba9c651ecbee7d7a2c8e6c04f8fdda 0 "" ""

echo "LAW $([ "$fails" = 0 ] && echo OK || echo "FAILED: $fails fixture(s)") ($(( $(date +%s) - start )) s)"
[ "$fails" = 0 ]
