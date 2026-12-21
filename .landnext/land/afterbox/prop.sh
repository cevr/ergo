#!/bin/sh
# prop.sh (afterbox, 2026-12-18, AFTER-LANDING-RUN-RUNS-IN-BOXES): the seeded property of after.sh against a reference model, with the stub
# instabox, the stub go and the stub systemd-run (fixtures/). Each seed draws K lines (1 to 8, each with its own exit; every line fails 99
# when its tree holds another line's edit), the agreement run's exit, AFTER_BOXES 3 to 8 (fewer slots than lines: a box runs several
# lines), and the stub's faults: creates that fail, boxes whose Go is not hel's, jobs lost or killed by memory, boxes lost at an exec, and
# a stop (TERM to after.sh at a drawn call). The model: row J of N.tsv is line J's text with line J's exit, and the stub saw line J run
# with that exit and read its log (STUB_DONE); or, only when a fault was drawn, "125<TAB>0" (not run); the TABLE line counts the reds
# (exit not 0, not "125 0") and the not run apart; the AGREE line holds the drawn exit (CRITICAL iff not 0) or says NOT RUN (only when a
# fault was drawn); the exit is 0 iff every line ran. When the derivation's own box failed twice there is no record and the TABLE line
# says NOT RUN (only when a fault was drawn). On every path, a stop included: no stub box is left, no ref but main and the keep
# refs is on the origin. Counts work, never times.
#   sh prop.sh                 seeds 1..PROP_SEEDS (20), PROP_JOBS (4) at once; last line "property: N seeds, F failed"
#   PROP_SEED=S sh prop.sh     replay seed S (keeps its folder, prints it)
#   PROP_MUTANT=FILE           a sed script applied first to a copy of this folder (its "# file:" lines name the files)
H=$(cd "$(dirname "$0")" && pwd); AB_LAND=$(dirname "$H")
if [ -n "${PROP_ONE:-}" ]; then T=$PROP_T; X=$PROP_X; else
T=$(mktemp -d /tmp/opencode/afterprop.XXXXXX) || exit 9
case $T in /tmp/opencode/afterprop.*) ;; *) echo "no temp folder"; exit 9;; esac
X=$H
if [ -n "${PROP_MUTANT:-}" ]; then X=$T/x/afterbox; mkdir -p "$T/x"; cp -r "$H" "$X"; for f in $(sed -n 's/^# file: //p' "$PROP_MUTANT"); do sed -i -f "$PROP_MUTANT" "$X/$f"; done; fi
fi
FX=$X/fixtures; . "$FX/lib.sh"
draw() { awk -v seed="$1" 'BEGIN{ srand(seed * 7919 + 104729); for (w = 0; w < 5; w++) rand()
  k=1+int(rand()*8); print "k", k; for (j = 1; j <= k; j++) { r=rand(); print "line", j, (r<0.55?0:(r<0.75?1:(r<0.9?2:3))) }
  print "boxes", 3+int(rand()*6); print "agree", (rand()<0.7?0:1)
  for (c = 1; c <= 30; c++) { r=rand(); if (r < 0.07) print "fault", "create", c; else if (r < 0.12) print "fault", "create", c, "badgo" }
  for (c = 1; c <= 80; c++) { r = rand(); if (r < 0.05) print "fault", "job", c, "kill"; else if (r < 0.08) print "fault", "job", c, "oom" }
  for (c = 1; c <= 400; c++) if (rand() < 0.01) print "fault", "exec", c, "lose"
  if (rand() < 0.2) print "fault", "exec", 3+int(rand()*60), "stop"
  if (rand() < 0.35) print "nofaults" }'; }
one() { s=$1; D=$T/s$s; mkdir -p "$D"; ( fx_env "$D"; draw "$s" > "$D/draw"
  grep -q '^nofaults' "$D/draw" || sed -n 's/^fault //p' "$D/draw" > "$D/faults"; ff=0; [ -s "$D/faults" ] && ff=1
  st=0; grep -q ' stop$' "$D/faults" && st=1
  fx_repo "$D"; k=$(sed -n 's/^k //p' "$D/draw"); nb=$(sed -n 's/^boxes //p' "$D/draw"); ag=$(sed -n 's/^agree //p' "$D/draw")
  fx_lines "$D/lines.tsv" $(awk '$1=="line"{printf "%s:%s ", $2, $3}' "$D/draw")
  echo "$ag" > "$D/agree.rc"; ( cd "$D/hub" && cp "$D/agree.rc" AGREE_RC && git add AGREE_RC && git commit -q --amend -m main && git push -q origin HEAD:refs/heads/main ) > /dev/null 2>&1
  fxM=$(git -C "$D/hub" rev-parse HEAD)
  AFTER_TEST_LINES=$D/lines.tsv AFTER_BOXES=$nb sh "$X/after.sh" 7 "$fxM" "$fxB" > "$D/out" 2>&1 & echo $! > "$D/after.pid"; wait $!; rc=$?
  bad() { echo "FAIL seed $s: $*"; exit 1; }
  [ -z "$(ls "$D/boxes" 2> /dev/null)" ] && [ -z "$(ls "$D/work"/*/pool/slot.*.box 2> /dev/null | xargs cat 2> /dev/null)" ] || bad "a box is left: $(ls "$D/boxes" | tr '\n' ' ')"
  refs=$(git -C "$D/origin.git" for-each-ref --format='%(refname)' | grep -v -x -E 'refs/heads/(main|wf10-keep/base|wf10-keep/main7)'); [ -z "$refs" ] || bad "refs left: $refs"
  if [ $rc = 130 ]; then [ $st = 1 ] || bad "exit 130 with no stop drawn"; echo "ok seed $s (stopped)"; exit 0; fi
  t=$D/async/7.tsv
  if [ ! -f "$t" ]; then { [ $ff = 1 ] && [ $rc != 0 ] && grep -a -q ' TABLE 7 .*NOT RUN, in boxes: no lines derived' "$D/mq/results.txt"; } || bad "no record (exit $rc)"; echo "ok seed $s (not derived)"; exit 0; fi
  [ "$(grep -c . "$t")" = "$k" ] || bad "$(grep -c . "$t") rows for $k lines"
  red=0; nr=0; j=1; while [ $j -le $k ]; do row=$(sed -n "${j}p" "$t"); e=$(printf '%s' "$row" | cut -f1); sec=$(printf '%s' "$row" | cut -f2); c=$(printf '%s' "$row" | cut -f3-)
    [ "$c" = "$(sed -n "${j}p" "$D/lines.tsv" | cut -f2-)" ] || bad "row $j is not line $j's text"
    want=$(awk -v j=$j '$1=="line" && $2==j {print $3}' "$D/draw")
    if [ "$e" = 125 ] && [ "$sec" = 0 ]; then [ $ff = 1 ] || bad "row $j not run with no fault drawn"; nr=$((nr+1)); grep -q 'NOT RUN' "$D/async/7-logs/$j.log" || bad "row $j not run, its log does not say why"
    else [ "$e" = "$want" ] || bad "row $j exit $e, line $j exits $want"; grep -q -x "line $j exit $want" "$D/done" || bad "row $j exit $e, but no box ran line $j to that exit"; [ "$e" = 0 ] || red=$((red+1)); fi
    j=$((j+1)); done
  tl=$(grep -a ' TABLE 7 ' "$D/mq/results.txt"); printf '%s' "$tl" | grep -q ": $red red of $k lines" || bad "TABLE line: $tl (want $red red)"
  if [ $nr = 0 ]; then printf '%s' "$tl" | grep -q 'not run' && bad "TABLE line names not run: $tl"; else printf '%s' "$tl" | grep -q ", $nr not run" || bad "TABLE line: $tl (want $nr not run)"; fi
  al=$(grep -a ' AGREE 7 ' "$D/mq/results.txt")
  if printf '%s' "$al" | grep -q 'NOT RUN'; then [ $ff = 1 ] || bad "AGREE not run with no fault drawn"
  else printf '%s' "$al" | grep -q "AGREE 7 exit $ag:" || bad "AGREE line: $al (want exit $ag)"; c=$(grep -a -c 'CRITICAL' "$D/mq/results.txt"); { [ "$ag" = 0 ] && [ $c = 0 ]; } || { [ "$ag" != 0 ] && [ $c = 1 ]; } || bad "CRITICAL lines $c for agree exit $ag"; fi
  grep -a -q ' GAP 7 ' "$D/mq/results.txt" || bad "no GAP line"
  nn=$(ls "$D/work"/*/pool/notrun | grep -c .); { [ $nn = 0 ] && [ $rc = 0 ]; } || { [ $nn != 0 ] && [ $rc != 0 ]; } || bad "exit $rc with $nn not run"
  echo "ok seed $s ($k lines, $nr not run, boxes made $(grep -c . "$D"/work/*/pool/boxes.made))" ) ; }
if [ -n "${PROP_ONE:-}" ]; then one "$PROP_ONE"; exit $?; fi
if [ -n "${PROP_SEED:-}" ]; then one "$PROP_SEED"; r=$?; echo "folder $T"; exit $r; fi
n=${PROP_SEEDS:-20}
seq 1 "$n" | PROP_T=$T PROP_X=$X xargs -P "${PROP_JOBS:-4}" -I{} env PROP_ONE={} sh "$H/prop.sh" > "$T/results" 2>&1
grep '^FAIL' "$T/results"; nf=$(grep -c '^FAIL' "$T/results"); no=$(grep -c '^ok seed' "$T/results")
[ $((nf + no)) = "$n" ] || { echo "property: $n seeds, but $no ok and $nf failed lines (results $T/results)"; exit 1; }
echo "property: $n seeds, $nf failed ($(grep -c 'stopped' "$T/results") stopped, $(grep -c -E '^ok seed .* [1-9][0-9]* not run' "$T/results") with a line not run)"
[ "$nf" = 0 ] && case $T in /tmp/opencode/afterprop.*) rm -r -f "$T";; esac
[ "$nf" = 0 ]
