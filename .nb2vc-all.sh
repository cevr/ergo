R=$PWD
S=$R/.nb2vc-head.txt
: > $S
CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo || exit 9
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
echo "== KBH interp" >> $S; sh .nb2vc-kbh-interp.sh 2>&1 | grep -a "KBH" >> $S
echo "== KBH fromcheck" >> $S; sh .nb2vc-kbh-fromcheck.sh 2>&1 | grep -a "KBH" >> $S
git checkout -- compiler 2>/dev/null
echo "== A1" >> $S; (cd compiler && ../bin/ergo lint ./nb2/interp && ../bin/ergo lint ./nb2/laws && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo fmt --check ./nb2/interp ./nb2/laws ./nb2/fromcheck && ../bin/ergo test --fresh -j 2 ./nb2/interp ./nb2/laws ./nb2/fromcheck) > /tmp/a1.out 2>&1; echo "A1 EXIT $?" >> $S; grep -a -E "^(FAIL|DISAGREE|REFUSED)|error" /tmp/a1.out | head -20 >> $S; tail -n 4 /tmp/a1.out >> $S
echo "== A2" >> $S; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/interp) > /tmp/a2.out 2>&1; echo "A2 EXIT $?" >> $S; tail -n 2 /tmp/a2.out >> $S
echo "== A3" >> $S; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/laws) > /tmp/a3.out 2>&1; echo "A3 EXIT $?" >> $S; tail -n 2 /tmp/a3.out >> $S
echo "== A3b" >> $S; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck) > /tmp/a3b.out 2>&1; echo "A3b EXIT $?" >> $S; tail -n 2 /tmp/a3b.out >> $S
echo "== A4" >> $S; bin/ergo-self verify hygiene --root . > /tmp/a4.out 2>&1; echo "A4 EXIT $?" >> $S; tail -n 2 /tmp/a4.out >> $S
echo "== A5" >> $S; go run ./scripts/residue > /tmp/a5.out 2>&1; echo "A5 EXIT $?" >> $S; tail -n 2 /tmp/a5.out >> $S
echo "== COUNTS" >> $S
run() { (cd "$R/$1" && ERGO_STD="$R/std" CI=1 timeout 2400 "$R/bin/ergo-self" test --fresh -j 2 $2 > /tmp/cnt.out 2>&1 < /dev/null; echo "PKGEXIT $1 $2 $?" >> $S); grep -a -E "^(ok|FAIL|REFUSED|DISAGREE) " /tmp/cnt.out | cut -c1-200 | sed "s|^|$1 $2: |" >> $S; }
run examples/lookup ./hosts
for p in ./exec ./task ./tasks ./timeout ./testing ./supervise; do run std $p; done
grep -a -E "KBH|EXIT" $S
