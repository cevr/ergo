export CI=1
R=$PWD
(cd .k18 && $R/bin/ergo run . 2>&1 | tail -n 5)
cd compiler || exit 3
../bin/ergo fmt ./nb2/fromcheck/types.ergo ./nb2/fromcheck/match.ergo; echo "FMT $?"
../bin/ergo test --fresh -k 'ATypeArgumentThatIsARowValueLowersAsTheGoRouteRunsIt$' ./nb2/fromcheck > /tmp/l.log 2>&1; echo "TEST $?"; grep -a -n "^ok\|seed\|Go route\|refused\|diag\|error" /tmp/l.log | cut -c1-400 | head -n 12
