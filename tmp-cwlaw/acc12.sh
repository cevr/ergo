cd compiler || exit 3
../bin/ergo fmt ./check/rows; git diff --stat
../bin/ergo lint ./check/rows && ../bin/ergo fmt --check ./check/rows && ../bin/ergo test --fresh -j 2 ./check/rows; echo "ACC1 $?"
(../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && ../bin/ergo-self verify mutants --check-apply ./check/rows 2>&1 | tail -n 3; echo "ACC2 $?"
../bin/ergo verify mutants --help 2>&1 | head -30
