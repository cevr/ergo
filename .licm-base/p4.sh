R=$PWD; cd compiler
../bin/ergo test --fresh -k '^CompileProgramLiveUnitContextsDoNotGrowWithPackages$' ./eval 2>&1 | head -5 | cut -c1-300
for f in compile licence program; do cp eval/$f.ergo /tmp/$f.new; cp $R/.licm-base/$f.ergo eval/$f.ergo; done; mv eval/memberlaw.ergo /tmp/memberlaw.new
echo BASE:; ../bin/ergo test --fresh -k '^CompileProgramLiveUnitContextsDoNotGrowWithPackages$' ./eval 2>&1 | head -5 | cut -c1-300
for f in compile licence program; do cp /tmp/$f.new eval/$f.ergo; done; mv /tmp/memberlaw.new eval/memberlaw.ergo
