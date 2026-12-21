#!/bin/sh
# v5/test.sh: the law of AFTER-TABLE-GROUPS-ROWS-AND-BATCH-SUBTRACTS-BASE-REDS. No real lane, no build, no real go: tiny git repositories in a temp folder
# under /tmp/opencode and the stubs of fixtures/bin first on PATH. Prints "ok <fixture> good|bad" (bad: the input the old scripts got wrong) or
# "FAIL <fixture> ...", and exits 1 when any FAIL. TEST_OLD=1 runs fixtures 1 and 2 against the live async4.sh and myrunB.sh (the red before).
V=$(cd "$(dirname "$0")" && pwd); LAND=$(dirname "$V"); F=$V/fixtures
T=$(mktemp -d /tmp/opencode/v5test.XXXXXX) || exit 9
case $T in /tmp/opencode/v5test.*) ;; *) echo "no temp folder"; exit 9;; esac
export PATH="$F/bin:$PATH" GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t GIT_CONFIG_NOSYSTEM=1 HOME=$T
chmod +x "$F/bin/go" "$F/bin/systemd-run" "$F/bin/work" "$F/bin/lanework.sh"
fails=0
ok() { echo "ok $*"; }
bad() { echo "FAIL $*"; fails=$((fails+1)); }
commit() { git -C "$1" add -A && git -C "$1" commit -q -m "$2" && git -C "$1" rev-parse HEAD; }

# ---- 1. rows: two packages gain 3 and 2 rows, one row only moves, one keeps its name and changes its "to"
R=$T/rows; mkdir -p $R/pa/testdata $R/pb/testdata; git init -q $R
cp $F/rows/pa.base.json $R/pa/testdata/mutants.json; cp $F/rows/pb.base.json $R/pb/testdata/mutants.json; b1=$(commit $R base)
cp $F/rows/pa.main.json $R/pa/testdata/mutants.json; cp $F/rows/pb.main.json $R/pb/testdata/mutants.json; m1=$(commit $R main)
if [ -n "$TEST_OLD" ]; then A=$LAND/async4.r0.sh; else A=$V/async5.sh; fi
mkdir -p $T/at; ln -s $R $T/at/s1
ASYNC_LIST_ONLY=1 ASYNC_TEST_DIR=$T/at ASYNC_OUT=$T/aout sh $A 91 $m1 $b1 1 > $T/list.txt 2>&1; rc=$?
grep -a 'scripts/mutants -fresh' $T/list.txt | cut -f2- > $T/mlines.txt
nl=$(grep -c . $T/mlines.txt)
want() { # want PKG NAMES...: one line for PKG naming exactly NAMES and demanding "N judged: N killed"
  p=$1; shift; n=$#; ln=$(grep -a " $p 2>&1" $T/mlines.txt); [ "$(printf '%s\n' "$ln" | grep -c .)" = 1 ] || { echo "  $p: $(printf '%s\n' "$ln" | grep -c .) lines"; return 1; }
  got=$(printf '%s\n' "$ln" | sed -n "s/.*-run '^(\([^)]*\))\$'.*/\1/p" | tr '|' '\n' | LC_ALL=C sort | tr '\n' ' ')
  exp=$(printf '%s\n' "$@" | LC_ALL=C sort | tr '\n' ' ')
  [ "$got" = "$exp" ] || { echo "  $p: names [$got], want [$exp]"; return 1; }
  case "$ln" in *"mutants: $n judged: $n killed"*) ;; *) echo "  $p: does not demand $n judged: $n killed"; return 1;; esac; }
w1=$(want pa n1 n2 n3) && w2=$(want pb p1 p2 q1)
if [ $rc = 0 ] && [ "$nl" = 2 ] && [ -z "$w1$w2" ]; then ok rows good; else bad "rows good: list exit $rc, $nl mutants lines (want 2):$w1$w2"; sed 's/^/  | /' $T/mlines.txt | cut -c1-240; fi
# bad: the line that names the changed row q1 must fail on 2 of 3 killed, on a survivor and on 0 judged, and pass on 3 of 3
runl() { (cd $R && STUB_LOGS=$F/logs/$1 sh -c "$2" > /dev/null 2>&1); }
lq=$(grep -a "q1" $T/mlines.txt | head -n 1)
if [ -z "$lq" ]; then bad "rows bad: no line names q1, the row whose \"to\" changed"
elif runl f1-low "$lq" || runl f1-surv "$lq" || runl f1-zero "$lq"; then bad "rows bad: the q1 line passes on a log with fewer than 3 killed"
elif ! runl f1-ok "$lq"; then bad "rows bad: the q1 line fails on mutants: 3 judged: 3 killed"
else ok rows bad; fi

# ---- 2. base reds: the decision (base-reds.sh, or myrunB's "[ $r = 0 ] || bad=1") and the live verdict lines of the batch script
if [ -n "$TEST_OLD" ]; then S=/tmp/opencode/myrunB.r2.sh; else S=$V/myrunC.sh; fi
verdict() { # verdict BAD: run the script's own verdict lines with bad=BAD and two merged units; prints them
  O=$T/v.$$.$1; mkdir -p $O; printf 'h1 U1\nh2 U2\n' > $O/in.txt; : > $O/left.txt; : > $O/red.txt
  { echo "bad=$1; O=$O; name=fx; M=m0"; grep -a -E '^\[ \$bad = 0 \] \|\| echo "SHARED|^g=0; rd=0; hd=0;|^while read -r h u; do if grep -q|^echo "BATCH \$name merged' "$S"; } > $O/v.sh
  sh $O/v.sh; }
decide() { # decide HEADLOG BASELOG: bad=0|1 and the decision's line
  if [ -n "$TEST_OLD" ]; then echo 1; return; fi
  sh $V/base-reds.sh "the std checks" gotest "$1" "$2" github.com/cevr/ergo/internal/stage0/stdlib >&2 && echo 0 || echo 1; }
L2=$F/logs/f2; : > $T/empty.log
# bad (the old scripts held both units): the base fails {A, B} too
d=$(decide $L2/head-AB.log $L2/base-AB.log 2> $T/d1.txt); out=$(verdict $d)
if grep -q '^KNOWN AT BASE the std checks: TestA TestB' $T/d1.txt && [ "$(printf '%s\n' "$out" | grep -c ' GREEN$')" = 2 ] && printf '%s\n' "$out" | grep -q '^BATCH fx merged m0: 2 green, 0 red, 0 held, 0 left out'; then ok base-reds bad
else bad "base-reds bad: base fails {A,B}: $(cat $T/d1.txt) :: $(printf '%s\n' "$out" | tr '\n' ' ')"; fi
# good: the base fails {A} only: held, B named; an empty log with exit 1 at both: held; a build failure: held
d=$(decide $L2/head-AB.log $L2/base-A.log 2> $T/d2.txt); out=$(verdict $d)
d3=$(decide $T/empty.log $T/empty.log 2> $T/d3.txt); out3=$(verdict $d3)
d4=$(decide $L2/head-build.log $L2/head-build.log 2> $T/d4.txt)
if grep -q '^NEW AT HEAD the std checks: TestB ' $T/d2.txt && [ "$(printf '%s\n' "$out" | grep -c ' HELD:')" = 2 ] && [ "$(printf '%s\n' "$out3" | grep -c ' HELD:')" = 2 ] && grep -q '^UNNAMED RED' $T/d3.txt && [ "$d4" = 1 ] && grep -q '^UNNAMED RED' $T/d4.txt; then ok base-reds good
else bad "base-reds good: $(cat $T/d2.txt $T/d3.txt $T/d4.txt | tr '\n' ' ') :: $(printf '%s\n' "$out" | tr '\n' ' ')"; fi

if [ -n "$TEST_OLD" ]; then echo "TEST_OLD: fixtures 1 and 2 only; $fails failed"; [ $fails = 0 ]; exit $?; fi

# ---- 3. fixpoint: an import added under compiler/nb2 runs it; a body edit there does not; a change under compiler/cmd/ergo-nb2 does
X=$T/fx; mkdir -p $X/compiler/nb2; git init -q $X; printf 'package x\n\nimport strings\n\nfn f() Int {\n  1\n}\n' > $X/compiler/nb2/x.ergo; c0=$(commit $X c0)
printf 'package x\n\nimport strings\nimport compiler/nb2/mir\n\nfn f() Int {\n  1\n}\n' > $X/compiler/nb2/x.ergo; c1=$(commit $X c1)
printf 'package x\n\nimport strings\nimport compiler/nb2/mir\n\nfn f() Int {\n  2 // import nothing\n}\n' > $X/compiler/nb2/x.ergo; c2=$(commit $X c2)
mkdir -p $X/compiler/cmd/ergo-nb2; printf 'package main\n' > $X/compiler/cmd/ergo-nb2/main.ergo; c3=$(commit $X c3)
nf() { (cd $X && sh $V/needs-fixpoint.sh $1 $2 > /dev/null); echo $?; }
if [ "$(nf $c0 $c1)" = 0 ] && [ "$(nf $c2 $c3)" = 0 ]; then ok fixpoint good; else bad "fixpoint good: import added $(nf $c0 $c1), ergo-nb2 $(nf $c2 $c3) (want 0 0)"; fi
if [ "$(nf $c1 $c2)" = 1 ]; then ok fixpoint bad; else bad "fixpoint bad: a body edit under compiler/nb2 gives $(nf $c1 $c2) (want 1)"; fi

# ---- 4. the "-run" skip: a line naming one new and one old row is run; a line naming only new rows is skipped
O4=$T/o4; mkdir -p $O4; echo pa > $O4/rows.ok; printf 'pa n1\npa n2\n' > $O4/rows.okrows
if sh $V/run-skip.sh "go run ./scripts/mutants -fresh -workers 2 -run '^(n1|n2)\$' pa" $O4 > /dev/null && sh $V/run-skip.sh "go run ./scripts/mutants -fresh -run '^n1\$' pa" $O4 > /dev/null; then ok run-skip good; else bad "run-skip good: a line of new rows only is not skipped"; fi
if ! sh $V/run-skip.sh "go run ./scripts/mutants -fresh -workers 2 -run '^(n1|o1)\$' pa" $O4 > /dev/null && ! sh $V/run-skip.sh "go run ./scripts/mutants -fresh pa" $O4 > /dev/null; then ok run-skip bad; else bad "run-skip bad: a line naming an old row (or every row) is skipped"; fi

# ---- 5. async5.sh end to end on the stubs (not list-only): the two grouped lines run and pass on 3 of 3 killed
mkdir -p $T/at5; ln -s $R $T/at5/s1
STUB_LOGS=$F/logs/f1-ok ASYNC_TEST_DIR=$T/at5 ASYNC_OUT=$T/aout5 sh $V/async5.sh 92 $m1 $b1 1 > $T/async5.txt 2>&1; rc=$?
if [ $rc = 0 ] && grep -q '^ASYNC 92 at .*: lines [0-9]*, red 0, not run 0' $T/async5.txt && [ "$(awk -F'\t' '$3 ~ /scripts\/mutants -fresh/ && $1 == 0' $T/aout5/92.tsv | grep -c .)" = 2 ]; then ok async5-e2e good; else bad "async5-e2e: exit $rc :: $(tail -n 5 $T/async5.txt | tr '\n' ' ')"; fi

# ---- 6. myrunC.sh end to end on the stubs: a hub, a base and two heads
H=$T/hub; mkdir -p $H; cp -R $F/repo/. $H/; git init -q $H; B=$(commit $H base)
git -C $H checkout -q -b h1; printf 'package x\n\nimport compiler/nb2/mir\n\nfn f() Int {\n  1\n}\n' > $H/compiler/nb2/x.ergo
printf '{\n  "about": "e2e pa",\n  "mutants": [\n    {"name":"old1","file":"pa/a.go","from":"a","to":"b","killers":["pa:T"]},\n    {"name":"new1","file":"pa/a.go","from":"c","to":"d","killers":["pa:T"]}\n  ]\n}\n' > $H/pa/testdata/mutants.json; H1=$(commit $H h1)
git -C $H checkout -q -b h2 $B; printf 'package y\n\nfn g() Int {\n  3\n}\n' > $H/compiler/other/y.ergo; H2=$(commit $H h2); git -C $H checkout -q $B 2>/dev/null
export HUB=$H STUB_HUB=$H LANEWORK=$F/bin/lanework.sh LANE_DIR=$T/lanes UD=$F/units; mkdir -p $LANE_DIR
STUB_BUILDS=$T/builds1 STUB_LOGS=$F/logs/e2e-known BATCH_OUT=$T/b1 sh $V/myrunC.sh e2e1 $B plain $H1=U1 > $T/e2e1.txt 2>&1; rc1=$?
e=$T/e2e1.txt; miss=""
for p in "^IN U1 " "^BATCH e2e1 MERGE HEAD " "^DONE U1 exit 0" "^KNOWN AT BASE the std checks: TestStdHostProvidersHaveAuthority TestStdLawLedger" "^native fixpoint exit 0 (an import added under compiler/nb2" "^new rows of pa exit 0" "^accept 1 SKIPPED \[U1 \]" "^accept 2 NOT SKIPPED \[U1 \] :: it names rows the shared step did not judge (old against the base): old1" "^accept 2 exit 0 " "^accept 3 exit 1 " "^KNOWN AT BASE accept-3: TestX" "^BASE LANE acc-e2e1-base at $B" "^BASE LANE acc-e2e1-base removed" "^UNIT U1 $H1 GREEN" "^BATCH e2e1 merged [0-9a-f]*: 1 green, 0 red, 0 held, 0 left out"; do grep -q -- "$p" $e || miss="$miss [$p]"; done
if [ $rc1 = 0 ] && [ -z "$miss" ] && [ ! -d $LANE_DIR/acc-e2e1-base ]; then ok myrunC-e2e good; else bad "myrunC-e2e good: exit $rc1, missing:$miss"; sed 's/^/  | /' $e | cut -c1-240; fi
STUB_LOGS=$F/logs/e2e-new BATCH_OUT=$T/b2 sh $V/myrunC.sh e2e2 $B plain $H2=U2 > $T/e2e2.txt 2>&1; rc2=$?
e=$T/e2e2.txt; miss=""
for p in "^NEW AT HEAD the std checks: TestStdHostProvidersHaveAuthority TestStdLawLedger " "^native fixpoint: NOT RUN" "^UNIT U2 $H2 HELD" "^BATCH e2e2 merged [0-9a-f]*: 0 green, 0 red, 1 held, 0 left out"; do grep -q -- "$p" $e || miss="$miss [$p]"; done
if [ $rc2 = 0 ] && [ -z "$miss" ]; then ok myrunC-e2e bad; else bad "myrunC-e2e bad: exit $rc2, missing:$miss"; sed 's/^/  | /' $e | cut -c1-240; fi

# ---- 7. bin/ergo is made by the judged tree's scripts/build-ergo.sh, never by a go build line of the queue's own (the stub script and the stub go
# each leave a mark): myrunC (bin/ergo, then all of them) and its base lane; async5's stream and its bin/ergo-self line; a tree older than the script falls back
if [ "$(cat $T/builds1)" = "$(printf 'script --only-stage0\nscript \nscript --only-stage0')" ]; then ok builds-myrunC good; else bad "builds-myrunC: [$(tr '\n' ';' < $T/builds1)]"; fi
git -C $H checkout -q -b old $B; git -C $H rm -q scripts/build-ergo.sh; BO=$(commit $H old); git -C $H checkout -q $B 2>/dev/null; mkdir -p $T/bo
STUB_BUILDS=$T/builds2 sh $V/base-lane.sh run $T/bo e2e3 $BO $T/bo/run.log 'test -x bin/ergo' > $T/bo/out.txt 2>&1; rc=$?
if [ $rc = 0 ] && [ "$(cat $T/builds2)" = "go build" ]; then ok builds-old-tree good; else bad "builds-old-tree: exit $rc [$(cat $T/builds2)]"; fi
E=$T/ea; mkdir -p $E/pc/testdata $E/scripts $T/at7; git init -q $E; cp $F/repo/scripts/build-ergo.sh $E/scripts/; echo bin/ > $E/.gitignore; b7=$(commit $E base)
printf '{"about":"e","mutants":[{"name":"r1","file":"pc/a.ergo","from":"a","to":"b","killers":["pc:T"]}]}\n' > $E/pc/testdata/mutants.json; m7=$(commit $E main); ln -s $E $T/at7/s1
ASYNC_LIST_ONLY=1 ASYNC_TEST_DIR=$T/at7 ASYNC_OUT=$T/aout7 sh $V/async5.sh 93 $m7 $b7 1 > $T/list7.txt 2>&1
l7=$(grep -a 'ergo-self verify mutants --check-apply ./pc' $T/list7.txt | cut -f2-); mkdir -p $E/bin; (cd $E && STUB_BUILDS=$T/builds3 sh -c "$l7") > $T/l7.txt 2>&1; rc=$?
if [ -n "$l7" ] && [ $rc = 0 ] && [ "$(cat $T/builds3)" = "script " ]; then ok builds-async5-self good; else bad "builds-async5-self: exit $rc [$(cat $T/builds3)] :: $l7"; fi
printf '1G\ttrue\n' > $T/one.tsv
STUB_BUILDS=$T/builds4 ASYNC_TEST_BUILD=1 ASYNC_TEST_LINES=$T/one.tsv ASYNC_TEST_DIR=$T/at7 ASYNC_OUT=$T/aout8 sh $V/async5.sh 94 $m7 $b7 1 > $T/async8.txt 2>&1; rc=$?
if [ $rc = 0 ] && [ "$(cat $T/builds4)" = "script --only-stage0" ]; then ok builds-async5-stream good; else bad "builds-async5-stream: exit $rc [$(cat $T/builds4)]"; fi

# ---- 1b. rows, killers (the root, 2026-12-13): a row re-pointed to a new killer is judged; a row that became or is born a gap (killers []) is not; a rule-text change or a reordered killer list is not
kj=$(python3 $V/rows-to-judge.py $F/rows/k.base.json $F/rows/k.main.json | tr '\n' ' ')
if [ "$kj" = "repoint " ]; then ok rows-killers good; else bad "rows-killers good: judged [$kj], want [repoint ]"; fi
kr=$(python3 $V/rows-to-judge.py.r1 $F/rows/k.base.json $F/rows/k.main.json | tr '\n' ' ')
case " $kr" in *" repoint "*) bad "rows-killers bad: round 1's selection already judged the re-pointed row [$kr]";; *) ok rows-killers bad;; esac

echo "$fails failed (scratch $T)"
[ $fails = 0 ]
