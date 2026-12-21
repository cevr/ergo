#!/bin/sh
# verdicts.sh N: each red line of land/async/N.tsv: its number, exit, first failing name or verdict line (from K.log, or the rows-*.log the line tees), and
# the exit of the same command in hel's table 580 when it is there.
A=/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/async; N=$1
awk -F'\t' '$1!=0{print NR}' $A/$N.tsv | while read -r j; do c=$(sed -n "${j}p" $A/$N.tsv | cut -f3-); e=$(sed -n "${j}p" $A/$N.tsv | cut -f1)
  rl=$(printf '%s' "$c" | grep -o 'rows-[A-Za-z0-9_.-]*\.log' | head -n 1)
  v=$(grep -a -m1 -E '^--- FAIL' $A/$N-logs/$j.log | cut -c1-100)
  [ -n "$v" ] || { [ -n "$rl" ] && v=$(grep -a -E '^summary:|^mutants:' $A/$N-logs/$rl | tail -n 1 | cut -c1-140); }
  [ -n "$v" ] || v=$(grep -a -v '^\s*$' $A/$N-logs/$j.log | tail -n 1 | cut -c1-140)
  h=$(awk -F'\t' -v c="$c" '$3==c{print $1; exit}' $A/580.tsv)
  pk=$(printf '%s' "$c" | grep -o -E '\./[A-Za-z0-9_/.-]+$|\./[A-Za-z0-9_/.-]+ 2>' | head -n 1 | cut -d' ' -f1)
  echo "line $j exit $e $pk [hel 580: ${h:-not in 580}] :: $v"; done
