R=$(cd .. && pwd)
cd "$R/compiler" && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2 >/dev/null || exit 9
cd "$R/mpvscratch"
for p in s e1 e2 e3 e4 x1 x2 x3 x4 x5 g1; do
  echo "=== $p go"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo" test --fresh ./$p 2>&1 | grep -v "^ergo test\|law Hashing\|^ergo: cached" | cut -c1-300 | head -8
  echo "=== $p self"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-self" test --fresh -j 1 ./$p 2>&1 | cut -c1-300 | head -8
  echo "=== $p nb2"; ERGO_STD="$R/std" CI=1 "$R/bin/ergo-nb2" test ./$p 2>&1 | cut -c1-300 | head -6
done
