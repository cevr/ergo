cd compiler || exit 3
(../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null
../bin/ergo-self verify mutants --help 2>&1 | head -30
cp eval/compile_expr.ergo /tmp/ce.bak
perl -0pi -e 's/\t\t\tcompileExprEmitFnCall\(prog, \*fb, uint32\(resolvedCallee\), uint32\(argN\+1\), targRun, id\)\n/\t\t\tEmitOp(prog, OpCall, uint8(0), uint32(resolvedCallee), uint32(argN+1), targRun, fb.File, id)\n/' eval/compile_expr.ergo
cmp -s eval/compile_expr.ergo /tmp/ce.bak && echo MUTANT-NOT-APPLIED
../bin/ergo test -k "^(MethodFormOfANativeIsItsFreeForm)$" ./eval 2>&1 | tail -6
echo MUTEXIT $?
cp /tmp/ce.bak eval/compile_expr.ergo
