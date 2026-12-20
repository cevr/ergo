R=$PWD
(cd .bisect/5dc8048cdf/compiler && $R/bin/ergo build -o ../ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo "BUILD 5dc8048cdf failed"; tail -n 3 /tmp/b.log; }
(cd .bisect/5dc8048cdf/std && ERGO_STD=$PWD timeout 600 ../ergo-self test --fresh -j 1 ./slices > /tmp/s.log 2>&1); echo "SLICES 5dc8048cdf $? ok=$(grep -a -c '^ok' /tmp/s.log)"
