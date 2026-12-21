CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/interp) > /tmp/a2.out 2>&1; echo "A2 EXIT $?"; tail -n 1 /tmp/a2.out
bin/ergo-self verify hygiene --root . > /tmp/a4.out 2>&1; echo "A4 EXIT $?"; tail -n 1 /tmp/a4.out
