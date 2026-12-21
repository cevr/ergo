#!/bin/sh
# samereds.sh: the lines of table 580 that hel ran and that are red, with each side's verdict (both exits are equal: compare.sh)
H=/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/async; X=/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/afterbox/live/s580/async; N=580
v() { rf=$(sed -n "$2p" "$1/$N.tsv" | cut -f3- | grep -o 'rows-[A-Za-z0-9_.-]*\.log' | head -n 1); o=$(grep -a -m1 -E '^--- FAIL' "$1/$N-logs/$2.log" | sed 's/ (.*//')
  [ -n "$o" ] || [ -z "$rf" ] || o=$(grep -a -E '^  (INVALID|TIMEOUT|SURVIVED|UNJUDGED)|^summary:|^mutants:|no .ergo files' "$1/$N-logs/$rf" | head -n 2 | tr '\n' '|')
  [ -n "$o" ] || o=$(grep -a -v -E '^[[:space:]]*$' "$1/$N-logs/$2.log" | tail -n 1); printf '%s' "$o" | sed 's#/data/home/t/##g; s#/workspaces/.work/ergo/async-[0-9]*-s[0-9]/##g' | cut -c1-140; }
awk -F'\t' '$1!=0 && $1!="NOT-RUN"{print NR}' $H/$N.tsv | while read -r j; do echo "$j hel $(sed -n "${j}p" $H/$N.tsv | cut -f1) box $(sed -n "${j}p" $X/$N.tsv | cut -f1)"; echo "   hel: $(v $H $j)"; echo "   box: $(v $X $j)"; done
