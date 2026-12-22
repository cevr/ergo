R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
(cd zzprobe && $R/bin/ergo test ./mapeq 2>&1 | grep -a "^ok\|FAIL\|error"; $R/bin/ergo-self test --emitted --fresh ./mapeq 2>&1 | tail -n 5) | cut -c1-300
NB2AGREE_JOBS=2 NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh -record /tmp/agree8 2>&1 | grep -v "nb2$" | tail -n 12 | cut -c1-900
ls /tmp/agree8/res; cut -c1-3500 /tmp/agree8/res/recall
rm compiler/nb2/testdata/want/recall.obs
cd compiler
echo "== native direct"; ../bin/ergo-self test --fresh -k 'RecursiveTypesReadAndWrite|WireBareValueAgrees' ./nb2/fromcheck 2>&1 | tail -n 8 | cut -c1-600
echo "== existing row"; ../bin/ergo-self verify mutants --fresh -k '^fromcheck-encode-wire-bare-null-as-object$' ./nb2/fromcheck 2>&1 | tail -n 5 | cut -c1-600
