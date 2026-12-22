t() { n=$1; shift; "$@" > /tmp/acc.$n 2>&1; echo "== $n exit $?"; tail -4 /tmp/acc.$n | cut -c1-300; }
rm -f compiler/nativert/*_bin
t fmt bin/ergo fmt --check compiler/nb2/testdata/refcontend.ergo compiler/nb2/testdata/refwaitstop.ergo compiler/nb2/testdata/refselfuse.ergo compiler/nb2/testdata/refcross.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo); echo "self $?"
for x in test-ref test-ref-asan test-ref-freestanding test-task-tsan; do t $x make -B -C compiler/nativert $x; done
t apply sh -c 'cd compiler && ../bin/ergo-self verify mutants --check-apply ./nativert'
t hygiene bin/ergo-self verify hygiene --root .
t parks sh -c 'cd compiler && ../bin/ergo test --fresh --run EveryParkingCallIsNamed ./nativert'
t free sh -c 'cd compiler && ../bin/ergo test --fresh --run FreestandingCTests ./nativert'
t residue go run ./scripts/residue
echo "== DONE"; ( for n in refcontend refwaitstop refselfuse refcross; do { [ -f compiler/nb2/testdata/$n.ergo ] && grep -q "^$n=" compiler/nb2/testdata/agree-programs.txt; } || { echo "no agree program: $n"; exit 1; }; done && timeout 5400s sh -c 'sh scripts/build-ergo.sh && d=$(mktemp -d) && grep -E "^(refcontend|refwaitstop|refselfuse|refcross)=" compiler/nb2/testdata/agree-programs.txt > $d/l && NB2AGREE_LIST=$d/l NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh $d/r' )
echo "DONE exit $?"
sh compiler/nb2/nb2agree.sh $(mktemp -d)/r > /tmp/ah 2>&1; echo "whole agree exit $?"; grep -a "DISAGREE\|^agree\|native agree\|^record\|oracle wrong\|^KNOWN FOUND refself\|^REFUSED ref" /tmp/ah | cut -c1-260
rm -f compiler/nativert/*_bin; git status --short 2>/dev/null; true
d=$(mktemp -d)
NB2AGREE_LIST=$PWD/zprobe/sight.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record $d/r > $d/log 2>&1; echo "== SIGHT exit $?"; tail -12 $d/log | cut -c1-250
for n in sight sightpark selfgetfiber; do echo "-- $n go"; timeout 30 $d/r/goroute.bin $n 2>&1 | head -4; for t in native native.rc; do echo "-- $n $t"; timeout 30 $d/r/corpus/$n.$t; echo "exit $?"; done; done
rm -f compiler/nb2/testdata/want/sight.obs compiler/nb2/testdata/want/sightpark.obs compiler/nb2/testdata/want/selfgetfiber.obs; true
