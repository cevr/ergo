#!/bin/sh
# test-trial-add.sh: the law of trial-add.sh on six real pairs of the trial's
# first-parent history (git -C pf-trial505 log --first-parent, read only).
# A pair is (the tip before, the head merged). Each case gets a scratch lane
# of its own at the tip, a scratch lock and reds file, and TRIAL_PUBLISH=0;
# the live lane, lock and reds are never touched. The lane is removed before
# the next case (the host is shared, one lane at a time). Every run goes
# through the load gate.
#
# Cases:
#   a adds-ratchet  tip a3d6997976 head d667b0668b: the fs.Root head, the
#     merge that made the ratchet's first duplicate (host 125 on the tip's
#     host 124). Wanted REFUSED, adds ratchet; HEAD still a3d6997976.
#   b was-red      tip e6b394c571 head 64ce6321aa: the merge that made
#     06f17633d0, onto a tip already red on ratchet. Wanted KEPT (adds none).
#   c fix          tip 06f17633d0 head c54b127952: the ratchet fix. Wanted
#     KEPT, reds file the new tip and the empty set (shrunk).
#   d stays-green  tip 87f9bcb5ca head 7153b43be0: a green tip stays green.
#     Wanted KEPT, reds the new tip and the empty set.
#   e body-table   tip 44bd2c7880 (the trial's own body-table rewrite) head
#     ee156e9489 (std-net-tcp, runtime/v1/net/net.go): the 13:15Z defect done
#     right. Wanted KEPT with runtime/v1/files_gen.go in the merge commit
#     and std not in the reds set.
#   f off          case a's pair with TRIAL_CHECK=off. Wanted KEPT, TRIAL
#     CHECK OFF printed once.
#
# Prints one CASE line per case (wanted, got, exit, seconds, the line), a
# reds/set line where it applies, FAIL lines for a wrong answer, and LAW OK
# (or LAW FAILED) last. Exit 0 only if all six are as wanted.
set -u
R=/home/exedev/Developer/personal/ergo
V=$R/tmp/orchestrate/wf10-hel/land/v5
L=$R/scripts/lanework/lanework.sh
BASE=/workspaces/ergo
TRIAL=/workspaces/.work/ergo/pf-trial505
T=$(mktemp -d /tmp/opencode/trial-add-law.XXXXXX) || exit 9
case $T in /tmp/opencode/trial-add-law.*) ;; *) echo "no temp folder"; exit 9;; esac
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

has() { case " $2 " in *" $1 "*) return 0;; esac; return 1; }

# run_case NAME N TIP HEAD WANT WANTSET CHECK
#   WANT kept|refused; WANTSET the reds set after a kept merge; CHECK on|off
run_case() {
  name=$1 n=$2 tip=$3 head=$4 want=$5 wantset=$6 chk=$7
  lane=/workspaces/.work/ergo/tadd-$n
  branch=$name-head
  cur=$lane
  if [ -d "$lane" ]; then
    ( cd "$BASE" && sh "$L" remove "$lane" --force >/dev/null 2>&1 )
  fi
  if ! ( cd / && sh "$L" create "tadd-$n" "$tip" ) >"$T/create-$n.log" 2>&1; then
    git -C "$BASE" fetch -q "$TRIAL" "$tip" >>"$T/create-$n.log" 2>&1
    if ! ( cd / && sh "$L" create "tadd-$n" "$tip" ) >>"$T/create-$n.log" 2>&1; then
      echo "CASE $name wanted $want got none :: no lane: $(tail -n 1 "$T/create-$n.log")"
      fails=$((fails+1))
      cur=""
      return
    fi
  fi
  reds=$T/reds-$n; lock=$T/lock-$n
  : >"$reds"
  s=$(date +%s)
  if [ "$chk" = off ]; then
    SLOTS="15 16 17 18 19 20 21 22 23 24" env TRIAL_LANE="$lane" TRIAL_LOCK="$lock" TRIAL_REDS="$reds" TRIAL_PUBLISH=0 TRIAL_CHECK=off \
      sh /tmp/opencode/waitload5.sh sh "$V/trial-add.sh" "$branch=$head" >"$T/out-$n" 2>&1
  else
    SLOTS="15 16 17 18 19 20 21 22 23 24" env TRIAL_LANE="$lane" TRIAL_LOCK="$lock" TRIAL_REDS="$reds" TRIAL_PUBLISH=0 \
      sh /tmp/opencode/waitload5.sh sh "$V/trial-add.sh" "$branch=$head" >"$T/out-$n" 2>&1
  fi
  e=$?
  secs=$(( $(date +%s) - s ))
  line=$(grep -v '^load ' "$T/out-$n" | grep -E '^TRIAL CHECK REFUSED |^TRIAL IN |^TRIAL BODY TABLE FAILED|^TRIAL CHECK OFF' | tail -n 1)
  bad=""
  case $line in
    "TRIAL CHECK REFUSED "*) got=refused ;;
    "TRIAL IN "*) got=kept ;;
    *) got=other ;;
  esac
  [ "$got" = "$want" ] || bad="$bad got-$got-want-$want"
  if [ "$want" = refused ]; then
    [ "$e" = 1 ] || bad="$bad exit-$e-want-1"
    case $line in "TRIAL CHECK REFUSED $branch: adds "*) ;; *) bad="$bad line" ;; esac
    added=$(printf '%s' "$line" | sed -n "s/^TRIAL CHECK REFUSED [^:]*: adds \([^:]*\): .*/\1/p")
    has ratchet "$added" || bad="$bad adds-no-ratchet"
    [ "$(git -C "$lane" rev-parse HEAD)" = "$tip" ] || bad="$bad head-moved"
  else
    [ "$e" = 0 ] || bad="$bad exit-$e-want-0"
    case $line in "TRIAL IN $branch"*) ;; *) bad="$bad line" ;; esac
    nt=$(git -C "$lane" rev-parse HEAD)
    [ "$nt" != "$tip" ] || bad="$bad head-not-moved"
    [ "$(git -C "$lane" rev-parse HEAD^1 2>/dev/null)" = "$tip" ] || bad="$bad parent1"
    [ "$(git -C "$lane" rev-parse HEAD^2 2>/dev/null)" = "$head" ] || bad="$bad parent2"
    if [ "$chk" != off ]; then
      rf=$(head -n 1 "$reds" | cut -d' ' -f1)
      rset=$(head -n 1 "$reds" | sed -n 's/^[^ ]* //p')
      [ "$rf" = "$nt" ] || bad="$bad reds-tip"
      [ "$rset" = "$wantset" ] || bad="$bad reds-set-$rset-want-$wantset"
    fi
  fi
  [ -z "$(git -C "$lane" status --short | grep -v '^?? bin')" ] || bad="$bad dirty"
  if [ "$name" = e ]; then
    git -C "$lane" show --name-only --format= HEAD | grep -qx 'runtime/v1/files_gen.go' || bad="$bad no-body-table-in-merge"
    has std "$rset" && bad="$bad std-in-set"
  fi
  if [ "$chk" = off ]; then
    grep -q '^TRIAL CHECK OFF$' "$T/out-$n" || bad="$bad no-check-off-line"
    [ "$(grep -c '^TRIAL CHECK OFF$' "$T/out-$n")" = 1 ] || bad="$bad check-off-not-once"
  fi
  printf 'CASE %s wanted %s got %s exit %s seconds %s :: %s\n' "$name" "$want" "$got" "$e" "$secs" "$line"
  if [ "$chk" = off ]; then
    printf '  reds {skipped: TRIAL_CHECK=off}\n'
  else
    printf '  reds %s\n' "$(head -n 1 "$reds" 2>/dev/null)"
  fi
  if [ -n "$bad" ]; then
    printf '  FAIL%s\n' "$bad"
    fails=$((fails+1))
  fi
  cur=""
  ( cd "$BASE" && sh "$L" remove "$lane" --force ) >/dev/null 2>&1
}

run_case a 1 a3d69979769023bc886c528bd9cd687f9635f561 d667b0668b8d12e6c3500b411fb2ac9891008fa8 refused "" on
run_case b 2 e6b394c5718051c02223e80e4652259c249ca4a0 64ce6321aa2b8be92a45dbf74187870aaa8d2880 kept "ratchet" on
run_case c 3 06f17633d007355b25f0f82be120433d543be03d c54b1279522455fde893018adf87020d721ad2a7 kept "" on
run_case d 4 87f9bcb5caba9c651ecbee7d7a2c8e6c04f8fdda 7153b43be07fcc4891b208f98078555b17c18859 kept "" on
run_case e 5 44bd2c7880d2242bfd72dae1aac429c76ddc5684 ee156e948912af0c2553707c8b4fbd58f976bff4 kept "ratchet" on
run_case f 6 a3d69979769023bc886c528bd9cd687f9635f561 d667b0668b8d12e6c3500b411fb2ac9891008fa8 kept "" off

if [ "$fails" = 0 ]; then
  echo "LAW OK ($(( $(date +%s) - start )) s)"
  exit 0
fi
echo "LAW FAILED: $fails case(s)"
exit 1
