set -u
[ -x bin/ergo-self ] && [ bin/ergo-self -nt bin/ergo ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo "ergo-self build failed"; exit 9; }
root=$(pwd); out=$(mktemp -d)
for p in editor-gui events fetchpool fieldnotes task-board echo-chat counter-list runtime-faults domain-search scoped-engine canvas-scenes signup-form; do
  cd "$root/examples/$p" || continue
  t0=$(date +%s)
  touch $out/m1; sleep 1
  timeout 900 "$root/bin/ergo-self" check ./... > $out/$p.check 2>&1; c=$?
  w1=$(find . -name '*.ergo' -newer $out/m1 | head -3 | tr '\n' ' '); touch $out/m2; sleep 1
  timeout 900 "$root/bin/ergo-self" test ./... > $out/$p.test 2>&1; t=$?
  w2=$(find . -name '*.ergo' -newer $out/m2 | head -3 | tr '\n' ' '); touch $out/m3; sleep 1
  timeout 900 "$root/bin/ergo-self" verify cases ./cmd/$p --cases cases > $out/$p.cases 2>&1; v=$?
  w3=$(find . -name '*.ergo' -newer $out/m3 | head -3 | tr '\n' ' ')
  t1=$(date +%s)
  echo "ROW $p check=$c test=$t cases=$v secs=$((t1-t0))"
  [ -n "$w1$w2$w3" ] && echo "  writes: check[$w1] test[$w2] cases[$w3]"
  [ $c != 0 ] && echo "  check: $(grep -v '^$' $out/$p.check | head -3 | tr '\n' '|' | cut -c1-300)"
  [ $t != 0 ] && echo "  test: $(grep -E 'FAIL|fail|rror|refused' $out/$p.test | head -3 | tr '\n' '|' | cut -c1-300)"
  [ $v != 0 ] && echo "  cases: $(grep -v '^$' $out/$p.cases | grep -v '^ok ' | head -3 | tr '\n' '|' | cut -c1-300)"
  rm -f .ergo-cases-bin
done
