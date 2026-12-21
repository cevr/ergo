R=$PWD
echo "== kbh row 3"; sh scratchnb2fc/kbh3.sh 2>&1 | grep -a "^KBH" | cut -c1-400
echo "== accept 1"; sh -c 'CGO_ENABLED=0 go build -trimpath -buildvcs=false -o bin/ergo ./cmd/ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) && cd compiler && ../bin/ergo lint ./nb2/fromcheck && ../bin/ergo lint ./nb2/laws && ../bin/ergo fmt --check ./nb2/fromcheck ./nb2/laws && ../bin/ergo test --fresh -j 2 ./nb2/fromcheck ./nb2/laws' > /tmp/a1.log 2>&1; echo "ACCEPT 1 exit $?"; grep -a -E "^(FAIL|REFUSED)" /tmp/a1.log | head -20 | cut -c1-300; tail -n 3 /tmp/a1.log | cut -c1-300
echo "== accept 2"; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/fromcheck) > /tmp/a2.log 2>&1; echo "ACCEPT 2 exit $?"; tail -n 2 /tmp/a2.log | cut -c1-300
echo "== accept 3"; (cd compiler && ../bin/ergo-self verify mutants --check-apply ./nb2/laws) > /tmp/a3.log 2>&1; echo "ACCEPT 3 exit $?"; tail -n 2 /tmp/a3.log | cut -c1-300
echo "== accept 4"; bin/ergo-self verify hygiene --root . > /tmp/a4.log 2>&1; echo "ACCEPT 4 exit $?"; tail -n 2 /tmp/a4.log | cut -c1-300
echo "== accept 5"; go run ./scripts/residue > /tmp/a5.log 2>&1; echo "ACCEPT 5 exit $?"; tail -n 2 /tmp/a5.log | cut -c1-300
echo "== counts"
mkdir -p /tmp/cb /tmp/ch
git archive ce3dcd5992313f2a12a0da5e0062c105f27480c7 | tar -x -C /tmp/cb || echo "NO BASE ARCHIVE"
git archive HEAD | tar -x -C /tmp/ch || echo "NO HEAD ARCHIVE"
cp bin/ergo /tmp/ch/bin-ergo-go 2>/dev/null; mkdir -p /tmp/ch/bin /tmp/cb/bin; cp bin/ergo /tmp/ch/bin/ergo; cp bin/ergo /tmp/cb/bin/ergo; cp bin/ergo-self /tmp/ch/bin/ergo-self
(cd /tmp/cb/compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) > /tmp/cbb.log 2>&1 || { echo "BASE SELF BUILD FAILED"; tail -n 3 /tmp/cbb.log; }
cnt() { root=$1; lab=$2; tool=$3; dir=$4; pkg=$5; out=$( (cd "$root/$dir" && ERGO_STD="$root/std" CI=1 timeout 1500 "$root/bin/$tool" test --fresh -j 1 $pkg) 2>&1 < /dev/null); echo "COUNT $lab $tool $dir $pkg: ok $(printf '%s\n' "$out" | grep -a -c '^ok ') FAIL $(printf '%s\n' "$out" | grep -a -c '^FAIL ') REFUSED $(printf '%s\n' "$out" | grep -a -c '^REFUSED ')"; printf '%s\n' "$out" | grep -a -E '^(FAIL|REFUSED) ' | cut -c1-260 | sed 's/^/    /'; }
for spec in "examples/quiz ./..." "examples/keypad ./..." "examples/idle-timer ./..." "std ./machines"; do
  set -- $spec
  cnt /tmp/cb base ergo-self $1 $2
  cnt /tmp/ch head ergo-self $1 $2
  cnt /tmp/ch head ergo $1 $2
done
echo "== end"
