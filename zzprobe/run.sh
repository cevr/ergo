R=$(cd .. && pwd)
export ERGO_STD=$R/std CI=1
(cd $R/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 3
for s in slice opt mapv union mutual generic pair; do
  echo "== $s go route:"; $R/bin/ergo test ./$s 2>&1 | tail -n 4 | cut -c1-300; $R/bin/ergo build -o /tmp/g-$s ./$s 2>&1 | tail -n 3; /tmp/g-$s
  echo "== $s evaluator:"; timeout 600 $R/bin/ergo-self test --fresh ./$s 2>&1 | tail -n 4 | cut -c1-400
  echo "== $s emitted:"; timeout 600 $R/bin/ergo-self test --emitted --fresh ./$s 2>&1 | tail -n 4 | cut -c1-400
  echo "== $s built:"; rm -f /tmp/n-$s; $R/bin/ergo-self build -o /tmp/n-$s ./$s 2>&1 | tail -n 3 | cut -c1-300; /tmp/n-$s 2>&1 | tail -n 3; ls -l /tmp/n-$s | cut -c20-60
done
s=deep
echo "== deep go"; $R/bin/ergo build -o /tmp/g-$s ./$s 2>&1 | tail -n 3; /tmp/g-$s | cut -c1-200
echo "== deep built"; $R/bin/ergo-self build -o /tmp/n-$s ./$s 2>&1 | tail -n 3 | cut -c1-300; /tmp/n-$s 2>&1 | cut -c1-200 | head -n 20
