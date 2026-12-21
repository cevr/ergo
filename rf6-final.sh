set -u
R=$PWD
sh ./rf6-kbh.sh 2>&1 | grep -a "KBH" | cut -c1-400
cd "$R"
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 2
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
(cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/interp) > /tmp/a2 2>&1; echo "ACCEPT2 exit $?"; tail -n 1 /tmp/a2 | cut -c1-300
bin/ergo-self verify hygiene --root . > /tmp/a4 2>&1; echo "ACCEPT4 exit $?"; tail -n 1 /tmp/a4 | cut -c1-300
(cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/interp ./nb2/laws && ../bin/ergo test --fresh -j 2 ./nb2/interp ./nb2/laws) > /tmp/a1 2>&1
echo "ACCEPT1 exit $?"; grep -a -E "^PASS|tests failed|^FAIL" /tmp/a1 | cut -c1-300 | tail -n 4
(cd compiler && git checkout -- ergo.cases)
t0=$(date +%s)
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 4000 "$R/bin/ergo-self" test --fresh -j 1 ./http --law fetchRemoteCheck.FetchRemotePolicyAndRedirectsAgreeWithGo) > /tmp/f1 2>&1 < /dev/null
echo "NATIVE FetchRemote exit $? secs $(( $(date +%s) - t0 )) :: $(grep -a -E '^(ok|FAIL|DISAGREE|REFUSED)' /tmp/f1 | cut -c1-300 | tail -n 1) mismatch $(grep -a -c 'host tape mismatch' /tmp/f1)"
t0=$(date +%s)
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 4000 "$R/bin/ergo" test --fresh -j 1 ./http --law fetchRemoteCheck.FetchRemotePolicyAndRedirectsAgreeWithGo) > /tmp/f2 2>&1 < /dev/null
echo "GOROUTE FetchRemote exit $? secs $(( $(date +%s) - t0 )) :: $(grep -a -E '^(ok|FAIL|DISAGREE|REFUSED)' /tmp/f2 | cut -c1-300 | tail -n 1)"
(cd "$R/std" && git checkout -- ergo.cases 2>/dev/null; true)
