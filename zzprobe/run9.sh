R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R/compiler
../bin/ergo fmt nb2/fromcheck/codec.ergo
../bin/ergo test -k RecursiveTypes ./nb2/fromcheck 2>&1 | grep -v "^ok pack" | head -20 | cut -c1-900
../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
../bin/ergo-self test --fresh -k RecursiveTypes ./nb2/fromcheck 2>&1 | tail -n 5 | cut -c1-900
../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -n 3
../bin/ergo-self verify mutants --fresh -k '^fromcheck-codec-(recursive-.*|pair-encode-drops-call)$' ./nb2/fromcheck 2>&1 | tail -n 25 | cut -c1-500
