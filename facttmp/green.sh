cd $(git rev-parse --show-toplevel)/compiler
../bin/ergo fmt nb2/fromcheck/types.ergo nb2/fromcheck/caps.ergo
ERGO_STD=$PWD/../std CI=1 timeout 1700 ../bin/ergo test --fresh -k AWiredRowArgumentLowersAsTheGoRouteRunsIt ./nb2/fromcheck 2>&1 | head -n 8
sh ../facttmp/run.sh
cd ../facttmp; for p in */; do echo "== $p INTERP TIER"; (cd $p && ERGO_STD=$PWD/../../std CI=1 timeout 900 ../../bin/ergo-self test --fresh . 2>&1 </dev/null | head -n 6); done
