R=$(git rev-parse --show-toplevel)
(cd $R/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -n 15 /tmp/b.log; exit 1; }
cd $R/binprobe
for p in m*/; do p=${p%/}; cd $R/binprobe/$p; export ERGO_STD=$R/std
echo "== $p"
$R/bin/ergo build -o /tmp/go-$p . > /tmp/o 2>&1; echo "GO build $?"; head -n 6 /tmp/o; [ -x /tmp/go-$p ] && { /tmp/go-$p; echo "GO run $?"; }
timeout 900 $R/bin/ergo-self build -o /tmp/nat-$p . > /tmp/o 2>&1; echo "NATIVE build $?"; head -n 6 /tmp/o; [ -x /tmp/nat-$p ] && { timeout 60 /tmp/nat-$p 2>&1 | head -c 600; echo "NATIVE run done"; }
done
cd $R/facttmp
for p in fnc tyc; do echo "== $p CHECK"; (cd $p; CI=1 $R/bin/ergo check . 2>&1 | head -n 4; echo "stage0 $?"; CI=1 ERGO_STD=$R/std $R/bin/ergo-self check . 2>&1 | head -n 4); done
