echo "== DONE"
( for n in refcontend refwaitstop refselfuse refcross; do { [ -f compiler/nb2/testdata/$n.ergo ] && grep -q "^$n=" compiler/nb2/testdata/agree-programs.txt; } || { echo "no agree program: $n"; exit 1; }; done && timeout 5400s sh -c 'sh scripts/build-ergo.sh && d=$(mktemp -d) && grep -E "^(refcontend|refwaitstop|refselfuse|refcross)=" compiler/nb2/testdata/agree-programs.txt > $d/l && NB2AGREE_LIST=$d/l NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh $d/r' )
echo "DONE exit $?"
echo "== MAIN SELF USE"
d=$(mktemp -d)
NB2AGREE_LIST=$PWD/zprobe/get.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record $d/r > $d/log 2>&1; tail -12 $d/log
for n in selfmain selfgetmain selfgetfiber; do echo "$n go:"; timeout 20 $d/r/goroute.bin $n; echo "exit $?"; for t in native native.rc; do timeout 20 $d/r/corpus/$n.$t; echo "$n $t exit $?"; done; done
rm -f compiler/nb2/testdata/want/selfmain.obs compiler/nb2/testdata/want/selfgetmain.obs compiler/nb2/testdata/want/selfgetfiber.obs compiler/nativert/*_bin
true
