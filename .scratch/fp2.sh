R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 1
rm -rf /tmp/fpc && cp -r examples/fetchpool /tmp/fpc
cp .scratch/fpvar.ergo /tmp/fpc/cmd/fetchpool/var.ergo
cd /tmp/fpc
echo "=== go"; ERGO_STD="$R/std" CI=1 $R/bin/ergo test --fresh -j 1 ./cmd/fetchpool 2>&1 | grep -v "runs: --fresh" | grep "^ok\|^FAIL\|error" | cut -c1-200
echo "=== self"; ERGO_STD="$R/std" CI=1 $R/bin/ergo-self test --fresh -j 1 ./cmd/fetchpool 2>&1 | grep -v "runs: --fresh" | grep "^ok\|^FAIL\|error" | cut -c1-200
