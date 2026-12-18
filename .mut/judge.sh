set -u
cd modules/atlas
echo "== atlas-envwire-pipe-cut-not-sticky"
cp envwire/wire.ergo ../../.mut/atlas-envwire-pipe-cut-not-sticky.orig
cp ../../.mut/atlas-envwire-pipe-cut-not-sticky.ergo envwire/wire.ergo
../../bin/ergo test --fresh -j 2 ./envwire > ../../.mut/atlas-envwire-pipe-cut-not-sticky.log 2>&1; echo "exit $?"
grep -a -E "^(FAIL|---)|error S" ../../.mut/atlas-envwire-pipe-cut-not-sticky.log | cut -c1-200 | head -8
cp ../../.mut/atlas-envwire-pipe-cut-not-sticky.orig envwire/wire.ergo
echo "== atlas-instabox-memory-second-create-kept"
cp instabox/memory.ergo ../../.mut/atlas-instabox-memory-second-create-kept.orig
cp ../../.mut/atlas-instabox-memory-second-create-kept.ergo instabox/memory.ergo
../../bin/ergo test --fresh -j 2 ./instabox > ../../.mut/atlas-instabox-memory-second-create-kept.log 2>&1; echo "exit $?"
grep -a -E "^(FAIL|---)|error S" ../../.mut/atlas-instabox-memory-second-create-kept.log | cut -c1-200 | head -8
cp ../../.mut/atlas-instabox-memory-second-create-kept.orig instabox/memory.ergo
echo "== atlas-reconcile-stored-attaches-as-local"
cp reconcile/reconcile.ergo ../../.mut/atlas-reconcile-stored-attaches-as-local.orig
cp ../../.mut/atlas-reconcile-stored-attaches-as-local.ergo reconcile/reconcile.ergo
../../bin/ergo test --fresh -j 2 ./reconcile > ../../.mut/atlas-reconcile-stored-attaches-as-local.log 2>&1; echo "exit $?"
grep -a -E "^(FAIL|---)|error S" ../../.mut/atlas-reconcile-stored-attaches-as-local.log | cut -c1-200 | head -8
cp ../../.mut/atlas-reconcile-stored-attaches-as-local.orig reconcile/reconcile.ergo
cd ../.. && git status --short modules/atlas
