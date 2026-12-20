(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
R=$PWD
cd compiler
../bin/ergo fmt ./check/expr ./check/infer | grep -v "already formatted"
CI=1 ERGO_STD=$R/std $R/bin/ergo-self check ./check/expr ./check/infer 2>&1 | grep -E "L178" | grep -E "call.ergo|unify.ergo" | cut -c1-200
git diff -U0 c2cf7bb8e1 -- check/expr/call.ergo check/infer/unify.ergo | grep "^@@" | cut -c1-80
