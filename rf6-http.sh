set -u
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 1500 "$R/bin/ergo-self" test --fresh -j 1 ./http) > /tmp/h1 2>&1 < /dev/null
echo EXIT $?
grep -a -E "FetchRemotePolicy|ServeAndExchange|ServeAnswersAsGo|DISAGREE|^FAIL|^REFUSED|REFUSED law" /tmp/h1 | cut -c1-700 | head -n 40
tail -n 3 /tmp/h1 | cut -c1-300
cd compiler && ../bin/ergo test --fresh -j 2 ./nb2/interp --law HosttapeReplayAgreesExactlyWhenEachFibersOwnCallsAgree 2>&1 | grep -a -v '^{' | tail -n 8
git checkout -- ergo.cases
