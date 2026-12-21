set -u
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
for l in fetchRemoteCheck.FetchRemotePolicyAndRedirectsAgreeWithGo ServeAnswersAsGoOverThePipeNetwork time.Clock.NowNeverFalls sendIntoCheck.SendIntoAgreesWithGoOverLoopback; do
t0=$(date +%s)
(cd "$R/std" && ERGO_STD="$R/std" CI=1 timeout 4000 "$R/bin/ergo-self" test --fresh -j 1 ./http --law $l) > /tmp/h1 2>&1 < /dev/null
echo "LAW $l EXIT $? secs $(( $(date +%s) - t0 ))"
grep -a -E '^(ok|FAIL law|DISAGREE|REFUSED)' /tmp/h1 | cut -c1-1200 | tail -n 4
done
