(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null || exit 9
echo "=== p4 check"; (cd zprobe/p4 && ../../bin/ergo-self check . 2>&1 | grep -v 'ratchet\|not run')
