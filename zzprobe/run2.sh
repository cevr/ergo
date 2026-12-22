# run2.sh: fmt, the ledger's killer, the table, the record of stopinblock
R=$(pwd)
which gdb cc
sh scripts/build-ergo.sh > /tmp/b.log 2>&1 || { tail -n 20 /tmp/b.log; exit 1; }
bin/ergo fmt compiler/nb2/emit/iface.ergo compiler/nb2/emit/unwind.ergo compiler/nb2/testdata/stopinblock.ergo; echo "fmt $?"
(cd compiler && timeout 3000 ../bin/ergo test -k unwind ./nb2/emit 2>&1 | tail -n 15)
grep '^stopinblock=' compiler/nb2/testdata/agree-programs.txt > /tmp/l1
rm -rf /tmp/r0; NB2AGREE_LIST=/tmp/l1 NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record /tmp/r0 2>&1 | tail -n 12; cat compiler/nb2/testdata/want/stopinblock.obs
rm -rf /tmp/rc; NB2AGREE_LIST=$R/zzprobe/clist.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record /tmp/rc 2>&1 | grep -v '^ *[]{}"[]' | tail -n 25; grep -m3 -h '"message"' /tmp/rc/*.log /tmp/rc/*/*.log 2>/dev/null
for n in zzconsolefn zzconsolelit; do /tmp/rc/corpus/$n.native.rc; echo "$n rc exit $?"; done
for n in zzconsolefn zzconsoledirect; do mkdir -p /tmp/$n; printf 'module q\n' > /tmp/$n/ergo.mod; cp zzprobe/$n.ergo /tmp/$n/main.ergo; (cd /tmp/$n && ERGO_STD=$R/std $R/bin/ergo run . 2>&1 | head -n 12); echo "go route $n"; done
table() {
	NB2AGREE_LIST=$R/zzprobe/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record $1 > /tmp/t.log 2>&1
	echo "agree exit $?"; grep '"message"\|error' /tmp/t.log | head -5; tail -n 6 /tmp/t.log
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
