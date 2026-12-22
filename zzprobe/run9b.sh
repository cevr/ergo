R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
cd $R/compiler
../bin/ergo fmt nb2/fromcheck/codec.ergo
date; timeout 900 ../bin/ergo test -k RecursiveTypes ./nb2/fromcheck > /tmp/go.out 2>&1; echo "go exit $?"; grep -v '^ *["{}]' /tmp/go.out | head -20 | cut -c1-900; grep '"message"' /tmp/go.out | head -8 | cut -c1-400
date; timeout 900 ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo || exit 3
date; timeout 900 ../bin/ergo-self test --fresh -k RecursiveTypes ./nb2/fromcheck 2>&1 | tail -n 5 | cut -c1-900; date
timeout 300 ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck 2>&1 | tail -n 3
cd $R/zzprobe && timeout 2400 sh run10.sh
