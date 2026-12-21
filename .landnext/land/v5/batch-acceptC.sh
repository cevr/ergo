#!/bin/sh
# batch-accept.sh O UD: every accept line of every unit in O/in.txt ("hash unit" a line), each DISTINCT line run once in the current folder; a red line is written to
# O/red.txt once for each unit that owns it. Skipped: a residue line when O/residue.rc is 0 (the shared step ran it); a "scripts/mutants -fresh" line whose package is in
# O/rows.ok (its added rows were judged fresh by the shared step).
# batch-acceptC.sh O UD NAME BASE (2026-12-13) = batch-accept.sh with two changes: the "scripts/mutants -fresh" line is skipped only when every row its -run
# names is new against the base and was judged in the shared step (run-skip.sh; before, the package alone decided); and a red line that names its failures is
# run once more at the base (base-lane.sh, lane acc-NAME-base): "KNOWN AT BASE accept-K: names" writes nothing to O/red.txt, "NEW AT HEAD accept-K: names" and
# "UNNAMED RED accept-K: why" write as before (base-reds.sh).
O=$1; UD=$2; name=$3; B=$4; V=$(cd "$(dirname "$0")" && pwd); : > $O/acc.units; : > $O/acc.lines
while read -r h u; do [ -f $UD/$u/accept.lines ] || continue; while IFS= read -r line; do [ -n "$line" ] || continue; printf '%s\n' "$u" >> $O/acc.units; printf '%s\n' "$line" >> $O/acc.lines; done < $UD/$u/accept.lines; done < $O/in.txt
awk '!seen[$0]++' $O/acc.lines > $O/acc.uniq
k=0
while IFS= read -r seg; do k=$((k+1))
  own=$(grep -n -F -x -e "$seg" $O/acc.lines | cut -d: -f1 | while read -r n; do sed -n "${n}p" $O/acc.units; done | sort -u | tr '\n' ' ')
  skip=
  case "$seg" in *"go run ./scripts/residue") [ "$(cat $O/residue.rc 2>/dev/null)" = 0 ] && skip="residue ran green in the shared step";; esac
  case "$seg" in *"scripts/mutants -fresh"*) if why=$(sh $V/run-skip.sh "$seg" $O < /dev/null); then skip=$why; else echo "accept $k NOT SKIPPED [$own] :: $why"; fi;; esac
  if [ -n "$skip" ]; then echo "accept $k SKIPPED [$own] :: $skip"; continue; fi
  printf '%s\n' "$seg" > $O/acc.$k.sh
  systemd-run --user --scope -q -p MemoryMax=16G -p MemorySwapMax=0 -- nice -n 19 sh $O/acc.$k.sh > $O/acc.$k.log 2>&1 < /dev/null; r=$?
  echo "accept $k exit $r [$own] :: $(printf '%s' "$seg" | cut -c90-190) :: $(tail -n 1 $O/acc.$k.log | cut -c1-120)"
  known=0
  if [ $r != 0 ]; then case "$seg" in *"scripts/residue"*) kd=residue;; *) kd=gotest;; esac
    # one package's go test, by its import path, so lib/judge-go.sh judges the head log too
    pk=""; case "$seg" in "go test "*) case "$seg" in *"&&"*|*"; "*|*" | "*) ;; *) t=$(printf '%s\n' "$seg" | tr ' ' '\n' | grep '^\./'); [ "$(printf '%s\n' "$t" | grep -c .)" = 1 ] && case "$t" in *...*) ;; *) pk=$(awk '$1=="module"{print $2; exit}' go.mod)/${t#./};; esac;; esac;; esac
    if [ -z "$(sh $V/base-reds.sh --names $kd $O/acc.$k.log)" ]; then sh $V/base-reds.sh "accept-$k" $kd $O/acc.$k.log -
    else sh $V/base-lane.sh run $O $name $B $O/acc.$k.base.log "$seg" < /dev/null; sh $V/base-reds.sh "accept-$k" $kd $O/acc.$k.log $O/acc.$k.base.log $pk && known=1; fi
  fi
  if [ $r != 0 ] && [ $known = 0 ]; then for u in $own; do echo "$u accept-$k" >> $O/red.txt; done; fi
done < $O/acc.uniq
