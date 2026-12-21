R=$PWD
(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cp compiler/eval/vm.ergo /tmp/vm.head.ergo && cp scratch-evgv/vm.base.ergo compiler/eval/vm.ergo && (cd compiler && ../bin/ergo build -o ../bin/ergo-self-base ./cmd/ergo); cp /tmp/vm.head.ergo compiler/eval/vm.ergo
echo "== MUTANT"
(cd compiler && ../bin/ergo-self verify mutants --help 2>&1 | head -20)
cnt() { o=$(grep -a -c "^ok " $1); f=$(grep -a -c "^FAIL \(law\|test\|[A-Z]\)" $1); r=$(grep -a -c "^REFUSED " $1); echo "$o/$f/$r"; }
for p in examples/deps:./graph examples/lru:./cache examples/tally-board:./board std:./maps std:./slices std:./list; do d=${p%%:*}; k=${p#*:}
  for b in ergo-self-base ergo-self ergo; do (cd $d && ERGO_STD=$R/std CI=1 timeout 1500 $R/bin/$b test --fresh -j 1 $k > /tmp/c.out 2>&1 < /dev/null); echo "COUNT $d $k $b $(cnt /tmp/c.out)"; grep -a "^FAIL law\|^FAIL test\|^REFUSED" /tmp/c.out | cut -c1-220 | sed "s/^/  $b: /"; done
done
