R=$PWD
if [ -f dialfacts/base/hosttape.txt ]; then cp dialfacts/base/hosttape.txt compiler/nb2/interp/hosttape.ergo; fi
bin/ergo fmt compiler/nb2/interp/hosttape.ergo
(cd compiler && ../bin/ergo test -k 'AnAcceptWaitsWhereItsFibersNextEntryIsAClose|ReplayedHostCallsKeepTheRecordedOrder' ./nb2/interp) 2>&1 | grep -a -v 'runs: ' | cut -c1-600 | tail -20
cp compiler/nb2/interp/hosttape.ergo /tmp/hosttape.fmt
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd std; ERGO_STD=$R/std CI=1 timeout 3000 ../bin/ergo-self test --emitted --fresh -k 'FetchRemotePolicyAndRedirectsAgreeWithGo|FetchRemoteIntoStreamsAndRedirectsAsGo|RedirectOutsideLoopbackIsDenied|RequestPartsReachTheirDeclaredPositions|ServeAndExchangeAgreeWithGoOverLoopback|ElapsedIsNowSub|HostElapsedWallIsNowSub|NowNeverFalls|ARefusedDialIsRefusedAsGo|AFetchNothingListensForIsRefusedAsGo' ./http 2>&1 < /dev/null | grep -a -E '^(ok|FAIL|REFUSED|DISAGREE|PASS|error)' | cut -c1-700
true
