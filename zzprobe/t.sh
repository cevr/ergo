cd compiler && ../bin/ergo test --fresh -j 2 ./check/diag 2>&1 | grep -v "runs: --fresh\|^ok " | head -60 | cut -c1-3500
