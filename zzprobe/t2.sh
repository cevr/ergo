cd compiler; ../bin/ergo fmt ./check/diag | grep -v already
../bin/ergo test --fresh -j 2 ./check/diag --law ATextIsUsedOnlyWhileItsMappedIsHeld 2>&1 | head -40 | cut -c1-3500; cd ..; bin/ergo diagnostics zzprobe/q/p.ergo
