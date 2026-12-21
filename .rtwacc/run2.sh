R=$PWD
cd "$R/compiler" && ../bin/ergo fmt nb2/interp/hostroot.ergo && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 1
../bin/ergo test --fresh -j 2 --filter DurableCallsAnswerAsTheRuntime ./nb2/interp 2>&1 | grep -a "law hostrootProbe\|FAIL\|PASS" | cut -c1-600
../bin/ergo-self verify mutants --fresh -k "^interp-hostroot-" ./nb2/interp > /tmp/mut 2>&1; echo "MUT exit $?: $(tail -n 6 /tmp/mut | tr '\n' ' ' | cut -c1-900)"
