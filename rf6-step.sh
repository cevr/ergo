set -u
R=$PWD
(cd compiler && ../bin/ergo fmt ./nb2/interp) | grep -v "already formatted"
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 2
cd "$R/compiler" || exit 3
../bin/ergo lint ./nb2/interp 2>&1 | tail -n 5
for l in HosttapeEndCheckReadsOnlyItsOwnCase HosttapeReplayAgreesExactlyWhenEachFibersOwnCallsAgree HostOpsRunOnceInOrder; do
../bin/ergo test --fresh -j 2 ./nb2/interp --law $l 2>&1 | grep -a -v '^{' | tail -n 3
done
git checkout -- ergo.cases
