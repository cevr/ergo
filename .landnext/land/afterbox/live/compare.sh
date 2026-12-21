#!/bin/sh
# compare.sh N HELDIR BOXDIR: line by line, hel's record (HELDIR/N.tsv) against the boxes' (BOXDIR/N.tsv): the lines whose exit differs,
# with each side's first failing name (a "--- FAIL", a mutant runner's verdict detail, else the log's last line).
N=$1; H=$2; X=$3
ff() { l=$1/$N-logs/$2.log; rf=$(sed -n "$2p" "$1/$N.tsv" | cut -f3- | grep -o 'rows-[A-Za-z0-9_.-]*\.log' | head -n 1)
  v=$(grep -a -m1 -E '^--- FAIL' "$l" 2> /dev/null | sed 's/ (.*//')
  [ -n "$v" ] || [ -z "$rf" ] || v=$(grep -a -m1 -E '^  (INVALID|TIMEOUT|SURVIVED|UNJUDGED|GAP|FAILED|ERROR) ' "$1/$N-logs/$rf" 2> /dev/null | sed 's/^ *//')
  [ -n "$v" ] || [ -z "$rf" ] || v=$(grep -a -E '^(summary|mutants):|no .ergo files' "$1/$N-logs/$rf" 2> /dev/null | tail -n 1)
  [ -n "$v" ] || v=$(grep -a -v -E '^[[:space:]]*$' "$l" 2> /dev/null | tail -n 1)
  printf '%s' "${v:-no output}" | sed 's#/data/home/t/##g; s#/workspaces/.work/ergo/async-[0-9]*-s[0-9]/##g' | cut -c1-150; }
k=$(grep -c . "$H/$N.tsv"); [ "$k" = "$(grep -c . "$X/$N.tsv")" ] || echo "ROWS differ: hel $k, boxes $(grep -c . "$X/$N.tsv")"
same=0; diff=0; j=1; while [ $j -le $k ]; do he=$(sed -n "${j}p" "$H/$N.tsv" | cut -f1); be=$(sed -n "${j}p" "$X/$N.tsv" | cut -f1)
  [ "$(sed -n "${j}p" "$H/$N.tsv" | cut -f3-)" = "$(sed -n "${j}p" "$X/$N.tsv" | cut -f3-)" ] || echo "line $j: TEXT differs"
  if [ "$he" = "$be" ]; then same=$((same+1)); else diff=$((diff+1)); echo "line $j hel $he ($(sed -n "${j}p" "$H/$N.tsv" | cut -f2) s) box $be ($(sed -n "${j}p" "$X/$N.tsv" | cut -f2) s) :: $(sed -n "${j}p" "$H/$N.tsv" | cut -f3- | cut -c1-90 | sed 's/.*ergo-self verify/ergo-self verify/')"; echo "    hel: $(ff "$H" $j)"; echo "    box: $(ff "$X" $j)"; fi
  j=$((j+1)); done
echo "COMPARE $N: $k lines, $same same exit, $diff differ"
