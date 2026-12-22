# builds base compilers into /tmp/basebin from a copy of the compiler tree
export CI=1
R=$(pwd); B=$R/bin
rm -f /tmp/bsv.tar; mkdir -p /tmp/basebin /tmp/headsrc
for f in fromcheck/control fromcheck/expr interp/fiber interp/tasks; do b=$(basename $f); cp compiler/nb2/$f.ergo /tmp/headsrc/$b.ergo; cp conformance/run/zz-probe/base/$b.txt compiler/nb2/$f.ergo; done
(cd compiler && $B/ergo build -o /tmp/basebin/ergo-self ./cmd/ergo 2>&1 | tail -5; $B/ergo build -o /tmp/basebin/ergo-nb2 ./cmd/ergo-nb2 2>&1 | tail -5)
for f in fromcheck/control fromcheck/expr interp/fiber interp/tasks; do b=$(basename $f); cp /tmp/headsrc/$b.ergo compiler/nb2/$f.ergo; done
ls -la /tmp/basebin
