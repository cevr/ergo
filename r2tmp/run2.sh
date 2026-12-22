R=$(git rev-parse --show-toplevel); date -u +%T
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -n 5 /tmp/b.log; exit 1; }
for p in s m f q p; do cd $R/r2tmp/$p
echo "=== GO r2tmp/$p"; CI=1 timeout 600 ../../bin/ergo test --fresh . 2>&1 | grep -v 'runs: --fresh' | cut -c1-300 | head -n 14
s=$(date +%s); ERGO_STD=$R/std CI=1 timeout 900 $R/bin/ergo-self test --emitted --fresh . > /tmp/o 2>&1 < /dev/null; e=$?
echo "=== EMITTED r2tmp/$p exit $e in $(( $(date +%s) - s )) s"; cut -c1-300 /tmp/o | head -n 14; done
cd $R
g() { echo "=== GO $1 -k $2"; (cd $1; CI=1 timeout 900 $R/bin/ergo test --fresh -k "$2" . 2>&1 | grep -v 'runs: --fresh' | cut -c1-300 | head -n 8); }
g modules/fleet/pool LoadNeverDelaysTheLease
g modules/fleet/route 'DeliversOnce'
g modules/desktop/memory DriverAgreesWithTestHostOnMemoryScreen
g modules/board/surfaces 'SurfacesExploreMatchesFold|SurfacesAgree'
g modules/fluid/web LinkIsStep
C=${ERGO_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/ergo}; echo "cache $C"
d=/data/r2img; mkdir -p $d 2>/dev/null || { d=$HOME/r2img; mkdir -p $d; }; rm -f $d/stop
python3 $R/r2tmp/link.py $d $C /tmp $HOME/.cache/ergo $HOME/.cache > $d/log 2>&1 & k=$!
s=$(date +%s); (cd modules/fleet/pool; CI=1 timeout 1500 $R/bin/ergo-self test --emitted --fresh -k LoadNeverDelaysTheLease . 2>&1 < /dev/null); echo "=== P in $(( $(date +%s) - s )) s"
touch $d/stop; wait $k; sort -u $d/log | head; ls -l $d
for img in $(ls -S $d/*law* $d/*Load* 2>/dev/null | sort -u); do case $img in *.o|*.c) continue;; esac; chmod 700 $img; echo "IMG $img"
for a in "10 268435456 60" "0 268435456 300" "10 0 60" "0 0 300"; do set -- $a; python3 $R/r2tmp/lim.py $img 0 $1 $2 $3; done
for i in $(seq 1 5); do python3 $R/r2tmp/lim.py $img 0 10 268435456 60 | cut -c1-90; done
for n in 1 2 3 5 7 15 31 63; do python3 $R/r2tmp/lim.py $img $n 10 268435456 60 | cut -c1-200; done; done
date -u +%T
