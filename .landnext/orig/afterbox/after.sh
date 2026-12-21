#!/bin/sh
# after.sh N MAIN BASE (afterbox, 2026-12-18, AFTER-LANDING-RUN-RUNS-IN-BOXES): what mq.sh's after() did on hel (the after-landing table of
# v5/async5.sh, the agreement run, the gap line, the keep refs), with nothing but git and instabox on hel. Owner 2026-12-18: "there should be
# little to no load in this box at all"; "they should all just be verified in their own vm quickly".
#  1. the keep refs: MAIN pushed as wf10-keep/mainN and wf10-keep/base (as after() pushes them).
#  2. MAIN pushed as hel/after-N-<stamp> (deleted on every path); boxes from the READY ergo-main-* snapshot nearest MAIN among its ancestors.
#  3. one box derives the lines exactly as async5.sh does (hel's live v5/async5.sh, ASYNC_LIST_ONLY=1, in a clean tree at MAIN; the lines'
#     text names hel's async folder as it does on hel); the agreement run and the gap run each start in a box of their own meanwhile.
#  4. every derived line runs as an item in a box, in a CLEAN tree at MAIN of its own (box/item.sh), under its own memory bound and
#     "timeout 7200" as on hel; at most AFTER_BOXES (24) boxes at once in all.
#  5. THE SAME RECORD: A/N.tsv "exit<TAB>seconds<TAB>line" in line order, A/N-logs/K.log (and the rows-*.log a line writes); a line whose box
#     failed twice is "125<TAB>0<TAB>line", its log says why, and the TABLE line counts it as not run, apart from red. Then the lines
#     "TABLE N …", "AGREE N exit rc: …" (+ "CRITICAL: …" when not 0; its log Q/agreeN.log) and "GAP N exit rc (main …): …" (log
#     /tmp/opencode/gapN/gap.log) into Q/results.txt, by mq.sh's say form.
# Every box made is removed and the hel/after ref deleted on every path, a stop (TERM, INT, HUP) included. Exit 0 when every line ran.
# Switches: AFTER_WHAT (default "keep table agree gap"); AFTER_OUT (the record's folder, default land/async; a scratch run sets it);
# AFTER_Q (/tmp/opencode/mq); AFTER_BOXES (24); AFTER_MAKES (boxes one slot may make, 2); AFTER_ITEM_MINUTES (180); AFTER_WORK
# (/tmp/opencode/afterbox). Tests only: AFTER_HUB, AFTER_ORIGIN, AFTER_LINE_ASYNC (the folder the lines name), AFTER_ASYNC5,
# AFTER_TEST_LINES (async5's ASYNC_TEST_LINES), AFTER_AGREE_BODY, AFTER_GAP_BODY, AFTER_GAP_DIR, BOX_GOVER, BOX_STAGGER.
AB=$(cd "$(dirname "$0")" && pwd); LC_ALL=C; export LC_ALL # (comm and sort of the gap lists agree on one order)
N=$1; M=$2; B=$3
[ -n "$N" ] && [ -n "$M" ] && [ -n "$B" ] || { echo "usage: after.sh N MAIN BASE"; exit 9; }
HUB=${AFTER_HUB:-/home/exedev/Developer/personal/ergo}; LD=$HUB/tmp/orchestrate/wf10-hel/land
A=${AFTER_OUT:-$LD/async}; LA=${AFTER_LINE_ASYNC:-/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/async}
Q=${AFTER_Q:-/tmp/opencode/mq}; ORG=${AFTER_ORIGIN:-origin}; NB=${AFTER_BOXES:-24}; WHAT=" ${AFTER_WHAT:-keep table agree gap} "
A5=${AFTER_ASYNC5:-/home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/land/v5/async5.sh}; GD=${AFTER_GAP_DIR:-/tmp/opencode/gap$N}
command -v instabox > /dev/null 2>&1 || PATH=$HOME/.local/bin:$PATH; export PATH
M=$(git -C "$HUB" rev-parse -q --verify "$M^{commit}") && B=$(git -C "$HUB" rev-parse -q --verify "$B^{commit}") || { echo "after.sh: MAIN or BASE is not a commit of $HUB"; exit 9; }
mkdir -p "$Q" && touch "$Q/results.txt" || exit 9
say() { echo "$(date -u +%H:%MZ) $*" | cut -c1-600 >> "$Q/results.txt"; }
case $WHAT in *" table "*) if [ -s "$A/$N.tsv" ] || [ -e "$A/$N-queue" ]; then echo "after.sh: $A/$N.tsv exists: a table of this landing ran; move it to run again"; exit 9; fi;; esac
stamp=$(date -u +%H%M%S); name=$N-$stamp; W=${AFTER_WORK:-/tmp/opencode/afterbox}/$name; P=$W/pool
mkdir -p "$P/items" "$P/claim" "$P/rc" "$P/where" "$P/tries" "$P/notrun" || exit 9
: > "$P/boxes.made"; : > "$P/boxes.removed"; : > "$P/boxes.ready"; : > "$P/pids"; : > "$P/boxfail"
t0=$(date +%s); echo "AFTERBOX $N at $M since $B: work $W"
# cleanup: every slot stopped (each removes its box), then every box this run made and not yet removed, then any box named row-ab-NAME-*
# instabox still lists, then the pushed ref; a second signal does not run it again (v14box's prop seed 63)
ab_rm() { instabox rm "$1" --yes > /dev/null 2>&1; echo "$1" >> "$P/boxes.removed"; }
cleanup() { [ -f "$P/cleaned" ] && return 0; : > "$P/cleaned"; trap '' INT TERM HUP
  for p in $(cat "$P/pids"); do kill -0 "$p" 2> /dev/null && kill "$p" 2> /dev/null; done; wait
  for b in $(cat "$P/boxes.made"); do grep -q -F -x -e "$b" "$P/boxes.removed" || ab_rm "$b"; done
  for b in $(instabox ls 2> /dev/null | grep -o -E "row-ab-$name-[A-Za-z0-9-]*" | sort -u); do ab_rm "$b"; done
  for t in 1 2 3; do [ -f "$P/ref.pushed" ] && git -C "$HUB" push -q "$ORG" ":refs/heads/$(cat "$P/ref.pushed")" > /dev/null 2>&1 && rm -f "$P/ref.pushed"; done
  [ -f "$P/ref.pushed" ] && echo "after.sh: the ref $(cat "$P/ref.pushed") could not be deleted"; return 0; }
trap cleanup EXIT; trap 'cleanup; exit 130' INT TERM HUP
case $WHAT in *" keep "*) git -C "$HUB" push -q "$ORG" "$M:refs/heads/wf10-keep/main$N" "$M:refs/heads/wf10-keep/base" > /dev/null 2>&1 || echo "after.sh: the keep refs were not pushed";; esac
# the snapshot: the READY ergo-main-<hex> that is an ancestor of M with the fewest commits to M (v5box r2)
instabox snapshot ls --json > "$P/snaps.json" 2>&1 || :
snap=$(jq -r '(if type=="array" then . else .items end)[] | select(.name|test("^ergo-main-[0-9a-f]{7,40}$")) | select((.status // "ready") == "ready") | .name' "$P/snaps.json" 2> /dev/null |
  while IFS= read -r s; do c=$(git -C "$HUB" rev-parse -q --verify "${s#ergo-main-}^{commit}" 2> /dev/null) || continue
    git -C "$HUB" merge-base --is-ancestor "$c" "$M" 2> /dev/null || continue; echo "$(git -C "$HUB" rev-list --count "$c..$M") $s"; done | sort -n | head -n 1 | cut -d' ' -f2)
ref=hel/after-$name; fatal=
if [ -z "$snap" ]; then fatal="no READY ergo-main-* snapshot is an ancestor of $M"
elif git -C "$HUB" push -q "$ORG" "$M:refs/heads/$ref" > "$P/push.log" 2>&1; then echo "$ref" > "$P/ref.pushed"
else fatal="MAIN could not be pushed as $ref ($(tail -n 1 "$P/push.log"))"; fi
GOVER=${BOX_GOVER-$(go version 2> /dev/null | awk '{print $3}')}
printf 'name=%s\nM=%s\nREF=%s\nsnap=%s\nMAKES=%s\nMIN=%s\nSTAGGER=%s\nXDIR=%s\n' "$name" "$M" "$ref" "$snap" "${AFTER_MAKES:-2}" "${AFTER_ITEM_MINUTES:-180}" "${BOX_STAGGER:-3}" "$A/$N-logs" > "$P/env"
mkdir -p "$P/kit" && cp "$AB/box/setup.sh" "$AB/box/item.sh" "$AB/box/systemd-run.shim" "$P/kit/" && cp "$A5" "$P/kit/async5.sh" && cp "$(dirname "$A5")/rows-to-judge.py" "$P/kit/" || exit 9
printf 'GOVER=%s\nM=%s\nN=%s\nLA=%s\n' "$GOVER" "$M" "$N" "$LA" > "$P/kit/box.env"
tl=; if [ -n "${AFTER_TEST_LINES:-}" ]; then cp "$AFTER_TEST_LINES" "$P/kit/lines.test" || exit 9; tl='ASYNC_TEST_LINES=$HOME/mq/lines.test '; fi
tar -C "$P/kit" -cf "$P/kit.tar" . || exit 9
[ -z "$fatal" ] && echo "AFTERBOX: boxes row-ab-$name-<slot> from $snap at $ref, at most $NB at once"
# item ID OUT BODY: P/items/ID.sh (run in the box in a clean tree) and ID.out (its log's path on hel)
item() { printf '%s\n' "$3" > "$P/items/$1.sh"; printf '%s\n' "$2" > "$P/items/$1.out"; echo "$1" >> "$P/list.$4"; }
slot() { sh "$AB/box/slot.sh" "$P" "$1" "$2" "$3" > /dev/null 2>&1 < /dev/null & echo $! >> "$P/pids"; }
why() { w=$(cat "$P/notrun/$1" 2> /dev/null); [ -n "$w" ] || w="no box took it: $( { cat "$P/fatal" 2> /dev/null; echo "${fatal:-}"; tail -n 3 "$P/boxfail"; } | grep . | tr '\n' ';')"; printf '%s' "$w" | cut -c1-400; }
used=0
case $WHAT in *" agree "*) mkdir -p "$Q"
  item agree "$Q/agree$N.log" "${AFTER_AGREE_BODY:-CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && GOMAXPROCS=4 sh compiler/nb2/nb2agree.sh \$HOME/agree$N}" agree
  [ -n "$fatal" ] || { slot a agree 0; used=$((used+1)); };; esac
case $WHAT in *" gap "*) mkdir -p "$GD"
  item gap "$GD/gap.log" "${AFTER_GAP_BODY:-CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && timeout 3600s sh compiler/nb2/nb2gap.sh \$HOME/gapout -v}" gap
  [ -n "$fatal" ] || { slot g gap 0; used=$((used+1)); };; esac
k=0; tfat=
case $WHAT in *" table "*)
  mkdir -p "$A/$N-logs" "$W/derive"
  item derive "$W/derive/list.out" "mkdir -p \$HOME/dv && ln -s -f -n \$PWD \$HOME/dv/s1 && ${tl}ASYNC_LIST_ONLY=1 ASYNC_TEST_DIR=\$HOME/dv ASYNC_OUT=$LA sh \$HOME/mq/async5.sh $N $M $B 1" derive
  if [ -z "$fatal" ]; then slot 1 derive 1; dp=$(tail -n 1 "$P/pids"); wait "$dp"; fi
  if [ "$(cat "$P/rc/derive" 2> /dev/null)" = 0 ]; then grep -a -E "^[0-9]+G$(printf '\t')" "$W/derive/list.out" > "$W/lines.tsv"; k=$(grep -c . "$W/lines.tsv"); fi
  if [ "$k" -gt 0 ]; then
    j=0; while IFS="$(printf '\t')" read -r mem c; do j=$((j+1)); printf '%s\n' "$c" > "$P/items/line-$j.cmd"
      item "line-$j" "$A/$N-logs/$j.log" "c=\$(cat \$HOME/mq/line-$j.cmd); systemd-run --user --scope -q -p MemoryMax=$mem -p MemorySwapMax=0 -- nice -n 19 timeout 7200 sh -c \"\$c\"" lines
    done < "$W/lines.tsv"
    ns=$((NB - used)); [ $ns -gt $k ] && ns=$k; [ $ns -lt 1 ] && ns=1
    if [ -z "$fatal" ] && [ ! -f "$P/fatal" ]; then i=1; while [ $i -le $ns ]; do slot $i lines 0; i=$((i+1)); done; fi
  else tfat="no lines derived: $( { why derive; echo; grep -a -v -E "^[0-9]+G$(printf '\t')" "$W/derive/list.out" 2> /dev/null | tail -n 3; } | tr '\n' ';' | cut -c1-300)"; fi
  ;;
esac
wait
# a kept derive box no slot of the lines took (no lines, or a fatal run) goes now
if [ -s "$P/slot.1.box" ]; then b=$(cat "$P/slot.1.box"); grep -q -F -x -e "$b" "$P/boxes.removed" || ab_rm "$b"; : > "$P/slot.1.box"; fi
case $WHAT in *" table "*)
  out=$A/$N.tsv; [ "$k" = 0 ] || : > "$out.t"; nr=0; j=1
  while [ $j -le $k ]; do c=$(cat "$P/items/line-$j.cmd")
    if [ -f "$P/rc/line-$j" ]; then printf '%s\t%s\t%s\n' "$(cat "$P/rc/line-$j")" "$(sed -n 's/.* seconds \([0-9]*\).*/\1/p' "$P/where/line-$j")" "$c" >> "$out.t"
    else nr=$((nr+1)); printf '125\t0\t%s\n' "$c" >> "$out.t"; echo "AFTERBOX: line $j NOT RUN (a box failure is never an exit): $(why "line-$j")" >> "$A/$N-logs/$j.log"; fi
    j=$((j+1)); done
  [ "$k" = 0 ] || mv "$out.t" "$out"
  red=$(awk -F'\t' '$1 != 0 && !($1 == 125 && $2 == 0)' "$out" | grep -c .)
  # (the root, 16:16Z) a red line is named by its number and its first failing name: the first "--- FAIL" of its log, else its runner's
  # verdict ("summary:" or "mutants:"), else its last line (an exit 124 with no output says so)
  firstfail() { v=$(grep -a -m1 -E '^--- FAIL' "$A/$N-logs/$1.log" 2> /dev/null | sed 's/^--- FAIL: //; s/ (.*//'); [ -n "$v" ] || v=$(grep -a -m1 -E '^  (INVALID|TIMEOUT|SURVIVED|UNJUDGED|GAP|FAILED|ERROR) ' "$A/$N-logs/$1.log" 2> /dev/null | sed 's/^ *//')
    [ -n "$v" ] || v=$(grep -a -E '^(summary|mutants):' "$A/$N-logs/$1.log" 2> /dev/null | tail -n 1 | sed 's/ 0 [a-z]*,*//g')
    [ -n "$v" ] || v=$(grep -a -v -E '^[[:space:]]*$|^--- rows-' "$A/$N-logs/$1.log" 2> /dev/null | tail -n 1); [ -n "$v" ] || v="no output"; printf "%s" "$v" | sed "s#/data/home/t/##g" | cut -c1-60; }
  reds=$(awk -F'\t' '$1 != 0 && !($1 == 125 && $2 == 0) { print NR, $1 }' "$out" | while read -r rj re; do printf '%s(%s) %s; ' "$rj" "$re" "$(firstfail "$rj" "$re")"; done | tee "$A/$N-reds.txt")
  if [ "$k" = 0 ]; then say "TABLE $N (main $(echo $M | cut -c1-10), since $(echo $B | cut -c1-10)): NOT RUN, in boxes: $tfat"
  else say "TABLE $N (main $(echo $M | cut -c1-10), since $(echo $B | cut -c1-10)): $red red of $k lines$( [ $nr = 0 ] || echo ", $nr not run (box failures)") (each red: LINE(EXIT) first failing name; all in $N-reds.txt): $reds"; fi;;
esac
case $WHAT in *" agree "*)
  if [ -f "$P/rc/agree" ]; then rc=$(cat "$P/rc/agree"); echo "AFTERBOX: ran in $(cat "$P/where/agree")" >> "$Q/agree$N.log"
    # judged with agree-host-pinned.txt (the record rows that pin hel's host; agree-line.sh)
    sh "$AB/agree-line.sh" "$N" "$M" "$Q/agree$N.log" "$rc" ${AFTER_PINNED:-} | while IFS= read -r l; do say "$l"; done
  else echo "AFTERBOX: NOT RUN: $(why agree)" >> "$Q/agree$N.log"; say "AGREE $N NOT RUN (box failures, never an exit): $(why agree)"; fi;;
esac
case $WHAT in *" gap "*)
  if [ -f "$P/rc/gap" ]; then
    # (the root, 16:16Z) the refused functions, one "NAME<TAB>cause" a line, in GD/refused.txt; the GAP line names those new and gone
    # since the newest earlier gap log (/tmp/opencode/gapK/gap.log, K < N)
    grep -a -E '^[A-Za-z_][A-Za-z0-9_]*\.[^[:space:]]+	' "$GD/gap.log" | sort -u > "$GD/refused.txt"
    pg=$(for d in "$(dirname "$GD")"/gap[0-9]*; do k=${d##*/gap}; case $k in *[!0-9]*|'') continue;; esac; [ "$k" -lt "$N" ] && [ -s "$d/gap.log" ] && echo "$k"; done | sort -n | tail -n 1)
    ch=; if [ -n "$pg" ]; then pd=$(dirname "$GD")/gap$pg; [ -s "$pd/refused.txt" ] || grep -a -E '^[A-Za-z_][A-Za-z0-9_]*\.[^[:space:]]+	' "$pd/gap.log" | sort -u > "$pd/refused.txt"
      ch="; since $pg: new $(cut -f1 "$GD/refused.txt" | sort -u | comm -13 "$(cut -f1 "$pd/refused.txt" | sort -u > "$GD/prev.names"; echo "$GD/prev.names")" - | tr '\n' ' ')gone $(cut -f1 "$GD/refused.txt" | sort -u | comm -23 "$GD/prev.names" - | tr '\n' ' ')(lists $GD/refused.txt, $pd/refused.txt)"; fi
    say "GAP $N exit $(cat "$P/rc/gap") (main $(echo $M | cut -c1-10)): $(grep -a -E 'lowered [0-9]+ refused [0-9]+' "$GD/gap.log" | tail -n 2 | cut -c1-120 | tr "\n" ";")$ch"
  else echo "AFTERBOX: NOT RUN: $(why gap)" >> "$GD/gap.log"; say "GAP $N NOT RUN (box failures, never an exit): $(why gap)"; fi;;
esac
cleanup
echo "AFTERBOX $N done: wall $(( $(date +%s) - t0 )) s, boxes made $(grep -c . "$P/boxes.made"), removed $(sort -u "$P/boxes.removed" | grep -c .), lines $k, not run $(ls "$P/notrun" | grep -c .), box failures $(cat "$P"/tries/* 2> /dev/null | grep -c .)"
[ "$(ls "$P/notrun" | grep -c .)" = 0 ] && [ -z "$fatal" ] && [ -z "$tfat" ]
