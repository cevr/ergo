set -u
cd compiler || exit 3
../bin/ergo fmt nb2/fromcheck/globals.ergo; echo FMT $?
echo "== head"; timeout 1500 ../bin/ergo test --fresh -j 1 --law InitOrderSeesThroughEveryBody ./nb2/fromcheck 2>&1 | grep -a -v "runs: --fresh" | cut -c1-400 | tail -8
cp nb2/fromcheck/globals.ergo /tmp/head.ergo
cp ../.scratchwst/globals_base.ergo nb2/fromcheck/globals.ergo
echo "== base"; timeout 1500 ../bin/ergo test --fresh -j 1 --law InitOrderSeesThroughEveryBody ./nb2/fromcheck 2>&1 | grep -a -v "runs: --fresh" | cut -c1-400 | tail -8
cp /tmp/head.ergo nb2/fromcheck/globals.ergo
git status --short | head
