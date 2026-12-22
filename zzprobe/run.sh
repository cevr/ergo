# run.sh COUNT: the table, then with COUNT=1 the emitter's count over the corpus
R=$(pwd)
which gdb cc
sh scripts/build-ergo.sh > /tmp/b.log 2>&1 || { tail -n 20 /tmp/b.log; exit 1; }
table() {
	NB2AGREE_LIST=$R/zzprobe/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record $1 > /tmp/t.log 2>&1
	echo "agree exit $?"; tail -n 6 /tmp/t.log
	echo "== the table"
	for n in $(cut -d= -f1 zzprobe/list.txt); do
		x=$(ulimit -v 1048576; $1/corpus/$n.native.rc > /tmp/o 2>/tmp/e; echo $?)
		y=$(ulimit -v 1048576; $1/corpus/$n.native > /tmp/o2 2>/tmp/e2; echo $?)
		echo "$n native=$y rc=$x $(head -n1 /tmp/e) | out $(tr '\n' '/' < /tmp/o) | $(grep -h ' go oracle' $1/res/$n | cut -c1-90)"
	done
}
clean() { rm -f compiler/nb2/testdata/want/zz*.obs compiler/nb2/testdata/want/stopin.obs; }
rm -rf /tmp/r1 /tmp/r2 /tmp/r3; table /tmp/r1
clean
echo "== third sighting"
(cd zzprobe/n && ERGO_STD=$R/std CI=1 timeout 1500 "$R/bin/ergo-self" test --emitted --fresh -k AnswersHolds . 2>&1 | head -n 14)
if [ "$1" = 1 ]; then
	cp compiler/nb2/emit/unwind.ergo /tmp/unwind.keep
	cp zzprobe/unwind.count.txt compiler/nb2/emit/unwind.ergo
	NB2AGREE_LIST=$R/zzprobe/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record /tmp/r2 > /tmp/t2.log 2>&1
	tail -n 4 /tmp/t2.log
	for n in stopin zzawaitstrdo zzawaitstrfo zzconsolefn; do echo "-- $n"; grep -ao 'UWIFACE [^;]*' /tmp/r2/corpus/$n.native.rc | sort | uniq -c; done
	clean
	NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/r3 > /tmp/t3.log 2>&1
	tail -n 12 /tmp/t3.log
	echo "corpus count:"; cat /tmp/r3/corpus/*.native.rc | grep -ao 'UWIFACE [A-Z]*' | sort | uniq -c
	cp /tmp/unwind.keep compiler/nb2/emit/unwind.ergo
fi
