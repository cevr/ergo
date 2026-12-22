R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
W=$R/compiler/check/expr/wire.ergo
cd $R; cp $W /tmp/wire_keep; git apply zzprobe/wire.patch.txt || echo NOAPPLY
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || echo NOBUILD
(cd examples/work && ../../bin/ergo-self test --emitted --fresh -k ToolsAnswerAsTheApi ./cmd/work-mcp 2>&1 | tail -n 5)
(cd modules/work && ../../bin/ergo-self test --emitted --fresh ./work/workrpc 2>&1 | tail -n 5)
cp /tmp/wire_keep $W
