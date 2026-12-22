(cd compiler && ../bin/ergo build -o ../bin/ergo-self ./cmd/ergo) || exit 9
cd scratch-iv
for p in act p1typeparam p2rowparam p3closedrow p4field; do
  echo "== $p"
  ../bin/ergo build -o /tmp/s0 ./$p 2>&1 | head -5 && /tmp/s0; echo "stage0 exit $?"; rm -f /tmp/s0
  CI=1 ../bin/ergo-self build -o /tmp/s1 ./$p 2>&1 | head -5; [ -x /tmp/s1 ] && { /tmp/s1; echo "self exit $?"; rm -f /tmp/s1; }
done
cd ..
[ -n "$1" ] || exit 0
for p in "modules/cells ./host" "modules/cells ./scenes" "$(dirname $(find examples modules -path '*task-board/script' | head -1)) ./script"; do
  set -- $p; echo "== $p"
  (cd $1 && CI=1 ../../bin/ergo-self test --fresh -j 2 $2 > /tmp/out 2>&1); grep -a REFUSED /tmp/out | cut -c1-420; tail -n 3 /tmp/out | cut -c1-300
done
