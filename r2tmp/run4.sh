R=$(git rev-parse --show-toplevel); date -u +%T
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -n 5 /tmp/b.log; exit 1; }
for p in r2tmp/t r2tmp/t2 r2tmp/n r2tmp/c modules/fleet/pool; do cd $R/$p; K=.; [ $p = modules/fleet/pool ] && K=R3
echo "=== GO $p"; CI=1 timeout 600 $R/bin/ergo test --fresh -k $K . 2>&1 | grep -v 'runs: --fresh' | cut -c1-300 | head -n 20
s=$(date +%s); ERGO_STD=$R/std CI=1 timeout 1500 $R/bin/ergo-self test --emitted --fresh -k $K . > /tmp/o 2>&1 < /dev/null; e=$?
echo "=== EMITTED $p exit $e in $(( $(date +%s) - s )) s"; cut -c1-300 /tmp/o | head -n 22; done
date -u +%T
cd $R; git log -1 --format=%H
