mkdir -p .licm-out
R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self-new ./cmd/ergo) || exit 4
cp compiler/testexec/discover.ergo /tmp/d.new; cp compiler/eval/compile.ergo /tmp/c.new; mv compiler/eval/memberlaw.ergo /tmp/m.new
cp .licm-base/discover.ergo compiler/testexec/discover.ergo; cp .licm-base/compile.ergo compiler/eval/compile.ergo
(cd compiler && ../bin/ergo build -o ../bin/ergo-self-base ./cmd/ergo); B=$?
cp /tmp/d.new compiler/testexec/discover.ergo; cp /tmp/c.new compiler/eval/compile.ergo; mv /tmp/m.new compiler/eval/memberlaw.ergo
[ $B -eq 0 ] || exit 5
cp std/ergo.cases /tmp/std.cases
m() { mod=$1; pkg=$2; tag=$(echo "$mod$pkg" | tr '/.' '__')
  for v in base new; do
    (cd $mod && ERGO_STD=$R/std timeout 1500 $R/bin/ergo-self-$v test --fresh -j 1 $pkg > $R/.licm-out/$tag.$v 2>&1; echo "EXIT $?" >> $R/.licm-out/$tag.$v)
  done
}
m std ./collections; m std ./option; m std ./core; m std ./fs; m std ./fstest; m std ./net
m modules/objstore ./file; m modules/objstore ./gcs; m modules/objstore ./memory; m modules/objstore ./s3
m modules/fleet ./objstore/fault; m modules/qualify ./stores
cp /tmp/std.cases std/ergo.cases
for f in .licm-out/*; do echo "== $f"; grep -a -E "^(ok law|FAIL|REFUSED|ergo test|law |EXIT|nb2|PASS)" $f | cut -c1-230 | head -n 60; done
