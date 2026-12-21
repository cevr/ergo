set +e; R=$(pwd)
(cd compiler && ../bin/ergo fmt ./nb2/fromcheck && ../bin/ergo lint ./nb2/fromcheck; echo LINT $?) 2>&1 | tail -20
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo build -o ../bin/ergo-nb2 ./cmd/ergo-nb2) 2>&1 | tail -5
(cd compiler && ../bin/ergo test --fresh -j 2 -k CloseReleasesItsFieldsAfterItsBodyAsTheGoRoute ./nb2/fromcheck; echo LAW $?) 2>&1 | tail -20
cd r3probe; export ERGO_STD=$R/std CI=1
echo "== go route run"; ERGO_FALLBACK=on $R/bin/ergo run . 2>&1 | tail -12
echo "== nb2 test"; $R/bin/ergo-nb2 test . 2>&1 | tail -12
echo "== nb2 image"; $R/bin/ergo-nb2 build -o /tmp/r3img . 2>&1 | tail -5; /tmp/r3img 2>&1 | tail -12
exit 0