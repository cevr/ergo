R=$PWD
OUT=$R/.nb2vc-counts.txt
: > $OUT
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
run() { (cd "$R/$1" && ERGO_STD="$R/std" CI=1 timeout 2400 "$R/bin/ergo-self" test --fresh -j 2 $2 > /tmp/cnt.out 2>&1 < /dev/null; echo "PKGEXIT $1 $2 $?" >> $OUT); grep -a -E "^(ok|FAIL|REFUSED|DISAGREE) " /tmp/cnt.out | cut -c1-200 | sed "s|^|$1 $2: |" >> $OUT; }
run examples/lookup ./hosts
for p in ./exec ./task ./tasks ./timeout ./testing ./supervise; do run std $p; done
grep PKGEXIT $OUT
