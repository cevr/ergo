cp tx-b1.txt compiler/testexec/discover.ergo; cp tx-b2.txt compiler/nb2/laws/selflaws.ergo; mv compiler/testexec/contexts.ergo /tmp/contexts.keep
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
cd compiler
../bin/ergo test --fresh -k 'AnEvaluatorGapIsUndecided$' ./testexec > /tmp/b1.log 2>&1; echo "b1 $?"; grep -a -E '^(ok|FAIL)' /tmp/b1.log | cut -c1-200; tail -3 /tmp/b1.log | cut -c1-200
../bin/ergo test --fresh -k 'ConformFindsTheFirstRejectedStep' ./cmd/ergo > /tmp/b2.log 2>&1; echo "b2 $?"; grep -a -E '^(ok|FAIL)' /tmp/b2.log | cut -c1-200; tail -3 /tmp/b2.log | cut -c1-200
cd ..
cp tx-h1.txt compiler/testexec/discover.ergo; cp tx-h2.txt compiler/nb2/laws/selflaws.ergo; mv /tmp/contexts.keep compiler/testexec/contexts.ergo
