cd compiler && ../bin/ergo fmt ./eval 2>&1 | grep -v 'formatted' ; ../bin/ergo test --fresh -j 2 -k 'PinsRunFirst' ./eval 2>&1 | tail -8; cd .. && git diff --stat compiler/ergo.cases
