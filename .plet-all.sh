chmod +x .plet-bin/systemd-run; export PATH="$(pwd)/.plet-bin:$PATH"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo && ../bin/ergo fmt ./check/rows/package_lets.ergo) || exit 9
(cd compiler && ../bin/ergo-self verify mutants --fresh -k '^(rows-package-let-failure-admitted|rows-package-let-capability-admitted)$' ./check/rows) > /tmp/judge.log 2>&1; echo "JUDGEEXIT $?"; grep -v ratchet /tmp/judge.log | tail -n 8
sh .plet-done.sh > /tmp/done.log 2>&1; echo "DONEEXIT $?"; tail -n 6 /tmp/done.log
