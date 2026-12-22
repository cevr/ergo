R=$(git rev-parse --show-toplevel); cd $R
[ -x bin/ergo-self ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
cd compiler
for l in AWiredRowArgumentLowersAsTheGoRouteRunsIt ATypeArgumentThatIsARowValueLowersAsTheGoRouteRunsIt BuiltinEncodeWritesTheWiredRow; do for e in "" --emitted; do
echo "== $l $e"; ERGO_STD=$R/std CI=1 timeout 1700 ../bin/ergo-self test $e --fresh -k "^$l$" ./nb2/fromcheck 2>&1 </dev/null | cut -c1-900 | head -n 12; done; done
