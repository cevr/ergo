R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck) 2>&1 | tail -n 3
(cd examples/work && ../../bin/ergo-self test --emitted --fresh -k ToolsAnswerAsTheApi ./cmd/work-mcp 2>&1 | tail -n 5)
NB2AGREE_JOBS=2 NB2AGREE_LIST=$R/zzprobe/a/list.txt NB2AGREE_ONLY_LIST=1 sh compiler/nb2/nb2agree.sh /tmp/agree5 2>&1 | grep -a "error\|message\|agree\|leak" | head -20 | cut -c1-900
cut -c1-3500 /tmp/agree5/res/recall; cut -c1-900 /tmp/agree5/res/recdeep
go run ./scripts/mutants -fresh -workers 2 -run '^fromcheck-codec-(recursive-.*|pair-encode-drops-call)$' ./compiler/nb2/fromcheck 2>&1 | tail -n 20 | cut -c1-400
