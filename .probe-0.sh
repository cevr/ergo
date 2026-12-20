set -u
( { grep -q -E 'verify cases' ergo.work || { echo 'task gate runs no example through ergo verify cases: the examples tier exists only in Go (scripts/examples)'; exit 1; }; } && { ! git grep -q -E -e 'go run \./scripts/examples( |$)' -- ergo.work || { echo 'task gate still runs the Go examples runner for the Ergo legs'; exit 1; }; } ); echo "DONE-EXIT $?"
[ -x bin/ergo-self ] && [ bin/ergo-self -nt bin/ergo ] || (cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || { echo "ergo-self build failed"; exit 9; }
root=$(pwd); out=$(mktemp -d)
for p in adventure bookmarks catalog cborpack cells chat counter-gui cron dash-gui deploys download draw-gui; do
  cd "$root/examples/$p" || continue
  t0=$(date +%s)
  timeout 900 "$root/bin/ergo-self" check ./... > $out/$p.check 2>&1; c=$?
  timeout 900 "$root/bin/ergo-self" test ./... > $out/$p.test 2>&1; t=$?
  timeout 900 "$root/bin/ergo-self" verify cases ./cmd/$p --cases cases > $out/$p.cases 2>&1; v=$?
  t1=$(date +%s)
  echo "ROW $p check=$c test=$t cases=$v secs=$((t1-t0))"
  [ $c != 0 ] && echo "  check: $(grep -v '^$' $out/$p.check | head -3 | tr '\n' '|' | cut -c1-300)"
  [ $t != 0 ] && echo "  test: $(grep -E 'FAIL|fail|rror' $out/$p.test | head -3 | tr '\n' '|' | cut -c1-300)"
  [ $v != 0 ] && echo "  cases: $(grep -v '^$' $out/$p.cases | head -3 | tr '\n' '|' | cut -c1-300)"
  rm -f .ergo-cases-bin
done
