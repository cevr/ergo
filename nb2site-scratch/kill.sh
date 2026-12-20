# By-hand kills (ruling 46): each mutant in, then out, on the Go route.
cd compiler || exit 3
one() { # file line replacement law
  cp "$1" /tmp/kill.orig
  sed -i "$2s/.*/$3/" "$1"
  echo "== $5 IN: $(sed -n "$2p" "$1")"
  ../bin/ergo test --fresh --run "$4" ./nb2/fromcheck > /tmp/kill.out 2>&1; echo "exit $?"; grep -a -E "^(ok|FAIL|fail|REFUSED)" /tmp/kill.out | head -n 2 | cut -c1-200
  cp /tmp/kill.orig "$1"
  ../bin/ergo test --fresh --run "$4" ./nb2/fromcheck > /tmp/kill.out 2>&1; echo "OUT exit $?"; grep -a -E "^(ok|FAIL|fail)" /tmp/kill.out | head -n 1 | cut -c1-200
}
one nb2/fromcheck/calls.ergo 131 '\tlet sited = false' ACallLeavingItsSiteOutPassesItsOwn fromcheck-call-drops-its-hidden-site
one nb2/fromcheck/calls.ergo 131 '\tlet sited = false' StayingBlockSharesTheMutParameterItsCallWrites fromcheck-call-drops-its-hidden-site
one nb2/fromcheck/closures.ergo 1338 '\tlet sited = false' ACallLeavingItsSiteOutPassesItsOwn fromcheck-value-call-drops-its-hidden-site
one nb2/fromcheck/closures.ergo 949 '\t\tlet bi = np - 1' StayingBlockSharesTheMutParameterItsCallWrites fromcheck-staying-block-reads-the-callsite-as-the-block
git status --short
