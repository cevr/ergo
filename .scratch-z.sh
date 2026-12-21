(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) >/dev/null 2>&1 || { echo BUILDFAIL; exit 9; }
cp .scratch-zz.ergo std/fstest/zz_scratch.ergo
cd std; ../bin/ergo check ./fstest 2>&1 | grep -a zz_scratch | cut -c1-300; export ERGO_STD=$PWD CI=1

echo SELF; ../bin/ergo-self test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a ZZ | cut -c1-300
echo GO; ../bin/ergo test --fresh -j 1 -k ZZ ./fstest 2>&1 | grep -a ZZ | cut -c1-300
rm zz_scratch.ergo 2>/dev/null; rm fstest/zz_scratch.ergo
