CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
bin/ergo-self verify hygiene --root . > /tmp/h.out 2>&1; echo "HYG $?"; tail -3 /tmp/h.out
cd compiler && ../bin/ergo fmt --check ./nb2/fromcheck > /dev/null; echo "FMT $?"
timeout 3000 ../bin/ergo test --fresh -j 2 -k 'LawCaseHoldsTheForeignAuthorities' ./nb2/fromcheck 2>&1 | tail -3
