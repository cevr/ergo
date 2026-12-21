set +e
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && (cd compiler && ../bin/ergo fmt --check ./nb2/fromcheck && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 -k CloseReleasesItsFieldsAfterItsBodyAsTheGoRoute ./nb2/fromcheck; echo LAW $?) 2>&1 | tail -4
bin/ergo-self verify hygiene --root . 2>&1 | tail -4; echo "HYGIENE EXIT $?"
exit 0
