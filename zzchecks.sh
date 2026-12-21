R=$PWD
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 1
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
bin/ergo-self verify hygiene --root . > /tmp/h.out 2>&1; echo "HYGIENE exit $?"; tail -n 2 /tmp/h.out
(cd modules/fleet && ERGO_STD="$R/std" ../../bin/ergo-self verify mutants --check-apply . ) > /tmp/m.out 2>&1; echo "CHECKAPPLY exit $?"; tail -n 3 /tmp/m.out
git status --short
