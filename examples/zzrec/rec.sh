# run by: script -qec "sh rec.sh" /dev/null ; answers to $OUT
T=$(tty)
TAB=$(printf '\t')
scope() { "$REC" scope "$1" "$T" 2>&1 >/dev/null; }
for opts in "sane" "sane -icanon min 3 time 5" "sane -echo" "sane cs7 parenb istrip" "sane -opost -ixon ignbrk" "sane -isig -icrnl inlcr igncr parmrk echonl"; do
  stty sane; stty $opts; S=$(stty -g)
  echo "# start: stty $opts" >> "$OUT"
  R=$(scope raw); R=${R%% *}
  stty "$S"; N=$(scope noecho); N=${N%% *}
  for F in "$S" "$R" "$N"; do for m in raw noecho; do
    stty "$F"; [ "$(stty -g)" = "$F" ] || echo "BAD $F" >> "$OUT"
    A=$(scope $m); echo "p$TAB$F$TAB$m$TAB${A%% *}" >> "$OUT"
  done; done
  for q in raw noecho raw+noecho noecho+raw; do
    stty "$S"; echo "s$TAB$S$TAB$q$TAB$(scope $q)" >> "$OUT"
  done
done
stty sane
for m in raw noecho; do echo "s$TAB-$TAB$m$TAB$(scope $m </dev/null)" >> "$OUT"; done
