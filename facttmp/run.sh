R=$(git rev-parse --show-toplevel)
(cd $R/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -n 15 /tmp/b.log; exit 1; }
cd $R/facttmp
for p in ${FORMS:-*/}; do p=${p%/}
echo "== $p GO"; (cd $p && CI=1 $R/bin/ergo test --fresh . 2>&1 | grep -v 'runs: --fresh' | head -n 8)
echo "== $p NATIVE"; (cd $p && ERGO_STD=$R/std CI=1 timeout 900 $R/bin/ergo-self test --emitted --fresh . 2>&1 < /dev/null | head -n 8)
done
