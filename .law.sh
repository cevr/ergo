cd compiler || exit 3
for l in MappedCloseEmptiesTheTextOfEveryCopy MappedOfPreservesIdAndPhysicalPathInRC; do ../bin/ergo test --fresh -j 2 --law $l ./nb2/interp 2>&1 | grep -v "runs: --fresh" | tail -n 6; done
cp nb2/interp/mapped.ergo /tmp/mapped.keep
grep -v 'm.cells\[c\] = V{..m.cells\[c\], S: ""}' /tmp/mapped.keep | grep -v 'h.cells\[id\] = rcCell{..c, str: c.str\[c.capTys\[3\]:\]' > nb2/interp/mapped.ergo
echo BASE-BODIES; ../bin/ergo test --fresh -j 2 --law MappedCloseEmptiesTheTextOfEveryCopy ./nb2/interp 2>&1 | grep -v "runs: --fresh" | tail -n 6
cp /tmp/mapped.keep nb2/interp/mapped.ergo
