git apply --binary .scratch-merge.patch || { echo NOAPPLY; exit 9; }
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || echo BUILDFAIL
git apply -R --binary .scratch-merge.patch
cd std; export ERGO_STD=$PWD CI=1
../bin/ergo-self test --fresh -j 1 ./fstest > /tmp/f.out 2>&1; echo "fstest exit $?"
grep -a -E "ScratchIsRemoved|^FAIL|^REFUSED" /tmp/f.out | cut -c1-300
echo "ok $(grep -a -c '^ok' /tmp/f.out)"
