set -u
R=$PWD; export GOMAXPROCS=4
B=$(mktemp -d /tmp/ar4ls.XXXXXX); mkdir -p $B/bin
sh tmp-ar4b2m/done.sh > $B/done 2>&1; e=$?; cut -c1-260 $B/done; echo "DONE head EXIT $e"
(cd compiler && ../bin/ergo build -o $B/nb2 ./nb2/cmd/nb2)
$B/nb2 laws -std $R/std -native-dir $B/bin ./std/jobs 2>&1 | grep -a "laws holds\|^FOUND" | cut -c1-220
(cd modules/board && timeout 3000 $B/nb2 laws -std $R/std -native-dir $B/bin ./serve 2>&1 | grep -a "laws holds\|^FOUND" | cut -c1-220)
mu() { cp $2 $B/orig; python3 tmp-ar4b2m/mut.py compiler/nb2/$1/testdata/mutants.json $3; (cd compiler && ../bin/ergo build -o $B/nb2m ./nb2/cmd/nb2 >$B/b 2>&1) || echo "BUILD FAIL"; cp $B/orig $2; $B/nb2m laws -std $R/std -native-dir $B/bin ./std/actor 2>&1 | grep -a "FailedIsExit\|^laws holds"; }
mu fromcheck compiler/nb2/fromcheck/actors_exit.ergo fromcheck-actor-failure-reads-no-failure
mu interp compiler/nb2/interp/actor.ergo interp-actor-loop-failure-local-is-no-union
bin/ergo-self verify mutants --check-apply ./compiler/nb2/interp 2>&1 | tail -1
sh tmp-ar4b2m/accept.sh
