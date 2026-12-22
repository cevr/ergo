T=/tmp/cmp; rm -rf $T; mkdir -p $T
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) || exit 9
{ grep -E '^(manualadvance|manualbackwards|manualclock|alarms|timeoutscope)=' compiler/nb2/testdata/agree-programs.txt
  for f in $(grep -rlE 'NewManual|VirtualClock' compiler/nb2/testdata/schedcorpus --include=*.ergo); do echo "case_$(basename $f .ergo)=$f"; done; } > $T/list.txt
NB2AGREE_LIST=$T/list.txt NB2AGREE_ONLY_LIST=1 NB2AGREE_JOBS=4 sh compiler/nb2/nb2agree.sh $T/agree > $T/agree.log 2>&1; echo "nb2agree exit $?"; tail -40 $T/agree.log | cut -c1-300
echo "== answers"; for l in $(cut -d= -f1 $T/list.txt); do cut -c1-260 $T/agree/res/$l; done
for n in asleep accept forever; do
 bin/ergo-nb2 build -o /tmp/tw-$n scratch-adv/$n/main.ergo 2>&1 | tail -3
 echo "== twin $n native"; timeout 30 /tmp/tw-$n 2>&1 | tail -8; done
timeout 30 /tmp/tw-forever; echo "forever exit $?"
R=$(pwd)
one() { (cd $1 && ERGO_CACHE=/tmp/cmpcache prlimit --as=unlimited timeout 420 $R/bin/ergo-self test --emitted --fresh -j 2 $2 > /tmp/one.log 2>&1; echo "PKG $1 $2 exit $? ok=$(grep -a -c '^ok ' /tmp/one.log) fail=$(grep -a -c '^FAIL ' /tmp/one.log) refused=$(grep -a -ci refused /tmp/one.log) $(tail -1 /tmp/one.log | cut -c1-160)"; grep -a -E '^(FAIL|error|fatal)' /tmp/one.log | head -4 | cut -c1-200); }
for p in time timeout task sync stream actor cache supervise exec process llm http rpc; do one std ./$p; done
for p in fleet/owner fleet/pool fleet/route board/serve atlas/serve atlas/experiment; do m=${p%%/*}; one modules/$m ./${p#*/}; done
one examples/orchestrate ./server
