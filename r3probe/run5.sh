set +e; R=$(cd .. && pwd); export ERGO_STD=$R/std CI=1
(cd $R/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) 2>&1 | tail -3
echo "== go route run"; ERGO_FALLBACK=on $R/bin/ergo run . 2>&1 | tail -6
echo "== eval"; $R/bin/ergo-self test --fresh -j 1 . 2>&1 | tail -5
echo "== nb2 test"; $R/bin/ergo-nb2 test . 2>&1 | tail -5
echo "== nb2 image"; $R/bin/ergo-nb2 build -o /tmp/r3img . 2>&1 | tail -3; /tmp/r3img 2>&1 | tail -4
exit 0
