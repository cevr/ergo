set -u
R=$PWD; export GOMAXPROCS=4
B=$(mktemp -d /tmp/ar4pb.XXXXXX)
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
(cd compiler && ../bin/ergo build -o $B/nb2 ./nb2/cmd/nb2); mkdir -p $B/bin
cp std/actor/actor.ergo $B/orig
cat tmp-ar4b2m/probe.erg >> std/actor/actor.ergo
$B/nb2 laws -std $R/std -native-dir $B/bin ./std/actor > $B/o 2>&1; echo "nb2 $?"; cut -c1-400 $B/o | grep -a "^FOUND\|laws holds\|Zp"; tail -5 $B/o | cut -c1-600
(cd std && ../bin/ergo test --fresh ./actor -k Zp 2>&1 | tail -12 | cut -c1-300)
cp $B/orig std/actor/actor.ergo
git status --short | grep -v tmp-ar4b2m
