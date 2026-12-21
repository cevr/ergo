set -x
R=$(pwd)
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
cd compiler
../bin/ergo fmt ./syntax ./nb2/fromcheck ./cmd/ergo | grep -v "already formatted"
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 8
CI=1 ../bin/ergo-self check ./syntax ./nb2/fromcheck ./cmd/ergo; echo "SELFCHECK $?"
../bin/ergo test --fresh -j 2 ./syntax 2>&1 | tail -n 4; echo "SYNTAXTEST $?"
../bin/ergo test --fresh -j 2 ./nb2/fromcheck 2>&1 | tail -n 4; echo "FROMCHECKTEST $?"
../bin/ergo test --fresh -k '^InspectPrintsFactsCopiesFormsAndRewrites$' ./cmd/ergo 2>&1 | tail -n 3; echo "INSPECTTEST $?"
../bin/ergo-self verify mutants --check-apply ./syntax 2>&1 | tail -n 2
../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -n 2
cd $R/ehlscratch
ERGO_STD=$R/std $R/bin/ergo-self inspect facts ./q 2>&1 | grep -i where | head -3
ERGO_STD=$R/std $R/bin/ergo inspect facts ./q 2>&1 | grep -i where | head -3
cd $R
export KBH_PKG='syntax' KBH_ROWS='fromcheck-wheretext-spaces-before-rparen'; sh /home/exedev/Developer/personal/ergo/tmp/orchestrate/wf10-hel/own/kill-by-hand.sh
