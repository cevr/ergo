export CI=1
R=$(pwd); B=$R/bin
[ "$1" = keep ] || { (cd compiler && $B/ergo build -o $B/ergo-self ./cmd/ergo 2>&1 | head -40; $B/ergo build -o $B/ergo-nb2 ./cmd/ergo-nb2 2>&1 | head); }
P=$2
cd conformance/run/$P; rm -f /tmp/$P-go /tmp/$P-nb
$B/ergo build -o /tmp/$P-go . 2>&1 | grep -A9 '"code"' | head -80; /tmp/$P-go > /tmp/go1; echo exit $?
i=0; while [ $i -lt 10 ]; do /tmp/$P-go | cmp - /tmp/go1; i=$((i+1)); done
$B/ergo-nb2 build -o /tmp/$P-nb . 2>&1 | head -5; /tmp/$P-nb > /tmp/nb1 2>&1; echo nbexit $?; diff /tmp/go1 /tmp/nb1 | grep -c '^>'; head -c 300 /tmp/nb1
echo "== go"; [ -s /tmp/go1 ] && cat /tmp/go1
echo "== native"; [ $P = zz-left ] && cat /tmp/nb1
echo "== interp"; $B/ergo-self test --fresh . 2>&1; true
