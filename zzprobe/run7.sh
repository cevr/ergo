R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
(cd zzprobe && $R/bin/ergo test ./two 2>&1 | grep -a "^ok\|FAIL\|error"; $R/bin/ergo-self test --emitted --fresh ./two 2>&1 | tail -n 9) | cut -c1-300
NB2AGREE_JOBS=2 NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/agree7 2>&1 | grep -a "error\|message\|agree\|leak" | head -20 | cut -c1-900
cut -c1-3500 /tmp/agree7/res/recall
cd compiler && ../bin/ergo-self verify mutants --fresh -k '^fromcheck-codec-(recursive-.*|pair-encode-drops-call)$' ./nb2/fromcheck 2>&1 | tail -n 25 | cut -c1-500
