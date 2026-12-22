cd compiler && CI=1 timeout 3000 ../bin/ergo test --fresh -j 2 ./gen 2>&1 | cut -c1-1500 | tail -90
