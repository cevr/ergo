#!/bin/sh
# test.sh (afterbox, 2026-12-18, AFTER-LANDING-RUN-RUNS-IN-BOXES): after.sh with the stubs (fixtures/), nothing live, nothing heavy.
#  1. every script parses;
#  2. the property (prop.sh, PROP_SEEDS default 20);
#  3. each mutant of mutants/ is RED under the property (40 seeds): (a) a failed box written as exit 0, (b) a row filed under another
#     line's number, (c) two lines sharing one dirty tree, (d) a box left behind after a stop;
#  4. rows the property does not draw: (e) every box's Go is not hel's: no line can be derived, so no record is written, the TABLE line
#     says NOT RUN with the cause, AGREE and GAP NOT RUN, no box left, exit not 0 (mutant: setup.sh's Go probe removed: the lines run);
#     (f) MAIN's bin/ergo does not build: the slots stop at the first setup that says so (boxes made at most 3: the agree, gap and derive
#     slots), TABLE NOT RUN naming it (mutant: setup exit 11 treated as a failed box: each slot makes its two boxes); (g) a record that exists is refused
#     and left as it was.
H=$(cd "$(dirname "$0")" && pwd); FX=$H/fixtures; AB_LAND=$(dirname "$H"); fail=0
ok() { echo "ok: $*"; }; no() { echo "FAIL: $*"; fail=1; }
for f in "$H/after.sh" "$H"/box/*.sh "$H/prop.sh" "$H/fixtures/lib.sh" "$H/fixtures/bin/go" "$H/fixtures/bin/instabox"; do sh -n "$f" || no "$f does not parse"; done; ok "parse"
PROP_SEEDS=${PROP_SEEDS:-20} sh "$H/prop.sh" | tail -n 3 > /tmp/opencode/afterbox-test.prop; r=$?; cat /tmp/opencode/afterbox-test.prop
grep -q ' 0 failed' /tmp/opencode/afterbox-test.prop && ok "property" || no "property"
for m in "$H"/mutants/*.sed; do o=$(PROP_SEEDS=40 PROP_MUTANT=$m sh "$H/prop.sh" 2>&1 | tail -n 1)
  case $o in *" 0 failed"*) no "mutant $(basename "$m") is not killed: $o";; "property: 40 seeds, "*) ok "mutant $(basename "$m") killed: $o";; *) no "mutant $(basename "$m"): $o";; esac; done
row() { D=$(mktemp -d /tmp/opencode/afterbox-row.XXXXXX); ( . "$FX/lib.sh"; fx_env "$D"; fx_repo "$D" $1; fx_lines "$D/lines.tsv" 1:0 2:1 3:0
  shift; env "$@" AFTER_TEST_LINES=$D/lines.tsv AFTER_BOXES=6 sh "$H/after.sh" 7 "$fxM" "$fxB" > "$D/out" 2>&1; echo $? > "$D/rc" ); echo "$D"; }
D=$(row "" BOX_GOVER=go9)
{ [ "$(cat "$D/rc")" != 0 ] && [ ! -e "$D/async/7.tsv" ] && grep -q 'TABLE 7 .*NOT RUN, in boxes: no lines derived: .*not hel.s go9' "$D/mq/results.txt" && grep -q 'AGREE 7 NOT RUN' "$D/mq/results.txt" && grep -q 'GAP 7 NOT RUN' "$D/mq/results.txt" && [ -z "$(ls "$D/boxes")" ]; } && ok "(e) a box whose Go is not hel's runs nothing" || no "(e) Go not hel's: $D"
D=$(row NOBUILD)
{ [ "$(cat "$D/rc")" != 0 ] && [ ! -e "$D/async/7.tsv" ] && [ "$(cat "$D"/work/*/pool/boxes.made | grep -c .)" -le 3 ] && grep -q 'TABLE 7 .*NOT RUN.*does not build' "$D/mq/results.txt" && [ -z "$(ls "$D/boxes")" ]; } && ok "(f) MAIN's bin/ergo does not build: the slots stop" || no "(f) NOBUILD: $D"
D=$(row ""); cp "$D/async/7.tsv" "$D/before.tsv"; ( . "$FX/lib.sh"; fx_env "$D"; sh "$H/after.sh" 7 "$(git -C "$D/hub" rev-parse HEAD)" "$(git -C "$D/hub" rev-parse HEAD~1)" > "$D/out2" 2>&1; echo $? > "$D/rc2" )
{ [ "$(cat "$D/rc2")" = 9 ] && cmp -s "$D/before.tsv" "$D/async/7.tsv" && grep -q 'exists' "$D/out2"; } && ok "(g) an existing record is refused" || no "(g) existing record: $D"
# (k, l) bin/ergo is made by the judged tree's scripts/build-ergo.sh (the stub leaves its mark in builds): once in each box set up, once by the agree
# item, once by the gap item, "go build" never; a tree without the script falls back to go build and the run is whole
D=$(row "" AFTER_AGREE_BODY= AFTER_GAP_BODY=); nb=$(cat "$D"/work/*/pool/boxes.made | grep -c .)
{ [ "$(cat "$D/rc")" = 0 ] && [ "$(sort -u "$D/builds")" = "script --only-stage0" ] && [ "$(grep -c . "$D/builds")" = $((nb + 2)) ] && grep -q 'AGREE 7 exit 0' "$D/mq/results.txt" && grep -q 'GAP 7 exit 0' "$D/mq/results.txt"; } && ok "(k) setup, agree and gap build by the tree's script" || no "(k) the tree's script: $D"
D=$(row NOSCRIPT AFTER_AGREE_BODY= AFTER_GAP_BODY=)
{ [ "$(cat "$D/rc")" = 0 ] && [ "$(sort -u "$D/builds")" = "go build" ] && grep -q 'AGREE 7 exit 0' "$D/mq/results.txt"; } && ok "(l) a tree older than the script falls back" || no "(l) no script: $D"
# (h, i, j) agree-line.sh: a run red only by the pinned record rows is "exit 0" naming them, no CRITICAL (mutant: the pinned file unread:
# CRITICAL); one more FOUND row, or a disagree on another tier, keeps exit 1 and CRITICAL (mutant: every record FOUND excused); a pinned
# row that is green is named "no longer red: remove it" (mutant: the gone list dropped)
G=$(mktemp -d /tmp/opencode/afterbox-agree.XXXXXX); printf 'p1\tpins hel: a\np2\tpins hel: b\n' > "$G/pin"
sm='agree 5 refused 0 disagree 0 of 5 (oracle go)\nnative agree 5 refused 0 disagree 0 of 5 (oracle go)\nrc native agree 5 leak 0 crash 0 refused 0 of 5 (oracle go)\n'
printf "FOUND p1 record: exit 0 |x\\ny\nFOUND p2 record: exit 0 |z\n$sm"'record agree 3 disagree 2 of 5\noracle wrong 0 known found 0 stale rows 0\n' > "$G/h.log"
printf "FOUND p1 record: exit 0 |x\nFOUND q record: exit 0 |z\n$sm"'record agree 3 disagree 2 of 5\noracle wrong 0 known found 0 stale rows 0\n' > "$G/i.log"
printf "FOUND p1 record: exit 0 |x\nagree 5 refused 0 disagree 1 of 5 (oracle go)\n"'record agree 4 disagree 1 of 5\noracle wrong 0 known found 0 stale rows 0\n' > "$G/i2.log"
sh "$H/agree-line.sh" 7 abc "$G/h.log" 1 "$G/pin" > "$G/h.out"; sh "$H/agree-line.sh" 7 abc "$G/i.log" 1 "$G/pin" > "$G/i.out"; sh "$H/agree-line.sh" 7 abc "$G/i2.log" 1 "$G/pin" > "$G/i2.out"
{ grep -q '^AGREE 7 exit 0 .*2 host-pinned record rows red by name.*p1 p2' "$G/h.out" && [ "$(grep -c . "$G/h.out")" = 1 ]; } && ok "(h) red only by pinned rows: exit 0, named" || no "(h) $G"
{ grep -q '^AGREE 7 exit 1: .*other red: FOUND q record' "$G/i.out" && grep -q '^CRITICAL' "$G/i.out" && grep -q '^AGREE 7 exit 1' "$G/i2.out" && grep -q '^CRITICAL' "$G/i2.out" && grep -q 'no longer red: .*p2' "$G/i2.out"; } && ok "(i, j) another red stays CRITICAL; a green pinned row is named" || no "(i, j) $G"
[ $fail = 0 ] && echo "test.sh: all green" || echo "test.sh: RED"
[ $fail = 0 ]
