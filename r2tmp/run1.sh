R=$(git rev-parse --show-toplevel); date -u +%T
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/b.log 2>&1 || { tail -n 5 /tmp/b.log; exit 1; }
one() { s=$(date +%s); (cd $1 && ERGO_STD=$R/std CI=1 /usr/bin/time -f '%M KB peak' timeout 1500 "$R/bin/ergo-self" test $E --fresh -k "$2" . > /tmp/o 2>&1 < /dev/null); e=$?; echo "=== $1 -k $2 $E exit $e in $(( $(date +%s) - s )) s"; cat /tmp/o | head -n 14; }
E=--emitted
for p in w u g; do E=--emitted; one r2tmp/$p .; echo "=== GO r2tmp/$p"; (cd r2tmp/$p && CI=1 ../../bin/ergo test --fresh . 2>&1 | grep -v 'runs: --fresh' | head -n 12); done
one modules/git/diff DiffTreesAndIndexMatchGit
one modules/fluid/web LinkIsStep
one modules/desktop/memory DriverAgreesWithTestHostOnMemoryScreen
one modules/fleet/route DeliversOnceTheAnswerToThisRequest
one modules/fleet/route DeliversOnceOverHTTP
one modules/git/checkout 'CheckoutMatchesGitOnSha1AndSha256'
one modules/git/checkout 'CheckoutRefusesSymlinkParentEscapeAndDotGit'
one modules/git/pack UnifiedODBMatchesGitCatFileBatch
one modules/git/pack RejectsMismatchedPairAndCorruptPack
one modules/git/reftable ReftableMatchesCGitSha1AndSha256
one modules/board/surfaces SurfacesExploreMatchesFold
one modules/board/surfaces R2
one modules/git/source/memory AppendIsTheReference
one modules/git/source/memory ClosureIsTheChange
for x in "modules/board/surfaces SurfacesAgree" "modules/fleet/pool LoadNeverDelaysTheLease"; do set -- $x
d=/tmp/img/$2; mkdir -p $d; rm -f $d/stop; python3 $R/r2tmp/keep.py $d > $d/log 2>&1 & k=$!
one $1 $2; touch $d/stop; wait $k; echo "images:"; ls -l $d | tail -n +2; echo "processes: $(wc -l < $d/log)"; head -n 12 $d/log; echo ...; tail -n 6 $d/log
last=$(tail -n 1 $d/log | sed 's/.*args=//'); img=$d/$(tail -n 1 $d/log | cut -d' ' -f2)
for a in 0 $last; do
python3 $R/r2tmp/lim.py $img $a 10 268435456 60
python3 $R/r2tmp/lim.py $img $a 0 268435456 300
python3 $R/r2tmp/lim.py $img $a 10 0 60
python3 $R/r2tmp/lim.py $img $a 0 0 300
done; done
date -u +%T
