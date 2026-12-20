set -u
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
(cd compiler && ../bin/ergo build -o /tmp/nb2dfe-nb2 ./cmd/ergo-nb2) || exit 9
echo "== compiled probe"; (cd std && /tmp/nb2dfe-nb2 build -o /tmp/nb2dfe-probe2 ./zzprobe2 2>&1 | tail -2; /tmp/nb2dfe-probe2)
sh zz-rmprobe.sh
echo "== A1"; (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null && bin/ergo-self verify hygiene --root . > /tmp/nb2dfe-hy.out 2>&1; echo "A1 exit $?"; tail -n 2 /tmp/nb2dfe-hy.out
