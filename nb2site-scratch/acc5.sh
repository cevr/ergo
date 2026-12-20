CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && bin/ergo-self verify hygiene --root . > /tmp/h.out 2>&1
e=$?
tail -n 3 /tmp/h.out
echo "ACCEPT 5 exit $e"
