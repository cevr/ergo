# counts: ok / FAIL / REFUSED per package, under bin/ergo-self (head, base) and bin/ergo (head)
R=$PWD
B=$(mktemp -d /tmp/basetree.XXXXXX)
git archive c3e2cea9e7b8305285e6e8f5e6e010e06f71a8bd | tar -x -C "$B"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
(cd "$B" && CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 8
count() { printf "ok %s FAIL %s REFUSED %s exit %s" "$(grep -a -c '^ok ' "$1")" "$(grep -a -c '^FAIL ' "$1")" "$(grep -a -c 'REFUSED\|^refused' "$1")" "$2"; }
for spec in "std csv" "std json" "std strings" "std bytes" "std scan" "std ed25519" "examples/jsonparse flat" "examples/jsonparse json" "examples/jsonparse files" "compiler lawledger" "compiler pinset" "compiler receipt"; do
  set -- $spec; d=$1; p=$2
  for side in head base go; do
    if [ $side = base ]; then T=$B; bin="$B/bin/ergo-self"; elif [ $side = go ]; then T=$R; bin="$R/bin/ergo"; else T=$R; bin="$R/bin/ergo-self"; fi
    (cd "$T/$d" && ERGO_STD="$T/std" CI=1 timeout 1500 "$bin" test --fresh -j 1 ./$p > /tmp/cnt.out 2>&1 < /dev/null); rc=$?
    echo "COUNT $d ./$p $side: $(count /tmp/cnt.out $rc)"
    grep -a '^FAIL \|REFUSED' /tmp/cnt.out | cut -c1-260 | sed "s|^|  $side: |" | head -n 6
  done
done
rm -rf "$B"
git checkout -q -- compiler/ergo.cases std/ergo.cases examples/jsonparse/ergo.cases 2>/dev/null
