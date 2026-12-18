set -u
cd modules/atlas
cp pool/endpoint_wire.ergo ../../.mutjudge/orig0.ergo; cp ../../.mutjudge/m0.ergo pool/endpoint_wire.ergo
echo "== atlas-pool-stream-surface-buffers-the-stream"; ../../bin/ergo test --fresh ./pool --law FirstDeltaBeforeTheLast 2>&1 | grep -E "^(ok|FAIL|panic)" | head -3; echo "exit=$?"
cp ../../.mutjudge/orig0.ergo pool/endpoint_wire.ergo
cp pool/placement_stream.ergo ../../.mutjudge/orig1.ergo; cp ../../.mutjudge/m1.ergo pool/placement_stream.ergo
echo "== atlas-pool-stream-gone-caller-leaves-upstream-running"; ../../bin/ergo test --fresh ./pool --law CallerGoneCancelsUpstream 2>&1 | grep -E "^(ok|FAIL|panic)" | head -3; echo "exit=$?"
cp ../../.mutjudge/orig1.ergo pool/placement_stream.ergo
cp pool/placement_stream.ergo ../../.mutjudge/orig2.ergo; cp ../../.mutjudge/m2.ergo pool/placement_stream.ergo
echo "== atlas-pool-stream-meters-the-first-frame"; ../../bin/ergo test --fresh ./pool --law StreamedStartIsMeteredOnce 2>&1 | grep -E "^(ok|FAIL|panic)" | head -3; echo "exit=$?"
cp ../../.mutjudge/orig2.ergo pool/placement_stream.ergo
echo "== unmutated"; ../../bin/ergo test --fresh ./pool -k "(FirstDeltaBeforeTheLast|CallerGoneCancelsUpstream|StreamedStartIsMeteredOnce)" 2>&1 | grep -E "^(ok|FAIL|panic)" | head
cd ../.. && git status --short modules
