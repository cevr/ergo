R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
C=$R/compiler/nb2/fromcheck/codec.ergo
run() { for t in "examples/work ./cmd/work-mcp" "modules/work ./work" "modules/work ./work/workrpc" "std ./config"; do set -- $t; (cd $R/$1 && timeout 3000 $R/bin/ergo-self test --emitted --fresh $2 2>&1 | grep -a -v "^$" | cut -c1-260 | sort) ; done; }
cd $R
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck) 2>&1 | tail -n 3
run > /tmp/head.txt
NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/agree 2>&1 | grep -a "error\|message\|agree\|leak" | head -20 | cut -c1-900
cut -c1-2500 /tmp/agree/res/recall; cut -c1-900 /tmp/agree/res/recdeep
cp $C /tmp/head_codec; cp zzprobe/base_codec.txt $C
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && run > /tmp/base.txt
cp /tmp/head_codec $C
echo "== base work-mcp"; cat /tmp/base.txt; echo "== head"; cat /tmp/head.txt
