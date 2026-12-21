set -u
R=$PWD; export GOMAXPROCS=4
B=$(mktemp -d /tmp/ar4pb.XXXXXX)
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
cp std/actor/actor.ergo $B/orig; cp std/ergo.cases $B/cases
cat tmp-ar4b2m/probe.erg >> std/actor/actor.ergo
for k in ZpKind ZpKindThree ZpKindOne ZpFailure ZpFailedArm ZpAt ZpGenericCatch; do echo "== $k"; (cd std && ERGO_STD=$R/std ../bin/ergo-self test --fresh -k "^$k\$" ./actor) 2>&1 | head -4 | cut -c1-300; done
cp $B/orig std/actor/actor.ergo; cp $B/cases std/ergo.cases
git status --short | grep -v tmp-ar4b2m
