cp .scratch-release.ergo compiler/eval/release.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { echo BUILDFAIL; grep -a '"message"' /tmp/b.log | head -5 | cut -c1-400; }
git show HEAD:compiler/eval/release.ergo > compiler/eval/release.ergo
cp .scratch-zz.ergo std/fstest/zz_scratch.ergo
cd std; export ERGO_STD=$PWD CI=1
echo SELF; ../bin/ergo-self test --fresh -j 1 --law ZZLocalS ./fstest 2>&1 | grep -a "ZZ" | cut -c1-6000
rm fstest/zz_scratch.ergo
