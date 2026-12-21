set +e; R=$(cd .. && pwd); export ERGO_STD=$R/std CI=1
echo "== go route"; $R/bin/ergo run . 2>&1 | tail -15
(cd $R/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) 2>&1 | tail -5
echo "== eval (ergo-self test)"; $R/bin/ergo-self test --fresh -j 1 . 2>&1 | tail -15
echo "== nb2 test"; $R/bin/ergo-nb2 test . 2>&1 | tail -15
echo "== nb2 image"; $R/bin/ergo-nb2 build -o /tmp/r3img . 2>&1 | tail -5; /tmp/r3img 2>&1 | tail -12
echo "== go test"; $R/bin/ergo test . 2>&1 | tail -15
rm -f $R/bin/ergo-self.keep; exit 0