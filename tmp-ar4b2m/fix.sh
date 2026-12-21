set -u
R=$PWD; export GOMAXPROCS=4
B=$(mktemp -d /tmp/ar4fx.XXXXXX)
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo
(cd compiler && ../bin/ergo fmt ./nb2/emit ./nb2/fromcheck ./nb2/interp 2>&1 | grep -v already; ../bin/ergo lint ./nb2/emit ./nb2/fromcheck ./nb2/interp; echo "LINT $?")
cp std/actor/actor.ergo $B/ao; cat tmp-ar4b2m/probe.erg >> std/actor/actor.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo)
cp std/ergo.cases $B/cases; (cd std && ERGO_STD=$R/std ../bin/ergo-self test --fresh -k Zp ./actor) 2>&1 | grep -a "Zp\|panic" | cut -c1-200; cp $B/ao std/actor/actor.ergo; cp $B/cases std/ergo.cases
(cd compiler && for k in ActorCallsAreTheClosureFormOrRefusedByName TurnRefusalEndsTheCompiledRunAsTheInterpretersEnds; do ../bin/ergo test --fresh ./nb2/emit -k $k 2>&1 | tail -3; done
for k in TurnHandsEachBoxOnOnce ActorExitRunsOncePerEntryAtItsLastState; do ../bin/ergo test --fresh ./nb2/fromcheck -k $k 2>&1 | tail -3; done
../bin/ergo test --fresh ./nb2/interp -k Actor 2>&1 | tail -4)
sh tmp-ar4b2m/done.sh 2>&1 | cut -c1-300; 
(cd compiler && ../bin/ergo build -o $B/nb2 ./nb2/cmd/nb2); mkdir -p $B/bin
$B/nb2 laws -std $R/std -native-dir $B/bin ./std/actor > $B/o 2>&1; echo "DONE-LAWS $?"
grep -a "laws holds\|^FOUND" $B/o
grep -a -E "^native.refused.[0-9]+.*ergo_actor_" $B/o | cat -A | cut -c1-300
(cd std && ERGO_STD=$R/std ../bin/ergo-self test --fresh -j 2 ./actor) > $B/s 2>&1; grep -a "^ok " $B/s | sed 's/ (.*//' | sort | tr "\n" ","; echo; grep -a "^FAIL" $B/s
for p in emit fromcheck interp; do bin/ergo-self verify mutants --check-apply ./compiler/nb2/$p 2>&1 | tail -2; done
mu() { cp $2 $B/orig; python3 tmp-ar4b2m/mut.py compiler/nb2/$1/testdata/mutants.json $3; (cd compiler && ../bin/ergo build -o $B/nb2m ./nb2/cmd/nb2); cp $B/orig $2; $B/nb2m laws -std $R/std -native-dir $B/bin ./std/actor 2>&1 | grep -a "FailedIsExit\|^laws holds"; }
mu fromcheck compiler/nb2/fromcheck/actors_exit.ergo fromcheck-actor-failure-reads-no-failure
mu interp compiler/nb2/interp/actor.ergo interp-actor-loop-failure-local-is-no-union
git status --short | grep -v tmp-ar4b2m
