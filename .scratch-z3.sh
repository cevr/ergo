(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; }
cp .scratch-zh.ergo std/html/zz_scratch.ergo
cd std; export ERGO_STD=$PWD CI=1
../bin/ergo check ./html 2>&1 | grep -a '"message"' | head -5 | cut -c1-300
echo SELF; ../bin/ergo-self test --fresh -j 1 -k ZZ ./html 2>&1 | grep -a "ZZ" | cut -c1-400
echo GO; ../bin/ergo test --fresh -j 1 -k ZZ ./html 2>&1 | grep -a "ZZ" | cut -c1-400
rm html/zz_scratch.ergo
